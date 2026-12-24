package etui

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/locusipse/etui-go/internal/text"
)

// runPlain writes the run as plain lines. It starts no goroutine.
func runPlain(ctx context.Context, src Source, opts Options) (Outcome, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		run      progress
		writeErr error
		down     bool
	)
	write := func(s string) {
		if writeErr != nil {
			return
		}
		if _, err := io.WriteString(opts.Out, s); err != nil {
			writeErr = fmt.Errorf("etui: write output: %w", err)
			cancel()
		}
	}
	write("run " + oneLine(opts.RunID) + "\n")
	if writeErr != nil {
		return Outcome{}, writeErr
	}
	follow(ctx, src, opts.clock, func(msg any) {
		switch msg := msg.(type) {
		case link:
			switch {
			case msg.up:
				down = false
				write("reconnected\n")
			case !down:
				down = true
				write("connection lost, reconnecting: " + cause(msg.err) + "\n")
			}
		case Event:
			run.apply(msg)
			write(plainEvent(msg, opts.AnswerHint))
		}
	})
	switch {
	case writeErr != nil:
		return run.outcome(false), writeErr
	case run.state.Final():
		return run.outcome(false), nil
	}
	return run.outcome(false), ctx.Err()
}

// plainEvent is what an event prints: one line, followed by indented blocks for
// a prompt, a result and an error. Only the first line of each starts at the
// margin, so text from the run cannot pass for a line of ours.
func plainEvent(ev Event, hint func(Prompt) string) string {
	var parts []string
	if ev.State >= Working && ev.State <= Cancelled {
		parts = append(parts, "state: "+ev.State.String())
	}
	if s := oneLine(ev.Step); s != "" {
		parts = append(parts, "step: "+s)
	}
	if s := oneLine(ev.Progress); s != "" {
		parts = append(parts, "progress: "+s)
	}
	if s := ev.Settled; s != nil {
		parts = append(parts, settledText(s))
	}
	var b strings.Builder
	if len(parts) > 0 {
		b.WriteString(strings.Join(parts, "; ") + "\n")
	}
	if p := ev.Prompt; p != nil {
		plainPrompt(&b, *p, hint)
	}
	block(&b, "result", ev.Result)
	block(&b, "error", ev.Error)
	return b.String()
}

func plainPrompt(b *strings.Builder, p Prompt, hint func(Prompt) string) {
	name := "prompt"
	switch p.Kind {
	case Question:
		name = "question"
	case Approval:
		name = "approval needed"
	}
	fmt.Fprintf(b, "%s %s:\n", name, oneLine(p.ID))
	indent(b, "  ", p.Text)
	if p.Kind == Question && len(p.Choices) > 0 {
		b.WriteString("  choices:\n")
		for i, c := range p.Choices {
			fmt.Fprintf(b, "    %d. %s\n", i+1, oneLine(c))
		}
	}
	if hint != nil {
		p.Choices = append([]string(nil), p.Choices...)
		if h := hint(p); h != "" {
			b.WriteString("  to answer:\n")
			indent(b, "    ", h)
		}
	}
}

// block writes a labelled text, on the label's line when it is one line.
func block(b *strings.Builder, label, s string) {
	s = strings.TrimRight(text.Clean(s), "\n")
	switch {
	case s == "":
	case strings.Contains(s, "\n"):
		b.WriteString(label + ":\n")
		indent(b, "  ", s)
	default:
		b.WriteString(label + ": " + s + "\n")
	}
}

func indent(b *strings.Builder, prefix, s string) {
	for line := range strings.SplitSeq(strings.TrimRight(text.Clean(s), "\n"), "\n") {
		b.WriteString(prefix + line + "\n")
	}
}

func settledText(s *Settlement) string {
	out := "prompt " + oneLine(s.PromptID) + " settled"
	if o := oneLine(s.Outcome); o != "" {
		out += ": " + o
	}
	return out + byText(s)
}

// settledBy is settledText for a line that already says "settled".
func settledBy(s *Settlement) string {
	out := "prompt " + oneLine(s.PromptID)
	if o := oneLine(s.Outcome); o != "" {
		out += ": " + o
	}
	return out + byText(s)
}

func byText(s *Settlement) string {
	if by := oneLine(s.By); by != "" {
		return " (by " + by + ")"
	}
	return ""
}

func cause(err error) string {
	if err == nil {
		return "the stream ended"
	}
	if s := oneLine(err.Error()); s != "" && s != "EOF" {
		return s
	}
	return "the stream ended"
}
