package store

import (
	"context"
	"reflect"
	"testing"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// 0011 rewrites cube and missing formats to limited, leaves any other value as it
// was, and makes limited the default of a now-required column.
func TestMigrate0011DeckFormatLimited(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 10)
	mustExec(t, pool, `
		WITH u AS (INSERT INTO users (username, display_name) VALUES ('owner', 'Owner') RETURNING id)
		INSERT INTO decklists (user_id, name, decklist_raw, format)
		SELECT id, n, 'Bolt', f FROM u,
			(VALUES ('cube', 'cube'), ('none', NULL), ('modern', 'modern'), ('weird', 'weird')) AS v(n, f)`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `INSERT INTO decklists (user_id, name, decklist_raw)
		SELECT id, 'new', 'Bolt' FROM users`)

	rows, err := pool.Query(ctx, `SELECT name, format FROM decklists`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var name, format string
		if err := rows.Scan(&name, &format); err != nil {
			t.Fatal(err)
		}
		got[name] = format
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"cube": "limited", "none": "limited", "modern": "modern", "weird": "weird", "new": "limited",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("formats after 0011 = %v, want %v", got, want)
	}

	_, err = pool.Exec(ctx, `UPDATE decklists SET format = NULL`)
	if code := pgCode(err); code != "23502" { // not_null_violation
		t.Errorf("NULL format: %v (code %q), want not-null violation", err, code)
	}
	_, err = pool.Exec(ctx, `UPDATE decklists SET format = 'Modern'`)
	if code := pgCode(err); code != "23514" { // check_violation: decklists_format_check stays
		t.Errorf("upper-case format: %v (code %q), want check violation", err, code)
	}
}

// A deck saved without a format takes the column default instead of writing NULL.
func TestCreateDecklistDefaultsFormat(t *testing.T) {
	st := testStore(t)
	owner := mustUser(t, st, "owner", domain.RoleUser)
	d := &domain.Decklist{UserID: owner.ID, Name: "Burn", DecklistRaw: "Bolt", Status: domain.StatusActive}
	if err := st.CreateDecklist(context.Background(), d, nil, nil); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetDecklist(context.Background(), d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format == nil || *got.Format != "limited" {
		t.Errorf("format = %v, want limited", got.Format)
	}
}
