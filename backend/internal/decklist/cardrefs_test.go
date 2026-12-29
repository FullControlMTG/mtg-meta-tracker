package decklist

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestCardRefKey(t *testing.T) {
	for in, want := range map[string]string{
		"Lightning Bolt":            "lightning bolt",
		"  lightning \t  bolt  ":    "lightning bolt",
		"Fire // Ice":               "fire // ice",
		"Æther Vial":                "æther vial",
		"Jötun Grunt":               "jötun grunt",
		"Bonecrusher Giant":         "bonecrusher giant",
		"Borborygmos   Enraged ":    "borborygmos enraged",
		"Who / What / When / Where": "who / what / when / where",
	} {
		if got := CardRefKey(in); got != want {
			t.Errorf("CardRefKey(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseCardRefs(t *testing.T) {
	for _, tc := range []struct {
		name  string
		texts []string
		want  []string
	}{
		{"none", []string{"just prose", ""}, nil},
		{"one", []string{"Play [[Lightning Bolt]]."}, []string{"lightning bolt"}},
		{"duplicates collapse to one key",
			[]string{"Play [[lightning  bolt]] and [[Lightning Bolt]]"}, []string{"lightning bolt"}},
		{"first-seen order across texts",
			[]string{"[[Brainstorm]] then [[Ponder]]", "[[ponder]] and [[Counterspell]]"},
			[]string{"brainstorm", "ponder", "counterspell"}},
		{"trimmed", []string{"[[  Island ]]"}, []string{"island"}},
		{"blank is literal", []string{"[[ ]] and [[]]"}, nil},
		{"brackets inside are literal", []string{"[[a]b]] and [[a[b]]"}, nil},
		{"triple brackets take the inner pair", []string{"[[[Bolt]]]"}, []string{"bolt"}},
		{"newline inside is literal", []string{"[[Light\nning Bolt]]"}, nil},
		{"over 150 code points is literal", []string{"[[" + strings.Repeat("é", 151) + "]]"}, nil},
		{"150 code points is a ref", []string{"[[" + strings.Repeat("é", 150) + "]]"},
			[]string{strings.Repeat("é", 150)}},
		{"inline code is literal", []string{"`[[Not A Ref]]` but [[Opt]]"}, []string{"opt"}},
		{"double-backtick span", []string{"``a ` [[Not A Ref]]`` [[Opt]]"}, []string{"opt"}},
		{"unmatched backtick is literal text", []string{"a ` [[Opt]]"}, []string{"opt"}},
		{"escaped backtick opens no span", []string{"\\` [[Opt]] `"}, []string{"opt"}},
		{"code span across lines of a paragraph",
			[]string{"`start\n[[Not A Ref]] end` [[Opt]]"}, []string{"opt"}},
		{"code span can't cross a blank line",
			[]string{"` open\n\n[[Opt]] `"}, []string{"opt"}},
		{"a ref can't straddle a span", []string{"[[a`x`b]]"}, nil},
		{"fenced code is literal",
			[]string{"[[Opt]]\n```\n[[Not A Ref]]\n```\n[[Ponder]]"}, []string{"opt", "ponder"}},
		{"tilde fence with info string",
			[]string{"~~~ text\n[[Not A Ref]]\n~~~\n[[Opt]]"}, []string{"opt"}},
		{"a shorter run doesn't close the fence",
			[]string{"````\n```\n[[Not A Ref]]\n````\n[[Opt]]"}, []string{"opt"}},
		{"unclosed fence runs to the end", []string{"```\n[[Not A Ref]]", "[[Opt]]"}, []string{"opt"}},
		{"fence in a blockquote", []string{"> ```\n> [[Not A Ref]]\n> ```\n> [[Opt]]"}, []string{"opt"}},
		{"fence in a list item", []string{"- ```\n  [[Not A Ref]]\n  ```\n- [[Opt]]"}, []string{"opt"}},
		{"indented code is literal",
			[]string{"para\n\n    [[Not A Ref]]\n\n[[Opt]]"}, []string{"opt"}},
		{"tab-indented code is literal", []string{"\t[[Not A Ref]]\n\n[[Opt]]"}, []string{"opt"}},
		{"indentation can't interrupt a paragraph",
			[]string{"para\n    [[Opt]]"}, []string{"opt"}},
		{"indented continuation of a list item is prose",
			[]string{"- item\n\n    [[Opt]]"}, []string{"opt"}},
		{"code indented inside a list item",
			[]string{"- item\n\n      [[Not A Ref]]\n\n[[Opt]]"}, []string{"opt"}},
		{"refs in headings, emphasis and quotes count",
			[]string{"## [[Opt]]\n\n*[[Ponder]]*\n\n> [[Brainstorm]]"},
			[]string{"opt", "ponder", "brainstorm"}},
		{"CRLF line endings", []string{"```\r\n[[Not A Ref]]\r\n```\r\n[[Opt]]"}, []string{"opt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseCardRefs(tc.texts...); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseCardRefs(%q) = %q, want %q", tc.texts, got, tc.want)
			}
		})
	}
}

func TestParseCardRefsCap(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= MaxCardRefs+1; i++ {
		fmt.Fprintf(&b, "[[Card %d]] [[card %d]]\n", i, i)
	}
	got := ParseCardRefs(b.String())
	if len(got) != MaxCardRefs {
		t.Fatalf("got %d refs, want %d", len(got), MaxCardRefs)
	}
	if got[0] != "card 1" || got[MaxCardRefs-1] != fmt.Sprintf("card %d", MaxCardRefs) {
		t.Errorf("kept %q … %q, want the first %d in order", got[0], got[MaxCardRefs-1], MaxCardRefs)
	}
}
