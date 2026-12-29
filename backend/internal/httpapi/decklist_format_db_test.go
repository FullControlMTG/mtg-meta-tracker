package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// wantFormatErr asserts the contract's 400 for a format off the list.
func wantFormatErr(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d, want 400: %s", w.Code, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Error != domain.FormatError() {
		t.Fatalf("error %q, want %q", body.Error, domain.FormatError())
	}
}

func TestCreateDeckFormat(t *testing.T) {
	f := newFilingFixture(t)
	create := func(extra string) (*httptest.ResponseRecorder, deckView) {
		var v deckView
		w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`, extra), &v)
		return w, v
	}

	w, v := create("")
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	if v.Decklist.Format == nil || *v.Decklist.Format != domain.FormatLimited {
		t.Errorf("default format %v, want limited", v.Decklist.Format)
	}

	w, v = create(`"format":" Modern "`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create modern: %d %s", w.Code, w.Body)
	}
	if v.Decklist.Format == nil || *v.Decklist.Format != "modern" {
		t.Errorf("format %v, want modern", v.Decklist.Format)
	}

	before := f.deckCount("deckuser")
	for _, bad := range []string{`"cube"`, `"foo"`, `""`} {
		w, _ := create(`"format":` + bad)
		wantFormatErr(t, w)
	}
	if n := f.deckCount("deckuser"); n != before {
		t.Errorf("rejected creates saved decks: %d, want %d", n, before)
	}
}

func TestPatchDeckFormat(t *testing.T) {
	f := newFilingFixture(t)
	ctx := context.Background()
	// Stored off-list, as a deck saved before the list existed could be.
	old := "cube"
	d := &domain.Decklist{UserID: f.users["deckuser"], Name: "old", DecklistRaw: "4 Island",
		Format: &old, Status: domain.StatusActive, IsPublic: true,
		PlayedAt: ptr(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))}
	if err := f.st.CreateDecklist(ctx, d, nil, nil); err != nil {
		t.Fatal(err)
	}
	path := "/api/decklists/" + d.ID.String()
	stored := func() string {
		t.Helper()
		got, err := f.st.GetDecklist(ctx, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Format == nil {
			return ""
		}
		return *got.Format
	}

	// An edit that doesn't mention the format leaves even an off-list one alone.
	if w := f.send("deckuser", http.MethodPatch, path, `{"name":"renamed"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	if got := stored(); got != "cube" {
		t.Errorf("format after rename %q, want cube", got)
	}

	// Off the list: 400, and nothing in the request is saved.
	wantFormatErr(t, f.send("deckuser", http.MethodPatch, path, `{"name":"x","format":"cube"}`, nil))
	if got, _ := f.st.GetDecklist(ctx, d.ID); got.Name != "renamed" || stored() != "cube" {
		t.Errorf("rejected patch saved: name %q, format %q", got.Name, stored())
	}

	var v deckView
	if w := f.send("deckuser", http.MethodPatch, path, `{"format":" Vintage "}`, &v); w.Code != http.StatusOK {
		t.Fatalf("set format: %d %s", w.Code, w.Body)
	}
	if v.Decklist.Format == nil || *v.Decklist.Format != "vintage" || stored() != "vintage" {
		t.Errorf("format %v (stored %q), want vintage", v.Decklist.Format, stored())
	}

	// Same permission as every other field: not someone else's deck, but an admin may.
	if w := f.send("outsider", http.MethodPatch, path, `{"format":"modern"}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("outsider patch: %d, want 403", w.Code)
	}
	if got := stored(); got != "vintage" {
		t.Errorf("format after outsider patch %q, want vintage", got)
	}
	if w := f.send("admin", http.MethodPatch, path, `{"format":"pauper"}`, nil); w.Code != http.StatusOK {
		t.Fatalf("admin patch: %d %s", w.Code, w.Body)
	}
	if got := stored(); got != "pauper" {
		t.Errorf("format after admin patch %q, want pauper", got)
	}
}
