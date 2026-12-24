package etui

import (
	"context"
	"errors"
)

// State is the state of a run. The zero value means "no change" in an [Event]
// and "not known yet" in an [Outcome].
type State int

// The states of a run.
const (
	Working State = iota + 1
	Waiting
	Finished
	Failed
	Cancelled
)

// String returns the state's name in lower case.
func (s State) String() string {
	switch s {
	case Working:
		return "working"
	case Waiting:
		return "waiting"
	case Finished:
		return "finished"
	case Failed:
		return "failed"
	case Cancelled:
		return "cancelled"
	}
	return "unknown"
}

// Final reports whether a run in this state has ended.
func (s State) Final() bool {
	return s == Finished || s == Failed || s == Cancelled
}

// PromptKind says what a prompt asks for.
type PromptKind int

// The kinds of prompt.
const (
	// Question asks for information: free text, or one of some choices.
	Question PromptKind = iota + 1
	// Approval asks for authority: approve or reject.
	Approval
)

// Prompt is something the run needs an answer to.
type Prompt struct {
	// ID identifies the prompt. It is not reused within a run.
	ID string
	// Kind is Question or Approval. A prompt of another kind is shown and
	// cannot be answered.
	Kind PromptKind
	// Text is what is asked or, for an approval, exactly what is approved.
	Text string
	// Choices are the answers a question allows. A question with no choices
	// takes free text. An approval ignores them.
	Choices []string
}

// Settlement says that a prompt no longer waits for an answer.
type Settlement struct {
	PromptID string
	// Outcome says how it was settled, such as the answer given. Optional.
	Outcome string
	// By says who settled it. Optional.
	By string
}

// Event is one thing that happened to a run. A field with its zero value says
// nothing.
type Event struct {
	// Seq is the event's position in the run's stream. It starts at 1 and
	// increases. An event whose Seq is not above the last one seen is ignored.
	Seq uint64
	// State is the run's new state.
	State State
	// Step is the name of the step the run is on.
	Step string
	// Progress is one line about what the run is doing.
	Progress string
	// Prompt is a prompt that opened.
	Prompt *Prompt
	// Settled is a prompt that was settled, here or elsewhere.
	Settled *Settlement
	// Result is what a finished run produced. It comes with the event that
	// ends the run or before it.
	Result string
	// Error is why a run failed or was cancelled. It comes with the event that
	// ends the run or before it.
	Error string
}

// Decision is the answer to an approval. The zero value is no decision and is
// never sent for an approval.
type Decision int

// The decisions.
const (
	Approve Decision = iota + 1
	Reject
)

// String returns "approve", "reject" or "none".
func (d Decision) String() string {
	switch d {
	case Approve:
		return "approve"
	case Reject:
		return "reject"
	}
	return "none"
}

// Answer is what the person answered to a prompt.
type Answer struct {
	PromptID string
	// Text is the answer to a question: the free text, or the chosen choice as
	// the prompt gave it.
	Text string
	// Decision is the answer to an approval.
	Decision Decision
	// Reason is the optional reason for a decision.
	Reason string
}

// ErrSettled is what [Source.Answer] returns, or wraps, when the prompt was
// already settled by somebody else.
var ErrSettled = errors.New("the prompt is already settled")

// Source is one run, as the program that uses this package sees it.
//
// Its methods and those of its streams must return soon after their context is
// cancelled: [Run] waits for them.
type Source interface {
	// Follow opens the run's events with a Seq above after, oldest first. Run
	// calls it again when a stream breaks, so an error here or from the stream
	// never means that the run failed.
	Follow(ctx context.Context, after uint64) (Stream, error)
	// Answer sends an answer. An error other than ErrSettled means the answer
	// was refused or not delivered: its text is shown and the person may try
	// again. Answer may be called while a stream is being read.
	Answer(ctx context.Context, a Answer) error
}

// Stream is an open stream of a run's events.
type Stream interface {
	// Next waits for the next event. Any error, io.EOF included, ends the
	// stream.
	Next(ctx context.Context) (Event, error)
	// Close releases the stream.
	Close() error
}
