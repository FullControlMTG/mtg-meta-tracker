package store

import (
	"context"
	"reflect"
	"testing"
)

// 0007 turns each row's single audience into the groups it reached and puts every
// row on the two views of / it used to show on, then drops audience.
func TestMigrate0007TranslatesAudience(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 6)
	mustExec(t, pool, `
		INSERT INTO announcements (markdown, color, audience, enabled, position, revision) VALUES
			('everyone',  '#000000', 'everyone',  true,  0, 3),
			('signed_in', '#000000', 'signed_in', false, 1, 1),
			('admins',    '#000000', 'admins',    true,  2, 1),
			('users',     '#000000', 'users',     true,  3, 2);`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT markdown, audiences, locations, enabled, position, revision
		FROM announcements`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type row struct {
		audiences, locations []string
		enabled              bool
		position, revision   int
	}
	got := map[string]row{}
	for rows.Next() {
		var md string
		var r row
		if err := rows.Scan(&md, &r.audiences, &r.locations, &r.enabled, &r.position, &r.revision); err != nil {
			t.Fatal(err)
		}
		got[md] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	root := []string{"home", "dashboard"}
	want := map[string]row{
		"everyone":  {[]string{"logged_out", "users", "admins"}, root, true, 0, 3},
		"signed_in": {[]string{"users", "admins"}, root, false, 1, 1},
		"admins":    {[]string{"admins"}, root, true, 2, 1},
		"users":     {[]string{"users"}, root, true, 3, 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after 0007 = %+v, want %+v", got, want)
	}

	var audience int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'announcements'
		  AND column_name = 'audience'`).Scan(&audience); err != nil {
		t.Fatal(err)
	}
	if audience != 0 {
		t.Error("announcements.audience survived 0007")
	}
}

// The defaults only fill existing rows; a new row must name both arrays, so the
// server can never store a banner nobody asked to target.
func TestMigrate0007DropsDefaults(t *testing.T) {
	pool := migrateTo(t, 7)
	_, err := pool.Exec(context.Background(), `INSERT INTO announcements
		(markdown, color, position) VALUES ('hi', '#000000', 0)`)
	if code := pgCode(err); code != "23502" { // not_null_violation
		t.Fatalf("insert without audiences/locations: %v (code %q), want not-null violation", err, code)
	}
}
