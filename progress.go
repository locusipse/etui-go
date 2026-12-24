package etui

import (
	"strings"

	"github.com/locusipse/etui-go/internal/text"
)

// Bounds on what is kept of a run.
const (
	maxLines    = 200
	maxSteps    = 50
	maxLineSize = 1000 // runes of a progress line or step name
)

// progress is what is known of a run. Its names and lines are clean; result
// and err are as the source gave them.
type progress struct {
	state     State
	step      string
	done      []string // the last maxSteps steps done
	doneCount int
	lines     []string // the last maxLines progress lines
	result    string
	err       string
}

func (p *progress) apply(ev Event) {
	if step := oneLine(ev.Step); step != "" && step != p.step {
		p.finishStep()
		p.step = step
	}
	p.addLine(oneLine(ev.Progress))
	if ev.Result != "" {
		p.result = ev.Result
	}
	if ev.Error != "" {
		p.err = ev.Error
	}
	if ev.State >= Working && ev.State <= Cancelled {
		p.state = ev.State
		if p.state == Finished {
			p.finishStep()
		}
	}
}

func (p *progress) finishStep() {
	if p.step == "" {
		return
	}
	p.done = appendBounded(p.done, p.step, maxSteps)
	p.doneCount++
	p.step = ""
}

func (p *progress) addLine(s string) {
	if s != "" {
		p.lines = appendBounded(p.lines, s, maxLines)
	}
}

func (p *progress) outcome(left bool) Outcome {
	return Outcome{State: p.state, Left: left, Result: p.result, Error: p.err}
}

func appendBounded(list []string, s string, limit int) []string {
	if len(list) >= limit {
		list = list[:copy(list, list[len(list)-limit+1:])]
	}
	return append(list, s)
}

// oneLine cleans s, makes it one line and bounds its length.
func oneLine(s string) string {
	s = strings.TrimSpace(text.Line(s))
	n := 0
	for i := range s {
		if n == maxLineSize {
			return strings.Clone(s[:i]) + "..."
		}
		n++
	}
	return s
}
