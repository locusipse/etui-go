//go:build darwin || linux

package etui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func (p *terminal) browse(ctx context.Context, src BrowseSource) <-chan result {
	done := make(chan result, 1)
	go func() {
		done <- result{err: Browse(ctx, src, BrowseOptions{Title: "shelf", In: p.file, Out: p.file})}
	}()
	return done
}

// finishBrowse is finish with a look for the browser's own goroutines.
func (p *terminal) finishBrowse(done <-chan result) (error, string) {
	p.t.Helper()
	r, last := p.finish(done)
	// A goroutine that has said it is done may take a moment to go.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		buf := make([]byte, 1<<20)
		stacks := string(buf[:runtime.Stack(buf, true)])
		if !strings.Contains(stacks, "etui-go.(*tasks)") {
			return r.err, last
		}
		if time.Now().After(end) {
			p.t.Fatalf("goroutines left:\n%s", stacks)
		}
	}
}

// waitAfter waits for want to be written after mark.
func (p *terminal) waitAfter(mark, want string) {
	p.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, rest, ok := strings.Cut(ansi.Strip(p.output()), mark); ok && strings.Contains(rest, want) {
			return
		}
		if time.Now().After(end) {
			p.t.Fatalf("no %q after %q in %q", want, mark, p.output())
		}
	}
}

func TestTerminalBrowse(t *testing.T) {
	p := newTerminal(t)
	done := p.browse(context.Background(), newShelf())
	p.waitFor("about apples")
	p.press("\x1b[B") // down
	p.waitFor("bananas")
	p.press("q")
	if err, _ := p.finishBrowse(done); err != nil {
		t.Error(err)
	}
}

func TestTerminalBrowseCancel(t *testing.T) {
	p := newTerminal(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := p.browse(ctx, newShelf())
	p.waitFor("apple")
	cancel()
	if err, _ := p.finishBrowse(done); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// badError panics when it is made text.
type badError struct{}

func (badError) Error() string { panic("broken\x1b[31m") }

// brittle panics where in says, once the screen is drawn.
type brittle struct {
	*shelf
	in      string
	indexed *atomic.Bool
}

func (b brittle) Index(ctx context.Context) (Index, error) {
	if b.in == "index" && b.indexed.Swap(true) {
		panic("broken")
	}
	ix, err := b.shelf.Index(ctx)
	ix.Actions = []Action{
		{Key: "b", Label: "bad", Run: func(context.Context) (string, error) { return "", badError{} }},
		{Key: "h", Label: "hand", Handover: func(context.Context, *os.File, *os.File) error { return badError{} }},
		{Key: "a", Label: "act", Run: func(context.Context) (string, error) { panic("broken") }},
		{Key: "o", Label: "open", Handover: func(context.Context, *os.File, *os.File) error { panic("broken") }},
	}
	return ix, err
}

func (b brittle) Detail(ctx context.Context, view, id string) (string, error) {
	if b.in == "detail" && id == "b" {
		panic("broken")
	}
	return b.shelf.Detail(ctx, view, id)
}

func TestTerminalBrowsePanic(t *testing.T) {
	for in, key := range map[string]string{"index": "r", "detail": "\x1b[B", "action": "a", "handover": "o", "an action's error": "b", "a handover's error": "h"} {
		t.Run(in, func(t *testing.T) {
			p := newTerminal(t)
			done := p.browse(context.Background(), brittle{newShelf(), in, new(atomic.Bool)})
			p.waitFor("about apples")
			p.press(key)
			err, _ := p.finishBrowse(done)
			if err == nil || !strings.Contains(err.Error(), "the source panicked: broken") {
				t.Errorf("error %v", err)
			}
			if strings.Contains(p.output(), "broken\x1b") || strings.Contains(p.output(), "Caught panic") {
				t.Errorf("written: %q", p.output())
			}
		})
	}
}

func TestTerminalBrowseHandover(t *testing.T) {
	for name, handover := range map[string]func(*terminal) func(context.Context, *os.File, *os.File) error{
		// A program that leaves the terminal raw.
		"program": func(*terminal) func(context.Context, *os.File, *os.File) error {
			return func(ctx context.Context, in, out *os.File) error {
				cmd := exec.CommandContext(ctx, "sh", "-c", "stty raw -echo && echo from-inside")
				cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
				return cmd.Run()
			}
		},
		"run screen": func(p *terminal) func(context.Context, *os.File, *os.File) error {
			return func(ctx context.Context, in, out *os.File) error {
				src := newLiveSource()
				src.events <- Event{Seq: 1, State: Working, Step: "from-inside"}
				_, err := Run(ctx, src, Options{RunID: "r-9", In: in, Out: out})
				return err
			}
		},
		"browser": func(p *terminal) func(context.Context, *os.File, *os.File) error {
			return func(ctx context.Context, in, out *os.File) error {
				src := newShelf()
				src.set("v/", Item{ID: "z", Title: "from-inside"})
				return Browse(ctx, src, BrowseOptions{In: in, Out: out})
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTerminal(t)
			src := newShelf()
			src.index.Actions = []Action{{Key: "o", Label: "open", Handover: handover(p)}}
			done := p.browse(context.Background(), src)
			p.waitFor("about apples")
			p.press("o")
			p.waitFor("from-inside")
			if name != "program" {
				time.Sleep(100 * time.Millisecond)
				p.press("q")
			}
			// Drawn whole again, on the alternate screen.
			p.waitAfter("from-inside", "about apples")
			time.Sleep(armDelay + 100*time.Millisecond)
			p.press("q")
			if err, _ := p.finishBrowse(done); err != nil {
				t.Error(err)
			}
		})
	}
}

// keepSignal keeps a signal from ending the test when nothing else takes it.
func keepSignal(t *testing.T, sig os.Signal) {
	caught := make(chan os.Signal, 8)
	signal.Notify(caught, sig)
	t.Cleanup(func() { signal.Stop(caught) })
}

func TestTerminalBrowseSignalLeaves(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			keepSignal(t, sig)
			p := newTerminal(t)
			done := p.browse(context.Background(), newShelf())
			p.waitFor("about apples")
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			if err, _ := p.finishBrowse(done); err != nil {
				t.Error(err)
			}
		})
	}
}

