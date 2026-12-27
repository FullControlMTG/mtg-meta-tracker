package httpapi

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// The announcement endpoints through the real router and database. They reuse the
// read fixture for its "admin" and plain-user ("outsider") sessions.

func (f *readFixture) createAnnouncement(body string) store.Announcement {
	f.t.Helper()
	w := f.send("admin", http.MethodPost, "/api/admin/announcements", body)
	if w.Code != http.StatusCreated {
		f.t.Fatalf("create %s: %d %s", body, w.Code, w.Body)
	}
	return decode[store.Announcement](f.t, w)
}

// target is the JSON for a banner aimed at everyone on both views of /, the old
// default, for tests that don't care about targeting.
const target = `"audiences":["logged_out","users","admins"],"locations":["home","dashboard"]`

func visibleIDs(t *testing.T, f *readFixture, viewer, locations string) []uuid.UUID {
	t.Helper()
	w := f.get(viewer, "/api/announcements?locations="+locations)
	if w.Code != http.StatusOK {
		t.Fatalf("visible as %q: %d %s", viewer, w.Code, w.Body)
	}
	ids := []uuid.UUID{}
	for _, a := range decode[[]visibleAnnouncement](t, w) {
		ids = append(ids, a.ID)
	}
	return ids
}

func TestAnnouncementsEmptyIsArray(t *testing.T) {
	f := newReadFixture(t)
	for _, viewer := range []string{"", "outsider", "admin"} {
		if w := f.get(viewer, "/api/announcements?locations=home,dashboard"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
			t.Errorf("visible as %q: %d %s", viewer, w.Code, w.Body)
		}
	}
	if w := f.get("admin", "/api/admin/announcements"); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("admin list: %d %s", w.Code, w.Body)
	}
}

func TestAnnouncementCreateDefaultsAndNormalizes(t *testing.T) {
	f := newReadFixture(t)
	a := f.createAnnouncement(`{"markdown":"  **Hi** ","color":"#AABBCC",` +
		`"audiences":["admins","users","admins"],"locations":["settings","login"]}`)
	if a.Enabled || a.Color != "#aabbcc" || a.Markdown != "**Hi**" || a.Position != 0 || a.Revision != 1 ||
		!reflect.DeepEqual(a.Audiences, []string{"users", "admins"}) ||
		!reflect.DeepEqual(a.Locations, []string{"login", "settings"}) {
		t.Errorf("created %+v", a)
	}
	b := f.createAnnouncement(`{"markdown":"b","color":"#000000",` + target + `,"enabled":true}`)
	if !b.Enabled || b.Position != 1 {
		t.Errorf("second %+v", b)
	}
}

func TestAnnouncementVisibilityByAudience(t *testing.T) {
	f := newReadFixture(t)
	ids := map[string]uuid.UUID{}
	for name, aud := range map[string]string{
		"everyone":  `"logged_out","users","admins"`,
		"signed_in": `"users","admins"`,
		"admins":    `"admins"`,
		"users":     `"users"`,
	} {
		ids[name] = f.createAnnouncement(`{"markdown":"` + name + `","color":"#112233",` +
			`"audiences":[` + aud + `],"locations":["home","dashboard"],"enabled":true}`).ID
	}
	// Order is creation order, which ranging over a map scrambles; pin it.
	order := []uuid.UUID{ids["everyone"], ids["signed_in"], ids["admins"], ids["users"]}
	if w := f.send("admin", http.MethodPut, "/api/admin/announcements/order", idsBody(order...)); w.Code != http.StatusOK {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	// A disabled banner is shown to nobody.
	f.createAnnouncement(`{"markdown":"off","color":"#112233",` + target + `}`)

	for viewer, want := range map[string][]uuid.UUID{
		"":         {ids["everyone"]},
		"outsider": {ids["everyone"], ids["signed_in"], ids["users"]},
		"admin":    {ids["everyone"], ids["signed_in"], ids["admins"]},
	} {
		if got := visibleIDs(t, f, viewer, "home,dashboard"); !reflect.DeepEqual(got, want) {
			t.Errorf("as %q: %v, want %v", viewer, got, want)
		}
	}
	// The public shape leaves out the targeting and the admin fields.
	body := f.get("", "/api/announcements?locations=home").Body.String()
	for _, key := range []string{"audiences", "locations", "enabled", "position"} {
		if strings.Contains(body, `"`+key+`"`) {
			t.Errorf("public read exposes %s: %s", key, body)
		}
	}
	if w := f.get("admin", "/api/admin/announcements"); len(decode[[]store.Announcement](t, w)) != 5 {
		t.Errorf("admin list should include the disabled banner: %s", w.Body)
	}
}

func TestAnnouncementVisibilityByLocation(t *testing.T) {
	f := newReadFixture(t)
	both := f.createAnnouncement(`{"markdown":"both","color":"#112233","audiences":["users"],` +
		`"locations":["deck_pages","cube_pages"],"enabled":true}`).ID
	cube := f.createAnnouncement(`{"markdown":"cube","color":"#112233","audiences":["users"],` +
		`"locations":["cube_pages"],"enabled":true}`).ID
	f.createAnnouncement(`{"markdown":"cube-off","color":"#112233","audiences":["users"],` +
		`"locations":["cube_pages"]}`)
	f.createAnnouncement(`{"markdown":"cube-admins","color":"#112233","audiences":["admins"],` +
		`"locations":["cube_pages"],"enabled":true}`)

	for locations, want := range map[string][]uuid.UUID{
		// A banner on both of a page's locations comes back once.
		"cube_pages,deck_pages": {both, cube},
		"deck_pages":            {both},
		"cube_pages,cube_pages": {both, cube},
	} {
		if got := visibleIDs(t, f, "outsider", locations); !reflect.DeepEqual(got, want) {
			t.Errorf("at %s: %v, want %v", locations, got, want)
		}
	}
	if w := f.get("outsider", "/api/announcements?locations=settings"); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("no match: %d %s, want []", w.Code, w.Body)
	}

	for _, q := range []string{"", "?locations=", "?locations=admin", "?locations=home,", "?locations=Home"} {
		w := f.get("outsider", "/api/announcements"+q)
		c := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || c.Code != "invalid_field" || c.Details["field"] != "locations" {
			t.Errorf("GET %q: %d %s, want 422 locations", q, w.Code, w.Body)
		}
	}
}

