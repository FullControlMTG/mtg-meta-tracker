package httpapi

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/auth"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

// cubeAdminFixture is filingFixture with two cube admins of the private cube:
// "cubeadmin" (the caller under test) and "admin2" (a target). "member" is a plain
// member; "outsider" is in no cube; "admin" is a site admin in no cube.
func cubeAdminFixture(t *testing.T) *filingFixture {
	t.Helper()
	f := newFilingFixture(t)
	for _, name := range []string{"cubeadmin", "admin2"} {
		f.addUser(name)
		f.exec(`INSERT INTO cube_members (cube_id, user_id, role) VALUES ($1,$2,'admin')`, f.privCube.ID, f.users[name])
	}
	f.exec(`INSERT INTO cube_members (cube_id, user_id, role) VALUES ($1,$2,'admin')`, f.pubCube.ID, f.users["cubeadmin"])
	return f
}

// addUser creates a signed-in plain user, recorded in both name maps.
func (f *filingFixture) addUser(name string) {
	f.t.Helper()
	ctx := context.Background()
	u := &domain.User{Username: name, DisplayName: name, Role: domain.RoleUser}
	if err := f.st.CreateUser(ctx, u); err != nil {
		f.t.Fatal(err)
	}
	raw, hash, err := auth.GenerateToken()
	if err != nil {
		f.t.Fatal(err)
	}
	if err := f.st.CreateSession(ctx, &domain.Session{ID: hash, UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		f.t.Fatal(err)
	}
	f.sessions[name] = raw
	f.users[name] = u.ID
}

// The parent's permission table, one row per action, for each kind of caller. Each
// case runs on a fresh fixture, so a write in one never shapes another.
func TestCubeAdminPermissionTable(t *testing.T) {
	type req struct{ method, path, body string }
	type action struct {
		name string
		req  func(f *filingFixture) req
		// Wanted status per caller: cube owner, cube admin, plain member, non-member,
		// site admin.
		owner, admin, member, outsider, site int
	}
	const (
		ok200, created, accepted, noContent = 200, 201, 202, 204
		forbidden, notFound, conflict       = 403, 404, 409
	)
	cubePath := func(f *filingFixture) string { return "/api/cubes/" + f.privCube.ID.String() }
	combo := func(f *filingFixture) string {
		f.t.Helper()
		id, err := f.st.CreateCombo(context.Background(), f.privCube.ID,
			store.ComboInput{Name: "c", CardIDs: []uuid.UUID{f.bolt, f.brainstm}})
		if err != nil {
			f.t.Fatal(err)
		}
		return "/api/combos/" + id.String()
	}
	comboBody := func(f *filingFixture) string {
		return `{"name":"c","card_ids":["` + f.bolt.String() + `","` + f.brainstm.String() + `"]}`
	}
	actions := []action{
		{"edit details", func(f *filingFixture) req {
			return req{http.MethodPatch, cubePath(f), `{"description":"new"}`}
		}, ok200, ok200, forbidden, notFound, ok200},
		{"pool sync", func(f *filingFixture) req {
			return req{http.MethodPost, cubePath(f) + "/sync", ""}
		}, accepted, accepted, forbidden, notFound, accepted},
		{"sync status", func(f *filingFixture) req {
			return req{http.MethodGet, cubePath(f) + "/sync-status", ""}
		}, ok200, ok200, forbidden, notFound, ok200},
		{"visibility", func(f *filingFixture) req {
			return req{http.MethodPut, cubePath(f) + "/visibility", `{"is_public":false}`}
		}, ok200, ok200, forbidden, notFound, ok200},
		{"create combo", func(f *filingFixture) req {
			return req{http.MethodPost, cubePath(f) + "/combos", comboBody(f)}
		}, created, created, forbidden, notFound, created},
		{"edit combo", func(f *filingFixture) req {
			return req{http.MethodPatch, combo(f), comboBody(f)}
		}, ok200, ok200, forbidden, notFound, ok200},
		{"delete combo", func(f *filingFixture) req {
			return req{http.MethodDelete, combo(f), ""}
		}, noContent, noContent, forbidden, notFound, noContent},
		{"list invites", func(f *filingFixture) req {
			return req{http.MethodGet, cubePath(f) + "/invites", ""}
		}, ok200, ok200, forbidden, notFound, ok200},
		{"send invite", func(f *filingFixture) req {
			return req{http.MethodPost, cubePath(f) + "/invites", `{"username":"outsider"}`}
		}, created, created, forbidden, notFound, created},
		{"remove a plain member", func(f *filingFixture) req {
			return req{http.MethodDelete, cubePath(f) + "/members/" + f.users["member"].String(), ""}
		}, noContent, noContent, forbidden, notFound, noContent},
		{"remove an admin", func(f *filingFixture) req {
			return req{http.MethodDelete, cubePath(f) + "/members/" + f.users["admin2"].String(), ""}
		}, noContent, forbidden, forbidden, notFound, noContent},
		{"remove the owner", func(f *filingFixture) req {
			return req{http.MethodDelete, cubePath(f) + "/members/" + f.users["cubeowner"].String(), ""}
		}, conflict, conflict, forbidden, notFound, conflict},
		{"assign a deck to a member", func(f *filingFixture) req {
			return req{http.MethodPost, "/api/decklists", createBody("x", `1 Brainstorm`,
				`"is_public":false,"collection_ids":["`+f.privCube.ID.String()+`"],"user_id":"`+f.users["admin2"].String()+`"`)}
		}, created, created, forbidden, notFound, created},
		{"delete cube", func(f *filingFixture) req {
			return req{http.MethodDelete, cubePath(f), ""}
		}, noContent, forbidden, forbidden, notFound, noContent},
	}
	for _, a := range actions {
		for _, c := range []struct {
			viewer string
			want   int
		}{
			{"cubeowner", a.owner}, {"cubeadmin", a.admin}, {"member", a.member},
			{"outsider", a.outsider}, {"admin", a.site},
		} {
			// A subtest each, so its schema and pool are released before the next.
			t.Run(a.name+" as "+c.viewer, func(t *testing.T) {
				f := cubeAdminFixture(t)
				r := a.req(f)
				if w := f.send(c.viewer, r.method, r.path, r.body, nil); w.Code != c.want {
					t.Errorf("%d, want %d: %s", w.Code, c.want, w.Body)
				}
			})
		}
	}
}

// A cube admin passes the visibility gate, but going private with impact is still the
// dry run it is for the owner: 409 confirm_required, then 200 on confirm.
func TestCubeAdminVisibilityKeepsConfirmFlow(t *testing.T) {
	f := cubeAdminFixture(t)
	path := cubeVisibilityPath(f.pubCube)
	f.wantErr(f.send("cubeadmin", http.MethodPut, path, visibilityBody(false), nil),
		http.StatusConflict, "confirm_required")
	if !f.cubePublic(f.pubCube.ID) {
		t.Fatal("dry run changed the cube")
	}
	if w := f.send("cubeadmin", http.MethodPut, path, visibilityBody(false, true), nil); w.Code != http.StatusOK {
		t.Fatalf("confirmed: %d %s", w.Code, w.Body)
	}
	if f.cubePublic(f.pubCube.ID) {
		t.Error("cube still public after confirm")
	}
}

// Removing an admin takes the role with the membership: they are no longer anything
// in the cube.
func TestOwnerRemovesAdminDropsRole(t *testing.T) {
	f := cubeAdminFixture(t)
	target := f.users["admin2"]
	if w := f.send("cubeowner", http.MethodDelete,
		"/api/cubes/"+f.privCube.ID.String()+"/members/"+target.String(), "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	role, err := f.st.CubeRole(context.Background(), f.privCube.ID, target)
	if err != nil || role != "" {
		t.Errorf("after removal: role %q err %v, want none", role, err)
	}
}
