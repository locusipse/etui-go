package etui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/locusipse/etui-go/internal/look"
)

const (
	// A prompt takes keys once it has been shown, and no key has been pressed,
	// for this long. Keys meant for something else then answer nothing.
	armDelay      = 500 * time.Millisecond
	tickEvery     = 100 * time.Millisecond
	answerTimeout = 30 * time.Second
	// An approval not yet read scrolls at most once in this time, so that each
	// page is drawn: Bubble Tea draws up to 60 frames a second.
	drawDelay = 30 * time.Millisecond
)

// Where the answer to the first prompt stands.
type stage int

const (
	choosing   stage = iota // a question's answer, or approve or reject
	reasoning               // the optional reason of a decision
	confirming              // the decision waits for "y"
	sending                 // the answer is on its way
)

// reply is the state of the answer to the first prompt.
type reply struct {
	stage    stage
	input    editor
	decision Decision
	choice   int // -1 while none is chosen
	follow   bool
	scroll   int
	read     bool // the end of the text has been on the screen
	width    int  // cells the text was last wrapped for
	shownAt  time.Time
	movedAt  time.Time // the text last scrolled
	refusal  string
}

// pending is a prompt that waits for an answer.
type pending struct {
	Prompt
	settled *Settlement // settled while our answer was on its way
}

type (
	tickMsg     struct{}
	answeredMsg struct {
		id  string
		err error
	}
)

// screen is the run screen's model. Bubble Tea calls it from one goroutine.
type screen struct {
	id    string
	look  look.Look
	clock clock
	start time.Time
	send  func(Answer) // sends an answer and reports with answeredMsg

	width, height int
	frame         int
	run           progress
	down          string // why the stream is broken; empty while it is not
	prompts       []*pending
	closed        map[string]bool // prompts that will not open again
	reply         reply
	notice        string
	left          bool
	unsure        bool      // left while an answer was on its way
	fieldGone     time.Time // a text field last closed under the person's hands
	view          string
	roomy         bool // the window can show the first prompt
	page          int  // lines of the prompt's text on the screen
}

func newScreen(opts Options, send func(Answer)) *screen {
	return &screen{
		id:     oneLine(opts.RunID),
		look:   look.Look{Colour: opts.getenv("NO_COLOR") == ""},
		clock:  opts.clock,
		start:  opts.Started,
		send:   send,
		closed: map[string]bool{},
		reply:  reply{choice: -1},
	}
}

// Init implements tea.Model.
func (s *screen) Init() tea.Cmd { return nil }

// View implements tea.Model.
func (s *screen) View() tea.View {
	v := tea.NewView(s.view)
	v.AltScreen = true
	return v
}

// Update implements tea.Model.
func (s *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	quit := false
	// Bubble Tea passes on what was typed until it has quit. Nothing typed
	// after leaving, or after the run ended, may answer anything.
	over := s.left || s.run.state.Final()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = msg.Width, msg.Height
	case tickMsg:
		s.frame++
	case link:
		s.down = ""
		if !msg.up {
			s.down = cause(msg.err)
		}
	case Event:
		s.event(msg)
		quit = s.run.state.Final()
	case answeredMsg:
		s.answered(msg)
	case tea.PasteMsg:
		if !over && s.ready() && s.typing() {
			s.reply.input.insert(msg.Content)
		}
	case tea.KeyPressMsg:
		if !over {
			quit = s.key(msg)
		}
	}
	s.view = s.compose()
	if quit {
		return s, tea.Quit
	}
	return s, nil
}

func (s *screen) front() *pending {
	if len(s.prompts) == 0 {
		return nil
	}
	return s.prompts[0]
}

func (s *screen) event(ev Event) {
	s.run.apply(ev)
	if p := ev.Prompt; p != nil && p.ID != "" && !s.closed[p.ID] && s.find(p.ID) < 0 {
		c := *p
		c.Choices = append([]string(nil), p.Choices...)
		if c.Kind != Question {
			c.Choices = nil
		}
		s.prompts = append(s.prompts, &pending{Prompt: c})
		if len(s.prompts) == 1 {
			s.fresh()
		}
	}
	if st := ev.Settled; st != nil {
		i := s.find(st.PromptID)
		switch {
		case i < 0:
			s.closed[st.PromptID] = true
		case i == 0 && s.reply.stage == sending:
			c := *st
			s.prompts[0].settled = &c // our answer's reply says who won
		default:
			s.note("Settled elsewhere: " + settledBy(st))
			s.drop(i)
		}
	}
}

