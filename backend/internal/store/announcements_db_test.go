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

func mustAnnouncement(t *testing.T, st *Store, markdown, audience string, enabled bool) Announcement {
	t.Helper()
	a, err := st.CreateAnnouncement(context.Background(), markdown, "#2e7d32", audience, enabled)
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
		a := mustAnnouncement(t, st, md, "everyone", false)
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
	a := mustAnnouncement(t, st, "hello", "everyone", false)

	str := func(s string) *string { return &s }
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
		{"audience", AnnouncementPatch{Audience: str("admins")}, 4},
		{"audience and enabled", AnnouncementPatch{Audience: str("users"), Enabled: new(bool)}, 5},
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
	if got.Markdown != "hello, world" || got.Color != "#c62828" || got.Audience != "users" ||
		got.Enabled || got.Position != 0 {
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
	a := mustAnnouncement(t, st, "a", "everyone", false)
	b := mustAnnouncement(t, st, "b", "everyone", false)
	c := mustAnnouncement(t, st, "c", "everyone", false)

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
	mustAnnouncement(t, st, "a", "everyone", false)
	b := mustAnnouncement(t, st, "b", "everyone", false)
	mustAnnouncement(t, st, "c", "everyone", false)
	mustAnnouncement(t, st, "d", "everyone", false)

	if err := st.DeleteAnnouncement(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, want := positions(t, st), []string{"a@0", "c@1", "d@2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order = %v, want %v", got, want)
	}
	// The next create still appends after the renumbered rows.
	mustAnnouncement(t, st, "e", "everyone", false)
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
	mustAnnouncement(t, st, "everyone", "everyone", true)
	mustAnnouncement(t, st, "everyone-off", "everyone", false)
	mustAnnouncement(t, st, "signed-in", "signed_in", true)
	mustAnnouncement(t, st, "admins", "admins", true)
	mustAnnouncement(t, st, "users", "users", true)
	mustAnnouncement(t, st, "users-off", "users", false)

	for name, tc := range map[string]struct {
		audiences []string
		want      []string
	}{
		"signed out": {[]string{"everyone"}, []string{"everyone"}},
		"user":       {[]string{"everyone", "signed_in", "users"}, []string{"everyone", "signed-in", "users"}},
		"admin":      {[]string{"everyone", "signed_in", "admins"}, []string{"everyone", "signed-in", "admins"}},
		"none":       {[]string{}, []string{}},
	} {
		got, err := st.ListVisibleAnnouncements(ctx, tc.audiences)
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
	for name, tc := range map[string]struct{ markdown, color, audience string }{
		"audience":       {"hi", "#2e7d32", "nobody"},
		"upper-case":     {"hi", "#2E7D32", "everyone"},
		"no hash":        {"hi", "2e7d32", "everyone"},
		"short color":    {"hi", "#2e7", "everyone"},
		"named color":    {"hi", "red", "everyone"},
		"blank markdown": {"    ", "#2e7d32", "everyone"},
		"long markdown":  {long, "#2e7d32", "everyone"},
	} {
		if _, err := st.CreateAnnouncement(ctx, tc.markdown, tc.color, tc.audience, false); err == nil {
			t.Errorf("%s: insert succeeded, want a CHECK violation", name)
		}
	}
	if p := positions(t, st); len(p) != 0 {
		t.Fatalf("rejected inserts left rows: %v", p)
	}

	mustAnnouncement(t, st, strings.Repeat("x", 2000), "everyone", false)
	a := mustAnnouncement(t, st, "ok", "everyone", false)
	bad := "#FFFFFF"
	if _, err := st.UpdateAnnouncement(ctx, a.ID, AnnouncementPatch{Color: &bad}); err == nil {
		t.Error("update to an upper-case color succeeded, want a CHECK violation")
	}
}
