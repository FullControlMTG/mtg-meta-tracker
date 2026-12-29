package decklist

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxCardRefs caps the distinct [[Card Name]] references resolved per deck. Each
// one may cost a Scryfall lookup on save, so a primer can't fan out unboundedly;
// any beyond the cap are simply not returned, and render as unresolved.
const MaxCardRefs = 100

// maxCardRefLen bounds a reference's trimmed name, in code points. The longest
// real card name is well under it; anything longer is prose that happens to sit
// in double brackets.
const maxCardRefLen = 150

// cardRefPattern is a [[Name]] reference: no bracket or newline between the pairs.
// frontend/lib/markdown/cardRefs.ts matches the same pattern in text nodes, so the
// two sides agree on what is a reference.
var cardRefPattern = regexp.MustCompile(`\[\[([^\[\]\n]+)\]\]`)

// CardRefKey is a reference's ref_key: the name trimmed, lower-cased, with runs of
// inner whitespace collapsed to one space, so [[lightning  bolt]] and
// [[Lightning Bolt]] are one reference. Mirrored by cardRefKey in
// frontend/lib/markdown/cardRefs.ts; change both together.
func CardRefKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// ParseCardRefs returns the distinct ref_keys of the [[Card Name]] references in
// texts, in first-seen order, at most MaxCardRefs of them. References inside code
// spans and fenced or indented code blocks are literal text, as the markdown
// renderer shows them, and are skipped.
func ParseCardRefs(texts ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, text := range texts {
		for _, block := range proseBlocks(text) {
			for _, prose := range outsideCodeSpans(block) {
				for _, m := range cardRefPattern.FindAllStringSubmatch(prose, -1) {
					name := strings.TrimSpace(m[1])
					if n := utf8.RuneCountInString(name); n == 0 || n > maxCardRefLen {
						continue
					}
					key := CardRefKey(name)
					if seen[key] {
						continue
					}
					seen[key] = true
					out = append(out, key)
					if len(out) == MaxCardRefs {
						return out
					}
				}
			}
		}
	}
	return out
}

// proseBlocks splits markdown into its runs of non-code lines, dropping fenced and
// indented code blocks. A run ends at a blank line, so a code span never crosses
// paragraphs. It is a line scanner, not a CommonMark parser: it knows blockquote
// markers and list-item indentation only as far as finding code blocks needs.
func proseBlocks(text string) []string {
	var (
		blocks     []string
		cur        []string
		fence      string // the open fence's marker run; "" outside a fenced block
		listIndent int    // column the current list item's content starts at
		prevBlank  = true
		indented   bool // the previous non-blank line was indented code
	)
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for _, raw := range strings.Split(text, "\n") {
		indent, body := leadingIndent(stripQuotes(strings.TrimRight(raw, "\r")))
		if fence != "" {
			if closesFence(body, fence) {
				fence = ""
			}
			continue
		}
		if body == "" {
			flush()
			prevBlank = true
			continue
		}
		rel := indent - listIndent
		if rel < 0 {
			// Less indented than the list item: after a blank line that leaves the
			// list; otherwise it is a lazy continuation of the item's paragraph.
			if prevBlank {
				listIndent = 0
				rel = indent
			} else {
				rel = 0
			}
		}
		// Indented code can't interrupt a paragraph, so it needs a blank line (or
		// more code) before it.
		if rel >= 4 && (prevBlank || indented) {
			flush()
			indented, prevBlank = true, false
			continue
		}
		indented, prevBlank = false, false
		if n := listMarkerWidth(body); n > 0 {
			listIndent = indent + n
			body = body[n:]
		}
		if f := openingFence(body); f != "" {
			flush()
			fence = f
			continue
		}
		cur = append(cur, body)
	}
	flush()
	return blocks
}

// stripQuotes removes any blockquote markers ("> ") from the start of a line.
func stripQuotes(line string) string {
	for {
		t := strings.TrimLeft(line, " ")
		if len(line)-len(t) > 3 || !strings.HasPrefix(t, ">") {
			return line
		}
		line = strings.TrimPrefix(t[1:], " ")
	}
}

// leadingIndent measures a line's indentation in columns, a tab advancing to the
// next multiple of four, and returns it with the rest of the line.
func leadingIndent(line string) (int, string) {
	col := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			col++
		case '\t':
			col += 4 - col%4
		default:
			return col, strings.TrimRight(line[i:], " \t")
		}
	}
	return col, ""
}

// listMarkerWidth is the width of a list item marker ("- ", "* ", "+ ", "1. ",
// "1) ") and the spaces after it at the start of body, or 0 when there is none.
func listMarkerWidth(body string) int {
	n := 0
	switch {
	case strings.ContainsAny(body[:1], "-*+"):
		n = 1
	default:
		for n < len(body) && n < 9 && body[n] >= '0' && body[n] <= '9' {
			n++
		}
		if n == 0 || n == len(body) || (body[n] != '.' && body[n] != ')') {
			return 0
		}
		n++
	}
	if n == len(body) {
		return n
	}
	if body[n] != ' ' && body[n] != '\t' {
		return 0
	}
	spaces := 0
	for n+spaces < len(body) && spaces < 4 && body[n+spaces] == ' ' {
		spaces++
	}
	return n + max(spaces, 1)
}

// openingFence returns the marker run of a code fence (``` or ~~~, three or more)
// opening at the start of body, or "". A backtick fence's info string can't hold a
// backtick, or the line is inline code instead.
func openingFence(body string) string {
	for _, c := range []byte{'`', '~'} {
		n := 0
		for n < len(body) && body[n] == c {
			n++
		}
		if n >= 3 && (c == '~' || !strings.Contains(body[n:], "`")) {
			return body[:n]
		}
	}
	return ""
}

// closesFence reports whether body closes the fenced block opened by fence: a run
// of the same character at least as long, with nothing after it.
func closesFence(body, fence string) bool {
	t := strings.TrimRight(body, " \t")
	return len(t) >= len(fence) && strings.Trim(t, fence[:1]) == ""
}

// outsideCodeSpans splits a prose block around its inline code spans and returns
// the pieces outside them. A span opens with a run of backticks and closes at the
// next run of exactly the same length; an unmatched run is literal text. Each piece
// is matched on its own, as the renderer's text nodes are, so a reference can't
// straddle a span.
func outsideCodeSpans(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); {
		switch s[i] {
		case '\\':
			i += 2 // an escaped backtick opens nothing
			continue
		case '`':
			n := backtickRun(s, i)
			if end := closingRun(s, i+n, n); end >= 0 {
				out = append(out, s[start:i])
				i = end + n
				start = i
				continue
			}
			i += n
			continue
		}
		i++
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func backtickRun(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	return n
}

// closingRun finds the next run of exactly n backticks at or after i, or -1.
func closingRun(s string, i, n int) int {
	for i < len(s) {
		if s[i] != '`' {
			i++
			continue
		}
		m := backtickRun(s, i)
		if m == n {
			return i
		}
		i += m
	}
	return -1
}
