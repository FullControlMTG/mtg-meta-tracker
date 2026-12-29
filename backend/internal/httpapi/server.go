package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/dbrestore"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/decklist"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/images"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/revalidate"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

type Server struct {
	store *store.Store
	// members is store, narrowed to what the access helpers read; see memberStore.
	members memberStore
	// sessions is store, narrowed to the session lookup resolveCaller does, so the
	// route tier test can sign a caller in without a database.
	sessions sessionStore
	cfg      config.Config
	resolver *decklist.Resolver
	images   *images.Cache
	restore  *dbrestore.Runner
}

func New(s *store.Store, cfg config.Config, resolver *decklist.Resolver, imgs *images.Cache,
	restore *dbrestore.Runner) *Server {
	return &Server{
		store:    s,
		members:  s,
		sessions: s,
		cfg:      cfg,
		resolver: resolver,
		images:   imgs,
		restore:  restore,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	// Before resolveCaller: during a restore even the session lookup would wait on
	// the tables being rebuilt.
	r.Use(s.maintenance)
	r.Use(s.resolveCaller)

	// Every route lives in exactly one of the four tiers below. New routes
	// join a tier — they do not sit outside — so a reviewer opening this file
	// can tell at a glance what a caller has to prove to hit each endpoint.
	// routes_test.go pins every route to its tier.
	//
	//   Public         — no session required, and nothing per-object to gate.
	//                    Reserved for auth handshakes, liveness, the server's
	//                    own calendar, and the raw card-image proxy. Card art
	//                    is public information (Scryfall serves the same bytes
	//                    to the world), and the URL leaks nothing beyond "this
	//                    card id exists in the cache."
	//   Optional auth  — reads of cubes, decks, profiles and announcement
	//                    banners. No session is required, but the handler
	//                    enforces the visibility rules (requireCubeAccess,
	//                    requireDeckAccess, readableDecks, groupFor): a
	//                    signed-out caller sees only what is public, a
	//                    signed-in one also what their membership, ownership
	//                    or admin role opens. Nothing here writes.
	//   Authenticated  — signed-in user. Every write, and every read of the
	//                    caller's own things (their cubes, invites, inbox).
	//   Admin          — moderation and configuration. Requires an admin
	//                    role in addition to being authenticated.
	//
	// Object-level ownership checks (e.g., "only the deck's author may edit
	// it") stay inside the handler via appctx.Caller.Owns / CanMutateOwned.
	// Middleware only knows "authenticated" and "admin"; it cannot know
	// which deck a request is about.
	r.Route("/api", func(r chi.Router) {
		// --- Public ---
		r.Group(func(r chi.Router) {
			r.Get("/health", s.handleHealth)
			r.Post("/auth/login", s.handleLogin)
			r.Post("/auth/logout", s.handleLogout)
			r.Get("/auth/me", s.handleMe)
			// The card-image proxy is <img src> fodder — same bytes Scryfall
			// serves publicly, cached at this origin so authenticated pages
			// don't need to embed cookies in image URLs.
			r.Get("/cards/{id}/image", s.handleCardImage)
			// Random card-id sampler for the anonymous login page's marquee
			// background. Returns Scryfall UUIDs only — no attribution to
			// any cube or user — so it stays inside the "card data" the
			// image proxy already exposes.
			r.Get("/cards/sample", s.handleSampleCards)
			// The playgroup's calendar day is server-only knowledge but not
			// user-scoped; the login form asks for it before there is a user.
			r.Get("/today", s.handleToday)
		})

		// --- Optional auth ---
		// No requireAuth: each handler gates on the object it reads, and a
		// caller who can't read it gets 404 whether signed in or not.
		r.Group(func(r chi.Router) {
			r.Get("/cubes/{id}", s.handleGetCube)
			r.Get("/cubes/{id}/cards", s.handleGetCubeCards)
			r.Get("/cubes/{id}/combos", s.handleListCombos)
			r.Get("/cubes/{id}/members", s.handleListCubeMembers)

			// Per-card detail. The card itself is public; with ?cube= it also
			// names the cube's decks that play it, filtered to the readable ones.
			r.Get("/cards/{slug}", s.handleGetCard)

			r.Get("/decklists", s.handleListDecklists)
			r.Get("/decklists/{id}", s.handleGetDecklist)

			// Analytics — every stat here is derived from a cube's decks and
			// games, so it is as readable as the cube.
			r.Get("/analytics/overview", s.handleAnalyticsOverview)
			r.Get("/analytics/colors", s.handleAnalyticsColors)
			r.Get("/analytics/color-trend", s.handleAnalyticsColorTrend)
			r.Get("/analytics/cards", s.handleAnalyticsCards)
			r.Get("/analytics/pairs", s.handleAnalyticsPairs)

			// Profiles are public by design (PWS-140 D1).
			r.Get("/profiles/{username}", s.handleGetProfile)
			r.Get("/users/{username}/cubes", s.handleListUserCubes)

			// Banners for the requested pages: only the enabled ones for the
			// caller's group, so there is nothing per-object to gate.
			r.Get("/announcements", s.handleListVisibleAnnouncements)

			// Explore lists public objects only (PWS-199 D4), the same for every
			// caller bar the starred flag, so there is no object to gate.
			r.Get("/explore/decks", s.handleExploreDecks)
			r.Get("/explore/cubes", s.handleExploreCubes)
		})

		// --- Authenticated ---
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)

			// Users
			r.Get("/users", s.handleListUsers)
			r.Get("/users/{username}", s.handleGetUser)
			r.Patch("/users/{id}", s.handlePatchUser)
			r.Post("/users/{id}/password", s.handleSetPassword)

			// Profile and pins — the caller's own.
			r.Put("/me/profile", s.handlePutProfile)
			r.Put("/me/pins", s.handlePutPins)

			// Cubes — any signed-in user may create one and becomes its owner.
			// Cube administration (edit, sync, combos, invites, visibility,
			// removing plain members) is gated owner, cube admin or site admin
			// inside the handlers, not by tier; delete, removing an admin,
			// promoting/demoting admins and transfer are owner or site admin only
			// (a cube admin may step themselves down).
			r.Get("/cubes", s.handleListCubes)
			r.Post("/cubes", s.handleCreateCube)
			r.Patch("/cubes/{id}", s.handlePatchCube)
			r.Delete("/cubes/{id}", s.handleDeleteCube)
			r.Put("/cubes/{id}/visibility", s.handlePutCubeVisibility)
			r.Post("/cubes/{id}/sync", s.handleSyncCube)
			r.Get("/cubes/{id}/sync-status", s.handleCubeSyncStatus)

			// Views and stars: per-user rows, gated on reading the cube.
			r.Post("/cubes/{id}/view", s.handleRecordCubeView)
			r.Put("/cubes/{id}/star", s.handleStarCube)
			r.Delete("/cubes/{id}/star", s.handleUnstarCube)
			r.Post("/cubes/{id}/combos", s.handleCreateCombo)
			r.Patch("/combos/{id}", s.handlePatchCombo)
			r.Delete("/combos/{id}", s.handleDeleteCombo)

			// Membership + invites.
			r.Delete("/cubes/{id}/members/{userId}", s.handleRemoveCubeMember)
			r.Put("/cubes/{id}/members/{userId}/role", s.handleSetCubeMemberRole)
			r.Post("/cubes/{id}/transfer", s.handleTransferCube)
			r.Get("/cubes/{id}/invites", s.handleListCubeInvites)
			r.Post("/cubes/{id}/invites", s.handleInviteToCube)
			r.Get("/me/invites", s.handleMyInvites)
			r.Post("/invites/{id}/accept", s.handleAcceptInvite)
			r.Post("/invites/{id}/decline", s.handleDeclineInvite)

			// Inbox: system notifications, plus the unread counts the user
			// dropdown badges (pending invites and unread notifications).
			r.Get("/me/notifications", s.handleListNotifications)
			r.Post("/me/notifications/read-all", s.handleReadAllNotifications)
			r.Post("/me/notifications/{id}/read", s.handleReadNotification)
			r.Get("/me/inbox/unread", s.handleInboxUnread)

			// Decklists
			r.Post("/decklists", s.handleCreateDecklist)
			r.Patch("/decklists/{id}", s.handlePatchDecklist)
			r.Patch("/decklists/{id}/record", s.handlePatchDecklistRecord)
			r.Put("/decklists/{id}/visibility", s.handlePutDecklistVisibility)
			r.Delete("/decklists/{id}", s.handleDeleteDecklist)
			r.Post("/decklists/infer-colors", s.handleInferColors)
			r.Post("/decklists/infer-combos", s.handleInferCombos)

			// Views and stars: per-user rows, gated on reading the deck.
			r.Post("/decklists/{id}/view", s.handleRecordDeckView)
			r.Put("/decklists/{id}/star", s.handleStarDeck)
			r.Delete("/decklists/{id}/star", s.handleUnstarDeck)
		})

		// --- Admin ---
		r.Group(func(r chi.Router) {
			r.Use(s.requireAdmin)

			// Site administration: user management and a manual analytics rebuild.
			// Cube management moved to the authenticated tier (owner-gated).
			r.Delete("/users/{id}", s.handleDeleteUser)
			r.Post("/admin/users", s.handleCreateUser)
			r.Post("/admin/analytics/recompute", s.handleRecomputeAnalytics)

			// Flash the database from a dump in DUMP_DIR. Destructive; see
			// handleStartRestore.
			r.Get("/admin/db/dumps", s.handleListDumps)
			r.Get("/admin/db/restore", s.handleRestoreStatus)
			r.Post("/admin/db/restore", s.handleStartRestore)

			// Announcement banners. /order is a static segment, which chi matches
			// before {id} whatever the method, so a reorder is never read as an id.
			r.Get("/admin/announcements", s.handleListAnnouncements)
			r.Post("/admin/announcements", s.handleCreateAnnouncement)
			r.Put("/admin/announcements/order", s.handleReorderAnnouncements)
			r.Patch("/admin/announcements/{id}", s.handlePatchAnnouncement)
			r.Delete("/admin/announcements/{id}", s.handleDeleteAnnouncement)
		})
	})
	return r
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "time": time.Now().UTC()})
}

// revalidatePaths best-effort fires the Next.js revalidation webhook for the
// given paths without blocking the response. The request context is cancelled
// once we return, so it runs on a background context.
func (s *Server) revalidatePaths(paths []string) {
	go revalidate.Post(context.Background(), nil, s.cfg.RevalidateURL, s.cfg.RevalidateSecret, paths)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// writeNotImplemented answers a route that is registered ahead of its handler, so
// the frontend can treat it as "not available yet" rather than a missing route.
func writeNotImplemented(w http.ResponseWriter) {
	writeErr(w, http.StatusNotImplemented, "not implemented")
}

// apiError carries the response a failed helper wants written, so validation
// shared by several handlers can report its own status instead of collapsing to
// a single one at the call site. Write it with writeAPIErr.
type apiError struct {
	status int
	msg    string
}

func (e apiError) Error() string { return e.msg }

func writeAPIErr(w http.ResponseWriter, err error) {
	var ae apiError
	if errors.As(err, &ae) {
		writeErr(w, ae.status, ae.msg)
		return
	}
	writeErr(w, http.StatusInternalServerError, "internal error")
}

func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func statusForStoreErr(err error) int {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
