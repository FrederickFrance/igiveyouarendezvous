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
// the moves the search will make, a hundred at least, and the history of the
// profile at most, which a search long enough keeps.
func TestTheShareOnlyShortensTheHistory(t *testing.T) {
	t.Parallel()

	usual := DefaultProfile()
	require.InDelta(t, 0.03, usual.HistoryShare, 0, "the default profile has a share")
	require.Equal(t, 1000, usual.History)

	for moves, want := range map[float64]int{
		0:             100, // nothing to take a share of: a hundred at least
		100:           100, // 3 moves
		2000:          100, // 60
		3333:          100, // 99.99, rounded
		3400:          102,
		5010:          150, // 150.3, rounded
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

	// A history shorter than a hundred moves stays what the profile says.
	short := DefaultProfile()
	short.History = 4

	require.Equal(t, 4, short.sharedHistory(100))
	require.Equal(t, 4, short.sharedHistory(1_000_000))

	require.InDelta(t, 2000, expectedMoves(100, time.Second, 20*time.Second), 1e-9)
	require.InDelta(t, 50, expectedMoves(100, 2*time.Second, time.Second), 1e-9)
}

// A run that is given its moves has their share for its history from the
// start, with a time limit too — the moves decide, and no pace is waited
// for — and tells it once. A turn before the changes of a replanning,
// whose moves are not those the search was given, keeps the history of
// the profile, and so does a run that is given a patience and no time
// limit, or no share.
//
// The share was once for a time limit alone: a run given its moves kept
// the history of the profile.
func TestARunGivenItsMovesHasTheirShareFromTheStart(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)
	nobody := func(*searcher, int) {}

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	for _, c := range []struct {
		ctx   context.Context //nolint:containedctx // a case of the table
		moves int
		want  int
	}{{t.Context(), 100, 100}, {t.Context(), 750, 100}, {t.Context(), 5000, 150}, {ctx, 5000, 150}, {t.Context(), 40_000, 1000}} {
		var told [][4]int

		s := sharing(t, p, o, 0.03)
		s.shortened = func(given bool, made, expected, from, to int) {
			require.True(t, given, "the moves are given, not counted at a pace")

			told = append(told, [4]int{made, expected, from, to})
		}
		s.run(c.ctx, SearchOptions{Iterations: c.moves}, nobody)

		require.Len(t, s.history, c.want, "%d moves", c.moves)
		require.Zero(t, s.pace, "a run that is given its moves waits for no pace")
		require.Equal(t, c.moves, s.moves)

		if c.want == 1000 {
			require.Empty(t, told, "the history of the profile: nothing to tell")

			continue
		}

		require.Equal(t, [][4]int{{0, c.moves, 1000, c.want}}, told, "%d moves", c.moves)
	}

	// The moves of a turn are its own: the history of the profile, with a
	// time limit too, which a turn has when the search has one.
	for _, turn := range []context.Context{t.Context(), ctx} {
		s := sharing(t, p, o, 0.03)
		s.shortened = func(bool, int, int, int, int) { require.Fail(t, "a turn tells nothing") }
		s.run(turn, SearchOptions{Iterations: 500, turns: true}, nobody)
		require.Len(t, s.history, 1000)
		require.Zero(t, s.pace, "a turn waits for no pace")
	}

	s := sharing(t, p, o, 0.03)
	s.run(t.Context(), SearchOptions{Patience: 30 * time.Millisecond}, nobody)
	require.Len(t, s.history, 1000)
	require.Zero(t, s.pace)

	// Without a share, neither the moves nor a time limit set anything.
	s = sharing(t, p, o, 0)
	s.run(t.Context(), SearchOptions{Iterations: 2000}, nobody)
	require.Len(t, s.history, 1000)

	limited, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()

	s = sharing(t, p, o, 0)
	s.run(limited, SearchOptions{}, nobody)
	require.Len(t, s.history, 1000)
	require.Zero(t, s.pace)
}

