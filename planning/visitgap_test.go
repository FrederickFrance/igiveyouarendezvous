package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestAGuestWhoCostsAVisitStaysAway counts the visits without the breaks
// among the objectives. Ana hears Carl from 8:00 to 9:00, and Bob and Dee
// hear Carl then Eve until 11:00, Dee without a break in her morning
// (continuous). Gus, a guest, may come to Ana from 9:30 at the earliest:
// whenever he comes, Ana comes in a second time, so the best schedule
// leaves him out. The insertion used to count only the recruiters who come
// in at all, not those who come back after a break, and put him back after
// every ruin, for good.
func TestAGuestWhoCostsAVisitStaysAway(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Ana", Duration: time.Hour},
			{Name: "Bob", Duration: 30 * time.Minute},
			{Name: "Dee", Duration: time.Hour, Continuous: true},
		},
		Candidates: []planning.Candidate{
			{Name: "Gus", Availability: []planning.Interval{{Start: clock(9, 30), End: clock(11, 0)}}},
			{Name: "Eve"},
			{Name: "Carl"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Rank: 2, Optional: true},
			{Candidate: 1, Recruiter: 1, Meeting: 1},
			{Candidate: 1, Recruiter: 2, Meeting: 1},
			{Candidate: 2, Recruiter: 2, Rank: 2},
			{Candidate: 2, Recruiter: 1},
			{Candidate: 2, Recruiter: 0, Rank: 1},
		},
		JointGroups: [][]int{{0, 1, 2}},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MinRecruiterVisits, planning.MaxGuestTime},
	}

	for seed := range uint64(5) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: searchIterations})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		got := []int{s.Scores[0].Value, s.Scores[1].Value, s.Scores[2].Value}
		require.Equal(t, []int{2, 3, 0}, got, "seed %d: Carl and Eve complete, three visits, Gus left out", seed)
	}
}
