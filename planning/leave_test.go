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

// leaving returns three recruiters and two candidates on a morning of four
// half hours: Xavier is there all morning, Yann from half past nine to half
// past ten, Zoé for the last half hour only; a meets all three and b meets
// Xavier.
func leaving(t *testing.T, objectives ...planning.Objective) (*planning.Problem, planning.Options) {
	t.Helper()

	half := 30 * time.Minute
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Xavier", Duration: half},
			{Name: "Yann", Duration: half, Availability: []planning.Interval{{Start: clock(9, 30), End: clock(10, 30)}}},
			{Name: "Zoé", Duration: half, Availability: []planning.Interval{{Start: clock(10, 30), End: clock(11, 0)}}},
		},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 0, Recruiter: 2}, {Candidate: 1, Recruiter: 0},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: objectives,
	}
	require.NoError(t, p.Validate(o))

	return p, o
}

// A candidate leaves when their last interview of the day ends, whenever
// the others were: the ends of the candidates' days are those times, added.
func TestTheCandidatesLeaveWhenTheirLastInterviewEnds(t *testing.T) {
	t.Parallel()

	p, o := leaving(t, planning.MaxMeetings, planning.MinCandidateDayEnds, planning.MinEndTimes)

	for _, tc := range []struct {
		starts   []time.Duration // a with Xavier, Yann and Zoé, then b with Xavier
		want     int
		earliest int
	}{
		// a is through at eleven whatever happens; b at ten, or at half past nine.
		{[]time.Duration{clock(9, 0), clock(9, 30), clock(10, 30), clock(9, 30)}, 660 + 600, 570 + 600 + 660 + 600},
		{[]time.Duration{clock(9, 30), clock(10, 0), clock(10, 30), clock(9, 0)}, 660 + 570, 600 + 630 + 660 + 570},
		// The order of the interviews in the schedule changes nothing.
		{[]time.Duration{clock(10, 0), clock(9, 30), clock(10, 30), clock(9, 0)}, 660 + 570, 630 + 600 + 660 + 570},
	} {
		s := &planning.Schedule{}
		for r, start := range tc.starts {
			s.Interviews = append(s.Interviews, planning.Interview{
				Candidate: p.Requests[r].Candidate, Recruiters: []int{p.Requests[r].Recruiter}, Requests: []int{r},
				Start: start, End: start + 30*time.Minute,
			})
		}

		require.NoError(t, planning.Check(p, o, s), "%v", tc.starts)

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Equal(t, tc.want, valueOf(t, scores, planning.MinCandidateDayEnds), "%v", tc.starts)
		require.Equal(t, tc.earliest, valueOf(t, scores, planning.MinEndTimes), "%v", tc.starts)
	}
}

// Holding the interviews as early as possible is not letting the candidates
// leave as early as possible. On the morning of leaving, the earliest
// interviews give a their first half hour with Xavier, and b waits for the
// second; asked for the ends of the candidates' days, the search gives b
// the first half hour: a is through at eleven either way, and b leaves half
// an hour sooner.
func TestLeavingEarlyIsNotMeetingEarly(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		then     planning.Objective
		leave    int
		earliest int
	}{
		{planning.MinEndTimes, 660 + 600, 570 + 600 + 660 + 600},
		{planning.MinCandidateDayEnds, 660 + 570, 600 + 630 + 660 + 570},
	} {
		p, o := leaving(t, planning.MaxMeetings, tc.then)

		s, err := search(context.Background(), p, o)
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 4, score(t, s, planning.MaxMeetings), "%v", tc.then)

		o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinCandidateDayEnds, planning.MinEndTimes}

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Equal(t, tc.leave, valueOf(t, scores, planning.MinCandidateDayEnds), "%v", tc.then)
		require.Equal(t, tc.earliest, valueOf(t, scores, planning.MinEndTimes), "%v", tc.then)
	}
}

