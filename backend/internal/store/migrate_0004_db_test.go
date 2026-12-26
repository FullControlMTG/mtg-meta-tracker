package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// userRows snapshots every user as id -> "username updated_at", so a test can
// tell that a migration left the table exactly as it found it.
func userRows(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT id::text, username || ' ' || updated_at::text FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var id, row string
		if err := rows.Scan(&id, &row); err != nil {
			t.Fatal(err)
		}
		got[id] = row
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

// A reserved administrator would make the renamed account unreachable at its own
// profile URL, and a later 0003-style sweep would rename it again.
func TestAdministratorIsNotReserved(t *testing.T) {
	if domain.IsReservedUsername("administrator") {
		t.Fatal("administrator is in domain.ReservedUsernames; migration 0004 renames the admin to it")
	}
}

// The admin's admin-user account becomes administrator and is otherwise the same
// account: id, password and sessions carry over.
func TestMigrate0004RenamesAdminUser(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 3)
	var id, hash string
	if err := pool.QueryRow(ctx, `INSERT INTO users
		(username, display_name, role, password_hash, updated_at)
		VALUES ('admin-user', 'Admin', 'admin', 'argon2id$hash', '2026-01-01Z')
		RETURNING id, password_hash`).Scan(&id, &hash); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO sessions (id, user_id, expires_at)
		VALUES ('tok', $1, now() + interval '1 day')`, id)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	var username, display, gotHash, session string
	var bumped bool
	if err := pool.QueryRow(ctx, `SELECT u.username, u.display_name, u.password_hash,
		u.updated_at > '2026-01-01Z', s.id
		FROM users u JOIN sessions s ON s.user_id = u.id WHERE u.id = $1`, id).
		Scan(&username, &display, &gotHash, &bumped, &session); err != nil {
		t.Fatal(err)
	}
	if username != "administrator" || display != "Admin" || gotHash != hash || session != "tok" {
		t.Errorf("after 0004: username=%q display=%q hash=%q session=%q", username, display, gotHash, session)
	}
	if !bumped {
		t.Error("updated_at not bumped")
	}
}

// Every case where 0004 must leave the users table exactly as it found it, and
// still succeed so the server starts.
func TestMigrate0004LeavesOtherwise(t *testing.T) {
	cases := []struct {
		name  string
		users string
	}{
		{"no admin-user", `('alice', 'alice', 'user'), ('root', 'root', 'admin')`},
		{"administrator taken", `('admin-user', 'admin', 'admin'), ('Administrator', 'other', 'user')`},
		{"admin-user not an admin", `('admin-user', 'admin', 'user')`},
		{"two admin-users", `('admin-user', 'admin', 'admin'), ('Admin-User', 'other', 'admin')`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := migrateTo(t, 3)
			mustExec(t, pool, `INSERT INTO users (username, display_name, role) VALUES `+c.users)
			before := userRows(t, pool)
			if err := Migrate(context.Background(), pool); err != nil {
				t.Fatalf("migrate: %v", err)
			}
			if after := userRows(t, pool); !reflect.DeepEqual(after, before) {
				t.Errorf("users changed: %v, want %v", after, before)
			}
		})
	}
}
