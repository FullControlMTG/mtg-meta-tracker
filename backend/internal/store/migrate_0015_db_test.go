package store

import (
	"context"
	"strings"
	"testing"
)

// 0015 adds decklists.primer, capped at 5000 code points by a CHECK, and the
// decklist_card_refs table, whose rows go with their deck.
func TestMigrate0015DeckPrimerCardRefs(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 14)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner');
		INSERT INTO decklists (user_id, name, description, decklist_raw)
			SELECT id, 'deck', 'old description', '1 Island' FROM users;`)

	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var primer *string
	var desc string
	if err := pool.QueryRow(ctx, `SELECT primer, description FROM decklists`).Scan(&primer, &desc); err != nil {
		t.Fatal(err)
	}
	if primer != nil || desc != "old description" {
		t.Errorf("existing deck after 0015: primer %v, description %q", primer, desc)
	}

	// Code points, not bytes: 5000 emoji fit, 5001 characters and "" don't.
	if _, err := pool.Exec(ctx, `UPDATE decklists SET primer=$1`, strings.Repeat("🐉", 5000)); err != nil {
		t.Errorf("5000-character primer: %v", err)
	}
	for _, bad := range []string{strings.Repeat("p", 5001), ""} {
		_, err := pool.Exec(ctx, `UPDATE decklists SET primer=$1`, bad)
		if code := pgCode(err); code != "23514" { // check_violation
			t.Errorf("primer of %d chars: %v (code %q), want check violation", len(bad), err, code)
		}
	}

	mustExec(t, pool, `
		INSERT INTO cards (scryfall_id, oracle_id, name) VALUES
			('00000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000002', 'Island');
		INSERT INTO decklist_card_refs (decklist_id, ref_key, card_id)
			SELECT id, 'island', '00000000-0000-0000-0000-000000000001' FROM decklists;`)
	_, err := pool.Exec(ctx, `INSERT INTO decklist_card_refs (decklist_id, ref_key, card_id)
		SELECT id, 'island', '00000000-0000-0000-0000-000000000001' FROM decklists`)
	if code := pgCode(err); code != "23505" { // unique_violation
		t.Errorf("duplicate ref_key: %v (code %q), want unique violation", err, code)
	}
	mustExec(t, pool, `DELETE FROM decklists`)
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM decklist_card_refs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d card refs survived their deck's delete", n)
	}
}
