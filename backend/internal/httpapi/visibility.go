package httpapi

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// Privacy writes (PWS-140 §C5, D2/D2a). A deck's visibility is its owner's or a site
// admin's to change; a cube's is its owner's, a cube admin's, or a site admin's.
// Anyone else is told what C2 lets them know: 403 if they can read the object, 404
// if they can't.

// handlePutDecklistVisibility serves PUT /decklists/{id}/visibility. A change that
// would break I1 (public deck in a private cube) or I2 (pinned deck going private) is
// refused with 409 privacy_conflict, and nothing changes.
func (s *Server) handlePutDecklistVisibility(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		IsPublic *bool `json:"is_public"`
	}
	if err := decodeJSON(r, &req); err != nil || req.IsPublic == nil {
		writeErr(w, http.StatusBadRequest, "is_public required")
		return
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	if !appctx.From(r.Context()).CanMutateOwned(d.UserID) {
		// requireDeckAccess writes the 404 for a deck the caller can't read.
		if s.requireDeckAccess(w, r, d) {
			writeErr(w, http.StatusForbidden, "only the deck's owner may change its visibility")
		}
		return
	}
	conflicts, err := s.store.SetDeckPublic(r.Context(), id, *req.IsPublic)
	switch {
	case errors.Is(err, store.ErrPrivacyConflict):
		msg := "the deck is filed under a private cube; make the cube public or remove the deck from it first"
		if !*req.IsPublic {
			msg = "the deck is pinned to its owner's profile; unpin it first"
		}
		writeCodedErr(w, http.StatusConflict, msg, "privacy_conflict",
			map[string]any{"conflicts": conflicts})
		return
	case err != nil:
		writeErr(w, statusForStoreErr(err), "could not change visibility")
		return
	}
	d, err = s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return
	}
	paths := []string{"/decks/" + id.String()}
	paths = append(paths, s.profilePaths(r, []uuid.UUID{d.UserID})...)
	s.revalidatePaths(paths)
	writeJSON(w, http.StatusOK, s.decklistView(r, d))
}

// handlePutCubeVisibility serves PUT /cubes/{id}/visibility. Going private with any
// impact on decks or pins is a dry run (409 confirm_required) until the owner resends
// with confirm: true; the cascade itself is store.SetCubePublic.
func (s *Server) handlePutCubeVisibility(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		IsPublic *bool `json:"is_public"`
		Confirm  bool  `json:"confirm"`
	}
	if err := decodeJSON(r, &req); err != nil || req.IsPublic == nil {
		writeErr(w, http.StatusBadRequest, "is_public required")
		return
	}
	if !s.requireCubeVisibilityAdmin(w, r, id) {
		return
	}
	impact, err := s.store.SetCubePublic(r.Context(), id, *req.IsPublic, req.Confirm)
	switch {
	case errors.Is(err, store.ErrConfirmRequired):
		writeCodedErr(w, http.StatusConflict,
			"making the cube private changes its decks and pins; confirm to proceed",
			"confirm_required", map[string]any{"impact": impact})
		return
	case err != nil:
		writeErr(w, statusForStoreErr(err), "could not change visibility")
		return
	}
	c, err := s.store.GetCube(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "cube not found")
		return
	}
	paths := []string{"/", "/cube/" + id.String(), "/cube/" + id.String() + "/cards"}
	for _, d := range impact.Decks {
		paths = append(paths, "/decks/"+d.ID.String())
	}
	paths = append(paths, s.profilePaths(r, impact.AffectedUsers)...)
	s.revalidatePaths(paths)
	writeJSON(w, http.StatusOK, map[string]any{"cube": c, "impact": impact})
}

// requireCubeVisibilityAdmin gates a cube's visibility to its owner, a cube admin or a
// site admin. Unlike requireCubeAdmin, a caller who can read the cube (a member, or
// anyone for a public cube) gets 403; anyone else 404, as for a read.
func (s *Server) requireCubeVisibilityAdmin(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID) bool {
	caller := appctx.From(r.Context())
	if caller.IsAdmin() {
		exists, err := s.store.CubeExists(r.Context(), cubeID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not check cube access")
			return false
		}
		if !exists {
			writeErr(w, http.StatusNotFound, "cube not found")
		}
		return exists
	}
	admin, err := s.store.IsCubeAdmin(r.Context(), cubeID, caller.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube role")
		return false
	}
	if admin {
		return true
	}
	if s.requireCubeAccess(w, r, cubeID) {
		writeErr(w, http.StatusForbidden, "only the cube owner or an admin may do that")
	}
	return false
}

// profilePaths are the public profile pages (/<username>) of the given users, which
// show their pins and public decks and so go stale when either changes.
func (s *Server) profilePaths(r *http.Request, userIDs []uuid.UUID) []string {
	users, err := s.store.GetUsersByIDs(r.Context(), userIDs)
	if err != nil {
		return nil
	}
	paths := make([]string, 0, len(users))
	for _, id := range userIDs {
		if u, ok := users[id]; ok {
			paths = append(paths, "/"+u.Username)
		}
	}
	return paths
}