func TestAnnouncementPatch(t *testing.T) {
	f := newReadFixture(t)
	a := f.createAnnouncement(`{"markdown":"a","color":"#112233",` + target + `}`)
	path := "/api/admin/announcements/" + a.ID.String()

	patch := func(body string) store.Announcement {
		t.Helper()
		w := f.send("admin", http.MethodPatch, path, body)
		if w.Code != http.StatusOK {
			t.Fatalf("patch %s: %d %s", body, w.Code, w.Body)
		}
		return decode[store.Announcement](t, w)
	}
	if got := patch(`{}`); got.Revision != 1 || got.Markdown != "a" {
		t.Errorf("empty patch: %+v", got)
	}
	if got := patch(`{"enabled":true}`); !got.Enabled || got.Revision != 1 {
		t.Errorf("toggle: %+v", got)
	}
	if got := patch(`{"color":"#FFFFFF"}`); got.Color != "#ffffff" || got.Revision != 2 {
		t.Errorf("color edit: %+v", got)
	}
	if got := patch(`{"locations":["home","dashboard","inbox"]}`); got.Revision != 3 {
		t.Errorf("locations edit: %+v", got)
	}
	if got := patch(`{"audiences":["admins","users"]}`); got.Revision != 4 ||
		!reflect.DeepEqual(got.Audiences, []string{"users", "admins"}) {
		t.Errorf("audiences edit: %+v", got)
	}
	// The same sets, re-sent in another order and with a repeat, are not an edit.
	if got := patch(`{"audiences":["admins","users","admins"],"locations":["inbox","dashboard","home"]}`); got.Revision != 4 {
		t.Errorf("reordered sets: %+v", got)
	}
	if got := patch(`{"enabled":false}`); got.Enabled || got.Revision != 4 {
		t.Errorf("toggle off: %+v", got)
	}

	for body, field := range map[string]string{
		`{"markdown":"   "}`: "markdown",
		`{"markdown":"` + strings.Repeat("x", 2001) + `"}`: "markdown",
		`{"color":"#12345"}`:             "color",
		`{"audiences":[]}`:               "audiences",
		`{"audiences":["everyone"]}`:     "audiences",
		`{"locations":[]}`:               "locations",
		`{"locations":["home","admin"]}`: "locations",
	} {
		w := f.send("admin", http.MethodPatch, path, body)
		c := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || c.Code != "invalid_field" || c.Details["field"] != field {
			t.Errorf("patch %.40s: %d %s, want 422 %s", body, w.Code, w.Body, field)
		}
	}
	if w := f.send("admin", http.MethodPatch, path, `{"markdown":`); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body: %d", w.Code)
	}
	if w := f.send("admin", http.MethodPatch, path, `{"nope":1}`); w.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d", w.Code)
	}
	for _, id := range []string{uuid.NewString(), "not-a-uuid"} {
		if w := f.send("admin", http.MethodPatch, "/api/admin/announcements/"+id, `{}`); w.Code != http.StatusNotFound {
			t.Errorf("patch %s: %d", id, w.Code)
		}
		if w := f.send("admin", http.MethodDelete, "/api/admin/announcements/"+id, ""); w.Code != http.StatusNotFound {
			t.Errorf("delete %s: %d", id, w.Code)
		}
	}
}

