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

// TestKempeExchangesAgainstBruteForce compares the search, half of its
// moves Kempe exchanges, with every schedule there is, on the small
// problems of the crossings — guests, rooms, precedences, places and
// journeys, pauses — under the objectives on waiting the exchanges are
// for: they must never cost the optimum, nor break a rule.
func TestKempeExchangesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomCrossing(rand.New(rand.NewPCG(seed, 31)))
			o.Objectives = []planning.Objective{
				planning.MaxMeetings, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle,
			}

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: searchIterations, Kempe: new(0.5)})

			cancel()

			best := bestSchedule(t, p, o)
			if best.values == nil { // no schedule holds the required candidates
				require.ErrorContains(t, err, "required, and left out of the schedule", "seed %d", seed)

				return
			}

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}

// fiveRecruiters is the morning of forumOfFive (kempe_internal_test.go),
// from outside: A to E meet in pairs, m1 A and B, m2 B and C, m3 A and D,
// m4 D and E, an hour each; the schedule given starts them at nine, ten,
// eleven and ten, so that A waits at ten, and fixes m2 if asked.
func fiveRecruiters(fixed bool) (*planning.Problem, planning.Options, *planning.Schedule) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}, {Name: "E"}}}
	pairs := [][]int{{0, 1}, {1, 2}, {0, 3}, {3, 4}}

	for c, pair := range pairs {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("m", c+1), Together: true})

		for _, h := range pair {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
		}
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   time.Hour,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle},
	}

	start := &planning.Schedule{}

	for c, hour := range []time.Duration{9, 10, 11, 10} {
		start.Interviews = append(start.Interviews, planning.Interview{
			Candidate: c, Recruiters: pairs[c], Requests: []int{2 * c, 2*c + 1},
			Start: hour * time.Hour, End: (hour + 1) * time.Hour, Fixed: fixed && c == 1,
		})
	}

	return p, o, start
}

// The share asked for reaches the search: from the schedule where A waits,
// one move, a Kempe exchange from whichever interview it draws, closes the
// wait — each of the four has a time to exchange with that does.
func TestOneKempeExchangeClosesTheWait(t *testing.T) {
	t.Parallel()

	p, o, start := fiveRecruiters(false)

	for seed := range uint64(10) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 1, Workers: 1, Start: start, Kempe: new(1.0)})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 0, valueOf(t, s.Scores, planning.MinRecruiterIdle), "seed %d", seed)
	}
}

// A meeting fixed in the schedule to start from stays where it is, though
// every move is a Kempe exchange: it is in the way of the chains through
// it, and none takes it along. Here m2 is fixed at ten, in the chain of m1
// that would close the wait of A by exchanging nine and ten; the wait
// closes the other way, m3 and m4 exchanging ten and eleven.
func TestAKempeChainLeavesTheFixedAlone(t *testing.T) {
	t.Parallel()

	p, o, start := fiveRecruiters(true)

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Workers: 1, Start: start, Kempe: new(1.0)})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 4)

	for _, iv := range s.Interviews {
		if iv.Candidate == 1 {
			require.True(t, iv.Fixed)
			require.Equal(t, 10*time.Hour, iv.Start, "m2 stays at ten")
		}
	}

	require.Equal(t, 0, valueOf(t, s.Scores, planning.MinRecruiterIdle), "nobody waits")
}

// TestTheSearchExchangesAlongChainsByDefault runs the same seeds three
// times on big problems, with the waiting objectives the exchanges are
// for: left alone, the share of Kempe exchanges is DefaultKempe, and the
// search goes exactly the way it goes when that share is asked for, report
// after report, to the same schedule; asked for nought, it goes another way
// on some of them, so that the comparison tells the default apart.
func TestTheSearchExchangesAlongChainsByDefault(t *testing.T) {
	t.Parallel()

	type report struct {
		iterations int
		scores     []planning.Score
	}

	run := func(p *planning.Problem, o planning.Options, seed uint64, kempe *float64) ([]report, *planning.Schedule) {
		var reports []report

		so := planning.SearchOptions{Seed: seed, Iterations: 3000, Workers: 1, Kempe: kempe, Progress: func(pr planning.Progress) {
			reports = append(reports, report{pr.Iterations, pr.Scores})
		}}

		s, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err, "seed %d", seed)

		return reports, s
	}

	require.InDelta(t, 0.1, planning.DefaultKempe, 1e-12, "one move in ten, as the documentation says")

	apart := 0

	for seed := range uint64(4) {
		p, o := randomBigOf(rand.New(rand.NewPCG(seed, 43)), 12)
		for c := range p.Candidates { // among so many parts, one may need what nobody can give
			p.Candidates[c].Required = false
		}

		o.Objectives = []planning.Objective{
			planning.MaxMeetings, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle,
		}

		left, ls := run(p, o, seed, nil)
		asked, as := run(p, o, seed, new(planning.DefaultKempe))
		never, _ := run(p, o, seed, new(0.0))

		require.Equal(t, asked, left, "seed %d", seed)
		require.Equal(t, as.Interviews, ls.Interviews, "seed %d", seed)

		if !slices.EqualFunc(left, never, func(a, b report) bool { return a.iterations == b.iterations }) {
			apart++
		}
	}

	require.Positive(t, apart, "nought goes another way on some seed")
}
