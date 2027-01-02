package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestTheCrumbsFollowTheMoves walks the moves of the search, with a lunch:
// after each, the time lost that the search counts is what Evaluate reads
// in the schedule; and what the placement of an interview adds, by its
// guide, is what it adds once there.
func TestTheCrumbsFollowTheMoves(t *testing.T) {
	t.Parallel()

	lost, guided := 0, 0

	for seed := range deepSeeds(t, 30) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x5bd1e995)))
		o.Objectives = []Objective{MaxMeetings, MinRecruiterCrumbs, MinRecruiterIdle}
		o.Duration, o.Step = 30*time.Minute, 15*time.Minute
		o.Day = []Interval{{Start: 9 * time.Hour, End: 14 * time.Hour}}
		o.Breaks = []Interval{{Start: 12 * time.Hour, End: 13 * time.Hour}}
		o.UsefulBreak = []time.Duration{0, 40 * time.Minute, 20 * time.Hour}[seed%3] // an hour; not a number of slots; nothing is of use

		s := gatherer(t, p, o, seed)
		s.greedy()

		for move := range 150 {
			s.log = s.log[:0]
			s.move()

			scores, err := Evaluate(p, o, standing(s))
			require.NoError(t, err)
			require.Equal(t, scores[1].Value, s.score()[1]*int(o.Step/time.Minute), "seed %d, move %d", seed, move)
			lost += scores[1].Value
		}

		for c := range p.Candidates {
			plan := slices.Clone(s.plans[c])
			s.log = s.log[:0]
			s.set(c, nil)

			for _, o := range s.optionsOf[c][:1] {
				for _, start := range s.in.options[o].starts {
					if !s.free(o, start) {
						continue
					}

					n := s.extend(node{}, o, start)
					before := s.score()[1]
					s.set(c, []placed{{option: o, start: start}})
					require.Equal(t, s.score()[1]-before, n.crumbDelta, "seed %d, candidate %d, slot %d", seed, c, start)

					dst := make([]int, len(s.crit))
					s.vector(dst, c, &n)
					require.Equal(t, n.crumbDelta, dst[1], "what the placements are compared by")
					s.set(c, nil)

					guided++
				}
			}

			s.set(c, plan)
		}
	}

	require.Positive(t, lost)
	require.Greater(t, guided, 100) // on a third of the seeds too (DEEP_FEW)
}

// On days of any length, the words of 64 slots that the count reads are
// nothing to a wait: it is the same as counting the slots one by one.
func TestTheCrumbsOfALongDay(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(89, 64))

	for range 2000 {
		slots := 65 + rnd.IntN(200)
		s := &searcher{working: newBitset(slots), usefulSlots: 1 + rnd.IntN(12)}
		busy := newBitset(slots)

		for t := 0; t < slots; t += 1 + rnd.IntN(30) {
			busy.set(t, min(slots, t+1+rnd.IntN(6)), true)
		}

		s.working.set(0, slots, true)

		noon := rnd.IntN(slots - 8)
		s.working.set(noon, noon+rnd.IntN(8), false)

		first, last := busy.boundsIn(0, slots)
		want, run := 0, 0

		for t := first; t <= last; t++ {
			if s.working.has(t) && !busy.has(t) {
				run++

				continue
			}

			if run < s.usefulSlots {
				want += run
			}

			run = 0
		}

		require.Equal(t, want, s.countCrumbs(busy, first, last, 0, 0))
	}
}
