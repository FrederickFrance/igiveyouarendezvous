package planning

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A deviation is a whole score: what it allows on an objective is never paid
// on one before it, and what comes after the one it gives way on is free.
func TestTheDeviationFollowsTheOrderOfTheObjectives(t *testing.T) {
	t.Parallel()

	s := &searcher{}
	s.best.score = []int{-5, 2, 0}
	s.current.score = []int{-5, 3, 0}

	for _, c := range []struct {
		allowed, score []int
		kept           bool
	}{
		{nil, []int{-5, 4, 0}, false},
		{[]int{0, 2, 0}, []int{-5, 4, -1}, true},
		{[]int{0, 2, 0}, []int{-5, 4, 0}, true},
		{[]int{0, 2, 0}, []int{-5, 4, 1}, false},
		{[]int{0, 2, 0}, []int{-5, 5, -9}, false},
		{[]int{0, 2, 0}, []int{-4, 0, 0}, false},
		{[]int{1, -3, 0}, []int{-4, -1, 0}, true},
		{[]int{1, -3, 0}, []int{-4, 0, 0}, false},
		{[]int{1, -3, 0}, []int{-5, 99, 99}, true},
	} {
		s.allowed = c.allowed
		require.Equal(t, c.kept, s.deviated(c.score), "%v, allowed %v", c.score, c.allowed)
	}

	// Worse than the current schedule alone, as after a shake: the best one
	// is what counts.
	s.allowed, s.current.score = nil, []int{-6, 0, 0}
	require.True(t, s.deviated([]int{-5, 2, 0}), "as good as the best one")
}

// The last worsenings are kept, each by how much worse than the current
// schedule it was.
func TestTheLastWorseningsAreKept(t *testing.T) {
	t.Parallel()

	s := &searcher{}
	s.best.score, s.current.score = []int{0}, []int{10}

	for i := range worsenings + 3 {
		s.deviated([]int{11 + i})
	}

	require.Len(t, s.worsened, 200, "as the readmes say")
	require.Equal(t, [][]int{{worsenings + 1}, {worsenings + 2}, {worsenings + 3}, {4}}, s.worsened[:4])
}

// The deviation allowed is the worsening of a rank that shrinks to none
// along the moves, or along the time.
func TestTheDeviationShrinks(t *testing.T) {
	t.Parallel()

	s := &searcher{prof: Profile{Deviation: 0.1}}
	s.startDeviation(1000)
	s.deviates = true // its best schedule leads

	for i := range 200 {
		s.worsened = append(s.worsened, []int{0, 200 - i}) // 1 to 200, the worst first
	}

	first := slices.Clone(s.worsened[0])

	for _, c := range []struct {
		it, allowed int
	}{{50, 19}, {51, 19}, {100, 18}, {500, 10}, {750, 5}, {1000, 0}} {
		s.paceDeviation(c.it, 1000)

		if c.allowed == 0 {
			require.Nil(t, s.allowed, "move %d", c.it)
		} else {
			require.Equal(t, []int{0, c.allowed}, s.allowed, "move %d", c.it)
		}
	}

	require.Equal(t, first, s.worsened[0], "the worsenings stay in the order they came")

	s.backFrom, s.backTime = time.Now().Add(-time.Minute), 2*time.Minute
	s.paceDeviation(50, 0)
	require.InDelta(t, 10, s.allowed[1], 1, "half of the time")

	s.worsened = s.worsened[:4]
	s.paceDeviation(100, 1000)
	require.Nil(t, s.allowed, "a tenth of four is none")

	s.backFrom = time.Now().Add(-3 * time.Minute)
	s.paceDeviation(100, 0)
	require.Nil(t, s.allowed, "the time is over")
}

// The deviation needs moves or a time to shrink along, and a profile that
// asks for it; each run starts its own, with the history.
func TestWhenTheDeviationAccepts(t *testing.T) {
	t.Parallel()

	s := &searcher{prof: Profile{Deviation: 0.1}, worsened: [][]int{{1}}, worsenedAt: 1, allowed: []int{1}, deviates: true}
	s.startDeviation(0)
	require.False(t, s.mayDeviate, "neither moves nor time")
	require.False(t, s.deviates)
	require.Empty(t, s.worsened)
	require.Zero(t, s.worsenedAt)
	require.Nil(t, s.allowed)

	s.paceDeviation(50, 0)
	require.Nil(t, s.allowed)

	s.backTime = time.Minute
	s.startDeviation(0)
	require.True(t, s.mayDeviate)
	require.False(t, s.deviates, "not before its best schedule leads")

	s.prof.Deviation = 0
	s.startDeviation(100)
	require.False(t, s.mayDeviate)

	// A mended move is kept when it is no worse than the current schedule
	// only, and what it is worse by is no measure of the others.
	s = &searcher{deviates: true, mended: true, allowed: []int{9}}
	s.best.score, s.current.score = []int{0}, []int{1}
	require.False(t, s.accepts([]int{2}, 0))
	require.Empty(t, s.worsened)

	s.mended = false
	require.True(t, s.accepts([]int{2}, 0))
	require.True(t, s.accepts([]int{1}, 0))
	require.Len(t, s.worsened, 1, "a schedule as good is no worsening")
}

