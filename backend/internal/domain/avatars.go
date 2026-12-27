package domain

// AvatarKeys are the preset avatars a user may pick (PWS-216), in display order:
// planeswalkers, kindred, mana. The frontend registry (frontend/lib/avatars.ts)
// mirrors this list. A NULL avatar is the default, which is not a key.
var AvatarKeys = []string{
	"ral", "liliana", "nissa", "teferi", "ajani",
	"merfolk", "zombie", "goblin", "elf", "cat", "dog", "eldrazi",
	"mana-w", "mana-u", "mana-b", "mana-r", "mana-g", "mana-c",
}

// ValidAvatar reports whether k is one of AvatarKeys.
func ValidAvatar(k string) bool {
	for _, key := range AvatarKeys {
		if key == k {
			return true
		}
	}
	return false
}
