package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// roleFixture is a cube owned by owner, with admin and plain as members and
// outsider as a non-member.
type roleFixture struct {
	st                            *Store
	cube                          *domain.Cube
	owner, admin, plain, outsider *domain.User
}

func newRoleFixture(t *testing.T) roleFixture {
	t.Helper()
	ctx := context.Background()
	st := testStore(t)
	f := roleFixture{st: st,
		owner:    mustUser(t, st, "owner", domain.RoleUser),
		admin:    mustUser(t, st, "cubeadmin", domain.RoleUser),
		plain:    mustUser(t, st, "plain", domain.RoleUser),
		outsider: mustUser(t, st, "outsider", domain.RoleUser),
	}
	f.cube = &domain.Cube{Name: "Vintage", OwnerID: &f.owner.ID}
	if err := st.CreateCube(ctx, f.cube); err != nil {
		t.Fatal(err)
	}
	mustExec(t, st.pool, `INSERT INTO cube_members (cube_id, user_id, role)
		VALUES ($1,$2,'admin'), ($1,$3,'member')`, f.cube.ID, f.admin.ID, f.plain.ID)
	return f
}

func (f roleFixture) role(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	r, err := f.st.CubeRole(context.Background(), f.cube.ID, userID)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCubeRole(t *testing.T) {
	f := newRoleFixture(t)
	ctx := context.Background()
	for _, c := range []struct {
		user      *domain.User
		role      string
		cubeAdmin bool
	}{
		{f.owner, domain.CubeRoleOwner, true},
		{f.admin, domain.CubeRoleAdmin, true},
		{f.plain, domain.CubeRoleMember, false},
		{f.outsider, "", false},
	} {
		if got := f.role(t, c.user.ID); got != c.role {
			t.Errorf("CubeRole(%s) = %q, want %q", c.user.Username, got, c.role)
		}
		ok, err := f.st.IsCubeAdmin(ctx, f.cube.ID, c.user.ID)
		if err != nil || ok != c.cubeAdmin {
			t.Errorf("IsCubeAdmin(%s) = %v, %v; want %v", c.user.Username, ok, err, c.cubeAdmin)
		}
	}
	if r, err := f.st.CubeRole(ctx, uuid.New(), f.owner.ID); err != nil || r != "" {
		t.Errorf("CubeRole on unknown cube = %q, %v; want \"\", nil", r, err)
	}

	members, err := f.st.ListCubeMembers(ctx, f.cube.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, m := range members {
		got[m.Username] = m.Role
	}
	want := map[string]string{"owner": "owner", "cubeadmin": "admin", "plain": "member"}
	if len(got) != len(want) {
		t.Fatalf("ListCubeMembers roles = %v, want %v", got, want)
	}
	for u, r := range want {
		if got[u] != r {
			t.Errorf("ListCubeMembers role of %s = %q, want %q", u, got[u], r)
		}
	}

	ucs, err := f.st.ListUserCubes(ctx, f.admin.ID, &f.admin.ID, false, 0)
	if err != nil || len(ucs) != 1 || ucs[0].Role != domain.CubeRoleAdmin {
		t.Errorf("ListUserCubes(admin) = %+v, %v; want one cube with role admin", ucs, err)
	}
}

func TestSetCubeMemberRole(t *testing.T) {
	f := newRoleFixture(t)
	ctx := context.Background()

	changed, err := f.st.SetCubeMemberRole(ctx, f.cube.ID, f.plain.ID, domain.CubeRoleAdmin)
	if err != nil || !changed {
		t.Fatalf("promote plain = %v, %v; want changed", changed, err)
	}
	if r := f.role(t, f.plain.ID); r != domain.CubeRoleAdmin {
		t.Errorf("after promote, role = %q", r)
	}
	changed, err = f.st.SetCubeMemberRole(ctx, f.cube.ID, f.plain.ID, domain.CubeRoleAdmin)
	if err != nil || changed {
		t.Errorf("re-promote = %v, %v; want unchanged, nil", changed, err)
	}
	changed, err = f.st.SetCubeMemberRole(ctx, f.cube.ID, f.admin.ID, domain.CubeRoleMember)
	if err != nil || !changed || f.role(t, f.admin.ID) != domain.CubeRoleMember {
		t.Errorf("demote admin = %v, %v; want changed to member", changed, err)
	}

	if _, err := f.st.SetCubeMemberRole(ctx, f.cube.ID, f.outsider.ID, domain.CubeRoleAdmin); !errors.Is(err, ErrNotFound) {
		t.Errorf("non-member: %v, want ErrNotFound", err)
	}
	if _, err := f.st.SetCubeMemberRole(ctx, uuid.New(), f.plain.ID, domain.CubeRoleAdmin); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown cube: %v, want ErrNotFound", err)
	}
	if _, err := f.st.SetCubeMemberRole(ctx, f.cube.ID, f.owner.ID, domain.CubeRoleAdmin); !errors.Is(err, ErrConflict) {
		t.Errorf("owner: %v, want ErrConflict", err)
	}
	if f.role(t, f.owner.ID) != domain.CubeRoleOwner {
		t.Error("owner's role changed")
	}
}

func ownershipNotifications(t *testing.T, st *Store, userID uuid.UUID) []Notification {
	t.Helper()
	ns, err := st.ListNotifications(context.Background(), userID, 50)
	if err != nil {
		t.Fatal(err)
	}
	var out []Notification
	for _, n := range ns {
		if n.Kind == NotificationCubeOwnershipReceived {
			out = append(out, n)
		}
	}
	return out
}

func TestTransferCubeOwnership(t *testing.T) {
	f := newRoleFixture(t)
	ctx := context.Background()

	old, err := f.st.TransferCubeOwnership(ctx, f.cube.ID, f.admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if old == nil || *old != f.owner.ID {
		t.Errorf("oldOwnerID = %v, want %v", old, f.owner.ID)
	}
	c, err := f.st.GetCube(ctx, f.cube.ID)
	if err != nil || c.OwnerID == nil || *c.OwnerID != f.admin.ID {
		t.Fatalf("owner_id after transfer = %v, %v", c, err)
	}
	if r := f.role(t, f.owner.ID); r != domain.CubeRoleAdmin {
		t.Errorf("old owner's role = %q, want admin", r)
	}
	if r := f.role(t, f.admin.ID); r != domain.CubeRoleOwner {
		t.Errorf("new owner's role = %q, want owner", r)
	}
	var rowRole string
	if err := f.st.pool.QueryRow(ctx, `SELECT role FROM cube_members WHERE cube_id=$1 AND user_id=$2`,
		f.cube.ID, f.admin.ID).Scan(&rowRole); err != nil || rowRole != domain.CubeRoleMember {
		t.Errorf("new owner's member row role = %q, %v; want member", rowRole, err)
	}

	ns := ownershipNotifications(t, f.st, f.admin.ID)
	if len(ns) != 1 {
		t.Fatalf("new owner has %d ownership notifications, want 1", len(ns))
	}
	n := ns[0]
	if n.Title != "You're now the owner of Vintage" || n.Link == nil ||
		*n.Link != "/cube/"+f.cube.ID.String()+"/manage" {
		t.Errorf("notification = %q, link %v", n.Title, n.Link)
	}
	var p struct {
		CubeID     uuid.UUID  `json:"cube_id"`
		FromUserID *uuid.UUID `json:"from_user_id"`
	}
	if err := json.Unmarshal(n.Payload, &p); err != nil || p.CubeID != f.cube.ID ||
		p.FromUserID == nil || *p.FromUserID != f.owner.ID {
		t.Errorf("payload = %s (%v)", n.Payload, err)
	}
	if got := ownershipNotifications(t, f.st, f.owner.ID); len(got) != 0 {
		t.Errorf("old owner got %d ownership notifications", len(got))
	}
}

// A refused transfer changes nothing: the owner, every role and the inbox stay put.
func TestTransferCubeOwnershipRefusals(t *testing.T) {
	f := newRoleFixture(t)
	ctx := context.Background()
	for _, target := range []*domain.User{f.plain, f.outsider, f.owner} {
		if _, err := f.st.TransferCubeOwnership(ctx, f.cube.ID, target.ID); !errors.Is(err, ErrConflict) {
			t.Errorf("transfer to %s: %v, want ErrConflict", target.Username, err)
		}
	}
	for u, want := range map[*domain.User]string{
		f.owner: domain.CubeRoleOwner, f.admin: domain.CubeRoleAdmin,
		f.plain: domain.CubeRoleMember, f.outsider: "",
	} {
		if r := f.role(t, u.ID); r != want {
			t.Errorf("%s's role after refusals = %q, want %q", u.Username, r, want)
		}
		if ns := ownershipNotifications(t, f.st, u.ID); len(ns) != 0 {
			t.Errorf("%s got an ownership notification from a refused transfer", u.Username)
		}
	}
	if _, err := f.st.TransferCubeOwnership(ctx, uuid.New(), f.admin.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown cube: %v, want ErrNotFound", err)
	}
}

// An orphaned cube (its owner's account deleted) has nobody to demote.
func TestTransferOrphanedCube(t *testing.T) {
	f := newRoleFixture(t)
	ctx := context.Background()
	if err := f.st.DeleteUser(ctx, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	old, err := f.st.TransferCubeOwnership(ctx, f.cube.ID, f.admin.ID)
	if err != nil || old != nil {
		t.Fatalf("transfer orphaned cube = %v, %v; want nil, nil", old, err)
	}
	if r := f.role(t, f.admin.ID); r != domain.CubeRoleOwner {
		t.Errorf("new owner's role = %q, want owner", r)
	}
	ns := ownershipNotifications(t, f.st, f.admin.ID)
	if len(ns) != 1 {
		t.Fatalf("%d ownership notifications, want 1", len(ns))
	}
	var p map[string]any
	if err := json.Unmarshal(ns[0].Payload, &p); err != nil {
		t.Fatal(err)
	}
	if v, ok := p["from_user_id"]; !ok || v != nil {
		t.Errorf("from_user_id = %v (present %v), want null", v, ok)
	}
}