// The search accepts by its history until it goes back to its best schedule
// and that one is proven the best on the first objective, and by the
// deviation from there; never with candidates held out, nor when the profile
// does not ask for it.
func TestTheDeviationWaitsForTheFirstObjective(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.prof.Deviation = 0.05
	s.current = s.snapshot()
	s.best = s.current
	s.best.score = slices.Clone(s.bound)
	s.best.score[0]++ // short of its bound by one
	s.wentBack = 1
	s.startDeviation(100)

	s.paceDeviation(1, 100)
	require.False(t, s.deviates, "somebody is left to serve")

	s.best.score[0] = s.bound[0]
	s.best.score[1] = s.bound[1] + 1
	s.heldOut = []int{0}
	s.paceDeviation(2, 100)
	require.False(t, s.deviates, "a candidate is held out")

	s.heldOut, s.wentBack = nil, 0
	s.paceDeviation(3, 100)
	require.False(t, s.deviates, "it has not gone back yet")

	s.wentBack = 1
	s.paceDeviation(3, 100)
	require.True(t, s.deviates, "at any move, and whatever the second objective")

	s.prof.Deviation = 0
	s.startDeviation(100)
	s.paceDeviation(4, 100)
	require.False(t, s.deviates)
}

// The first objective is all of its criteria, one for each priority, and what
// the search puts before it, the candidates required for one, counts too.
func TestTheFirstObjectiveIsAllOfIt(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		crit  []criterion
		needs int // how many criteria are to be proven, the first ones
	}{
		{[]criterion{{obj: MaxMeetings}, {obj: MinRecruiterBreaks}}, 1},
		{[]criterion{{obj: MaxMeetings}}, 1},
		{[]criterion{{obj: MaxPriorities, level: 3}, {obj: MaxPriorities, level: 2}, {obj: MaxPriorities, level: 1}, {obj: MaxMeetings}}, 3},
		{[]criterion{{required: true}, {obj: MaxPriorities, level: 2}, {obj: MaxPriorities, level: 1}, {obj: MaxMeetings}}, 3},
		{[]criterion{{broken: true}, {required: true}, {obj: MaxMeetings}, {returns: true}}, 3},
		{[]criterion{{obj: MaxUrgency, level: 1}, {obj: MaxUrgency, level: 2}, {returns: true}}, 2},
	} {
		s := &searcher{crit: c.crit, bound: make([]int, len(c.crit))}

		for proven := range len(c.crit) + 1 {
			s.best.score = make([]int, len(c.crit))
			for i := proven; i < len(c.crit); i++ {
				s.best.score[i] = 1 // short of its bound
			}

			require.Equal(t, proven >= c.needs, s.leads(), "%v, the first %d proven", c.crit, proven)
		}
	}
}

// A search with a time limit alone, as the command makes it, deviates too.
func TestATimedSearchDeviates(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)

	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()

	s.run(ctx, SearchOptions{}, func(*searcher, int) {})
	require.True(t, s.leads(), "everybody is served, or this shows nothing")
	require.True(t, s.deviates)
	require.NotEmpty(t, s.worsened)
}

// A search that accepts by the deviation gives a schedule that holds, the
// same one for a seed, and not the one of the history.
func TestASearchWithADeviation(t *testing.T) {
	t.Parallel()

	runs := func(deviation float64, so SearchOptions, moves int) solution {
		s := crowdSearcher(t)
		s.prof.Deviation = deviation

		done := 0
		s.run(t.Context(), so, func(*searcher, int) { done++ })
		require.Positive(t, done)

		for c := range s.plans {
			s.set(c, nil)
		}

		s.putAll(s.best.plans)
		require.Equal(t, s.best.score, s.score(), "the best schedule is the one its score says")
		require.Equal(t, moves, s.moves)

		return s.best
	}

	so := SearchOptions{Iterations: 3000}
	kept := runs(0.2, so, 3000)
	require.Equal(t, kept, runs(0.2, so, 3000), "one seed, one schedule")
	require.NotEqual(t, kept.plans, runs(0, so, 3000).plans, "the setting is read")
}

// The deviation does what it is for: with the same moves, and everybody
// served either way, the search ends with fewer breaks far more often than
// with its history all along.
func TestDeviatingFindsBetterSchedules(t *testing.T) {
	t.Parallel()

	p, o := meetings()
	better, worse := 0, 0

	never := DefaultProfile()
	never.Deviation = 0

	for seed := range uint64(8) {
		with, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 6000, Workers: 1})
		require.NoError(t, err)
		require.True(t, with.Scores[0].Proven, "everybody is served")

		without, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 6000, Workers: 1, Profile: &never})
		require.NoError(t, err)

		switch c := compareScores(with.Scores, without.Scores); {
		case c < 0:
			better++
		case c > 0:
			worse++
		}
	}

	t.Logf("better %d, worse %d", better, worse)
	require.Greater(t, better, 2*worse)
}
