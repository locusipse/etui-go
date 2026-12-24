package etui_test

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	etui "github.com/locusipse/etui-go"
)

// recorded is a run that has already happened. A real source reads the events
// as the run produces them.
type recorded []etui.Event

func (r recorded) Follow(_ context.Context, after uint64) (etui.Stream, error) {
	for len(r) > 0 && r[0].Seq <= after {
		r = r[1:]
	}
	return &stream{events: r}, nil
}

func (recorded) Answer(context.Context, etui.Answer) error { return nil }

type stream struct{ events recorded }

func (s *stream) Next(context.Context) (etui.Event, error) {
	if len(s.events) == 0 {
		return etui.Event{}, io.EOF
	}
	ev := s.events[0]
	s.events = s.events[1:]
	return ev, nil
}

func (*stream) Close() error { return nil }

// Run a source outside a terminal. In a terminal, with In and Out left unset,
// the same call draws the run screen.
func ExampleRun() {
	src := recorded{
		{Seq: 1, State: etui.Working, Step: "build"},
		{Seq: 2, Progress: "compiling 3 files"},
		{Seq: 3, State: etui.Waiting, Prompt: &etui.Prompt{
			ID: "p1", Kind: etui.Approval, Text: "publish version 1.4.0",
		}},
		{Seq: 4, State: etui.Working, Settled: &etui.Settlement{PromptID: "p1", Outcome: "approve", By: "sam"}},
		{Seq: 5, State: etui.Finished, Result: "published"},
	}
	outcome, err := etui.Run(context.Background(), src, etui.Options{
		RunID: "r-42",
		In:    strings.NewReader(""), // not a terminal
		Out:   os.Stdout,
		AnswerHint: func(p etui.Prompt) string {
			return "mytool answer r-42 " + p.ID
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	fmt.Println("ended:", outcome.State)
	// Output:
	// run r-42
	// state: working; step: build
	// progress: compiling 3 files
	// state: waiting
	// approval needed p1:
	//   publish version 1.4.0
	//   to answer:
	//     mytool answer r-42 p1
	// state: working; prompt p1 settled: approve (by sam)
	// state: finished
	// result: published
	// ended: finished
}
