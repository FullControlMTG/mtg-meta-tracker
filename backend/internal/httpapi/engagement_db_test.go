package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func deckPath(id uuid.UUID, suffix string) string {
	return "/api/decklists/" + id.String() + suffix
}

func (f *readFixture) wantStatus(method, viewer, path string, want int) {
	f.t.Helper()
	if w := f.do(method, viewer, path, ""); w.Code != want {
		f.t.Errorf("%s %s as %q = %d %s, want %d", method, path, viewer, w.Code, w.Body, want)
	}
}

func (f *readFixture) engagementRows(table string, deck uuid.UUID) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM `+table+` WHERE decklist_id=$1`, deck)
}

// A view is counted once per signed-in reader, never for the owner, and only on a
// deck the caller can read.
func TestRecordDeckView(t *testing.T) {
	f := newReadFixture(t)
	view := deckPath(f.pubDeck.ID, "/view")

	f.wantStatus(http.MethodPost, "outsider", view, http.StatusNoContent)
	f.wantStatus(http.MethodPost, "outsider", view, http.StatusNoContent)
	f.wantStatus(http.MethodPost, "member", view, http.StatusNoContent)
	f.wantStatus(http.MethodPost, "deckuser", view, http.StatusNoContent) // D2: owner, no row
	if n := f.engagementRows("decklist_views", f.pubDeck.ID); n != 2 {
		t.Errorf("views = %d, want 2 (outsider and member, once each)", n)
	}

	f.wantStatus(http.MethodPost, "", view, http.StatusUnauthorized)
	f.wantStatus(http.MethodPost, "outsider", deckPath(f.privDeck.ID, "/view"), http.StatusNotFound)
	f.wantStatus(http.MethodPost, "outsider", deckPath(uuid.New(), "/view"), http.StatusNotFound)
	f.wantStatus(http.MethodPost, "outsider", "/api/decklists/x/view", http.StatusBadRequest)
	// Read access is all it takes: a member of the private cube may view its deck.
	f.wantStatus(http.MethodPost, "member", deckPath(f.privInPriv.ID, "/view"), http.StatusNoContent)
	if n := f.engagementRows("decklist_views", f.privDeck.ID); n != 0 {
		t.Errorf("unreadable deck got %d views", n)
	}
}

// A view writes nothing to decklists, so neither the deck's updated_at nor its
// cubes' (trigger-maintained, 0003) moves.
func TestDeckViewKeepsUpdatedAt(t *testing.T) {
	f := newReadFixture(t)
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	f.exec(`UPDATE cubes SET updated_at=$1`, old)
	f.exec(`ALTER TABLE decklists DISABLE TRIGGER USER`)
	f.exec(`UPDATE decklists SET updated_at=$1`, old)
	f.exec(`ALTER TABLE decklists ENABLE TRIGGER USER`)
	f.exec(`UPDATE cubes SET updated_at=$1`, old)

	f.wantStatus(http.MethodPost, "outsider", deckPath(f.pubInPub.ID, "/view"), http.StatusNoContent)
	f.wantStatus(http.MethodPut, "outsider", deckPath(f.pubInPub.ID, "/star"), http.StatusNoContent)

	if n := f.count(`SELECT count(*) FROM decklists WHERE id=$1 AND updated_at=$2`, f.pubInPub.ID, old); n != 1 {
		t.Error("a view or star moved the deck's updated_at")
	}
	if n := f.count(`SELECT count(*) FROM cubes WHERE id=$1 AND updated_at=$2`, f.pubCube.ID, old); n != 1 {
		t.Error("a view or star moved the cube's updated_at")
	}
}

func TestDeckStar(t *testing.T) {
	f := newReadFixture(t)
	star := deckPath(f.pubDeck.ID, "/star")

	f.wantStatus(http.MethodPut, "outsider", star, http.StatusNoContent)
	f.wantStatus(http.MethodPut, "outsider", star, http.StatusNoContent)
	if n := f.engagementRows("decklist_stars", f.pubDeck.ID); n != 1 {
		t.Errorf("stars after two PUTs = %d, want 1", n)
	}
	f.wantStatus(http.MethodDelete, "outsider", star, http.StatusNoContent)
	f.wantStatus(http.MethodDelete, "outsider", star, http.StatusNoContent)
	if n := f.engagementRows("decklist_stars", f.pubDeck.ID); n != 0 {
		t.Errorf("stars after unstar = %d, want 0", n)
	}

	w := f.do(http.MethodPut, "deckuser", star, "")
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), `"cannot star your own deck"`) {
		t.Errorf("owner star = %d %s, want 403 cannot star your own deck", w.Code, w.Body)
	}
	f.wantStatus(http.MethodDelete, "deckuser", star, http.StatusNoContent)

	f.wantStatus(http.MethodPut, "", star, http.StatusUnauthorized)
	f.wantStatus(http.MethodDelete, "", star, http.StatusUnauthorized)
	priv := deckPath(f.privDeck.ID, "/star")
	f.wantStatus(http.MethodPut, "outsider", priv, http.StatusNotFound)
	f.wantStatus(http.MethodDelete, "outsider", priv, http.StatusNotFound)
	f.wantStatus(http.MethodPut, "admin", priv, http.StatusNoContent)
}

// D3: a deck going private keeps its counts; a deck's delete takes them with it.
func TestDeckEngagementLifecycle(t *testing.T) {
	f := newReadFixture(t)
	f.wantStatus(http.MethodPost, "outsider", deckPath(f.pubDeck.ID, "/view"), http.StatusNoContent)
	f.wantStatus(http.MethodPut, "outsider", deckPath(f.pubDeck.ID, "/star"), http.StatusNoContent)

	f.exec(`UPDATE decklists SET is_public=false WHERE id=$1`, f.pubDeck.ID)
	if f.engagementRows("decklist_views", f.pubDeck.ID) != 1 || f.engagementRows("decklist_stars", f.pubDeck.ID) != 1 {
		t.Error("going private dropped the deck's counts")
	}
	// ...but the outsider can no longer reach it.
	f.wantStatus(http.MethodDelete, "outsider", deckPath(f.pubDeck.ID, "/star"), http.StatusNotFound)

	if err := f.st.DeleteDecklist(context.Background(), f.pubDeck.ID); err != nil {
		t.Fatal(err)
	}
	if f.engagementRows("decklist_views", f.pubDeck.ID)+f.engagementRows("decklist_stars", f.pubDeck.ID) != 0 {
		t.Error("engagement rows survived the deck's delete")
	}
}

type engagementJSON struct {
	ViewCount *int  `json:"view_count"`
	StarCount *int  `json:"star_count"`
	Starred   *bool `json:"starred"`
	Decklist  struct {
		ID uuid.UUID `json:"id"`
	} `json:"decklist"`
}

func (e engagementJSON) is(views, stars int, starred bool) bool {
	return e.ViewCount != nil && *e.ViewCount == views && e.StarCount != nil && *e.StarCount == stars &&
		e.Starred != nil && *e.Starred == starred
}

func TestDeckEngagementInResponses(t *testing.T) {
	f := newReadFixture(t)
	d := f.pubInPub
	for _, viewer := range []string{"outsider", "member"} {
		f.wantStatus(http.MethodPost, viewer, deckPath(d.ID, "/view"), http.StatusNoContent)
		f.wantStatus(http.MethodPut, viewer, deckPath(d.ID, "/star"), http.StatusNoContent)
	}
	f.wantStatus(http.MethodPost, "admin", deckPath(d.ID, "/view"), http.StatusNoContent)

	for viewer, starred := range map[string]bool{"outsider": true, "admin": false, "": false} {
		w := f.get(viewer, deckPath(d.ID, ""))
		var got engagementJSON
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode %s: %v", w.Body, err)
		}
		if !got.is(3, 2, starred) {
			t.Errorf("detail as %q = %s, want 3 views, 2 stars, starred %v", viewer, w.Body, starred)
		}
	}

	w := f.get("outsider", "/api/decklists?cube="+f.pubCube.ID.String())
	var items []engagementJSON
	if err := json.Unmarshal(w.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode %s: %v", w.Body, err)
	}
	seen := 0
	for _, it := range items {
		switch it.Decklist.ID {
		case d.ID:
			seen++
			if !it.is(3, 2, true) {
				t.Errorf("listed deck engagement = %+v, want 3/2/starred", it)
			}
		default:
			seen++
			if !it.is(0, 0, false) {
				t.Errorf("untouched deck %s engagement = %+v, want zeros", it.Decklist.ID, it)
			}
		}
	}
	if seen == 0 {
		t.Fatalf("listing returned no decks: %s", w.Body)
	}
}
