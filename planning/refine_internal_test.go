package planning

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// greedySearcher builds the searcher of a random forum and runs the greedy
// on it, as run does before the pass.
func greedySearcher(t *testing.T, seed uint64) (*searcher, Options, []int) {
	t.Helper()

	p, o := randomForum(rand.New(rand.NewPCG(seed, 0x5bd1e995)))

	in, err := newInstance(p, o)
	require.NoError(t, err, "seed %d", seed)

	prep, err := prepare(in, nil)
	require.NoError(t, err, "seed %d", seed)

	s, err := newSearcher(in, seed)
	require.NoError(t, err, "seed %d", seed)

	s.apply(prep)
	order := s.greedy()

	return s, o, order
}

// plansOf copies the plans of the candidates, to compare them later.
func plansOf(s *searcher) [][]placed {
	plans := make([][]placed, len(s.plans))
	for c, plan := range s.plans {
		plans[c] = slices.Clone(plan)
	}

	return plans
}

// The pass after the greedy never makes the schedule worse, keeps every
// rule, and does make it better: the first place found is seldom the best.
func TestTheRefinementNeverMakesTheScheduleWorse(t *testing.T) {
	t.Parallel()

	better := 0

	for seed := range deepSeeds(t, 40) {
		s, o, order := greedySearcher(t, seed)
		before := s.score()

		s.refine(t.Context(), order)

		after := s.score()
		require.LessOrEqual(t, compare(after, before), 0, "seed %d: %v after the pass, %v before", seed, after, before)
		require.True(t, s.fair(), "seed %d", seed)
		requireCounters(t, s, seed, 0)
		requireValid(t, s, o, seed, 0)

		if compare(after, before) < 0 {
			better++
		}
	}

	require.Positive(t, better, "the pass never did better than the greedy")
}

// The pass moves only the candidates it is given: those the greedy has just
// placed, and never the ones of a schedule to resume from.
func TestTheRefinementMovesOnlyTheCandidatesItIsGiven(t *testing.T) {
	t.Parallel()

	moved := 0

	for seed := range deepSeeds(t, 40) {
		s, _, order := greedySearcher(t, seed)
		given, kept := order[:len(order)/2], order[len(order)/2:]
		before := plansOf(s)

		s.refine(t.Context(), given)

		for _, c := range kept {
			require.Equal(t, before[c], s.plans[c], "seed %d: candidate %d was not given to the pass", seed, c)
		}

		for _, c := range given {
			if !slices.Equal(before[c], s.plans[c]) {
				moved++
			}
		}
	}

	require.Positive(t, moved, "the pass moved nobody it was given")
}

// The time of the pass is part of the time of the search: past the
// deadline, it changes nothing.
func TestTheRefinementStopsAtTheDeadline(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for seed := range deepSeeds(t, 10) {
		s, _, order := greedySearcher(t, seed)
		before := plansOf(s)

		s.refine(ctx, order)
		require.Equal(t, before, plansOf(s), "seed %d", seed)
	}
}

// Where a recruiter receives several candidates at once, the pass is not
// made: the schedule of the greedy is left as it is.
func TestTheRefinementLeavesTheSittingsAlone(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 20) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x5bd1e995)))
		p.Recruiters[0].Capacity = 2

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		prep, err := prepare(in, nil)
		require.NoError(t, err, "seed %d", seed)

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)

		s.apply(prep)

		order := s.greedy()
		before := plansOf(s)

		s.refine(t.Context(), order)
		require.Equal(t, before, plansOf(s), "seed %d", seed)
	}
}

// The pass tries again the candidates the greedy left out, at their best
// place, which tries every order of their interviews: on busy forums, it
// finds room for some of them.
func TestTheRefinementPlacesCandidatesTheGreedyLeftOut(t *testing.T) {
	t.Parallel()

	placed := 0

	for seed := range deepSeeds(t, 40) {
		s, o, order := greedySearcher(t, seed)

		left := func() int {
			n := 0

			for _, c := range order {
				if len(s.plans[c]) == 0 {
					n++
				}
			}

			return n
		}

		before := left()

		s.refine(t.Context(), order)
		require.LessOrEqual(t, left(), before, "seed %d", seed)
		requireValid(t, s, o, seed, 0)

		placed += before - left()
	}

	require.Positive(t, placed, "the pass placed nobody the greedy left out")
}

// countdown is a context that is done after a number of looks at it.
type countdown struct {
	context.Context

	left int
}

func (c *countdown) Err() error {
	if c.left <= 0 {
		return context.DeadlineExceeded
	}

	c.left--

	return nil
}

// The deadline stops the second step too: when it falls between the two
// steps, nobody left out is placed.
func TestTheRefinementStopsAtTheDeadlineBetweenItsSteps(t *testing.T) {
	t.Parallel()

	stopped := 0

	for seed := range deepSeeds(t, 40) {
		s, _, order := greedySearcher(t, seed)
		s.refine(t.Context(), order)

		placed := false

		again, _, _ := greedySearcher(t, seed) // the same greedy, the same order
		for _, c := range order {
			placed = placed || (len(again.plans[c]) == 0 && len(s.plans[c]) > 0)
		}

		if !placed {
			continue // the second step had nothing to do here
		}

		left := map[int]bool{}

		for _, c := range order {
			left[c] = len(again.plans[c]) == 0
		}

		again.refine(&countdown{Context: t.Context(), left: len(order)}, order) // the first step, and no more

		for _, c := range order {
			if left[c] {
				require.Empty(t, again.plans[c], "seed %d: candidate %d placed past the deadline", seed, c)
			}
		}

		stopped++
	}

	require.Positive(t, stopped, "no seed where the second step places somebody")
}

// The pass never leaves out a candidate the greedy placed, even when the
// objectives would rather have nobody (only the time the recruiters spend
// counts here) and their best place is none: their own place stands.
func TestTheRefinementKeepsEveryoneTheGreedyPlaced(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 40) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x5bd1e995)))
		o.Objectives = []Objective{MinRecruiterSpan}

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		prep, err := prepare(in, nil)
		require.NoError(t, err, "seed %d", seed)

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)

		s.apply(prep)

		order := s.greedy()
		placed := []int{}

		for _, c := range order {
			if len(s.plans[c]) > 0 {
				placed = append(placed, c)
			}
		}

		s.refine(t.Context(), order)

		for _, c := range placed {
			require.NotEmpty(t, s.plans[c], "seed %d: candidate %d left out by the pass", seed, c)
		}
	}
}
