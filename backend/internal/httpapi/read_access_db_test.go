package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/analytics"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/auth"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/scryfall"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/testdb"
)

// readFixture drives the optional-auth tier through the real router and database:
// a public and a private cube, each with a card in its pool and an analytics run, and
// decks of every privacy, owned by a user who is in no cube.
type readFixture struct {
	t                   *testing.T
	st                  *store.Store
	pool                *pgxpool.Pool
	h                   http.Handler
	pubCube, privCube   *domain.Cube
	slug                string
	cardID              uuid.UUID
	sessions            map[string]string // viewer name -> raw session token
	pubDeck, privDeck   *domain.Decklist  // standalone
	privInPub, pubInPub *domain.Decklist  // filed under the public cube
	privInPriv          *domain.Decklist  // filed under the private cube
}

func newReadFixture(t *testing.T) *readFixture {
	t.Helper()
	ctx := context.Background()
	pool := testdb.Pool(t)
	st := store.New(pool)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC}
	f := &readFixture{t: t, st: st, pool: pool, h: New(st, cfg, nil, nil, nil).Router(), sessions: map[string]string{}}

	users := map[string]*domain.User{}
	for _, name := range []string{"cubeowner", "member", "outsider", "admin", "deckuser"} {
		role := domain.RoleUser
		if name == "admin" {
			role = domain.RoleAdmin
		}
		u := &domain.User{Username: name, DisplayName: name, Role: role}
		if err := st.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		users[name] = u
		raw, hash, err := auth.GenerateToken()
		if err != nil {
			t.Fatal(err)
		}
		if err := st.CreateSession(ctx, &domain.Session{ID: hash, UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		f.sessions[name] = raw
	}

	f.cardID = uuid.New()
	if err := st.UpsertCard(ctx, &domain.Card{ScryfallID: f.cardID, Name: "Island", Raw: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	f.pubCube = &domain.Cube{Name: "Public", OwnerID: &users["cubeowner"].ID}
	f.privCube = &domain.Cube{Name: "Private", OwnerID: &users["cubeowner"].ID}
	for _, c := range []*domain.Cube{f.pubCube, f.privCube} {
		if err := st.CreateCube(ctx, c); err != nil {
			t.Fatal(err)
		}
		if _, err := st.SyncCubeCards(ctx, c.ID, []store.PoolCard{{CardID: f.cardID, Quantity: 1}}); err != nil {
			t.Fatal(err)
		}
		run, err := st.CreateAnalyticsRun(ctx, c.ID, "test")
		if err != nil {
			t.Fatal(err)
		}
		if err := st.FinalizeEmptyRun(ctx, run, c.ID); err != nil {
			t.Fatal(err)
		}
	}
	f.exec(`UPDATE cubes SET is_public = (id = $1)`, f.pubCube.ID)
	f.exec(`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2)`, f.privCube.ID, users["member"].ID)
	if err := pool.QueryRow(ctx, `SELECT slug FROM cards WHERE scryfall_id=$1`, f.cardID).Scan(&f.slug); err != nil {
		t.Fatal(err)
	}

	owner := users["deckuser"].ID
	f.pubDeck = f.deck(owner, true)
	f.privDeck = f.deck(owner, false)
	f.privInPub = f.deck(owner, false, f.pubCube)
	f.pubInPub = f.deck(owner, true, f.pubCube)
	f.privInPriv = f.deck(owner, false, f.privCube)
	return f
}

func (f *readFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *readFixture) deck(owner uuid.UUID, public bool, cubes ...*domain.Cube) *domain.Decklist {
	f.t.Helper()
	d := &domain.Decklist{UserID: owner, Name: "deck", DecklistRaw: "1 Island", Status: domain.StatusActive,
		PlayedAt: ptr(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}
	for _, c := range cubes {
		d.Tags = append(d.Tags, c.DeckTag)
	}
	cards := []domain.DecklistCard{{CardID: &f.cardID, CardName: "Island", Quantity: 1, IsResolved: true, Board: domain.BoardMain}}
	if err := f.st.CreateDecklist(context.Background(), d, cards, nil); err != nil {
		f.t.Fatal(err)
	}
	f.exec(`UPDATE decklists SET is_public=$2 WHERE id=$1`, d.ID, public)
	return d
}

// get serves a GET as the named viewer ("" for signed out).
func (f *readFixture) get(viewer, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if viewer != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	return w
}

func cubeReadPaths(cubeID uuid.UUID, slug string, cardID uuid.UUID) []string {
	id, q := cubeID.String(), "?cube="+cubeID.String()
	return []string{
		"/api/cubes/" + id,
		"/api/cubes/" + id + "/cards",
		"/api/cubes/" + id + "/combos",
		"/api/decklists" + q,
		"/api/analytics/overview" + q,
		"/api/analytics/colors" + q,
		"/api/analytics/color-trend" + q,
		"/api/analytics/cards" + q,
		"/api/analytics/pairs" + q + "&card=" + cardID.String(),
		"/api/cards/" + slug + q,
	}
}

func TestCubeReadsSignedOut(t *testing.T) {
	f := newReadFixture(t)
	for _, tc := range []struct {
		cube *domain.Cube
		want int
	}{{f.pubCube, http.StatusOK}, {f.privCube, http.StatusNotFound}} {
		for _, path := range cubeReadPaths(tc.cube.ID, f.slug, f.cardID) {
			if w := f.get("", path); w.Code != tc.want {
				t.Errorf("signed out %s (%s): %d, want %d: %s", path, tc.cube.Name, w.Code, tc.want, w.Body)
			}
		}
	}
	// The private cube still opens to its members.
	for _, path := range cubeReadPaths(f.privCube.ID, f.slug, f.cardID) {
		if w := f.get("member", path); w.Code != http.StatusOK {
			t.Errorf("member %s: %d: %s", path, w.Code, w.Body)
		}
		if w := f.get("outsider", path); w.Code != http.StatusNotFound {
			t.Errorf("outsider %s: %d, want 404", path, w.Code)
		}
	}
}

func TestDeckReadsByViewer(t *testing.T) {
	f := newReadFixture(t)
	viewers := []string{"", "outsider", "member", "deckuser", "admin"}
	cases := []struct {
		name string
		deck *domain.Decklist
		ok   map[string]bool
	}{
		{"public", f.pubDeck, map[string]bool{"": true, "outsider": true, "member": true, "deckuser": true, "admin": true}},
		{"private standalone", f.privDeck, map[string]bool{"deckuser": true, "admin": true}},
		{"private in private cube", f.privInPriv, map[string]bool{"member": true, "deckuser": true, "admin": true}},
		{"private in public cube", f.privInPub, map[string]bool{"deckuser": true, "admin": true}},
	}
	for _, tc := range cases {
		for _, v := range viewers {
			want := http.StatusNotFound
			if tc.ok[v] {
				want = http.StatusOK
			}
			if w := f.get(v, "/api/decklists/"+tc.deck.ID.String()); w.Code != want {
				t.Errorf("%s as %q: %d, want %d", tc.name, v, w.Code, want)
			}
		}
	}
}

// A public cube's deck list and card page leave out its private decks for anyone who
// can't read them, and a deck's collections never name a cube the viewer can't read.
func TestListingsFilterUnreadableDecks(t *testing.T) {
	f := newReadFixture(t)
	listIDs := func(viewer string) map[uuid.UUID]bool {
		var items []struct {
			Decklist    domain.Decklist    `json:"decklist"`
			Collections []store.Collection `json:"collections"`
		}
		w := f.get(viewer, "/api/decklists?cube="+f.pubCube.ID.String())
		if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
			t.Fatalf("%s: %v: %s", viewer, err, w.Body)
		}
		out := map[uuid.UUID]bool{}
		for _, it := range items {
			out[it.Decklist.ID] = true
			if len(it.Collections) != 1 || it.Collections[0].ID != f.pubCube.ID {
				t.Errorf("%q: collections %+v", viewer, it.Collections)
			}
		}
		return out
	}
	if got := listIDs(""); !got[f.pubInPub.ID] || got[f.privInPub.ID] || len(got) != 1 {
		t.Errorf("signed out listing: %v", got)
	}
	if got := listIDs("deckuser"); !got[f.pubInPub.ID] || !got[f.privInPub.ID] {
		t.Errorf("owner listing: %v", got)
	}

	var card CardDetail
	w := f.get("", "/api/cards/"+f.slug+"?cube="+f.pubCube.ID.String())
	if err := json.Unmarshal(w.Body.Bytes(), &card); err != nil {
		t.Fatal(err)
	}
	if len(card.Decks) != 1 || card.Decks[0].ID != f.pubInPub.ID {
		t.Errorf("signed out card page decks: %+v", card.Decks)
	}

	// A public deck also filed under the private cube (the cascade ticket will make
	// that impossible; reads must not leak it regardless).
	f.exec(`UPDATE decklists SET tags = tags || $2::text WHERE id=$1`, f.pubInPub.ID, f.privCube.DeckTag)
	var view struct {
		Collections []store.Collection `json:"collections"`
	}
	for viewer, want := range map[string]int{"": 1, "outsider": 1, "member": 2, "admin": 2} {
		w := f.get(viewer, "/api/decklists/"+f.pubInPub.ID.String())
		if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		if len(view.Collections) != want {
			t.Errorf("deck view as %q: collections %+v, want %d", viewer, view.Collections, want)
		}
	}
}

// Writes stay behind requireAuth: the optional tier only reads.
func TestWritesStillRequireAuth(t *testing.T) {
	f := newReadFixture(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPatch, "/api/cubes/" + f.pubCube.ID.String()},
		{http.MethodDelete, "/api/decklists/" + f.pubDeck.ID.String()},
		{http.MethodPost, "/api/decklists"},
	} {
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s signed out: %d, want 401", tc.method, tc.path, w.Code)
		}
	}
}

// The member list is as readable as the cube (PWS-140 D17).
func TestCubeMembersFollowCubeReadRule(t *testing.T) {
	f := newReadFixture(t)
	for _, tc := range []struct {
		viewer string
		cube   *domain.Cube
		want   int
	}{
		{"", f.pubCube, http.StatusOK},
		{"outsider", f.pubCube, http.StatusOK},
		{"", f.privCube, http.StatusNotFound},
		{"outsider", f.privCube, http.StatusNotFound},
		{"deckuser", f.privCube, http.StatusNotFound},
		{"member", f.privCube, http.StatusOK},
		{"cubeowner", f.privCube, http.StatusOK},
		{"admin", f.privCube, http.StatusOK},
	} {
		if w := f.get(tc.viewer, "/api/cubes/"+tc.cube.ID.String()+"/members"); w.Code != tc.want {
			t.Errorf("%q on %s cube: %d, want %d: %s", tc.viewer, tc.cube.Name, w.Code, tc.want, w.Body)
		}
	}
}

// A public cube opens its pages and member list, not its membership: a non-member
// still can't file a deck under it. They can read the cube, so they are told why
// (403 not_member) rather than 404.
func TestPublicCubeKeepsMembershipGates(t *testing.T) {
	f := newReadFixture(t)
	body := `{"cube_id":"` + f.pubCube.ID.String() + `","name":"x","decklist_raw":"1 Island"}`
	req := httptest.NewRequest(http.MethodPost, "/api/decklists", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions["outsider"]})
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"not_member"`) {
		t.Errorf("outsider filing into a public cube: %d, want 403 not_member: %s", w.Code, w.Body)
	}
}

// fakeScryfall answers every lookup with "not found" and counts the collection calls,
// so a test can tell a pool resolution (no call) from a Scryfall-only one.
func fakeScryfall(t *testing.T) (*scryfall.Client, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r) // the search fallback: a miss
			return
		}
		calls.Add(1)
		_, _ = w.Write([]byte(`{"data":[],"not_found":[]}`))
	}))
	t.Cleanup(srv.Close)
	return scryfall.NewWithBaseURL(srv.URL, "test", 0), &calls
}

// infer posts "1 Island" to /decklists/<endpoint> as the named viewer ("" for signed
// out), with cubeID as cube_id ("" omits it). The resolver's Scryfall is fakeScryfall.
func (f *readFixture) infer(endpoint, viewer, cubeID string, scry *scryfall.Client) *httptest.ResponseRecorder {
	f.t.Helper()
	h := New(f.st, config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC},
		decklist.NewResolver(f.st, scry), nil, nil).Router()
	body := `{"decklist_raw":"1 Island"}`
	if cubeID != "" {
		body = `{"cube_id":"` + cubeID + `","decklist_raw":"1 Island"}`
	}
	req := httptest.NewRequest(http.MethodPost, "/api/decklists/"+endpoint, strings.NewReader(body))
	if viewer != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

// comboOnIsland gives each cube a one-piece combo on the pool card, so any combo in
// a response says which cube's combos it read.
func (f *readFixture) comboOnIsland() {
	f.t.Helper()
	f.exec(`WITH c AS (INSERT INTO combos (cube_id, name) SELECT id, name FROM cubes RETURNING id)
		INSERT INTO combo_cards (combo_id, card_id) SELECT id, $1 FROM c`, f.cardID)
}

type inferResult struct {
	Resolved   []string          `json:"resolved"`
	Unresolved []string          `json:"unresolved"`
	Combos     []store.ComboView `json:"combos"`
}

// infer-colors exposes nothing stored, so it has no object check (PWS-140 D15/D16): a
// readable cube's pool resolves first; an unreadable cube is treated as no cube —
// Scryfall only — rather than 404ing. Signed out is still 401 (tier). It carries no
// combos field at all: combos are stored, so only infer-combos may expose them.
func TestInferColorsHasNoObjectCheck(t *testing.T) {
	f := newReadFixture(t)
	f.comboOnIsland()
	priv, pub := f.privCube.ID.String(), f.pubCube.ID.String()
	for _, tc := range []struct {
		viewer, cube string
		want         int
		pool         bool // resolved from the cube's pool
	}{
		{"", "", http.StatusUnauthorized, false},
		{"", pub, http.StatusUnauthorized, false},
		{"outsider", "", http.StatusOK, false},
		{"outsider", priv, http.StatusOK, false},
		{"deckuser", priv, http.StatusOK, false},
		{"outsider", pub, http.StatusOK, true},
		{"member", priv, http.StatusOK, true},
		{"cubeowner", priv, http.StatusOK, true},
		{"admin", priv, http.StatusOK, true},
	} {
		scry, calls := fakeScryfall(t)
		w := f.infer("infer-colors", tc.viewer, tc.cube, scry)
		if w.Code != tc.want {
			t.Errorf("%q cube %q: %d, want %d: %s", tc.viewer, tc.cube, w.Code, tc.want, w.Body)
			continue
		}
		if w.Code != http.StatusOK {
			continue
		}
		var got inferResult
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["combos"]; ok {
			t.Errorf("%q cube %q: response carries combos: %s", tc.viewer, tc.cube, w.Body)
		}
		if tc.pool {
			if len(got.Resolved) != 1 || calls.Load() != 0 {
				t.Errorf("%q cube %q: want a pool resolution, got %+v (%d Scryfall calls)",
					tc.viewer, tc.cube, got, calls.Load())
			}
		} else if len(got.Resolved) != 0 || calls.Load() == 0 {
			t.Errorf("%q cube %q: want Scryfall-only, got %s (%d Scryfall calls)",
				tc.viewer, tc.cube, w.Body, calls.Load())
		}
	}
}

// infer-combos exposes the cube's combos, so it takes the cube read rule: a private
// cube's ID gets a non-member 404; a public cube opens to any signed-in user.
func TestInferCombosCubeReadRule(t *testing.T) {
	f := newReadFixture(t)
	f.comboOnIsland()
	for _, tc := range []struct {
		viewer string
		cube   *domain.Cube
		want   int
	}{
		{"", f.privCube, http.StatusUnauthorized},
		{"", f.pubCube, http.StatusUnauthorized},
		{"outsider", f.privCube, http.StatusNotFound},
		{"deckuser", f.privCube, http.StatusNotFound},
		{"member", f.privCube, http.StatusOK},
		{"cubeowner", f.privCube, http.StatusOK},
		{"admin", f.privCube, http.StatusOK},
		{"outsider", f.pubCube, http.StatusOK},
		{"member", f.pubCube, http.StatusOK},
	} {
		scry, _ := fakeScryfall(t)
		w := f.infer("infer-combos", tc.viewer, tc.cube.ID.String(), scry)
		if w.Code != tc.want {
			t.Errorf("%q on %s cube: %d, want %d: %s", tc.viewer, tc.cube.Name, w.Code, tc.want, w.Body)
			continue
		}
		if w.Code == http.StatusOK {
			var got inferResult
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Combos) != 1 ||
				got.Combos[0].CubeID != tc.cube.ID {
				t.Errorf("%q on %s cube: combos %s", tc.viewer, tc.cube.Name, w.Body)
			}
		}
	}
}

// A cube ID that doesn't exist is a 404 for every signed-in caller, admins included:
// the admin bypass reads any cube, not a made-up one.
func TestInferCombosUnknownCube(t *testing.T) {
	f := newReadFixture(t)
	for _, viewer := range []string{"outsider", "member", "admin"} {
		scry, _ := fakeScryfall(t)
		if w := f.infer("infer-combos", viewer, uuid.NewString(), scry); w.Code != http.StatusNotFound {
			t.Errorf("%q on unknown cube: %d, want 404: %s", viewer, w.Code, w.Body)
		}
	}
}

// A card's own data is public: without ?cube= its page answers anyone, signed out
// included, with no deck or stat section (PWS-140 D15).
func TestCardWithoutCube(t *testing.T) {
	f := newReadFixture(t)
	for _, viewer := range []string{"", "outsider", "member"} {
		w := f.get(viewer, "/api/cards/"+f.slug)
		if w.Code != http.StatusOK {
			t.Errorf("%q: %d: %s", viewer, w.Code, w.Body)
			continue
		}
		var card CardDetail
		if err := json.Unmarshal(w.Body.Bytes(), &card); err != nil {
			t.Fatal(err)
		}
		if card.Card.ScryfallID != f.cardID || card.CubeID != uuid.Nil || card.InPool ||
			len(card.Decks) != 0 || card.Stat != nil || len(card.Pairs) != 0 {
			t.Errorf("%q: %+v", viewer, card)
		}
	}
	if w := f.get("", "/api/cards/no-such-card"); w.Code != http.StatusNotFound {
		t.Errorf("unknown slug: %d, want 404", w.Code)
	}
}

// Invariant I4 (PWS-140 §C2): a cube's aggregates count every filed deck whatever its
// is_public, while listings still hide the private ones. The public cube holds one
// public and one private filed deck.
func TestAnalyticsCountPrivateFiledDecks(t *testing.T) {
	f := newReadFixture(t)
	ctx := context.Background()
	if err := analytics.NewEngine(f.st, config.Config{}).Recompute(ctx, f.pubCube.ID, "test"); err != nil {
		t.Fatal(err)
	}
	run, err := f.st.GetCurrentRun(ctx, f.pubCube.ID)
	if err != nil {
		t.Fatal(err)
	}
	if run.DecksIncluded != 2 {
		t.Errorf("decks_included = %d, want 2", run.DecksIncluded)
	}

	w := f.get("", "/api/analytics/overview?cube="+f.pubCube.ID.String())
	if w.Code != http.StatusOK {
		t.Fatalf("signed out overview: %d: %s", w.Code, w.Body)
	}
	var overview struct {
		Meta store.MetaSnapshot `json:"meta"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if overview.Meta.TotalDecks != 2 {
		t.Errorf("signed out total_decks = %d, want 2", overview.Meta.TotalDecks)
	}

	var items []struct {
		Decklist domain.Decklist `json:"decklist"`
	}
	w = f.get("", "/api/decklists?cube="+f.pubCube.ID.String())
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	if len(items) != 1 || items[0].Decklist.ID != f.pubInPub.ID {
		t.Errorf("signed out listing: %+v, want only the public deck", items)
	}
}
