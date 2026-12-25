package etui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/locusipse/etui-go/internal/look"
	"github.com/locusipse/etui-go/internal/text"
)

// The browser screen's drawing. Only what the window shows is drawn.

// From this width the list and the detail are side by side.
const wideWidth = 80

// spin is the moving mark of work in progress.
func (s *browser) spin() string { return look.Spinner[s.frame%len(look.Spinner)] }

// compose draws the screen in no more lines and cells than the window has.
func (s *browser) compose() string {
	w, h := s.width, s.height
	s.roomy = w >= minWidth && h >= minHeight
	shown := false
	if s.confirm != nil {
		shown, s.confirm.shown = s.confirm.shown, false
	}
	if w <= 0 || h <= 0 {
		return ""
	}
	l := s.look
	if !s.roomy {
		var lines []styled
		for _, line := range text.Wrap("Window too small: enlarge it.", w) {
			lines = append(lines, styled{line, l.Bad})
		}
		return paint(lines, w, h)
	}

	head := []styled{s.heading(w)}
	if len(s.tabs) > 0 {
		head = append(head, styled{s.tabLine(), nil})
	}
	var foot []styled
	// A confirmation has the room: the notice and the filter wait.
	if s.notice != "" && s.confirm == nil {
		style := l.Title
		if s.failed {
			style = l.Bad
		}
		for _, line := range clip(text.Wrap(s.notice, w), 2, w) {
			foot = append(foot, styled{line, style})
		}
	}
	if line := s.filterLine(w); line != "" && s.confirm == nil {
		foot = append(foot, styled{line, l.Title})
	}
	foot = append(foot, styled{s.hint(), l.Dim})
	for len(foot) > 1 && h-len(head)-len(foot) < 3 {
		foot = foot[1:]
	}
	room := h - len(head) - len(foot)

	var body []styled
	switch {
	case s.confirm != nil:
		body = s.confirmBody(w, room, shown)
	case s.help:
		body = s.helpBody(w, room)
	case s.indexErr != "":
		body = s.errorBody(w, s.indexErr)
	case len(s.tabs) == 0 && s.loading != nil:
		body = []styled{{s.spin() + " loading...", l.Busy}}
	case len(s.tabs) == 0:
		body = []styled{{"Nothing here.", l.Dim}}
	default:
		body = s.panes(w, room)
	}
	body = body[:min(len(body), room)]
	body = append(body, make([]styled, room-len(body))...)
	return paint(slices.Concat(head, body, foot), w, h)
}

func (s *browser) heading(width int) styled {
	busy := ""
	switch {
	case s.running != "":
		busy = s.spin() + " running: " + s.running
	case s.loading != nil:
		busy = s.spin() + " loading"
	}
	line := s.title
	if busy != "" {
		// The mark of work stays when the title is long.
		if line != "" {
			line = text.Cut(line, max(width-text.Width(busy)-2, width/2)) + "  "
		}
		line += busy
	}
	return styled{line, s.look.Title}
}

// tabLine names the views, the current one in brackets. It starts at the
// current one when those before it would push it off the window.
func (s *browser) tabLine() string {
	names := make([]string, len(s.tabs))
	for i, t := range s.tabs {
		names[i] = " " + t.title + " "
		if i == s.at {
			names[i] = "[" + t.title + "]"
		}
	}
	first, used := 0, 0
	for i := 0; i <= s.at && i < len(names); i++ {
		if used += text.Width(names[i]) + 1; used > s.width {
			first = s.at
			break
		}
	}
	var b strings.Builder
	if first > 0 {
		b.WriteString("< ")
	}
	// Names past the window are not drawn.
	for i := first; i < len(names) && text.Width(b.String()) <= s.width; i++ {
		if i == s.at {
			b.WriteString(s.look.Title(names[i]) + " ")
		} else {
			b.WriteString(names[i] + " ")
		}
	}
	return b.String()
}

