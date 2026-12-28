package store

import (
	"context"
	"testing"
)

// 0013 drops avatar_url and leaves every user's preset avatar as it was.
func TestMigrate0013DropAvatarURL(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 12)
	mustExec(t, pool, `INSERT INTO users (username, display_name, avatar)
		VALUES ('picked', 'Picked', 'ral'), ('plain', 'Plain', NULL)`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'users'
		AND column_name = 'avatar_url'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Error("users.avatar_url still exists after 0013")
	}
	// COALESCE so the default avatar (NULL) compares as "".
	for name, want := range map[string]string{"picked": "ral", "plain": ""} {
		var got string
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(avatar, '') FROM users WHERE username = $1`, name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: avatar = %q after 0013, want %q", name, got, want)
		}
	}
}
