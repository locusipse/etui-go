package etui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/locusipse/etui-go/internal/text"
)

// bench drives the screen's model with no terminal.
type bench struct {
	t     *testing.T
	clock *fakeClock
	s     *screen
	sent  []Answer
	seq   uint64
}

func newBench(t *testing.T, width, height int) *bench {
	b := &bench{t: t, clock: newClock()}
	opts := Options{RunID: "r-1", Started: b.clock.Now(), clock: b.clock, getenv: env(map[string]string{"NO_COLOR": "1"})}
	b.s = newScreen(opts, func(a Answer) { b.sent = append(b.sent, a) })
	b.update(tea.WindowSizeMsg{Width: width, Height: height})
	return b
}

// update applies a message and reports whether the screen quits.
func (b *bench) update(msg tea.Msg) bool {
	_, cmd := b.s.Update(msg)
	return cmd != nil
}

func (b *bench) event(ev Event) bool {
	b.seq++
	ev.Seq = b.seq
	return b.update(ev)
}

// arm waits until the prompt on the screen takes keys.
func (b *bench) arm() { b.clock.advance(armDelay) }

var named = map[string]tea.KeyPressMsg{
	"enter":  {Code: tea.KeyEnter},
	"esc":    {Code: tea.KeyEscape},
	"up":     {Code: tea.KeyUp},
	"down":   {Code: tea.KeyDown},
	"left":   {Code: tea.KeyLeft},
	"pgdown": {Code: tea.KeyPgDown},
	"back":   {Code: tea.KeyBackspace},
	"ctrl+c": {Code: 'c', Mod: tea.ModCtrl},
}

// press presses keys. A scroll key waits until the last page has been drawn.
func (b *bench) press(keys ...string) bool {
	quit := false
	for _, k := range keys {
		if k == "pgdown" || k == "up" || k == "down" {
			b.clock.advance(drawDelay)
		}
		msg, ok := named[k]
		if !ok {
			r := []rune(k)[0]
			msg = tea.KeyPressMsg{Code: r, Text: k}
		}
		quit = b.update(msg) || quit
	}
	return quit
}

func (b *bench) view() string { return b.s.View().Content }

func (b *bench) want(parts ...string) {
	b.t.Helper()
	for _, p := range parts {
		if !strings.Contains(b.view(), p) {
			b.t.Errorf("no %q in:\n%s", p, b.view())
		}
	}
}

func (b *bench) wantNot(parts ...string) {
	b.t.Helper()
	for _, p := range parts {
		if strings.Contains(b.view(), p) {
			b.t.Errorf("%q in:\n%s", p, b.view())
		}
	}
}

func (b *bench) wantSent(want ...Answer) {
	b.t.Helper()
	if !slices.Equal(b.sent, want) {
		b.t.Errorf("sent %+v, want %+v", b.sent, want)
	}
}

func approval(id string) Event {
	return Event{State: Waiting, Prompt: &Prompt{ID: id, Kind: Approval, Text: "remove " + id}}
}

func TestScreenWorking(t *testing.T) {
	b := newBench(t, 60, 12)
	b.want("connecting  0s  run r-1")
	b.event(Event{State: Working, Step: "plan", Progress: "reading"})
	b.event(Event{Step: "build"})
	b.event(Event{Step: "build", Progress: "compiling"})
	b.clock.advance(65 * time.Second)
	b.update(tickMsg{})
	want := "⠙ working  1m5s  run r-1\n" +
		"step: build\n" +
		"done (1), latest first: plan\n" +
		"\n" +
		"reading\n" +
		"compiling\n" +
		"\n" +
		"q leave (the run goes on)"
	if b.view() != want {
		t.Errorf("view:\n%s\nwant:\n%s", b.view(), want)
	}
}

func TestScreenReconnecting(t *testing.T) {
	b := newBench(t, 60, 12)
	b.event(Event{State: Working})
	b.update(link{err: errors.New("socket closed")})
	b.want("working", "reconnecting: socket closed")
	b.wantNot("failed")
	b.update(link{up: true})
	b.wantNot("reconnecting")
}

