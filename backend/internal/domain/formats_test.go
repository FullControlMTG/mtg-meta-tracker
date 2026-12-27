package domain

import "testing"

func TestValidFormat(t *testing.T) {
	for _, f := range Formats {
		if !ValidFormat(f) {
			t.Errorf("ValidFormat(%q) = false for a listed format", f)
		}
	}
	// Matching is exact; normalising is the caller's job. Cube is not a format.
	for _, f := range []string{"", "cube", "foo", "Modern", " modern"} {
		if ValidFormat(f) {
			t.Errorf("ValidFormat(%q) = true, want false", f)
		}
	}
	if !ValidFormat(FormatLimited) {
		t.Error("the default format is not on the list")
	}
}

func TestNormalizeFormat(t *testing.T) {
	if got := NormalizeFormat(" Modern \t"); got != "modern" {
		t.Errorf("NormalizeFormat = %q, want modern", got)
	}
}

func TestFormatError(t *testing.T) {
	want := "format must be one of: standard, pioneer, modern, legacy, vintage, pauper, " +
		"commander, brawl, historic, timeless, oathbreaker, limited, other"
	if got := FormatError(); got != want {
		t.Errorf("FormatError() = %q, want %q", got, want)
	}
}
