package httpapi

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type featuredDeckView struct {
	deckView
	FeaturedCards []FeaturedCard `json:"featured_cards"`
	CoverCardIDs  []uuid.UUID    `json:"cover_card_ids"`
}

// Picks are validated against the list being saved, stored in order, kept when the
// field is omitted, cleared by [], and dropped silently when a list edit removes
// them; listings show the picks or the fallback as cover_card_ids.
func TestDeckFeaturedCards(t *testing.T) {
	f := newFilingFixture(t)
	f.exec(`UPDATE cards SET type_line = 'Basic Land — Island' WHERE scryfall_id = $1`, f.cardID)
	f.exec(`UPDATE cards SET type_line = 'Instant' WHERE scryfall_id = $1`, f.bolt)
	pub := `"collection_ids":["` + f.pubCube.ID.String() + `"]`
	list := `1 Island\n1 Lightning Bolt`

	for names, msg := range map[string]string{
		`["Brainstorm"]`:                      errFeaturedNotInDeck,
		`["Island","island"]`:                 errFeaturedRepeated,
		`["Island","Lightning Bolt","x","y"]`: errFeaturedTooMany,
	} {
		body := createBody("x", list, pub+`,"featured_card_names":`+names)
		w := f.send("member", http.MethodPost, "/api/decklists", body, nil)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"`+msg+`"`) {
			t.Errorf("create with %s: %d %s, want 400 %q", names, w.Code, w.Body, msg)
		}
	}
	if n := f.deckCount("member"); n != 0 {
		t.Fatalf("%d decks saved by refused creates", n)
	}

	var v featuredDeckView
	w := f.send("member", http.MethodPost, "/api/decklists",
		createBody("Burn", list, pub+`,"featured_card_names":["lightning bolt","ISLAND"]`), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	want := []FeaturedCard{{CardID: f.bolt, Name: "Lightning Bolt"}, {CardID: f.cardID, Name: "Island"}}
	if !reflect.DeepEqual(v.FeaturedCards, want) {
		t.Errorf("created featured_cards %+v, want %+v", v.FeaturedCards, want)
	}
	path := "/api/decklists/" + v.Decklist.ID.String()
	covers := func() []uuid.UUID {
		t.Helper()
		var items []featuredDeckView
		f.send("member", http.MethodGet, "/api/decklists?user="+f.users["member"].String(), "", &items)
		for _, it := range items {
			if it.Decklist.ID == v.Decklist.ID {
				return it.CoverCardIDs
			}
		}
		t.Fatalf("deck missing from listing")
		return nil
	}
	if got, want := covers(), []uuid.UUID{f.bolt, f.cardID}; !reflect.DeepEqual(got, want) {
		t.Errorf("cover with picks %v, want %v", got, want)
	}

	patch := func(body string) featuredDeckView {
		t.Helper()
		var out featuredDeckView
		if w := f.send("member", http.MethodPatch, path, body, &out); w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		return out
	}
	// Omitted keeps the picks.
	if got := patch(`{"name":"Burn 2"}`); !reflect.DeepEqual(got.FeaturedCards, want) {
		t.Errorf("omitted: featured_cards %+v, want %+v", got.FeaturedCards, want)
	}
	// A list edit drops the pick it removed, silently, and keeps the rest's order.
	got := patch(`{"decklist_raw":"1 Lightning Bolt"}`)
	if want := []FeaturedCard{{CardID: f.bolt, Name: "Lightning Bolt"}}; !reflect.DeepEqual(got.FeaturedCards, want) {
		t.Errorf("after list edit: featured_cards %+v, want %+v", got.FeaturedCards, want)
	}
	// New picks are checked against the new list when both change together.
	w = f.send("member", http.MethodPatch, path,
		`{"decklist_raw":"1 Lightning Bolt","featured_card_names":["Island"]}`, nil)
	if w.Code != http.StatusBadRequest {
		t.Errorf("pick outside the new list: %d %s, want 400", w.Code, w.Body)
	}
	got = patch(`{"decklist_raw":"1 Island\n1 Lightning Bolt","featured_card_names":["Island"]}`)
	if want := []FeaturedCard{{CardID: f.cardID, Name: "Island"}}; !reflect.DeepEqual(got.FeaturedCards, want) {
		t.Errorf("picks with list edit: %+v, want %+v", got.FeaturedCards, want)
	}
	// [] clears them, and the cover falls back past the basic to the first non-basic.
	if got := patch(`{"featured_card_names":[]}`); got.FeaturedCards == nil || len(got.FeaturedCards) != 0 {
		t.Errorf("cleared: featured_cards %#v, want []", got.FeaturedCards)
	}
	if got, want := covers(), []uuid.UUID{f.bolt}; !reflect.DeepEqual(got, want) {
		t.Errorf("fallback cover %v, want %v", got, want)
	}
	// Nothing but basics: no cover.
	patch(`{"decklist_raw":"4 Island"}`)
	if got := covers(); got == nil || len(got) != 0 {
		t.Errorf("basics-only cover %#v, want []", got)
	}
}

type featuredCubeView struct {
	Cube struct {
		ID              uuid.UUID   `json:"id"`
		FeaturedCardIDs []uuid.UUID `json:"featured_card_ids"`
	} `json:"cube"`
	CoverCardIDs []uuid.UUID `json:"cover_card_ids"`
}

// Only the cube owner sets picks; they must be 0-3 unique active pool cards, are
// kept when omitted and cleared by []; every cube listing shows them, or the
// fallback, as cover_card_ids.
func TestCubeFeaturedCards(t *testing.T) {
	f := newFilingFixture(t)
	f.exec(`UPDATE cards SET type_line = 'Basic Land — Island' WHERE scryfall_id = $1`, f.cardID)
	f.exec(`UPDATE cards SET type_line = 'Instant' WHERE scryfall_id = $1`, f.bolt)
	path := "/api/cubes/" + f.pubCube.ID.String()
	ids := func(ids ...uuid.UUID) string {
		parts := make([]string, len(ids))
		for i, id := range ids {
			parts[i] = `"` + id.String() + `"`
		}
		return `{"featured_card_ids":[` + strings.Join(parts, ",") + `]}`
	}

	// Non-owners keep the existing answers: a member is refused, an outsider can't
	// tell the cube exists.
	if w := f.send("member", http.MethodPatch, path, ids(f.bolt), nil); w.Code != http.StatusForbidden {
		t.Errorf("member: %d %s, want 403", w.Code, w.Body)
	}
	privPath := "/api/cubes/" + f.privCube.ID.String()
	if w := f.send("outsider", http.MethodPatch, privPath, ids(f.bolt), nil); w.Code != http.StatusNotFound {
		t.Errorf("outsider: %d %s, want 404", w.Code, w.Body)
	}

	// Brainstorm is only in the other cube's pool.
	for body, msg := range map[string]string{
		ids(f.brainstm):     errFeaturedNotInPool,
		ids(uuid.New()):     errFeaturedNotInPool,
		ids(f.bolt, f.bolt): errFeaturedRepeated,
		ids(f.bolt, f.cardID, f.brainstm, f.bolt): errFeaturedTooMany,
	} {
		w := f.send("cubeowner", http.MethodPatch, path, body, nil)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"error":"`+msg+`"`) {
			t.Errorf("patch %s: %d %s, want 400 %q", body, w.Code, w.Body, msg)
		}
	}
	// A refused pick leaves the rest of the edit unapplied.
	w := f.send("cubeowner", http.MethodPatch, path,
		`{"name":"Renamed","featured_card_ids":["`+f.brainstm.String()+`"]}`, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("refused pick with rename: %d %s", w.Code, w.Body)
	}
	var name string
	if err := f.pool.QueryRow(context.Background(), `SELECT name FROM cubes WHERE id=$1`, f.pubCube.ID).Scan(&name); err != nil || name != "Public" {
		t.Errorf("name after refused patch = %q (%v), want unchanged", name, err)
	}

	patch := func(body string) featuredCubeView {
		t.Helper()
		var out featuredCubeView
		if w := f.send("cubeowner", http.MethodPatch, path, body, &out); w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		return out
	}
	picks := []uuid.UUID{f.bolt, f.cardID}
	if got := patch(ids(picks...)); !reflect.DeepEqual(got.Cube.FeaturedCardIDs, picks) ||
		!reflect.DeepEqual(got.CoverCardIDs, picks) {
		t.Errorf("set: featured %v cover %v, want %v", got.Cube.FeaturedCardIDs, got.CoverCardIDs, picks)
	}
	if got := patch(`{"name":"Public"}`); !reflect.DeepEqual(got.Cube.FeaturedCardIDs, picks) {
		t.Errorf("omitted: featured %v, want %v", got.Cube.FeaturedCardIDs, picks)
	}

	// Every cube listing carries the cover.
	f.exec(`INSERT INTO profile_pinned_cubes (user_id, cube_id, position) VALUES ($1,$2,0)`,
		f.users["cubeowner"], f.pubCube.ID)
	listings := func() map[string][]uuid.UUID {
		t.Helper()
		out := map[string][]uuid.UUID{}
		var one featuredCubeView
		f.send("", http.MethodGet, path, "", &one)
		out["GET /cubes/{id}"] = one.CoverCardIDs
		var mine []featuredCubeView
		f.send("cubeowner", http.MethodGet, "/api/cubes", "", &mine)
		var explore []featuredCubeView
		f.send("", http.MethodGet, "/api/explore/cubes?sort=recent", "", &explore)
		var userCubes []featuredCubeView
		f.send("", http.MethodGet, "/api/users/cubeowner/cubes", "", &userCubes)
		var profile struct {
			PinnedCubes []featuredCubeView `json:"pinned_cubes"`
		}
		f.send("", http.MethodGet, "/api/profiles/cubeowner", "", &profile)
		for name, list := range map[string][]featuredCubeView{
			"GET /cubes": mine, "explore": explore, "user cubes": userCubes, "pinned": profile.PinnedCubes,
		} {
			for _, c := range list {
				if c.Cube.ID == f.pubCube.ID {
					out[name] = c.CoverCardIDs
				}
			}
		}
		return out
	}
	got := listings()
	if len(got) != 5 {
		t.Errorf("cube found in %d listings, want 5: %v", len(got), got)
	}
	for name, cover := range got {
		if !reflect.DeepEqual(cover, picks) {
			t.Errorf("%s: cover %v, want %v", name, cover, picks)
		}
	}

	// [] clears the picks, and the cover falls back past the basic.
	if got := patch(ids()); got.Cube.FeaturedCardIDs == nil || len(got.Cube.FeaturedCardIDs) != 0 {
		t.Errorf("cleared: featured %#v, want []", got.Cube.FeaturedCardIDs)
	}
	for name, got := range listings() {
		if want := []uuid.UUID{f.bolt}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: fallback cover %v, want %v", name, got, want)
		}
	}
}

