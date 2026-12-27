package store

import (
	"context"

	"github.com/google/uuid"
)

// Engagement is a deck's unique signed-in view count, its star count, and whether the
// caller has starred it.
type Engagement struct {
	ViewCount int
	StarCount int
	Starred   bool
}

// RecordDeckView records that userID opened the deck, once per user. It writes only
// decklist_views, never decklists, so a view can't bump the deck's or its cubes'
// updated_at. Owner exclusion (D2) is the handler's to check.
func (s *Store) RecordDeckView(ctx context.Context, deckID, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO decklist_views (decklist_id, user_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, deckID, userID)
	return err
}

// SetDeckStar stars or unstars the deck for userID; both are idempotent. Owner
// exclusion (D2) is the handler's to check.
func (s *Store) SetDeckStar(ctx context.Context, deckID, userID uuid.UUID, starred bool) error {
	sql := `DELETE FROM decklist_stars WHERE decklist_id = $1 AND user_id = $2`
	if starred {
		sql = `INSERT INTO decklist_stars (decklist_id, user_id) VALUES ($1, $2)
			ON CONFLICT DO NOTHING`
	}
	_, err := s.pool.Exec(ctx, sql, deckID, userID)
	return err
}

// DeckEngagement returns every given deck's engagement in one query, so a listing
// costs one round trip however many decks it holds. Every ID gets an entry, zero
// counts included. viewer nil (signed out) leaves Starred false.
func (s *Store) DeckEngagement(ctx context.Context, ids []uuid.UUID, viewer *uuid.UUID) (map[uuid.UUID]Engagement, error) {
	out := make(map[uuid.UUID]Engagement, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id,
			(SELECT count(*) FROM decklist_views v WHERE v.decklist_id = d.id),
			(SELECT count(*) FROM decklist_stars st WHERE st.decklist_id = d.id),
			EXISTS (SELECT 1 FROM decklist_stars st
				WHERE st.decklist_id = d.id AND st.user_id = $2::uuid)
		FROM unnest($1::uuid[]) AS d(id)`, ids, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var e Engagement
		if err := rows.Scan(&id, &e.ViewCount, &e.StarCount, &e.Starred); err != nil {
			return nil, err
		}
		out[id] = e
	}
	return out, rows.Err()
}
