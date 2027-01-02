package planning

import (
	"context"
	"runtime"
	"sync/atomic"
	"time"
)

// noPreemption tells that nothing takes the processor from a loop that
// does not yield: WebAssembly runs on one thread, without the signals that
// preempt a goroutine elsewhere.
const noPreemption = runtime.GOARCH == "wasm"

// timely returns a context that sees its deadline where nothing preempts a
// loop (see noPreemption), and ctx itself elsewhere.
//
// The deadline of a context is a timer, and a timer is fired by the
// scheduler, between two goroutines. A search that neither waits nor
// allocates never hands the processor over: where nothing preempts it, the
// timer never fires, Err stays nil past the deadline, and a search given a
// time limit and nothing else never ends.
func timely(ctx context.Context) context.Context {
	if !noPreemption {
		return ctx
	}

	return byTheClock(ctx)
}

// byTheClock returns a context whose Err reads the clock against the
// deadline of ctx, and no longer waits for its timer; ctx itself when it
// has no deadline, or reads the clock already.
func byTheClock(ctx context.Context) context.Context {
	if _, ok := ctx.(clocked); ok {
		return ctx
	}

	deadline, ok := ctx.Deadline()
	if !ok {
		return ctx
	}

	return clocked{Context: ctx, deadline: deadline}
}

// clocked is a context that is over when the clock says so (see
// byTheClock).
type clocked struct {
	context.Context

	deadline time.Time
}

// Err returns the error of the context, and context.DeadlineExceeded from
// its deadline on, whether its timer has fired or not.
func (c clocked) Err() error {
	if err := c.Context.Err(); err != nil {
		return err
	}

	if !time.Now().Before(c.deadline) {
		return context.DeadlineExceeded
	}

	return nil
}

// soon is a context that is over at a time told after it was made, whether a
// timer fires then or not (see timely): never as long as it is not told.
type soon struct {
	context.Context

	at atomic.Int64 // in nanoseconds since 1970; nought is never
}

// Err returns the error of the context, and context.Canceled from that time on.
func (s *soon) Err() error {
	if err := s.Context.Err(); err != nil {
		return err
	}

	if at := s.at.Load(); at != 0 && time.Now().UnixNano() >= at {
		return context.Canceled
	}

	return nil
}
