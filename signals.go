package etui

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
)

// strayInterrupt is how long after a handover an interrupt is still taken for
// the other program's. A Ctrl-C there goes to this process too, and on a busy
// machine it can be noticed only once that program has ended.
const strayInterrupt = 2 * time.Second

// signals decides which signals leave a screen that hands its terminal over.
// While the screen has the terminal, Ctrl-C is a key, so an interrupt is one
// that another process sent.
type signals struct {
	clock clock

	mu     sync.Mutex
	away   bool      // another program has the terminal
	backAt time.Time // when the screen last got it back
}

func (s *signals) handOver() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.away = true
}

func (s *signals) takeBack() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.away, s.backAt = false, s.clock.Now()
}

// message is what the signal tells the screen, or nil when it is not for it.
func (s *signals) message(sig os.Signal) tea.Msg {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.away:
		return nil
	case sig != syscall.SIGINT:
		return tea.QuitMsg{}
	case !s.backAt.IsZero() && s.clock.Now().Sub(s.backAt) < strayInterrupt:
		return nil
	}
	return tea.InterruptMsg{}
}

// listen sends the program the signals meant for it until ctx is done. No
// signal ends the process until the function it returns is called.
func (s *signals) listen(ctx context.Context, t *tasks, program *tea.Program) (stop func()) {
	got := make(chan os.Signal, 1)
	signal.Notify(got, syscall.SIGINT, syscall.SIGTERM)
	t.wg.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case sig := <-got:
				if msg := s.message(sig); msg != nil {
					program.Send(msg)
				}
			}
		}
	})
	return func() { signal.Stop(got) }
}
