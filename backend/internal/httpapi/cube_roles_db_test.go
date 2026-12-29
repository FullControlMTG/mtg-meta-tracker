package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// The role endpoint, the transfer endpoint, viewer_role and cube_role, against
// cubeAdminFixture's private cube: "cubeowner" owns it, "cubeadmin" and "admin2" are
// its admins, "member" is a plain member, "outsider" is in no cube and "admin" is a
// site admin in no cube.

func (f *filingFixture) rolePath(target string) string {
	return "/api/cubes/" + f.privCube.ID.String() + "/members/" + f.users[target].String() + "/role"
}

func (f *filingFixture) setRole(viewer, target, role string) *httpResult {
	f.t.Helper()
	w := f.send(viewer, http.MethodPut, f.rolePath(target), `{"role":"`+role+`"}`, nil)
	return &httpResult{w.Code, w.Body.String()}
}

type httpResult struct {
	code int
	body string
}

// errMsg is a writeErr body's message.
func errMsg(t *testing.T, body string) string {
	t.Helper()
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return e.Error
}

func (f *filingFixture) memberRole(user string) string {
	f.t.Helper()
	role, err := f.st.CubeRole(context.Background(), f.privCube.ID, f.users[user])
	if err != nil {
		f.t.Fatal(err)
	}
	return role
}

func (f *filingFixture) notifications(user, kind string) int {
	f.t.Helper()
	return f.count(`SELECT count(*) FROM notifications WHERE user_id=$1 AND kind=$2`, f.users[user], kind)
}

func TestSetCubeMemberRolePromoteOnce(t *testing.T) {
	f := cubeAdminFixture(t)
	for i := 0; i < 2; i++ {
		if r := f.setRole("cubeowner", "member", "admin"); r.code != http.StatusOK {
			t.Fatalf("promote #%d: %d %s", i+1, r.code, r.body)
		}
	}
	if got := f.memberRole("member"); got != domain.CubeRoleAdmin {
		t.Errorf("role %q, want admin", got)
	}
	if n := f.notifications("member", store.NotificationCubeAdminGranted); n != 1 {
		t.Errorf("%d cube_admin_granted notifications, want 1", n)
	}
	var title, link string
	f.pool.QueryRow(context.Background(), `SELECT title, link FROM notifications WHERE user_id=$1`,
		f.users["member"]).Scan(&title, &link)
	if title != "You're now an admin of Private" || link != "/cube/"+f.privCube.ID.String()+"/manage" {
		t.Errorf("notification %q -> %q", title, link)
	}
}

func TestSetCubeMemberRoleResponse(t *testing.T) {
	f := cubeAdminFixture(t)
	var out map[string]string
	if w := f.send("cubeowner", http.MethodPut, f.rolePath("member"), `{"role":"admin"}`, &out); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if out["user_id"] != f.users["member"].String() || out["role"] != "admin" {
		t.Errorf("response %v", out)
	}
}

func TestSetCubeMemberRoleDemoteSendsNothing(t *testing.T) {
	f := cubeAdminFixture(t)
	if r := f.setRole("cubeowner", "admin2", "member"); r.code != http.StatusOK {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if got := f.memberRole("admin2"); got != domain.CubeRoleMember {
		t.Errorf("role %q, want member", got)
	}
	if n := f.count(`SELECT count(*) FROM notifications WHERE user_id=$1`, f.users["admin2"]); n != 0 {
		t.Errorf("%d notifications on demotion, want 0", n)
	}
}

func TestSetCubeMemberRoleGates(t *testing.T) {
	cases := []struct {
		name, viewer, target, role string
		want                       int
		msg                        string
	}{
		{"admin steps down", "cubeadmin", "cubeadmin", "member", 200, ""},
		{"admin demotes another admin", "cubeadmin", "admin2", "member", 403, "only the cube owner may do that"},
		{"admin promotes a member", "cubeadmin", "member", "admin", 403, "only the cube owner may do that"},
		{"admin re-promotes self", "cubeadmin", "cubeadmin", "admin", 403, "only the cube owner may do that"},
		{"member promotes self", "member", "member", "admin", 403, "only the cube owner may do that"},
		{"member steps down", "member", "member", "member", 403, "only the cube owner or an admin may do that"},
		{"non-member", "outsider", "member", "admin", 404, "cube not found"},
		{"site admin promotes", "admin", "member", "admin", 200, ""},
		{"owner target", "cubeowner", "cubeowner", "member", 409, "the owner's role can't be changed; transfer ownership instead"},
		{"site admin on owner", "admin", "cubeowner", "admin", 409, "the owner's role can't be changed; transfer ownership instead"},
		{"non-member target", "cubeowner", "outsider", "admin", 404, "member not found"},
		{"bad role", "cubeowner", "member", "owner", 400, "role must be admin or member"},
		{"empty role", "cubeowner", "member", "", 400, "role must be admin or member"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := cubeAdminFixture(t)
			r := f.setRole(c.viewer, c.target, c.role)
			if r.code != c.want {
				t.Fatalf("%d, want %d: %s", r.code, c.want, r.body)
			}
			if c.msg != "" && errMsg(t, r.body) != c.msg {
				t.Errorf("message %q, want %q", errMsg(t, r.body), c.msg)
			}
		})
	}
}

