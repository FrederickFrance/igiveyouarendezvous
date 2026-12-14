package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestCrossingsAgainstBruteForce compares Search with an exhaustive search
// on small random problems that cross what the other comparisons keep
// apart: the guests and the required candidates of randomGuests, with
// rooms, an order between candidates, a cap on how far the breaks of the
// recruiters may differ, places and journeys, time between the interviews
// of a recruiter, and ranks.
//
// Each of those has tests of its own, and that is how the guests went
// wrong: every rule held where it was tested, alone, and gave way where it
// met another one — a guest with a required candidate, a guest in a panel.
// Few problems are drawn here on an ordinary run; the weekly deep run
// draws thousands (see planning.DeepSeeds).
func TestCrossingsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomCrossing(rand.New(rand.NewPCG(seed, 23)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			best := bestSchedule(t, p, o)
			if best.values == nil { // no schedule holds the required candidates
				require.ErrorContains(t, err, "required, and left out of the schedule", "seed %d", seed)

				return
			}

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			// A bound is a value no schedule beats: not even the best of all.
			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
				}
			}
		})
	}
}

// randomCrossing draws a problem of randomGuests and adds, each now and
// then, rooms, a cap on the spread of the breaks, an order between two
// candidates, places, a gap for a recruiter and ranks.
func randomCrossing(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p, o := randomGuests(rnd)

	if rnd.IntN(3) == 0 {
		o.Rooms = 1 + rnd.IntN(2)
	}

	if rnd.IntN(5) == 0 {
		spread := rnd.IntN(2)
		o.BreakSpread = &spread
	}

	if rnd.IntN(3) == 0 {
		pair := rnd.Perm(3)[:2]
		p.Precedences = []planning.Precedence{{Before: pair[0], After: pair[1]}}
	}

	if rnd.IntN(4) == 0 { // places, and the recruiters travel between them
		for c := range p.Candidates {
			p.Candidates[c].Place = []string{"", "Lyon", "Paris", "Nice"}[rnd.IntN(4)]
		}

		p.Travel = planning.Travel{Default: new(time.Hour), Journeys: []planning.Journey{{From: "Lyon", To: "Paris", Duration: 30 * time.Minute}}}

		// The alternatives of one choice of a candidate, now and then, are
		// each at a place of their own (see Request.Place).
		placed := map[int]int{} // candidate: the meeting of their choice with places

		for r := range p.Requests {
			req := &p.Requests[r]
			if req.Choice == 0 || rnd.IntN(2) == 0 {
				continue
			}

			if m, ok := placed[req.Candidate]; ok && m != req.Meeting {
				continue
			}

			placed[req.Candidate] = req.Meeting
			p.Requests[r].Place = []string{"Lyon", "Paris", "Nice"}[rnd.IntN(3)]
		}
	}

	if rnd.IntN(4) == 0 {
		p.Recruiters[rnd.IntN(3)].MinGap = 30 * time.Minute // a break after each of their interviews
	}

	// Ranks, where they are allowed: outside the meetings and the
	// interviews with everybody, and without a panel, whose members a
	// candidate meets with one rank.
	if rnd.IntN(3) == 0 && len(p.Panels) == 0 {
		for r := range p.Requests {
			req := &p.Requests[r]
			if !p.Candidates[req.Candidate].Together && req.Meeting == 0 {
				p.Requests[r].Rank = rnd.IntN(3)
			}
		}

		// The alternatives of a choice share their rank.
		for r := range p.Requests {
			req := &p.Requests[r]
			if q := slices.IndexFunc(p.Requests, func(q planning.Request) bool {
				return req.Choice > 0 && q.Candidate == req.Candidate && q.Choice == req.Choice && q.Meeting == req.Meeting
			}); q >= 0 {
				p.Requests[r].Rank = p.Requests[q].Rank
			}
		}
	}

	return p, o
}
