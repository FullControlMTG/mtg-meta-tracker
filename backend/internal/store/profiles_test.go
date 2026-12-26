package store

import (
	"regexp"
	"slices"
	"testing"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
)

// Migration 0003 renamed existing accounts holding a reserved name, and
// domain.ReservedUsernames refuses new ones; the two lists must agree, or a name
// could be renamed away and then handed straight back out (or the reverse).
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
	goList := slices.Clone(domain.ReservedUsernames)
	slices.Sort(fromSQL)
	slices.Sort(goList)
	if !slices.Equal(fromSQL, goList) {
		t.Errorf("migration %v\n     go %v", fromSQL, goList)
	}
}
