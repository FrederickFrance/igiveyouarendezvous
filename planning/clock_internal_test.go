package planning

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// late is a context past its deadline whose timer has not fired: Err is
// still nil, as it is where nothing preempts the loop that asks.
type late struct {
	context.Context

	deadline time.Time
}

func (l late) Deadline() (time.Time, bool) { return l.deadline, true }

// A context read by the clock is over from its deadline on, whether its
// timer has fired or not; before the deadline it is not, a context without
// one is left as it is, and a context cancelled says why.
func TestAContextReadByTheClockIsOverAtItsDeadline(t *testing.T) {
	t.Parallel()

	past := late{Context: context.Background(), deadline: time.Now().Add(-time.Second)}
	require.NoError(t, past.Err(), "the timer has not fired")
	require.ErrorIs(t, byTheClock(past).Err(), context.DeadlineExceeded)

	ahead := late{Context: context.Background(), deadline: time.Now().Add(time.Hour)}
	require.NoError(t, byTheClock(ahead).Err())

	plain := context.Background()
	require.Equal(t, plain, byTheClock(plain), "no deadline: the context itself")

	clock := byTheClock(past)
	require.Equal(t, clock, byTheClock(clock), "read by the clock already")

	cancelled, cancel := context.WithCancel(ahead)
	cancel()
	require.ErrorIs(t, byTheClock(cancelled).Err(), context.Canceled)

	// Where something preempts a loop, the timer fires and the context is
	// left alone: reading the clock at every turn of a search has a cost.
	if !noPreemption {
		require.Equal(t, context.Context(past), timely(past))
	} else {
		require.ErrorIs(t, timely(past).Err(), context.DeadlineExceeded)
	}
}

// A search given a time limit and nothing else ends at it: no number of
// moves, no patience, and a problem on which the search neither waits nor
// tells anything for long.
//
// Under WebAssembly it never ended: the deadline of a context is a timer,
// nothing preempts a loop there, and the search never saw it. The demo
// gives a patience with its time limit, which reads the clock, and ended
// by it; a caller of the library with a deadline alone waited for ever.
func TestASearchSeesItsTimeLimitWhereNothingPreempts(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(5, 65)), 40)

	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()

	start := time.Now()

	s, err := Search(ctx, p, o, SearchOptions{Seed: 1, Workers: 1})
	require.NoError(t, err)
	require.NoError(t, Check(p, o, s))
	require.Less(t, time.Since(start), 30*time.Second, "the time limit was 300 ms")
}
