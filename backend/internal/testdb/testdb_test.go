package testdb

import (
	"context"
	"testing"
)

// PWS-264: pgcrypto must live in public, not in a test's own schema. There, it is
// dropped with that schema, and parallel packages reinstalling it collide.
func TestPoolInstallsPgcryptoInPublic(t *testing.T) {
	pool := Pool(t)
	ctx := context.Background()

	// What migration 0001 runs; with pgcrypto in public it must be a no-op.
	if _, err := pool.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS "pgcrypto"`); err != nil {
		t.Fatal(err)
	}
	var schema string
	if err := pool.QueryRow(ctx,
		`SELECT extnamespace::regnamespace::text FROM pg_extension WHERE extname = 'pgcrypto'`,
	).Scan(&schema); err != nil {
		t.Fatal(err)
	}
	if schema != "public" {
		t.Errorf("pgcrypto is in schema %q, want public", schema)
	}
}
