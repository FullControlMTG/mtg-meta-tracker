package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// The read rules for cubes and decks (PWS-140 §C2). Anonymous callers pass a nil
// callerID, which matches no owner and no membership, so they read only what is
// public.

// deckReadableBy is the deck read rule over decklists aliased d, for the caller
// in $2 (nil when anonymous) with admin flag $3: public, or the caller is an
// admin, the deck's owner, or a member of any cube whose tag the deck carries.
const deckReadableBy = `($3::boolean OR d.is_public OR d.user_id = $2::uuid OR EXISTS (
	SELECT 1 FROM cubes c JOIN cube_members m ON m.cube_id = c.id
	WHERE m.user_id = $2::uuid AND c.deck_tag = ANY(d.tags)))`

// CubeExists reports whether a cube with this ID exists.
func (s *Store) CubeExists(ctx context.Context, cubeID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cubes WHERE id=$1)`, cubeID).Scan(&ok)
	return ok, err
}

// IsCubePublic reports whether a cube is public. An unknown cube is not.
func (s *Store) IsCubePublic(ctx context.Context, cubeID uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM cubes WHERE id=$1 AND is_public)`, cubeID).Scan(&ok)
	return ok, err
}

// DeckReadable reports whether the caller may read the deck.
func (s *Store) DeckReadable(ctx context.Context, d *domain.Decklist, callerID *uuid.UUID, isAdmin bool) (bool, error) {
	// Most reads are of public decks, or by an admin or the owner; none of them
	// needs the membership query.
	if d.IsPublic || isAdmin || (callerID != nil && *callerID == d.UserID) {
		return true, nil
	}
	readable, err := s.ReadableDeckIDs(ctx, []uuid.UUID{d.ID}, callerID, isAdmin)
	if err != nil {
		return false, err
	}
	return readable[d.ID], nil
}

// ReadableDeckIDs returns which of the given decks the caller may read, in one
// query, so a listing can drop the rest without asking deck by deck.
func (s *Store) ReadableDeckIDs(ctx context.Context, deckIDs []uuid.UUID, callerID *uuid.UUID, isAdmin bool) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(deckIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT d.id FROM decklists d WHERE d.id = ANY($1) AND `+deckReadableBy,
		deckIDs, callerID, isAdmin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Collection is a cube a deck is filed under, as a deck listing names it.
type Collection struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	IsPublic bool      `json:"is_public"`
}

// DeckCollections returns, per deck, the cubes it is filed under that the caller
// may read, oldest first. A private cube the caller is not in is left out, so a
// listing never reveals that it exists. Decks with no readable collection are
// absent from the map.
func (s *Store) DeckCollections(ctx context.Context, deckIDs []uuid.UUID, callerID *uuid.UUID, isAdmin bool) (map[uuid.UUID][]Collection, error) {
	out := map[uuid.UUID][]Collection{}
	if len(deckIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id, c.id, c.name, c.is_public
		FROM decklists d JOIN cubes c ON c.deck_tag = ANY(d.tags)
		WHERE d.id = ANY($1)
		  AND ($3::boolean OR c.is_public OR EXISTS (
			SELECT 1 FROM cube_members m WHERE m.cube_id = c.id AND m.user_id = $2::uuid))
		ORDER BY d.id, c.created_at, c.id`, deckIDs, callerID, isAdmin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var deckID uuid.UUID
		var c Collection
		if err := rows.Scan(&deckID, &c.ID, &c.Name, &c.IsPublic); err != nil {
			return nil, err
		}
		out[deckID] = append(out[deckID], c)
	}
	return out, rows.Err()
}
