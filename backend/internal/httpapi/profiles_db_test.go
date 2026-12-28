package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Profiles, pins and the user cubes listing, through the real router and database.
// They reuse the read fixture: cubeowner owns a public and a private cube, member is
// in the private one, and deckuser owns decks of every privacy and is in no cube.

func (f *readFixture) send(viewer, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if viewer != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

type profileBody struct {
	User struct {
		Username    string  `json:"username"`
		DisplayName string  `json:"display_name"`
		Bio         *string `json:"bio"`
		Avatar      *string `json:"avatar"`
	} `json:"user"`
	Profile struct {
		Pronouns    *string `json:"pronouns"`
		SocialLinks []struct {
			Label, URL string
		} `json:"social_links"`
	} `json:"profile"`
	PinnedDecks []struct {
		Decklist struct {
			ID uuid.UUID `json:"id"`
		} `json:"decklist"`
		Collections []any `json:"collections"`
	} `json:"pinned_decks"`
	PinnedCubes []userCubeBody `json:"pinned_cubes"`
	IsSelf      bool           `json:"is_self"`
}

type userCubeBody struct {
	Cube struct {
		ID uuid.UUID `json:"id"`
	} `json:"cube"`
	Role      string `json:"role"`
	DeckCount int    `json:"deck_count"`
}

type codedBody struct {
	Code    string         `json:"code"`
	Details map[string]any `json:"details"`
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return v
}

func (f *readFixture) pinnedDeckIDs(viewer, username string) []uuid.UUID {
	f.t.Helper()
	w := f.get(viewer, "/api/profiles/"+username)
	if w.Code != http.StatusOK {
		f.t.Fatalf("profile %s: %d %s", username, w.Code, w.Body)
	}
	var ids []uuid.UUID
	for _, d := range decode[profileBody](f.t, w).PinnedDecks {
		ids = append(ids, d.Decklist.ID)
	}
	return ids
}

func TestGetProfile(t *testing.T) {
	f := newReadFixture(t)
	w := f.get("", "/api/profiles/DeckUser")
	if w.Code != http.StatusOK {
		t.Fatalf("signed out: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "email") {
		t.Errorf("profile exposes email: %s", w.Body)
	}
	p := decode[profileBody](t, w)
	if p.User.Username != "deckuser" || p.IsSelf || p.Profile.SocialLinks == nil ||
		p.PinnedDecks == nil || p.PinnedCubes == nil {
		t.Errorf("signed out profile: %s", w.Body)
	}
	if !decode[profileBody](t, f.get("deckuser", "/api/profiles/deckuser")).IsSelf {
		t.Error("owner: is_self false")
	}
	if decode[profileBody](t, f.get("admin", "/api/profiles/deckuser")).IsSelf {
		t.Error("admin: is_self true")
	}
	if w := f.get("", "/api/profiles/nobody"); w.Code != http.StatusNotFound {
		t.Errorf("unknown user: %d", w.Code)
	}
}

func TestPutProfile(t *testing.T) {
	f := newReadFixture(t)
	if w := f.send("", http.MethodPut, "/api/me/profile", `{}`); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
	body := `{"display_name":"Deck User","bio":"hi","pronouns":"they/them",
		"social_links":[{"label":"Decks","url":"https://www.moxfield.com/users/deckuser"}]}`
	w := f.send("deckuser", http.MethodPut, "/api/me/profile", body)
	if w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	// A partial save keeps the other fields.
	if w := f.send("deckuser", http.MethodPut, "/api/me/profile", `{"bio":""}`); w.Code != http.StatusOK {
		t.Fatalf("partial save: %d %s", w.Code, w.Body)
	}
	p := decode[profileBody](t, f.get("", "/api/profiles/deckuser"))
	if p.User.DisplayName != "Deck User" || p.User.Bio != nil || p.Profile.Pronouns == nil ||
		*p.Profile.Pronouns != "they/them" || len(p.Profile.SocialLinks) != 1 {
		t.Errorf("after saves: %+v", p)
	}
	var display string
	if err := f.pool.QueryRow(context.Background(), `SELECT display_name FROM users WHERE username='deckuser'`).Scan(&display); err != nil || display != "Deck User" {
		t.Errorf("users.display_name = %q (%v)", display, err)
	}

	for _, tc := range []struct{ body, field, reason string }{
		{`{"social_links":[{"label":"a","url":"https://x.com/a"},{"label":"b","url":"https://evilmoxfield.com/"}]}`,
			"social_links[1].url", "host_not_allowed"},
		{`{"social_links":[{"label":"a","url":"http://x.com/a"}]}`, "social_links[0].url", "not_https"},
		{`{"social_links":[{"label":"","url":"https://x.com/a"}]}`, "social_links[0].label", "required"},
		{`{"display_name":""}`, "display_name", "required"},
	} {
		w := f.send("deckuser", http.MethodPut, "/api/me/profile", tc.body)
		got := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || got.Code != "invalid_field" ||
			got.Details["field"] != tc.field || got.Details["reason"] != tc.reason {
			t.Errorf("%s: %d %s", tc.body, w.Code, w.Body)
		}
	}
	// A refused save wrote nothing.
	if p := decode[profileBody](t, f.get("", "/api/profiles/deckuser")); p.User.DisplayName != "Deck User" {
		t.Errorf("refused save changed display_name to %q", p.User.DisplayName)
	}
}

// PUT /me/profile sets an avatar from the allowlist, "" restores the default, and
// the retired avatar_url field is refused like any unknown field.
func TestPutProfileAvatar(t *testing.T) {
	f := newReadFixture(t)
	stored := func() *string {
		t.Helper()
		var v *string
		if err := f.pool.QueryRow(context.Background(),
			`SELECT avatar FROM users WHERE username='deckuser'`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	put := func(body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := f.send("deckuser", http.MethodPut, "/api/me/profile", body)
		if w.Code != want {
			t.Fatalf("%s: %d %s, want %d", body, w.Code, w.Body, want)
		}
		return w
	}

	w := put(`{"avatar":"ral"}`, http.StatusOK)
	if p := decode[profileBody](t, w); p.User.Avatar == nil || *p.User.Avatar != "ral" {
		t.Errorf("save response user: %s", w.Body)
	}
	if v := stored(); v == nil || *v != "ral" {
		t.Errorf("users.avatar = %v, want ral", v)
	}
	// Every user payload carries the key and none carries avatar_url.
	for _, path := range []string{"/api/auth/me", "/api/profiles/deckuser",
		"/api/decklists/" + f.pubDeck.ID.String()} {
		w := f.get("deckuser", path)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"avatar":"ral"`) ||
			strings.Contains(w.Body.String(), "avatar_url") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body)
		}
	}

	put(`{"avatar_url":"https://x/y.png"}`, http.StatusBadRequest)
	if v := stored(); v == nil || *v != "ral" {
		t.Errorf("refused avatar_url changed users.avatar to %v", v)
	}

	w = put(`{"avatar":"nope"}`, http.StatusUnprocessableEntity)
	if got := decode[codedBody](t, w); got.Code != "invalid_field" ||
		got.Details["field"] != "avatar" || got.Details["reason"] != "unknown_avatar" {
		t.Errorf("unknown avatar: %s", w.Body)
	}
	if v := stored(); v == nil || *v != "ral" {
		t.Errorf("refused save changed users.avatar to %v", v)
	}

	// A PWS-227 legend saves; the retired eldrazi key is refused like any unknown one.
	put(`{"avatar":"vorinclex"}`, http.StatusOK)
	if v := stored(); v == nil || *v != "vorinclex" {
		t.Errorf("users.avatar = %v, want vorinclex", v)
	}
	w = put(`{"avatar":"eldrazi"}`, http.StatusUnprocessableEntity)
	if got := decode[codedBody](t, w); got.Details["reason"] != "unknown_avatar" {
		t.Errorf("eldrazi avatar: %s", w.Body)
	}

	w = put(`{"avatar":""}`, http.StatusOK)
	if v := stored(); v != nil {
		t.Errorf("users.avatar = %q, want NULL", *v)
	}
	if strings.Contains(w.Body.String(), `"avatar"`) {
		t.Errorf("default avatar is not absent: %s", w.Body)
	}
}

// Admins can no longer set an avatar through PATCH /users/{id}.
func TestPatchUserRejectsAvatarURL(t *testing.T) {
	f := newReadFixture(t)
	var id string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT id FROM users WHERE username='deckuser'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"avatar_url":"https://x/y.png"}`, `{"avatar":"ral"}`} {
		if w := f.send("admin", http.MethodPatch, "/api/users/"+id, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, w.Code, w.Body)
		}
	}
}

func TestPutPins(t *testing.T) {
	f := newReadFixture(t)
	f.exec(`INSERT INTO cube_members (cube_id, user_id) SELECT $1, id FROM users WHERE username='deckuser'`, f.pubCube.ID)
	pins := func(viewer string, decks, cubes []uuid.UUID) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"deck_ids": decks, "cube_ids": cubes})
		return f.send(viewer, http.MethodPut, "/api/me/pins", string(b))
	}
	ids := func(xs ...uuid.UUID) []uuid.UUID { return xs }

	w := pins("deckuser", ids(f.pubInPub.ID, f.pubDeck.ID, f.pubInPub.ID), ids(f.pubCube.ID))
	if w.Code != http.StatusOK {
		t.Fatalf("pin: %d %s", w.Code, w.Body)
	}
	p := decode[profileBody](t, w)
	if !p.IsSelf || len(p.PinnedDecks) != 2 || p.PinnedDecks[0].Decklist.ID != f.pubInPub.ID ||
		p.PinnedDecks[1].Decklist.ID != f.pubDeck.ID || len(p.PinnedDecks[0].Collections) != 1 {
		t.Errorf("pinned decks: %s", w.Body)
	}
	if len(p.PinnedCubes) != 1 || p.PinnedCubes[0].Role != "member" || p.PinnedCubes[0].DeckCount != 2 {
		t.Errorf("pinned cubes: %+v", p.PinnedCubes)
	}
	// Reordering is a full replacement, and a signed-out viewer sees the same order.
	if w := pins("deckuser", ids(f.pubDeck.ID, f.pubInPub.ID), nil); w.Code != http.StatusOK {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	if got := f.pinnedDeckIDs("", "deckuser"); len(got) != 2 || got[0] != f.pubDeck.ID || got[1] != f.pubInPub.ID {
		t.Errorf("after reorder: %v", got)
	}
	if p := decode[profileBody](t, f.get("", "/api/profiles/deckuser")); len(p.PinnedCubes) != 0 {
		t.Errorf("cube pin survived a replacement without it: %+v", p.PinnedCubes)
	}

	many := make([]uuid.UUID, 16)
	for i := range many {
		many[i] = uuid.New()
	}
	for name, w := range map[string]*httptest.ResponseRecorder{
		"16 decks": pins("deckuser", many, nil),
		"4 cubes":  pins("deckuser", nil, many[:4]),
	} {
		if got := decode[codedBody](t, w); w.Code != http.StatusUnprocessableEntity || got.Code != "pin_limit" ||
			got.Details["max_decks"] != float64(15) || got.Details["max_cubes"] != float64(3) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}

	unknown := uuid.New()
	for _, tc := range []struct {
		name, viewer string
		decks, cubes []uuid.UUID
		id           uuid.UUID
		kind, reason string
	}{
		{"someone else's deck", "cubeowner", ids(f.pubDeck.ID), nil, f.pubDeck.ID, "deck", "not_owner"},
		{"own private deck", "deckuser", ids(f.pubDeck.ID, f.privDeck.ID), nil, f.privDeck.ID, "deck", "private"},
		{"unknown deck", "deckuser", ids(unknown), nil, unknown, "deck", "not_found"},
		{"unreadable deck", "outsider", ids(f.privDeck.ID), nil, f.privDeck.ID, "deck", "not_found"},
		{"cube not a member of", "outsider", nil, ids(f.pubCube.ID), f.pubCube.ID, "cube", "not_member"},
		{"private cube, member", "member", nil, ids(f.privCube.ID), f.privCube.ID, "cube", "private"},
		{"private cube, outsider", "outsider", nil, ids(f.privCube.ID), f.privCube.ID, "cube", "not_found"},
		{"unknown cube", "deckuser", nil, ids(unknown), unknown, "cube", "not_found"},
	} {
		w := pins(tc.viewer, tc.decks, tc.cubes)
		got := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || got.Code != "pin_invalid" ||
			got.Details["id"] != tc.id.String() || got.Details["kind"] != tc.kind || got.Details["reason"] != tc.reason {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	// The refused saves left deckuser's pins as they were.
	if got := f.pinnedDeckIDs("", "deckuser"); len(got) != 2 || got[0] != f.pubDeck.ID {
		t.Errorf("refused save changed pins: %v", got)
	}
	if w := f.send("", http.MethodPut, "/api/me/pins", `{}`); w.Code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", w.Code)
	}
}

func TestListUserCubes(t *testing.T) {
	f := newReadFixture(t)
	// Order is updated_at desc: make the private cube the most recent.
	f.exec(`UPDATE cubes SET updated_at = now() - interval '1 day' WHERE id=$1`, f.pubCube.ID)
	f.exec(`UPDATE cubes SET updated_at = now() WHERE id=$1`, f.privCube.ID)

	list := func(viewer, path string) []userCubeBody {
		t.Helper()
		w := f.get(viewer, path)
		if w.Code != http.StatusOK {
			t.Fatalf("%s as %q: %d %s", path, viewer, w.Code, w.Body)
		}
		return decode[[]userCubeBody](t, w)
	}
	// Signed out sees only the public cube; deck_count counts its private deck too (I4).
	got := list("", "/api/users/cubeowner/cubes")
	if len(got) != 1 || got[0].Cube.ID != f.pubCube.ID || got[0].Role != "owner" || got[0].DeckCount != 2 {
		t.Errorf("signed out: %+v", got)
	}
	got = list("member", "/api/users/cubeowner/cubes")
	if len(got) != 2 || got[0].Cube.ID != f.privCube.ID || got[1].Cube.ID != f.pubCube.ID || got[0].DeckCount != 1 {
		t.Errorf("member: %+v", got)
	}
	if got := list("member", "/api/users/cubeowner/cubes?limit=1"); len(got) != 1 || got[0].Cube.ID != f.privCube.ID {
		t.Errorf("limit=1: %+v", got)
	}
	// member belongs only to the private cube: nothing for a signed-out viewer, a
	// member role for one who can read it.
	if got := list("", "/api/users/member/cubes"); len(got) != 0 {
		t.Errorf("member's cubes signed out: %+v", got)
	}
	if got := list("admin", "/api/users/member/cubes"); len(got) != 1 || got[0].Role != "member" {
		t.Errorf("member's cubes as admin: %+v", got)
	}
	for _, path := range []string{"/api/users/cubeowner/cubes?limit=0", "/api/users/cubeowner/cubes?limit=201", "/api/users/cubeowner/cubes?limit=x"} {
		if w := f.get("", path); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	if w := f.get("", "/api/users/nobody/cubes"); w.Code != http.StatusNotFound {
		t.Errorf("unknown user: %d", w.Code)
	}
}
