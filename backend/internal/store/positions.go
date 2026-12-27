package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// ListEntry is one parsed line of a pasted list, as far as positions need it. The
// parser lives in package decklist, which imports store, so the backfill takes it
// as a function rather than importing it (decklist.ListEntries).
type ListEntry struct {
	Name  string
	Board string
}

// BackfillReport counts what BackfillCardPositions filled.
type BackfillReport struct {
	Decks, DeckCards int // decks touched, decklist_cards rows filled
	Cubes, CubeCards int // cubes touched, cube_cards rows filled
}

// BackfillCardPositions fills decklist_cards.position and cube_cards.position where
// they are NULL (migration 0010 added them empty) by re-parsing each deck's
// decklist_raw and each cube's card_list, numbering rows the way the write paths do.
// It only ever writes NULLs, so a second run, or a run after the write paths have
// taken over, changes nothing; a row the list no longer explains stays NULL.
func (s *Store) BackfillCardPositions(ctx context.Context, parse func(raw string) []ListEntry) (BackfillReport, error) {
	var r BackfillReport
	var err error
	if r.Decks, r.DeckCards, err = s.backfillDeckPositions(ctx, parse); err != nil {
		return r, fmt.Errorf("deck positions: %w", err)
	}
	if r.Cubes, r.CubeCards, err = s.backfillCubePositions(ctx, parse); err != nil {
		return r, fmt.Errorf("cube positions: %w", err)
	}
	return r, nil
}

type rawList struct {
	id  uuid.UUID
	raw string
}

func (s *Store) listsNeedingPositions(ctx context.Context, q string) ([]rawList, error) {
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rawList
	for rows.Next() {
		var l rawList
		if err := rows.Scan(&l.id, &l.raw); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// Deck rows match on (card_name, board), the table's key: card_name is what the list
// wrote, so the parse reproduces it exactly. The position is the entry's index in
// the parse, as insertDecklistCards writes it.
func (s *Store) backfillDeckPositions(ctx context.Context, parse func(string) []ListEntry) (int, int, error) {
	decks, err := s.listsNeedingPositions(ctx, `
		SELECT d.id, d.decklist_raw FROM decklists d
		WHERE EXISTS (SELECT 1 FROM decklist_cards dc
		              WHERE dc.decklist_id = d.id AND dc.position IS NULL)`)
	if err != nil {
		return 0, 0, err
	}
	var touched, filled int
	for _, d := range decks {
		var names, boards []string
		var positions []int
		seen := map[[2]string]bool{}
		for i, e := range parse(d.raw) {
			key := [2]string{e.Name, e.Board}
			if seen[key] {
				continue
			}
			seen[key] = true
			names, boards, positions = append(names, e.Name), append(boards, e.Board), append(positions, i)
		}
		ct, err := s.pool.Exec(ctx, `
			UPDATE decklist_cards dc SET position = v.pos
			FROM unnest($2::text[], $3::text[], $4::int[]) AS v(name, board, pos)
			WHERE dc.decklist_id = $1 AND dc.position IS NULL
			  AND dc.card_name = v.name AND dc.board = v.board`,
			d.id, names, boards, positions)
		if err != nil {
			return touched, filled, fmt.Errorf("deck %s: %w", d.id, err)
		}
		if n := int(ct.RowsAffected()); n > 0 {
			touched++
			filled += n
		}
	}
	return touched, filled, nil
}

// Cube rows are keyed by the printing the sync resolved, which the list text alone
// can't name without Scryfall. The pool lookup the deck resolver uses maps a name to
// the active pool card it answers to, and that is the row to number. Positions count
// distinct printings in list order, as SyncCubeCards writes them. A name two pool
// printings share numbers only one; the other stays NULL until the next sync.
func (s *Store) backfillCubePositions(ctx context.Context, parse func(string) []ListEntry) (int, int, error) {
	cubes, err := s.listsNeedingPositions(ctx, `
		SELECT c.id, c.card_list FROM cubes c
		WHERE c.card_list IS NOT NULL
		  AND EXISTS (SELECT 1 FROM cube_cards cc
		              WHERE cc.cube_id = c.id AND cc.position IS NULL)`)
	if err != nil {
		return 0, 0, err
	}
	var touched, filled int
	for _, c := range cubes {
		var names []string
		for _, e := range parse(c.raw) {
			if e.Board == domain.BoardMain { // the pool is the main board (ingest)
				names = append(names, e.Name)
			}
		}
		pool, err := s.LookupCubeCardsByName(ctx, c.id, names)
		if err != nil {
			return touched, filled, fmt.Errorf("cube %s: %w", c.id, err)
		}
		var ids []uuid.UUID
		var positions []int
		seen := map[uuid.UUID]bool{}
		for _, n := range names {
			card, ok := pool[strings.ToLower(n)]
			if !ok {
				card, ok = pool[strings.ToLower(FrontFace(n))]
			}
			if !ok || seen[card.ScryfallID] {
				continue
			}
			seen[card.ScryfallID] = true
			positions = append(positions, len(ids))
			ids = append(ids, card.ScryfallID)
		}
		ct, err := s.pool.Exec(ctx, `
			UPDATE cube_cards cc SET position = v.pos
			FROM unnest($2::uuid[], $3::int[]) AS v(card_id, pos)
			WHERE cc.cube_id = $1 AND cc.position IS NULL AND cc.card_id = v.card_id`,
			c.id, ids, positions)
		if err != nil {
			return touched, filled, fmt.Errorf("cube %s: %w", c.id, err)
		}
		if n := int(ct.RowsAffected()); n > 0 {
			touched++
			filled += n
		}
	}
	return touched, filled, nil
}
