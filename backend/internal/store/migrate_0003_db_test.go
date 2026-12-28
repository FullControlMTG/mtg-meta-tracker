package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrateTo builds a fresh schema at the first n migrations.
func migrateTo(t *testing.T, n int) *pgxpool.Pool {
	t.Helper()
	pool := testPool(t)
	migrateUpTo(t, pool, n)
	return pool
}

// migrateUpTo applies whichever of the first n migrations pool hasn't run yet.
func migrateUpTo(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	ms, err := loadMigrations(migrationFiles, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), pool, ms[:n]); err != nil {
		t.Fatalf("migrate to %d: %v", n, err)
	}
}

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func pgCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

// Everything that predates 0003 was made on a members-only site and must stay
// private; anything made afterwards is public unless its creator says otherwise.
func TestMigrate0003PrivacyDefaults(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 2)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner');
		INSERT INTO cubes (name, owner_id) SELECT 'old', id FROM users;
		INSERT INTO decklists (user_id, name, decklist_raw) SELECT id, 'Old', '' FROM users;`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	mustExec(t, pool, `
		INSERT INTO cubes (name) VALUES ('new');
		INSERT INTO decklists (user_id, name, decklist_raw) SELECT id, 'New', '' FROM users;`)

	for _, q := range []string{
		`SELECT name, is_public FROM cubes ORDER BY name`,
		`SELECT name, is_public FROM decklists ORDER BY name`,
	} {
		rows, err := pool.Query(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for rows.Next() {
			var name string
			var public bool
			if err := rows.Scan(&name, &public); err != nil {
				t.Fatal(err)
			}
			got[name] = public
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		want := map[string]bool{"old": false, "new": true, "Old": false, "New": true}
		for name, public := range got {
			if public != want[name] {
				t.Errorf("%s: is_public = %v, want %v", q, public, want[name])
			}
		}
		if len(got) != 2 {
			t.Errorf("%s: %d rows, want 2", q, len(got))
		}
	}
}

// The backfill takes whichever of the cube's own timestamps, its tagged decks and
// its combos is newest. Each cube below has a different winner; the untagged deck
// is newest of all and must count for none of them.
func TestMigrate0003BackfillsCubeUpdatedAt(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 2)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name) VALUES ('owner', 'Owner');
		INSERT INTO cubes (name, created_at, last_synced_at) VALUES
			('created', '2026-01-01Z', NULL),
			('synced',  '2026-01-01Z', '2026-02-01Z'),
			('decked',  '2026-01-01Z', '2026-02-01Z'),
			('comboed', '2026-01-01Z', '2026-02-01Z');
		INSERT INTO decklists (user_id, name, decklist_raw, tags, updated_at)
			SELECT u.id, 'in ' || c.name, '', ARRAY[c.deck_tag], '2026-03-01Z'
			  FROM users u, cubes c WHERE c.name IN ('decked', 'comboed');
		INSERT INTO decklists (user_id, name, decklist_raw, updated_at)
			SELECT id, 'untagged', '', '2026-12-01Z' FROM users;
		INSERT INTO combos (cube_id, name, updated_at)
			SELECT id, 'combo', '2026-04-01Z' FROM cubes WHERE name = 'comboed';`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"created": "2026-01-01", "synced": "2026-02-01",
		"decked": "2026-03-01", "comboed": "2026-04-01",
	}
	for name, day := range want {
		var got time.Time
		if err := pool.QueryRow(ctx, `SELECT updated_at FROM cubes WHERE name = $1`, name).
			Scan(&got); err != nil {
			t.Fatal(err)
		}
		if w, _ := time.Parse(time.DateOnly, day); !got.Equal(w) {
			t.Errorf("cube %s: updated_at = %v, want %v", name, got.UTC(), w)
		}
	}
}

// triggerFixture is a migrated database with two cubes, a combo with a card in x,
// a member of x, and a deck filed under x.
type triggerFixture struct {
	pool          *pgxpool.Pool
	x, y          string // cube ids
	combo, deck   string
	owner, member string // user ids
	card, card2   string // scryfall ids
}