func TestScreenKeepsBoundedProgress(t *testing.T) {
	b := newBench(t, 40, 10)
	for i := range 2 * maxLines {
		b.event(Event{Step: "s" + strconv.Itoa(i), Progress: "line " + strconv.Itoa(i) + strings.Repeat("x", 2*maxLineSize)})
	}
	if len(b.s.run.lines) != maxLines || len(b.s.run.done) != maxSteps || b.s.run.doneCount != 2*maxLines-1 {
		t.Errorf("kept %d lines, %d steps of %d", len(b.s.run.lines), len(b.s.run.done), b.s.run.doneCount)
	}
	if n := len(b.s.run.lines[0]); n > maxLineSize+3 {
		t.Errorf("a line of %d bytes was kept", n)
	}
}

func TestScreenRepeatedEventChangesNothing(t *testing.T) {
	// The follower drops an event seen before; a prompt that opens again under
	// another number changes nothing either.
	b := newBench(t, 60, 12)
	b.event(approval("a1"))
	b.event(approval("a1"))
	if len(b.s.prompts) != 1 {
		t.Fatalf("%d prompts", len(b.s.prompts))
	}
	b.event(Event{Settled: &Settlement{PromptID: "a1"}})
	b.event(approval("a1"))
	if len(b.s.prompts) != 0 {
		t.Error("a settled prompt opened again")
	}
}

func TestScreenEnds(t *testing.T) {
	for _, state := range []State{Finished, Failed, Cancelled} {
		t.Run(state.String(), func(t *testing.T) {
			b := newBench(t, 60, 12)
			b.event(Event{State: Working, Step: "build"})
			b.clock.advance(time.Minute)
			if !b.event(Event{State: state, Result: "the result", Error: "the error"}) {
				t.Fatal("the screen did not quit")
			}
			got := b.s.summary()
			for _, p := range []string{"run r-1 " + state.String() + " after 1m0s", "result: the result", "error: the error"} {
				if !strings.Contains(got, p) {
					t.Errorf("no %q in %q", p, got)
				}
			}
		})
	}
}

func TestScreenLeave(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		t.Run(key, func(t *testing.T) {
			b := newBench(t, 60, 12)
			b.event(Event{State: Working})
			if !b.press(key) || !b.s.left {
				t.Fatal("did not leave")
			}
			if got := b.s.summary(); got != "Left the run screen. Run r-1 goes on.\n" {
				t.Errorf("summary %q", got)
			}
		})
	}
}

func TestApprovalNeedsThreeSteps(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.want("APPROVAL of exactly this", "remove a1", "[a] approve   [r] reject")
	b.arm()
	b.press("enter", "enter", "y", "enter")
	b.wantSent()
	b.press("a")
	b.want("APPROVE: reason (optional)", "remove a1")
	b.press("o", "k", "q", "enter")
	b.want("Press y to APPROVE", "reason: okq", "remove a1")
	// Any other key takes the decision back.
	b.press("enter", "n", "y")
	b.wantSent()
	b.want("[a] approve   [r] reject")
	b.press("a", "o", "k", "q", "enter", "y")
	b.wantSent(Answer{PromptID: "a1", Decision: Approve, Reason: "okq"})
	b.want("Sending the answer")
	b.press("y", "a", "r", "enter", "y")
	if len(b.sent) != 1 {
		t.Errorf("sent twice: %+v", b.sent)
	}
	b.update(answeredMsg{id: "a1"})
	b.want("Answer sent")
}

func TestApprovalRejectAndBack(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.arm()
	b.press("a", "esc", "r", "enter", "esc")
	b.want("[a] approve   [r] reject")
	b.press("r", "enter", "y")
	b.wantSent(Answer{PromptID: "a1", Decision: Reject})
}

