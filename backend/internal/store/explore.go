package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// The Explore orderings (PWS-199 D5). id is the last tie-break in both, so a page
// never reshuffles between two requests over unchanged data.
const (
	ExploreSortPopular = "popular"
	ExploreSortRecent  = "recent"
)

// exploreOrder maps a sort to its ORDER BY over the stars and views counts (aliased
// st.n and v.n, NULL for none) and the object aliased o.
var exploreOrder = map[string]string{
	ExploreSortPopular: `COALESCE(st.n, 0) DESC, COALESCE(v.n, 0) DESC, o.created_at DESC, o.id`,
	ExploreSortRecent:  `o.created_at DESC, o.id`,
}

// exploreQuery builds an Explore listing over table (aliased o) whose engagement rows
// sit in views/stars keyed on fk. The counts are joined as aggregates so the order and
// the LIMIT are applied in SQL rather than over every public row in Go.
func exploreQuery(cols, table, views, stars, fk, where, sort string) (string, error) {
	order, ok := exploreOrder[sort]
	if !ok {
		return "", fmt.Errorf("unknown explore sort %q", sort)
	}
	return `SELECT ` + cols + ` FROM ` + table + ` o
		LEFT JOIN (SELECT ` + fk + ` AS id, count(*) AS n FROM ` + stars + ` GROUP BY 1) st ON st.id = o.id
		LEFT JOIN (SELECT ` + fk + ` AS id, count(*) AS n FROM ` + views + ` GROUP BY 1) v ON v.id = o.id
		WHERE ` + where + `
		ORDER BY ` + order + `
		LIMIT $1`, nil
}

// exploreDeckCols is decklistCols over decklists aliased o instead of d.
const exploreDeckCols = `o.id,
	(SELECT c.id FROM cubes c WHERE c.deck_tag = ANY(o.tags) ORDER BY c.created_at, c.id LIMIT 1),
	o.format, o.tags, o.user_id, o.name, o.description, o.color_identity, o.splash_colors,
	o.archetype, o.source_url, o.decklist_raw, o.card_count, o.status, o.is_public, o.played_at,
	o.games_played, o.wins, o.losses, o.event_name, o.record_updated_at,
	o.winrate, o.created_at, o.updated_at`

// explorableDeck is D4: Explore shows public active decks only, whoever is asking, so
// a member never sees a deck there that a signed-out visitor wouldn't.
const explorableDeck = `o.is_public AND o.status = '` + domain.StatusActive + `'`

// ExploreDecks returns up to limit public active decks in the given ExploreSort order.
func (s *Store) ExploreDecks(ctx context.Context, sort string, limit int) ([]domain.Decklist, error) {
	q, err := exploreQuery(exploreDeckCols, "decklists", "decklist_views", "decklist_stars",
		"decklist_id", explorableDeck, sort)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Decklist{}
	for rows.Next() {
		d, err := scanDecklist(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

// ExploreCube is a public cube with the number of public active decks filed under it:
// the decks an Explore visitor could actually open from it.
type ExploreCube struct {
	Cube      domain.Cube
	DeckCount int
}

const exploreCubeCols = `o.id, o.name, o.owner_id, o.moxfield_public_id, o.description,
	o.card_list, o.deck_tag, o.content_hash, o.last_synced_at, o.is_public, o.created_at,
	o.updated_at,
	(SELECT count(*) FROM decklists d WHERE d.tags @> ARRAY[o.deck_tag]
	   AND d.is_public AND d.status = '` + domain.StatusActive + `')`

// ExploreCubes returns up to limit public cubes in the given ExploreSort order.
func (s *Store) ExploreCubes(ctx context.Context, sort string, limit int) ([]ExploreCube, error) {
	q, err := exploreQuery(exploreCubeCols, "cubes", "cube_views", "cube_stars", "cube_id",
		"o.is_public", sort)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	return scanExploreCubes(rows)
}

func scanExploreCubes(rows pgx.Rows) ([]ExploreCube, error) {
	defer rows.Close()
	out := []ExploreCube{}
	for rows.Next() {
		var ec ExploreCube
		c := &ec.Cube
		if err := rows.Scan(&c.ID, &c.Name, &c.OwnerID, &c.MoxfieldPublicID, &c.Description,
			&c.CardList, &c.DeckTag, &c.ContentHash, &c.LastSyncedAt, &c.IsPublic,
			&c.CreatedAt, &c.UpdatedAt, &ec.DeckCount); err != nil {
			return nil, err
		}
		out = append(out, ec)
	}
	return out, rows.Err()
}
