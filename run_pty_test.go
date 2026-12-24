//go:build darwin || linux

package etui

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"

	"github.com/locusipse/etui-go/internal/look"
)

const leaveAltScreen = "\x1b[?1049l"

func ioctl(t *testing.T, f *os.File, request uintptr, arg unsafe.Pointer) {
	t.Helper()
	conn, err := f.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var errno syscall.Errno
	if err := conn.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, fd, request, uintptr(arg))
	}); err != nil {
		t.Fatal(err)
	}
	if errno != 0 {
		t.Fatal(errno)
	}
}

// terminal is a pseudo-terminal of 80 by 24 and what has been written to it.
type terminal struct {
	t            *testing.T
	master, file *os.File
	before       *term.State
	read         chan struct{}

	mu  sync.Mutex
	out strings.Builder
}

func newTerminal(t *testing.T) *terminal {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	master, slave := openPTY(t)
	size := struct{ rows, cols, x, y uint16 }{rows: 24, cols: 80}
	ioctl(t, master, syscall.TIOCSWINSZ, unsafe.Pointer(&size))
	before, err := term.GetState(slave.Fd())
	if err != nil {
		t.Fatal(err)
	}
	p := &terminal{t: t, master: master, file: slave, before: before, read: make(chan struct{})}
	go func() {
		defer close(p.read)
		buf := make([]byte, 4096)
		for {
			n, err := master.Read(buf)
			p.mu.Lock()
			p.out.Write(buf[:n])
			p.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = slave.Close()
		<-p.read
		_ = master.Close()
	})
	return p
}

func (p *terminal) output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.String()
}