func TestKeysFromBeforeThePromptAnswerNothing(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	// Typed ahead, then still typing: each key starts the wait again.
	for range 5 {
		b.press("a", "enter", "y", "r")
		b.clock.advance(armDelay - time.Millisecond)
	}
	b.press("a", "enter", "y")
	b.wantSent()
	b.want("[a] approve   [r] reject")
	b.arm()
	b.press("a", "enter", "y")
	b.wantSent(Answer{PromptID: "a1", Decision: Approve})

	// The next prompt waits too.
	b.event(approval("a2"))
	b.update(answeredMsg{id: "a1"})
	b.press("a", "enter", "y")
	if len(b.sent) != 1 {
		t.Errorf("sent %+v", b.sent)
	}
}

func TestLongApprovalIsReadBeforeItIsApproved(t *testing.T) {
	var lines []string
	for i := range 30 {
		lines = append(lines, "file-"+strconv.Itoa(i))
	}
	b := newBench(t, 40, 10)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: strings.Join(lines, "\n")}})
	b.want("file-0", "read to the end to approve", "of 30")
	b.arm()
	b.press("a")
	b.wantNot("APPROVE:")
	seen := map[string]bool{}
	for range 30 {
		for _, f := range strings.Fields(b.view()) {
			seen[f] = true
		}
		b.press("pgdown")
	}
	for _, l := range lines {
		if !seen[l] {
			t.Errorf("%s was never shown", l)
		}
	}
	b.want("file-29", "[a] approve")
	b.press("a", "enter", "y")
	b.wantSent(Answer{PromptID: "a1", Decision: Approve})
}

func question(id string, choices ...string) Event {
	return Event{State: Waiting, Prompt: &Prompt{ID: id, Kind: Question, Text: "which?", Choices: choices}}
}

func TestQuestionChoices(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1", "main", "dev"))
	b.want("QUESTION", "which?", "1. main", "2. dev")
	b.wantNot("approve", "APPROVAL")
	b.arm()
	b.press("enter") // nothing is chosen yet
	b.wantSent()
	b.press("down", "down", "down")
	b.want("> 2. dev")
	b.press("up", "2", "enter")
	b.wantSent(Answer{PromptID: "q1", Text: "dev"})
}

func TestChoicesScrollWithTheChosenOne(t *testing.T) {
	var choices []string
	for i := range 20 {
		choices = append(choices, "choice-"+strconv.Itoa(i))
	}
	b := newBench(t, 40, 9)
	b.event(question("q1", choices...))
	b.arm()
	for i := range choices {
		b.press("down")
		b.want("> " + strconv.Itoa(i+1) + ". choice-" + strconv.Itoa(i))
	}
}

func TestQuestionText(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1"))
	b.want("Your answer:")
	b.press("x") // typed before the prompt was seen
	b.arm()
	b.press("enter")
	b.press("q", "u", "i", "t", " ", "n", "o", "w", "back", "left")
	b.update(tea.PasteMsg{Content: "\x1b[31m\nred"})
	b.press("enter")
	b.wantSent(Answer{PromptID: "q1", Text: "quit n\ufffd[31m redo"})
}

func TestRefusedAnswerIsTriedAgain(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1"))
	b.arm()
	b.press("h", "i", "enter")
	b.update(answeredMsg{id: "q1", err: errors.New("too short")})
	b.want("Refused: too short", "> hi|")
	b.arm()
	b.press("!", "enter")
	b.wantSent(Answer{PromptID: "q1", Text: "hi"}, Answer{PromptID: "q1", Text: "hi!"})
	b.update(answeredMsg{id: "q1"})
	b.wantNot("Refused", "QUESTION")
}

func TestSettledElsewhere(t *testing.T) {
	settled := Event{Settled: &Settlement{PromptID: "a1", Outcome: "reject", By: "sam"}}
	const note = "prompt a1: reject (by sam)"
	t.Run("before an answer", func(t *testing.T) {
		b := newBench(t, 90, 14)
		b.event(approval("a1"))
		b.arm()
		b.press("a", "enter")
		b.event(settled)
		b.want("Settled elsewhere: " + note)
		b.wantNot("APPROVAL")
		b.press("y")
		b.wantSent()
	})
	t.Run("answer refused as settled", func(t *testing.T) {
		b := newBench(t, 90, 14)
		b.event(approval("a1"))
		b.arm()
		b.press("a", "enter", "y")
		b.update(answeredMsg{id: "a1", err: errors.Join(ErrSettled)})
		b.want("Settled elsewhere, your answer was not used")
		b.wantNot("APPROVAL", "Refused")
	})
	t.Run("settled while sending", func(t *testing.T) {
		b := newBench(t, 90, 14)
		b.event(approval("a1"))
		b.arm()
		b.press("a", "enter", "y")
		b.event(settled)
		b.want("Sending")
		b.update(answeredMsg{id: "a1", err: errors.New("conflict")})
		b.want(note)
		// The settlement may be this very answer.
		b.wantNot("APPROVAL", "Refused", "not used")
	})
}

