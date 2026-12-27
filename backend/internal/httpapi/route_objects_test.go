package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
)

// The object a read route checks access to (PWS-140 §C2, D15): each endpoint checks
// read access only to the cube or deck its response exposes. An input that exposes
// nothing stored needs no object check.
type routeObject int

const (
	objNone routeObject = iota // exposes nothing private to a cube or deck
	objCube                    // gated by the cube read rule
	objDeck                    // gated by the deck read rule
	objSelf                    // the caller's own things (/me/*)
)

// objectRequest builds a request that reads the fixture's private object, for the
// cube and deck rows.
type objectRequest func(f *readFixture) (method, path, body string)

func cubeGet(suffix string) objectRequest {
	return func(f *readFixture) (string, string, string) {
		return http.MethodGet, "/api/cubes/" + f.privCube.ID.String() + suffix, ""
	}
}

func cubeQuery(path, extra string) objectRequest {
	return func(f *readFixture) (string, string, string) {
		return http.MethodGet, path + "?cube=" + f.privCube.ID.String() + extra, ""
	}
}

// routeObjects maps every read route in the Optional-auth and Authenticated tiers —
// every GET there, plus the two infer previews — to the object it checks. A read route
// added to server.go without a row fails TestEveryReadRouteHasAnObject, so the check
// is a decision someone writes down.
var routeObjects = map[string]struct {
	obj routeObject
	req objectRequest // for objCube / objDeck
}{
	"GET /api/cubes/{id}":         {objCube, cubeGet("")},
	"GET /api/cubes/{id}/cards":   {objCube, cubeGet("/cards")},
	"GET /api/cubes/{id}/combos":  {objCube, cubeGet("/combos")},
	"GET /api/cubes/{id}/members": {objCube, cubeGet("/members")},
	// Owner-gated: a non-member gets the read rule's 404 too.
	"GET /api/cubes/{id}/sync-status": {objCube, cubeGet("/sync-status")},
	"GET /api/cubes/{id}/invites":     {objCube, cubeGet("/invites")},
	// With ?cube= the card page lists that cube's decks; without it, only the public
	// card (TestCardWithoutCube).
	"GET /api/cards/{slug}": {objCube, func(f *readFixture) (string, string, string) {
		return http.MethodGet, "/api/cards/" + f.slug + "?cube=" + f.privCube.ID.String(), ""
	}},
	"GET /api/decklists":             {objCube, cubeQuery("/api/decklists", "")},
	"GET /api/analytics/overview":    {objCube, cubeQuery("/api/analytics/overview", "")},
	"GET /api/analytics/colors":      {objCube, cubeQuery("/api/analytics/colors", "")},
	"GET /api/analytics/color-trend": {objCube, cubeQuery("/api/analytics/color-trend", "")},
	"GET /api/analytics/cards":       {objCube, cubeQuery("/api/analytics/cards", "")},
	"GET /api/analytics/pairs": {objCube, func(f *readFixture) (string, string, string) {
		return http.MethodGet, "/api/analytics/pairs?cube=" + f.privCube.ID.String() + "&card=" + f.cardID.String(), ""
	}},
	"POST /api/decklists/infer-combos": {objCube, func(f *readFixture) (string, string, string) {
		return http.MethodPost, "/api/decklists/infer-combos",
			`{"cube_id":"` + f.privCube.ID.String() + `","decklist_raw":"1 Island"}`
	}},

	"GET /api/decklists/{id}": {objDeck, func(f *readFixture) (string, string, string) {
		return http.MethodGet, "/api/decklists/" + f.privDeck.ID.String(), ""
	}},

	// Profiles and users are public by design (PWS-140 D1); a cube listing filters to
	// readable cubes itself. infer-colors resolves only against a pool the caller can
	// already read (TestInferColorsHasNoObjectCheck).
	"GET /api/profiles/{username}":     {obj: objNone},
	"GET /api/users/{username}/cubes":  {obj: objNone},
	"GET /api/users":                   {obj: objNone},
	"GET /api/users/{username}":        {obj: objNone},
	"GET /api/cubes":                   {obj: objNone},
	"POST /api/decklists/infer-colors": {obj: objNone},
	// Site-wide banners, filtered by the caller's group and the requested pages, not by
	// any cube or deck.
	"GET /api/announcements": {obj: objNone},
	// Explore lists only public objects, whoever asks (TestExploreFiltersToPublic).
	"GET /api/explore/decks": {obj: objNone},
	"GET /api/explore/cubes": {obj: objNone},

	"GET /api/me/invites":       {obj: objSelf},
	"GET /api/me/notifications": {obj: objSelf},
	"GET /api/me/inbox/unread":  {obj: objSelf},
}

func TestEveryReadRouteHasAnObject(t *testing.T) {
	registered := map[string]bool{}
	err := chi.Walk(routeServer().Router().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+strings.TrimSuffix(route, "/")] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for r := range registered {
		tier := routeTiers[r]
		if strings.HasPrefix(r, "GET ") && (tier == tierOptional || tier == tierAuth) {
			if _, ok := routeObjects[r]; !ok {
				t.Errorf("%s is a read route with no row in routeObjects", r)
			}
		}
	}
	for r, row := range routeObjects {
		if !registered[r] {
			t.Errorf("%s is in routeObjects but not registered", r)
		}
		if (row.obj == objCube || row.obj == objDeck) != (row.req != nil) {
			t.Errorf("%s: a cube or deck row needs a request, and only those", r)
		}
	}
}

// Each cube or deck row hides its private object from a signed-in non-member and
// opens it to the object's owner.
func TestRouteObjectsHidePrivate(t *testing.T) {
	f := newReadFixture(t)
	scry, _ := fakeScryfall(t)
	h := New(f.st, config.Config{SessionCookieName: "session", SessionTTL: time.Hour, Timezone: time.UTC},
		decklist.NewResolver(f.st, scry), nil, nil).Router()
	for route, row := range routeObjects {
		if row.req == nil {
			continue
		}
		owner := "cubeowner"
		if row.obj == objDeck {
			owner = "deckuser"
		}
		for viewer, want := range map[string]int{"outsider": http.StatusNotFound, owner: http.StatusOK} {
			method, path, body := row.req(f)
			req := httptest.NewRequest(method, path, strings.NewReader(body))
			req.AddCookie(&http.Cookie{Name: "session", Value: f.sessions[viewer]})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != want {
				t.Errorf("%s as %s: %d, want %d: %s", route, viewer, w.Code, want, w.Body)
			}
		}
	}
}
