package store

import (
	"context"

	"github.com/google/uuid"
)

// coverFallbackCard is the WHERE clause a fallback cover must pass, over cards
// aliased c. Basic lands are the same art on every tile, so they never stand in
// for a deck or cube: 'Basic%' covers snow basics and Wastes too. A card with no
// type_line is not known to be basic, so it qualifies.
const coverFallbackCard = `coalesce(c.type_line, '') NOT ILIKE 'Basic%'`

// DeckCovers returns the cover art of every given deck in one query, as Scryfall
// ids in render order: the deck's featured cards if any are set, else the first
// resolved main-board non-basic card in list order, else none. Every ID gets an
// entry, never nil, so it serializes as [].
func (s *Store) DeckCovers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	// position is NULL for a row the backfill couldn't place; those sort last, and
	// card_name keeps the pick stable among them.
	return s.covers(ctx, `
		SELECT d.id, CASE WHEN cardinality(d.featured_card_ids) > 0 THEN d.featured_card_ids
			ELSE coalesce((
				SELECT ARRAY[dc.card_id] FROM decklist_cards dc
				JOIN cards c ON c.scryfall_id = dc.card_id
				WHERE dc.decklist_id = d.id AND dc.board = 'main' AND dc.is_resolved
				  AND `+coverFallbackCard+`
				ORDER BY dc.position NULLS LAST, dc.card_name
				LIMIT 1), '{}') END
		FROM decklists d WHERE d.id = ANY($1::uuid[])`, ids)
}

// CubeCovers is DeckCovers for cubes: the cube's featured cards if any are set,
// else the first active non-basic pool card in card_list order, else none. The
// pool has no "unresolved" rows to skip: a name that didn't resolve never got one.
func (s *Store) CubeCovers(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	// position is NULL for a row the backfill couldn't place (or one not re-synced
	// since); those sort last, and the card name keeps the pick stable among them.
	return s.covers(ctx, `
		SELECT cu.id, CASE WHEN cardinality(cu.featured_card_ids) > 0 THEN cu.featured_card_ids
			ELSE coalesce((
				SELECT ARRAY[cc.card_id] FROM cube_cards cc
				JOIN cards c ON c.scryfall_id = cc.card_id
				WHERE cc.cube_id = cu.id AND cc.is_active
				  AND `+coverFallbackCard+`
				ORDER BY cc.position NULLS LAST, c.name
				LIMIT 1), '{}') END
		FROM cubes cu WHERE cu.id = ANY($1::uuid[])`, ids)
}

// covers runs a batched cover query ($1 the IDs) whose rows are (id, card ids), and
// gives every requested ID an entry, so a missing row reads as no cover.
func (s *Store) covers(ctx context.Context, sql string, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(ids))
	for _, id := range ids {
		out[id] = []uuid.UUID{}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, sql, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var cover []uuid.UUID
		if err := rows.Scan(&id, &cover); err != nil {
			return nil, err
		}
		if cover != nil {
			out[id] = cover
		}
	}
	return out, rows.Err()
}
