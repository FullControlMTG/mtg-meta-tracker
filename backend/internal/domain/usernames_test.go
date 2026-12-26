package domain

import "testing"

func TestIsReservedUsername(t *testing.T) {
	for _, n := range []string{"admin", "Admin", "DECKS", " inbox ", "_next", "robots.txt"} {
		if !IsReservedUsername(n) {
			t.Errorf("%q should be reserved", n)
		}
	}
	for _, n := range []string{"", "jake", "admin2", "decks-user", "deckss"} {
		if IsReservedUsername(n) {
			t.Errorf("%q should not be reserved", n)
		}
	}
}
