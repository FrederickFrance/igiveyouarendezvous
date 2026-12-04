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

// TestCutStartsAgainstBruteForce searches the small problems of the
// exhaustive comparisons with cuts from two interviews, of the beginnings
// of the plans as well as of their ends, and trims: the schedules
// hold, and are the best there is.
func TestCutStartsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	two := 2

	for _, family := range []struct {
		name   string
		stream uint64
		draw   func(*rand.Rand) (*planning.Problem, planning.Options)
		n      int
	}{
		{"random", 7, randomProblem, 60},
		{"deep", 31, randomDeep, 60},
	} {
		for seed := range planning.DeepSeeds(t, family.n) {
			t.Run(fmt.Sprint(family.name, " seed ", seed), func(t *testing.T) {
				t.Parallel()

				p, o := family.draw(rand.New(rand.NewPCG(seed, family.stream)))

				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
				so := planning.SearchOptions{Seed: 1, Iterations: searchIterations, CutFrom: &two}
				s, err := planning.Search(ctx, p, o, so)

				cancel()

				require.NoError(t, err, "seed %d", seed)
				require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

				best, _ := bestSchedule(t, p, o)
				requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
			})
		}
	}
}
