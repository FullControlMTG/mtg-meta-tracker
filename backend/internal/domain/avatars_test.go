package domain

import "testing"

func TestValidAvatar(t *testing.T) {
	if len(AvatarKeys) != 32 {
		t.Errorf("%d avatar keys, want 32", len(AvatarKeys))
	}
	for _, k := range AvatarKeys {
		if !ValidAvatar(k) {
			t.Errorf("ValidAvatar(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"emrakul", "robot", "solemn-simulacrum", "vorinclex", "zhulodok", "admiral-brass"} {
		if !ValidAvatar(k) {
			t.Errorf("ValidAvatar(%q) = false, want true", k)
		}
	}
	// eldrazi was retired by PWS-227; 0014 moved its users to emrakul.
	for _, k := range []string{"eldrazi", "", "default", "Ral", " ral", "mana-x", "https://x/y.png"} {
		if ValidAvatar(k) {
			t.Errorf("ValidAvatar(%q) = true, want false", k)
		}
	}
}

// Public carries the key when one is set and omits it for the default avatar.
func TestPublicAvatar(t *testing.T) {
	if _, ok := (User{}).Public()["avatar"]; ok {
		t.Error("default avatar: Public has an avatar key")
	}
	k := "ral"
	if got := (User{Avatar: &k}).Public()["avatar"]; got != "ral" {
		t.Errorf("Public avatar = %v, want ral", got)
	}
	if _, ok := (User{Avatar: &k}).Public()["avatar_url"]; ok {
		t.Error("Public still has avatar_url")
	}
}
