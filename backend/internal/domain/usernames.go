package domain

import "strings"

// ReservedUsernames are the names a user may not take, because a profile lives at
// /<username> and these are already app routes or static files there (PWS-140 D5).
// Migrations 0003 and 0005 renamed any existing account holding one; a new name
// needs a migration that renames its holder, the way 0005 does for collections.
var ReservedUsernames = []string{
	"admin", "api", "collections", "cube", "cubes", "deck", "decks", "decklists", "inbox",
	"invites", "login", "logout", "settings", "users", "profile", "_next", "static",
	"public", "favicon.ico", "icon.png", "logo.png", "robots.txt",
}

var reservedUsernames = func() map[string]bool {
	m := make(map[string]bool, len(ReservedUsernames))
	for _, n := range ReservedUsernames {
		m[n] = true
	}
	return m
}()

// IsReservedUsername reports whether name is reserved. Usernames are looked up
// case-insensitively, so "Admin" would still shadow /admin.
func IsReservedUsername(name string) bool {
	return reservedUsernames[strings.ToLower(strings.TrimSpace(name))]
}
