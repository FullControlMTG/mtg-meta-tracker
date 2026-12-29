package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/scryfall"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// refScryfall is a stub Scryfall that knows Lightning Bolt (as LEA #161),
// Counterspell, and every "Card N"; anything else is not found. It records each
// name it was asked for, so a test can tell what reached it.
type refScryfall struct {
	mu    sync.Mutex
	asked []string
}

func (s *refScryfall) names() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func newRefScryfall(t *testing.T) (*scryfall.Client, *refScryfall) {
	t.Helper()
	stub := &refScryfall{}
	known := func(name string) (string, bool) {
		switch lower := strings.ToLower(name); {
		case lower == "lightning bolt":
			return `{"id":"` + uuid.NewSHA1(uuid.NameSpaceOID, []byte(lower)).String() +
				`","name":"Lightning Bolt","set":"lea","collector_number":"161"}`, true
		case lower == "counterspell", strings.HasPrefix(lower, "card "):
			// Canonical capitalisation, as Scryfall answers a lower-cased ref_key.
			return fmt.Sprintf(`{"id":%q,"name":%q}`,
				uuid.NewSHA1(uuid.NameSpaceOID, []byte(lower)), strings.ToUpper(lower[:1])+lower[1:]), true
		}
		return "", false
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.NotFound(w, r) // the search fallback: a miss
			return
		}
		var req struct {
			Identifiers []struct {
				Name string `json:"name"`
			} `json:"identifiers"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		var data []string
		stub.mu.Lock()
		for _, id := range req.Identifiers {
			stub.asked = append(stub.asked, id.Name)
			if c, ok := known(id.Name); ok {
				data = append(data, c)
			}
		}
		stub.mu.Unlock()
		_, _ = w.Write([]byte(`{"data":[` + strings.Join(data, ",") + `],"not_found":[]}`))
	}))
	t.Cleanup(srv.Close)
	return scryfall.NewWithBaseURL(srv.URL, "test", 0), stub
}

// refsView is the part of a deck response the reference tests read.
type refsView struct {
	Decklist struct {
		ID uuid.UUID `json:"id"`
	} `json:"decklist"`
	CardRefs       []store.CardRef `json:"card_refs"`
	UnresolvedRefs []string        `json:"unresolved_refs"`
}

// withScryfall points the fixture's API at scry for Scryfall lookups.
func (f *filingFixture) withScryfall(scry *scryfall.Client) {
	f.api = New(f.st, config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC},
		decklist.NewResolver(f.st, scry), nil, nil).Router()
}

// refRows is the deck's stored references: ref_key → card name.
func (f *filingFixture) refRows(deck uuid.UUID) map[string]string {
	f.t.Helper()
	rows, err := f.pool.Query(context.Background(), `SELECT r.ref_key, c.name FROM decklist_card_refs r
		JOIN cards c ON c.scryfall_id = r.card_id WHERE r.decklist_id=$1`, deck)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, n string
		if err := rows.Scan(&k, &n); err != nil {
			f.t.Fatal(err)
		}
		out[k] = n
	}
	return out
}

func TestDeckCardRefsOnCreate(t *testing.T) {
	f := newFilingFixture(t)
	scry, stub := newRefScryfall(t)
	f.withScryfall(scry)

	desc := "Play [[lightning  bolt]] and [[Lightning Bolt]], not [[Zzzz Fake]]."
	primer := "`[[Not A Ref]]` here.\n\n```\n[[Also Not A Ref]]\n```\n\n## Plan\n\nCast [[Counterspell]]."
	var v refsView
	w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`,
		`"description":`+jsonStr(desc)+`,"primer":`+jsonStr(primer)), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	want := map[string]string{"lightning bolt": "Lightning Bolt", "counterspell": "Counterspell"}
	if got := f.refRows(v.Decklist.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("stored refs %v, want %v", got, want)
	}
	if !reflect.DeepEqual(v.UnresolvedRefs, []string{"zzzz fake"}) {
		t.Errorf("unresolved_refs %q, want [zzzz fake]", v.UnresolvedRefs)
	}
	for _, n := range stub.names() {
		if strings.Contains(n, "not a ref") {
			t.Errorf("a reference inside code reached Scryfall: %q", n)
		}
	}
	checkBolt := func(refs []store.CardRef) {
		t.Helper()
		if len(refs) != 2 {
			t.Fatalf("card_refs %+v, want 2", refs)
		}
		bolt := refs[1] // by key: counterspell, lightning bolt
		if bolt.Key != "lightning bolt" || bolt.Name != "Lightning Bolt" ||
			bolt.SetCode == nil || *bolt.SetCode != "lea" ||
			bolt.CollectorNumber == nil || *bolt.CollectorNumber != "161" || bolt.CardID == uuid.Nil {
			t.Errorf("bolt ref %+v, want Lightning Bolt lea/161", bolt)
		}
	}
	checkBolt(v.CardRefs)

	// The detail read serves the refs, and never unresolved_refs.
	g := f.send("deckuser", http.MethodGet, "/api/decklists/"+v.Decklist.ID.String(), "", nil)
	var got refsView
	if err := json.Unmarshal(g.Body.Bytes(), &got); err != nil || g.Code != http.StatusOK {
		t.Fatalf("get: %d %s", g.Code, g.Body)
	}
	checkBolt(got.CardRefs)
	if strings.Contains(g.Body.String(), `"unresolved_refs"`) {
		t.Errorf("detail read carries unresolved_refs: %s", g.Body)
	}

	// No text: card_refs is [], and unresolved_refs is omitted.
	w = f.send("deckuser", http.MethodPost, "/api/decklists", createBody("E", `4 Island`, ""), nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("create plain: %d %s", w.Code, w.Body)
	}
	if s := w.Body.String(); !strings.Contains(s, `"card_refs":[]`) || strings.Contains(s, `"unresolved_refs"`) {
		t.Errorf("plain create: want card_refs [] and no unresolved_refs: %s", s)
	}
}

