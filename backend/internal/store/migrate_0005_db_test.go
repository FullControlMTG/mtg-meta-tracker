package store

import (
	"context"
	"reflect"
	"testing"
)

// A user named collections is shadowed by /collections/new, so 0005 renames them
// by 0003's scheme: collections-user, or the next free -user-N. Both the match and
// the "taken" check ignore case, as logins do, and only renamed rows are bumped.
func TestMigrate0005RenamesCollections(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 4)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name, created_at, updated_at) VALUES
			('collections-user', 'taken',  '2026-01-01Z', '2026-01-01Z'),
			('collections',      'lower',  '2026-01-02Z', '2026-01-01Z'),
			('Collections',      'title',  '2026-01-03Z', '2026-01-01Z'),
			('collection',       'prefix', '2026-01-04Z', '2026-01-01Z');`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx,
		`SELECT display_name, username, updated_at > '2026-01-01Z' FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	bumped := map[string]bool{}
	for rows.Next() {
		var display, username string
		var b bool
		if err := rows.Scan(&display, &username, &b); err != nil {
			t.Fatal(err)
		}
		got[display] = username
		bumped[display] = b
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"taken":  "collections-user",
		"lower":  "collections-user-2",
		"title":  "Collections-user-3",
		"prefix": "collection",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("usernames after 0005 = %v, want %v", got, want)
	}
	wantBumped := map[string]bool{"taken": false, "lower": true, "title": true, "prefix": false}
	if !reflect.DeepEqual(bumped, wantBumped) {
		t.Errorf("updated_at bumped = %v, want %v", bumped, wantBumped)
	}
}

// Without a collections user 0005 must leave the users table as it found it, and
// still succeed so the server starts.
func TestMigrate0005LeavesOtherwise(t *testing.T) {
	cases := []struct {
		name  string
		users string
	}{
		{"empty", ""},
		{"no collections", `('alice', 'alice', 'user'), ('collections-user', 'cu', 'user')`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pool := migrateTo(t, 4)
			if c.users != "" {
				mustExec(t, pool, `INSERT INTO users (username, display_name, role) VALUES `+c.users)
			}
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