func newTriggerFixture(t *testing.T) *triggerFixture {
	t.Helper()
	ctx := context.Background()
	f := &triggerFixture{pool: testStore(t).pool}
	q := func(sql string, dst *string) {
		t.Helper()
		if err := f.pool.QueryRow(ctx, sql).Scan(dst); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	q(`INSERT INTO users (username, display_name) VALUES ('owner', 'Owner') RETURNING id`, &f.owner)
	q(`INSERT INTO users (username, display_name) VALUES ('member', 'Member') RETURNING id`, &f.member)
	q(`INSERT INTO cubes (name) VALUES ('x') RETURNING id`, &f.x)
	q(`INSERT INTO cubes (name) VALUES ('y') RETURNING id`, &f.y)
	q(`INSERT INTO cards (scryfall_id, name) VALUES (gen_random_uuid(), 'Card A') RETURNING scryfall_id`, &f.card)
	q(`INSERT INTO cards (scryfall_id, name) VALUES (gen_random_uuid(), 'Card B') RETURNING scryfall_id`, &f.card2)
	q(`INSERT INTO combos (cube_id, name) SELECT id, 'combo' FROM cubes WHERE name = 'x' RETURNING id`, &f.combo)
	mustExec(t, f.pool, `INSERT INTO combo_cards (combo_id, card_id) VALUES ($1, $2)`, f.combo, f.card)
	mustExec(t, f.pool, `INSERT INTO cube_members (cube_id, user_id) VALUES ($1, $2)`, f.x, f.owner)
	q(`INSERT INTO decklists (user_id, name, decklist_raw, tags)
		SELECT u.id, 'Burn', '', ARRAY[c.deck_tag] FROM users u, cubes c
		 WHERE u.username = 'owner' AND c.name = 'x' RETURNING id`, &f.deck)
	return f
}

var staleTime = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// stale pushes both cubes' updated_at into the past, so a bump is visible.
func (f *triggerFixture) stale(t *testing.T) {
	t.Helper()
	mustExec(t, f.pool, `UPDATE cubes SET updated_at = $1`, staleTime)
}

// bumped reports which cubes moved off staleTime.
func (f *triggerFixture) bumped(t *testing.T) (x, y bool) {
	t.Helper()
	var tx, ty time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT
		(SELECT updated_at FROM cubes WHERE id = $1), (SELECT updated_at FROM cubes WHERE id = $2)`,
		f.x, f.y).Scan(&tx, &ty); err != nil {
		t.Fatal(err)
	}
	return tx.After(staleTime), ty.After(staleTime)
}

func TestCubeUpdatedAtTriggers(t *testing.T) {
	cases := []struct {
		name         string
		sql          func(f *triggerFixture) (string, []any)
		wantX, wantY bool
	}{
		{"cube field edit", func(f *triggerFixture) (string, []any) {
			return `UPDATE cubes SET description = 'new' WHERE id = $1`, []any{f.x}
		}, true, false},
		{"cube featured cards (0010)", func(f *triggerFixture) (string, []any) {
			return `UPDATE cubes SET featured_card_ids = ARRAY[$2::uuid] WHERE id = $1`, []any{f.x, f.card}
		}, true, false},
		{"cube featured cards unchanged (0010)", func(f *triggerFixture) (string, []any) {
			return `UPDATE cubes SET featured_card_ids = '{}' WHERE id = $1`, []any{f.x}
		}, false, false},
		{"cube content_hash only", func(f *triggerFixture) (string, []any) {
			return `UPDATE cubes SET content_hash = 'abc' WHERE id = $1`, []any{f.x}
		}, false, false},
		{"combo insert", func(f *triggerFixture) (string, []any) {
			return `INSERT INTO combos (cube_id, name) VALUES ($1, 'other')`, []any{f.x}
		}, true, false},
		{"combo update", func(f *triggerFixture) (string, []any) {
			return `UPDATE combos SET description = 'd' WHERE id = $1`, []any{f.combo}
		}, true, false},
		{"combo moved between cubes", func(f *triggerFixture) (string, []any) {
			return `UPDATE combos SET cube_id = $2 WHERE id = $1`, []any{f.combo, f.y}
		}, true, true},
		{"combo delete", func(f *triggerFixture) (string, []any) {
			return `DELETE FROM combos WHERE id = $1`, []any{f.combo}
		}, true, false},
		{"combo_cards insert", func(f *triggerFixture) (string, []any) {
			return `INSERT INTO combo_cards (combo_id, card_id) VALUES ($1, $2)`, []any{f.combo, f.card2}
		}, true, false},
		{"combo_cards update", func(f *triggerFixture) (string, []any) {
			return `UPDATE combo_cards SET position = 3 WHERE combo_id = $1`, []any{f.combo}
		}, true, false},
		{"combo_cards delete", func(f *triggerFixture) (string, []any) {
			return `DELETE FROM combo_cards WHERE combo_id = $1`, []any{f.combo}
		}, true, false},
		{"member add", func(f *triggerFixture) (string, []any) {
			return `INSERT INTO cube_members (cube_id, user_id) VALUES ($1, $2)`, []any{f.x, f.member}
		}, true, false},
		{"member remove", func(f *triggerFixture) (string, []any) {
			return `DELETE FROM cube_members WHERE cube_id = $1 AND user_id = $2`, []any{f.x, f.owner}
		}, true, false},
		{"tagged deck insert", func(f *triggerFixture) (string, []any) {
			return `INSERT INTO decklists (user_id, name, decklist_raw, tags)
				SELECT $1, 'Other', '', ARRAY[deck_tag] FROM cubes WHERE id = $2`, []any{f.owner, f.y}
		}, false, true},
		{"untagged deck insert", func(f *triggerFixture) (string, []any) {
			return `INSERT INTO decklists (user_id, name, decklist_raw) VALUES ($1, 'Other', '')`,
				[]any{f.owner}
		}, false, false},
		{"tagged deck delete", func(f *triggerFixture) (string, []any) {
			return `DELETE FROM decklists WHERE id = $1`, []any{f.deck}
		}, true, false},
		{"tagged deck edit sets updated_at", func(f *triggerFixture) (string, []any) {
			return `UPDATE decklists SET name = 'Burn 2', updated_at = now() WHERE id = $1`, []any{f.deck}
		}, true, false},
		{"deck moved between cubes", func(f *triggerFixture) (string, []any) {
			return `UPDATE decklists SET tags = ARRAY[(SELECT deck_tag FROM cubes WHERE id = $2)]
				WHERE id = $1`, []any{f.deck, f.y}
		}, true, true},
		{"deck removed from its cube", func(f *triggerFixture) (string, []any) {
			return `UPDATE decklists SET tags = '{}' WHERE id = $1`, []any{f.deck}
		}, true, false},
		{"analytics color recompute", func(f *triggerFixture) (string, []any) {
			return `UPDATE decklists SET color_identity = 5, splash_colors = 2 WHERE id = $1`, []any{f.deck}
		}, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newTriggerFixture(t)
			f.stale(t)
			sql, args := c.sql(f)
			mustExec(t, f.pool, sql, args...)
			if x, y := f.bumped(t); x != c.wantX || y != c.wantY {
				t.Errorf("bumped x=%v y=%v, want x=%v y=%v", x, y, c.wantX, c.wantY)
			}
		})
	}
}

func TestProfilePinConstraints(t *testing.T) {
	ctx := context.Background()
	f := newTriggerFixture(t)
	var deck2 string
	if err := f.pool.QueryRow(ctx, `INSERT INTO decklists (user_id, name, decklist_raw)
		VALUES ($1, 'Second', '') RETURNING id`, f.owner).Scan(&deck2); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, sql string
		args      []any
	}{
		{"deck position 15", `INSERT INTO profile_pinned_decks VALUES ($1, $2, 15)`, []any{f.owner, f.deck}},
		{"deck position -1", `INSERT INTO profile_pinned_decks VALUES ($1, $2, -1)`, []any{f.owner, f.deck}},
		{"cube position 3", `INSERT INTO profile_pinned_cubes VALUES ($1, $2, 3)`, []any{f.owner, f.x}},
	} {
		if _, err := f.pool.Exec(ctx, c.sql, c.args...); pgCode(err) != "23514" {
			t.Errorf("%s: err = %v, want check_violation", c.name, err)
		}
	}

	mustExec(t, f.pool, `INSERT INTO profile_pinned_decks VALUES ($1, $2, 0), ($1, $3, 14)`,
		f.owner, f.deck, deck2)
	mustExec(t, f.pool, `INSERT INTO profile_pinned_cubes VALUES ($1, $2, 0), ($1, $3, 2)`,
		f.owner, f.x, f.y)

	// Two pins in one slot fail, even though the check waits for commit.
	if _, err := f.pool.Exec(ctx, `UPDATE profile_pinned_decks SET position = 0 WHERE decklist_id = $1`,
		deck2); pgCode(err) != "23505" {
		t.Errorf("duplicate deck position: err = %v, want unique_violation", err)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE profile_pinned_cubes SET position = 0 WHERE cube_id = $1`,
		f.y); pgCode(err) != "23505" {
		t.Errorf("duplicate cube position: err = %v, want unique_violation", err)
	}

	// A reorder swaps slots one row at a time; the deferred check lets the
	// transaction pass through the moment two pins share a slot.
	err := pgx.BeginFunc(ctx, f.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE profile_pinned_decks SET position = 14 WHERE decklist_id = $1`,
			f.deck); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE profile_pinned_decks SET position = 0 WHERE decklist_id = $1`, deck2)
		return err
	})
	if err != nil {
		t.Fatalf("swap deck pins: %v", err)
	}
	var order []string
	rows, _ := f.pool.Query(ctx, `SELECT decklist_id::text FROM profile_pinned_decks ORDER BY position`)
	if order, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(order, []string{deck2, f.deck}) {
		t.Errorf("pin order after swap = %v, want [%s %s]", order, deck2, f.deck)
	}
}

