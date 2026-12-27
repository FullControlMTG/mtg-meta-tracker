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

// exploreOrder maps a sort to its ORDER BY over the star and view counts (st.n and
// v.n, NULL for none) and the listed table, whose alias fills %[1]s.
var exploreOrder = map[string]string{
	ExploreSortPopular: `COALESCE(st.n, 0) DESC, COALESCE(v.n, 0) DESC, %[1]s.created_at DESC, %[1]s.id`,
	ExploreSortRecent:  `%[1]s.created_at DESC, %[1]s.id`,
}

// exploreSource is a table Explore lists and the engagement tables keyed on it.
type exploreSource struct {
	table, alias, views, stars, fk string
}

var (
	exploreDeckSource = exploreSource{"decklists", "d", "decklist_views", "decklist_stars", "decklist_id"}
	exploreCubeSource = exploreSource{"cubes", "c", "cube_views", "cube_stars", "cube_id"}
)

// exploreQuery builds an Explore listing of cols over src. The counts are joined as
// aggregates so the order and the LIMIT are applied in SQL rather than over every
// public row in Go; they are keyed obj_id because cubeCols names id unqualified.
func exploreQuery(src exploreSource, cols, where, sort string) (string, error) {
	order, ok := exploreOrder[sort]
	if !ok {
		return "", fmt.Errorf("unknown explore sort %q", sort)
	}
	a := src.alias
	return `SELECT ` + cols + ` FROM ` + src.table + ` ` + a + `
		LEFT JOIN (SELECT ` + src.fk + ` AS obj_id, count(*) AS n FROM ` + src.stars + ` GROUP BY 1) st ON st.obj_id = ` + a + `.id
		LEFT JOIN (SELECT ` + src.fk + ` AS obj_id, count(*) AS n FROM ` + src.views + ` GROUP BY 1) v ON v.obj_id = ` + a + `.id
		WHERE ` + where + `
		ORDER BY ` + fmt.Sprintf(order, a) + `
		LIMIT $1`, nil
}

// explorableDeck is D4 over decklists aliased d: Explore shows public active decks
// only, whoever is asking, so a member never sees a deck there that a signed-out
// visitor wouldn't.
const explorableDeck = `d.is_public AND d.status = '` + domain.StatusActive + `'`

// ExploreDecks returns up to limit public active decks in the given ExploreSort order.
func (s *Store) ExploreDecks(ctx context.Context, sort string, limit int) ([]domain.Decklist, error) {
	q, err := exploreQuery(exploreDeckSource, decklistCols, explorableDeck, sort)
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

// exploreCubeCols is cubeCols plus the deck count, filing decks the deckInCube way but
// correlated on the cube aliased c rather than bound to $1.
const exploreCubeCols = cubeCols + `,
	(SELECT count(*) FROM decklists d WHERE d.tags @> ARRAY[c.deck_tag] AND ` + explorableDeck + `)`

// ExploreCubes returns up to limit public cubes in the given ExploreSort order.
func (s *Store) ExploreCubes(ctx context.Context, sort string, limit int) ([]ExploreCube, error) {
	q, err := exploreQuery(exploreCubeSource, exploreCubeCols, "c.is_public", sort)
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
