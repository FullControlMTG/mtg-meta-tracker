package store

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// accessFixture is the §C2 cast: a public and a private cube, a member of the private
// one, someone in neither, an admin, and a deck owner who is in no cube at all — so
// "owner" and "member" are never the same person in a row of the table.
type accessFixture struct {
	st                                *Store
	member, outsider, admin, deckUser *domain.User
	pubCube, privCube                 *domain.Cube
}

func newAccessFixture(t *testing.T) *accessFixture {
	t.Helper()
	st := testStore(t)
	ctx := context.Background()
	f := &accessFixture{st: st}
	cubeOwner := mustUser(t, st, "cubeowner", domain.RoleUser)
	f.member = mustUser(t, st, "member", domain.RoleUser)
	f.outsider = mustUser(t, st, "outsider", domain.RoleUser)
	f.admin = mustUser(t, st, "siteadmin", domain.RoleAdmin)
	f.deckUser = mustUser(t, st, "deckuser", domain.RoleUser)

	f.pubCube = &domain.Cube{Name: "Public", OwnerID: &cubeOwner.ID}
	f.privCube = &domain.Cube{Name: "Private", OwnerID: &cubeOwner.ID}
	for _, c := range []*domain.Cube{f.pubCube, f.privCube} {
		if err := st.CreateCube(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.pool.Exec(ctx, `UPDATE cubes SET is_public = (id = $1)`, f.pubCube.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.pool.Exec(ctx,
		`INSERT INTO cube_members (cube_id, user_id) VALUES ($1,$2)`, f.privCube.ID, f.member.ID); err != nil {
		t.Fatal(err)
	}
	return f
}

// deck files a deck owned by deckUser under the given cubes, with the given privacy.
func (f *accessFixture) deck(t *testing.T, public bool, cubes ...*domain.Cube) *domain.Decklist {
	t.Helper()
	ctx := context.Background()
	played := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d := &domain.Decklist{UserID: f.deckUser.ID, Name: "deck", DecklistRaw: "1 Island",
		Status: domain.StatusActive, PlayedAt: &played}
	for _, c := range cubes {
		d.Tags = append(d.Tags, c.DeckTag)
	}
	if err := f.st.CreateDecklist(ctx, d, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.pool.Exec(ctx, `UPDATE decklists SET is_public=$2 WHERE id=$1`, d.ID, public); err != nil {
		t.Fatal(err)
	}
	got, err := f.st.GetDecklist(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

type viewer struct {
	name    string
	id      *uuid.UUID
	isAdmin bool
}

func (f *accessFixture) viewers() []viewer {
	return []viewer{
		{"anonymous", nil, false},
		{"non-member", &f.outsider.ID, false},
		{"member", &f.member.ID, false},
		{"owner", &f.deckUser.ID, false},
		{"admin", &f.admin.ID, true},
	}
}

func TestIsCubePublic(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()
	for _, tc := range []struct {
		id   uuid.UUID
		want bool
	}{{f.pubCube.ID, true}, {f.privCube.ID, false}, {uuid.New(), false}} {
		got, err := f.st.IsCubePublic(ctx, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("IsCubePublic(%s) = %v, %v; want %v", tc.id, got, err, tc.want)
		}
	}
}

// The deck row of §C2, for every kind of caller: public, or admin, or owner, or a
// member of any cube whose tag the deck carries.
func TestDeckReadable(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()
	decks := map[string]*domain.Decklist{
		"public standalone":       f.deck(t, true),
		"private standalone":      f.deck(t, false),
		"private in private cube": f.deck(t, false, f.privCube),
		"private in public cube":  f.deck(t, false, f.pubCube),
		"private in both cubes":   f.deck(t, false, f.pubCube, f.privCube),
		"public in public cube":   f.deck(t, true, f.pubCube),
	}
	// want[deck][viewer]
	want := map[string]map[string]bool{
		"public standalone":       {"anonymous": true, "non-member": true, "member": true, "owner": true, "admin": true},
		"private standalone":      {"owner": true, "admin": true},
		"private in private cube": {"member": true, "owner": true, "admin": true},
		// A public cube opens its own page, not the private decks filed under it.
		"private in public cube": {"owner": true, "admin": true},
		"private in both cubes":  {"member": true, "owner": true, "admin": true},
		"public in public cube":  {"anonymous": true, "non-member": true, "member": true, "owner": true, "admin": true},
	}
	for deckName, d := range decks {
		for _, v := range f.viewers() {
			got, err := f.st.DeckReadable(ctx, d, v.id, v.isAdmin)
			if err != nil {
				t.Fatal(err)
			}
			if got != want[deckName][v.name] {
				t.Errorf("%s, %s: readable=%v, want %v", deckName, v.name, got, want[deckName][v.name])
			}
			// The batch query is the same rule; a listing must agree with the page.
			batch, err := f.st.ReadableDeckIDs(ctx, []uuid.UUID{d.ID}, v.id, v.isAdmin)
			if err != nil {
				t.Fatal(err)
			}
			if batch[d.ID] != want[deckName][v.name] {
				t.Errorf("%s, %s: ReadableDeckIDs=%v, want %v", deckName, v.name, batch[d.ID], want[deckName][v.name])
			}
		}
	}
}

// collections lists only the cubes the caller can read, oldest first, so a deck never
// reveals a private cube to someone outside it.
func TestDeckCollections(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()
	both := f.deck(t, false, f.privCube, f.pubCube)
	standalone := f.deck(t, true)

	want := map[string][]uuid.UUID{
		"anonymous":  {f.pubCube.ID},
		"non-member": {f.pubCube.ID},
		"member":     {f.pubCube.ID, f.privCube.ID},
		// Owning the deck doesn't open the private cube it's filed under.
		"owner": {f.pubCube.ID},
		"admin": {f.pubCube.ID, f.privCube.ID},
	}
	for _, v := range f.viewers() {
		got, err := f.st.DeckCollections(ctx, []uuid.UUID{both.ID, standalone.ID}, v.id, v.isAdmin)
		if err != nil {
			t.Fatal(err)
		}
		var ids []uuid.UUID
		for _, c := range got[both.ID] {
			ids = append(ids, c.ID)
			if c.ID == f.pubCube.ID && (!c.IsPublic || c.Name != "Public") {
				t.Errorf("%s: public cube reported as %+v", v.name, c)
			}
		}
		if len(ids) != len(want[v.name]) {
			t.Errorf("%s: collections %v, want %v", v.name, ids, want[v.name])
			continue
		}
		for i := range ids {
			if ids[i] != want[v.name][i] {
				t.Errorf("%s: collections %v, want %v (oldest first)", v.name, ids, want[v.name])
			}
		}
		if len(got[standalone.ID]) != 0 {
			t.Errorf("%s: standalone deck has collections %v", v.name, got[standalone.ID])
		}
	}
}

// GetUsersByIDs backs the deck listings' owner field: one query, duplicates and
// unknown IDs tolerated, and an empty input never reaches the database.
func TestGetUsersByIDs(t *testing.T) {
	f := newAccessFixture(t)
	ctx := context.Background()

	got, err := f.st.GetUsersByIDs(ctx, []uuid.UUID{f.member.ID, f.deckUser.ID, f.member.ID, uuid.New()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[f.member.ID].Username != "member" || got[f.deckUser.ID].Username != "deckuser" {
		t.Fatalf("got %v, want member and deckuser only", got)
	}

	empty, err := f.st.GetUsersByIDs(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty input: got %v, %v", empty, err)
	}
}
