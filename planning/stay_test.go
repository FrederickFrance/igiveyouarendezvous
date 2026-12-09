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

// biased returns a day of two halves, 9:00 to 12:00 and 14:00 to 17:00, and
// one candidate, free all day, for half an hour with Xavier, who is free
// from eleven in the morning and all afternoon.
func biased(t *testing.T, objectives ...planning.Objective) (*planning.Problem, planning.Options) {
	t.Helper()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Xavier", Availability: []planning.Interval{
			{Start: clock(11, 0), End: clock(12, 0)}, {Start: clock(14, 0), End: clock(17, 0)},
		}}},
		Candidates: []planning.Candidate{{Name: "a"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}},
		Breaks:     []planning.Interval{{Start: clock(12, 0), End: clock(14, 0)}},
		Duration:   30 * time.Minute,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: objectives,
	}
	require.NoError(t, p.Validate(o))

	return p, o
}

// The time of day favours the morning: the candidate who arrives at nine
// for an interview at eleven leaves at half past, sooner than at half past
// two, and candidate-day-end takes it. They stayed two hours and a half
// though, and half an hour in the afternoon: candidate-stay counts that.
func TestAStayDoesNotFavourTheMorning(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		objective planning.Objective
		start     time.Duration
		value     int
	}{
		{planning.MinCandidateDayEnds, clock(11, 0), 11*60 + 30},
		{planning.MinCandidateStays, clock(14, 0), 30},
	} {
		t.Run(tc.objective.String(), func(t *testing.T) {
			t.Parallel()

			p, o := biased(t, planning.MaxMeetings, tc.objective)

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300})
			require.NoError(t, err)
			require.Len(t, s.Interviews, 1)
			require.Equal(t, tc.start, s.Interviews[0].Start)
			require.Equal(t, tc.value, s.Scores[1].Value)
		})
	}
}

// A candidate arrives when they are free: one free from ten, in a morning
// that opens at nine, stays from ten, and one free in two parts of the
// morning arrives at the start of the part that holds their first
// interview. An interview kept where they are not free arrives with it.
func TestAStayStartsWhenTheCandidateIsFree(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Xavier"}, {Name: "Yann"}},
		Candidates: []planning.Candidate{
			{Name: "a", Availability: []planning.Interval{{Start: clock(10, 0), End: clock(12, 0)}}},
			{Name: "b", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}, {Start: clock(10, 30), End: clock(12, 0)}}},
			{Name: "c"},
		},
		Requests: []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}, {Candidate: 2, Recruiter: 0}},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration:   30 * time.Minute,
		Objectives: []planning.Objective{planning.MinCandidateStays},
	}
	require.NoError(t, p.Validate(o))

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(11, 0), End: clock(11, 30)}, // from ten: 90
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{1}, Start: clock(11, 0), End: clock(11, 30)}, // from half past ten: 60
		{Candidate: 2, Recruiters: []int{0}, Requests: []int{2}, Start: clock(9, 0), End: clock(9, 30)},   // from nine: 30
	}}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 90+60+30, scores[0].Value)

	// b, kept at ten where they are not free (a fixed interview), arrives
	// at ten.
	s.Interviews[1].Start, s.Interviews[1].End = clock(10, 0), clock(10, 30)

	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 90+30+30, scores[0].Value)

	// So does everybody on a day before the new ones (Options.NotBefore),
	// which only holds the interviews fixed before.
	o.Days, o.NotBefore = 2, 1

	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 30+30+30, scores[0].Value)
}

// TestShortStaysAgainstBruteForce compares the search with every schedule
// there is, on the small sessions of randomSession asked for the stays:
// everybody heard, then the stays, then whichever objectives are drawn
// after them; on the sessions by half-days, a candidate in three is free
// both half-days, and the stays, not the clock, choose which.
func TestShortStaysAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	both := 0

	for seed := range planning.DeepSeeds(t, 30) {
		p, o := randomSession(rand.New(rand.NewPCG(seed, 63)))
		o.Objectives = append([]planning.Objective{planning.MaxMeetings, planning.MinCandidateStays},
			slices.DeleteFunc(o.Objectives[2:], func(obj planning.Objective) bool { return obj == planning.MinCandidateStays })...)

		for c := range p.Candidates {
			if len(o.Day) == 2 && c%3 == 2 {
				p.Candidates[c].Availability = nil
				both++
			}
		}

		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best, _ := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}

	require.Positive(t, both, "candidates free both half-days")
}