func (s *browser) filterLine(width int) string {
	t := s.tab()
	switch {
	case t == nil:
		return ""
	case s.typing:
		return "filter " + t.filter.lines(width-7, 1)[0]
	case len(t.filter.value) > 0:
		return "filter: " + t.filter.String() + "  (esc clears)"
	}
	return ""
}

func (s *browser) hint() string {
	switch {
	case s.confirm != nil:
		return "esc cancel | q quit"
	case s.help:
		return "esc back | q quit"
	case s.typing:
		return "enter keep | esc clear | ctrl+c quit"
	}
	parts := []string{"? help", "q quit"}
	if s.reading {
		parts = append(parts, "esc back")
	}
	for _, a := range s.offered() {
		parts = append(parts, a.Key+" "+oneLine(a.Label))
	}
	return strings.Join(parts, " | ")
}

func (s *browser) errorBody(width int, message string) []styled {
	var out []styled
	for _, line := range text.Wrap("error: "+message, width) {
		out = append(out, styled{line, s.look.Bad})
	}
	return append(out, styled{"press r to try again", s.look.Dim})
}

// panes are the list and the detail, side by side when there is room.
func (s *browser) panes(width, height int) []styled {
	t := s.tab()
	if t.err != "" {
		return s.errorBody(width, t.err)
	}
	s.listPage = height
	if width < wideWidth {
		if s.reading {
			return s.detailPane(width, height)
		}
		return s.listPane(t, width, height)
	}
	left := min(max(width*2/5, 30), 60)
	list, det := s.listPane(t, left, height), s.detailPane(width-left-2, height)
	out := make([]styled, height)
	for i := range out {
		var a, b string
		if i < len(list) {
			a = draw(list[i], left)
		}
		if i < len(det) {
			b = draw(det[i], width-left-2)
		}
		out[i] = styled{a + strings.Repeat(" ", max(left-text.Width(a), 0)) + "| " + b, nil}
	}
	return out
}

// draw cuts a line to its pane and styles it.
func draw(line styled, width int) string {
	return paint([]styled{line}, width, 1)
}

func (s *browser) listPane(t *tab, width, height int) []styled {
	l := s.look
	switch {
	case len(t.rows) > 0:
	case t.root == nil:
		return []styled{{s.spin() + " loading...", l.Busy}}
	case len(t.filter.value) > 0:
		return []styled{{"No loaded item matches.", l.Dim}}
	default:
		return []styled{{"Nothing here.", l.Dim}}
	}
	t.top = max(0, min(t.top, t.cur, len(t.rows)-height), t.cur-height+1)
	var out []styled
	for i := t.top; i < min(t.top+height, len(t.rows)); i++ {
		r := t.rows[i]
		indent := strings.Repeat(" ", min(2*r.depth, width/3))
		switch r.kind {
		case loadingRow:
			out = append(out, styled{"    " + indent + s.spin() + " loading...", l.Busy})
		case errorRow:
			out = append(out, styled{"    " + indent + "error: " + r.n.err + " (r to retry)", l.Bad})
		default:
			out = append(out, s.itemLine(t, r.n, indent, i == t.cur, width))
		}
	}
	return out
}

// itemLine draws the mark of the selection, of a branch and of a status, and
// the title. Each mark reads without colour.
func (s *browser) itemLine(t *tab, n *node, indent string, selected bool, width int) styled {
	l := s.look
	lead := "  "
	if selected {
		lead = "> "
	}
	lead += indent
	switch {
	case !n.item.Branch || n.within():
		lead += "  "
	case t.open[n.item.ID] || len(t.filter.value) > 0 && len(n.kids) > 0:
		lead += "- "
	default:
		lead += "+ "
	}

	mark, tone := "", l.Dim
	switch n.item.Tone {
	case Good:
		mark, tone = "+", l.Good
	case Attention:
		mark, tone = "!", l.Warn
	case Bad:
		mark, tone = "x", l.Bad
	}
	status := text.Cut(n.status, max(width/3, 8))
	if mark != "" && status != "" {
		mark += " "
	}
	if status = mark + status; status != "" {
		status = "[" + status + "] "
	}

	plain := text.Cut(lead+status+n.title, width)
	name := func(s string) string { return s }
	if selected {
		name = l.Title
	}
	rest, ok := strings.CutPrefix(plain, lead+status)
	if !ok {
		return styled{plain, name}
	}
	if status != "" {
		status = tone(status)
	}
	return styled{name(lead) + status + name(rest), nil}
}

