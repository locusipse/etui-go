package etui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

// Index is what the browser screen offers: its views and the actions on the
// whole screen.
type Index struct {
	// Views are shown as tabs, in this order.
	Views []View
	// Actions apply to the whole screen.
	Actions []Action
}

// View is one named tree of items. A flat list is a tree with no branches.
type View struct {
	// ID identifies the view. Required, and unique in an [Index].
	ID    string
	Title string
}

// Item is one line of a view.
type Item struct {
	// ID identifies the item. Required, and unique in its view. It must stay
	// the same across loads: the selection and the open branches are kept by it.
	ID string
	// Title is one line.
	Title string
	// Status is an optional short word, and Tone what it means. Either one
	// draws a mark before the title that is readable without colour.
	Status string
	Tone   Tone
	// Branch says that the item has children, which [BrowseSource.Items]
	// gives when the branch is opened.
	Branch bool
	// Actions apply to this item while it is selected.
	Actions []Action
}

// Tone is what a status means.
type Tone int

// The tones.
const (
	Neutral Tone = iota
	Good
	Attention
	Bad
)

// Action is something the person can do with a key. Exactly one of Run and
// Handover is set.
type Action struct {
	// Key is one printable character, or "ctrl+" and a letter. The screen's
	// own keys are refused: q, r, y, /, ?, ctrl+c, ctrl+i and ctrl+m. So are
	// two actions with one key that would be offered together.
	Key string
	// Label names the action.
	Label string
	// Confirm, when not empty, is shown before the action is run. It says
	// exactly what will happen. The person then presses "y".
	Confirm string
	// Run does the action while the screen stays. Its line, or its error, is
	// shown. It must return soon after ctx is cancelled.
	Run func(ctx context.Context) (string, error)
	// Handover does the action with the terminal: the screen is put away and
	// in and out are the terminal in its usual mode, for another program, or
	// for [Run] or [Browse]. The screen is drawn again when it returns. It
	// must return soon after ctx is cancelled. A Ctrl-C while it has the
	// terminal does not end the screen.
	Handover func(ctx context.Context, in, out *os.File) error
}

// BrowseSource is what [Browse] shows.
//
// Its methods may be called at the same time as each other and as an action,
// and must return soon after their context is cancelled: [Browse] waits for
// them. An error is shown where the content would be, and the person can try
// again.
type BrowseSource interface {
	// Index returns the views and the screen's actions.
	Index(ctx context.Context) (Index, error)
	// Items returns the children of an item of a view, or the view's top
	// items when parent is empty.
	Items(ctx context.Context, view, parent string) ([]Item, error)
	// Detail returns the text shown for the selected item.
	Detail(ctx context.Context, view, id string) (string, error)
}

// BrowseOptions say how [Browse] shows a source.
type BrowseOptions struct {
	// Title heads the screen. Optional.
	Title string
	// In and Out default to os.Stdin and os.Stdout. Both must be terminals.
	In  io.Reader
	Out io.Writer

	// Set by tests.
	clock  clock
	getenv func(string) string
}

// ErrNoTerminal is what [Browse] returns, or wraps, when In or Out is not a
// terminal or TERM is "dumb". Nothing has been read or written then.
var ErrNoTerminal = errors.New("etui: the browser screen needs a terminal")

// Browse shows a source on the browser screen until the person leaves or ctx
// is cancelled, and restores the terminal before it returns. NO_COLOR, when
// set and not empty, turns colour off.
//
// It returns ctx.Err() when ctx is cancelled first. Leaving cancels the
// context of an action that is still running.
func Browse(ctx context.Context, src BrowseSource, opts BrowseOptions) error {
	if src == nil {
		return errors.New("etui: no source")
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
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.getenv("TERM") == "dumb" || !isTerminal(opts.In) || !isTerminal(opts.Out) {
		return ErrNoTerminal
	}
	return runBrowser(ctx, src, opts, opts.In.(*os.File), opts.Out.(*os.File))
}

func runBrowser(ctx context.Context, src BrowseSource, opts BrowseOptions, in, out *os.File) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	t := newTasks(cancel)

	model := newBrowser(ctx, src, opts)
	sigs := &signals{clock: opts.clock}
	var program *tea.Program
	// Called by the model, which the program calls: program is set by then.
	model.start = func(job func() tea.Msg) {
		t.spawn(func() { program.Send(job()) })
	}
	model.hand = func(f func(context.Context, *os.File, *os.File) error) tea.Cmd {
		h := &handover{run: func() (err error) {
			// A panic here is on the program's own goroutine. The screen ends
			// once it has the terminal back.
			defer func() {
				if v := recover(); v != nil {
					model.broken = panicked(v)
				}
			}()
			// The error is made text here, where a panic in it is caught.
			if err := keepMode(in, func() error { return f(ctx, in, out) }); err != nil {
				return errors.New(why(err))
			}
			return nil
		}}
		sigs.handOver()
		return tea.Exec(h, func(err error) tea.Msg {
			// The terminal is the screen's again.
			sigs.takeBack()
			return handedMsg{err}
		})
	}
	program = tea.NewProgram(model,
		tea.WithContext(ctx), tea.WithInput(opts.In), tea.WithOutput(opts.Out),
		tea.WithoutSignalHandler())
	defer sigs.listen(ctx, t, program)()
	t.tick(ctx, opts.clock, program)

	err, cancelled, perr := t.drive(ctx, program)
	if perr == nil {
		perr = model.broken
	}
	switch {
	case perr != nil:
		return perr
	case errors.Is(err, tea.ErrProgramPanic):
		return fmt.Errorf("etui: browser screen: %w", err)
	case model.left || errors.Is(err, tea.ErrInterrupted):
		// An interrupt or a request to terminate is the person leaving too.
	case cancelled != nil:
		return cancelled
	case err != nil:
		return fmt.Errorf("etui: browser screen: %w", err)
	}
	if model.running != "" {
		if _, err := fmt.Fprintf(opts.Out, "Left while %q was running: it may not have finished.\n", model.running); err != nil {
			return fmt.Errorf("etui: write output: %w", err)
		}
	}
	return nil
}

// keepMode puts the terminal's mode back to what it was before f, so that a
// program that leaves it changed does not change what Browse restores.
func keepMode(in *os.File, f func() error) error {
	state, err := term.GetState(in.Fd())
	if err != nil {
		return fmt.Errorf("read the terminal's mode: %w", err)
	}
	defer func() { _ = term.Restore(in.Fd(), state) }()
	return f()
}

// handover is a tea.ExecCommand. The action was given the terminal's files
// already.
type handover struct{ run func() error }

func (h *handover) Run() error        { return h.run() }
func (*handover) SetStdin(io.Reader)  {}
func (*handover) SetStdout(io.Writer) {}
func (*handover) SetStderr(io.Writer) {}