func TestAnnouncementCreateValidation(t *testing.T) {
	f := newReadFixture(t)
	aud := `"audiences":["users"]`
	loc := `"locations":["home"]`
	for body, field := range map[string]string{
		`{"color":"#000000",` + target + `}`:                                        "markdown",
		`{"markdown":"","color":"#000000",` + target + `}`:                          "markdown",
		`{"markdown":"a",` + target + `}`:                                           "color",
		`{"markdown":"a","color":"black",` + target + `}`:                           "color",
		`{"markdown":"a","color":"#000000",` + loc + `}`:                            "audiences",
		`{"markdown":"a","color":"#000000","audiences":[],` + loc + `}`:             "audiences",
		`{"markdown":"a","color":"#000000","audiences":["moderators"],` + loc + `}`: "audiences",
		`{"markdown":"a","color":"#000000",` + aud + `}`:                            "locations",
		`{"markdown":"a","color":"#000000",` + aud + `,"locations":[]}`:             "locations",
		`{"markdown":"a","color":"#000000",` + aud + `,"locations":["admin"]}`:      "locations",
	} {
		w := f.send("admin", http.MethodPost, "/api/admin/announcements", body)
		c := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || c.Code != "invalid_field" || c.Details["field"] != field {
			t.Errorf("create %s: %d %s, want 422 %s", body, w.Code, w.Body, field)
		}
	}
	if w := f.send("admin", http.MethodPost, "/api/admin/announcements", `[`); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body: %d", w.Code)
	}
}

func TestAnnouncementReorderAndDelete(t *testing.T) {
	f := newReadFixture(t)
	a := f.createAnnouncement(`{"markdown":"a","color":"#000000",` + target + `}`)
	b := f.createAnnouncement(`{"markdown":"b","color":"#000000",` + target + `}`)
	c := f.createAnnouncement(`{"markdown":"c","color":"#000000",` + target + `}`)
	ids := idsBody

	w := f.send("admin", http.MethodPut, "/api/admin/announcements/order", ids(c.ID, a.ID, b.ID))
	if w.Code != http.StatusOK {
		t.Fatalf("reorder: %d %s", w.Code, w.Body)
	}
	got := decode[[]store.Announcement](t, w)
	if len(got) != 3 || got[0].ID != c.ID || got[1].ID != a.ID || got[2].ID != b.ID || got[2].Position != 2 {
		t.Errorf("new order: %+v", got)
	}

	for name, body := range map[string]string{
		"missing":   ids(c.ID, a.ID),
		"extra":     ids(c.ID, a.ID, b.ID, uuid.New()),
		"duplicate": ids(c.ID, a.ID, a.ID),
		"unknown":   ids(c.ID, a.ID, uuid.New()),
		"malformed": `{"ids":["` + c.ID.String() + `","` + a.ID.String() + `","x"]}`,
		"absent":    `{}`,
	} {
		w := f.send("admin", http.MethodPut, "/api/admin/announcements/order", body)
		cb := decode[codedBody](t, w)
		if w.Code != http.StatusUnprocessableEntity || cb.Code != "invalid_field" || cb.Details["field"] != "ids" {
			t.Errorf("reorder %s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := f.send("admin", http.MethodPut, "/api/admin/announcements/order", `{"ids":`); w.Code != http.StatusBadRequest {
		t.Errorf("malformed body: %d", w.Code)
	}

	if w := f.send("admin", http.MethodDelete, "/api/admin/announcements/"+a.ID.String(), ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	left := decode[[]store.Announcement](t, f.get("admin", "/api/admin/announcements"))
	if len(left) != 2 || left[0].ID != c.ID || left[1].ID != b.ID || left[1].Position != 1 {
		t.Errorf("after delete: %+v", left)
	}
}

// idsBody is a reorder request for xs.
func idsBody(xs ...uuid.UUID) string {
	s := make([]string, len(xs))
	for i, x := range xs {
		s[i] = `"` + x.String() + `"`
	}
	return `{"ids":[` + strings.Join(s, ",") + `]}`
}

// The same refusals as the tier test, through real sessions.
func TestAnnouncementAdminRoutesRefuseUsers(t *testing.T) {
	f := newReadFixture(t)
	id := uuid.NewString()
	for _, r := range []struct{ method, path string }{
		{http.MethodGet, "/api/admin/announcements"},
		{http.MethodPost, "/api/admin/announcements"},
		{http.MethodPut, "/api/admin/announcements/order"},
		{http.MethodPatch, "/api/admin/announcements/" + id},
		{http.MethodDelete, "/api/admin/announcements/" + id},
	} {
		if w := f.send("outsider", r.method, r.path, `{}`); w.Code != http.StatusForbidden {
			t.Errorf("%s %s as user: %d", r.method, r.path, w.Code)
		}
		if w := f.send("", r.method, r.path, `{}`); w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s signed out: %d", r.method, r.path, w.Code)
		}
	}
}
