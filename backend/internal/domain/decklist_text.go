package domain

import (
	"strings"
	"unicode/utf8"
)

// Limits on a deck's free-text fields, in Unicode code points of the trimmed raw
// markdown source (syntax counts). Mirrored as DECK_DESCRIPTION_MAX_LEN and
// DECK_PRIMER_MAX_LEN in frontend/lib/deckText.ts; change both together. The
// primer's limit is also a DB CHECK (migration 0015); the description's is the
// app's alone, so a longer value stored before it existed still reads back.
const (
	DeckDescriptionMaxLen = 256
	DeckPrimerMaxLen      = 5000
)

// NormalizeDeckText trims s, and maps a blank value to nil so it is stored as NULL
// and omitted from JSON rather than kept as an empty string.
func NormalizeDeckText(s string) *string {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil
	}
	return &t
}

// DeckTextLen is the length the limits above are measured in: code points, not
// bytes, so a description of 256 emoji fits.
func DeckTextLen(s string) int {
	return utf8.RuneCountInString(s)
}
