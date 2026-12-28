package store

import (
	"context"
	"testing"
)

// 0014 renames the eldrazi avatar to emrakul and leaves every other user as it was.
func TestMigrate0014AvatarEldraziToEmrakul(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 13)
	mustExec(t, pool, `INSERT INTO users (username, display_name, avatar)
		VALUES ('eldrazi', 'Eldrazi', 'eldrazi'), ('picked', 'Picked', 'ral'),
		('plain', 'Plain', NULL)`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// COALESCE so the default avatar (NULL) compares as "".
	for name, want := range map[string]string{"eldrazi": "emrakul", "picked": "ral", "plain": ""} {
		var got string
		if err := pool.QueryRow(ctx,
			`SELECT COALESCE(avatar, '') FROM users WHERE username = $1`, name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: avatar = %q after 0014, want %q", name, got, want)
		}
	}
}