func (p *terminal) waitFor(s string) {
	p.t.Helper()
	for end := time.Now().Add(10 * time.Second); !strings.Contains(ansi.Strip(p.output()), s); {
		if time.Now().After(end) {
			p.t.Fatalf("no %q in %q", s, p.output())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (p *terminal) press(s string) {
	p.t.Helper()
	if _, err := p.master.WriteString(s); err != nil {
		p.t.Fatal(err)
	}
}

type result struct {
	outcome Outcome
	err     error
}

func (p *terminal) run(ctx context.Context, src Source) <-chan result {
	done := make(chan result, 1)
	go func() {
		o, err := Run(ctx, src, Options{RunID: "r-1", In: p.file, Out: p.file})
		done <- result{o, err}
	}()
	return done
}

// finish waits for Run and checks what it left behind: the terminal as it was
// and no goroutine.
func (p *terminal) finish(done <-chan result) (result, string) {
	p.t.Helper()
	var r result
	select {
	case r = <-done:
	case <-time.After(10 * time.Second):
		p.t.Fatalf("Run did not return: %q", p.output())
	}
	after, err := term.GetState(p.file.Fd())
	if err != nil {
		p.t.Fatal(err)
	}
	if !reflect.DeepEqual(p.before, after) {
		p.t.Errorf("terminal mode not restored: %+v, was %+v", after, p.before)
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		buf := make([]byte, 1<<20)
		stacks := string(buf[:runtime.Stack(buf, true)])
		leaked := strings.Contains(stacks, "charm.land/") ||
			strings.Contains(stacks, "etui-go.follow") ||
			strings.Contains(stacks, "etui-go.runScreen")
		if !leaked {
			break
		}
		if time.Now().After(end) {
			p.t.Fatalf("goroutines left:\n%s", stacks)
		}
	}
	// A mark written after Run returned shows that all its output was read.
	if _, err := p.file.WriteString("<end>"); err != nil {
		p.t.Fatal(err)
	}
	p.waitFor("<end>")
	out := p.output()
	_, last, ok := cutLast(out, leaveAltScreen)
	if !ok {
		p.t.Fatalf("the alternate screen was not left: %q", out)
	}
	return r, ansi.Strip(last)
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// liveSource is a run whose events the test sends.
type liveSource struct {
	events  chan Event
	answers chan Answer
}

func newLiveSource() *liveSource {
	return &liveSource{events: make(chan Event, 10), answers: make(chan Answer, 10)}
}

func (s *liveSource) Follow(context.Context, uint64) (Stream, error) { return s, nil }
func (s *liveSource) Close() error                                   { return nil }

func (s *liveSource) Next(ctx context.Context) (Event, error) {
	select {
	case ev := <-s.events:
		return ev, nil
	case <-ctx.Done():
		return Event{}, ctx.Err()
	}
}

func (s *liveSource) Answer(_ context.Context, a Answer) error {
	s.answers <- a
	return nil
}

func TestTerminalApproval(t *testing.T) {
	p := newTerminal(t)
	src := newLiveSource()
	src.events <- Event{Seq: 1, State: Waiting, Prompt: &Prompt{ID: "a1", Kind: Approval, Text: "deploy"}}
	done := p.run(context.Background(), src)
	p.waitFor("deploy")
	time.Sleep(armDelay + 100*time.Millisecond)
	p.press("a")
	p.waitFor("optional")
	p.press("\r")
	p.waitFor("Press")
	p.press("y")
	select {
	case a := <-src.answers:
		if a != (Answer{PromptID: "a1", Decision: Approve}) {
			t.Errorf("answer %+v", a)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no answer: %q", p.output())
	}
	src.events <- Event{Seq: 2, State: Finished, Result: "shipped"}
	r, last := p.finish(done)
	if r.err != nil || r.outcome.State != Finished || r.outcome.Left {
		t.Errorf("result %+v", r)
	}
	if !strings.Contains(last, "run r-1 finished") || !strings.Contains(last, "result: shipped") {
		t.Errorf("left on the terminal: %q", last)
	}
}

func TestTerminalLeave(t *testing.T) {
	for name, key := range map[string]string{"q": "q", "ctrl+c": "\x03"} {
		t.Run(name, func(t *testing.T) {
			p := newTerminal(t)
			src := newLiveSource()
			src.events <- Event{Seq: 1, State: Working, Step: "compile"}
			done := p.run(context.Background(), src)
			p.waitFor("compile")
			p.press(key)
			r, last := p.finish(done)
			if r.err != nil || !r.outcome.Left || r.outcome.State != Working {
				t.Errorf("result %+v", r)
			}
			if !strings.HasSuffix(strings.TrimRight(strings.TrimSuffix(last, "<end>"), "\r\n"), "Run r-1 goes on.") {
				t.Errorf("left on the terminal: %q", last)
			}
		})
	}
}

func TestTerminalCancel(t *testing.T) {
	p := newTerminal(t)
	src := newLiveSource()
	src.events <- Event{Seq: 1, State: Working, Step: "compile"}
	ctx, cancel := context.WithCancel(context.Background())
	done := p.run(ctx, src)
	p.waitFor("compile")
	cancel()
	r, _ := p.finish(done)
	if !errors.Is(r.err, context.Canceled) || r.outcome.Left {
		t.Errorf("result %+v", r)
	}
}

type panicSource struct {
	*liveSource
	in string
}

func (s panicSource) Follow(context.Context, uint64) (Stream, error) { return s, nil }

func (s panicSource) Next(ctx context.Context) (Event, error) {
	ev, err := s.liveSource.Next(ctx)
	if s.in == "next" {
		panic("broken source")
	}
	return ev, err
}

func (s panicSource) Answer(context.Context, Answer) error { panic("broken answer") }

func TestTerminalPanic(t *testing.T) {
	for _, in := range []string{"next", "answer"} {
		t.Run(in, func(t *testing.T) {
			p := newTerminal(t)
			src := panicSource{newLiveSource(), in}
			done := p.run(context.Background(), src)
			p.waitFor("connecting")
			src.events <- Event{Seq: 1, Prompt: &Prompt{ID: "q", Kind: Question, Text: "name", Choices: []string{"x"}}}
			if in == "answer" {
				p.waitFor("Choose")
				time.Sleep(armDelay + 100*time.Millisecond)
				p.press("1\r")
			}
			r, _ := p.finish(done)
			if r.err == nil || !strings.Contains(r.err.Error(), "the source panicked: broken "+map[string]string{"next": "source", "answer": "answer"}[in]) {
				t.Errorf("error %v", r.err)
			}
		})
	}
}

func TestTerminalKeysTypedBeforeTheRunScreen(t *testing.T) {
	p := newTerminal(t)
	src := newLiveSource()
	// Typed while the terminal still belonged to whoever ran before.
	p.press("a\ry")
	src.events <- Event{Seq: 1, State: Waiting, Prompt: &Prompt{ID: "a1", Kind: Approval, Text: "deploy"}}
	done := p.run(context.Background(), src)
	p.waitFor("deploy")
	p.press("a\ry") // and as the prompt appears
	time.Sleep(armDelay + 100*time.Millisecond)
	p.press("\ry")
	time.Sleep(100 * time.Millisecond)
	p.press("\x03")
	p.finish(done)
	if len(src.answers) != 0 {
		t.Errorf("answered %+v", <-src.answers)
	}
}

func TestTerminalSignalLeaves(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(sig.String(), func(t *testing.T) {
			// Keeps the signal from ending the test when nothing else takes it.
			caught := make(chan os.Signal, 8)
			signal.Notify(caught, sig)
			defer signal.Stop(caught)
			p := newTerminal(t)
			src := newLiveSource()
			src.events <- Event{Seq: 1, State: Working, Step: "compile"}
			done := p.run(context.Background(), src)
			p.waitFor("compile")
			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatal(err)
			}
			r, last := p.finish(done)
			if r.err != nil || !r.outcome.Left || !strings.Contains(last, "Run r-1 goes on.") {
				t.Errorf("result %+v, left %q", r, last)
			}
		})
	}
}

// slowSource takes an answer and returns only when its context ends.
type slowSource struct{ *liveSource }

func (s slowSource) Follow(context.Context, uint64) (Stream, error) { return s, nil }

func (s slowSource) Answer(ctx context.Context, a Answer) error {
	s.answers <- a
	<-ctx.Done()
	return ctx.Err()
}

func TestTerminalLeaveWhileSending(t *testing.T) {
	p := newTerminal(t)
	src := slowSource{newLiveSource()}
	src.events <- Event{Seq: 1, Prompt: &Prompt{ID: "q", Kind: Question, Text: "name"}}
	done := p.run(context.Background(), src)
	p.waitFor("Your answer")
	time.Sleep(armDelay + 100*time.Millisecond)
	p.press("x\r")
	<-src.answers
	p.press("q")
	r, last := p.finish(done)
	if r.err != nil || !r.outcome.Left || !strings.Contains(last, "may not have arrived") {
		t.Errorf("result %+v, left %q", r, last)
	}
}

func TestTerminalSignalWhileSending(t *testing.T) {
	p := newTerminal(t)
	src := slowSource{newLiveSource()}
	src.events <- Event{Seq: 1, Prompt: &Prompt{ID: "q", Kind: Question, Text: "name"}}
	done := p.run(context.Background(), src)
	p.waitFor("Your answer")
	time.Sleep(armDelay + 100*time.Millisecond)
	p.press("x\r")
	<-src.answers
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	r, last := p.finish(done)
	if r.err != nil || !r.outcome.Left || !strings.Contains(last, "may not have arrived") {
		t.Errorf("result %+v, left %q", r, last)
	}
}

func TestTerminalUntrustedText(t *testing.T) {
	p := newTerminal(t)
	src := newLiveSource()
	for _, ev := range hostileEvents() {
		src.events <- ev
	}
	done := p.run(context.Background(), src)
	p.waitFor("finished")
	src.events <- Event{Seq: 9, State: Failed, Result: hostile, Error: hostile}
	_, last := p.finish(done)
	for _, bad := range []string{"\x1b[2J\x1b]0;", "\x1b]0;x", "\u009b", "\u202e", "\a", "\x1b[31m"} {
		if strings.Contains(p.output(), bad) {
			t.Errorf("%q reached the terminal", bad)
		}
	}
	assertHarmless(t, strings.ReplaceAll(last, "\r", ""))
}

func TestTerminalIsNeededAtBothEnds(t *testing.T) {
	for name, tc := range map[string]struct {
		term    string
		in, out bool // which ends are the terminal
	}{
		"dumb":          {"dumb", true, true},
		"input is one":  {"xterm-256color", true, false},
		"output is one": {"xterm-256color", false, true},
	} {
		t.Run(name, func(t *testing.T) {
			p := newTerminal(t)
			t.Setenv("TERM", tc.term)
			var buf strings.Builder
			opts := Options{RunID: "r-1", In: strings.NewReader(""), Out: &buf}
			if tc.in {
				opts.In = p.file
			}
			if tc.out {
				opts.Out = p.file
			}
			src := newLiveSource()
			src.events <- Event{Seq: 1, State: Finished}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if _, err := Run(ctx, src, opts); err != nil {
				t.Fatal(err)
			}
			if _, err := p.file.WriteString("<end>"); err != nil {
				t.Fatal(err)
			}
			p.waitFor("<end>")
			out := buf.String() + strings.TrimSuffix(p.output(), "<end>")
			if got := strings.ReplaceAll(out, "\r\n", "\n"); got != "run r-1\nstate: finished\n" {
				t.Errorf("output %q", got)
			}
		})
	}
}

func TestTerminalIndicatorMoves(t *testing.T) {
	p := newTerminal(t)
	src := newLiveSource()
	src.events <- Event{Seq: 1, State: Working}
	done := p.run(context.Background(), src)
	for _, frame := range look.Spinner[:3] {
		p.waitFor(frame)
	}
	p.press("q")
	p.finish(done)
}

// deadlineSource reports how long each answer is given.
type deadlineSource struct {
	*liveSource
	left chan time.Duration
}

func (s deadlineSource) Follow(context.Context, uint64) (Stream, error) { return s, nil }

func (s deadlineSource) Answer(ctx context.Context, _ Answer) error {
	var left time.Duration
	if end, ok := ctx.Deadline(); ok {
		left = time.Until(end)
	}
	s.left <- left
	return nil
}

// lingerSource returns from its blocking calls a while after their context
// ends.
type lingerSource struct {
	*liveSource
	calls, returned atomic.Int32
}

func (s *lingerSource) Follow(context.Context, uint64) (Stream, error) { return s, nil }

func (s *lingerSource) linger(ctx context.Context) {
	<-ctx.Done()
	time.Sleep(200 * time.Millisecond)
	s.returned.Add(1)
}

func (s *lingerSource) Next(ctx context.Context) (Event, error) {
	select {
	case ev := <-s.events:
		return ev, nil
	default:
	}
	s.calls.Add(1)
	s.linger(ctx)
	return Event{}, ctx.Err()
}

func (s *lingerSource) Answer(ctx context.Context, a Answer) error {
	s.calls.Add(1)
	s.answers <- a
	s.linger(ctx)
	return ctx.Err()
}

func answerQuestion(p *terminal) {
	p.waitFor("Your answer")
	time.Sleep(armDelay + 100*time.Millisecond)
	p.press("x\r")
}

func TestTerminalAnswerHasADeadline(t *testing.T) {
	p := newTerminal(t)
	src := deadlineSource{newLiveSource(), make(chan time.Duration, 1)}
	src.events <- Event{Seq: 1, Prompt: &Prompt{ID: "q", Kind: Question, Text: "name"}}
	done := p.run(context.Background(), src)
	answerQuestion(p)
	select {
	case left := <-src.left:
		if left <= answerTimeout-5*time.Second || left > answerTimeout {
			t.Errorf("the answer was given %v", left)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no answer: %q", p.output())
	}
	p.press("\x03")
	p.finish(done)
}

func TestTerminalRunWaitsForTheSource(t *testing.T) {
	p := newTerminal(t)
	src := &lingerSource{liveSource: newLiveSource()}
	src.events <- Event{Seq: 1, Prompt: &Prompt{ID: "q", Kind: Question, Text: "name"}}
	done := p.run(context.Background(), src)
	answerQuestion(p)
	<-src.answers
	p.press("\x03")
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("Run did not return: %q", p.output())
	}
	if calls, returned := src.calls.Load(), src.returned.Load(); calls != 2 || returned != calls {
		t.Errorf("%d of %d calls had returned", returned, calls)
	}
}
