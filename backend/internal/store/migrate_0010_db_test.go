package store

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// testParse stands in for decklist.ListEntries, which store can't import: one entry
// per non-blank line, and a "Sideboard" line moves the rest to the side board.
func testParse(raw string) []ListEntry {
	var out []ListEntry
	board := domain.BoardMain
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case line == "Sideboard":
			board = domain.BoardSide
		default:
			out = append(out, ListEntry{Name: line, Board: board})
		}
	}
	return out
}

// readPositions reads name -> position (-1 for NULL) from a query of (name, position) rows.
func readPositions(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) map[string]int {
	t.Helper()
	rows, err := pool.Query(context.Background(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var name string
		var pos *int
		if err := rows.Scan(&name, &pos); err != nil {
			t.Fatal(err)
		}
		out[name] = -1
		if pos != nil {
			out[name] = *pos
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

const deckPositionsSQL = `SELECT card_name || '/' || board, position
	FROM decklist_cards WHERE decklist_id = $1`

const cubePositionsSQL = `SELECT c.name, cc.position
	FROM cube_cards cc JOIN cards c ON c.scryfall_id = cc.card_id WHERE cc.cube_id = $1`

// 0010 applies on a database holding decks and a cube, leaves their positions empty
// for the backfill, and caps featured_card_ids at three.
func TestMigrate0010FeatureCards(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 9)
	var deck, cube string
	if err := pool.QueryRow(ctx, `
		WITH u AS (INSERT INTO users (username, display_name) VALUES ('owner', 'Owner') RETURNING id)
		INSERT INTO decklists (user_id, name, decklist_raw) SELECT id, 'Burn', 'Bolt' FROM u
		RETURNING id`).Scan(&deck); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO cubes (name, card_list) VALUES ('cube', 'Bolt') RETURNING id`).Scan(&cube); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO cards (scryfall_id, name, raw) VALUES (gen_random_uuid(), 'Bolt', '{}')`)
	mustExec(t, pool, `INSERT INTO decklist_cards (decklist_id, card_id, card_name, is_resolved)
		SELECT $1, scryfall_id, name, true FROM cards`, deck)
	mustExec(t, pool, `INSERT INTO cube_cards (cube_id, card_id) SELECT $1, scryfall_id FROM cards`, cube)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var nulls int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM decklist_cards WHERE position IS NULL)
		+ (SELECT count(*) FROM cube_cards WHERE position IS NULL)`).Scan(&nulls); err != nil {
		t.Fatal(err)
	}
	if nulls != 2 {
		t.Errorf("%d NULL positions after migrating, want 2 (left for the backfill)", nulls)
	}

	for _, table := range []string{"decklists", "cubes"} {
		var featured []uuid.UUID
		if err := pool.QueryRow(ctx, `SELECT featured_card_ids FROM `+table).Scan(&featured); err != nil {
			t.Fatal(err)
		}
		if featured == nil || len(featured) != 0 {
			t.Errorf("%s.featured_card_ids = %#v, want empty", table, featured)
		}
		three := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
		if _, err := pool.Exec(ctx, `UPDATE `+table+` SET featured_card_ids = $1`, three); err != nil {
			t.Errorf("%s: three featured cards: %v", table, err)
		}
		_, err := pool.Exec(ctx, `UPDATE `+table+` SET featured_card_ids = $1`, append(three, uuid.New()))
		if code := pgCode(err); code != "23514" { // check_violation
			t.Errorf("%s: four featured cards: %v (code %q), want check violation", table, err, code)
		}
	}
}

// New writes number cards in list order: a saved deck by its parsed entries, a
// synced cube by its pool, and a re-save or re-sync renumbers.
func TestCardPositionWrites(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := mustUser(t, st, "owner", domain.RoleUser)
	card := func(name string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if err := st.UpsertCard(ctx, &domain.Card{ScryfallID: id, Name: name, Raw: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	zap, bolt, ring := card("Zap"), card("Bolt"), card("Ring")

	dc := func(name string, id *uuid.UUID, board string) domain.DecklistCard {
		return domain.DecklistCard{CardName: name, CardID: id, IsResolved: id != nil, Quantity: 1, Board: board}
	}
	d := &domain.Decklist{UserID: owner.ID, Name: "Burn", Status: "active", DecklistRaw: "x"}
	if err := st.CreateDecklist(ctx, d, []domain.DecklistCard{
		dc("Zap", &zap, domain.BoardMain),
		dc("Bolt", &bolt, domain.BoardMain),
		dc("Typo", nil, domain.BoardMain),
		dc("Zap", &zap, domain.BoardSide),
		dc("Bolt", &bolt, domain.BoardMain), // a repeat keeps its first position
	}, nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"Zap/main": 0, "Bolt/main": 1, "Typo/main": 2, "Zap/side": 3}
	if got := readPositions(t, st.pool, deckPositionsSQL, d.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("created deck positions = %v, want %v", got, want)
	}
	if d.FeaturedCardIDs == nil {
		t.Error("created deck's FeaturedCardIDs is nil, want empty (it serializes as [])")
	}

	if err := st.UpdateDecklist(ctx, d, []domain.DecklistCard{
		dc("Ring", &ring, domain.BoardMain),
		dc("Zap", &zap, domain.BoardMain),
	}, nil); err != nil {
		t.Fatal(err)
	}
	want = map[string]int{"Ring/main": 0, "Zap/main": 1}
	if got := readPositions(t, st.pool, deckPositionsSQL, d.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("edited deck positions = %v, want %v", got, want)
	}

	cube := &domain.Cube{Name: "Cube", OwnerID: &owner.ID}
	if err := st.CreateCube(ctx, cube); err != nil {
		t.Fatal(err)
	}
	sync := func(ids ...uuid.UUID) {
		t.Helper()
		pool := make([]PoolCard, len(ids))
		for i, id := range ids {
			pool[i] = PoolCard{CardID: id, Quantity: 1}
		}
		if _, err := st.SyncCubeCards(ctx, cube.ID, pool); err != nil {
			t.Fatal(err)
		}
	}
	sync(zap, bolt, ring)
	want = map[string]int{"Zap": 0, "Bolt": 1, "Ring": 2}
	if got := readPositions(t, st.pool, cubePositionsSQL, cube.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("synced cube positions = %v, want %v", got, want)
	}
	sync(ring, zap) // Bolt leaves the pool and keeps its last position
	want = map[string]int{"Ring": 0, "Zap": 1, "Bolt": 1}
	if got := readPositions(t, st.pool, cubePositionsSQL, cube.ID); !reflect.DeepEqual(got, want) {
		t.Errorf("re-synced cube positions = %v, want %v", got, want)
	}
}

// The backfill numbers rows written before 0010 the way the write paths would, leaves
// what the list doesn't explain NULL, and a second run changes nothing.
func TestBackfillCardPositions(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 9)
	var deck, cube string
	if err := pool.QueryRow(ctx, `
		WITH u AS (INSERT INTO users (username, display_name) VALUES ('owner', 'Owner') RETURNING id)
		INSERT INTO decklists (user_id, name, decklist_raw)
		SELECT id, 'Burn', E'Zap\nBolt\nTypo\n\nSideboard\nZap\nRing' FROM u
		RETURNING id`).Scan(&deck); err != nil {
		t.Fatal(err)
	}
	// The pool list writes a flavor-less DFC with one slash and repeats a card; the
	// pool also holds Gone (not in the list) and an inactive Old.
	if err := pool.QueryRow(ctx, `INSERT INTO cubes (name, card_list)
		VALUES ('cube', E'Zap\nFire / Ice\nMissing\nZap\nBolt\nSideboard\nRing') RETURNING id`).Scan(&cube); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `
		INSERT INTO cards (scryfall_id, name, cmc, raw)
		SELECT gen_random_uuid(), n, 0, '{}'
		  FROM unnest(ARRAY['Zap', 'Bolt', 'Ring', 'Fire // Ice', 'Gone', 'Old']) AS n`)
	mustExec(t, pool, `
		INSERT INTO decklist_cards (decklist_id, card_id, card_name, is_resolved, board)
			SELECT $1::uuid, scryfall_id, name, true, 'main' FROM cards
			 WHERE name IN ('Zap', 'Bolt', 'Gone')
			UNION ALL SELECT $1::uuid, NULL, 'Typo', false, 'main'
			UNION ALL SELECT $1::uuid, scryfall_id, name, true, 'side' FROM cards
			 WHERE name IN ('Zap', 'Ring')`, deck)
	mustExec(t, pool, `INSERT INTO cube_cards (cube_id, card_id, is_active)
		SELECT $1, scryfall_id, name <> 'Old' FROM cards WHERE name <> 'Ring'`, cube)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	st := New(pool)

	r, err := st.BackfillCardPositions(ctx, testParse)
	if err != nil {
		t.Fatal(err)
	}
	if want := (BackfillReport{Decks: 1, DeckCards: 5, Cubes: 1, CubeCards: 3}); r != want {
		t.Errorf("first run report = %+v, want %+v", r, want)
	}
	wantDeck := map[string]int{"Zap/main": 0, "Bolt/main": 1, "Typo/main": 2, "Zap/side": 3,
		"Ring/side": 4, "Gone/main": -1}
	if got := readPositions(t, pool, deckPositionsSQL, deck); !reflect.DeepEqual(got, wantDeck) {
		t.Errorf("deck positions = %v, want %v", got, wantDeck)
	}
	// Distinct printings in list order, as a sync numbers them; Ring is side-board
	// only, so not in the pool.
	wantCube := map[string]int{"Zap": 0, "Fire // Ice": 1, "Bolt": 2, "Gone": -1, "Old": -1}
	if got := readPositions(t, pool, cubePositionsSQL, cube); !reflect.DeepEqual(got, wantCube) {
		t.Errorf("cube positions = %v, want %v", got, wantCube)
	}

	// A position already written is never overwritten.
	mustExec(t, pool, `UPDATE decklist_cards SET position = 9 WHERE card_name = 'Bolt'`)
	if r, err = st.BackfillCardPositions(ctx, testParse); err != nil {
		t.Fatal(err)
	}
	if r != (BackfillReport{}) {
		t.Errorf("second run report = %+v, want nothing filled", r)
	}
	wantDeck["Bolt/main"] = 9
	if got := readPositions(t, pool, deckPositionsSQL, deck); !reflect.DeepEqual(got, wantDeck) {
		t.Errorf("deck positions after the second run = %v, want %v", got, wantDeck)
	}
}
