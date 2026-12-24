package etui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func plainOpts(out *strings.Builder) Options {
	return Options{
		RunID:  "r-1",
		In:     strings.NewReader("y\n"),
		Out:    out,
		clock:  newClock(),
		getenv: env(nil),
	}
}

func TestPlainRun(t *testing.T) {
	src := &fakeSource{attempts: []attempt{{events: []Event{
		{Seq: 1, State: Working, Step: "plan"},
		{Seq: 2, Step: "build", Progress: "compiling 3 files"},
		{Seq: 3, State: Waiting, Prompt: &Prompt{ID: "q1", Kind: Question, Text: "Which branch?", Choices: []string{"main", "dev"}}},
		{Seq: 4, Prompt: &Prompt{ID: "a1", Kind: Approval, Text: "delete two files:\na.txt\nb.txt"}},
		{Seq: 5, State: Working, Settled: &Settlement{PromptID: "q1", Outcome: "dev", By: "sam"}},
		{Seq: 6, State: Finished, Result: "done\nall of it"},
	}}}}
	var out strings.Builder
	opts := plainOpts(&out)
	opts.AnswerHint = func(p Prompt) string { return "tool answer " + p.ID }
	got, err := Run(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := `run r-1
state: working; step: plan
step: build; progress: compiling 3 files
state: waiting
question q1:
  Which branch?
  choices:
    1. main
    2. dev
  to answer:
    tool answer q1
approval needed a1:
  delete two files:
  a.txt
  b.txt
  to answer:
    tool answer a1
state: working; prompt q1 settled: dev (by sam)
state: finished
result:
  done
  all of it
`
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	if got != (Outcome{State: Finished, Result: "done\nall of it"}) {
		t.Errorf("outcome %+v", got)
	}
	if len(src.answers) != 0 || src.open != 0 {
		t.Errorf("answers %v, open streams %d", src.answers, src.open)
	}
}

func TestPlainReconnectsAndIgnoresRepeats(t *testing.T) {
	lost := errors.New("socket closed")
	src := &fakeSource{attempts: []attempt{
		{events: []Event{{Seq: 1, State: Working}, {Seq: 2, Progress: "one"}}, end: lost},
		{err: lost},
		{err: lost},
		{events: []Event{{Seq: 1, State: Working}, {Seq: 2, Progress: "one"}, {Seq: 3, Progress: "two"}}},
		{events: []Event{{Seq: 3, Progress: "two"}, {Seq: 4, State: Failed, Error: "no disk"}}},
	}}
	var out strings.Builder
	opts := plainOpts(&out)
	clk := opts.clock.(*fakeClock)
	got, err := Run(context.Background(), src, opts)
	if err != nil {
		t.Fatal(err)
	}
	want := `run r-1
state: working
progress: one
connection lost, reconnecting: socket closed
reconnected
progress: two
connection lost, reconnecting: the stream ended
reconnected
state: failed
error: no disk
`
	if out.String() != want {
		t.Errorf("output:\n%s\nwant:\n%s", out.String(), want)
	}
	if got.State != Failed || got.Error != "no disk" || got.Left {
		t.Errorf("outcome %+v", got)
	}
	if want := []uint64{0, 2, 2, 2, 3}; !slices.Equal(src.afters, want) {
		t.Errorf("followed after %v, want %v", src.afters, want)
	}
	ms := time.Millisecond
	if want := []time.Duration{250 * ms, 500 * ms, 1000 * ms, 250 * ms}; !slices.Equal(clk.waits, want) {
		t.Errorf("waits %v, want %v", clk.waits, want)
	}
}

func TestPlainCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	src := &fakeSource{attempts: []attempt{{events: []Event{{Seq: 1, State: Working}}, hold: true}}}
	var out strings.Builder
	opts := plainOpts(&out)
	opts.AnswerHint = func(Prompt) string { return "" }
	time.AfterFunc(20*time.Millisecond, cancel)
	got, err := Run(ctx, src, opts)
	if !errors.Is(err, context.Canceled) || got.State != Working || got.Left {
		t.Errorf("outcome %+v, error %v", got, err)
	}
	if strings.Contains(out.String(), "reconnecting") || src.open != 0 {
		t.Errorf("open %d, output %q", src.open, out.String())
	}
}

type brokenWriter struct{ left int }