func (s *screen) find(id string) int {
	for i, p := range s.prompts {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func (s *screen) drop(i int) {
	if i == 0 && s.typing() {
		s.fieldGone = s.clock.Now()
	}
	s.closed[s.prompts[i].ID] = true
	s.prompts = append(s.prompts[:i], s.prompts[i+1:]...)
	if i == 0 {
		s.fresh()
	}
}

// fresh starts the reply to a prompt that has just become the first.
func (s *screen) fresh() {
	s.reply = reply{choice: -1}
	s.roomy = false
}

func (s *screen) note(n string) {
	s.notice = oneLine(n)
}

func (s *screen) answered(msg answeredMsg) {
	p := s.front()
	if p == nil || p.ID != msg.id || s.reply.stage != sending {
		return
	}
	switch {
	case msg.err == nil:
		s.note("Answer sent for prompt " + p.ID + ".")
		s.drop(0)
	case errors.Is(msg.err, ErrSettled) || p.settled != nil:
		by := "prompt " + p.ID
		if p.settled != nil {
			by = settledBy(p.settled)
		}
		if errors.Is(msg.err, ErrSettled) {
			s.note("Settled elsewhere, your answer was not used: " + by)
		} else { // the answer may have arrived although sending it failed
			s.note("Settled: " + by)
		}
		s.drop(0)
	default:
		s.reply.stage = choosing
		s.reply.refusal = oneLine(msg.err.Error())
		if s.reply.refusal == "" {
			s.reply.refusal = "no reason given"
		}
		s.reply.shownAt = s.clock.Now()
	}
}

// typing reports whether keys go into a text field.
func (s *screen) typing() bool {
	p := s.front()
	if p == nil || !s.roomy {
		return false
	}
	return s.reply.stage == reasoning ||
		(s.reply.stage == choosing && p.Kind == Question && len(p.Choices) == 0)
}

// ready reports whether the first prompt takes input. Input that comes too
// soon starts the wait again.
func (s *screen) ready() bool {
	if s.front() == nil || !s.roomy || s.reply.stage == sending {
		return false
	}
	now := s.clock.Now()
	if now.Sub(s.reply.shownAt) < armDelay {
		s.reply.shownAt = now
		return false
	}
	return true
}

// key handles a key press and reports whether the person leaves.
func (s *screen) key(k tea.KeyPressMsg) bool {
	name := k.String()
	// A "q" meant for a field that has just gone is not a wish to leave. As
	// for a prompt, each key starts the wait again.
	stray := false
	if now := s.clock.Now(); now.Sub(s.fieldGone) < armDelay {
		s.fieldGone, stray = now, true
	}
	if name == "ctrl+c" || name == "q" && !stray && !s.typing() {
		s.left = true
		s.unsure = s.reply.stage == sending
		return true
	}
	p := s.front()
	if p == nil {
		return false
	}
	// Reading needs no wait. Nothing scrolls while the text is not shown, or
	// an approval could skip lines that were never on the screen.
	switch name {
	case "pgdown", "pgup":
		if s.roomy {
			step := max(s.page, 1)
			if name == "pgup" {
				step = -step
			}
			s.scroll(p, step)
		}
		return false
	case "up", "down":
		if len(p.Choices) == 0 && !s.typing() {
			if s.roomy {
				step := 1
				if name == "up" {
					step = -1
				}
				s.scroll(p, step)
			}
			return false
		}
	}
	if !s.ready() {
		return false
	}
	switch p.Kind {
	case Question:
		s.questionKey(p, k)
	case Approval:
		s.approvalKey(p, k)
	}
	return false
}

func (s *screen) scroll(p *pending, step int) {
	r := &s.reply
	now := s.clock.Now()
	if p.Kind == Approval && !r.read && now.Sub(r.movedAt) < drawDelay {
		return
	}
	r.scroll += step
	r.movedAt = now
}

func (s *screen) questionKey(p *pending, k tea.KeyPressMsg) {
	r := &s.reply
	name := k.String()
	if len(p.Choices) == 0 {
		if name != "enter" {
			r.input.key(k)
		} else if v := r.input.String(); strings.TrimSpace(v) != "" {
			s.submit(Answer{PromptID: p.ID, Text: v})
		}
		return
	}
	switch name {
	case "up", "k":
		r.choice, r.follow = max(r.choice-1, 0), true
	case "down", "j":
		r.choice, r.follow = min(r.choice+1, len(p.Choices)-1), true
	case "enter":
		if r.choice >= 0 {
			s.submit(Answer{PromptID: p.ID, Text: p.Choices[r.choice]})
		}
	default:
		if n, err := strconv.Atoi(name); err == nil && n >= 1 && n <= min(len(p.Choices), 9) {
			r.choice, r.follow = n-1, true
		}
	}
}

// approvalKey takes a decision in three steps, so that no single key and no
// Enter sends an approval: "a" or "r", a reason or nothing, then "y".
func (s *screen) approvalKey(p *pending, k tea.KeyPressMsg) {
	r := &s.reply
	name := k.String()
	switch r.stage {
	case choosing:
		switch {
		case name == "a" && r.read:
			r.stage, r.decision, r.refusal = reasoning, Approve, ""
		case name == "r":
			r.stage, r.decision, r.refusal = reasoning, Reject, ""
		}
	case reasoning:
		switch name {
		case "enter":
			r.stage = confirming
		case "esc":
			r.stage, r.decision = choosing, 0
		default:
			r.input.key(k)
		}
	case confirming:
		switch {
		case name == "y" && !k.IsRepeat && (r.decision == Reject || r.read):
			s.submit(Answer{PromptID: p.ID, Decision: r.decision, Reason: r.input.String()})
		case name == "esc":
			r.stage, r.decision = choosing, 0
		case name != "enter" && name != "y":
			// Typing that was meant for something else.
			r.stage, r.decision, r.input = choosing, 0, editor{}
		}
	}
}

func (s *screen) submit(a Answer) {
	s.reply.stage, s.reply.refusal = sending, ""
	s.send(a)
}

// runScreen draws the run screen until the run ends, the person leaves or ctx
// is cancelled, then prints how it ended.
func runScreen(ctx context.Context, src Source, opts Options) (Outcome, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg      sync.WaitGroup
		program *tea.Program
		failed  = make(chan error, 1)
	)
	// spawn runs f, which calls the source. A panic there would end the process
	// with the terminal as the screen left it, so it ends the program instead.
	spawn := func(f func()) {
		wg.Go(func() {
			defer func() {
				if v := recover(); v != nil {
					select {
					case failed <- fmt.Errorf("etui: the source panicked: %s", oneLine(fmt.Sprint(v))):
					default:
					}
					cancel()
				}
			}()
			f()
		})
	}
	model := newScreen(opts, func(a Answer) {
		spawn(func() {
			c, done := context.WithTimeout(ctx, answerTimeout)
			defer done()
			program.Send(answeredMsg{id: a.PromptID, err: src.Answer(c, a)})
		})
	})
	program = tea.NewProgram(model,
		tea.WithContext(ctx), tea.WithInput(opts.In), tea.WithOutput(opts.Out))

	spawn(func() {
		follow(ctx, src, opts.clock, func(msg any) { program.Send(msg) })
	})
	wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-opts.clock.After(tickEvery):
				program.Send(tickMsg{})
			}
		}
	})

	stop := func() {
		cancel()
		wg.Wait()
	}
	defer stop() // also when the program panics on this goroutine
	_, err := program.Run()
	cancelled := ctx.Err() // nil unless cancelled before stop
	stop()

	select {
	case perr := <-failed:
		return model.run.outcome(false), perr
	default:
	}
	// An interrupt or a request to terminate is the person leaving too.
	ended := model.run.state.Final()
	leave := func() { model.left, model.unsure = true, model.reply.stage == sending }
	switch {
	case errors.Is(err, tea.ErrProgramPanic):
		return model.run.outcome(false), fmt.Errorf("etui: run screen: %w", err)
	case ended:
		model.left, err = false, nil
	case model.left || errors.Is(err, tea.ErrInterrupted):
		leave()
		err = nil
	case cancelled != nil:
		err = cancelled
	case err != nil:
		err = fmt.Errorf("etui: run screen: %w", err)
	default:
		leave()
	}
	if _, werr := io.WriteString(opts.Out, model.summary()); werr != nil && err == nil {
		err = fmt.Errorf("etui: write output: %w", werr)
	}
	return model.run.outcome(model.left), err
}
