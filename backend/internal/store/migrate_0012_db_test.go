package store

import (
	"context"
	"testing"
)

// 0012 adds a nullable avatar with no CHECK on it, clears every custom avatar_url,
// and leaves the avatar_url column in place for the release that still reads it.
func TestMigrate0012AvatarPresets(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 11)
	mustExec(t, pool, `INSERT INTO users (username, display_name, avatar_url)
		VALUES ('owner', 'Owner', 'https://img.example/a.png')`)

	// Stop at 0012: 0013 drops the column this test reads.
	ms, err := loadMigrations(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, pool, ms[:12]); err != nil {
		t.Fatal(err)
	}
	var url, avatar *string
	if err := pool.QueryRow(ctx,
		`SELECT avatar_url, avatar FROM users WHERE username = 'owner'`).Scan(&url, &avatar); err != nil {
		t.Fatal(err)
	}
	if url != nil || avatar != nil {
		t.Errorf("avatar_url = %v, avatar = %v after migrating, want both NULL", url, avatar)
	}
	// The allowlist is Go's alone: any key stores, so a restore never rejects a row.
	mustExec(t, pool, `UPDATE users SET avatar = 'not-a-key'`)
}
