package httpapi

import (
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