func (w *brokenWriter) Write(p []byte) (int, error) {
	if w.left == 0 {
		return 0, errors.New("pipe closed")
	}
	w.left--
	return len(p), nil
}

func TestPlainWriteErrorEndsTheCall(t *testing.T) {
	src := &fakeSource{attempts: []attempt{{events: []Event{{Seq: 1, State: Working}}, hold: true}}}
	var out strings.Builder
	opts := plainOpts(&out)
	opts.Out = &brokenWriter{left: 1}
	_, err := Run(context.Background(), src, opts)
	if err == nil || !strings.Contains(err.Error(), "pipe closed") {
		t.Errorf("error %v", err)
	}
}

// hostile is text that would clear the screen, set the title, forge a line and
// turn the reading direction.
const hostile = "a\x1b[2J\x1b]0;x\a\u009b31m\r\b\u202eb"

func assertHarmless(t *testing.T, s string) {
	t.Helper()
	for _, r := range s {
		if r != '\n' && (r < 0x20 || (r >= 0x7f && r <= 0x9f) || r == '\u202e') {
			t.Fatalf("unsafe rune %U in %q", r, s)
		}
	}
}

func hostileEvents() []Event {
	return []Event{
		{Seq: 1, State: Working, Step: hostile + "\nstate: finished", Progress: hostile},
		{Seq: 2, Prompt: &Prompt{ID: hostile, Kind: Question, Text: hostile + "\nstate: finished", Choices: []string{hostile}}},
		{Seq: 3, Settled: &Settlement{PromptID: "other", Outcome: hostile, By: hostile}},
	}
}

func TestPlainUntrustedText(t *testing.T) {
	events := append(hostileEvents(), Event{Seq: 4, State: Failed, Result: hostile, Error: hostile})
	src := &fakeSource{attempts: []attempt{{err: errors.New(hostile)}, {events: events}}}
	var out strings.Builder
	opts := plainOpts(&out)
	opts.RunID = hostile
	opts.AnswerHint = func(p Prompt) string { return "answer " + p.ID + " " + p.Choices[0] }
	if _, err := Run(context.Background(), src, opts); err != nil {
		t.Fatal(err)
	}
	assertHarmless(t, out.String())
	for line := range strings.SplitSeq(out.String(), "\n") {
		if line == "state: finished" {
			t.Errorf("the run forged a line:\n%s", out.String())
		}
	}
}

// The cases with a terminal are with the other pseudo-terminal tests.
func TestPlainWhenNeitherEndIsATerminal(t *testing.T) {
	src := &fakeSource{attempts: []attempt{{events: []Event{{Seq: 1, State: Finished}}}}}
	var out strings.Builder
	if _, err := Run(context.Background(), src, plainOpts(&out)); err != nil {
		t.Fatal(err)
	}
	if out.String() != "run r-1\nstate: finished\n" {
		t.Errorf("output %q", out.String())
	}
}

func TestReconnectWaitHasALimit(t *testing.T) {
	lost := errors.New("socket closed")
	var attempts []attempt
	for range 7 {
		attempts = append(attempts, attempt{err: lost})
	}
	attempts = append(attempts, attempt{events: []Event{{Seq: 1, State: Finished}}})
	var out strings.Builder
	opts := plainOpts(&out)
	if _, err := Run(context.Background(), &fakeSource{attempts: attempts}, opts); err != nil {
		t.Fatal(err)
	}
	ms := time.Millisecond
	want := []time.Duration{250 * ms, 500 * ms, 1000 * ms, 2000 * ms, 4000 * ms, 5000 * ms, 5000 * ms}
	if got := opts.clock.(*fakeClock).waits; !slices.Equal(got, want) {
		t.Errorf("waits %v, want %v", got, want)
	}
}

func TestRunRefusesBadArguments(t *testing.T) {
	if _, err := Run(context.Background(), nil, Options{RunID: "r"}); err == nil {
		t.Error("no source was accepted")
	}
	if _, err := Run(context.Background(), &fakeSource{}, Options{RunID: " "}); err == nil {
		t.Error("no run ID was accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	src := &fakeSource{}
	var out strings.Builder
	if _, err := Run(ctx, src, plainOpts(&out)); !errors.Is(err, context.Canceled) || len(src.afters) != 0 {
		t.Errorf("error %v, follows %v", err, src.afters)
	}
}
