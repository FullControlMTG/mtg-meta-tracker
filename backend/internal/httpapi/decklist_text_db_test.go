package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

func wantTextErr(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error != want {
		t.Fatalf("error %q, want %q", body.Error, want)
	}
}

const (
	descErr   = "description must be at most 256 characters"
	primerErr = "primer must be at most 5000 characters"
)

// jsonStr quotes s as a JSON string literal for hand-built request bodies.
func jsonStr(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestCreateDeckDescriptionAndPrimerLimits(t *testing.T) {
	f := newFilingFixture(t)
	create := func(extra string) (*httptest.ResponseRecorder, deckView) {
		var v deckView
		w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`, extra), &v)
		return w, v
	}

	// At the limits, counted in code points: 256 emoji is a 1024-byte description.
	desc := strings.Repeat("🐉", domain.DeckDescriptionMaxLen)
	primer := "  " + strings.Repeat("p", domain.DeckPrimerMaxLen) + "\n"
	w, v := create(`"description":` + jsonStr(desc) + `,"primer":` + jsonStr(primer))
	if w.Code != http.StatusCreated {
		t.Fatalf("create at limits: %d %s", w.Code, w.Body)
	}
	if v.Decklist.Description == nil || *v.Decklist.Description != desc {
		t.Errorf("description not saved as sent")
	}
	if v.Decklist.Primer == nil || *v.Decklist.Primer != strings.TrimSpace(primer) {
		t.Errorf("primer not saved trimmed")
	}

	before := f.deckCount("deckuser")
	wantTextErr(t, f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`,
		`"description":`+jsonStr(strings.Repeat("d", domain.DeckDescriptionMaxLen+1))), nil), descErr)
	wantTextErr(t, f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`,
		`"primer":`+jsonStr(strings.Repeat("p", domain.DeckPrimerMaxLen+1))), nil), primerErr)
	if n := f.deckCount("deckuser"); n != before {
		t.Errorf("rejected creates saved decks: %d, want %d", n, before)
	}

	// Blank is NULL, and omitted from JSON.
	nullRows := func() int {
		t.Helper()
		var n int
		if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM decklists
			WHERE user_id=$1 AND description IS NULL AND primer IS NULL`, f.users["deckuser"]).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	nullsBefore := nullRows()
	w = f.send("deckuser", http.MethodPost, "/api/decklists",
		createBody("D", `4 Island`, `"description":"  ","primer":" \n "`), nil)
	if w.Code != http.StatusCreated {
		t.Fatalf("create blank: %d %s", w.Code, w.Body)
	}
	if s := w.Body.String(); strings.Contains(s, `"description"`) || strings.Contains(s, `"primer"`) {
		t.Errorf("blank fields in response: %s", s)
	}
	if n := nullRows() - nullsBefore; n != 1 {
		t.Errorf("blank create added %d NULL/NULL rows, want 1", n)
	}
}

func TestPatchDeckDescriptionAndPrimer(t *testing.T) {
	f := newFilingFixture(t)
	ctx := context.Background()
	var created deckView
	if w := f.send("deckuser", http.MethodPost, "/api/decklists",
		createBody("D", `4 Island`, `"primer":"## Plan"`), &created); w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	id := created.Decklist.ID
	path := "/api/decklists/" + id.String()
	// A description stored before the limit existed, over it.
	long := strings.Repeat("x", domain.DeckDescriptionMaxLen+50)
	if _, err := f.pool.Exec(ctx, `UPDATE decklists SET description=$2 WHERE id=$1`, id, long); err != nil {
		t.Fatal(err)
	}
	stored := func() (desc, primer *string) {
		t.Helper()
		if err := f.pool.QueryRow(ctx, `SELECT description, primer FROM decklists WHERE id=$1`, id).
			Scan(&desc, &primer); err != nil {
			t.Fatal(err)
		}
		return desc, primer
	}

	// Omitted fields are left alone, even the over-limit description.
	var v deckView
	if w := f.send("deckuser", http.MethodPatch, path, `{"name":"renamed"}`, &v); w.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	if d, p := stored(); d == nil || *d != long || p == nil || *p != "## Plan" {
		t.Errorf("rename touched the text: description %v, primer %v", d, p)
	}
	if v.Decklist.Primer == nil || *v.Decklist.Primer != "## Plan" {
		t.Errorf("PATCH response primer %v, want ## Plan", v.Decklist.Primer)
	}

	// Over the limit: 400, and nothing in the request is saved.
	wantTextErr(t, f.send("deckuser", http.MethodPatch, path,
		`{"name":"x","description":`+jsonStr(long)+`}`, nil), descErr)
	wantTextErr(t, f.send("deckuser", http.MethodPatch, path,
		`{"name":"x","primer":`+jsonStr(strings.Repeat("p", domain.DeckPrimerMaxLen+1))+`}`, nil), primerErr)
	if got, _ := f.st.GetDecklist(ctx, id); got.Name != "renamed" {
		t.Errorf("rejected patch saved name %q", got.Name)
	}

	if w := f.send("deckuser", http.MethodPatch, path,
		`{"description":" short ","primer":" new "}`, nil); w.Code != http.StatusOK {
		t.Fatalf("set: %d %s", w.Code, w.Body)
	}
	if d, p := stored(); d == nil || *d != "short" || p == nil || *p != "new" {
		t.Errorf("set stored description %v, primer %v", d, p)
	}

	// "" clears.
	w := f.send("deckuser", http.MethodPatch, path, `{"description":"","primer":""}`, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("clear: %d %s", w.Code, w.Body)
	}
	if d, p := stored(); d != nil || p != nil {
		t.Errorf("clear left description %v, primer %v", d, p)
	}
	if s := w.Body.String(); strings.Contains(s, `"description"`) || strings.Contains(s, `"primer"`) {
		t.Errorf("cleared fields in response: %s", s)
	}
}

func TestPrimerOnlyOnDeckDetail(t *testing.T) {
	f := newFilingFixture(t)
	var created deckView
	if w := f.send("deckuser", http.MethodPost, "/api/decklists",
		createBody("D", `4 Island`, `"primer":"the primer"`), &created); w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if created.Decklist.Primer == nil {
		t.Fatalf("create response has no primer: %+v", created.Decklist)
	}
	var detail deckView
	if w := f.send("", http.MethodGet, "/api/decklists/"+created.Decklist.ID.String(), "", &detail); w.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", w.Code, w.Body)
	}
	if detail.Decklist.Primer == nil || *detail.Decklist.Primer != "the primer" {
		t.Errorf("detail primer %v", detail.Decklist.Primer)
	}
	// The user listing is what profiles render; Explore lists public active decks.
	listings := []string{"/api/decklists?user=" + f.users["deckuser"].String(), "/api/explore/decks?sort=recent"}
	for _, path := range append(listings, "/api/profiles/deckuser") {
		w := f.send("", http.MethodGet, path, "", nil)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), `"primer"`) {
			t.Errorf("%s carries the primer: %s", path, w.Body)
		}
		if path != "/api/profiles/deckuser" && !strings.Contains(w.Body.String(), created.Decklist.ID.String()) {
			t.Errorf("%s does not list the deck, so the check proves nothing", path)
		}
	}
}
