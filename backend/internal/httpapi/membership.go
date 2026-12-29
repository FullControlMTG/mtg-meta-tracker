package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// handleListCubeMembers returns a cube's members — the pool the deck-owner picker
// draws from — each with their effective cube_role. It is as readable as the cube
// (PWS-140 D17): anyone for a public cube, signed out included; members and admins
// for a private one.
func (s *Server) handleListCubeMembers(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.requireCubeAccess(w, r, id) {
		return
	}
	members, err := s.store.ListCubeMembers(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list members")
		return
	}
	out := make([]map[string]any, len(members))
	for i, m := range members {
		view := m.Public()
		view["cube_role"] = m.Role
		out[i] = view
	}
	writeJSON(w, http.StatusOK, out)
}

// handleInviteToCube invites an existing user (by username) to a cube: the owner, a
// cube admin or a site admin only. There is no public signup, so the invitee already
// has an account.
func (s *Server) handleInviteToCube(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.requireCubeAdmin(w, r, id) {
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	invitee, err := s.store.GetUserByUsername(r.Context(), strings.TrimSpace(req.Username))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "no such user")
		return
	}
	if member, _ := s.store.IsCubeMember(r.Context(), id, invitee.ID); member {
		writeErr(w, http.StatusConflict, "already a member")
		return
	}
	if _, err := s.store.CreateInvite(r.Context(), id, invitee.ID, appctx.From(r.Context()).UserID); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not create invite")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"status": "invited"})
}

// handleListCubeInvites returns a cube's outstanding invites, for the manage panel.
func (s *Server) handleListCubeInvites(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.requireCubeAdmin(w, r, id) {
		return
	}
	invites, err := s.store.ListCubeInvites(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list invites")
		return
	}
	writeJSON(w, http.StatusOK, invites)
}

// handleRemoveCubeMember drops a member. A cube admin may remove plain members; only
// the owner (or a site admin) may remove an admin, and the role goes with the
// membership. The owner cannot be removed.
func (s *Server) handleRemoveCubeMember(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	if !s.requireCubeAdmin(w, r, id) {
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid user id")
		return
	}
	if !s.mayRemoveMember(w, r, id, userID) {
		return
	}
	if err := s.store.RemoveCubeMember(r.Context(), id, userID); err != nil {
		msg := "could not remove member"
		if err == store.ErrConflict {
			msg = "cannot remove the owner; transfer ownership first"
		}
		writeErr(w, statusForStoreErr(err), msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mayRemoveMember refuses a cube admin removing another admin: that needs the owner
// or a site admin. Any other target — a plain member, the owner (the store's 409),
// a non-member (its 404) — is left to RemoveCubeMember.
func (s *Server) mayRemoveMember(w http.ResponseWriter, r *http.Request, cubeID, userID uuid.UUID) bool {
	role, err := s.store.CubeRole(r.Context(), cubeID, userID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube role")
		return false
	}
	if role != domain.CubeRoleAdmin {
		return true
	}
	caller := appctx.From(r.Context())
	if caller.IsAdmin() {
		return true
	}
	owner, err := s.store.IsCubeOwner(r.Context(), cubeID, caller.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube ownership")
		return false
	}
	if !owner {
		writeErr(w, http.StatusForbidden, "only the cube owner may remove an admin")
	}
	return owner
}

// handleSetCubeMemberRole promotes a member to admin or demotes an admin to member.
// Only the owner (or a site admin) manages admins, except that a cube admin may step
// themselves down. The owner's role can't change here: ownership moves by transfer.
// Setting the role a member already has is a 200 that changes and notifies nothing.
func (s *Server) handleSetCubeMemberRole(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	userID, err := uuid.Parse(chi.URLParam(r, "userId"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid user id")
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	// The gate depends on the request: stepping yourself down needs only the
	// admin-level gate, anything else is the owner's call.
	stepDown := userID == appctx.From(r.Context()).UserID && req.Role == domain.CubeRoleMember
	gate := s.requireCubeOwner
	if stepDown {
		gate = s.requireCubeAdmin
	}
	if !gate(w, r, id) {
		return
	}
	if req.Role != domain.CubeRoleAdmin && req.Role != domain.CubeRoleMember {
		writeErr(w, http.StatusBadRequest, "role must be admin or member")
		return
	}
	changed, err := s.store.SetCubeMemberRole(r.Context(), id, userID, req.Role)
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(w, http.StatusNotFound, "member not found")
		return
	case errors.Is(err, store.ErrConflict):
		writeErr(w, http.StatusConflict, "the owner's role can't be changed; transfer ownership instead")
		return
	case err != nil:
		writeErr(w, http.StatusInternalServerError, "could not set role")
		return
	}
	if changed {
		if req.Role == domain.CubeRoleAdmin {
			s.notifyAdminGranted(r, id, userID)
		}
		// Profile cube lists badge the role, and are ISR.
		s.revalidateProfiles(r, userID)
	}
	writeJSON(w, http.StatusOK, map[string]string{"user_id": userID.String(), "role": req.Role})
}

// notifyAdminGranted tells a newly promoted admin. The role change has already
// committed, so a failed notification is logged rather than failing the request.
func (s *Server) notifyAdminGranted(r *http.Request, cubeID, userID uuid.UUID) {
	c, err := s.store.GetCube(r.Context(), cubeID)
	if err == nil {
		link := "/cube/" + cubeID.String() + "/manage"
		payload, _ := json.Marshal(map[string]any{"cube_id": cubeID})
		err = s.store.CreateNotification(r.Context(), &store.Notification{
			UserID:  userID,
			Kind:    store.NotificationCubeAdminGranted,
			Title:   "You're now an admin of " + c.Name,
			Link:    &link,
			Payload: payload,
		})
	}
	if err != nil {
		log.Printf("cube %s: admin-granted notification for %s: %v", cubeID, userID, err)
	}
}

// revalidateProfiles refreshes the given users' profile pages, which badge their
// role on each cube. A profile lives at /<username>; /users/<username> only
// redirects there, so revalidating it would purge nothing.
func (s *Server) revalidateProfiles(r *http.Request, userIDs ...uuid.UUID) {
	var paths []string
	for _, id := range userIDs {
		if u, err := s.store.GetUserByID(r.Context(), id); err == nil {
			paths = append(paths, "/"+u.Username)
		}
	}
	if len(paths) > 0 {
		s.revalidatePaths(paths)
	}
}

// handleMyInvites returns the caller's pending invites, for their dashboard.
func (s *Server) handleMyInvites(w http.ResponseWriter, r *http.Request) {
	invites, err := s.store.ListUserInvites(r.Context(), appctx.From(r.Context()).UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list invites")
		return
	}
	writeJSON(w, http.StatusOK, invites)
}

// handleAcceptInvite / handleDeclineInvite: only the invitee may respond.
func (s *Server) handleAcceptInvite(w http.ResponseWriter, r *http.Request) {
	s.respondToInvite(w, r, true)
}

func (s *Server) handleDeclineInvite(w http.ResponseWriter, r *http.Request) {
	s.respondToInvite(w, r, false)
}

func (s *Server) respondToInvite(w http.ResponseWriter, r *http.Request, accept bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	invitee, err := s.store.GetInviteRecipient(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "invite not found")
		return
	}
	if invitee != appctx.From(r.Context()).UserID {
		writeErr(w, http.StatusForbidden, "not your invite")
		return
	}
	if accept {
		err = s.store.AcceptInvite(r.Context(), id)
	} else {
		err = s.store.DeclineInvite(r.Context(), id)
	}
	if err != nil {
		writeErr(w, statusForStoreErr(err), "could not respond to invite")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
