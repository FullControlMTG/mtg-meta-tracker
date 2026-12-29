package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// datedDecks files three decks under one cube, created in the order old, undated,
// recent: "old" was played on a later day than "recent", and "undated" has no
// played_at. Each sort orders them differently.
func datedDecks(t *testing.T) (*Store, *domain.Cube, map[string]*domain.Decklist) {
	t.Helper()
	st := testStore(t)
	ctx := context.Background()
	owner := mustUser(t, st, "owner", domain.RoleUser)
	cube := &domain.Cube{Name: "cube", OwnerID: &owner.ID}
	if err := st.CreateCube(ctx, cube); err != nil {
		t.Fatal(err)
	}
	late := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	early := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	decks := map[string]*domain.Decklist{}
	for i, s := range []struct {
		name   string
		played *time.Time
	}{{"old", &late}, {"undated", nil}, {"recent", &early}} {
		d := &domain.Decklist{CubeID: &cube.ID, UserID: owner.ID, Name: s.name, DecklistRaw: "1 Island",
			Status: domain.StatusActive, PlayedAt: s.played}
		if err := st.CreateDecklist(ctx, d, nil, nil); err != nil {
			t.Fatal(err)
		}
		// Spread created_at a day apart so the created order is unambiguous; updated_at
		// runs the other way.
		if _, err := st.pool.Exec(ctx, `UPDATE decklists SET created_at = $2, updated_at = $3 WHERE id = $1`,
			d.ID, time.Date(2026, 11, 1+i, 12, 0, 0, 0, time.UTC),
			time.Date(2026, 11, 10-i, 12, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
		decks[s.name] = d
	}
	return st, cube, decks
}

func TestCreateDecklistStoresNullPlayedAt(t *testing.T) {
	st, _, decks := datedDecks(t)
	ctx := context.Background()
	if decks["undated"].PlayedAt != nil {
		t.Errorf("created undated deck: played_at = %v, want nil", *decks["undated"].PlayedAt)
	}
	got, err := st.GetDecklist(ctx, decks["undated"].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlayedAt != nil {
		t.Errorf("read back undated deck: played_at = %v, want nil", *got.PlayedAt)
	}

	// Update writes the pointer through: clearing a dated deck stores NULL.
	old, err := st.GetDecklist(ctx, decks["old"].ID)
	if err != nil {
		t.Fatal(err)
	}
	old.PlayedAt = nil
	if err := st.UpdateDecklist(ctx, old, nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err = st.GetDecklist(ctx, old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PlayedAt != nil {
		t.Errorf("cleared deck: played_at = %v, want nil", *got.PlayedAt)
	}
}

func TestListDecklistsSorts(t *testing.T) {
	st, cube, _ := datedDecks(t)
	ctx := context.Background()
	for _, tc := range []struct {
		sort string
		want []string
	}{
		{"", []string{"recent", "undated", "old"}},
		{SortCreated, []string{"recent", "undated", "old"}},
		{SortUpdated, []string{"old", "undated", "recent"}},
		{SortPlayed, []string{"old", "recent", "undated"}},
	} {
		decks, err := st.ListDecklists(ctx, DecklistFilter{CubeID: &cube.ID, Sort: tc.sort})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range decks {
			got = append(got, d.Name)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("sort %q: %v, want %v", tc.sort, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("sort %q: %v, want %v", tc.sort, got, tc.want)
				break
			}
		}
	}
}

// A deck with no played_at still has a color-trend day: the day it was created.
func TestLoadDecksForAnalyticsFallsBackToCreatedDay(t *testing.T) {
	st, cube, decks := datedDecks(t)
	rows, err := st.LoadDecksForAnalytics(context.Background(), cube.ID)
	if err != nil {
		t.Fatal(err)
	}
	days := map[uuid.UUID]time.Time{}
	for _, r := range rows {
		days[r.ID] = r.PlayedAt
	}
	for name, want := range map[string]time.Time{
		"old":     time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		"undated": time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC),
		"recent":  time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	} {
		got, ok := days[decks[name].ID]
		if !ok {
			t.Errorf("%s missing from analytics rows", name)
			continue
		}
		if !got.Equal(want) {
			t.Errorf("%s day = %v, want %v", name, got, want)
		}
	}
}
