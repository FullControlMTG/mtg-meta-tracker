package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// readableDeckParam loads the {id} deck and gates it on read access (D3): viewing or
// starring a deck you can't read is the same 404 as one that doesn't exist.
func (s *Server) readableDeckParam(w http.ResponseWriter, r *http.Request) (*domain.Decklist, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return nil, false
	}
	d, err := s.store.GetDecklist(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "decklist not found")
		return nil, false
	}
	if !s.requireDeckAccess(w, r, d) {
		return nil, false
	}
	return d, true
}

func (s *Server) handleRecordDeckView(w http.ResponseWriter, r *http.Request) {
	d, ok := s.readableDeckParam(w, r)
	if !ok {
		return
	}
	caller := appctx.From(r.Context())
	// D2: the owner's own visits succeed but never count.
	if !caller.Owns(d.UserID) {
		if err := s.store.RecordDeckView(r.Context(), d.ID, caller.UserID); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not record view")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStarDeck(w http.ResponseWriter, r *http.Request) {
	s.setDeckStar(w, r, true)
}

func (s *Server) handleUnstarDeck(w http.ResponseWriter, r *http.Request) {
	s.setDeckStar(w, r, false)
}

func (s *Server) setDeckStar(w http.ResponseWriter, r *http.Request, starred bool) {
	d, ok := s.readableDeckParam(w, r)
	if !ok {
		return
	}
	caller := appctx.From(r.Context())
	// D2. Unstarring stays open to the owner: it can only ever remove nothing.
	if starred && caller.Owns(d.UserID) {
		writeErr(w, http.StatusForbidden, "cannot star your own deck")
		return
	}
	if err := s.store.SetDeckStar(r.Context(), d.ID, caller.UserID, starred); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update star")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deckEngagement batches the engagement of every deck in a response into one query.
func (s *Server) deckEngagement(r *http.Request, ids []uuid.UUID) map[uuid.UUID]store.Engagement {
	return engagementFor(r, ids, s.store.DeckEngagement)
}

// engagementFor runs a batched engagement lookup for the caller. A failed lookup
// reports zeros rather than failing the read the counts decorate.
func engagementFor(r *http.Request, ids []uuid.UUID, lookup engagementLookup) map[uuid.UUID]store.Engagement {
	viewer, _ := callerScope(appctx.From(r.Context()))
	eng, err := lookup(r.Context(), ids, viewer)
	if err != nil {
		return map[uuid.UUID]store.Engagement{}
	}
	return eng
}

type engagementLookup func(context.Context, []uuid.UUID, *uuid.UUID) (map[uuid.UUID]store.Engagement, error)

// putEngagement spreads e into a response as top-level keys.
func putEngagement(view map[string]any, e store.Engagement) {
	view["view_count"] = e.ViewCount
	view["star_count"] = e.StarCount
	view["starred"] = e.Starred
}

// readableCubeParam loads the {id} cube and gates it on read access (D3), the same
// 404 for an unreadable cube as for a missing one.
func (s *Server) readableCubeParam(w http.ResponseWriter, r *http.Request) (*domain.Cube, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return nil, false
	}
	if !s.requireCubeAccess(w, r, id) {
		return nil, false
	}
	c, err := s.store.GetCube(r.Context(), id)
	if err != nil {
		writeErr(w, statusForStoreErr(err), "cube not found")
		return nil, false
	}
	return c, true
}

// ownsCube reports whether the caller owns c. An orphaned cube (owner deleted) has no
// owner, so nobody's visits or stars are excluded.
func ownsCube(caller appctx.Caller, c *domain.Cube) bool {
	return c.OwnerID != nil && caller.Owns(*c.OwnerID)
}

func (s *Server) handleRecordCubeView(w http.ResponseWriter, r *http.Request) {
	c, ok := s.readableCubeParam(w, r)
	if !ok {
		return
	}
	caller := appctx.From(r.Context())
	// D2: the owner's own visits succeed but never count.
	if !ownsCube(caller, c) {
		if err := s.store.RecordCubeView(r.Context(), c.ID, caller.UserID); err != nil {
			writeErr(w, http.StatusInternalServerError, "could not record view")
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStarCube(w http.ResponseWriter, r *http.Request) {
	s.setCubeStar(w, r, true)
}

func (s *Server) handleUnstarCube(w http.ResponseWriter, r *http.Request) {
	s.setCubeStar(w, r, false)
}

func (s *Server) setCubeStar(w http.ResponseWriter, r *http.Request, starred bool) {
	c, ok := s.readableCubeParam(w, r)
	if !ok {
		return
	}
	caller := appctx.From(r.Context())
	// D2. Unstarring stays open to the owner: it can only ever remove nothing.
	if starred && ownsCube(caller, c) {
		writeErr(w, http.StatusForbidden, "cannot star your own cube")
		return
	}
	if err := s.store.SetCubeStar(r.Context(), c.ID, caller.UserID, starred); err != nil {
		writeErr(w, http.StatusInternalServerError, "could not update star")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cubeEngagement is deckEngagement for cubes.
func (s *Server) cubeEngagement(r *http.Request, ids []uuid.UUID) map[uuid.UUID]store.Engagement {
	return engagementFor(r, ids, s.store.CubeEngagement)
}
