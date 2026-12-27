package store

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var (
	allGroups  = []string{"logged_out", "users", "admins"}
	rootViews  = []string{"home", "dashboard"}
	signedIn   = []string{"users", "admins"}
	adminsOnly = []string{"admins"}
	usersOnly  = []string{"users"}
)

func mustAnnouncement(t *testing.T, st *Store, markdown string, audiences, locations []string, enabled bool) Announcement {
	t.Helper()
	a, err := st.CreateAnnouncement(context.Background(), markdown, "#2e7d32", audiences, locations, enabled)
	if err != nil {
		t.Fatalf("create announcement %q: %v", markdown, err)
	}
	return a
}

// positions lists the announcements as markdown@position, in display order.
func positions(t *testing.T, st *Store) []string {
	t.Helper()
	as, err := st.ListAnnouncements(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, a := range as {
		out = append(out, a.Markdown+"@"+strconv.Itoa(a.Position))
	}
	return out
}

func TestCreateAnnouncementAppends(t *testing.T) {
	st := testStore(t)
	for i, md := range []string{"a", "b", "c"} {
		a := mustAnnouncement(t, st, md, allGroups, rootViews, false)
		if a.Position != i || a.Revision != 1 || a.Enabled {
			t.Fatalf("%s: position=%d revision=%d enabled=%v, want %d, 1, false",
				md, a.Position, a.Revision, a.Enabled, i)
		}
	}
	if got, want := positions(t, st), []string{"a@0", "b@1", "c@2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
}

func TestUpdateAnnouncementRevisionRule(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	a := mustAnnouncement(t, st, "hello", allGroups, rootViews, false)

	str := func(s string) *string { return &s }
	strs := func(s ...string) *[]string { return &s }
	on := true
	steps := []struct {
		name  string
		patch AnnouncementPatch
		rev   int
	}{
		{"enabled only", AnnouncementPatch{Enabled: &on}, 1},
		{"empty", AnnouncementPatch{}, 1},
		{"same markdown", AnnouncementPatch{Markdown: str("hello")}, 1},
		{"markdown", AnnouncementPatch{Markdown: str("hello, world")}, 2},
		{"color", AnnouncementPatch{Color: str("#c62828")}, 3},
		{"same audiences", AnnouncementPatch{Audiences: strs(allGroups...)}, 3},
		{"audiences", AnnouncementPatch{Audiences: strs("admins")}, 4},
		{"audiences and enabled", AnnouncementPatch{Audiences: strs("users"), Enabled: new(bool)}, 5},
		{"same locations", AnnouncementPatch{Locations: strs(rootViews...)}, 5},
		{"locations", AnnouncementPatch{Locations: strs("cube_pages", "deck_pages")}, 6},
	}
	for _, s := range steps {
		got, err := st.UpdateAnnouncement(ctx, a.ID, s.patch)
		if err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
		if got.Revision != s.rev {
			t.Errorf("%s: revision = %d, want %d", s.name, got.Revision, s.rev)
		}
	}
	got, err := st.UpdateAnnouncement(ctx, a.ID, AnnouncementPatch{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Markdown != "hello, world" || got.Color != "#c62828" || !reflect.DeepEqual(got.Audiences, usersOnly) ||
		!reflect.DeepEqual(got.Locations, []string{"cube_pages", "deck_pages"}) || got.Enabled || got.Position != 0 {
		t.Fatalf("after patches = %+v", got)
	}
	if !got.UpdatedAt.After(a.UpdatedAt) {
		t.Errorf("updated_at = %v, want later than %v", got.UpdatedAt, a.UpdatedAt)
	}

	if _, err := st.UpdateAnnouncement(ctx, uuid.New(), AnnouncementPatch{Enabled: &on}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id: err = %v, want ErrNotFound", err)
	}
	if _, err := st.UpdateAnnouncement(ctx, uuid.New(), AnnouncementPatch{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown id, empty patch: err = %v, want ErrNotFound", err)
	}
}

func TestReorderAnnouncements(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	a := mustAnnouncement(t, st, "a", allGroups, rootViews, false)
	b := mustAnnouncement(t, st, "b", allGroups, rootViews, false)
	c := mustAnnouncement(t, st, "c", allGroups, rootViews, false)

	got, err := st.ReorderAnnouncements(ctx, []uuid.UUID{c.ID, a.ID, b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ID != c.ID || got[1].ID != a.ID || got[2].ID != b.ID {
		t.Fatalf("returned order = %+v, want c, a, b", got)
	}
	for _, x := range got {
		if x.Revision != 1 {
			t.Errorf("%s: revision = %d, reorder must not bump it", x.Markdown, x.Revision)
		}
	}
	want := []string{"c@0", "a@1", "b@2"}
	if p := positions(t, st); !reflect.DeepEqual(p, want) {
		t.Fatalf("order = %v, want %v", p, want)
	}

	for name, ids := range map[string][]uuid.UUID{
		"missing":    {c.ID, a.ID},
		"extra":      {c.ID, a.ID, b.ID, uuid.New()},
		"duplicated": {c.ID, a.ID, a.ID},
		"unknown":    {c.ID, a.ID, uuid.New()},
		"empty":      {},
	} {
		if _, err := st.ReorderAnnouncements(ctx, ids); !errors.Is(err, ErrAnnouncementOrderMismatch) {
			t.Errorf("%s: err = %v, want ErrAnnouncementOrderMismatch", name, err)
		}
		if p := positions(t, st); !reflect.DeepEqual(p, want) {
			t.Errorf("%s: order changed to %v", name, p)
		}
	}
}

func TestReorderNoAnnouncements(t *testing.T) {
	st := testStore(t)
	got, err := st.ReorderAnnouncements(context.Background(), []uuid.UUID{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want [], nil", got, err)
	}
}

func TestDeleteAnnouncementRedensifies(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	mustAnnouncement(t, st, "a", allGroups, rootViews, false)
	b := mustAnnouncement(t, st, "b", allGroups, rootViews, false)
	mustAnnouncement(t, st, "c", allGroups, rootViews, false)
	mustAnnouncement(t, st, "d", allGroups, rootViews, false)

	if err := st.DeleteAnnouncement(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, want := positions(t, st), []string{"a@0", "c@1", "d@2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	// The next create still appends after the renumbered rows.
	mustAnnouncement(t, st, "e", allGroups, rootViews, false)
	if got, want := positions(t, st), []string{"a@0", "c@1", "d@2", "e@3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	if err := st.DeleteAnnouncement(ctx, b.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestListVisibleAnnouncements(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	mustAnnouncement(t, st, "everyone", allGroups, rootViews, true)
	mustAnnouncement(t, st, "everyone-off", allGroups, rootViews, false)
	mustAnnouncement(t, st, "signed-in", signedIn, rootViews, true)
	mustAnnouncement(t, st, "admins", adminsOnly, rootViews, true)
	mustAnnouncement(t, st, "users", usersOnly, rootViews, true)
	mustAnnouncement(t, st, "users-off", usersOnly, rootViews, false)
	mustAnnouncement(t, st, "cube-and-deck", allGroups, []string{"deck_pages", "cube_pages"}, true)
	mustAnnouncement(t, st, "login", allGroups, []string{"login"}, true)

	for name, tc := range map[string]struct {
		group     string
		locations []string
		want      []string
	}{
		"signed out": {"logged_out", rootViews, []string{"everyone"}},
		"user":       {"users", rootViews, []string{"everyone", "signed-in", "users"}},
		"admin":      {"admins", rootViews, []string{"everyone", "signed-in", "admins"}},
		"one view":   {"users", []string{"dashboard"}, []string{"everyone", "signed-in", "users"}},
		// A banner on both locations a page asks for comes back once.
		"cube deck page": {"users", []string{"cube_pages", "deck_pages"}, []string{"cube-and-deck"}},
		"login":          {"logged_out", []string{"login"}, []string{"login"}},
		"no match":       {"admins", []string{"settings"}, []string{}},
		"no locations":   {"admins", []string{}, []string{}},
	} {
		got, err := st.ListVisibleAnnouncements(ctx, tc.group, tc.locations)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		md := []string{}
		for _, a := range got {
			md = append(md, a.Markdown)
		}
		if !reflect.DeepEqual(md, tc.want) {
			t.Errorf("%s: got %v, want %v", name, md, tc.want)
		}
	}
}

func TestAnnouncementConstraints(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	long := strings.Repeat("x", 2001)
	// btrim strips only spaces, so the CHECK alone lets a newline-only body through;
	// the handler's trim is what rejects that.
	for name, tc := range map[string]struct {
		markdown, color      string
		audiences, locations []string
	}{
		"unknown audience": {"hi", "#2e7d32", []string{"everyone"}, rootViews},
		"no audiences":     {"hi", "#2e7d32", []string{}, rootViews},
		"unknown location": {"hi", "#2e7d32", allGroups, []string{"admin"}},
		"no locations":     {"hi", "#2e7d32", allGroups, []string{}},
		"upper-case":       {"hi", "#2E7D32", allGroups, rootViews},
		"no hash":          {"hi", "2e7d32", allGroups, rootViews},
		"short color":      {"hi", "#2e7", allGroups, rootViews},
		"named color":      {"hi", "red", allGroups, rootViews},
		"blank markdown":   {"    ", "#2e7d32", allGroups, rootViews},
		"long markdown":    {long, "#2e7d32", allGroups, rootViews},
	} {
		if _, err := st.CreateAnnouncement(ctx, tc.markdown, tc.color, tc.audiences, tc.locations, false); err == nil {
			t.Errorf("%s: insert succeeded, want a CHECK violation", name)
		}
	}
	if p := positions(t, st); len(p) != 0 {
		t.Fatalf("rejected inserts left rows: %v", p)
	}

	mustAnnouncement(t, st, strings.Repeat("x", 2000), allGroups, rootViews, false)
	a := mustAnnouncement(t, st, "ok", allGroups, rootViews, false)
	bad := "#FFFFFF"
	if _, err := st.UpdateAnnouncement(ctx, a.ID, AnnouncementPatch{Color: &bad}); err == nil {
		t.Error("update to an upper-case color succeeded, want a CHECK violation")
	}
	empty := []string{}
	if _, err := st.UpdateAnnouncement(ctx, a.ID, AnnouncementPatch{Locations: &empty}); err == nil {
		t.Error("update to no locations succeeded, want a CHECK violation")
	}
}
