package planning_test

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// On a problem without a choice the compound move has nobody to make way,
// and the setting changes nothing: the move is not drawn, and the search
// is the usual one, move for move. Nor is it with a choice inside a
// meeting only, where nobody is met alone: the last candidate meets two
// recruiters of four together, one pair or the other.
func TestTheCompoundMoveChangesNothingWithoutAChoice(t *testing.T) {
	t.Parallel()

	for seed := range uint64(6) {
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 68)), 30)

		if seed%2 == 1 {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, planning.Candidate{Name: "jury"})
			p.Requests = append(p.Requests,
				planning.Request{Candidate: c, Recruiter: 0, Meeting: 1, Choice: 1},
				planning.Request{Candidate: c, Recruiter: 1, Meeting: 1, Choice: 1},
			)
		}

		search := func(share float64) *planning.Schedule {
			pr := planning.DefaultProfile()
			pr.Compound = share

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 600, Profile: &pr})
			require.NoError(t, err)

			return s
		}

		usual, with := search(0), search(0.2)
		require.Equal(t, usual.Interviews, with.Interviews, "seed %d", seed)
		require.Equal(t, usual.Scores, with.Scores, "seed %d", seed)
	}
}
