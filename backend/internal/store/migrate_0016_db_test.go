package store

import (
	"context"
	"testing"
)

// 0016 gives every existing member the 'member' role, accepts only member and admin,
// and lets the inbox hold the two new kinds while still refusing unknown ones.
func TestMigrate0016CubeAdmins(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 15)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner'), ('joiner', 'Joiner');
		INSERT INTO cubes (name, owner_id) SELECT 'cube', id FROM users WHERE username='owner';
		INSERT INTO cube_members (cube_id, user_id) SELECT c.id, u.id FROM cubes c, users u;`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM cube_members WHERE role <> 'member'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d existing members aren't 'member' after 0016", n)
	}

	mustExec(t, pool, `UPDATE cube_members SET role='admin'`)
	_, err := pool.Exec(ctx, `UPDATE cube_members SET role='owner'`)
	if code := pgCode(err); code != "23514" {
		t.Errorf("role 'owner': %v (code %q), want check violation", err, code)
	}

	for _, kind := range []string{"pin_removed", "deck_made_private", "system",
		NotificationCubeAdminGranted, NotificationCubeOwnershipReceived} {
		if _, err := pool.Exec(ctx, `INSERT INTO notifications (user_id, kind, title)
			SELECT id, $1, 't' FROM users LIMIT 1`, kind); err != nil {
			t.Errorf("notification kind %q: %v", kind, err)
		}
	}
	_, err = pool.Exec(ctx, `INSERT INTO notifications (user_id, kind, title)
		SELECT id, 'bogus', 't' FROM users LIMIT 1`)
	if code := pgCode(err); code != "23514" {
		t.Errorf("unknown notification kind: %v (code %q), want check violation", err, code)
	}
}