// With a time limit and no number of moves, the run starts with the
// history of the profile and sets it once, when a twentieth of its time
// has passed: to the share of the moves it then expects to make, at the
// pace of those it made, which is what it tells. The history of the
// profile is long here, for the share to be the length. A machine too
// slow for the run to make enough moves in the first limit — under the
// race detector — is given a longer one.
//
// The length was once compared with the moves made in the end, within a
// factor of three: on a busy machine the pace of the first twentieth is
// not that of the whole, and the test failed there, the code being right.
func TestTheHistoryOfATimeLimitIsSetOnceTheRunKnowsItsPace(t *testing.T) {
	t.Parallel()

	const share = 0.01

	p, o := crowd(rand.New(rand.NewPCG(3, 69)), 40)

	for _, limit := range []time.Duration{600 * time.Millisecond, 4 * time.Second} {
		ctx, cancel := context.WithTimeout(t.Context(), limit)

		var told [][4]int

		s := sharing(t, p, o, share)
		s.prof.History = maxHistory
		s.shortened = func(given bool, made, expected, from, to int) {
			require.False(t, given, "counted at a pace, not given")

			told = append(told, [4]int{made, expected, from, to})
		}
		s.run(ctx, SearchOptions{}, func(*searcher, int) {})

		cancel()

		if s.moves <= 20*pacing {
			continue // too few moves for the run to tell anything
		}

		require.Zero(t, s.pace, "the length was never set")
		require.Len(t, told, 1, "set once, and told")

		made, expected, from, to := told[0][0], told[0][1], told[0][2], told[0][3]
		require.Equal(t, maxHistory, from)
		require.GreaterOrEqual(t, made, pacing, "twenty moves at least tell a pace")
		require.GreaterOrEqual(t, expected, made)
		require.LessOrEqual(t, made, s.moves)
		require.Equal(t, s.prof.sharedHistory(float64(expected)), to, "the share of the %d moves expected", expected)
		require.Len(t, s.history, to, "%d moves made in the end", s.moves)

		return
	}

	require.Fail(t, "too few moves, even in four seconds, for the test to tell anything")
}

// The length of a history made again is the share of the moves the search
// tells it expects, a whole number, to the move: 141 moves in 73 ms are
// the pace of 1931.5 in a second, told as 1932, and three tenths of 1932
// are 580.
//
// The share was once taken of the moves before they were rounded, 579
// here: one line in ten of those told did not add up.
func TestTheLengthIsTheShareOfTheMovesTold(t *testing.T) {
	t.Parallel()

	pr := DefaultProfile()
	pr.HistoryShare = 0.3

	expected, length := pr.paced(141, 73*time.Millisecond, time.Second)
	require.Equal(t, 1932, expected)
	require.Equal(t, 580, length)
	require.Equal(t, pr.sharedHistory(float64(expected)), length)

	// A hundred moves at least, and never more than the history of the
	// profile.
	_, length = pr.paced(200, 500*time.Millisecond, time.Second)
	require.Equal(t, 120, length)

	_, length = pr.paced(21, time.Second, time.Second)
	require.Equal(t, minSharedHistory, length)

	_, length = pr.paced(5000, 50*time.Millisecond, time.Second)
	require.Equal(t, pr.History, length)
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

	var told [][4]int

	s.shortened = func(given bool, made, expected, from, to int) {
		require.False(t, given)

		told = append(told, [4]int{made, expected, from, to})
	}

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
	require.Empty(t, told, "nothing is told before the history is made again")

	s.current.score = []int{7}
	s.paceHistory(101)
	require.Len(t, s.history, 150)
	require.Zero(t, s.pace)

	// Told once: a hundred moves made, some fifteen hundred in all, and a
	// history of a hundred and fifty where it was a thousand.
	require.Len(t, told, 1)
	require.Equal(t, 100, told[0][0])
	require.InDelta(t, 1500, told[0][1], 2)
	require.Equal(t, [2]int{1000, 150}, [2]int{told[0][2], told[0][3]})

	for _, score := range s.history {
		require.Equal(t, []int{7}, score, "the history starts again from the current schedule")
	}

	s.paced = time.Now().Add(-30 * time.Minute)
	s.paceHistory(102)
	require.Len(t, s.history, 150, "set once")
	require.Len(t, told, 1, "and told once")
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
	s.shortened = func(bool, int, int, int, int) { require.Fail(t, "a history that is kept is told as made again") }

	s.paceHistory(100_001)

	require.Len(t, s.history, 1000)
	require.Equal(t, []int{9}, s.history[3], "the history was made again")
	require.Equal(t, before, s.history[4], "the history was made again")
	require.Zero(t, s.pace, "told once, whatever the length")
}

// A run does not take the pace of the run before: a searcher whose first
// run had a time limit, and ended before a twentieth of it, makes another
// that is given its moves, and that one waits for no pace: its history is
// the share of its moves, set at the start.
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

	s.startHistory(t.Context(), SearchOptions{Iterations: 2000})
	require.Zero(t, s.pace)
	require.Len(t, s.history, 200, "a tenth of its two thousand moves")

	// As if four minutes of the hour of the first run had passed: nothing
	// is told to the second.
	s.paced = time.Now().Add(-4 * time.Minute)
	s.paceHistory(101)
	require.Len(t, s.history, 200)
}
