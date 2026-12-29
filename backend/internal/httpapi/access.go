package httpapi

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// Read access follows PWS-140 §C2: a public cube or deck is readable by anyone, signed
// out included; a private one by its members (and, for a deck, its owner). Cube
// ownership and the cube admin role stay the write boundary. A site admin bypasses all
// of it. These helpers write the denial response and return false, so a handler reads
// `if !s.requireCubeAccess(...) { return }`.

// memberStore is the store, narrowed to what the access helpers read, so they can be
// tested against a fake without a database.
type memberStore interface {
	IsCubeMember(ctx context.Context, cubeID, userID uuid.UUID) (bool, error)
	IsCubeOwner(ctx context.Context, cubeID, userID uuid.UUID) (bool, error)
	IsCubeAdmin(ctx context.Context, cubeID, userID uuid.UUID) (bool, error)
	IsCubePublic(ctx context.Context, cubeID uuid.UUID) (bool, error)
	CubeExists(ctx context.Context, cubeID uuid.UUID) (bool, error)
	DeckReadable(ctx context.Context, d *domain.Decklist, callerID *uuid.UUID, isAdmin bool) (bool, error)
}

// callerScope is the caller as the store's read rules take it: a nil user ID for an
// anonymous caller, whose zero UUID must never be matched against owners or members.
func callerScope(c appctx.Caller) (*uuid.UUID, bool) {
	if !c.IsAuthenticated() {
		return nil, false
	}
	id := c.UserID
	return &id, c.IsAdmin()
}

// requireCubeAccess gates a cube-scoped read. Anyone who can't read the cube gets 404 —
// they aren't told it exists.
func (s *Server) requireCubeAccess(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID) bool {
	ok, err := s.cubeReadable(r.Context(), cubeID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube access")
		return false
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "cube not found")
		return false
	}
	return true
}

// cubeReadable is requireCubeAccess's rule without its response: the cube is public,
// or the caller is an admin or one of its members. For a handler that degrades
// rather than 404s when the cube is unreadable.
//
// The admin bypass still asks whether the cube exists: without that an admin's read
// of a made-up ID passed, and a handler that never loads the cube row (infer-combos,
// the combo list) answered 200 with nothing instead of 404. Everyone else is already
// refused an unknown cube, since it is neither public nor theirs.
func (s *Server) cubeReadable(ctx context.Context, cubeID uuid.UUID) (bool, error) {
	caller := appctx.From(ctx)
	if caller.IsAdmin() {
		return s.members.CubeExists(ctx, cubeID)
	}
	public, err := s.members.IsCubePublic(ctx, cubeID)
	if err != nil || public {
		return public, err
	}
	if !caller.IsAuthenticated() {
		return false, nil
	}
	return s.members.IsCubeMember(ctx, cubeID, caller.UserID)
}

// requireCubeMember gates what only a cube's members may do whatever its visibility —
// filing a deck under it. Being public opens a cube's pages, not its membership.
// Admins bypass; anyone else gets the same 404 as a read.
func (s *Server) requireCubeMember(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID) bool {
	caller := appctx.From(r.Context())
	if caller.IsAdmin() {
		return true
	}
	if caller.IsAuthenticated() {
		member, err := s.members.IsCubeMember(r.Context(), cubeID, caller.UserID)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not check cube access")
			return false
		}
		if member {
			return true
		}
	}
	writeErr(w, http.StatusNotFound, "cube not found")
	return false
}

// requireDeckAccess gates reading a deck: public, or the caller is an admin, its owner,
// or a member of any cube it is filed under (store.DeckReadable). Everyone else gets
// the same 404 as for a deck that doesn't exist.
func (s *Server) requireDeckAccess(w http.ResponseWriter, r *http.Request, d *domain.Decklist) bool {
	callerID, isAdmin := callerScope(appctx.From(r.Context()))
	ok, err := s.members.DeckReadable(r.Context(), d, callerID, isAdmin)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check deck access")
		return false
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "decklist not found")
		return false
	}
	return true
}

// requireCubeOwner gates the owner-only actions (deleting the cube, removing an
// admin) to the owner or a site admin. A member who isn't the owner gets 403; a
// non-member 404, as with reads.
func (s *Server) requireCubeOwner(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID) bool {
	return s.requireCubeRole(w, r, cubeID, s.members.IsCubeOwner, "only the cube owner may do that")
}

// requireCubeAdmin gates cube administration — details, sync, combos, invites,
// removing plain members — to the owner, a cube admin, or a site admin. A plain
// member gets 403; a non-member 404, as with reads.
func (s *Server) requireCubeAdmin(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID) bool {
	return s.requireCubeRole(w, r, cubeID, s.members.IsCubeAdmin, "only the cube owner or an admin may do that")
}

// requireCubeRole lets a site admin through, then whoever `allowed` admits. Anyone
// else gets 403 with `denied` if they are a member, else 404.
func (s *Server) requireCubeRole(w http.ResponseWriter, r *http.Request, cubeID uuid.UUID,
	allowed func(ctx context.Context, cubeID, userID uuid.UUID) (bool, error), denied string) bool {
	caller := appctx.From(r.Context())
	if caller.IsAdmin() {
		return true
	}
	ok, err := allowed(r.Context(), cubeID, caller.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube role")
		return false
	}
	if ok {
		return true
	}
	member, err := s.members.IsCubeMember(r.Context(), cubeID, caller.UserID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not check cube access")
		return false
	}
	if member {
		writeErr(w, http.StatusForbidden, denied)
	} else {
		writeErr(w, http.StatusNotFound, "cube not found")
	}
	return false
}

// cubeParamAccess reads ?cube= and gates read access in one step, for the analytics
// and card handlers that scope by query rather than path.
func (s *Server) cubeParamAccess(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, ok := cubeParam(w, r)
	if !ok {
		return uuid.Nil, false
	}
	if !s.requireCubeAccess(w, r, id) {
		return uuid.Nil, false
	}
	return id, true
}
