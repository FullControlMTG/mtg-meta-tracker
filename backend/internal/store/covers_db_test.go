package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// A deck's cover is its picks, else its first resolved main-board non-basic card by
// position (NULLs last, then name), else nothing; one call answers for every deck.
func TestDeckCovers(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := mustUser(t, st, "owner", domain.RoleUser)
	card := func(name, typeLine string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		c := &domain.Card{ScryfallID: id, Name: name, Raw: []byte(`{}`)}
		if typeLine != "" {
			c.TypeLine = &typeLine
		}
		if err := st.UpsertCard(ctx, c); err != nil {
			t.Fatal(err)
		}
		return id
	}
	island := card("Island", "Basic Land — Island")
	snow := card("Snow-Covered Forest", "Basic Snow Land — Forest")
	wastes := card("Wastes", "Basic Land")
	bolt := card("Lightning Bolt", "Instant")
	ring := card("Sol Ring", "Artifact")
	zap := card("Zap", "Instant")
	vault := card("Mystery Vault", "") // no type_line: not known to be basic

	dc := func(name string, id *uuid.UUID, board string) domain.DecklistCard {
		return domain.DecklistCard{CardName: name, CardID: id, IsResolved: id != nil, Quantity: 1, Board: board}
	}
	deck := func(name string, cards ...domain.DecklistCard) *domain.Decklist {
		t.Helper()
		d := &domain.Decklist{UserID: owner.ID, Name: name, Status: "active", DecklistRaw: "x"}
		if err := st.CreateDecklist(ctx, d, cards); err != nil {
			t.Fatal(err)
		}
		return d
	}
	fallback := deck("Fallback",
		dc("Island", &island, domain.BoardMain),
		dc("Snow-Covered Forest", &snow, domain.BoardMain),
		dc("Wastes", &wastes, domain.BoardMain),
		dc("Typo", nil, domain.BoardMain),
		dc("Sol Ring", &ring, domain.BoardSide),
		dc("Zap", &zap, domain.BoardMain),
		dc("Lightning Bolt", &bolt, domain.BoardMain))
	basics := deck("Basics only",
		dc("Island", &island, domain.BoardMain),
		dc("Typo", nil, domain.BoardMain),
		dc("Sol Ring", &ring, domain.BoardSide))
	untyped := deck("Untyped", dc("Island", &island, domain.BoardMain), dc("Mystery Vault", &vault, domain.BoardMain))
	featured := deck("Featured", dc("Zap", &zap, domain.BoardMain), dc("Lightning Bolt", &bolt, domain.BoardMain))
	featured.FeaturedCardIDs = []uuid.UUID{bolt, zap}
	if err := st.UpdateDecklist(ctx, featured, nil); err != nil {
		t.Fatal(err)
	}
	// Rows the backfill couldn't place sort after placed ones, then by name.
	unplaced := deck("Unplaced", dc("Zap", &zap, domain.BoardMain), dc("Lightning Bolt", &bolt, domain.BoardMain),
		dc("Sol Ring", &ring, domain.BoardMain))
	mustExec(t, st.pool, `UPDATE decklist_cards SET position = NULL
		WHERE decklist_id = $1 AND card_name <> 'Sol Ring'`, unplaced.ID)
	missing := uuid.New()

	got, err := st.DeckCovers(ctx, []uuid.UUID{fallback.ID, basics.ID, untyped.ID, featured.ID, unplaced.ID, missing})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID][]uuid.UUID{
		fallback.ID: {zap},
		basics.ID:   {},
		untyped.ID:  {vault},
		featured.ID: {bolt, zap},
		unplaced.ID: {ring},
		missing:     {},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("DeckCovers = %v, want %v", got, want)
	}

	mustExec(t, st.pool, `UPDATE decklist_cards SET position = NULL WHERE decklist_id = $1`, unplaced.ID)
	if got, err = st.DeckCovers(ctx, []uuid.UUID{unplaced.ID}); err != nil {
		t.Fatal(err)
	}
	if want := []uuid.UUID{bolt}; !reflect.DeepEqual(got[unplaced.ID], want) {
		t.Errorf("all unplaced: cover %v, want %v (first by name)", got[unplaced.ID], want)
	}

	if got, err = st.DeckCovers(ctx, nil); err != nil || len(got) != 0 {
		t.Errorf("no ids: %v, %v", got, err)
	}
}

// Picks round-trip through create and update in order, and updating to none
// stores an empty array rather than NULL.
func TestDecklistFeaturedCardWrites(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	owner := mustUser(t, st, "owner", domain.RoleUser)
	a, b := uuid.New(), uuid.New()
	d := &domain.Decklist{UserID: owner.ID, Name: "Burn", Status: "active", DecklistRaw: "x",
		FeaturedCardIDs: []uuid.UUID{b, a}}
	if err := st.CreateDecklist(ctx, d, nil); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetDecklist(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []uuid.UUID{b, a}; !reflect.DeepEqual(got.FeaturedCardIDs, want) {
		t.Errorf("created picks %v, want %v", got.FeaturedCardIDs, want)
	}
	got.FeaturedCardIDs = nil
	if err := st.UpdateDecklist(ctx, got, nil); err != nil {
		t.Fatal(err)
	}
	if got, err = st.GetDecklist(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got.FeaturedCardIDs == nil || len(got.FeaturedCardIDs) != 0 {
		t.Errorf("cleared picks %#v, want empty", got.FeaturedCardIDs)
	}
}
