package domain

import "strings"

// Formats is the fixed list of game formats a deck may be tagged with, in the
// order the deck form offers them. The list is ours, not the user's: there are no
// free-text formats. Cube is deliberately absent — a cube deck is "limited" or the
// constructed format its pool imitates, whichever its owner prefers.
//
// frontend/lib/formats.ts mirrors this list by hand (with display labels); change
// both together. The database does not check it, so a value stored before the list
// existed can still be read back.
var Formats = []string{
	"standard",
	"pioneer",
	"modern",
	"legacy",
	"vintage",
	"pauper",
	"commander",
	"brawl",
	"historic",
	"timeless",
	"oathbreaker",
	FormatLimited,
	"other",
}

// FormatLimited is the format a deck gets when none is given.
const FormatLimited = "limited"

// ValidFormat reports whether s is on the list. It matches exactly: callers
// normalise input (see NormalizeFormat) before asking.
func ValidFormat(s string) bool {
	for _, f := range Formats {
		if s == f {
			return true
		}
	}
	return false
}

// NormalizeFormat is what the API does to a submitted format before checking it.
func NormalizeFormat(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// FormatError is the message for a format that is not on the list.
func FormatError() string {
	return "format must be one of: " + strings.Join(Formats, ", ")
}