// A deck's references resolve against its cube's pool before Scryfall, as its list does.
func TestDeckCardRefsPoolFirst(t *testing.T) {
	f := newFilingFixture(t)
	scry, stub := newRefScryfall(t)
	f.withScryfall(scry)
	var v refsView
	w := f.send("member", http.MethodPost, "/api/decklists", createBody("D", `1 Lightning Bolt`,
		`"description":"[[Lightning Bolt]]","collection_ids":["`+f.pubCube.ID.String()+`"]`), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if len(v.CardRefs) != 1 || v.CardRefs[0].CardID != f.bolt {
		t.Errorf("card_refs %+v, want the pool's Lightning Bolt %s", v.CardRefs, f.bolt)
	}
	if n := stub.names(); len(n) != 0 {
		t.Errorf("pool cards went to Scryfall: %q", n)
	}
}

func TestDeckCardRefsOnPatch(t *testing.T) {
	f := newFilingFixture(t)
	scry, _ := newRefScryfall(t)
	f.withScryfall(scry)
	var created refsView
	if w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`,
		`"description":"[[Lightning Bolt]]","primer":"[[Counterspell]]"`), &created); w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	id := created.Decklist.ID
	path := "/api/decklists/" + id.String()
	patch := func(body string) refsView {
		t.Helper()
		var v refsView
		if w := f.send("deckuser", http.MethodPatch, path, body, &v); w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		return v
	}
	both := map[string]string{"lightning bolt": "Lightning Bolt", "counterspell": "Counterspell"}

	// Touching neither field leaves the refs, even a stored one no text names any more.
	f.exec(`INSERT INTO decklist_card_refs (decklist_id, ref_key, card_id) VALUES ($1, 'stale', $2)`, id, f.bolt)
	if v := patch(`{"name":"renamed"}`); len(v.CardRefs) != 3 || v.UnresolvedRefs != nil {
		t.Errorf("rename: card_refs %+v, unresolved %q; want the 3 stored", v.CardRefs, v.UnresolvedRefs)
	}

	// Setting one field re-resolves both as they now stand, replacing the rows.
	v := patch(`{"primer":"[[Counterspell]] and [[Zzzz Fake]]"}`)
	if got := f.refRows(id); !reflect.DeepEqual(got, both) {
		t.Errorf("after primer patch: refs %v, want %v", got, both)
	}
	if !reflect.DeepEqual(v.UnresolvedRefs, []string{"zzzz fake"}) {
		t.Errorf("unresolved_refs %q, want [zzzz fake]", v.UnresolvedRefs)
	}
	patch(`{"description":"none here"}`)
	if got := f.refRows(id); !reflect.DeepEqual(got, map[string]string{"counterspell": "Counterspell"}) {
		t.Errorf("after description patch: refs %v, want counterspell alone", got)
	}

	// Clearing both removes every row.
	w := f.send("deckuser", http.MethodPatch, path, `{"description":"","primer":""}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("clear: %d %s", w.Code, w.Body)
	}
	if got := f.refRows(id); len(got) != 0 {
		t.Errorf("after clearing: refs %v, want none", got)
	}
	if !strings.Contains(w.Body.String(), `"card_refs":[]`) {
		t.Errorf("cleared deck: want card_refs []: %s", w.Body)
	}
}

// Scryfall down never fails a save over its prose: the names come back unresolved.
func TestDeckCardRefsScryfallDown(t *testing.T) {
	f := newFilingFixture(t)
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close() // every request is refused
	f.withScryfall(scryfall.NewWithBaseURL(srv.URL, "test", 0))

	var v refsView
	w := f.send("member", http.MethodPost, "/api/decklists", createBody("D", `1 Island`,
		`"description":"[[Counterspell]] and [[Ponder]]","collection_ids":["`+f.pubCube.ID.String()+`"]`), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create with Scryfall down: %d %s", w.Code, w.Body)
	}
	if !reflect.DeepEqual(v.UnresolvedRefs, []string{"counterspell", "ponder"}) {
		t.Errorf("unresolved_refs %q, want both", v.UnresolvedRefs)
	}
	if len(v.CardRefs) != 0 || len(f.refRows(v.Decklist.ID)) != 0 {
		t.Errorf("refs stored with Scryfall down: %+v", v.CardRefs)
	}

	w = f.send("member", http.MethodPatch, "/api/decklists/"+v.Decklist.ID.String(),
		`{"primer":"[[Brainstorm]]"}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("patch with Scryfall down: %d %s", w.Code, w.Body)
	}
}

func TestDeckCardRefsCap(t *testing.T) {
	f := newFilingFixture(t)
	scry, stub := newRefScryfall(t)
	f.withScryfall(scry)
	var b strings.Builder
	for i := 1; i <= decklist.MaxCardRefs+1; i++ {
		fmt.Fprintf(&b, "[[Card %d]] ", i)
	}
	var v refsView
	w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`,
		`"primer":`+jsonStr(b.String())), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	rows := f.refRows(v.Decklist.ID)
	last := fmt.Sprintf("card %d", decklist.MaxCardRefs+1)
	if len(rows) != decklist.MaxCardRefs || rows[last] != "" {
		t.Errorf("stored %d refs (101st %q), want %d without it", len(rows), rows[last], decklist.MaxCardRefs)
	}
	for _, n := range stub.names() {
		if n == last {
			t.Errorf("the %s reference was looked up", last)
		}
	}
}
