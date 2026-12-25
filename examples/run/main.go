// Command run shows the run screen on a run that is made up: it asks a
// question and an approval, and nothing is published.
//
//	go run ./examples/run          # the run screen
//	go run ./examples/run | cat    # plain lines
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	etui "github.com/locusipse/etui-go"
)

// release is the made-up run. A real source reads the events of a run that
// goes on somewhere else, and sends the answers there.
type release struct {
	patience time.Duration // how long a prompt waits before "sam" settles it

	mu     sync.Mutex
	events []etui.Event
	more   chan struct{} // closed when an event is added
	open   string        // the prompt that waits
	answer chan etui.Answer
}

func newRelease(patience time.Duration) *release {
	return &release{patience: patience, more: make(chan struct{}), answer: make(chan etui.Answer, 1)}
}

func (r *release) add(ev etui.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	ev.Seq = uint64(len(r.events) + 1)
	r.events = append(r.events, ev)
	close(r.more)
	r.more = make(chan struct{})
}

// ask opens a prompt and waits for its answer.
func (r *release) ask(p etui.Prompt, fallback etui.Answer) etui.Answer {
	r.mu.Lock()
	r.open = p.ID
	r.mu.Unlock()
	r.add(etui.Event{State: etui.Waiting, Prompt: &p})
	a, by := fallback, "sam"
	select {
	case a = <-r.answer:
		by = "you"
	case <-time.After(r.patience):
		r.mu.Lock()
		if r.open == "" { // an answer came at the last moment
			a, by = <-r.answer, "you"
		}
		r.open = ""
		r.mu.Unlock()
	}
	said := a.Text
	if p.Kind == etui.Approval {
		said = a.Decision.String()
	}
	r.add(etui.Event{State: etui.Working, Settled: &etui.Settlement{PromptID: p.ID, Outcome: said, By: by}})
	return a
}

func (r *release) work() {
	r.add(etui.Event{State: etui.Working, Step: "build"})
	for i := range 3 {
		time.Sleep(400 * time.Millisecond)
		r.add(etui.Event{Progress: fmt.Sprintf("compiled %d of 3 files", i+1)})
	}
	where := r.ask(etui.Prompt{ID: "channel", Kind: etui.Question, Text: "Which channel?", Choices: []string{"beta", "stable"}},
		etui.Answer{Text: "beta"})
	r.add(etui.Event{Step: "publish"})
	d := r.ask(etui.Prompt{ID: "publish", Kind: etui.Approval, Text: "Publish version 1.4.0 to " + where.Text + "."},
		etui.Answer{Decision: etui.Approve})
	if d.Decision != etui.Approve {
		r.add(etui.Event{State: etui.Cancelled, Error: "not approved"})
		return
	}
	r.add(etui.Event{State: etui.Finished, Result: "published to " + where.Text + " (not really)"})
}

// Follow opens the events after one that was seen.
func (r *release) Follow(_ context.Context, after uint64) (etui.Stream, error) {
	return &stream{r, after}, nil
}

// Answer takes the answer of the prompt that waits.
func (r *release) Answer(_ context.Context, a etui.Answer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if a.PromptID != r.open {
		return etui.ErrSettled
	}
	r.open = ""
	r.answer <- a
	return nil
}

type stream struct {
	run  *release
	seen uint64
}

func (s *stream) Next(ctx context.Context) (etui.Event, error) {
	for {
		s.run.mu.Lock()
		events, more := s.run.events, s.run.more
		s.run.mu.Unlock()
		if s.seen < uint64(len(events)) {
			s.seen++
			return events[s.seen-1], nil
		}
		select {
		case <-more:
		case <-ctx.Done():
			return etui.Event{}, ctx.Err()
		}
	}
}

func (*stream) Close() error { return nil }

func main() {
	patience := flag.Duration("patience", 30*time.Second, "how long a prompt waits for you")
	flag.Parse()
	run := newRelease(*patience)
	go run.work()
	outcome, err := etui.Run(context.Background(), run, etui.Options{
		RunID:      "r-42",
		AnswerHint: func(p etui.Prompt) string { return "(this example has no command that answers " + p.ID + ")" },
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if outcome.State == etui.Failed || outcome.State == etui.Cancelled {
		os.Exit(1)
	}
}
