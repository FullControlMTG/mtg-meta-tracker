package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// filingFixture is readFixture plus non-basic pools, so the pool check has something
// to refuse: the public cube holds one Lightning Bolt; the private one two Bolts and
// a Brainstorm. "member" is in both; "outsider" in neither. Scryfall knows nothing,
// so a name outside the first chosen pool comes back unresolved.
type filingFixture struct {
	*readFixture
	api            http.Handler
	users          map[string]uuid.UUID
	bolt, brainstm uuid.UUID
}

func newFilingFixture(t *testing.T) *filingFixture {
	t.Helper()
	f := &filingFixture{readFixture: newReadFixture(t), users: map[string]uuid.UUID{}}
	ctx := context.Background()
	scry, _ := fakeScryfall(t)
	f.api = New(f.st, config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC},
		decklist.NewResolver(f.st, scry), nil, nil).Router()
	rows, err := f.pool.Query(ctx, `SELECT username, id FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		var id uuid.UUID
		if err := rows.Scan(&name, &id); err != nil {
			t.Fatal(err)
		}
		f.users[name] = id
	}
	rows.Close()

	f.bolt, f.brainstm = uuid.New(), uuid.New()
	for id, name := range map[uuid.UUID]string{f.bolt: "Lightning Bolt", f.brainstm: "Brainstorm"} {
		if err := f.st.UpsertCard(ctx, &domain.Card{ScryfallID: id, Name: name, Raw: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
	}
	pools := map[*domain.Cube][]store.PoolCard{
		f.pubCube:  {{CardID: f.cardID, Quantity: 1}, {CardID: f.bolt, Quantity: 1}},
		f.privCube: {{CardID: f.cardID, Quantity: 1}, {CardID: f.bolt, Quantity: 2}, {CardID: f.brainstm, Quantity: 1}},
	}
	for c, p := range pools {
		if _, err := f.st.SyncCubeCards(ctx, c.ID, p); err != nil {
			t.Fatal(err)
		}
	}
	f.exec(`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2)`, f.pubCube.ID, f.users["member"])
	return f
}

// send serves a request as the named viewer ("" for signed out) and decodes the
// response body into out, when given.
func (f *filingFixture) send(viewer, method, path, body string, out any) *httptest.ResponseRecorder {
	f.t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if viewer != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
	}
	w := httptest.NewRecorder()
	f.api.ServeHTTP(w, req)
	if out != nil && w.Code < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w
}

// structuredErr is the §C3 error body.
type structuredErr struct {
	Code    string          `json:"code"`
	Details json.RawMessage `json:"details"`
}

func (f *filingFixture) wantErr(w *httptest.ResponseRecorder, status int, code string) json.RawMessage {
	f.t.Helper()
	var e structuredErr
	if w.Code != status {
		f.t.Fatalf("status %d, want %d: %s", w.Code, status, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e.Code != code {
		f.t.Fatalf("code %q, want %q: %s", e.Code, code, w.Body)
	}
	return e.Details
}

func (f *filingFixture) deckCount(owner string) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM decklists WHERE user_id=$1`, f.users[owner]).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

type deckView struct {
	Decklist    domain.Decklist    `json:"decklist"`
	Collections []store.Collection `json:"collections"`
}

func createBody(name, list string, extra string) string {
	b := `{"name":"` + name + `","decklist_raw":"` + list + `"`
	if extra != "" {
		b += "," + extra
	}
	return b + "}"
}