// The end is that of a day: a candidate who comes on Monday and on Tuesday
// leaves twice, and each time counts as a time of day.
func TestTheCandidatesLeaveDayByDay(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "X"}, {Name: "Y"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 0}},
	}
	o := planning.Options{
		Days:       2,
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration:   time.Hour,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinCandidateDayEnds},
	}
	require.NoError(t, p.Validate(o))

	s := &planning.Schedule{}
	for r, start := range []time.Duration{clock(9, 0), planning.DayLength + clock(10, 0), planning.DayLength + clock(9, 0)} {
		s.Interviews = append(s.Interviews, planning.Interview{
			Candidate: p.Requests[r].Candidate, Recruiters: []int{p.Requests[r].Recruiter}, Requests: []int{r},
			Start: start, End: start + time.Hour,
		})
	}

	require.NoError(t, planning.Check(p, o, s))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 600+660+600, valueOf(t, scores, planning.MinCandidateDayEnds), "a at ten on Monday and at eleven on Tuesday, b at ten on Tuesday")

	// The search has every reason to hear a on one day: through at eleven,
	// once, and b at ten.
	found, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, 3, score(t, found, planning.MaxMeetings))
	require.Equal(t, 660+600, score(t, found, planning.MinCandidateDayEnds))
}

// randomSession draws a small recruiting session by half-days: two
// half-days of three half hours, three recruiters there in the morning, in
// the afternoon or both, four or five candidates of one half-day who each
// meet one or two of the recruiters there, six requests at most; or one
// morning of four half hours, three recruiters, four candidates who each
// meet one to three of them, seven requests at most. The meetings come
// first among the objectives, the ends of the candidates' days second, then
// any others.
func randomSession(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	half := 30 * time.Minute
	p := &planning.Problem{}
	o := planning.Options{MaxGap: planning.Gap{Duration: planning.NoLimit}}

	if rnd.IntN(2) == 0 {
		o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}

		for h := range 3 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("R", h+1), Duration: half})
		}

		for c := range 4 {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})

			for _, h := range rnd.Perm(3)[:1+rnd.IntN(3)] {
				if len(p.Requests) < 7 { // seven requests keep the exhaustive search short
					p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
				}
			}
		}
	} else {
		o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(10, 30)}, {Start: clock(13, 0), End: clock(14, 30)}}
		there := [2][]int{} // the recruiters there, by half-day

		for h := range 3 {
			r := planning.Recruiter{Name: fmt.Sprint("R", h+1), Duration: half}

			switch rnd.IntN(4) {
			case 0:
				r.Availability, there[0] = o.Day[:1], append(there[0], h)
			case 1:
				r.Availability, there[1] = o.Day[1:], append(there[1], h)
			default:
				there[0], there[1] = append(there[0], h), append(there[1], h)
			}

			p.Recruiters = append(p.Recruiters, r)
		}

		if len(there[0]) < 2 || len(there[1]) < 2 { // everybody both half-days
			there = [2][]int{{0, 1, 2}, {0, 1, 2}}
			for h := range p.Recruiters {
				p.Recruiters[h].Availability = nil
			}
		}

		for c := range 4 + rnd.IntN(2) {
			side := c % 2
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Availability: o.Day[side : side+1]})

			for _, k := range rnd.Perm(len(there[side]))[:1+rnd.IntN(2)] {
				if len(p.Requests) < 6 { // six requests, over twice the starts
					p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: there[side][k]})
				}
			}
		}
	}

	var others []planning.Objective

	for _, obj := range withoutFairShare(planning.AllObjectives()) {
		if obj != planning.MaxMeetings && obj != planning.MinCandidateDayEnds {
			others = append(others, obj)
		}
	}

	rnd.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })
	o.Objectives = append([]planning.Objective{planning.MaxMeetings, planning.MinCandidateDayEnds}, others[:rnd.IntN(4)]...)

	return p, o
}

// TestLeavingEarlyAgainstBruteForce compares the search with every schedule
// there is, on small recruiting sessions by half-days where the candidates
// are to leave as early as possible: everybody heard, then the ends of the
// candidates' days, then whichever objectives are drawn after them.
func TestLeavingEarlyAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomSession(rand.New(rand.NewPCG(seed, 59)))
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
}
