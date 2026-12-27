package store

import (
	"context"
	"testing"
)

// 0009 adds the per-user cube view and star tables. Each is one row per (cube, user),
// and a cube's or user's delete takes its rows with it.
func TestMigrate0009CubeEngagement(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 9)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner'), ('fan', 'Fan'), ('other', 'Other');
		INSERT INTO cubes (owner_id, name)
			SELECT id, 'cube' FROM users WHERE username = 'owner';
		INSERT INTO cube_views (cube_id, user_id)
			SELECT c.id, u.id FROM cubes c, users u WHERE u.username IN ('fan', 'other');
		INSERT INTO cube_stars (cube_id, user_id)
			SELECT c.id, u.id FROM cubes c, users u WHERE u.username IN ('fan', 'other');`)

	for _, table := range []string{"cube_views", "cube_stars"} {
		_, err := pool.Exec(ctx, `INSERT INTO `+table+` (cube_id, user_id)
			SELECT c.id, u.id FROM cubes c, users u WHERE u.username = 'fan'`)
		if code := pgCode(err); code != "23505" { // unique_violation
			t.Errorf("second %s row: %v (code %q), want unique violation", table, err, code)
		}
	}

	count := func() int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM cube_views)
			+ (SELECT count(*) FROM cube_stars)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	mustExec(t, pool, `DELETE FROM users WHERE username = 'other'`)
	if n := count(); n != 2 {
		t.Errorf("after a user's delete %d engagement rows remain, want 2 (fan's)", n)
	}
	mustExec(t, pool, `DELETE FROM cubes`)
	if n := count(); n != 0 {
		t.Errorf("%d engagement rows survived their cube's delete", n)
	}
}
