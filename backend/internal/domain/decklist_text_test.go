package domain

import (
	"strings"
	"testing"
)

func TestNormalizeDeckText(t *testing.T) {
	for _, in := range []string{"", "  ", "\n\t "} {
		if got := NormalizeDeckText(in); got != nil {
			t.Errorf("NormalizeDeckText(%q) = %q, want nil", in, *got)
		}
	}
	got := NormalizeDeckText("  **aggro** deck\n")
	if got == nil || *got != "**aggro** deck" {
		t.Errorf("NormalizeDeckText trimmed = %v, want %q", got, "**aggro** deck")
	}
}

func TestDeckTextLenCountsCodePoints(t *testing.T) {
	s := strings.Repeat("🐉", DeckDescriptionMaxLen)
	if n := DeckTextLen(s); n != DeckDescriptionMaxLen {
		t.Errorf("DeckTextLen(256 emoji) = %d, want %d", n, DeckDescriptionMaxLen)
	}
}