func TestPromptsOneAfterAnother(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.event(question("q1", "yes"))
	b.event(approval("a2"))
	b.want("(1 of 3)", "remove a1")
	b.arm()
	b.press("r", "enter", "y")
	b.update(answeredMsg{id: "a1"})
	b.want("(1 of 2)", "which?")
	b.arm()
	b.press("1", "enter")
	b.update(answeredMsg{id: "q1"})
	b.want("remove a2")
	b.wantSent(Answer{PromptID: "a1", Decision: Reject}, Answer{PromptID: "q1", Text: "yes"})
}

func TestUnknownPromptKindTakesNoAnswer(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(Event{Prompt: &Prompt{ID: "p", Text: "sign here"}})
	b.want("sign here", "cannot be answered")
	b.arm()
	b.press("a", "enter", "y")
	b.wantSent()
}

func TestSmallWindows(t *testing.T) {
	long := strings.Repeat("長い行🙂 ", 40)
	for _, size := range [][2]int{{0, 0}, {1, 1}, {2, 3}, {5, 2}, {19, 6}, {20, 5}, {20, 6}, {21, 9}, {80, 4}, {80, 24}} {
		t.Run(strconv.Itoa(size[0])+"x"+strconv.Itoa(size[1]), func(t *testing.T) {
			b := newBench(t, size[0], size[1])
			check := func() {
				t.Helper()
				if b.view() == "" {
					return
				}
				lines := strings.Split(b.view(), "\n")
				if len(lines) > size[1] {
					t.Errorf("%d lines", len(lines))
				}
				for _, l := range lines {
					if text.Width(l) > size[0] {
						t.Errorf("too wide: %q", l)
					}
				}
			}
			b.event(Event{State: Working, Step: long, Progress: long})
			b.update(link{err: errors.New(long)})
			check()
			b.event(Event{Prompt: &Prompt{ID: "a", Kind: Approval, Text: long}})
			b.event(question("q", long, long))
			b.arm()
			check()
			b.press("pgdown", "r", "x", "enter")
			check()
			b.press("y")
			check()
			if size[0] < minWidth || size[1] < minHeight {
				b.wantSent()
			}
		})
	}
}

func TestEnlargingTheWindowStartsTheWaitAgain(t *testing.T) {
	b := newBench(t, 10, 4)
	b.event(approval("a1"))
	b.arm()
	b.update(tea.WindowSizeMsg{Width: 60, Height: 14})
	b.press("a", "enter", "y")
	b.wantSent()
}

func TestScreenUntrustedText(t *testing.T) {
	b := newBench(t, 200, 40)
	for _, ev := range hostileEvents() {
		b.event(ev)
		assertHarmless(t, b.view())
	}
	b.update(link{err: errors.New(hostile)})
	b.arm()
	b.press("1", "enter")
	b.update(answeredMsg{id: hostile, err: errors.New(hostile)})
	b.want("Refused")
	assertHarmless(t, b.view())
	b.event(Event{State: Failed, Result: hostile, Error: hostile})
	assertHarmless(t, b.s.summary())
}

func TestApprovalOfNothingIsNotGiven(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: " \n "}})
	b.want("nothing is stated")
	b.arm()
	b.press("a", "enter", "y")
	b.wantSent()
}

func TestLeaveWhileSending(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.arm()
	b.press("r", "enter", "y", "q")
	if got := b.s.summary(); !strings.Contains(got, "may not have arrived") || !strings.HasSuffix(got, "Run r-1 goes on.\n") {
		t.Errorf("summary %q", got)
	}
}

