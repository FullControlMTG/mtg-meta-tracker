package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// handleTransferCube hands a cube to one of its admins: owner or site admin only, the
// site admin also for an orphaned cube. The caller must type the cube's name, checked
// here as well as in the UI, since the old owner can't take it back. The store
// demotes the old owner to admin and notifies the new owner in the same transaction.
// The response is the cube view, with the caller's new viewer_role.
func (s *Server) handleTransferCube(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.requireCubeOwner(w, r, id) {
		return
	}
	var req struct {
		NewOwnerID  string `json:"new_owner_id"`
		ConfirmName string `json:"confirm_name"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	newOwnerID, err := uuid.Parse(req.NewOwnerID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid new_owner_id")
		return
	}
	c, err := s.store.GetCube(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "cube not found")
		return
	}
	if strings.TrimSpace(req.ConfirmName) != c.Name {
		writeErr(w, http.StatusBadRequest, "confirm_name does not match the cube name")
		return
	}
	oldOwnerID, err := s.store.TransferCubeOwnership(r.Context(), id, newOwnerID)
	switch {
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, "the new owner must be an admin of this cube")
		return
	case err != nil:
		writeErr(w, statusForStoreErr(err), "could not transfer cube")
		return
	}
	if c, err = s.store.GetCube(r.Context(), id); err != nil {
		writeErr(w, statusForStoreErr(err), "cube not found")
		return
	}
	s.revalidatePaths([]string{"/", "/cube/" + id.String()})
	if oldOwnerID != nil {
		s.revalidateProfiles(r, *oldOwnerID, newOwnerID)
	} else {
		s.revalidateProfiles(r, newOwnerID)
	}
	writeJSON(w, http.StatusOK, s.cubeViewFor(r, c))
}
