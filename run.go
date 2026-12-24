package etui

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/locusipse/etui-go/internal/text"
)

// Options say which run [Run] shows and where.
type Options struct {
	// RunID names the run to the person. Required.
	RunID string
	// Started is when the run started, for the elapsed time. The zero value
	// counts from the call.
	Started time.Time
	// In and Out default to os.Stdin and os.Stdout. The run screen needs both
	// to be terminals.
	In  io.Reader
	Out io.Writer
	// AnswerHint says how to answer a prompt from the command line. It is
	// printed with each prompt outside a terminal. Optional.
	AnswerHint func(Prompt) string

	// Set by tests.
	clock  clock
	getenv func(string) string
}

// Outcome is how a call to [Run] ended. Result and Error are as the source
// gave them: a program that prints them must treat them as untrusted.
type Outcome struct {
	// State is the last state seen.
	State State
	// Left reports that the person left the screen. The run goes on.
	Left   bool
	Result string
	Error  string
}

// Run follows a run until it ends, the person leaves or ctx is cancelled.
//
// When In and Out are terminals and TERM is not "dumb", it draws the run
// screen and restores the terminal before it returns. Otherwise it writes
// plain lines and reads nothing. NO_COLOR, when set and not empty, turns
// colour off.
//
// A run that failed or was cancelled is not an error of Run: see
// [Outcome.State]. Run returns ctx.Err() when ctx is cancelled first.
func Run(ctx context.Context, src Source, opts Options) (Outcome, error) {
	if src == nil {
		return Outcome{}, errors.New("etui: no source")
	}
	if strings.TrimSpace(text.Line(opts.RunID)) == "" {
		return Outcome{}, errors.New("etui: no run ID")
	}
	if opts.In == nil {
		opts.In = os.Stdin
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.clock == nil {
		opts.clock = systemClock{}
	}
	if opts.getenv == nil {
		opts.getenv = os.Getenv
	}
	if opts.Started.IsZero() {
		opts.Started = opts.clock.Now()
	}
	if err := ctx.Err(); err != nil {
		return Outcome{}, err
	}
	if opts.getenv("TERM") != "dumb" && isTerminal(opts.In) && isTerminal(opts.Out) {
		return runScreen(ctx, src, opts)
	}
	return runPlain(ctx, src, opts)
}

func isTerminal(v any) bool {
	f, ok := v.(*os.File)
	return ok && term.IsTerminal(f.Fd())
}

// clock is the time Run sees.
type clock interface {
	Now() time.Time
	After(time.Duration) <-chan time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time                         { return time.Now() }
func (systemClock) After(d time.Duration) <-chan time.Time { return time.After(d) }