// The deck detail, and the create and update responses that share its view, carry
// the same cover_card_ids as the listings: picks in order, else the fallback, else
// []. A failed cover lookup answers [] and leaves the request a 200.
func TestDeckDetailCover(t *testing.T) {
	f := newFilingFixture(t)
	f.exec(`UPDATE cards SET type_line = 'Basic Land — Island' WHERE scryfall_id = $1`, f.cardID)
	f.exec(`UPDATE cards SET type_line = 'Instant' WHERE scryfall_id = $1`, f.bolt)
	pub := `"collection_ids":["` + f.pubCube.ID.String() + `"]`

	var created featuredDeckView
	w := f.send("member", http.MethodPost, "/api/decklists", createBody("Burn",
		`1 Island\n1 Lightning Bolt`, pub+`,"featured_card_names":["Island","Lightning Bolt"]`), &created)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	picks := []uuid.UUID{f.cardID, f.bolt}
	if !reflect.DeepEqual(created.CoverCardIDs, picks) {
		t.Errorf("create: cover %v, want %v", created.CoverCardIDs, picks)
	}
	path := "/api/decklists/" + created.Decklist.ID.String()
	// detail answers the detail's cover, and checks it against the listing's.
	detail := func() []uuid.UUID {
		t.Helper()
		var v featuredDeckView
		if w := f.send("", http.MethodGet, path, "", &v); w.Code != http.StatusOK {
			t.Fatalf("get: %d %s", w.Code, w.Body)
		}
		var items []featuredDeckView
		f.send("member", http.MethodGet, "/api/decklists?user="+f.users["member"].String(), "", &items)
		listed := false
		for _, it := range items {
			if it.Decklist.ID != created.Decklist.ID {
				continue
			}
			listed = true
			if !reflect.DeepEqual(it.CoverCardIDs, v.CoverCardIDs) {
				t.Errorf("detail cover %v, listing cover %v", v.CoverCardIDs, it.CoverCardIDs)
			}
		}
		if !listed {
			t.Errorf("deck %s missing from the listing", created.Decklist.ID)
		}
		return v.CoverCardIDs
	}
	patch := func(body string) []uuid.UUID {
		t.Helper()
		var v featuredDeckView
		if w := f.send("member", http.MethodPatch, path, body, &v); w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		return v.CoverCardIDs
	}

	if got := detail(); !reflect.DeepEqual(got, picks) {
		t.Errorf("detail with picks: %v, want %v", got, picks)
	}
	// Cleared picks fall back past the basic to the first non-basic.
	if got, want := patch(`{"featured_card_names":[]}`), []uuid.UUID{f.bolt}; !reflect.DeepEqual(got, want) {
		t.Errorf("patch fallback: %v, want %v", got, want)
	}
	if got, want := detail(), []uuid.UUID{f.bolt}; !reflect.DeepEqual(got, want) {
		t.Errorf("detail fallback: %v, want %v", got, want)
	}
	// Nothing but basics: [], never null.
	if got := patch(`{"decklist_raw":"4 Island"}`); got == nil || len(got) != 0 {
		t.Errorf("patch basics-only: %#v, want []", got)
	}
	if got := detail(); got == nil || len(got) != 0 {
		t.Errorf("detail basics-only: %#v, want []", got)
	}

	// Only the cover query reads decklist_cards.position on this path, so renaming it
	// breaks the lookup and nothing else.
	f.exec(`ALTER TABLE decklist_cards RENAME COLUMN position TO position_gone`)
	w = f.send("", http.MethodGet, path, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get with failed cover lookup: %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"cover_card_ids":[]`) {
		t.Errorf("failed cover lookup: body lacks \"cover_card_ids\":[]: %s", w.Body)
	}
}
