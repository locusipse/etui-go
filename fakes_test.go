package etui

import (
	"context"
	"io"
	"sync"
	"time"
)

// fakeClock stands still until a test advances it. A wait fires at once and is
// recorded.
type fakeClock struct {
	mu    sync.Mutex
	now   time.Time
	waits []time.Duration
}

func newClock() *fakeClock { return &fakeClock{now: time.Unix(1000, 0)} }

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waits = append(c.waits, d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// attempt is what one call to Follow does.
type attempt struct {
	err    error // Follow fails with it
	events []Event
	end    error // Next returns it after the events; nil means io.EOF
	hold   bool  // Next then waits for the context
}

// fakeSource plays attempts, one for each call to Follow. Once they are used
// up, a stream waits for the context.
type fakeSource struct {
	mu       sync.Mutex
	attempts []attempt
	afters   []uint64
	open     int
	answers  []Answer
	answer   func(context.Context, Answer) error
}

func (f *fakeSource) Follow(_ context.Context, after uint64) (Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.afters = append(f.afters, after)
	a := attempt{hold: true}
	if len(f.attempts) > 0 {
		a, f.attempts = f.attempts[0], f.attempts[1:]
	}
	if a.err != nil {
		return nil, a.err
	}
	f.open++
	return &fakeStream{source: f, attempt: a}, nil
}

func (f *fakeSource) Answer(ctx context.Context, a Answer) error {
	f.mu.Lock()
	f.answers = append(f.answers, a)
	answer := f.answer
	f.mu.Unlock()
	if answer != nil {
		return answer(ctx, a)
	}
	return nil
}

type fakeStream struct {
	source *fakeSource
	attempt
}

func (s *fakeStream) Next(ctx context.Context) (Event, error) {
	if len(s.events) > 0 {
		ev := s.events[0]
		s.events = s.events[1:]
		return ev, nil
	}
	if s.hold {
		<-ctx.Done()
		return Event{}, ctx.Err()
	}
	if s.end != nil {
		return Event{}, s.end
	}
	return Event{}, io.EOF
}

func (s *fakeStream) Close() error {
	s.source.mu.Lock()
	defer s.source.mu.Unlock()
	s.source.open--
	return nil
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}
