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

// The longest wait is that of the day where somebody waits the most, and
// nought when the interviews of everybody follow each other.
func TestTheLongestWaitIsThatOfTheWorstDay(t *testing.T) {
	t.Parallel()

	p, o := waiting(t, planning.MaxMeetings, planning.MinRecruiterIdleMax)

	for _, tc := range []struct {
		hours []int // a and b with X, c and d with Y
		want  int
	}{
		{[]int{9, 10, 9, 10}, 0},
		{[]int{9, 12, 9, 10}, 120},
		{[]int{9, 11, 9, 12}, 120},
		{[]int{9, 11, 10, 12}, 60},
		{[]int{12, 9, 11, 9}, 120},
	} {
		scores, err := planning.Evaluate(p, o, day(tc.hours...))
		require.NoError(t, err)
		require.Equal(t, tc.want, valueOf(t, scores, planning.MinRecruiterIdleMax), "%v", tc.hours)
	}
}

// The wait is that of a day: an hour on Monday and an hour on Tuesday are a
// longest wait of an hour, where the free time of the recruiter is two.
func TestTheLongestWaitIsCountedDayByDay(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "X"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}, {Candidate: 3, Recruiter: 0},
		},
	}
	o := planning.Options{
		Days:       2,
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}},
		Duration:   time.Hour,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle},
	}
	require.NoError(t, p.Validate(o))

	s := &planning.Schedule{}
	for c, start := range []time.Duration{clock(9, 0), clock(11, 0), planning.DayLength + clock(9, 0), planning.DayLength + clock(11, 0)} {
		s.Interviews = append(s.Interviews, planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: start, End: start + time.Hour})
	}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 60, valueOf(t, scores, planning.MinRecruiterIdleMax))
	require.Equal(t, 120, valueOf(t, scores, planning.MinRecruiterIdle))

	// The search has no reason to make anybody wait: two interviews a day,
	// one after the other.
	found, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, []int{4, 0, 0}, []int{found.Scores[0].Value, found.Scores[1].Value, found.Scores[2].Value})
}

// TestTheLongestWaitDoesNotMakeTheOthersWait is what sets it apart from the
// spread of the free time. X meets a at nine and b at twelve, who can come
// at no other time, and waits two hours between them whatever is done. Y
// meets c and d, who are free all morning.
//
// Asked for the smallest spread, the search makes Y wait two hours as well:
// nought apart, and four hours of waiting. Asked for the shortest longest
// wait, it has no use for that: nothing is shorter than X's two hours, and
// Y's interviews follow each other.
func TestTheLongestWaitDoesNotMakeTheOthersWait(t *testing.T) {
	t.Parallel()

	total := func(p *planning.Problem, o planning.Options, s *planning.Schedule) int {
		o.Objectives = []planning.Objective{planning.MinRecruiterIdle}

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)

		return scores[0].Value
	}

	p, o := waiting(t, planning.MaxMeetings, planning.MinRecruiterIdleSpread)
	p.Candidates[0].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}
	p.Candidates[1].Availability = []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}

	even, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, 0, valueOf(t, even.Scores, planning.MinRecruiterIdleSpread))
	require.Equal(t, 240, total(p, o, even), "both wait two hours")

	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle}

	short, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, 120, valueOf(t, short.Scores, planning.MinRecruiterIdleMax))
	require.Equal(t, 120, total(p, o, short), "X alone waits")
}

// TestTheLongestWaitAgainstBruteForce compares the search with every
// schedule there is, on the small problems of the crossings, when the
// longest wait comes right after the meetings and the free time after it.
func TestTheLongestWaitAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomCrossing(rand.New(rand.NewPCG(seed, 29)))
			o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterIdleMax, planning.MinRecruiterIdle}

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
		})
	}
}