func TestSetCubeMemberRoleRejectsUnknownFields(t *testing.T) {
	f := cubeAdminFixture(t)
	if w := f.send("cubeowner", http.MethodPut, f.rolePath("member"), `{"role":"admin","x":1}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("%d, want 400", w.Code)
	}
}

func (f *filingFixture) transfer(viewer string, newOwner uuid.UUID, confirm string, out any) *httpResult {
	f.t.Helper()
	body, _ := json.Marshal(map[string]string{"new_owner_id": newOwner.String(), "confirm_name": confirm})
	w := f.send(viewer, http.MethodPost, "/api/cubes/"+f.privCube.ID.String()+"/transfer", string(body), out)
	return &httpResult{w.Code, w.Body.String()}
}

func (f *filingFixture) ownerID() *uuid.UUID {
	f.t.Helper()
	c, err := f.st.GetCube(context.Background(), f.privCube.ID)
	if err != nil {
		f.t.Fatal(err)
	}
	return c.OwnerID
}

type cubeViewJSON struct {
	Cube       domain.Cube `json:"cube"`
	ViewerRole *string     `json:"viewer_role"`
}

func TestTransferCube(t *testing.T) {
	f := cubeAdminFixture(t)
	var view cubeViewJSON
	if r := f.transfer("cubeowner", f.users["cubeadmin"], "  Private ", &view); r.code != http.StatusOK {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if view.Cube.OwnerID == nil || *view.Cube.OwnerID != f.users["cubeadmin"] {
		t.Errorf("owner_id %v, want cubeadmin", view.Cube.OwnerID)
	}
	if view.ViewerRole == nil || *view.ViewerRole != domain.CubeRoleAdmin {
		t.Errorf("viewer_role %v, want admin", view.ViewerRole)
	}
	if got := f.memberRole("cubeowner"); got != domain.CubeRoleAdmin {
		t.Errorf("old owner's role %q, want admin", got)
	}
	if n := f.notifications("cubeadmin", store.NotificationCubeOwnershipReceived); n != 1 {
		t.Errorf("%d cube_ownership_received notifications, want 1", n)
	}
}

// Profiles badge each cube's role, so a role change or transfer must purge them.
// A profile lives at /<username>; /users/<username> only redirects there.
func TestRoleChangesRevalidateProfiles(t *testing.T) {
	f := cubeAdminFixture(t)
	wait := f.revalidations()
	f.api = f.h
	if r := f.setRole("cubeowner", "member", "admin"); r.code != http.StatusOK {
		t.Fatalf("promote: %d %s", r.code, r.body)
	}
	if got := wait("/member"); !contains(got, "/member") {
		t.Errorf("promote revalidated %v, want /member", got)
	}
	if r := f.transfer("cubeowner", f.users["cubeadmin"], "Private", nil); r.code != http.StatusOK {
		t.Fatalf("transfer: %d %s", r.code, r.body)
	}
	if got := wait("/cubeowner", "/cubeadmin"); !contains(got, "/cubeowner") || !contains(got, "/cubeadmin") {
		t.Errorf("transfer revalidated %v, want /cubeowner and /cubeadmin", got)
	}
}

func TestTransferCubeRefusals(t *testing.T) {
	cases := []struct {
		name, viewer, target, confirm string
		want                          int
		msg                           string
	}{
		{"wrong confirm_name", "cubeowner", "cubeadmin", "private", 400, "confirm_name does not match the cube name"},
		{"missing confirm_name", "cubeowner", "cubeadmin", "", 400, "confirm_name does not match the cube name"},
		{"plain member target", "cubeowner", "member", "Private", 409, "the new owner must be an admin of this cube"},
		{"non-member target", "cubeowner", "outsider", "Private", 409, "the new owner must be an admin of this cube"},
		{"owner target", "cubeowner", "cubeowner", "Private", 409, "the new owner must be an admin of this cube"},
		{"admin caller", "cubeadmin", "admin2", "Private", 403, "only the cube owner may do that"},
		{"member caller", "member", "cubeadmin", "Private", 403, "only the cube owner may do that"},
		{"non-member caller", "outsider", "cubeadmin", "Private", 404, "cube not found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := cubeAdminFixture(t)
			r := f.transfer(c.viewer, f.users[c.target], c.confirm, nil)
			if r.code != c.want {
				t.Fatalf("%d, want %d: %s", r.code, c.want, r.body)
			}
			if errMsg(t, r.body) != c.msg {
				t.Errorf("message %q, want %q", errMsg(t, r.body), c.msg)
			}
			if o := f.ownerID(); o == nil || *o != f.users["cubeowner"] {
				t.Errorf("owner changed to %v", o)
			}
			if n := f.count(`SELECT count(*) FROM notifications`); n != 0 {
				t.Errorf("%d notifications, want 0", n)
			}
		})
	}
}

func TestTransferCubeInvalidNewOwner(t *testing.T) {
	f := cubeAdminFixture(t)
	w := f.send("cubeowner", http.MethodPost, "/api/cubes/"+f.privCube.ID.String()+"/transfer",
		`{"new_owner_id":"nope","confirm_name":"Private"}`, nil)
	if w.Code != http.StatusBadRequest || errMsg(t, w.Body.String()) != "invalid new_owner_id" {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestTransferOrphanedCubeBySiteAdmin(t *testing.T) {
	f := cubeAdminFixture(t)
	f.exec(`UPDATE cubes SET owner_id=NULL WHERE id=$1`, f.privCube.ID)
	var view cubeViewJSON
	if r := f.transfer("admin", f.users["cubeadmin"], "Private", &view); r.code != http.StatusOK {
		t.Fatalf("%d %s", r.code, r.body)
	}
	if view.Cube.OwnerID == nil || *view.Cube.OwnerID != f.users["cubeadmin"] {
		t.Errorf("owner_id %v, want cubeadmin", view.Cube.OwnerID)
	}
	if view.ViewerRole != nil {
		t.Errorf("viewer_role %q for a non-member site admin, want absent", *view.ViewerRole)
	}
	var payload map[string]any
	f.pool.QueryRow(context.Background(), `SELECT payload FROM notifications WHERE user_id=$1`,
		f.users["cubeadmin"]).Scan(&payload)
	if v, ok := payload["from_user_id"]; !ok || v != nil {
		t.Errorf("payload %v, want from_user_id null", payload)
	}
}

func TestViewerRole(t *testing.T) {
	f := cubeAdminFixture(t)
	for _, c := range []struct {
		viewer, cube string
		want         string // "" for absent
	}{
		{"cubeowner", "priv", "owner"},
		{"cubeadmin", "priv", "admin"},
		{"member", "priv", "member"},
		{"admin", "priv", ""},
		{"", "pub", ""},
		{"outsider", "pub", ""},
	} {
		cube := f.privCube
		if c.cube == "pub" {
			cube = f.pubCube
		}
		var view map[string]any
		if w := f.send(c.viewer, http.MethodGet, "/api/cubes/"+cube.ID.String(), "", &view); w.Code != http.StatusOK {
			t.Fatalf("%q: %d %s", c.viewer, w.Code, w.Body)
		}
		got, present := view["viewer_role"]
		if c.want == "" && present || c.want != "" && got != c.want {
			t.Errorf("%q on %s: viewer_role %v (present %v), want %q", c.viewer, c.cube, got, present, c.want)
		}
	}
}

func TestListCubeMembersCarriesCubeRole(t *testing.T) {
	f := cubeAdminFixture(t)
	var members []map[string]any
	if w := f.send("member", http.MethodGet, "/api/cubes/"+f.privCube.ID.String()+"/members", "", &members); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	want := map[string]string{"cubeowner": "owner", "cubeadmin": "admin", "admin2": "admin", "member": "member"}
	got := map[string]string{}
	for _, m := range members {
		if _, leaked := m["email"]; leaked {
			t.Errorf("member %v carries email", m["username"])
		}
		got[m["username"].(string)], _ = m["cube_role"].(string)
	}
	for name, role := range want {
		if got[name] != role {
			t.Errorf("%s: cube_role %q, want %q", name, got[name], role)
		}
	}
}