func TestNotificationsAndProfilesConstraints(t *testing.T) {
	ctx := context.Background()
	f := newTriggerFixture(t)
	if _, err := f.pool.Exec(ctx, `INSERT INTO notifications (user_id, kind, title)
		VALUES ($1, 'nope', 't')`, f.owner); pgCode(err) != "23514" {
		t.Errorf("unknown notification kind: err = %v, want check_violation", err)
	}
	mustExec(t, f.pool, `INSERT INTO notifications (user_id, kind, title) VALUES ($1, 'pin_removed', 't')`,
		f.owner)
	if _, err := f.pool.Exec(ctx, `INSERT INTO user_profiles (user_id, social_links)
		VALUES ($1, '{}')`, f.owner); pgCode(err) != "23514" {
		t.Errorf("non-array social_links: err = %v, want check_violation", err)
	}
	mustExec(t, f.pool, `INSERT INTO user_profiles (user_id) VALUES ($1)`, f.owner)
}

// A user named after a route is renamed to <username>-user, or the next free
// -user-N. Both the reserved match and the "taken" check ignore case, as logins do.
func TestMigrate0003RenamesReservedUsernames(t *testing.T) {
	ctx := context.Background()
	pool := migrateTo(t, 2)
	mustExec(t, pool, `
		INSERT INTO users (username, display_name, created_at) VALUES
			('admin-user',    'taken',  '2026-01-01Z'),
			('admin',         'lower',  '2026-01-02Z'),
			('Admin',         'title',  '2026-01-03Z'),
			('login',         'login',  '2026-01-04Z'),
			('alice',         'alice',  '2026-01-05Z'),
			('administrator', 'prefix', '2026-01-06Z');`)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	rows, err := pool.Query(ctx, `SELECT display_name, username FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for rows.Next() {
		var display, username string
		if err := rows.Scan(&display, &username); err != nil {
			t.Fatal(err)
		}
		got[display] = username
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"taken":  "admin-user",
		"lower":  "admin-user-2",
		"title":  "Admin-user-3",
		"login":  "login-user",
		"alice":  "alice",
		"prefix": "administrator",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("usernames after 0003 = %v, want %v", got, want)
	}
}
