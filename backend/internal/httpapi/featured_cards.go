package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// maxFeaturedCards matches the decklists_featured_max check (migration 0010).
const maxFeaturedCards = 3

const (
	errFeaturedTooMany   = "at most 3 featured cards"
	errFeaturedRepeated  = "featured cards must be unique"
	errFeaturedNotInDeck = "featured cards must be main-board cards in this deck"
	errFeaturedNotInPool = "featured cards must be in the cube's pool"
)

// FeaturedCard is one of a deck's picks as the edit form shows it: the name is the
// deck's own, as written, so it lines up with the form's list of the deck's cards.
type FeaturedCard struct {
	CardID uuid.UUID `json:"card_id"`
	Name   string    `json:"name"`
}

// featuredCandidate reports whether a deck card may be featured: only a resolved
// main-board card has art to show and counts as part of the deck proper.
func featuredCandidate(c *domain.DecklistCard) bool {
	return c.IsResolved && c.Board == domain.BoardMain && c.CardID != nil
}

// matchFeatured turns the names a deck save sent into card ids, in pick order. A
// name matches a candidate card case-insensitively, by the name the list wrote or
// by the card's canonical name (canonical, by card id), so "fire // ice" and the
// list's "Fire / Ice" both pick the same card.
func matchFeatured(names []string, cards []domain.DecklistCard, canonical map[uuid.UUID]string) ([]uuid.UUID, error) {
	if len(names) > maxFeaturedCards {
		return nil, apiError{http.StatusBadRequest, errFeaturedTooMany}
	}
	ids := make([]uuid.UUID, 0, len(names))
	seen := map[uuid.UUID]bool{}
	for _, name := range names {
		want := strings.ToLower(strings.TrimSpace(name))
		var match *uuid.UUID
		for i := range cards {
			c := &cards[i]
			if !featuredCandidate(c) {
				continue
			}
			if strings.ToLower(c.CardName) == want || strings.ToLower(canonical[*c.CardID]) == want {
				match = c.CardID
				break
			}
		}
		if want == "" || match == nil {
			return nil, apiError{http.StatusBadRequest, errFeaturedNotInDeck}
		}
		if seen[*match] {
			return nil, apiError{http.StatusBadRequest, errFeaturedRepeated}
		}
		seen[*match] = true
		ids = append(ids, *match)
	}
	return ids, nil
}

// keepFeatured drops the picks a list edit took out of the deck's main board,
// keeping the rest in order (F3: silently, so an edit never fails over a pick).
func keepFeatured(ids []uuid.UUID, cards []domain.DecklistCard) []uuid.UUID {
	inDeck := map[uuid.UUID]bool{}
	for i := range cards {
		if featuredCandidate(&cards[i]) {
			inDeck[*cards[i].CardID] = true
		}
	}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if inDeck[id] {
			out = append(out, id)
		}
	}
	return out
}

// featuredIDs validates a save's featured_card_names against the deck's cards.
func (s *Server) featuredIDs(ctx context.Context, names []string, cards []domain.DecklistCard) ([]uuid.UUID, error) {
	if len(names) == 0 {
		return []uuid.UUID{}, nil
	}
	var ids []uuid.UUID
	for i := range cards {
		if featuredCandidate(&cards[i]) {
			ids = append(ids, *cards[i].CardID)
		}
	}
	canonical, err := s.store.CardNames(ctx, ids)
	if err != nil {
		return nil, apiError{http.StatusInternalServerError, "could not load card names"}
	}
	return matchFeatured(names, cards, canonical)
}

// featuredCards names a deck's picks from its card view, in pick order. Never nil,
// so it serializes as [].
func featuredCards(ids []uuid.UUID, cards []store.DecklistCardView) []FeaturedCard {
	out := make([]FeaturedCard, 0, len(ids))
	for _, id := range ids {
		for i := range cards {
			if c := &cards[i].DecklistCard; featuredCandidate(c) && *c.CardID == id {
				out = append(out, FeaturedCard{CardID: id, Name: c.CardName})
				break
			}
		}
	}
	return out
}

// deckCovers maps each deck to its cover_card_ids. A failed lookup gives every deck
// no cover rather than failing the listing: the tile falls back to its plain style.
func (s *Server) deckCovers(r *http.Request, ids []uuid.UUID) map[uuid.UUID][]uuid.UUID {
	covers, err := s.store.DeckCovers(r.Context(), ids)
	if err != nil {
		return noCovers(ids)
	}
	return covers
}

// cubeCovers is deckCovers for cubes.
func (s *Server) cubeCovers(r *http.Request, ids []uuid.UUID) map[uuid.UUID][]uuid.UUID {
	covers, err := s.store.CubeCovers(r.Context(), ids)
	if err != nil {
		return noCovers(ids)
	}
	return covers
}

// noCovers gives every id an empty cover, so each serializes as [].
func noCovers(ids []uuid.UUID) map[uuid.UUID][]uuid.UUID {
	out := make(map[uuid.UUID][]uuid.UUID, len(ids))
	for _, id := range ids {
		out[id] = []uuid.UUID{}
	}
	return out
}

// withCubeCovers fills cover_card_ids on a UserCube listing, in one query.
func (s *Server) withCubeCovers(r *http.Request, cubes []store.UserCube) []store.UserCube {
	ids := make([]uuid.UUID, len(cubes))
	for i := range cubes {
		ids[i] = cubes[i].Cube.ID
	}
	covers := s.cubeCovers(r, ids)
	for i := range cubes {
		cubes[i].CoverCardIDs = covers[cubes[i].Cube.ID]
	}
	return cubes
}

// checkCubeFeatured is the shape a cube's picks must have before the pool is asked
// about them: at most three, none repeated.
func checkCubeFeatured(ids []uuid.UUID) error {
	if len(ids) > maxFeaturedCards {
		return apiError{http.StatusBadRequest, errFeaturedTooMany}
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if seen[id] {
			return apiError{http.StatusBadRequest, errFeaturedRepeated}
		}
		seen[id] = true
	}
	return nil
}

// setCubeFeatured validates and stores a cube PATCH's featured_card_ids, returning
// the stored picks (never nil, so they serialize as []).
func (s *Server) setCubeFeatured(r *http.Request, cubeID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if err := checkCubeFeatured(ids); err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	ok, err := s.store.SetCubeFeaturedCards(r.Context(), cubeID, ids)
	if err != nil {
		return nil, apiError{http.StatusInternalServerError, "could not update cube"}
	}
	if !ok {
		return nil, apiError{http.StatusBadRequest, errFeaturedNotInPool}
	}
	return ids, nil
}