func TestCreateStandaloneDeck(t *testing.T) {
	f := newFilingFixture(t)
	var v deckView
	w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("Solo", `1 Lightning Bolt\n4 Island`, ""), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if !v.Decklist.IsPublic || len(v.Decklist.Tags) != 0 || v.Decklist.CubeID != nil || len(v.Collections) != 0 {
		t.Errorf("standalone deck: %+v, collections %+v", v.Decklist, v.Collections)
	}
	if v.Decklist.Format == nil || *v.Decklist.Format != domain.FormatLimited {
		t.Errorf("format %v, want limited", v.Decklist.Format)
	}

	// Signed out, the user's listing shows only their public decks, newest edit first.
	var items []deckView
	path := "/api/decklists?user=" + f.users["deckuser"].String()
	f.send("", http.MethodGet, path+"&sort=updated&limit=10", "", &items)
	if len(items) == 0 || items[0].Decklist.ID != v.Decklist.ID {
		t.Fatalf("latest deck first: %+v", items)
	}
	for _, it := range items {
		if !it.Decklist.IsPublic {
			t.Errorf("signed out listing shows private deck %s", it.Decklist.ID)
		}
	}
	f.send("", http.MethodGet, path+"&limit=1", "", &items)
	if len(items) != 1 {
		t.Errorf("limit=1: %d items", len(items))
	}
	f.send("deckuser", http.MethodGet, path, "", &items)
	if len(items) != 6 { // the fixture's five plus this one
		t.Errorf("owner's own listing: %d items, want 6", len(items))
	}
	for _, bad := range []string{"/api/decklists", path + "&limit=0", path + "&limit=201", path + "&sort=name"} {
		if w := f.send("", http.MethodGet, bad, "", nil); w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, w.Code)
		}
	}
}

func TestFilingRequiresOwnerMembership(t *testing.T) {
	f := newFilingFixture(t)
	body := createBody("x", `1 Lightning Bolt`, `"collection_ids":["`+f.pubCube.ID.String()+`"]`)
	details := f.wantErr(f.send("outsider", http.MethodPost, "/api/decklists", body, nil),
		http.StatusForbidden, "not_member")
	if !strings.Contains(string(details), f.pubCube.ID.String()) {
		t.Errorf("details %s lack the cube id", details)
	}
	// A cube the caller can't even read stays a 404.
	body = createBody("x", `1 Lightning Bolt`, `"is_public":false,"collection_ids":["`+f.privCube.ID.String()+`"]`)
	if w := f.send("outsider", http.MethodPost, "/api/decklists", body, nil); w.Code != http.StatusNotFound {
		t.Errorf("private cube: %d, want 404", w.Code)
	}
	if n := f.deckCount("outsider"); n != 0 {
		t.Errorf("%d decks saved", n)
	}
	// Admins bypass.
	body = createBody("x", `1 Lightning Bolt`, `"cube_id":"`+f.pubCube.ID.String()+`"`)
	if w := f.send("admin", http.MethodPost, "/api/decklists", body, nil); w.Code != http.StatusCreated {
		t.Errorf("admin: %d %s", w.Code, w.Body)
	}
}

func TestFilingPoolSubset(t *testing.T) {
	f := newFilingFixture(t)
	both := `"is_public":false,"collection_ids":["` + f.privCube.ID.String() + `","` + f.pubCube.ID.String() + `"]`
	// Resolved against the private pool (first chosen); passes it, fails the public one.
	details := f.wantErr(f.send("member", http.MethodPost, "/api/decklists",
		createBody("x", `2 Lightning Bolt\n1 Brainstorm\n5 Island\n\nMaybeboard\n1 Counterspell`, both), nil),
		http.StatusUnprocessableEntity, "not_in_pool")
	var got struct {
		CubeID uuid.UUID             `json:"cube_id"`
		Cards  []store.PoolViolation `json:"cards"`
	}
	if err := json.Unmarshal(details, &got); err != nil {
		t.Fatal(err)
	}
	want := []store.PoolViolation{
		{Name: "Lightning Bolt", Reason: store.PoolQuantity, Requested: 2, Available: 1},
		{Name: "Brainstorm", Reason: store.PoolMissing, Requested: 1},
	}
	if got.CubeID != f.pubCube.ID || !reflect.DeepEqual(got.Cards, want) {
		t.Errorf("violations %+v, want %+v in the public cube", got, want)
	}

	pub := `"collection_ids":["` + f.pubCube.ID.String() + `"]`
	details = f.wantErr(f.send("member", http.MethodPost, "/api/decklists",
		createBody("x", `1 Lightning Bolt\n1 Mystery Card`, pub), nil),
		http.StatusUnprocessableEntity, "not_in_pool")
	if !strings.Contains(string(details), `"reason":"unresolved"`) {
		t.Errorf("unresolved card: %s", details)
	}
	if n := f.deckCount("member"); n != 0 {
		t.Errorf("%d decks saved", n)
	}

	var v deckView
	if w := f.send("member", http.MethodPost, "/api/decklists",
		createBody("ok", `1 Lightning Bolt\n12 Island\n\nMaybeboard\n1 Mystery Card`, pub), &v); w.Code != http.StatusCreated {
		t.Fatalf("subset deck: %d %s", w.Code, w.Body)
	}
	if len(v.Collections) != 1 || v.Collections[0].ID != f.pubCube.ID {
		t.Errorf("collections %+v", v.Collections)
	}
}

