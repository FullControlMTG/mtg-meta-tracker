package httpapi

import (
	"reflect"
	"testing"
	"time"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/config"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// A server with only the field today reads: the playgroup's timezone.
func tzServer(t *testing.T, zone string) *Server {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatalf("load %s: %v", zone, err)
	}
	return &Server{cfg: config.Config{Timezone: loc}}
}

func TestParsePlayedAt(t *testing.T) {
	day := time.Date(2026, 7, 24, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		in      string
		want    *time.Time
		wantErr bool
	}{
		// Empty is no date: played_at is optional.
		{in: "", want: nil},
		{in: "   ", want: nil},
		{in: "2026-07-24", want: &day},
		// Served as RFC3339, so a client handing back what it was given still works —
		// and the zone is dropped rather than allowed to shift the calendar day.
		{in: "2026-07-24T00:00:00Z", want: &day},
		{in: "2026-07-24T23:30:00-07:00", want: &day},
		{in: "24/07/2026", wantErr: true},
		{in: "yesterday", wantErr: true},
		{in: "bad", wantErr: true},
	}
	for _, tc := range cases {
		got, err := parsePlayedAt(tc.in)
		if tc.wantErr {
			if err == nil || err.Error() != "played_at must be a date (YYYY-MM-DD)" {
				t.Errorf("parsePlayedAt(%q) = %v, %v; want the date error", tc.in, got, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("parsePlayedAt(%q): %v", tc.in, err)
			continue
		}
		if (got == nil) != (tc.want == nil) || (got != nil && !got.Equal(*tc.want)) {
			t.Errorf("parsePlayedAt(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// The whole point of the configured zone: the server runs in UTC, where the day has
// already turned over while it is still yesterday afternoon for the playgroup.
func TestTodayUsesConfiguredZone(t *testing.T) {
	la := tzServer(t, "America/Los_Angeles")
	utc := &Server{cfg: config.Config{Timezone: time.UTC}}

	laDay := la.today()
	utcDay := utc.today()
	if d := utcDay.Sub(laDay); d != 0 && d != 24*time.Hour {
		t.Errorf("LA today %v vs UTC today %v: want the same day or one behind", laDay, utcDay)
	}
	if h := time.Now().UTC().Hour(); h < 7 && laDay.Equal(utcDay) {
		t.Errorf("at %02d:00 UTC the LA day should still be the day before: %v == %v",
			h, laDay, utcDay)
	}
}

func TestWithCubeTagsKeepsOtherTags(t *testing.T) {
	a := &domain.Cube{DeckTag: "cube:a"}
	b := &domain.Cube{DeckTag: "cube:b"}
	got := withCubeTags([]string{"cube:old", "event:fnm"}, []*domain.Cube{a, b})
	if want := []string{"event:fnm", "cube:a", "cube:b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := withCubeTags(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("no tags: %#v, want an empty non-nil slice", got)
	}
}

func TestCollectionIDsAlias(t *testing.T) {
	if collectionIDs(nil, "") != nil {
		t.Error("nothing sent should name no collections")
	}
	if got := collectionIDs(nil, "c1"); got == nil || !reflect.DeepEqual(*got, []string{"c1"}) {
		t.Errorf("cube_id alias: %v", got)
	}
	empty := []string{}
	if got := collectionIDs(&empty, "c1"); got == nil || len(*got) != 0 {
		t.Errorf("collection_ids wins over cube_id: %v", got)
	}
}
