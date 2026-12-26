package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// do serves a request as the named viewer ("" for signed out).
func (f *readFixture) do(method, viewer, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if viewer != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func (f *readFixture) user(name string) uuid.UUID {
	f.t.Helper()
	u, err := f.st.GetUserByUsername(context.Background(), name)
	if err != nil {
		f.t.Fatal(err)
	}
	return u.ID
}

func (f *readFixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *readFixture) deckPublic(id uuid.UUID) bool {
	f.t.Helper()
	d, err := f.st.GetDecklist(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return d.IsPublic
}

func (f *readFixture) cubePublic(id uuid.UUID) bool {
	f.t.Helper()
	c, err := f.st.GetCube(context.Background(), id)
	if err != nil {
		f.t.Fatal(err)
	}
	return c.IsPublic
}

// revalidations points the fixture's router at a fake revalidation webhook and returns
// a function that waits for, and returns, every path it has been sent so far.
func (f *readFixture) revalidations() func(want ...string) []string {
	var mu sync.Mutex
	var got []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Paths []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, body.Paths...)
		mu.Unlock()
	}))
	f.t.Cleanup(hook.Close)
	cfg := config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC,
		RevalidateURL: hook.URL}
	f.h = New(f.st, cfg, nil, nil, nil).Router()
	// The webhook fires off the request goroutine, so wait for the paths a test needs.
	return func(want ...string) []string {
		deadline := time.Now().Add(2 * time.Second)
		for {
			mu.Lock()
			have := map[string]bool{}
			for _, p := range got {
				have[p] = true
			}
			snapshot := append([]string(nil), got...)
			mu.Unlock()
			missing := false
			for _, p := range want {
				missing = missing || !have[p]
			}
			if !missing || time.Now().After(deadline) {
				return snapshot
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

type codedErr struct {
	Code    string          `json:"code"`
	Details json.RawMessage `json:"details"`
}

func decodeCoded(t *testing.T, w *httptest.ResponseRecorder) codedErr {
	t.Helper()
	var e codedErr
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	return e
}

// visibilityBody is a visibility request; a confirm flag is only sent when given,
// since the deck endpoint takes none.
func visibilityBody(public bool, confirm ...bool) string {
	body := map[string]bool{"is_public": public}
	if len(confirm) > 0 {
		body["confirm"] = confirm[0]
	}
	b, _ := json.Marshal(body)
	return string(b)
}

func deckVisibilityPath(d *domain.Decklist) string {
	return "/api/decklists/" + d.ID.String() + "/visibility"
}

func cubeVisibilityPath(c *domain.Cube) string {
	return "/api/cubes/" + c.ID.String() + "/visibility"
}

// A deck can't go public inside a private cube (I1) or private while pinned (I2); the
// 409 names each conflict and nothing changes.
func TestDeckVisibilityConflicts(t *testing.T) {
	f := newReadFixture(t)

	w := f.do(http.MethodPut, "deckuser", deckVisibilityPath(f.privInPriv), visibilityBody(true))
	if w.Code != http.StatusConflict {
		t.Fatalf("public in a private cube: %d, want 409: %s", w.Code, w.Body)
	}
	e := decodeCoded(t, w)
	var details struct{ Conflicts []store.PrivacyConflict }
	_ = json.Unmarshal(e.Details, &details)
	if e.Code != "privacy_conflict" || len(details.Conflicts) != 1 ||
		details.Conflicts[0].Kind != "private_collection" ||
		*details.Conflicts[0].CubeID != f.privCube.ID || details.Conflicts[0].CubeName != "Private" {
		t.Errorf("conflict body: %s", w.Body)
	}
	if f.deckPublic(f.privInPriv.ID) {
		t.Error("a refused change went through")
	}

	f.exec(`INSERT INTO profile_pinned_decks (user_id, decklist_id, position) VALUES ($1,$2,0)`,
		f.user("deckuser"), f.pubDeck.ID)
	w = f.do(http.MethodPut, "deckuser", deckVisibilityPath(f.pubDeck), visibilityBody(false))
	if w.Code != http.StatusConflict {
		t.Fatalf("private while pinned: %d, want 409: %s", w.Code, w.Body)
	}
	if e := decodeCoded(t, w); e.Code != "privacy_conflict" ||
		!strings.Contains(string(e.Details), `"kind":"pinned"`) {
		t.Errorf("pinned body: %s", w.Body)
	}
	if !f.deckPublic(f.pubDeck.ID) {
		t.Error("a refused change went through")
	}

	// A deck in a public cube may go either way.
	for _, public := range []bool{true, false} {
		w = f.do(http.MethodPut, "deckuser", deckVisibilityPath(f.privInPub), visibilityBody(public))
		if w.Code != http.StatusOK || f.deckPublic(f.privInPub.ID) != public {
			t.Errorf("privInPub -> public=%v: %d %s", public, w.Code, w.Body)
		}
	}
}

func TestDeckVisibilityPermissions(t *testing.T) {
	f := newReadFixture(t)
	for _, tc := range []struct {
		viewer string
		deck   *domain.Decklist
		want   int
	}{
		{"", f.privDeck, http.StatusUnauthorized},
		{"outsider", f.privDeck, http.StatusNotFound},
		{"outsider", f.pubDeck, http.StatusForbidden},
		// A cube member can read a deck filed under the cube, but it isn't theirs.
		{"member", f.privInPriv, http.StatusForbidden},
		{"admin", f.privDeck, http.StatusOK},
		{"deckuser", f.privDeck, http.StatusOK},
	} {
		w := f.do(http.MethodPut, tc.viewer, deckVisibilityPath(tc.deck), visibilityBody(true))
		if w.Code != tc.want {
			t.Errorf("%q: %d, want %d: %s", tc.viewer, w.Code, tc.want, w.Body)
		}
	}
	if w := f.do(http.MethodPut, "deckuser", deckVisibilityPath(f.privDeck), `{}`); w.Code != http.StatusBadRequest {
		t.Errorf("missing is_public: %d, want 400", w.Code)
	}
}

func TestDeckVisibilityRevalidatesOwnerProfile(t *testing.T) {
	f := newReadFixture(t)
	wait := f.revalidations()
	if w := f.do(http.MethodPut, "admin", deckVisibilityPath(f.privDeck), visibilityBody(true)); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got := wait("/deckuser", "/decks/"+f.privDeck.ID.String())
	if !contains(got, "/deckuser") || !contains(got, "/decks/"+f.privDeck.ID.String()) {
		t.Errorf("revalidated %v", got)
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// cascadeFixture files a pinned public deck under the public cube, and has two members
// pin the cube itself.
func cascadeFixture(t *testing.T) *readFixture {
	f := newReadFixture(t)
	f.exec(`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2)`, f.pubCube.ID, f.user("member"))
	f.exec(`INSERT INTO profile_pinned_decks (user_id, decklist_id, position) VALUES ($1,$2,0)`,
		f.user("deckuser"), f.pubInPub.ID)
	f.exec(`INSERT INTO profile_pinned_decks (user_id, decklist_id, position) VALUES ($1,$2,1)`,
		f.user("deckuser"), f.pubDeck.ID)
	for _, name := range []string{"member", "cubeowner"} {
		f.exec(`INSERT INTO profile_pinned_cubes (user_id, cube_id, position) VALUES ($1,$2,0)`,
			f.user(name), f.pubCube.ID)
	}
	return f
}

// Going private with an impact is a dry run until confirmed: the 409 reports exactly
// what would change, and nothing does.
func TestCubePrivateRequiresConfirm(t *testing.T) {
	f := cascadeFixture(t)
	w := f.do(http.MethodPut, "cubeowner", cubeVisibilityPath(f.pubCube), visibilityBody(false))
	if w.Code != http.StatusConflict {
		t.Fatalf("unconfirmed: %d, want 409: %s", w.Code, w.Body)
	}
	e := decodeCoded(t, w)
	var details struct{ Impact store.CubePrivacyImpact }
	if err := json.Unmarshal(e.Details, &details); err != nil {
		t.Fatal(err)
	}
	im := details.Impact
	if e.Code != "confirm_required" || len(im.Decks) != 1 || im.Decks[0].ID != f.pubInPub.ID ||
		im.Decks[0].OwnerUsername != "deckuser" || im.Decks[0].Name != "deck" ||
		im.DeckPinsRemoved != 1 || im.CubePinsRemoved != 2 || im.UsersNotified != 3 {
		t.Errorf("impact: %s", w.Body)
	}
	if !f.cubePublic(f.pubCube.ID) || !f.deckPublic(f.pubInPub.ID) ||
		f.count(`SELECT count(*) FROM profile_pinned_decks`) != 2 ||
		f.count(`SELECT count(*) FROM profile_pinned_cubes`) != 2 ||
		f.count(`SELECT count(*) FROM notifications`) != 0 {
		t.Error("the dry run wrote something")
	}
}

type notice struct {
	UserID  uuid.UUID
	Kind    string
	Title   string
	Body    string
	Link    string
	Payload map[string]any
}

func (f *readFixture) notices() map[string][]notice {
	f.t.Helper()
	rows, err := f.pool.Query(context.Background(), `
		SELECT u.username, n.kind, n.title, coalesce(n.body,''), coalesce(n.link,''), n.payload
		FROM notifications n JOIN users u ON u.id = n.user_id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string][]notice{}
	for rows.Next() {
		var name string
		var n notice
		if err := rows.Scan(&name, &n.Kind, &n.Title, &n.Body, &n.Link, &n.Payload); err != nil {
			f.t.Fatal(err)
		}
		out[name] = append(out[name], n)
	}
	return out
}

// Confirmed, the cascade makes the cube's public decks private, drops their pins and
// the cube's, and leaves each affected user exactly one notification.
func TestCubePrivateCascade(t *testing.T) {
	f := cascadeFixture(t)
	wait := f.revalidations()
	w := f.do(http.MethodPut, "cubeowner", cubeVisibilityPath(f.pubCube), visibilityBody(false, true))
	if w.Code != http.StatusOK {
		t.Fatalf("confirmed: %d %s", w.Code, w.Body)
	}
	var resp struct {
		Cube   domain.Cube
		Impact store.CubePrivacyImpact
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Cube.ID != f.pubCube.ID || resp.Cube.IsPublic || resp.Impact.UsersNotified != 3 {
		t.Errorf("response: %s", w.Body)
	}

	if f.cubePublic(f.pubCube.ID) || f.deckPublic(f.pubInPub.ID) || f.deckPublic(f.privInPub.ID) {
		t.Error("cube or its decks still public")
	}
	if !f.deckPublic(f.pubDeck.ID) || f.count(`SELECT count(*) FROM profile_pinned_decks WHERE decklist_id=$1`, f.pubDeck.ID) != 1 {
		t.Error("the cascade touched a standalone deck or its pin")
	}
	if n := f.count(`SELECT count(*) FROM profile_pinned_decks WHERE decklist_id=$1`, f.pubInPub.ID) +
		f.count(`SELECT count(*) FROM profile_pinned_cubes WHERE cube_id=$1`, f.pubCube.ID); n != 0 {
		t.Errorf("%d pins survived", n)
	}

	got := f.notices()
	names := make([]string, 0, len(got))
	for name, ns := range got {
		names = append(names, name)
		if len(ns) != 1 {
			t.Errorf("%s got %d notifications, want 1", name, len(ns))
		}
		if !strings.Contains(ns[0].Title, `"Public"`) || ns[0].Payload["cube_id"] != f.pubCube.ID.String() {
			t.Errorf("%s: %+v", name, ns[0])
		}
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "cubeowner,deckuser,member" {
		t.Fatalf("notified %v", names)
	}
	deck := got["deckuser"][0]
	if deck.Kind != "pin_removed" || deck.Link != "/decks/"+f.pubInPub.ID.String() ||
		!strings.Contains(deck.Body, `"deck"`) || !strings.Contains(deck.Body, "pinned deck") {
		t.Errorf("deck owner's notice: %+v", deck)
	}
	member := got["member"][0]
	if member.Kind != "pin_removed" || member.Link != "/cube/"+f.pubCube.ID.String() ||
		!strings.Contains(member.Body, "pinned cubes") {
		t.Errorf("member's notice: %+v", member)
	}

	paths := wait("/deckuser", "/member", "/cubeowner")
	for _, p := range []string{"/deckuser", "/member", "/cubeowner", "/decks/" + f.pubInPub.ID.String()} {
		if !contains(paths, p) {
			t.Errorf("%s not revalidated: %v", p, paths)
		}
	}

	// Back to public changes only the cube.
	w = f.do(http.MethodPut, "cubeowner", cubeVisibilityPath(f.pubCube), visibilityBody(true))
	if w.Code != http.StatusOK || !f.cubePublic(f.pubCube.ID) {
		t.Fatalf("public again: %d %s", w.Code, w.Body)
	}
	if f.deckPublic(f.pubInPub.ID) || f.count(`SELECT count(*) FROM notifications`) != 3 {
		t.Error("going public touched more than the cube")
	}
}

// A deck owner who isn't a member of the cube can't open it once private, so their
// notice links to their deck; with no pins, it is deck_made_private.
func TestCubePrivateNoticeWithoutPins(t *testing.T) {
	f := newReadFixture(t)
	w := f.do(http.MethodPut, "admin", cubeVisibilityPath(f.pubCube), visibilityBody(false, true))
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	got := f.notices()
	if len(got) != 1 || len(got["deckuser"]) != 1 {
		t.Fatalf("notices: %+v", got)
	}
	if n := got["deckuser"][0]; n.Kind != "deck_made_private" || n.Link != "/decks/"+f.pubInPub.ID.String() {
		t.Errorf("notice: %+v", n)
	}
}

// With nothing to cascade, a cube goes private without confirmation.
func TestCubePrivateWithoutImpact(t *testing.T) {
	f := newReadFixture(t)
	if w := f.do(http.MethodPut, "cubeowner", cubeVisibilityPath(f.privCube), visibilityBody(true)); w.Code != http.StatusOK {
		t.Fatalf("public: %d %s", w.Code, w.Body)
	}
	w := f.do(http.MethodPut, "cubeowner", cubeVisibilityPath(f.privCube), visibilityBody(false))
	if w.Code != http.StatusOK || f.cubePublic(f.privCube.ID) {
		t.Fatalf("private, no impact: %d %s", w.Code, w.Body)
	}
	if f.count(`SELECT count(*) FROM notifications`) != 0 {
		t.Error("notified with nothing changed")
	}
}

func TestCubeVisibilityPermissions(t *testing.T) {
	f := newReadFixture(t)
	for _, tc := range []struct {
		viewer string
		cube   *domain.Cube
		want   int
	}{
		{"", f.privCube, http.StatusUnauthorized},
		{"outsider", f.privCube, http.StatusNotFound},
		{"outsider", f.pubCube, http.StatusForbidden},
		{"member", f.privCube, http.StatusForbidden},
		{"admin", f.privCube, http.StatusOK},
		{"cubeowner", f.privCube, http.StatusOK},
	} {
		w := f.do(http.MethodPut, tc.viewer, cubeVisibilityPath(tc.cube), visibilityBody(false))
		if w.Code != tc.want {
			t.Errorf("%q on %s: %d, want %d: %s", tc.viewer, tc.cube.Name, w.Code, tc.want, w.Body)
		}
	}
	w := f.do(http.MethodPut, "admin", "/api/cubes/"+uuid.NewString()+"/visibility", visibilityBody(false))
	if w.Code != http.StatusNotFound {
		t.Errorf("admin on an unknown cube: %d, want 404", w.Code)
	}
}

// New cubes are public unless the creator says otherwise (D2).
func TestCreateCubeVisibility(t *testing.T) {
	f := newReadFixture(t)
	for body, want := range map[string]bool{
		`{"name":"default"}`:                   true,
		`{"name":"private","is_public":false}`: false,
		`{"name":"public","is_public":true}`:   true,
	} {
		w := f.do(http.MethodPost, "outsider", "/api/cubes", body)
		var resp struct{ Cube domain.Cube }
		if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &resp) != nil {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
		if resp.Cube.IsPublic != want || f.cubePublic(resp.Cube.ID) != want {
			t.Errorf("%s: is_public %v, want %v", body, resp.Cube.IsPublic, want)
		}
	}
}

// Removing a member drops their pin of the cube (I3), and leaves their decks — and
// the tags filing them under the cube — alone.
func TestRemoveMemberDropsCubePinKeepsDecks(t *testing.T) {
	f := newReadFixture(t)
	member := f.user("member")
	f.exec(`INSERT INTO profile_pinned_cubes (user_id, cube_id, position) VALUES ($1,$2,0)`, member, f.privCube.ID)
	f.exec(`INSERT INTO profile_pinned_cubes (user_id, cube_id, position) VALUES ($1,$2,1)`, member, f.pubCube.ID)
	d := f.deck(member, false, f.privCube)

	w := f.do(http.MethodDelete, "cubeowner", "/api/cubes/"+f.privCube.ID.String()+"/members/"+member.String(), "")
	if w.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	if n := f.count(`SELECT count(*) FROM profile_pinned_cubes WHERE user_id=$1 AND cube_id=$2`, member, f.privCube.ID); n != 0 {
		t.Error("pin of the cube survived")
	}
	if n := f.count(`SELECT count(*) FROM profile_pinned_cubes WHERE user_id=$1`, member); n != 1 {
		t.Errorf("other pins: %d, want 1", n)
	}
	got, err := f.st.GetDecklist(context.Background(), d.ID)
	if err != nil {
		t.Fatalf("deck gone: %v", err)
	}
	if got.UserID != member || !contains(got.Tags, f.privCube.DeckTag) {
		t.Errorf("deck changed: owner %s tags %v", got.UserID, got.Tags)
	}
}
