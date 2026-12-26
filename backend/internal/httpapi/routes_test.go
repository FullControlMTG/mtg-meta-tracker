package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
)

type tier int

const (
	tierPublic tier = iota
	tierOptional
	tierAuth
	tierAdmin
)

// routeTiers is every route the API serves and the tier it must sit in. A route added
// to server.go without an entry here fails TestEveryRouteHasATier, so the tier is a
// decision someone writes down, not an accident of which group it landed in.
var routeTiers = map[string]tier{
	"GET /api/health":           tierPublic,
	"POST /api/auth/login":      tierPublic,
	"POST /api/auth/logout":     tierPublic,
	"GET /api/auth/me":          tierPublic,
	"GET /api/cards/{id}/image": tierPublic,
	"GET /api/cards/sample":     tierPublic,
	"GET /api/today":            tierPublic,

	"GET /api/cubes/{id}":                     tierOptional,
	"GET /api/cubes/{id}/cards":               tierOptional,
	"GET /api/cubes/{id}/combos":              tierOptional,
	"GET /api/cubes/{id}/members":             tierOptional,
	"GET /api/cards/{slug}":                   tierOptional,
	"GET /api/decklists":                      tierOptional,
	"GET /api/decklists/{id}":                 tierOptional,
	"GET /api/analytics/overview":             tierOptional,
	"GET /api/analytics/colors":               tierOptional,
	"GET /api/analytics/color-trend":          tierOptional,
	"GET /api/analytics/cards":                tierOptional,
	"GET /api/analytics/pairs":                tierOptional,
	"GET /api/profiles/{username}":            tierOptional,
	"GET /api/users/{username}/cubes":         tierOptional,
	"GET /api/users":                          tierAuth,
	"GET /api/users/{username}":               tierAuth,
	"PATCH /api/users/{id}":                   tierAuth,
	"POST /api/users/{id}/password":           tierAuth,
	"PUT /api/me/profile":                     tierAuth,
	"PUT /api/me/pins":                        tierAuth,
	"GET /api/cubes":                          tierAuth,
	"POST /api/cubes":                         tierAuth,
	"PATCH /api/cubes/{id}":                   tierAuth,
	"DELETE /api/cubes/{id}":                  tierAuth,
	"PUT /api/cubes/{id}/visibility":          tierAuth,
	"POST /api/cubes/{id}/sync":               tierAuth,
	"GET /api/cubes/{id}/sync-status":         tierAuth,
	"POST /api/cubes/{id}/combos":             tierAuth,
	"PATCH /api/combos/{id}":                  tierAuth,
	"DELETE /api/combos/{id}":                 tierAuth,
	"DELETE /api/cubes/{id}/members/{userId}": tierAuth,
	"GET /api/cubes/{id}/invites":             tierAuth,
	"POST /api/cubes/{id}/invites":            tierAuth,
	"GET /api/me/invites":                     tierAuth,
	"POST /api/invites/{id}/accept":           tierAuth,
	"POST /api/invites/{id}/decline":          tierAuth,
	"GET /api/me/notifications":               tierAuth,
	"POST /api/me/notifications/read-all":     tierAuth,
	"POST /api/me/notifications/{id}/read":    tierAuth,
	"GET /api/me/inbox/unread":                tierAuth,
	"POST /api/decklists":                     tierAuth,
	"PATCH /api/decklists/{id}":               tierAuth,
	"PATCH /api/decklists/{id}/record":        tierAuth,
	"PUT /api/decklists/{id}/visibility":      tierAuth,
	"DELETE /api/decklists/{id}":              tierAuth,
	"POST /api/decklists/infer-colors":        tierAuth,
	"POST /api/decklists/infer-combos":        tierAuth,

	"DELETE /api/users/{id}":              tierAdmin,
	"POST /api/admin/users":               tierAdmin,
	"POST /api/admin/analytics/recompute": tierAdmin,
	"GET /api/admin/db/dumps":             tierAdmin,
	"GET /api/admin/db/restore":           tierAdmin,
	"POST /api/admin/db/restore":          tierAdmin,
}

// routeServer is a Server with nothing behind it. A request that gets past the tier
// middleware reaches a handler that fails fast on the placeholder path ("x" is never
// a valid id, and no query param is sent) before it touches the store.
func routeServer() *Server {
	return &Server{cfg: config.Config{Timezone: time.UTC, SessionCookieName: "session"}}
}

func TestEveryRouteHasATier(t *testing.T) {
	var registered []string
	err := chi.Walk(routeServer().Router().(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered = append(registered, method+" "+strings.TrimSuffix(route, "/"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(registered)
	seen := map[string]bool{}
	for _, r := range registered {
		seen[r] = true
		if _, ok := routeTiers[r]; !ok {
			t.Errorf("%s is registered but has no tier in routeTiers", r)
		}
	}
	for r := range routeTiers {
		if !seen[r] {
			t.Errorf("%s is in routeTiers but not registered", r)
		}
	}
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// An anonymous request tells the tiers apart: requireAuth and requireAdmin answer
// with their own messages before any handler runs, and every other route lets the
// request through to its handler.
func TestRouteTiers(t *testing.T) {
	h := routeServer().Router()
	for route, want := range routeTiers {
		method, path, _ := strings.Cut(route, " ")
		req := httptest.NewRequest(method, pathParam.ReplaceAllString(path, "x"), strings.NewReader("x"))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		var body struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &body)
		switch {
		case w.Code == http.StatusUnauthorized && body.Error == "authentication required":
			if want != tierAuth {
				t.Errorf("%s: rejected as authenticated-only, want tier %d", route, want)
			}
		case w.Code == http.StatusForbidden && body.Error == "admin required":
			if want != tierAdmin {
				t.Errorf("%s: rejected as admin-only, want tier %d", route, want)
			}
		default:
			if want == tierAuth || want == tierAdmin {
				t.Errorf("%s: anonymous request reached the handler (status %d)", route, w.Code)
			}
		}
	}
}

// The routes registered ahead of their handlers answer 501, so a client can tell
// "not built yet" from a missing route.
func TestStubRoutesNotImplemented(t *testing.T) {
	s := routeServer()
	for name, h := range map[string]http.HandlerFunc{
		"decklist visibility": s.handlePutDecklistVisibility,
		"cube visibility":     s.handlePutCubeVisibility,
		"notifications":       s.handleListNotifications,
		"read notification":   s.handleReadNotification,
		"read all":            s.handleReadAllNotifications,
		"inbox unread":        s.handleInboxUnread,
		"get profile":         s.handleGetProfile,
		"put profile":         s.handlePutProfile,
		"put pins":            s.handlePutPins,
		"user cubes":          s.handleListUserCubes,
	} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != http.StatusNotImplemented || !strings.Contains(w.Body.String(), `"not implemented"`) {
			t.Errorf("%s: status %d body %s", name, w.Code, w.Body)
		}
	}
	// The optional-tier stubs answer through the router too, signed out.
	for _, path := range []string{"/api/profiles/someone", "/api/users/someone/cubes"} {
		w := httptest.NewRecorder()
		s.Router().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotImplemented {
			t.Errorf("%s: status %d, want 501", path, w.Code)
		}
	}
}
