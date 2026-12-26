package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// The pool subset check (PWS-140 §C4) against a cube holding one Bolt (printing A),
// two Counterspells, and a Brainstorm that was removed from the pool.
func TestCheckPoolSubset(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := mustUser(t, st, "owner", domain.RoleUser)
	cube := &domain.Cube{Name: "Pool", OwnerID: &owner.ID}
	if err := st.CreateCube(ctx, cube); err != nil {
		t.Fatal(err)
	}

	card := func(name string, oracle *uuid.UUID) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if err := st.UpsertCard(ctx, &domain.Card{ScryfallID: id, OracleID: oracle, Name: name, Raw: []byte(`{}`)}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	boltOracle := uuid.New()
	boltA, boltB := card("Lightning Bolt", &boltOracle), card("Lightning Bolt", &boltOracle)
	counter := card("Counterspell", nil) // cached without an oracle id: matched by printing
	brainstorm := card("Brainstorm", nil)
	island := card("Island", nil)
	if _, err := st.SyncCubeCards(ctx, cube.ID, []PoolCard{{boltA, 1}, {counter, 2}, {brainstorm, 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.SyncCubeCards(ctx, cube.ID, []PoolCard{{boltA, 1}, {counter, 2}}); err != nil {
		t.Fatal(err) // Brainstorm is now an inactive row
	}

	deckCard := func(name string, id *uuid.UUID, qty int, board string) domain.DecklistCard {
		return domain.DecklistCard{CardName: name, CardID: id, IsResolved: id != nil, Quantity: qty, Board: board}
	}
	for _, tc := range []struct {
		name  string
		cards []domain.DecklistCard
		want  []PoolViolation
	}{
		{"subset, other printing, basics exempt", []domain.DecklistCard{
			deckCard("Lightning Bolt", &boltB, 1, domain.BoardMain),
			deckCard("Counterspell", &counter, 1, domain.BoardMain),
			deckCard("Counterspell", &counter, 1, domain.BoardSide),
			deckCard("Island", &island, 17, domain.BoardMain),
			deckCard("Snow-Covered Swamp", nil, 2, domain.BoardMain),
		}, nil},
		{"maybeboard exempt", []domain.DecklistCard{
			deckCard("Lightning Bolt", &boltA, 1, domain.BoardMain),
			deckCard("Lightning Bolt", &boltA, 3, domain.BoardMaybe),
			deckCard("Nonexistent Card", nil, 1, domain.BoardMaybe),
		}, nil},
		{"every violation, in deck order", []domain.DecklistCard{
			deckCard("Nonexistent Card", nil, 1, domain.BoardMain),
			deckCard("Lightning Bolt", &boltA, 1, domain.BoardMain),
			deckCard("Lightning Bolt", &boltB, 1, domain.BoardSide), // two copies of one slot
			deckCard("Brainstorm", &brainstorm, 1, domain.BoardMain),
			deckCard("Counterspell", &counter, 3, domain.BoardMain),
		}, []PoolViolation{
			{Name: "Nonexistent Card", Reason: PoolUnresolved, Requested: 1},
			{Name: "Lightning Bolt", Reason: PoolQuantity, Requested: 2, Available: 1},
			{Name: "Brainstorm", Reason: PoolMissing, Requested: 1},
			{Name: "Counterspell", Reason: PoolQuantity, Requested: 3, Available: 2},
		}},
	} {
		got, err := st.CheckPoolSubset(ctx, cube.ID, tc.cards)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, tc.want)
		}
	}
}

// ListDecklists applies the deck read rule in SQL, so a limit counts readable decks,
// and sort=updated orders by the last edit.
func TestListDecklistsReadableLimitSort(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()
	older := f.deck(t, true)
	hidden := f.deck(t, false)
	newer := f.deck(t, true)
	if _, err := f.st.pool.Exec(ctx, `UPDATE decklists SET updated_at = now() + interval '1 hour' WHERE id=$1`, older.ID); err != nil {
		t.Fatal(err)
	}
	got, err := f.st.ListDecklists(ctx, DecklistFilter{UserID: &f.deckUser.ID, Sort: SortUpdated, Limit: 2,
		ReadableBy: &DeckViewer{ID: &f.outsider.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != older.ID || got[1].ID != newer.ID {
		t.Errorf("outsider, updated, limit 2: %v", ids(got))
	}
	got, err = f.st.ListDecklists(ctx, DecklistFilter{UserID: &f.deckUser.ID, ReadableBy: &DeckViewer{ID: &f.deckUser.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Errorf("owner sees all three, got %v (hidden %s)", ids(got), hidden.ID)
	}
}

func ids(decks []domain.Decklist) []uuid.UUID {
	out := make([]uuid.UUID, len(decks))
	for i := range decks {
		out[i] = decks[i].ID
	}
	return out
}
