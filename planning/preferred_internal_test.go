package planning

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// wished draws the hours somebody prefers, or none.
func wished(rnd *rand.Rand) []Interval {
	if rnd.IntN(3) == 0 {
		return nil
	}

	from := 9*time.Hour + time.Duration(rnd.IntN(8))*30*time.Minute

	return []Interval{{Start: from, End: from + time.Duration(1+rnd.IntN(4))*45*time.Minute}}
}

// TestTheWishesFollowTheMoves walks the moves of the search: after each, the
// wishes it counts are those Evaluate reads in the schedule.
func TestTheWishesFollowTheMoves(t *testing.T) {
	t.Parallel()

	against := 0

	for seed := range deepSeeds(t, 30) {
		rnd := rand.New(rand.NewPCG(seed, 95))
		p, o := randomForum(rnd)
		o.Objectives = []Objective{MaxMeetings, MinUnpreferredHours, MinRecruiterIdle}
		o.Duration, o.Step = 30*time.Minute, 15*time.Minute
		o.Day = []Interval{{Start: 9 * time.Hour, End: 14 * time.Hour}}
		o.Breaks = []Interval{{Start: 12 * time.Hour, End: 13 * time.Hour}}

		for h := range p.Recruiters {
			p.Recruiters[h].Prefers = wished(rnd)
		}

		for c := range p.Candidates {
			p.Candidates[c].Prefers = wished(rnd)
		}

		s := gatherer(t, p, o, seed)
		s.greedy()

		for move := range 150 {
			s.log = s.log[:0]
			s.move()

			scores, err := Evaluate(p, o, standing(s))
			require.NoError(t, err)
			require.Equal(t, scores[1].Value, s.score()[1], "seed %d, move %d", seed, move)
			against += scores[1].Value
		}
	}

	require.Positive(t, against)
}
