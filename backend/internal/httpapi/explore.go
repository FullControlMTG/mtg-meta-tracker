package httpapi

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

const (
	defaultExploreLimit = 12
	maxExploreLimit     = 50
)

// exploreParams reads ?sort= (popular or recent, required) and ?limit= (1-50, default
// 12), answering 400 for anything else.
func exploreParams(w http.ResponseWriter, r *http.Request) (sort string, limit int, ok bool) {
	q := r.URL.Query()
	sort = q.Get("sort")
	if sort != store.ExploreSortPopular && sort != store.ExploreSortRecent {
		writeErr(w, http.StatusBadRequest, "sort must be popular or recent")
		return "", 0, false
	}
	limit = defaultExploreLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxExploreLimit {
			writeErr(w, http.StatusBadRequest, "limit must be 1-50")
			return "", 0, false
		}
		limit = n
	}
	return sort, limit, true
}

// handleExploreDecks serves GET /explore/decks. The store returns only public active
// decks (D4), which everyone may read, so there is no per-object gate; signing in
// changes nothing but the starred flag.
func (s *Server) handleExploreDecks(w http.ResponseWriter, r *http.Request) {
	sort, limit, ok := exploreParams(w, r)
	if !ok {
		return
	}
	decks, err := s.store.ExploreDecks(r.Context(), sort, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list decks")
		return
	}
	writeJSON(w, http.StatusOK, s.deckListItems(r, decks))
}

// handleExploreCubes serves GET /explore/cubes: public cubes only, each a cubeView
// plus its public active deck count and its owner (absent once orphaned).
func (s *Server) handleExploreCubes(w http.ResponseWriter, r *http.Request) {
	sort, limit, ok := exploreParams(w, r)
	if !ok {
		return
	}
	found, err := s.store.ExploreCubes(r.Context(), sort, limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "could not list cubes")
		return
	}
	cubes := make([]domain.Cube, len(found))
	var owners []uuid.UUID
	for i := range found {
		cubes[i] = found[i].Cube
		if id := found[i].Cube.OwnerID; id != nil {
			owners = append(owners, *id)
		}
	}
	// One query for every owner. A failed lookup leaves "owner" off rather than failing
	// the listing, as deckListItems does for "user".
	users, _ := s.store.GetUsersByIDs(r.Context(), owners)
	out := s.cubeViews(r, cubes)
	for i, view := range out {
		view["deck_count"] = found[i].DeckCount
		if id := found[i].Cube.OwnerID; id != nil {
			if u, ok := users[*id]; ok {
				view["owner"] = u.Public()
			}
		}
	}
	writeJSON(w, http.StatusOK, out)
}
