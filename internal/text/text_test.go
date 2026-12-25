package text

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestClean(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "héllo 世界 👩‍💻", "héllo 世界 👩‍💻"},
		{"breaks and tabs", "a\r\nb\tc\u2028d", "a\nb    c\nd"},
		{"sequence", "\x1b[2Jx", "\ufffd[2Jx"},
		{"an unended sequence hides nothing", "rm a\x1b]0; and b", "rm a\ufffd]0; and b"},
		{"C0, C1 and delete", "a\rb\x00\u009b\x7f", "a\ufffdb\ufffd\ufffd\ufffd"},
		{"direction", "a\u202eb\u2066", "a\ufffdb\ufffd"},
		{"bad UTF-8", "a\xffb", "a\ufffdb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Clean(tc.in); got != tc.want {
				t.Errorf("Clean(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestVisible(t *testing.T) {
	for in, want := range map[string]bool{
		"": false, " \n\u00a0\u3000": false, "\u200b\u2060\ufeff": false,
		"\u3164\u115f": false, "\u0301\ufe0f": false,
		"a": true, "\u200bx": true, "世": true, "\ufffd": true,
	} {
		if got := Visible(in); got != want {
			t.Errorf("Visible(%q) = %v", in, got)
		}
	}
}

func TestWrapKeepsEverythingWithinTheWidth(t *testing.T) {
	const in = "a-long-hyphenated-word and 世界世界世界 🙂🙂🙂 x\n  indented line, with  two spaces"
	strip := func(s string) string { return strings.NewReplacer(" ", "", "\n", "").Replace(s) }
	for width := 2; width < 40; width++ {
		lines := Wrap(in, width)
		for _, l := range lines {
			if Width(l) > width {
				t.Errorf("width %d: %q is too wide", width, l)
			}
		}
		if got := strip(strings.Join(lines, "")); got != strip(in) {
			t.Errorf("width %d lost text: %q", width, got)
		}
	}
}

func TestCut(t *testing.T) {
	for _, tc := range []struct {
		in    string
		width int
		want  string
	}{
		{"abcdef", 0, ""},
		{"abcdef", 2, "ab"},
		{"abcdef", 5, "ab..."},
		{"abc", 5, "abc"},
		{"世界世界", 5, "世..."},
	} {
		if got := Cut(tc.in, tc.width); got != tc.want {
			t.Errorf("Cut(%q, %d) = %q, want %q", tc.in, tc.width, got, tc.want)
		}
	}
}

func TestHardKeepsEveryCharacter(t *testing.T) {
	const in = "> two  spaces and 世界🙂 then-a-very-long-word "
	for width := 2; width < 30; width++ {
		lines := Hard(in, width)
		for _, l := range lines {
			if Width(l) > width {
				t.Errorf("width %d: %q is too wide", width, l)
			}
		}
		if got := strings.Join(lines, ""); got != in {
			t.Errorf("width %d: %q", width, got)
		}
	}
}

// widest is the width of a line by whichever way a terminal counts more.
func widest(s string) int { return max(ansi.StringWidth(s), ansi.StringWidthWc(s)) }

// Joined emoji take more cells for a terminal without mode 2027 than their
// clusters do. Nothing may be cut off there.
func TestWidthsHoldForBothWaysOfCounting(t *testing.T) {
	const family = "\U0001F468\u200d\U0001F469\u200d\U0001F467"
	for _, in := range []string{
		"Remove the folder " + family + " " + family + " of the family, except NOTHING. Go.",
		strings.Repeat(family, 20) + " and more",
		strings.Repeat("\U0001F468\u200d", 40) + "one cluster",
		"\u2764\ufe0f 1\ufe0f\u20e3 e\u0301 \u0938\u094d\u0924\u0947 \U0001F1EF\U0001F1F5",
	} {
		strip := func(s string) string { return strings.ReplaceAll(s, " ", "") }
		for width := 2; width < 60; width++ {
			for name, lines := range map[string][]string{"Wrap": Wrap(in, width), "Hard": Hard(in, width)} {
				for _, l := range lines {
					if widest(l) > width {
						t.Errorf("%s(%q, %d): %q takes %d", name, in, width, l, widest(l))
					}
				}
				if got := strip(strings.Join(lines, "")); got != strip(in) {
					t.Errorf("%s(%q, %d) lost text: %q", name, in, width, got)
				}
			}
			for _, s := range []string{in, "\x1b[1m" + in + "\x1b[m"} {
				if got := Cut(s, width); widest(got) > width {
					t.Errorf("Cut(%q, %d) = %q takes %d", s, width, got, widest(got))
				}
			}
		}
	}
}

func FuzzWidths(f *testing.F) {
	f.Add("\U0001F468\u200d\U0001F469 a\u2764\ufe0f", 3)
	f.Add("plain words and \u4e16\u754c", 7)
	f.Fuzz(func(t *testing.T, in string, width int) {
		width = 2 + max(width%100, -(width%100))
		in = Line(in)
		for _, l := range append(Wrap(in, width), append(Hard(in, width), Cut(in, width))...) {
			if widest(l) > width {
				t.Errorf("width %d: %q takes %d", width, l, widest(l))
			}
		}
		if got := strings.Join(Hard(in, width), ""); got != in {
			t.Errorf("width %d: %q", width, got)
		}
	})
}
