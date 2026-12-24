package etui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/locusipse/etui-go/internal/look"
	"github.com/locusipse/etui-go/internal/text"
)

// The smallest window in which a prompt can be answered.
const (
	minWidth  = 20
	minHeight = 6
)

// styled is a line of clean text and the style it is drawn in.
type styled struct {
	text  string
	style func(string) string
}

func (s *screen) elapsed() string {
	return max(s.clock.Now().Sub(s.start), 0).Truncate(time.Second).String()
}

// compose draws the screen: a head, the first prompt or the latest progress,
// and a foot, in no more lines and cells than the window has.
func (s *screen) compose() string {
	w, h := s.width, s.height
	was := s.roomy
	s.roomy = false
	if w <= 0 || h <= 0 {
		return ""
	}
	l := s.look
	head := s.head()
	var foot []styled
	if s.notice != "" {
		for _, line := range clip(text.Wrap(s.notice, w), 2, w) {
			foot = append(foot, styled{line, l.Warn})
		}
	}
	foot = append(foot, styled{"", l.Dim}) // the hint, once the prompt is laid out

	var body []styled
	if s.front() != nil {
		// A prompt needs the room more than the steps and the notice do.
		for len(head) > 1 && h-len(head)-len(foot) < 12 {
			head = head[:len(head)-1]
		}
		body = s.prompt(w, h-len(head)-len(foot))
		// The notice gives way only when the prompt cannot be answered with it.
		if !s.roomy && len(foot) > 1 {
			foot = foot[len(foot)-1:]
			body = s.prompt(w, h-len(head)-len(foot))
		}
	} else if room := h - len(head) - len(foot) - 2; room > 0 {
		var lines []styled
		for i := len(s.run.lines) - 1; i >= 0 && len(lines) < room; i-- {
			wrapped := text.Wrap(s.run.lines[i], w)
			for j := len(wrapped) - 1; j >= 0; j-- {
				lines = append(lines, styled{wrapped[j], nil})
			}
		}
		lines = lines[:min(len(lines), room)]
		slices.Reverse(lines)
		body = append([]styled{{}}, lines...)
		body = append(body, styled{})
	}

	// The wait before a prompt takes keys starts when it is on the screen.
	if s.roomy && !was {
		s.reply.shownAt = s.clock.Now()
		s.reply.movedAt = s.reply.shownAt
	}
	foot[len(foot)-1].text = s.hint()

	all := slices.Concat(head, body, foot)
	all = all[:min(len(all), h)]
	out := make([]string, len(all))
	for i, line := range all {
		out[i] = text.Cut(line.text, w)
		if line.style != nil {
			out[i] = line.style(out[i])
		}
	}
	return strings.Join(out, "\n")
}

func (s *screen) head() []styled {
	l := s.look
	mark, style, state := " ", l.Dim, "connecting"
	switch s.run.state {
	case Working:
		mark, style, state = look.Spinner[s.frame%len(look.Spinner)], l.Busy, "working"
	case Waiting:
		mark, style, state = "?", l.Warn, "waiting"
	case Finished:
		mark, style, state = "+", l.Good, "finished"
	case Failed:
		mark, style, state = "x", l.Bad, "failed"
	case Cancelled:
		mark, style, state = "-", l.Warn, "cancelled"
	}
	head := []styled{{fmt.Sprintf("%s %s  %s  run %s", mark, state, s.elapsed(), s.id), style}}
	if s.down != "" {
		head = append(head, styled{"reconnecting: " + s.down, l.Warn})
	}
	if s.run.step != "" {
		head = append(head, styled{"step: " + s.run.step, l.Title})
	}
	if n := s.run.doneCount; n > 0 {
		// The latest steps first: they are what a cut line keeps.
		latest := slices.Clone(s.run.done)
		slices.Reverse(latest)
		head = append(head, styled{fmt.Sprintf("done (%d), latest first: %s", n, strings.Join(latest, ", ")), l.Dim})
	}
	return head
}

func (s *screen) hint() string {
	p := s.front()
	switch {
	case p == nil:
		return "q leave (the run goes on)"
	case s.typing() && p.Kind == Question:
		return "enter send | ctrl+c leave (run goes on)"
	case s.typing():
		return "enter continue | esc back | ctrl+c leave"
	case s.reply.stage == choosing && len(p.Choices) > 0:
		return "up/down choose | enter send | q leave"
	case s.reply.stage == confirming:
		return "esc back | q leave"
	}
	return "q leave (the run goes on)"
}

