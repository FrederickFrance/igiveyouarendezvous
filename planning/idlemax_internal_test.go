package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// longestWaits returns a searcher on a random forum where the longest wait
// of a recruiter's day comes right after the meetings, after a greedy
// schedule and some moves.
func longestWaits(t *testing.T, seed uint64, moves int, objectives ...Objective) (*searcher, *Problem, Options) {
	t.Helper()

	p, o := randomForum(rand.New(rand.NewPCG(seed, 0x1f83d9abfb41bd6b)))
	o.Objectives = objectives

	s := gatherer(t, p, o, seed)
	s.greedy()

	for range moves {
		s.log = s.log[:0]
		s.move()
	}

	return s, p, o
}

// TestTheCountsOfFreeTimeFollowTheMoves walks the moves of the search and,
// after each, counts the recruiters' days by their free time again: the
// counts the search keeps and the longest of them are those of the days as
// they stand, and the longest wait is what Evaluate reads in the schedule.
func TestTheCountsOfFreeTimeFollowTheMoves(t *testing.T) {
	t.Parallel()

	waits, changes := 0, 0

	for seed := range deepSeeds(t, 30) {
		s, p, o := longestWaits(t, seed, 0, MaxMeetings, MinRecruiterIdleMax, MinRecruiterIdle)
		step := int(s.in.g.step / time.Minute)
		last := -1

		for move := range 200 {
			if move > 0 {
				s.log = s.log[:0]
				s.move()
			}

			counts := make([]int, len(s.idleCount))
			for _, free := range s.idle {
				counts[free]++
			}

			require.Equal(t, counts, s.idleCount, "seed %d, move %d", seed, move)
			require.Equal(t, slices.Max(s.idle), s.idleTop, "seed %d, move %d", seed, move)

			scores, err := Evaluate(p, o, standing(s))
			require.NoError(t, err)

			at := slices.IndexFunc(scores, func(sc Score) bool { return sc.Objective == MinRecruiterIdleMax })
			require.Equal(t, scores[at].Value, s.score()[s.idleMaxAt]*step, "seed %d, move %d", seed, move)

			if s.idleTop > 0 {
				waits++
			}

			if last >= 0 && s.idleTop != last {
				changes++
			}

			last = s.idleTop
		}
	}

	require.Positive(t, waits, "schedules where somebody waits")
	require.Positive(t, changes, "moves that change the longest wait")
}

// TestTheGuideOfTheLongestWaitIsItsTrueIncrease takes each candidate out in
// turn and, for every place where one of their interviews fits, compares
// what the guide says the longest wait will grow by with what it grows by
// once the interview is there: the same, whether it grows, stays or
// shrinks. The node of the placement and the vector the placements are
// compared by carry that number.
func TestTheGuideOfTheLongestWaitIsItsTrueIncrease(t *testing.T) {
	t.Parallel()

	longer, shorter, same := 0, 0, 0

	for seed := range deepSeeds(t, 30) {
		s, p, _ := longestWaits(t, seed, 40, MaxMeetings, MinRecruiterIdleMax)
		dst := make([]int, len(s.crit))

		for c := range p.Candidates {
			plan := slices.Clone(s.plans[c])
			s.log = s.log[:0]
			s.set(c, nil)

			for _, o := range s.optionsOf[c] {
				for _, start := range s.in.options[o].starts {
					if !s.free(o, start) {
						continue
					}

					guide := s.idleMaxIncrease(&s.in.options[o], start)

					n := s.extend(node{}, o, start)
					require.Equal(t, guide, n.topDelta, "seed %d", seed)

					s.vector(dst, c, &n)
					require.Equal(t, guide, dst[s.idleMaxAt], "seed %d", seed)

					before := s.idleTop
					s.set(c, []placed{{option: o, start: start}})
					require.Equal(t, s.idleTop-before, guide, "seed %d, candidate %d, option %d at slot %d", seed, c, o, start)
					s.set(c, nil)

					switch {
					case guide > 0:
						longer++
					case guide < 0:
						shorter++
					default:
						same++
					}
				}
			}

			s.set(c, plan)
		}
	}

	require.Positive(t, longer, "placements that lengthen the longest wait")
	require.Positive(t, shorter, "placements that shorten it")
	require.Positive(t, same, "placements that leave it as it is")
}

// TestWithoutTheLongestWaitNothingIsCounted: the counts are kept only when
// the objective is asked for.
func TestWithoutTheLongestWaitNothingIsCounted(t *testing.T) {
	t.Parallel()

	s, _, _ := longestWaits(t, 1, 20, MaxMeetings, MinRecruiterIdle)
	require.Nil(t, s.idleCount)
	require.Zero(t, s.idleTop)
	require.Negative(t, s.idleMaxAt)
}
