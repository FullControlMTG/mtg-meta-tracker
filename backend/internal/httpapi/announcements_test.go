package httpapi

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/runyanjake/mtg-meta-tracker/backend/internal/appctx"
)

func TestAudiencesFor(t *testing.T) {
	for name, tc := range map[string]struct {
		caller appctx.Caller
		want   []string
	}{
		"signed out": {appctx.PublicCaller, []string{"everyone"}},
		"user": {appctx.Caller{Kind: appctx.Authenticated, UserID: uuid.New(), Role: appctx.RoleUser},
			[]string{"everyone", "signed_in", "users"}},
		"admin": {appctx.Caller{Kind: appctx.Authenticated, UserID: uuid.New(), Role: appctx.RoleAdmin},
			[]string{"everyone", "signed_in", "admins"}},
	} {
		if got := audiencesFor(tc.caller); !reflect.DeepEqual(got, tc.want) {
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
		"audience":              {announcementInput{Audience: ptr("signed_in")}, ""},
		"audience unknown":      {announcementInput{Audience: ptr("members")}, "audience"},
		"audience case":         {announcementInput{Audience: ptr("Everyone")}, "audience"},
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
	in := announcementInput{Markdown: ptr("  hi \n"), Color: ptr("#AaBbCc")}
	if fe := validateAnnouncement(&in); fe != nil {
		t.Fatal(fe)
	}
	if *in.Markdown != "hi" || *in.Color != "#aabbcc" {
		t.Errorf("got %q %q", *in.Markdown, *in.Color)
	}
}

func TestValidateNewAnnouncementRequiresFields(t *testing.T) {
	full := func() announcementInput {
		return announcementInput{Markdown: ptr("hi"), Color: ptr("#000000"), Audience: ptr("everyone")}
	}
	in := full()
	if fe := validateNewAnnouncement(&in); fe != nil {
		t.Errorf("full: %+v", fe)
	}
	for field, clear := range map[string]func(*announcementInput){
		"markdown": func(in *announcementInput) { in.Markdown = nil },
		"color":    func(in *announcementInput) { in.Color = nil },
		"audience": func(in *announcementInput) { in.Audience = nil },
	} {
		in := full()
		clear(&in)
		if fe := validateNewAnnouncement(&in); fe == nil || fe.field != field || fe.reason != "required" {
			t.Errorf("without %s: %+v", field, fe)
		}
	}
}
