package planning

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sharing makes a searcher of the problem whose history that share of its
// moves bounds, as search does for a profile that asks for it.
func sharing(t *testing.T, p *Problem, o Options, share float64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 3)
	s.prof = DefaultProfile()
	s.prof.HistoryShare = share
	s.retime, s.exact, s.kempe = s.prof.Retime, s.prof.Exact, s.prof.Kempe
	s.cutAt(s.prof.CutFrom)
	s.apply(prepare(in, nil))

	return s
}

// The share of the moves only shortens the history: it is the share of
// the moves the search will make, ten at least, and the history of the
// profile at most, which a search long enough keeps.
func TestTheShareOnlyShortensTheHistory(t *testing.T) {
	t.Parallel()

	require.Zero(t, DefaultProfile().HistoryShare, "the default profile has no share")

	usual := DefaultProfile()
	usual.HistoryShare = 0.03
	require.Equal(t, 1000, usual.History)

	for moves, want := range map[float64]int{
		0:             10, // nothing to take a share of: ten at least
		100:           10, // 3 moves
		333:           10,
		350:           11, // 10.5, rounded
		2000:          60,
		30_000:        900,
		33_300:        999,
		33_400:        1000, // 1002: the history of the profile at most
		1_000_000:     1000,
		1_000_000_000: 1000,
	} {
		require.Equal(t, want, usual.sharedHistory(moves), "%v moves", moves)
	}

	long := DefaultProfile()
	long.History, long.HistoryShare = 50_000, 0.1

	require.Equal(t, 200, long.sharedHistory(2000))
	require.Equal(t, 30_000, long.sharedHistory(300_000))
	require.Equal(t, 50_000, long.sharedHistory(1_000_000))

	// A history shorter than ten moves stays what the profile says.
	short := DefaultProfile()
	short.History = 4

	require.Equal(t, 4, short.sharedHistory(100))
	require.Equal(t, 4, short.sharedHistory(1_000_000))

	require.InDelta(t, 2000, expectedMoves(100, time.Second, 20*time.Second), 1e-9)
	require.InDelta(t, 50, expectedMoves(100, 2*time.Second, time.Second), 1e-9)
}

// A run that is given its moves keeps the history of the profile, with a
// time limit too, and so does one that is given a patience and no time
// limit: the share is for a time limit alone.
func TestARunGivenItsMovesKeepsTheHistoryOfTheProfile(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)
	nobody := func(*searcher, int) {}

	for _, moves := range []int{100, 2000} {
		s := sharing(t, p, o, 0.03)
		s.run(t.Context(), SearchOptions{Iterations: moves}, nobody)

		require.Len(t, s.history, 1000, "%d moves", moves)
		require.Zero(t, s.pace)
		require.Equal(t, moves, s.moves)
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	s := sharing(t, p, o, 0.03)
	s.run(ctx, SearchOptions{Iterations: 2000}, nobody)
	require.Len(t, s.history, 1000)
	require.Zero(t, s.pace, "a run that is given its moves waits for no pace")

	s = sharing(t, p, o, 0.03)
	s.run(t.Context(), SearchOptions{Patience: 30 * time.Millisecond}, nobody)
	require.Len(t, s.history, 1000)
	require.Zero(t, s.pace)

	// Without a share, a time limit sets nothing either.
	limited, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()

	s = sharing(t, p, o, 0)
	s.run(limited, SearchOptions{}, nobody)
	require.Len(t, s.history, 1000)
	require.Zero(t, s.pace)
}