// prompt draws the first prompt in at most height lines. It notes whether the
// window is large enough to answer in and whether the end of the text has been
// shown.
func (s *screen) prompt(width, height int) []styled {
	p, r, l := s.front(), &s.reply, s.look
	title := "PROMPT"
	switch p.Kind {
	case Question:
		title = "QUESTION"
	case Approval:
		title = "APPROVAL of exactly this"
	}
	// The count comes last: a narrow window cuts it before the title.
	if n := len(s.prompts); n > 1 {
		title = fmt.Sprintf("%s  (1 of %d)", title, n)
	}
	out := []styled{{title, l.Warn}}

	var lines []styled
	for _, line := range text.Wrap(strings.TrimRight(text.Clean(p.Text), "\n"), width-2) {
		lines = append(lines, styled{"  " + line, nil})
	}
	from, to := 0, 0 // the lines of the chosen choice
	for i, c := range p.Choices {
		mark, style := "  ", (func(string) string)(nil)
		if i == r.choice {
			mark, style, from = "> ", l.Title, len(lines)
		}
		for j, line := range text.Wrap(fmt.Sprintf("%d. %s", i+1, oneLine(c)), width-2) {
			if j > 0 {
				mark = "  "
			}
			lines = append(lines, styled{mark + line, style})
		}
		if i == r.choice {
			to = len(lines)
		}
	}

	fixed := s.answerLines(width, height)
	room := height - len(out) - len(fixed)
	more := len(lines) > room
	gap := more && height >= 12 // a blank line above a long text
	if more {
		room--
	}
	if gap {
		room--
	}
	s.roomy = width >= minWidth && s.height >= minHeight && room >= 1
	if !s.roomy {
		for _, line := range text.Wrap("Window too small to answer: enlarge it.", width) {
			out = append(out, styled{line, l.Bad})
		}
		return out
	}
	s.page = room
	// Lines wrapped for another width do not continue from what was shown, so
	// an approval not yet read starts from the top again.
	if p.Kind == Approval && !r.read && width != r.width {
		r.scroll, r.movedAt = 0, s.clock.Now()
	}
	r.width = width
	if r.follow {
		r.scroll = max(min(r.scroll, from), to-room)
		r.follow = false
	}
	r.scroll = max(0, min(r.scroll, len(lines)-room))
	end := min(r.scroll+room, len(lines))
	out = append(out, lines[r.scroll:end]...)
	// An approval that states nothing is never read, so never approved.
	if end == len(lines) && (p.Kind != Approval || states(p.Text)) {
		r.read = true
	}
	if more {
		out = append(out, styled{fmt.Sprintf("-- lines %d-%d of %d, pgup/pgdn --", r.scroll+1, end, len(lines)), l.Dim})
	}
	// The wording depends on what has been read, which is known only now.
	answer := s.answerLines(width, height)
	spare := height - len(out) - len(answer)
	if !more && spare > 0 {
		answer = append([]styled{{}}, answer...)
	}
	if gap || !more && spare > 1 {
		out = append([]styled{{}}, out...)
	}
	out = append(out, answer...)
	if spare > 2 {
		out = append(out, styled{})
	}
	return out
}

// states reports whether a prompt's text shows anything once drawn.
func states(s string) bool { return text.Visible(text.Clean(s)) }

// answerLines are the lines under a prompt's text.
func (s *screen) answerLines(width, height int) []styled {
	p, r, l := s.front(), &s.reply, s.look
	var out []styled
	add := func(line string, style func(string) string, limit int) {
		for _, part := range clip(text.Wrap(line, width), limit, width) {
			out = append(out, styled{part, style})
		}
	}
	say := func(line string, style func(string) string) { add(line, style, 2) }
	if r.refusal != "" {
		add("Refused: "+r.refusal, l.Bad, max(2, min(5, height-6)))
	}
	field := func() {
		for _, line := range r.input.lines(width, max(1, min(3, height/4))) {
			out = append(out, styled{line, nil})
		}
	}
	switch {
	case r.stage == sending:
		say("Sending the answer...", l.Busy)
	case p.Kind == Question && len(p.Choices) == 0:
		say("Your answer:", l.Title)
		field()
	case p.Kind == Question:
		say("Choose one, then press enter.", l.Dim)
	case p.Kind != Approval:
		say("This prompt cannot be answered here.", l.Bad)
	case r.stage == choosing && r.read:
		both := "[a] approve   [r] reject"
		if text.Width(both) > width {
			both = "[a] approve\n[r] reject"
		}
		say(both, l.Title)
	case r.stage == choosing && !states(p.Text):
		say("[r] reject   nothing is stated to approve", l.Title)
	case r.stage == choosing:
		say("[r] reject   read to the end to approve", l.Title)
	case r.stage == reasoning:
		say(strings.ToUpper(r.decision.String())+": reason (optional)", l.Title)
		field()
	default:
		reason := r.input.String()
		if reason == "" {
			reason = "none"
		}
		say("Press y to "+strings.ToUpper(r.decision.String()), l.Warn)
		add("reason: "+reason, l.Dim, max(1, min(3, height/4)))
	}
	return out
}

// clip keeps the first limit lines and marks that more was there.
func clip(lines []string, limit, width int) []string {
	if len(lines) <= limit {
		return lines
	}
	lines = lines[:limit]
	lines[limit-1] = text.Cut(lines[limit-1]+" ...", width)
	return lines
}

// summary is what stays on the terminal once the screen is gone.
func (s *screen) summary() string {
	var b strings.Builder
	l := s.look
	if s.run.state.Final() {
		style := l.Bad
		switch s.run.state {
		case Finished:
			style = l.Good
		case Cancelled:
			style = l.Warn
		}
		b.WriteString(style(fmt.Sprintf("run %s %s after %s", s.id, s.run.state, s.elapsed())) + "\n")
		if s.run.doneCount > 0 {
			fmt.Fprintf(&b, "steps done: %d\n", s.run.doneCount)
		}
		if s.run.step != "" {
			b.WriteString("last step: " + s.run.step + "\n")
		}
		block(&b, "result", s.run.result)
		block(&b, "error", s.run.err)
		return b.String()
	}
	if s.unsure {
		b.WriteString("An answer was being sent and may not have arrived.\n")
	}
	b.WriteString("Left the run screen. " + l.Title("Run "+s.id+" goes on.") + "\n")
	return b.String()
}
