// Package text makes untrusted text safe to write to a terminal and fits it to
// a width in cells.
package text

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Clean returns s with nothing in it that a terminal obeys. Line breaks are
// kept as "\n" and a tab becomes four spaces. Every other control character,
// the escape that starts a sequence included, and every override of the text
// direction becomes U+FFFD, so that what was there stays visible and hides
// nothing after it.
func Clean(s string) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, string(utf8.RuneError)), "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case r == '\t':
			b.WriteString("    ")
		case r == '\u2028' || r == '\u2029':
			b.WriteRune('\n')
		case unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r):
			b.WriteRune(utf8.RuneError)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Line is Clean with line breaks turned into spaces.
func Line(s string) string {
	return strings.ReplaceAll(Clean(s), "\n", " ")
}

// Visible reports whether clean text has a character that can be seen: one
// that takes a cell and is not a space, a format character or a filler.
func Visible(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return !unicode.IsSpace(r) &&
			!unicode.In(r, unicode.Cf, unicode.Other_Default_Ignorable_Code_Point) &&
			ansi.StringWidth(string(r)) > 0
	})
}

// Wrap breaks clean text into lines of at most width cells, at spaces where it
// can. A width under 2, too narrow for a wide character, is taken as 2.
func Wrap(s string, width int) []string {
	width = max(width, 2)
	var out []string
	for line := range strings.SplitSeq(s, "\n") {
		for part := range strings.SplitSeq(ansi.Wrap(line, width, ""), "\n") {
			// ansi.Wrap counts by grapheme cluster, and a wide character may
			// also leave a line one cell too long.
			for Width(part) > width {
				n := fit(part, width)
				if n <= 0 || n >= len(part) {
					break
				}
				next := n
				if i := strings.LastIndexByte(part[:n], ' '); part[n] != ' ' && i > 0 && strings.TrimSpace(part[:i]) != "" {
					n, next = i, i+1
				}
				out = append(out, part[:n])
				part = part[next:]
			}
			out = append(out, part)
		}
	}
	return out
}

// Hard breaks clean text of one line at width cells, keeping every space: what
// a field being typed into needs.
func Hard(s string, width int) []string {
	width = max(width, 2)
	var out []string
	for {
		n := fit(s, width)
		if n <= 0 || n >= len(s) {
			return append(out, s)
		}
		out = append(out, s[:n])
		s = s[n:]
	}
}

// Cut shortens a line to at most width cells, ending it in "..." when there is
// room to say so.
func Cut(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if Width(s) <= width {
		return s
	}
	tail := "..."
	if width <= len(tail) {
		tail = ""
	}
	// ansi.Truncate keeps escape sequences but counts by grapheme cluster: the
	// longest of its cuts that also fits the other way is taken.
	n := sort.Search(width+1, func(n int) bool { return Width(ansi.Truncate(s, n, tail)) > width })
	if n == 0 {
		return ""
	}
	return ansi.Truncate(s, n-1, tail)
}

// Width returns the most cells s can take. A terminal counts by grapheme
// cluster or, without mode 2027, by code point, and the two differ for joined
// emoji and some combining text. Each cluster counts as the larger, so that a
// line measured here is not cut either way.
func Width(s string) int {
	if !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r > '~' }) {
		return len(s)
	}
	s = ansi.Strip(s)
	total := 0
	for s != "" {
		cluster, w := cluster(s)
		total += w
		s = s[len(cluster):]
	}
	return total
}

// cluster returns the first grapheme cluster of plain text and its cells.
func cluster(s string) (string, int) {
	c, w := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth)
	if c == "" { // never loop on what is not taken for a cluster
		_, size := utf8.DecodeRuneInString(s)
		c = s[:size]
	}
	return c, max(w, ansi.StringWidthWc(c))
}

// fit returns how many bytes of plain text fit in width cells. A cluster wider
// than the whole width is broken between its code points.
func fit(s string, width int) int {
	used, n := 0, 0
	for n < len(s) {
		c, w := cluster(s[n:])
		if w <= width {
			if used+w > width {
				break
			}
			used += w
			n += len(c)
			continue
		}
		for _, r := range c {
			rw := ansi.StringWidthWc(string(r))
			if r == '\ufe0f' { // makes the character before it wide
				rw = 1
			}
			if used+rw > width {
				return n
			}
			used += rw
			n += utf8.RuneLen(r)
		}
	}
	return n
}
