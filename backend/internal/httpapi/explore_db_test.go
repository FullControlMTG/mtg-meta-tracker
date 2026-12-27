package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

type exploreDeckJSON struct {
	engagementJSON
	User *struct {
		Username string `json:"username"`
	} `json:"user"`
}

type exploreCubeJSON struct {
	cubeEngagementJSON
	DeckCount *int `json:"deck_count"`
	CardCount *int `json:"card_count"`
	Owner     *struct {
		Username string `json:"username"`
	} `json:"owner"`
}

func (f *readFixture) exploreDecks(viewer, query string) []exploreDeckJSON {
	f.t.Helper()
	w := f.get(viewer, "/api/explore/decks"+query)
	if w.Code != http.StatusOK {
		f.t.Fatalf("explore decks %s as %q = %d %s", query, viewer, w.Code, w.Body)
	}
	var out []exploreDeckJSON
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		f.t.Fatalf("decode %s: %v", w.Body, err)
	}
	return out
}

func (f *readFixture) exploreCubes(viewer, query string) []exploreCubeJSON {
	f.t.Helper()
	w := f.get(viewer, "/api/explore/cubes"+query)
	if w.Code != http.StatusOK {
		f.t.Fatalf("explore cubes %s as %q = %d %s", query, viewer, w.Code, w.Body)
	}
	var out []exploreCubeJSON
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		f.t.Fatalf("decode %s: %v", w.Body, err)
	}
	return out
}

func deckIDs(items []exploreDeckJSON) []uuid.UUID {
	out := make([]uuid.UUID, len(items))
	for i, it := range items {
		out[i] = it.Decklist.ID
	}
	return out
}

func cubeIDs(items []exploreCubeJSON) []uuid.UUID {
	out := make([]uuid.UUID, len(items))
	for i, it := range items {
		out[i] = it.Cube.ID
	}
	return out
}