// detailPane shows the selected item's title and text.
func (s *browser) detailPane(width, height int) []styled {
	t, d, l := s.tab(), &s.detail, s.look
	n := t.selected()
	if n == nil {
		return nil
	}
	lead := "  "
	if s.reading {
		lead = "> "
	}
	out := []styled{{lead + n.title, l.Title}}
	room := height - len(out)
	switch {
	case d.err != "":
		return append(out, s.errorBody(width, d.err)...)
	case d.text == "" && d.loading:
		return append(out, styled{s.spin() + " loading...", l.Busy})
	case d.text == "":
		return out
	}
	// A long text is wrapped once for each width.
	if d.lines == nil || d.width != width {
		d.lines = text.Wrap(d.text, width)
		d.width = width
	}
	more := len(d.lines) > room
	if more {
		room--
	}
	s.textPage = room
	end := d.fit(len(d.lines), room)
	for _, line := range d.lines[d.scroll:end] {
		out = append(out, styled{line, nil})
	}
	if more {
		out = append(out, styled{fmt.Sprintf("-- lines %d-%d of %d --", d.scroll+1, end, len(d.lines)), l.Dim})
	}
	return out
}

// confirmBody shows what an action will do. was says that it was on the screen
// before.
func (s *browser) confirmBody(width, height int, was bool) []styled {
	c, l := s.confirm, s.look
	var lines []string
	for _, line := range text.Wrap(strings.TrimRight(text.Clean(c.action.Confirm), "\n"), width-2) {
		lines = append(lines, "  "+line)
	}
	out := []styled{{"CONFIRM: " + oneLine(c.action.Label), l.Warn}}
	room := height - len(out) - 2 // the answer keys
	more := len(lines) > room
	if more {
		room--
	}
	if room < 1 {
		return []styled{{"Window too small to confirm: enlarge it.", l.Bad}}
	}
	now := s.clock.Now()
	c.shown = true
	if !was {
		c.shownAt, c.movedAt = now, now
	}
	s.textPage = room
	c.wrapped(now, width, true)
	end := c.fit(len(lines), room)
	for _, line := range lines[c.scroll:end] {
		out = append(out, styled{line, nil})
	}
	visible := states(c.action.Confirm)
	// A text that states nothing is never read, so never confirmed.
	if end == len(lines) && visible {
		c.read = true
	}
	if more {
		out = append(out, styled{fmt.Sprintf("-- lines %d-%d of %d, pgup/pgdn --", c.scroll+1, end, len(lines)), l.Dim})
	}
	answer := "[y] do it   [esc] cancel"
	switch {
	case !visible:
		answer = "[esc] cancel   nothing is stated to confirm"
	case !c.read:
		answer = "[esc] cancel   read to the end to confirm"
	}
	for _, line := range clip(text.Wrap(answer, width), 2, width) {
		out = append(out, styled{line, l.Title})
	}
	return out
}

func (s *browser) helpBody(width, height int) []styled {
	keys := []string{
		"up down pgup pgdn home end  move",
		"right left  open, close a branch",
		"enter  read the detail; esc goes back",
		"tab shift+tab  next, previous view",
		"/  filter the loaded items",
		"r  refresh, or try again",
		"?  this help",
		"q ctrl+c  quit",
	}
	for _, a := range s.offered() {
		keys = append(keys, a.Key+"  "+oneLine(a.Label))
	}
	var lines []styled
	for _, k := range keys {
		for _, line := range text.Wrap(k, width) {
			lines = append(lines, styled{line, nil})
		}
	}
	s.textPage = height
	end := s.helpAt.fit(len(lines), height)
	return lines[s.helpAt.scroll:end]
}
