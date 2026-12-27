package httpapi

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// readableDecks drops the decks the caller may not read (PWS-140 §C2), keeping order.
// Every deck listing goes through it — a list must not name a deck its page would 404,
// and a public cube can hold private decks. id picks the deck ID out of an element, so
// full decks and the card page's briefs share one query.
func readableDecks[T any](s *Server, r *http.Request, decks []T, id func(*T) uuid.UUID) ([]T, error) {
	callerID, isAdmin := callerScope(appctx.From(r.Context()))
	ids := make([]uuid.UUID, len(decks))
	for i := range decks {
		ids[i] = id(&decks[i])
	}
	readable, err := s.store.ReadableDeckIDs(r.Context(), ids, callerID, isAdmin)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(decks))
	for i := range decks {
		if readable[ids[i]] {
			out = append(out, decks[i])
		}
	}
	return out, nil
}

// deckCollections maps each deck to the collections the caller may see it filed
// under. Every deck gets a list, never null, so the client needs no nil check.
func (s *Server) deckCollections(r *http.Request, ids []uuid.UUID) map[uuid.UUID][]store.Collection {
	callerID, isAdmin := callerScope(appctx.From(r.Context()))
	cols, err := s.store.DeckCollections(r.Context(), ids, callerID, isAdmin)
	if err != nil {
		cols = map[uuid.UUID][]store.Collection{}
	}
	for _, id := range ids {
		if cols[id] == nil {
			cols[id] = []store.Collection{}
		}
	}
	return cols
}

// deckListItems builds the DecklistListItem shape every deck listing returns: the
// deck, its color strings, its owner, and the collections it is filed under that the
// caller can read. The caller filters with readableDecks first.
func (s *Server) deckListItems(r *http.Request, decks []domain.Decklist) []map[string]any {
	ids := make([]uuid.UUID, len(decks))
	for i := range decks {
		ids[i] = decks[i].ID
	}
	cols := s.deckCollections(r, ids)
	eng := s.deckEngagement(r, ids)
	covers := s.deckCovers(r, ids)
	owners := make([]uuid.UUID, len(decks))
	for i := range decks {
		owners[i] = decks[i].UserID
	}
	// One query for every owner. A failed lookup leaves "user" off rather than failing
	// the listing.
	users, _ := s.store.GetUsersByIDs(r.Context(), owners)
	out := make([]map[string]any, len(decks))
	for i := range decks {
		d := &decks[i]
		item := map[string]any{
			"decklist":      d,
			"color_string":  domain.ColorIdentity(d.ColorIdentity).String(),
			"splash_string": domain.ColorIdentity(d.SplashColors).String(),
			"collections":   cols[d.ID],
			// Kept for the existing tables (lib/deckQuery.ts); the oldest readable
			// collection, which for a deck in one cube is that cube.
			"cube_name": "",
			// The tile's art: picks, else the first non-basic main-board card.
			"cover_card_ids": covers[d.ID],
		}
		if c := cols[d.ID]; len(c) > 0 {
			item["cube_name"] = c[0].Name
		}
		if u, ok := users[d.UserID]; ok {
			item["user"] = u.Public()
		}
		putEngagement(item, eng[d.ID])
		out[i] = item
	}
	return out
}
