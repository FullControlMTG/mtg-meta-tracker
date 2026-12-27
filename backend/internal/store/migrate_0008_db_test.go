package store

import (
	"context"
	"testing"
)

// 0008 adds the per-user view and star tables. Each is one row per (deck, user), and
// a deck's or user's delete takes its rows with it.
func TestMigrate0008DeckEngagement(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 8)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner'), ('fan', 'Fan');
		INSERT INTO decklists (user_id, name, decklist_raw)
			SELECT id, 'deck', '1 Island' FROM users WHERE username = 'owner';
		INSERT INTO decklist_views (decklist_id, user_id)
			SELECT d.id, u.id FROM decklists d, users u WHERE u.username = 'fan';
		INSERT INTO decklist_stars (decklist_id, user_id)
			SELECT d.id, u.id FROM decklists d, users u WHERE u.username = 'fan';`)

	for _, table := range []string{"decklist_views", "decklist_stars"} {
		_, err := pool.Exec(ctx, `INSERT INTO `+table+` (decklist_id, user_id)
			SELECT d.id, u.id FROM decklists d, users u WHERE u.username = 'fan'`)
		if code := pgCode(err); code != "23505" { // unique_violation
			t.Errorf("second %s row: %v (code %q), want unique violation", table, err, code)
		}
	}

	mustExec(t, pool, `DELETE FROM decklists`)
	var n int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM decklist_views)
		+ (SELECT count(*) FROM decklist_stars)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d engagement rows survived their deck's delete", n)
	}
}
