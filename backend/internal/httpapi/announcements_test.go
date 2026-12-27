package httpapi

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
)

func TestGroupFor(t *testing.T) {
	for name, tc := range map[string]struct {
		caller appctx.Caller
		want   string
	}{
		"signed out": {appctx.PublicCaller, "logged_out"},
		"user": {appctx.Caller{Kind: appctx.Authenticated, UserID: uuid.New(), Role: appctx.RoleUser},
			"users"},
		"admin": {appctx.Caller{Kind: appctx.Authenticated, UserID: uuid.New(), Role: appctx.RoleAdmin},
			"admins"},
	} {
		if got := groupFor(tc.caller); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestValidateAnnouncement(t *testing.T) {
	for name, tc := range map[string]struct {
		in    announcementInput
		field string // "" when accepted
	}{
		"empty patch":           {announcementInput{}, ""},
		"enabled only":          {announcementInput{Enabled: ptr(true)}, ""},
		"markdown":              {announcementInput{Markdown: ptr("**hi**")}, ""},
		"markdown at the limit": {announcementInput{Markdown: ptr(strings.Repeat("é", 2000))}, ""},
		"markdown over":         {announcementInput{Markdown: ptr(strings.Repeat("a", 2001))}, "markdown"},
		"markdown blank":        {announcementInput{Markdown: ptr(" \n\t ")}, "markdown"},
		"markdown empty":        {announcementInput{Markdown: ptr("")}, "markdown"},
		"color upper":           {announcementInput{Color: ptr("#AABBCC")}, ""},
		"color short":           {announcementInput{Color: ptr("#abc")}, "color"},
		"color no hash":         {announcementInput{Color: ptr("aabbcc")}, "color"},
		"color not hex":         {announcementInput{Color: ptr("#gggggg")}, "color"},
		"color named":           {announcementInput{Color: ptr("red")}, "color"},
		"color trailing":        {announcementInput{Color: ptr("#aabbcc\n")}, "color"},
		"audiences":             {announcementInput{Audiences: ptr([]string{"users", "admins"})}, ""},
		"audiences empty":       {announcementInput{Audiences: ptr([]string{})}, "audiences"},
		"audiences unknown":     {announcementInput{Audiences: ptr([]string{"users", "everyone"})}, "audiences"},
		"audiences case":        {announcementInput{Audiences: ptr([]string{"Admins"})}, "audiences"},
		"locations":             {announcementInput{Locations: ptr([]string{"login", "inbox"})}, ""},
		"locations empty":       {announcementInput{Locations: ptr([]string{})}, "locations"},
		"locations unknown":     {announcementInput{Locations: ptr([]string{"admin"})}, "locations"},
		"locations blank":       {announcementInput{Locations: ptr([]string{""})}, "locations"},
	} {
		fe := validateAnnouncement(&tc.in)
		switch {
		case tc.field == "" && fe != nil:
			t.Errorf("%s: rejected %+v", name, fe)
		case tc.field != "" && (fe == nil || fe.field != tc.field):
			t.Errorf("%s: got %+v, want field %s", name, fe, tc.field)
		}
	}
}

func TestValidateAnnouncementNormalizes(t *testing.T) {
	in := announcementInput{Markdown: ptr("  hi \n"), Color: ptr("#AaBbCc"),
		Audiences: ptr([]string{"admins", "users", "admins"}),
		Locations: ptr([]string{"settings", "login", "cube_pages", "login"})}
	if fe := validateAnnouncement(&in); fe != nil {
		t.Fatal(fe)
	}
	if *in.Markdown != "hi" || *in.Color != "#aabbcc" {
		t.Errorf("got %q %q", *in.Markdown, *in.Color)
	}
	// De-duplicated and in enum order, whatever order they were sent in.
	if want := []string{"users", "admins"}; !reflect.DeepEqual(*in.Audiences, want) {
		t.Errorf("audiences %v, want %v", *in.Audiences, want)
	}
	if want := []string{"login", "cube_pages", "settings"}; !reflect.DeepEqual(*in.Locations, want) {
		t.Errorf("locations %v, want %v", *in.Locations, want)
	}
}

func TestValidateNewAnnouncementRequiresFields(t *testing.T) {
	full := func() announcementInput {
		return announcementInput{Markdown: ptr("hi"), Color: ptr("#000000"),
			Audiences: ptr([]string{"users"}), Locations: ptr([]string{"home"})}
	}
	in := full()
	if fe := validateNewAnnouncement(&in); fe != nil {
		t.Errorf("full: %+v", fe)
	}
	for field, clear := range map[string]func(*announcementInput){
		"markdown":  func(in *announcementInput) { in.Markdown = nil },
		"color":     func(in *announcementInput) { in.Color = nil },
		"audiences": func(in *announcementInput) { in.Audiences = nil },
		"locations": func(in *announcementInput) { in.Locations = nil },
	} {
		in := full()
		clear(&in)
		if fe := validateNewAnnouncement(&in); fe == nil || fe.field != field || fe.reason != "required" {
			t.Errorf("without %s: %+v", field, fe)
		}
	}
}
