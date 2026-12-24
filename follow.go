package etui

import (
	"context"
	"time"
)

const (
	firstRetry = 250 * time.Millisecond
	lastRetry  = 5 * time.Second
)

// link says that the stream of events opened again or broke.
type link struct {
	up  bool
	err error
}

// follow reads the run's events until one ends the run or ctx is cancelled,
// opening the stream again when it breaks. It gives sink each Event once, in
// order, and a link for each change of the connection.
func follow(ctx context.Context, src Source, clk clock, sink func(any)) {
	var after uint64
	down := false
	retry := firstRetry
	for ctx.Err() == nil {
		stream, err := src.Follow(ctx, after)
		if err == nil {
			if down && ctx.Err() == nil {
				down = false
				sink(link{up: true})
			}
			var ev Event
			for {
				ev, err = stream.Next(ctx)
				if err != nil || ctx.Err() != nil {
					break
				}
				if ev.Seq <= after {
					continue
				}
				after = ev.Seq
				retry = firstRetry
				sink(ev)
				if ev.State.Final() {
					_ = stream.Close()
					return
				}
			}
			_ = stream.Close()
		}
		if ctx.Err() != nil {
			return
		}
		down = true
		sink(link{err: err})
		select {
		case <-ctx.Done():
			return
		case <-clk.After(retry):
		}
		retry = min(2*retry, lastRetry)
	}
}