func TestFilingPrivacyConflict(t *testing.T) {
	f := newFilingFixture(t)
	priv := `"collection_ids":["` + f.privCube.ID.String() + `"]`
	details := f.wantErr(f.send("member", http.MethodPost, "/api/decklists", createBody("x", `1 Brainstorm`, priv), nil),
		http.StatusConflict, "privacy_conflict")
	if !strings.Contains(string(details), `"kind":"private_collection"`) || !strings.Contains(string(details), f.privCube.ID.String()) {
		t.Errorf("details %s", details)
	}
	if n := f.deckCount("member"); n != 0 {
		t.Errorf("%d decks saved", n)
	}
	if w := f.send("member", http.MethodPost, "/api/decklists",
		createBody("x", `1 Brainstorm`, `"is_public":false,`+priv), nil); w.Code != http.StatusCreated {
		t.Errorf("private deck: %d %s", w.Code, w.Body)
	}
}

// A cube owner may hand a deck to a member of their cube, and only to one.
func TestCreateAssignsOwnerWithinCube(t *testing.T) {
	f := newFilingFixture(t)
	pub := `"collection_ids":["` + f.pubCube.ID.String() + `"]`
	var v deckView
	body := createBody("x", `1 Lightning Bolt`, pub+`,"user_id":"`+f.users["member"].String()+`"`)
	if w := f.send("cubeowner", http.MethodPost, "/api/decklists", body, &v); w.Code != http.StatusCreated || v.Decklist.UserID != f.users["member"] {
		t.Fatalf("assign to member: %d %s", w.Code, w.Body)
	}
	body = createBody("x", `1 Lightning Bolt`, pub+`,"user_id":"`+f.users["outsider"].String()+`"`)
	if w := f.send("cubeowner", http.MethodPost, "/api/decklists", body, nil); w.Code != http.StatusBadRequest {
		t.Errorf("assign to non-member: %d, want 400", w.Code)
	}
	body = createBody("x", `1 Lightning Bolt`, `"user_id":"`+f.users["outsider"].String()+`"`)
	if w := f.send("member", http.MethodPost, "/api/decklists", body, nil); w.Code != http.StatusForbidden {
		t.Errorf("non-owner assigning a standalone deck: %d, want 403", w.Code)
	}
}

