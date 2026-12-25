package etui

import (
	"os"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestSignalsAroundAHandover(t *testing.T) {
	clk := newClock()
	s := &signals{clock: clk}
	check := func(when string, sig os.Signal, want tea.Msg) {
		t.Helper()
		if got := s.message(sig); got != want {
			t.Errorf("%s, %v: %T, want %T", when, sig, got, want)
		}
	}
	check("at first", syscall.SIGINT, tea.InterruptMsg{})
	check("at first", syscall.SIGTERM, tea.QuitMsg{})
	s.handOver()
	clk.advance(time.Hour)
	check("handed over", syscall.SIGINT, nil)
	check("handed over", syscall.SIGTERM, nil)
	s.takeBack()
	clk.advance(strayInterrupt - 1)
	check("just back", syscall.SIGINT, nil)
	check("just back", syscall.SIGTERM, tea.QuitMsg{})
	clk.advance(1)
	check("later", syscall.SIGINT, tea.InterruptMsg{})
}
