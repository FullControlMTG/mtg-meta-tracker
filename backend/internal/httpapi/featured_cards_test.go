package httpapi

import (
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

func TestMatchFeatured(t *testing.T) {
	bolt, fire, zap := uuid.New(), uuid.New(), uuid.New()
	cards := []domain.DecklistCard{
		{CardName: "Lightning Bolt", CardID: &bolt, IsResolved: true, Board: domain.BoardMain},
		{CardName: "Fire / Ice", CardID: &fire, IsResolved: true, Board: domain.BoardMain},
		{CardName: "Zap", CardID: &zap, IsResolved: true, Board: domain.BoardSide},
		{CardName: "Typo", Board: domain.BoardMain},
	}
	canonical := map[uuid.UUID]string{bolt: "Lightning Bolt", fire: "Fire // Ice", zap: "Zap"}

	cases := []struct {
		names   []string
		want    []uuid.UUID
		wantErr string
	}{
		{names: nil, want: []uuid.UUID{}},
		{names: []string{}, want: []uuid.UUID{}},
		// Pick order, case-insensitive, as written or canonical.
		{names: []string{"fire // ice", " LIGHTNING bolt "}, want: []uuid.UUID{fire, bolt}},
		{names: []string{"Fire / Ice"}, want: []uuid.UUID{fire}},
		{names: []string{"Zap"}, wantErr: errFeaturedNotInDeck},  // side board
		{names: []string{"Typo"}, wantErr: errFeaturedNotInDeck}, // unresolved
		{names: []string{"Brainstorm"}, wantErr: errFeaturedNotInDeck},
		{names: []string{""}, wantErr: errFeaturedNotInDeck},
		// Two names for one card are one pick twice.
		{names: []string{"Fire / Ice", "Fire // Ice"}, wantErr: errFeaturedRepeated},
		{names: []string{"Lightning Bolt", "lightning bolt"}, wantErr: errFeaturedRepeated},
		{names: []string{"a", "b", "c", "d"}, wantErr: errFeaturedTooMany},
	}
	for _, tc := range cases {
		got, err := matchFeatured(tc.names, cards, canonical)
		if tc.wantErr != "" {
			var api apiError
			if !errors.As(err, &api) || api.status != 400 || api.msg != tc.wantErr {
				t.Errorf("matchFeatured(%q) = %v, %v; want 400 %q", tc.names, got, err, tc.wantErr)
			}
			continue
		}
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("matchFeatured(%q) = %v, %v; want %v", tc.names, got, err, tc.want)
		}
	}
}

func TestKeepFeatured(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	cards := []domain.DecklistCard{
		{CardName: "C", CardID: &c, IsResolved: true, Board: domain.BoardMain},
		{CardName: "A", CardID: &a, IsResolved: true, Board: domain.BoardMain},
		{CardName: "B", CardID: &b, IsResolved: true, Board: domain.BoardSide},
	}
	if got, want := keepFeatured([]uuid.UUID{b, a, c}, cards), []uuid.UUID{a, c}; !reflect.DeepEqual(got, want) {
		t.Errorf("keepFeatured = %v, want %v (order kept, side board dropped)", got, want)
	}
	if got := keepFeatured(nil, cards); got == nil || len(got) != 0 {
		t.Errorf("keepFeatured(nil) = %#v, want empty", got)
	}
}
