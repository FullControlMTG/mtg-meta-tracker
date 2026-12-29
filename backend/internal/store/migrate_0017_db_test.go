package store

import (
	"context"
	"testing"
	"time"
)

// 0017 makes played_at optional: nullable, no default, and every existing value kept.
func TestMigrate0017PlayedAtOptional(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 16)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner');
		INSERT INTO decklists (user_id, name, decklist_raw, played_at)
			SELECT id, 'Old', '', DATE '2026-07-24' FROM users;`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var nullable string
	var def *string
	if err := pool.QueryRow(ctx, `SELECT is_nullable, column_default FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name='decklists' AND column_name='played_at'`).
		Scan(&nullable, &def); err != nil {
		t.Fatal(err)
	}
	if nullable != "YES" {
		t.Errorf("played_at is_nullable = %q, want YES", nullable)
	}
	if def != nil {
		t.Errorf("played_at default = %q, want none", *def)
	}

	var got time.Time
	if err := pool.QueryRow(ctx, `SELECT played_at FROM decklists WHERE name='Old'`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 7, 24, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("existing played_at = %v, want %v", got, want)
	}

	mustExec(t, pool, `INSERT INTO decklists (user_id, name, decklist_raw) SELECT id, 'New', '' FROM users`)
	var newPlayed *time.Time
	if err := pool.QueryRow(ctx, `SELECT played_at FROM decklists WHERE name='New'`).Scan(&newPlayed); err != nil {
		t.Fatal(err)
	}
	if newPlayed != nil {
		t.Errorf("new deck played_at = %v, want NULL", *newPlayed)
	}
}
