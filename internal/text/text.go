// Package text makes untrusted text safe to write to a terminal and fits it to
// a width in cells.
package text

import (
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
			// A wide character may leave a line one cell too long.
			for ansi.StringWidth(part) > width {
				head := ansi.Truncate(part, width, "")
				if head == "" || !strings.HasPrefix(part, head) {
					break
				}
				out = append(out, head)
				part = part[len(head):]
			}
			out = append(out, part)
		}
	}
	return out
}

// Hard breaks clean text of one line at exactly width cells, keeping every
// space: what a field being typed into needs.
func Hard(s string, width int) []string {
	return strings.Split(ansi.Hardwrap(s, max(width, 2), true), "\n")
}

// Cut shortens a line to at most width cells, ending it in "..." when there is
// room to say so.
func Cut(s string, width int) string {
	if width <= 0 {
		return ""
	}
	tail := "..."
	if width <= len(tail) {
		tail = ""
	}
	return ansi.Truncate(s, width, tail)
}

// Width returns the number of cells s takes.
func Width(s string) int { return ansi.StringWidth(s) }