// Ctrl-C in a program that has the terminal also interrupts this process, which
// may notice only once the program has ended.
func TestTerminalBrowseInterruptOfAHandover(t *testing.T) {
	keepSignal(t, syscall.SIGINT)
	p := newTerminal(t)
	src := newShelf()
	src.index.Actions = []Action{{Key: "o", Label: "open", Handover: func(_ context.Context, _, out *os.File) error {
		_, _ = out.WriteString("from-inside")
		return syscall.Kill(os.Getpid(), syscall.SIGINT)
	}}}
	done := p.browse(context.Background(), src)
	p.waitFor("about apples")
	for range 5 {
		p.press("o")
		p.waitAfter("from-inside", "about apples")
		time.Sleep(armDelay + 100*time.Millisecond)
	}
	select {
	case r := <-done:
		t.Fatalf("the screen ended: %v", r.err)
	default:
	}
	p.press("q")
	if err, _ := p.finishBrowse(done); err != nil {
		t.Error(err)
	}
	if n := strings.Count(p.output(), "from-inside"); n != 5 {
		t.Errorf("%d handovers, want 5", n)
	}
}

func TestTerminalBrowseLeaveWhileAnActionRuns(t *testing.T) {
	p := newTerminal(t)
	src := newShelf()
	src.index.Actions = []Action{{Key: "a", Label: "wait", Run: func(ctx context.Context) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}}}
	done := p.browse(context.Background(), src)
	p.waitFor("about apples")
	p.press("a")
	p.waitFor("running: wait")
	p.press("q")
	err, last := p.finishBrowse(done)
	if err != nil || !strings.Contains(last, `Left while "wait" was running`) {
		t.Errorf("%v, left on the terminal: %q", err, last)
	}
}

func TestBrowseNeedsATerminal(t *testing.T) {
	check := func(t *testing.T, p *terminal, opts BrowseOptions) {
		var out strings.Builder
		in := strings.NewReader("q")
		if opts.In == nil {
			opts.In = in
		}
		if opts.Out == nil {
			opts.Out = &out
		}
		src := newShelf()
		if err := Browse(context.Background(), src, opts); !errors.Is(err, ErrNoTerminal) {
			t.Errorf("error %v", err)
		}
		if out.Len() != 0 || in.Len() != 1 || len(src.calls) != 0 {
			t.Error("something was read or written")
		}
	}
	p := newTerminal(t)
	t.Run("no input", func(t *testing.T) { check(t, p, BrowseOptions{Out: p.file}) })
	t.Run("no output", func(t *testing.T) { check(t, p, BrowseOptions{In: p.file}) })
	t.Run("dumb", func(t *testing.T) {
		t.Setenv("TERM", "dumb")
		check(t, p, BrowseOptions{In: p.file, Out: p.file})
	})
	if p.output() != "" {
		t.Errorf("written: %q", p.output())
	}
}
