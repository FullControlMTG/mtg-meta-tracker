package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/auth"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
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

	"GET /api/cubes/{id}":                       tierOptional,
	"GET /api/cubes/{id}/cards":                 tierOptional,
	"GET /api/cubes/{id}/combos":                tierOptional,
	"GET /api/cubes/{id}/members":               tierOptional,
	"GET /api/cards/{slug}":                     tierOptional,
	"GET /api/decklists":                        tierOptional,
	"GET /api/decklists/{id}":                   tierOptional,
	"GET /api/analytics/overview":               tierOptional,
	"GET /api/analytics/colors":                 tierOptional,
	"GET /api/analytics/color-trend":            tierOptional,
	"GET /api/analytics/cards":                  tierOptional,
	"GET /api/analytics/pairs":                  tierOptional,
	"GET /api/profiles/{username}":              tierOptional,
	"GET /api/users/{username}/cubes":           tierOptional,
	"GET /api/announcements":                    tierOptional,
	"GET /api/explore/decks":                    tierOptional,
	"GET /api/explore/cubes":                    tierOptional,
	"GET /api/users":                            tierAuth,
	"GET /api/users/{username}":                 tierAuth,
	"PATCH /api/users/{id}":                     tierAuth,
	"POST /api/users/{id}/password":             tierAuth,
	"PUT /api/me/profile":                       tierAuth,
	"PUT /api/me/pins":                          tierAuth,
	"GET /api/cubes":                            tierAuth,
	"POST /api/cubes":                           tierAuth,
	"PATCH /api/cubes/{id}":                     tierAuth,
	"DELETE /api/cubes/{id}":                    tierAuth,
	"PUT /api/cubes/{id}/visibility":            tierAuth,
	"POST /api/cubes/{id}/sync":                 tierAuth,
	"GET /api/cubes/{id}/sync-status":           tierAuth,
	"POST /api/cubes/{id}/view":                 tierAuth,
	"PUT /api/cubes/{id}/star":                  tierAuth,
	"DELETE /api/cubes/{id}/star":               tierAuth,
	"POST /api/cubes/{id}/combos":               tierAuth,
	"PATCH /api/combos/{id}":                    tierAuth,
	"DELETE /api/combos/{id}":                   tierAuth,
	"DELETE /api/cubes/{id}/members/{userId}":   tierAuth,
	"PUT /api/cubes/{id}/members/{userId}/role": tierAuth,
	"POST /api/cubes/{id}/transfer":             tierAuth,
	"GET /api/cubes/{id}/invites":               tierAuth,
	"POST /api/cubes/{id}/invites":              tierAuth,
	"GET /api/me/invites":                       tierAuth,
	"POST /api/invites/{id}/accept":             tierAuth,
	"POST /api/invites/{id}/decline":            tierAuth,
	"GET /api/me/notifications":                 tierAuth,
	"POST /api/me/notifications/read-all":       tierAuth,
	"POST /api/me/notifications/{id}/read":      tierAuth,
	"GET /api/me/inbox/unread":                  tierAuth,
	"POST /api/decklists":                       tierAuth,
	"PATCH /api/decklists/{id}":                 tierAuth,
	"PATCH /api/decklists/{id}/record":          tierAuth,
	"PUT /api/decklists/{id}/visibility":        tierAuth,
	"DELETE /api/decklists/{id}":                tierAuth,
	"POST /api/decklists/infer-colors":          tierAuth,
	"POST /api/decklists/infer-combos":          tierAuth,
	"POST /api/decklists/{id}/view":             tierAuth,
	"PUT /api/decklists/{id}/star":              tierAuth,
	"DELETE /api/decklists/{id}/star":           tierAuth,

	"DELETE /api/users/{id}":               tierAdmin,
	"POST /api/admin/users":                tierAdmin,
	"POST /api/admin/analytics/recompute":  tierAdmin,
	"GET /api/admin/db/dumps":              tierAdmin,
	"GET /api/admin/db/restore":            tierAdmin,
	"POST /api/admin/db/restore":           tierAdmin,
	"GET /api/admin/announcements":         tierAdmin,
	"POST /api/admin/announcements":        tierAdmin,
	"PUT /api/admin/announcements/order":   tierAdmin,
	"PATCH /api/admin/announcements/{id}":  tierAdmin,
	"DELETE /api/admin/announcements/{id}": tierAdmin,
}

// routeServer is a Server with nothing behind it but a session store that knows one
// plain user, whose token is routeUserToken. A request that gets past the tier
// middleware reaches a handler that fails fast on the placeholder path ("x" is never
// a valid id, and no query param is sent) before it touches the store.
func routeServer() *Server {
	return &Server{
		cfg:      config.Config{Timezone: time.UTC, SessionCookieName: "session"},
		sessions: routeSessions{},
	}
}

const routeUserToken = "user-token"

type routeSessions struct{}

func (routeSessions) GetValidSessionUser(_ context.Context, id string) (*domain.User, error) {
	if id != auth.HashToken(routeUserToken) {
		return nil, store.ErrNotFound
	}
	return &domain.User{ID: uuid.New(), Username: "user", Role: domain.RoleUser}, nil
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

// routeRefusal is how the tier middleware answered: "auth" for requireAuth's (or
// requireAdmin's) 401, "admin" for requireAdmin's 403, "" when the request reached
// the handler.
func routeRefusal(h http.Handler, route, token string) string {
	method, path, _ := strings.Cut(route, " ")
	req := httptest.NewRequest(method, pathParam.ReplaceAllString(path, "x"), strings.NewReader("x"))
	if token != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: token})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	switch {
	case w.Code == http.StatusUnauthorized && body.Error == "authentication required":
		return "auth"
	case w.Code == http.StatusForbidden && body.Error == "admin required":
		return "admin"
	}
	return ""
}

// Two requests tell the tiers apart. A signed-out one is refused with 401 by the
// authenticated and admin tiers and reaches the handler everywhere else; of those
// two, a signed-in plain user's is refused with 403 by the admin tier only.
func TestRouteTiers(t *testing.T) {
	h := routeServer().Router()
	for route, want := range routeTiers {
		wantAnon, wantUser := "", ""
		switch want {
		case tierAuth:
			wantAnon = "auth"
		case tierAdmin:
			wantAnon, wantUser = "auth", "admin"
		}
		if got := routeRefusal(h, route, ""); got != wantAnon {
			t.Errorf("%s signed out: refused %q, want %q (tier %d)", route, got, wantAnon, want)
		}
		// Only a route that refuses a signed-out caller can be admin-only. Probing
		// the rest as a user would run handlers that, signed in, go to the store.
		if wantAnon == "" {
			continue
		}
		if got := routeRefusal(h, route, routeUserToken); got != wantUser {
			t.Errorf("%s as a user: refused %q, want %q (tier %d)", route, got, wantUser, want)
		}
	}
}