func TestNoColor(t *testing.T) {
	for value, colour := range map[string]bool{"": true, "1": false} {
		clk := newClock()
		s := newScreen(Options{RunID: "r-1", Started: clk.Now(), clock: clk, getenv: env(map[string]string{"NO_COLOR": value})}, nil)
		s.Update(tea.WindowSizeMsg{Width: 60, Height: 14})
		s.Update(Event{Seq: 1, State: Working, Step: "build"})
		view := s.View().Content
		s.Update(Event{Seq: 2, State: Finished})
		for _, out := range []string{view, s.summary()} {
			if strings.Contains(out, "\x1b[") != colour {
				t.Errorf("NO_COLOR=%q: %q", value, out)
			}
		}
	}
}

func TestSettledElsewhereIsSaidInASmallWindow(t *testing.T) {
	b := newBench(t, 40, 10)
	b.event(approval("a1"))
	b.event(approval("a2"))
	b.event(Event{Settled: &Settlement{PromptID: "a1", By: "sam"}})
	b.want("Settled elsewhere: prompt a1 (by sam)", "remove a2", "[a] approve")
}

func TestNoScrollingWhileTheTextIsNotShown(t *testing.T) {
	var lines []string
	for i := range 30 {
		lines = append(lines, "file-"+strconv.Itoa(i))
	}
	b := newBench(t, 40, 10)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: strings.Join(lines, "\n")}})
	b.update(tea.WindowSizeMsg{Width: 10, Height: 4})
	for range 30 {
		b.press("pgdown", "down")
	}
	b.update(tea.WindowSizeMsg{Width: 40, Height: 10})
	b.want("file-0", "read to the end to approve")
}

func TestNarrowWindowShowsBothDecisions(t *testing.T) {
	b := newBench(t, 20, 8)
	b.event(approval("a1"))
	b.want("remove a1", "[a] approve", "[r] reject")
	b.arm()
	b.press("a")
	b.want("APPROVE: reason")
	b.press("enter")
	b.want("Press y to APPROVE", "reason: none", "esc back")
}

func TestLongRefusalSaysThatItIsCut(t *testing.T) {
	b := newBench(t, 40, 9)
	b.event(question("q1"))
	b.arm()
	b.press("x", "enter")
	b.update(answeredMsg{id: "q1", err: errors.New(strings.Repeat("no such branch ", 20))})
	b.want("Refused: no such branch", "...\nYour answer:")
}

func TestInputAfterLeavingOrTheEndAnswersNothing(t *testing.T) {
	for name, over := range map[string]func(*bench){
		"q":      func(b *bench) { b.press("q") },
		"ctrl+c": func(b *bench) { b.press("ctrl+c") },
		"ended":  func(b *bench) { b.event(Event{State: Finished}) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, 60, 14)
			b.event(approval("a1"))
			b.arm()
			b.press("a", "enter")
			over(b)
			b.press("y")
			b.wantSent()

			b = newBench(t, 60, 14)
			b.event(question("q1"))
			b.arm()
			b.press("x")
			if name == "ended" {
				over(b)
			} else {
				b.press("ctrl+c")
			}
			b.update(tea.PasteMsg{Content: "more"})
			b.press("enter")
			b.wantSent()
			if got := b.s.reply.input.String(); got != "x" {
				t.Errorf("field %q", got)
			}
		})
	}
}

func TestEnlargingTheWindowSkipsNoneOfAnApproval(t *testing.T) {
	var words []string
	for i := range 700 {
		words = append(words, "w"+strconv.Itoa(i))
	}
	b := newBench(t, 24, 12)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: strings.Join(words, " ")}})
	seen := map[string]bool{}
	look := func() {
		for _, f := range strings.Fields(b.view()) {
			seen[f] = true
		}
	}
	look()
	for range 20 {
		b.press("pgdown")
		look()
	}
	b.update(tea.WindowSizeMsg{Width: 100, Height: 24})
	b.want("read to the end to approve")
	look()
	for range 100 {
		if b.s.reply.read {
			break
		}
		b.press("pgdown")
		look()
	}
	for _, w := range words {
		if !seen[w] {
			t.Fatalf("%s was never shown", w)
		}
	}
	b.want("[a] approve")
}

