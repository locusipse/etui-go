package etui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/locusipse/etui-go/internal/text"
)

const maxInput = 4000 // runes

// editor is a field of one line.
type editor struct {
	value  []rune
	cursor int
}

func (e *editor) insert(s string) {
	r := []rune(text.Line(s))
	r = r[:min(len(r), maxInput-len(e.value))]
	e.value = slices.Insert(e.value, e.cursor, r...)
	e.cursor += len(r)
}

func (e *editor) key(k tea.KeyPressMsg) {
	switch k.String() {
	case "left":
		e.cursor = max(e.cursor-1, 0)
	case "right":
		e.cursor = min(e.cursor+1, len(e.value))
	case "home", "ctrl+a":
		e.cursor = 0
	case "end", "ctrl+e":
		e.cursor = len(e.value)
	case "backspace":
		if e.cursor > 0 {
			e.value = slices.Delete(e.value, e.cursor-1, e.cursor)
			e.cursor--
		}
	case "delete":
		if e.cursor < len(e.value) {
			e.value = slices.Delete(e.value, e.cursor, e.cursor+1)
		}
	case "ctrl+u":
		e.value, e.cursor = nil, 0
	default:
		if k.Text != "" {
			e.insert(k.Text)
		}
	}
}

func (e *editor) String() string { return string(e.value) }

// lines returns at most limit lines of the field, those around the cursor.
func (e *editor) lines(width, limit int) []string {
	shown := "> " + string(e.value[:e.cursor]) + "|" + string(e.value[e.cursor:])
	lines := text.Hard(shown, width)
	at := len(text.Hard("> "+string(e.value[:e.cursor])+"|", width)) - 1
	first := max(0, min(at-limit+1, len(lines)-limit))
	return lines[first:min(first+limit, len(lines))]
}
