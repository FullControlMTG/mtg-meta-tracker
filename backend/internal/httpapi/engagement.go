package httpapi

import (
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
// A failed lookup reports zeros rather than failing the read the counts decorate.
func (s *Server) deckEngagement(r *http.Request, ids []uuid.UUID) map[uuid.UUID]store.Engagement {
	viewer, _ := callerScope(appctx.From(r.Context()))
	eng, err := s.store.DeckEngagement(r.Context(), ids, viewer)
	if err != nil {
		return map[uuid.UUID]store.Engagement{}
	}
	return eng
}

// putEngagement spreads e into a response as top-level keys.
func putEngagement(view map[string]any, e store.Engagement) {
	view["view_count"] = e.ViewCount
	view["star_count"] = e.StarCount
	view["starred"] = e.Starred
}
