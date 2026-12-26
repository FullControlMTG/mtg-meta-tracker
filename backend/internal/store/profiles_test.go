package store

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// laterReserved are the names reserved after 0003, each with the migration that
// renamed its holder. Shipped SQL can't be edited, so 0003's array stays as it is.
var laterReserved = map[string]string{
	"collections": "0005_reserve_collections_username.sql",
}

// Migrations renamed existing accounts holding a reserved name, and
// domain.ReservedUsernames refuses new ones; the two must agree, or a name could
// be renamed away and then handed straight back out (or the reverse).
func TestReservedUsernamesMatchMigration(t *testing.T) {
	sql, err := migrationFiles.ReadFile("migrations/0003_profiles_privacy.sql")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`reserved text\[\] := ARRAY\[([^\]]*)\]`).FindSubmatch(sql)
	if block == nil {
		t.Fatal("reserved list not found in migration 0003")
	}
	var fromSQL []string
	for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllSubmatch(block[1], -1) {
		fromSQL = append(fromSQL, string(m[1]))
	}
	for name, file := range laterReserved {
		later, err := migrationFiles.ReadFile("migrations/" + file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(later), "lower(username) = '"+name+"'") {
			t.Errorf("%s does not rename a user named %s", file, name)
		}
		fromSQL = append(fromSQL, name)
	}
	goList := slices.Clone(domain.ReservedUsernames)
	slices.Sort(fromSQL)
	slices.Sort(goList)
	if !slices.Equal(fromSQL, goList) {
		t.Errorf("migration %v\n     go %v", fromSQL, goList)
	}
}
