package etui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/locusipse/etui-go/internal/text"
)

// What the screens have in common.

// quiet reports whether input at now comes armDelay or more after *since.
// Input that comes too soon starts the wait again.
func quiet(now time.Time, since *time.Time) bool {
	if now.Sub(*since) < armDelay {
		*since = now
		return false
	}
	return true
}

// pager is the position in a scrolled text. A text that must be read before it
// is agreed to is strict: it scrolls a page at a time as it is drawn, and a
// change of width before its end was shown starts it from the top.
type pager struct {
	scroll  int
	read    bool // the end of the text has been on the screen
	width   int  // cells the text was last wrapped for
	movedAt time.Time
}

func (p *pager) move(now time.Time, step int, strict bool) {
	if strict && !p.read && now.Sub(p.movedAt) < drawDelay {
		return
	}
	p.scroll += step
	p.movedAt = now
}

// wrapped notes the width the text is now wrapped for.
func (p *pager) wrapped(now time.Time, width int, strict bool) {
	// Lines wrapped for another width do not continue from what was shown.
	if strict && !p.read && width != p.width {
		p.scroll, p.movedAt = 0, now
	}
	p.width = width
}

// fit keeps the position inside total lines shown room at a time and returns
// the end of the part that is shown.
func (p *pager) fit(total, room int) int {
	p.scroll = max(0, min(p.scroll, total-room))
	return min(p.scroll+room, total)
}

// paint cuts the lines to the window, styles them and joins them.
func paint(lines []styled, width, height int) string {
	lines = lines[:min(len(lines), height)]
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = text.Cut(line.text, width)
		if line.style != nil {
			out[i] = line.style(out[i])
		}
	}
	return strings.Join(out, "\n")
}

// tasks are the goroutines of a screen. They call the source, and a panic
// there would end the process with the terminal as the screen left it, so it
// ends the screen instead.
type tasks struct {
	wg     sync.WaitGroup
	cancel context.CancelFunc // ends the screen
	failed chan error         // the first panic
}

func newTasks(cancel context.CancelFunc) *tasks {
	return &tasks{cancel: cancel, failed: make(chan error, 1)}
}

// panicked is the error for a panic in the source.
func panicked(v any) error {
	return fmt.Errorf("etui: the source panicked: %s", oneLine(fmt.Sprint(v)))
}

// spawn runs f on a goroutine of its own; a panic in it ends the screen.
func (t *tasks) spawn(f func()) {
	t.wg.Go(func() {
		defer func() {
			if v := recover(); v != nil {
				select {
				case t.failed <- panicked(v):
				default:
				}
				t.cancel()
			}
		}()
		f()
	})
}

// tick sends a tickMsg to the program until ctx is done.
func (t *tasks) tick(ctx context.Context, clk clock, program *tea.Program) {
	t.wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-clk.After(tickEvery):
				program.Send(tickMsg{})
			}
		}
	})
}

func (t *tasks) stop() {
	t.cancel()
	t.wg.Wait()
}

// drive runs the program until it ends and stops the tasks. It returns the
// program's error, ctx.Err() if ctx was cancelled first, and the panic of a
// task.
func (t *tasks) drive(ctx context.Context, program *tea.Program) (err, cancelled, panicked error) {
	defer t.stop() // also when the program panics on this goroutine
	_, err = program.Run()
	cancelled = ctx.Err() // nil unless cancelled before stop
	t.stop()
	select {
	case panicked = <-t.failed:
	default:
	}
	return err, cancelled, panicked
}
