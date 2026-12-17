package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Ada's interview with Acme is kept as it is, and Acme holds two meetings
// at most: of Ben and Cleo, who would both rather meet Acme, one meets Bolt.
func TestAFixedMeetingCountsTowardsTheMost(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[0].MaxMeetings = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0}}

	for c := 1; c <= 2; c++ {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Choice: 1, Score: 1},
			planning.Request{Candidate: c, Recruiter: 1, Choice: 1, Score: 2})
	}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinPreferences}
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true},
	}}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 2000, Start: start})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 3)
}

// Ada is kept as she is, with a score of 2 where her best is 1; Ben and Cleo
// both like Acme best, which has one hour: the bound counts Ada as kept, and
// the best schedule, Ben on Acme and Cleo on Coil, is the one proven.
func TestTheBoundOfThePreferencesWithAKeptCandidate(t *testing.T) {
	t.Parallel()

	p := companies(4)
	p.Recruiters[0].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}}
	p.Requests = []planning.Request{
		{Candidate: 0, Recruiter: 3, Choice: 1, Score: 2}, {Candidate: 0, Recruiter: 2, Choice: 1, Score: 1},
		{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 3},
		{Candidate: 2, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 2, Recruiter: 2, Choice: 1, Score: 2},
	}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MinPreferences}
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{3}, Requests: []int{0}, Start: clock(11, 0), End: clock(12, 0), Fixed: true},
	}}

	for seed := range uint64(8) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Start: start})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 2+1+2, s.Scores[0].Value, "seed %d", seed)
		require.Equal(t, 2+1+1, s.Scores[0].Bound, "seed %d: Ada as kept, the others their best", seed)
		require.False(t, s.Scores[0].Proven, "seed %d: 5 is the best, but above the bound", seed)
	}
}

// Ben can be placed nowhere: he counts the worst of his choice from the
// start, and the others are served.
func TestACandidateNeverPlacedCountsTheWorst(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[1].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben", Availability: []planning.Interval{{Start: clock(16, 0), End: clock(17, 0)}}}}
	p.Requests = []planning.Request{
		{Candidate: 0, Recruiter: 0, Choice: 1, Score: 2}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 1},
		{Candidate: 1, Recruiter: 1, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 1},
	}
	p.Requests = p.Requests[:3] // Ben: Bolt alone, which is not there when he is

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MinRegret, planning.MinPreferences}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 1, "Ada, on Bolt")
	require.Equal(t, 1+1, s.Scores[len(s.Scores)-1].Value)
	require.True(t, s.Scores[len(s.Scores)-1].Proven, "Ada her best, Ben the only score he can have")
}

// A recruiter at their most may still have an interview moved to another
// time of the day.
func TestARecruiterAtTheirMostIsRetimed(t *testing.T) {
	t.Parallel()

	p := companies(1)
	p.Recruiters[0].MaxMeetings = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 2)
	require.Equal(t, 2*time.Hour, s.Interviews[1].End-s.Interviews[0].Start, "back to back")
}

// A kept interview past the most meetings of its recruiter is dropped, and
// told why: the most, not a gap or a journey.
func TestAKeptInterviewPastTheMostIsToldWhy(t *testing.T) {
	t.Parallel()

	p := companies(1)
	p.Recruiters[0].MaxMeetings = 1
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}}
	o := dayOptions()

	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(11, 0), End: clock(12, 0)},
	}}

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 1)
	require.Contains(t, cleaned.Dropped[0].Reason, "more meetings with Company 1 than they hold")
}

// Ada needs Coil, who is never there: no plan holds all she needs, so she
// counts the worst of her choice, and the bound knows it — the best she
// could get is no bound she can reach.
func TestTheBoundOfACandidateNeverServedWhole(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Recruiters[2].Availability = []planning.Interval{{Start: clock(7, 0), End: clock(8, 0)}}
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = []planning.Request{
		{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 4},
		{Candidate: 0, Recruiter: 2},
	}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MinPreferences}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, 4, s.Scores[0].Value)
	require.True(t, s.Scores[0].Proven)
}
