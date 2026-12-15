package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// With an interview kept from the schedule to start from, the scores count
// it, and so must their bounds and their proofs: a bound is a value no
// schedule that keeps it beats, and a proof is of the best of those
// schedules. The first interview of the best schedule there is is kept, the
// search goes on from there, and its scores are held against every
// schedule that keeps it.
func TestTheBoundsCountTheInterviewsKept(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			rnd := rand.New(rand.NewPCG(seed, 7))
			p, o := randomProblem(rnd)

			best := exhaustive(t, seed, p, o)
			if len(best.sched.Interviews) == 0 {
				return
			}

			kept := best.sched.Interviews[0]
			kept.Fixed = true
			start := &planning.Schedule{Interviews: []planning.Interview{kept}}

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: seed + 200, Iterations: 300, Workers: 1, Start: start})

			cancel()
			require.NoError(t, err, "seed %d", seed)

			keeping := bestScheduleKeeping(t, p, o, planning.DeepLimit(t), planning.DeepTooLarge, start.Interviews)

			if i := wrongBound(s.Scores, keeping.each); i >= 0 {
				t.Fatalf("seed %d: the bound %d of %v is beaten by a schedule that keeps the interview, which has %d",
					seed, s.Scores[i].Bound, s.Scores[i].Objective, keeping.each[i])
			}

			if i := wrongProof(s.Scores, keeping.values); i >= 0 {
				t.Fatalf("seed %d: %v said proven at %d, and the best schedule that keeps the interview has %d",
					seed, s.Scores[i].Objective, s.Scores[i].Value, keeping.values[i])
			}
		})
	}
}
