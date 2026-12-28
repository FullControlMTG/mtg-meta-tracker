package domain

import "slices"

// AvatarKeys are the preset avatars a user may pick (PWS-216, PWS-227, PWS-235), in
// display order: planeswalkers, legends, kindred, mana. The frontend registry
// (frontend/lib/avatars.ts) mirrors this list. A NULL avatar is the default, which
// is not a key.
var AvatarKeys = []string{
	"ral", "liliana", "nissa", "teferi", "ajani",
	"nezahal", "emrakul", "ulamog", "kozilek", "zhulodok", "gitrog", "serra-angel",
	"solemn-simulacrum", "elesh-norn", "jin-gitaxias", "sheoldred", "urabrask", "vorinclex",
	"admiral-brass",
	"merfolk", "zombie", "goblin", "elf", "cat", "dog", "robot",
	"mana-w", "mana-u", "mana-b", "mana-r", "mana-g", "mana-c",
}

// ValidAvatar reports whether k is one of AvatarKeys.
func ValidAvatar(k string) bool {
	return slices.Contains(AvatarKeys, k)
}