// With a time limit and no number of moves, the run starts with the
// history of the profile and sets it once, when a twentieth of its time
// has passed: to the share of the moves it will make at the pace of those
// it made. The moves it made in the end tell whether the estimate held:
// within a factor of three, the pace of a search being what it is. The
// history of the profile is long here, for the share to be the length. A
// machine too slow for the run to make enough moves in the first limit —
// under the race detector — is given a longer one.
func TestTheHistoryOfATimeLimitIsSetOnceTheRunKnowsItsPace(t *testing.T) {
	t.Parallel()

	const share = 0.01

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)

	for _, limit := range []time.Duration{600 * time.Millisecond, 4 * time.Second} {
		ctx, cancel := context.WithTimeout(t.Context(), limit)

		s := sharing(t, p, o, share)
		s.prof.History = maxHistory
		s.run(ctx, SearchOptions{}, func(*searcher, int) {})

		cancel()

		if s.moves <= 20*pacing {
			continue // too few moves for the run to tell anything
		}

		require.Zero(t, s.pace, "the length was never set")

		want := max(float64(s.moves)*share, minSharedHistory)
		require.Greater(t, float64(len(s.history)), want/3, "%d moves, a history of %d", s.moves, len(s.history))
		require.Less(t, float64(len(s.history)), want*3, "%d moves, a history of %d", s.moves, len(s.history))

		return
	}

	require.Fail(t, "too few moves, even in four seconds, for the test to tell anything")
}

// paceHistory, step by step: nothing before the part of the time has
// passed, nothing before twenty moves, then the length once, from the
// current schedule, and nothing more.
func TestTheHistoryIsPacedOnce(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	s := sharing(t, p, o, 0.1)
	s.construct()
	s.current = s.snapshot()
	s.startHistory(ctx, SearchOptions{})

	require.Len(t, s.history, 1000)
	require.InDelta(t, float64(time.Hour/pacing), float64(s.pace), float64(time.Second), "a twentieth of the time")

	s.paceHistory(500)
	require.Len(t, s.history, 1000, "three minutes have not passed")

	// Two minutes of the three: not yet.
	s.paced = time.Now().Add(-2 * time.Minute)

	s.paceHistory(500)
	require.Len(t, s.history, 1000, "three minutes have not passed")
	require.Positive(t, s.pace)

	// As if the run had started four minutes ago: a hundred moves in four
	// minutes are fifteen hundred in the hour, and a tenth of them is a
	// hundred and fifty.
	s.paced = time.Now().Add(-4 * time.Minute)

	s.paceHistory(pacing)
	require.Len(t, s.history, 1000, "twenty moves do not tell a pace")

	s.current.score = []int{7}
	s.paceHistory(101)
	require.Len(t, s.history, 150)
	require.Zero(t, s.pace)

	for _, score := range s.history {
		require.Equal(t, []int{7}, score, "the history starts again from the current schedule")
	}

	s.paced = time.Now().Add(-30 * time.Minute)
	s.paceHistory(102)
	require.Len(t, s.history, 150, "set once")
}

// A run that will make enough moves keeps the history it has, as it is:
// it goes on as a run without a share would. A hundred thousand moves in
// four minutes are a million and a half in the hour, and a tenth of them
// is more than the thousand of the profile.
func TestARunLongEnoughKeepsTheHistoryItHas(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	s := sharing(t, p, o, 0.1)
	s.construct()
	s.current = s.snapshot()
	s.startHistory(ctx, SearchOptions{})

	before := s.current.score
	s.history[3] = []int{9}
	s.current.score = []int{7}
	s.paced = time.Now().Add(-4 * time.Minute)

	s.paceHistory(100_001)

	require.Len(t, s.history, 1000)
	require.Equal(t, []int{9}, s.history[3], "the history was made again")
	require.Equal(t, before, s.history[4], "the history was made again")
	require.Zero(t, s.pace, "told once, whatever the length")
}

// A run does not take the pace of the run before: a searcher whose first
// run had a time limit, and ended before a twentieth of it, makes another
// that is given its moves, and that one waits for no pace.
func TestARunDoesNotTakeThePaceOfTheRunBefore(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	s := sharing(t, p, o, 0.1)
	s.construct()
	s.current = s.snapshot()

	s.startHistory(ctx, SearchOptions{})
	require.Positive(t, s.pace)

	s.startHistory(t.Context(), SearchOptions{Iterations: 100})
	require.Zero(t, s.pace)
	require.Len(t, s.history, 1000)

	// As if four minutes of the hour of the first run had passed: nothing
	// is told to the second.
	s.paced = time.Now().Add(-4 * time.Minute)
	s.paceHistory(101)
	require.Len(t, s.history, 1000)
}
