package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestTheSpreadOfTheBreaksDoesNotHoldTheSearchBack is a morning where
// everybody must wait as often as everybody else. The best schedule holds
// B with P, Q and R from eight, then C with Q and R from ten, and leaves A
// out: P, free until half past nine, could still meet A at nine, but would
// then never wait while Q and R wait once.
//
// A rebuild that takes B and C out puts them back and then A, who fits, and
// the morning breaks the rule. The search used to take such a move back
// whole, so it never reached that schedule from one where A was in: on any
// seed and however long it ran, it kept A and three meetings out of five.
// It now takes A back alone.
func TestTheSpreadOfTheBreaksDoesNotHoldTheSearchBack(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "P", Duration: 30 * time.Minute, Availability: []planning.Interval{{Start: clock(8, 0), End: clock(9, 30)}}},
			{Name: "Q", Duration: time.Hour, Continuous: true},
			{Name: "R", Duration: time.Hour},
		},
		Candidates: []planning.Candidate{
			{Name: "A", DaysLeft: 2}, {Name: "B", Priority: 1, DaysLeft: 2, Together: true}, {Name: "C", DaysLeft: 1},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 1, Recruiter: 2, Duration: time.Hour, Optional: true},
			{Candidate: 1, Recruiter: 0, Optional: true},
			{Candidate: 1, Recruiter: 1, Optional: true},
			{Candidate: 2, Recruiter: 1, Meeting: 1},
			{Candidate: 2, Recruiter: 2, Meeting: 1, Optional: true},
		},
		Panels: [][]int{{0, 1}},
	}
	spread := 0
	o := planning.Options{
		Day:         []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		Breaks:      []planning.Interval{{Start: clock(9, 30), End: clock(10, 0)}},
		BreakSpread: &spread,
		Objectives: []planning.Objective{
			planning.MaxMeetings, planning.MinDayEnds, planning.MinRecruiters, planning.MaxGuestTime, planning.MaxUrgency,
		},
	}
	require.NoError(t, p.Validate(o))

	best := bestSchedule(t, p, o)
	require.Equal(t, 5, best.values[0], "the best schedule holds five meetings")

	for seed := range uint64(5) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 3000, Workers: 1})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		got := make([]int, len(s.Scores))
		for i, sc := range s.Scores {
			got[i] = sc.Value
		}

		require.Equal(t, best.values, got, "seed %d", seed)
	}
}
