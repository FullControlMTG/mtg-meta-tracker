package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/domain"
	"github.com/runyanjake/mtg-meta-tracker/backend/internal/store"
)

func TestSocialLinkHostAllowlist(t *testing.T) {
	for _, tc := range []struct {
		url    string
		reason string // "" when accepted
	}{
		{"https://moxfield.com/users/jake", ""},
		{"https://www.moxfield.com/decks/abc", ""},
		{"https://m.facebook.com/jake", ""},
		{"https://youtu.be/xyz", ""},
		{"https://X.com/jake", ""},
		{"https://archidekt.com:443/decks/1", ""},
		{"https://evilmoxfield.com/", "host_not_allowed"},
		{"https://moxfield.com.evil.io/", "host_not_allowed"},
		{"https://api.moxfield.com/", "host_not_allowed"},
		{"https://www.m.moxfield.com/", "host_not_allowed"},
		{"https://moxfield.com@evil.io/", "host_not_allowed"},
		{"https://example.com/", "host_not_allowed"},
		{"http://moxfield.com/", "not_https"},
		{"javascript:alert(1)", "not_https"},
		{"moxfield.com/users/jake", "not_https"},
		{"https:///nohost", "not_https"},
		{"", "required"},
	} {
		_, fe := validateSocialLinks([]store.SocialLink{{Label: "ok", URL: "https://x.com/a"}, {Label: "L", URL: tc.url}})
		switch {
		case tc.reason == "" && fe != nil:
			t.Errorf("%q: rejected (%s %s), want accepted", tc.url, fe.field, fe.reason)
		case tc.reason != "" && (fe == nil || fe.reason != tc.reason || fe.field != "social_links[1].url"):
			t.Errorf("%q: got %+v, want social_links[1].url %s", tc.url, fe, tc.reason)
		}
	}
}

func TestSocialLinkLabelsAndCount(t *testing.T) {
	link := store.SocialLink{Label: "Moxfield", URL: "https://moxfield.com/u"}
	six := []store.SocialLink{link, link, link, link, link, link}
	if _, fe := validateSocialLinks(six); fe != nil {
		t.Errorf("six links: %+v", fe)
	}
	if _, fe := validateSocialLinks(append(six, link)); fe == nil || fe.field != "social_links" || fe.reason != "too_many" {
		t.Errorf("seven links: %+v", fe)
	}
	for label, reason := range map[string]string{
		"   ":                   "required",
		strings.Repeat("a", 41): "too_long",
		strings.Repeat("é", 40): "",
	} {
		_, fe := validateSocialLinks([]store.SocialLink{{Label: label, URL: link.URL}})
		if (reason == "") != (fe == nil) || (fe != nil && (fe.field != "social_links[0].label" || fe.reason != reason)) {
			t.Errorf("label %q: got %+v, want %q", label, fe, reason)
		}
	}
	out, _ := validateSocialLinks([]store.SocialLink{{Label: " Mox ", URL: " https://moxfield.com/u "}})
	if out[0].Label != "Mox" || out[0].URL != "https://moxfield.com/u" {
		t.Errorf("not trimmed: %+v", out[0])
	}
}

func strp(s string) *string { return &s }

func TestApplyProfileUpdateFieldErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		req   profileUpdate
		field string
		why   string
	}{
		{"empty display name", profileUpdate{DisplayName: strp("  ")}, "display_name", "required"},
		{"long display name", profileUpdate{DisplayName: strp(strings.Repeat("a", 61))}, "display_name", "too_long"},
		{"long bio", profileUpdate{Bio: strp(strings.Repeat("a", 1001))}, "bio", "too_long"},
		{"unknown avatar", profileUpdate{Avatar: strp("nope")}, "avatar", "unknown_avatar"},
		{"untrimmed avatar", profileUpdate{Avatar: strp(" ral")}, "avatar", "unknown_avatar"},
		{"long pronouns", profileUpdate{Pronouns: strp(strings.Repeat("a", 41))}, "pronouns", "too_long"},
		{"long location", profileUpdate{Location: strp(strings.Repeat("a", 81))}, "location", "too_long"},
	} {
		u, p := &domain.User{DisplayName: "old"}, &store.UserProfile{}
		fe := applyProfileUpdate(u, p, tc.req)
		if fe == nil || fe.field != tc.field || fe.reason != tc.why {
			t.Errorf("%s: got %+v, want %s %s", tc.name, fe, tc.field, tc.why)
		}
	}
}

func TestApplyProfileUpdateWritesAndClears(t *testing.T) {
	u := &domain.User{DisplayName: "old", Bio: strp("bio"), Avatar: strp("ral")}
	p := &store.UserProfile{Pronouns: strp("they/them"), Location: strp("Somewhere")}
	// Absent fields stay; "" clears; values are trimmed.
	fe := applyProfileUpdate(u, p, profileUpdate{DisplayName: strp(" New "), Avatar: strp(""), Location: strp("")})
	if fe != nil {
		t.Fatal(fe)
	}
	if u.DisplayName != "New" || u.Bio == nil || *u.Bio != "bio" || u.Avatar != nil {
		t.Errorf("user: %+v", u)
	}
	if p.Pronouns == nil || *p.Pronouns != "they/them" || p.Location != nil {
		t.Errorf("profile: %+v", p)
	}
}

// A known key sets the avatar, and avatar_url is accepted and ignored.
func TestApplyProfileUpdateAvatar(t *testing.T) {
	u, p := &domain.User{DisplayName: "old"}, &store.UserProfile{}
	if fe := applyProfileUpdate(u, p, profileUpdate{Avatar: strp("mana-c")}); fe != nil {
		t.Fatal(fe)
	}
	if u.Avatar == nil || *u.Avatar != "mana-c" {
		t.Errorf("avatar = %v, want mana-c", u.Avatar)
	}
	if fe := applyProfileUpdate(u, p, profileUpdate{AvatarURL: strp("https://x/y.png")}); fe != nil {
		t.Fatal(fe)
	}
	if u.Avatar == nil || *u.Avatar != "mana-c" {
		t.Errorf("avatar_url changed the avatar to %v", u.Avatar)
	}
}

func TestDedupeIDsKeepsFirstPosition(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	got := dedupeIDs([]uuid.UUID{a, b, a, c, b})
	if len(got) != 3 || got[0] != a || got[1] != b || got[2] != c {
		t.Errorf("got %v", got)
	}
}

// A reserved username is refused before anything touches the store.
func TestCreateUserRejectsReservedUsername(t *testing.T) {
	s := routeServer()
	for _, name := range []string{"admin", "Decks", "robots.txt"} {
		body := `{"username":"` + name + `","password":"longenough"}`
		w := httptest.NewRecorder()
		s.handleCreateUser(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		var got struct {
			Code    string            `json:"code"`
			Details map[string]string `json:"details"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != http.StatusUnprocessableEntity || got.Code != "invalid_field" ||
			got.Details["field"] != "username" || got.Details["reason"] != "reserved" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
}
