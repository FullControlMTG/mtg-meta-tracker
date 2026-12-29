package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// playedAt reads the raw played_at off a deck response, so null is told apart from
// a missing field.
func playedAt(t *testing.T, w *httptest.ResponseRecorder) json.RawMessage {
	t.Helper()
	var body struct {
		Decklist map[string]json.RawMessage `json:"decklist"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	v, ok := body.Decklist["played_at"]
	if !ok {
		t.Fatalf("played_at missing: %s", w.Body)
	}
	return v
}

func TestCreateDeckPlayedAtOptional(t *testing.T) {
	f := newFilingFixture(t)
	for extra, want := range map[string]string{
		``:                         `null`,
		`"played_at":""`:           `null`,
		`"played_at":null`:         `null`,
		`"played_at":"2026-12-01"`: `"2026-12-01T00:00:00Z"`,
	} {
		w := f.send("deckuser", http.MethodPost, "/api/decklists", createBody("D", `4 Island`, extra), nil)
		if w.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", extra, w.Code, w.Body)
		}
		if got := string(playedAt(t, w)); got != want {
			t.Errorf("create %s: played_at %s, want %s", extra, got, want)
		}
	}
}

func TestPatchDeckPlayedAt(t *testing.T) {
	f := newFilingFixture(t)
	var v deckView
	w := f.send("deckuser", http.MethodPost, "/api/decklists",
		createBody("D", `4 Island`, `"played_at":"2026-12-01"`), &v)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	path := "/api/decklists/" + v.Decklist.ID.String()
	patch := func(body, want string) {
		t.Helper()
		w := f.send("deckuser", http.MethodPatch, path, body, nil)
		if w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		if got := string(playedAt(t, w)); got != want {
			t.Errorf("patch %s: played_at %s, want %s", body, got, want)
		}
	}

	patch(`{"name":"renamed"}`, `"2026-12-01T00:00:00Z"`)
	patch(`{"played_at":null}`, `"2026-12-01T00:00:00Z"`)
	patch(`{"played_at":"2026-12-05"}`, `"2026-12-05T00:00:00Z"`)
	patch(`{"played_at":""}`, `null`)
	patch(`{"name":"again"}`, `null`)

	w = f.send("deckuser", http.MethodPatch, path, `{"played_at":"bad"}`, nil)
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	if w.Code != http.StatusBadRequest || body.Error != "played_at must be a date (YYYY-MM-DD)" {
		t.Errorf(`patch "bad": %d %q, want 400 with the date error`, w.Code, body.Error)
	}
}

func TestListDecklistsSortParam(t *testing.T) {
	f := newFilingFixture(t)
	base := "/api/decklists?user=" + f.users["deckuser"].String()
	for _, sort := range []string{"", "created", "updated", "played"} {
		if w := f.send("deckuser", http.MethodGet, base+"&sort="+sort, "", nil); w.Code != http.StatusOK {
			t.Errorf("sort=%q: %d %s", sort, w.Code, w.Body)
		}
	}
	if w := f.send("deckuser", http.MethodGet, base+"&sort=nope", "", nil); w.Code != http.StatusBadRequest {
		t.Errorf("sort=nope: %d, want 400", w.Code)
	}
}