func sortedIDs(ids ...uuid.UUID) []uuid.UUID {
	out := append([]uuid.UUID(nil), ids...)
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

// publicCube adds a public cube owned by owner (nil for none).
func (f *readFixture) publicCube(name string, owner *uuid.UUID) *domain.Cube {
	f.t.Helper()
	c := &domain.Cube{Name: name, OwnerID: owner, IsPublic: true}
	if err := f.st.CreateCube(context.Background(), c); err != nil {
		f.t.Fatal(err)
	}
	return c
}

// engage gives an object stars and views straight from users, so ordering tests can
// set exact counts without a request per row.
func (f *readFixture) engage(table, fk string, id uuid.UUID, users ...string) {
	f.t.Helper()
	for _, u := range users {
		f.exec(`INSERT INTO `+table+` (`+fk+`, user_id) VALUES ($1, $2)`, id, f.user(u))
	}
}

func (f *readFixture) setCreated(table string, id uuid.UUID, at time.Time) {
	f.t.Helper()
	f.exec(`ALTER TABLE ` + table + ` DISABLE TRIGGER USER`)
	f.exec(`UPDATE `+table+` SET created_at=$2 WHERE id=$1`, id, at)
	f.exec(`ALTER TABLE ` + table + ` ENABLE TRIGGER USER`)
}

// D4: Explore lists public active decks and public cubes only, and a member, the
// cube owner, the deck owner or an admin sees exactly what a signed-out visitor does.
func TestExploreFiltersToPublic(t *testing.T) {
	f := newReadFixture(t)
	archived := f.deck(f.user("deckuser"), true)
	draft := f.deck(f.user("deckuser"), true)
	f.exec(`UPDATE decklists SET status=$2 WHERE id=$1`, archived.ID, domain.StatusArchived)
	f.exec(`UPDATE decklists SET status=$2 WHERE id=$1`, draft.ID, domain.StatusDraft)

	wantDecks := sortedIDs(f.pubDeck.ID, f.pubInPub.ID)
	wantCubes := []uuid.UUID{f.pubCube.ID}
	for _, viewer := range []string{"", "outsider", "member", "cubeowner", "deckuser", "admin"} {
		for _, s := range []string{"popular", "recent"} {
			if got := sortedIDs(deckIDs(f.exploreDecks(viewer, "?sort="+s))...); !reflect.DeepEqual(got, wantDecks) {
				t.Errorf("decks %s as %q = %v, want %v", s, viewer, got, wantDecks)
			}
			if got := cubeIDs(f.exploreCubes(viewer, "?sort="+s)); !reflect.DeepEqual(got, wantCubes) {
				t.Errorf("cubes %s as %q = %v, want %v", s, viewer, got, wantCubes)
			}
		}
	}
}

// D5: Popular is stars, then views, then newest, with id settling exact ties; Recent
// is newest first.
func TestExploreDeckOrder(t *testing.T) {
	f := newReadFixture(t)
	owner := f.user("deckuser")
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stars2 := f.deck(owner, true)       // 2 stars, 0 views
	stars1views3 := f.deck(owner, true) // 1 star, 3 views
	stars1views1 := f.deck(owner, true) // 1 star, 1 view, newer than the next
	stars1views1b := f.deck(owner, true)
	tieA, tieB := f.deck(owner, true), f.deck(owner, true) // nothing, same created_at
	f.engage("decklist_stars", "decklist_id", stars2.ID, "outsider", "member")
	f.engage("decklist_stars", "decklist_id", stars1views3.ID, "outsider")
	f.engage("decklist_views", "decklist_id", stars1views3.ID, "outsider", "member", "admin")
	for _, d := range []*domain.Decklist{stars1views1, stars1views1b} {
		f.engage("decklist_stars", "decklist_id", d.ID, "admin")
		f.engage("decklist_views", "decklist_id", d.ID, "admin")
	}
	created := map[uuid.UUID]time.Time{
		f.pubDeck.ID:     base.Add(1 * time.Hour),
		f.pubInPub.ID:    base.Add(2 * time.Hour),
		stars2.ID:        base.Add(3 * time.Hour),
		stars1views3.ID:  base.Add(4 * time.Hour),
		stars1views1b.ID: base.Add(5 * time.Hour),
		stars1views1.ID:  base.Add(6 * time.Hour),
		tieA.ID:          base.Add(7 * time.Hour),
		tieB.ID:          base.Add(7 * time.Hour),
	}
	for id, at := range created {
		f.setCreated("decklists", id, at)
	}
	ties := sortedIDs(tieA.ID, tieB.ID)

	popular := append([]uuid.UUID{stars2.ID, stars1views3.ID, stars1views1.ID, stars1views1b.ID},
		ties[0], ties[1], f.pubInPub.ID, f.pubDeck.ID)
	if got := deckIDs(f.exploreDecks("", "?sort=popular")); !reflect.DeepEqual(got, popular) {
		t.Errorf("popular = %v, want %v", got, popular)
	}
	recent := append(ties, stars1views1.ID, stars1views1b.ID, stars1views3.ID, stars2.ID,
		f.pubInPub.ID, f.pubDeck.ID)
	if got := deckIDs(f.exploreDecks("", "?sort=recent")); !reflect.DeepEqual(got, recent) {
		t.Errorf("recent = %v, want %v", got, recent)
	}
	if got := deckIDs(f.exploreDecks("", "?sort=popular&limit=2")); !reflect.DeepEqual(got, popular[:2]) {
		t.Errorf("popular limit 2 = %v, want %v", got, popular[:2])
	}
}

func TestExploreCubeOrder(t *testing.T) {
	f := newReadFixture(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	starred := f.publicCube("starred", nil)
	viewed := f.publicCube("viewed", nil)
	newest := f.publicCube("newest", nil)
	f.engage("cube_stars", "cube_id", starred.ID, "outsider")
	f.engage("cube_views", "cube_id", viewed.ID, "outsider", "member")
	for id, at := range map[uuid.UUID]time.Time{
		f.pubCube.ID: base.Add(1 * time.Hour),
		starred.ID:   base.Add(2 * time.Hour),
		viewed.ID:    base.Add(3 * time.Hour),
		newest.ID:    base.Add(4 * time.Hour),
	} {
		f.setCreated("cubes", id, at)
	}

	popular := []uuid.UUID{starred.ID, viewed.ID, newest.ID, f.pubCube.ID}
	if got := cubeIDs(f.exploreCubes("", "?sort=popular")); !reflect.DeepEqual(got, popular) {
		t.Errorf("popular = %v, want %v", got, popular)
	}
	recent := []uuid.UUID{newest.ID, viewed.ID, starred.ID, f.pubCube.ID}
	if got := cubeIDs(f.exploreCubes("", "?sort=recent")); !reflect.DeepEqual(got, recent) {
		t.Errorf("recent = %v, want %v", got, recent)
	}
	if got := cubeIDs(f.exploreCubes("", "?sort=recent&limit=1")); !reflect.DeepEqual(got, recent[:1]) {
		t.Errorf("recent limit 1 = %v, want %v", got, recent[:1])
	}
}

// limit defaults to 12 and goes up to 50.
func TestExploreDefaultLimit(t *testing.T) {
	f := newReadFixture(t)
	for i := 0; i < 11; i++ { // 13 public active decks with the fixture's two
		f.deck(f.user("deckuser"), true)
	}
	if n := len(f.exploreDecks("", "?sort=recent")); n != 12 {
		t.Errorf("default limit returned %d decks, want 12", n)
	}
	if n := len(f.exploreDecks("", "?sort=recent&limit=50")); n != 13 {
		t.Errorf("limit 50 returned %d decks, want all 13", n)
	}
}

func TestExploreBadParams(t *testing.T) {
	f := newReadFixture(t)
	for _, path := range []string{"/api/explore/decks", "/api/explore/cubes"} {
		for _, q := range []string{"", "?sort=", "?sort=hot", "?sort=popular&limit=0",
			"?sort=popular&limit=51", "?sort=recent&limit=-1", "?sort=recent&limit=ten"} {
			f.wantStatus(http.MethodGet, "", path+q, http.StatusBadRequest)
		}
	}
}

// Every deck item is the /decklists shape, and the starred flag is the caller's own.
func TestExploreDeckItems(t *testing.T) {
	f := newReadFixture(t)
	f.wantStatus(http.MethodPost, "member", deckPath(f.pubInPub.ID, "/view"), http.StatusNoContent)
	f.wantStatus(http.MethodPut, "outsider", deckPath(f.pubInPub.ID, "/star"), http.StatusNoContent)

	for viewer, starred := range map[string]bool{"outsider": true, "member": false, "": false} {
		for _, it := range f.exploreDecks(viewer, "?sort=popular") {
			want := it.Decklist.ID == f.pubInPub.ID
			views, stars := 0, 0
			if want {
				views, stars = 1, 1
			}
			if !it.is(views, stars, want && starred) {
				t.Errorf("deck %s as %q = %+v, want %d/%d/starred %v",
					it.Decklist.ID, viewer, it.engagementJSON, views, stars, want && starred)
			}
			if it.User == nil || it.User.Username != "deckuser" {
				t.Errorf("deck %s is missing its owner", it.Decklist.ID)
			}
		}
	}

	// Same keys as the /decklists listing for the same deck.
	var explore, listing []map[string]json.RawMessage
	_ = json.Unmarshal(f.get("", "/api/explore/decks?sort=recent").Body.Bytes(), &explore)
	_ = json.Unmarshal(f.get("", "/api/decklists?cube="+f.pubCube.ID.String()).Body.Bytes(), &listing)
	if len(explore) == 0 || len(listing) == 0 {
		t.Fatal("empty listing")
	}
	if a, b := keysOf(explore[0]), keysOf(listing[0]); !reflect.DeepEqual(a, b) {
		t.Errorf("explore item keys %v differ from /decklists keys %v", a, b)
	}
}

func keysOf(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// A cube item is a cubeView plus its public active deck count and its owner, which an
// orphaned cube leaves off.
func TestExploreCubeItems(t *testing.T) {
	f := newReadFixture(t)
	archived := f.deck(f.user("deckuser"), true, f.pubCube)
	f.exec(`UPDATE decklists SET status=$2 WHERE id=$1`, archived.ID, domain.StatusArchived)
	orphan := f.publicCube("orphan", nil)
	f.wantStatus(http.MethodPut, "outsider", cubePath(f.pubCube.ID, "/star"), http.StatusNoContent)

	for viewer, starred := range map[string]bool{"outsider": true, "": false} {
		items := f.exploreCubes(viewer, "?sort=popular")
		if len(items) != 2 {
			t.Fatalf("got %d cubes, want 2", len(items))
		}
		pub, orph := items[0], items[1]
		if pub.Cube.ID != f.pubCube.ID || orph.Cube.ID != orphan.ID {
			t.Fatalf("order = %v, want the starred cube first", cubeIDs(items))
		}
		// pubInPub only: privInPub is private and archived is archived.
		if pub.DeckCount == nil || *pub.DeckCount != 1 {
			t.Errorf("deck_count = %v, want 1", pub.DeckCount)
		}
		if pub.CardCount == nil || *pub.CardCount != 1 {
			t.Errorf("card_count = %v, want the cubeView's 1", pub.CardCount)
		}
		if !pub.is(0, 1, starred) {
			t.Errorf("cube as %q = %+v, want 0/1/starred %v", viewer, pub.cubeEngagementJSON, starred)
		}
		if pub.Owner == nil || pub.Owner.Username != "cubeowner" {
			t.Errorf("owner = %+v, want cubeowner", pub.Owner)
		}
		if orph.Owner != nil || orph.DeckCount == nil || *orph.DeckCount != 0 {
			t.Errorf("orphan = owner %+v, deck_count %v; want no owner and 0", orph.Owner, orph.DeckCount)
		}
	}
}