func TestPatchRefilesDeck(t *testing.T) {
	f := newFilingFixture(t)
	ctx := context.Background()
	// Filed under the public cube with an event tag; its list breaks the pool (two
	// Bolts), as a deck saved before the check existed could.
	d := &domain.Decklist{UserID: f.users["member"], Name: "old", DecklistRaw: "2 Lightning Bolt",
		Status: domain.StatusActive, IsPublic: true, Tags: []string{"event:fnm", f.pubCube.DeckTag},
		PlayedAt: ptr(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}
	cards := []domain.DecklistCard{{CardID: &f.bolt, CardName: "Lightning Bolt", Quantity: 2, IsResolved: true, Board: domain.BoardMain}}
	if err := f.st.CreateDecklist(ctx, d, cards, nil); err != nil {
		t.Fatal(err)
	}
	path := "/api/decklists/" + d.ID.String()
	patch := func(body string, out any) *httptest.ResponseRecorder {
		return f.send("member", http.MethodPatch, path, body, out)
	}

	// Grandfathered: an edit that touches neither its list nor its cubes isn't checked.
	if w := patch(`{"name":"renamed"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	// Keeping the same cubes is no refiling either.
	if w := patch(`{"collection_ids":["`+f.pubCube.ID.String()+`"]}`, nil); w.Code != http.StatusOK {
		t.Fatalf("same collections: %d %s", w.Code, w.Body)
	}
	// Editing the list of a deck in a cube re-runs the check; nothing is saved.
	f.wantErr(patch(`{"decklist_raw":"3 Lightning Bolt"}`, nil), http.StatusUnprocessableEntity, "not_in_pool")
	if got, _ := f.st.GetDecklist(ctx, d.ID); got.DecklistRaw != "2 Lightning Bolt" {
		t.Errorf("rejected list was saved: %q", got.DecklistRaw)
	}

	// Standalone: the event tag stays; the cube's recompute is queued.
	f.exec(`DELETE FROM jobs`)
	var v deckView
	if w := patch(`{"collection_ids":[]}`, &v); w.Code != http.StatusOK {
		t.Fatalf("unfile: %d %s", w.Code, w.Body)
	}
	if !reflect.DeepEqual(v.Decklist.Tags, []string{"event:fnm"}) || len(v.Collections) != 0 {
		t.Errorf("unfiled tags %v, collections %+v", v.Decklist.Tags, v.Collections)
	}
	var queued int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE type='recompute_analytics' AND payload->>'cube_id'=$1`,
		f.pubCube.ID.String()).Scan(&queued); err != nil || queued != 1 {
		t.Errorf("recompute for the removed cube: %d queued, err %v", queued, err)
	}
	// With no cube its list resolves against Scryfall alone (which knows nothing here).
	if w := patch(`{"decklist_raw":"3 Lightning Bolt"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("standalone list edit: %d %s", w.Code, w.Body)
	}

	// Filing it back is a new filing, checked against the pool: the saved list isn't
	// a subset...
	pub := `"collection_ids":["` + f.pubCube.ID.String() + `"]`
	f.wantErr(patch("{"+pub+"}", nil), http.StatusUnprocessableEntity, "not_in_pool")
	// ...but refiled with a new list, that list resolves against the cube and passes.
	if w := patch(`{`+pub+`,"decklist_raw":"1 Lightning Bolt"}`, &v); w.Code != http.StatusOK || len(v.Collections) != 1 {
		t.Fatalf("refile: %d %s", w.Code, w.Body)
	}
	// ...and for privacy: the deck is public, the cube private.
	f.wantErr(patch(`{"collection_ids":["`+f.privCube.ID.String()+`"]}`, nil), http.StatusConflict, "privacy_conflict")
	// The owner must be a member of what the deck is filed under.
	f.exec(`DELETE FROM cube_members WHERE cube_id=$1 AND user_id=$2`, f.pubCube.ID, f.users["member"])
	if w := patch(`{"collection_ids":[]}`, nil); w.Code != http.StatusOK {
		t.Fatalf("leave: %d %s", w.Code, w.Body)
	}
	f.wantErr(patch("{"+pub+"}", nil), http.StatusForbidden, "not_member")
}

// Replacing the collections can't drop a cube the caller no longer sees: the form
// never showed it to them, and membership changes never untag a deck (I3).
func TestPatchKeepsUnreadableCollections(t *testing.T) {
	f := newFilingFixture(t)
	// privInPriv belongs to deckuser, who isn't a member of the private cube.
	var v deckView
	if w := f.send("deckuser", http.MethodPatch, "/api/decklists/"+f.privInPriv.ID.String(),
		`{"collection_ids":[]}`, &v); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if !reflect.DeepEqual(v.Decklist.Tags, []string{f.privCube.DeckTag}) {
		t.Errorf("tags %v, want the private cube's kept", v.Decklist.Tags)
	}
}