func TestQuestionIsNotSentTwice(t *testing.T) {
	for name, tc := range map[string]struct {
		event Event
		keys  []string
		want  Answer
	}{
		"text":   {question("q1"), []string{"x", "enter"}, Answer{PromptID: "q1", Text: "x"}},
		"choice": {question("q1", "main"), []string{"1", "enter"}, Answer{PromptID: "q1", Text: "main"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, 60, 14)
			b.event(tc.event)
			b.arm()
			b.press(tc.keys...)
			b.arm()
			b.press("enter", "enter")
			b.wantSent(tc.want)
		})
	}
}

func TestRefusalStartsTheWaitAgain(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1"))
	b.arm()
	b.press("h", "enter")
	b.arm()
	b.update(answeredMsg{id: "q1", err: errors.New("no")})
	b.press("enter")
	b.wantSent(Answer{PromptID: "q1", Text: "h"})
}

func TestPasteGoesOnlyIntoAReadyField(t *testing.T) {
	t.Run("before the prompt takes keys", func(t *testing.T) {
		b := newBench(t, 60, 14)
		b.event(question("q1"))
		b.update(tea.PasteMsg{Content: "early"})
		b.arm()
		b.press("enter")
		b.wantSent()
	})
	t.Run("into an approval with no field", func(t *testing.T) {
		b := newBench(t, 60, 14)
		b.event(approval("a1"))
		b.arm()
		b.update(tea.PasteMsg{Content: "a\ny"})
		b.arm()
		b.press("a", "enter", "y")
		b.wantSent(Answer{PromptID: "a1", Decision: Approve})
	})
}

func TestSettledBeforeItsPrompt(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(Event{Settled: &Settlement{PromptID: "a1"}})
	b.event(approval("a1"))
	b.wantNot("APPROVAL")
}

func TestQAfterAFieldIsGoneDoesNotLeave(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1"))
	b.arm()
	b.press("a")
	b.event(Event{Settled: &Settlement{PromptID: "q1"}})
	// Still typing: each key starts the wait again.
	for range 3 {
		if b.press("q") {
			t.Fatal("left")
		}
		b.clock.advance(armDelay - time.Millisecond)
	}
	b.arm()
	if !b.press("q") {
		t.Error("did not leave")
	}
}

func TestCtrlCLeavesAsAFieldGoes(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(question("q1"))
	b.event(Event{Settled: &Settlement{PromptID: "q1"}})
	if !b.press("ctrl+c") {
		t.Error("did not leave")
	}
}

func TestApprovalOfInvisibleTextIsNotGiven(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: "\u200b\u2060"}})
	b.want("nothing is stated")
	b.arm()
	b.press("a", "enter", "y")
	b.wantSent()
}

func TestScrollKeysInOneBurstSkipNoPageOfAnApproval(t *testing.T) {
	b := newBench(t, 40, 10)
	b.event(Event{Prompt: &Prompt{ID: "a1", Kind: Approval, Text: strings.Repeat("line\n", 60)}})
	b.clock.advance(drawDelay)
	for range 30 {
		b.update(named["pgdown"])
	}
	b.want("read to the end to approve")
	if b.s.reply.scroll > b.s.page {
		t.Errorf("scrolled %d lines past pages of %d", b.s.reply.scroll, b.s.page)
	}
}

func TestTypingOnTakesADecisionBack(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.arm()
	b.press("a", "n", "d", "enter", "o", "k", "y", "e", "s", "enter", "y")
	b.wantSent()
	b.press("a", "enter", "y")
	b.wantSent(Answer{PromptID: "a1", Decision: Approve})
}

func TestHeldKeyDoesNotConfirm(t *testing.T) {
	b := newBench(t, 60, 14)
	b.event(approval("a1"))
	b.arm()
	b.press("a", "enter")
	b.update(tea.KeyPressMsg{Code: 'y', Text: "y", IsRepeat: true})
	b.wantSent()
}
