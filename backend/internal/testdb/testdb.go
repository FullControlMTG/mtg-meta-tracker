// Package testdb gives DB-backed tests an isolated Postgres to run against. It
// imports nothing from this module, so any package's tests can use it.
package testdb

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool connects to TEST_DATABASE_URL and isolates the test in a throwaway, empty
// Postgres schema, so it can share a database with dev data without touching it.
// Unset, the test skips: `make test` stays runnable with no database.
func Pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	name := fmt.Sprintf("test_%d", time.Now().UnixNano())

	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if err := installExtensions(ctx, admin); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), "DROP SCHEMA "+name+" CASCADE")
		admin.Close()
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = name + ",public"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// extensionsLock is the advisory lock key serializing installExtensions.
const extensionsLock = 7461001

// installExtensions puts the extensions the migrations create into public, once
// per database. Left to migration 0001, `CREATE EXTENSION IF NOT EXISTS pgcrypto`
// installs into the first schema on the search path, the test's own, so each
// test's DROP SCHEMA ... CASCADE drops it and the next test installs it again.
// `go test ./...` runs packages in parallel against one database, and two of those
// installs racing fail with a duplicate key on pg_extension_name_index. Installed
// in public, the migration's IF NOT EXISTS is a no-op. The advisory lock keeps
// concurrent packages from racing on this first install, too.
func installExtensions(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", extensionsLock); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", extensionsLock)
	_, err = conn.Exec(ctx, "CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public")
	return err
}
