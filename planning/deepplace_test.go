package planning_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestADeepCandidateIsPlaced plans one candidate who meets sixteen
// recruiters back to back, ten minutes each: eight are there in the
// morning, eight in the afternoon, so the meetings can only run from 11:40
// to 14:20, the morning ones first. Every start where each meeting left
// could still be held on its own, though not all of them, used to take the
// whole budget of the insertion, and the candidate was never placed.
func TestADeepCandidateIsPlaced(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Candidates: []planning.Candidate{{Name: "Hero"}}}

	for h := range 16 {
		r := planning.Recruiter{Name: fmt.Sprint("R", h+1), Availability: []planning.Interval{{Start: clock(8, 0), End: clock(13, 0)}}}
		if h >= 8 {
			r.Availability = []planning.Interval{{Start: clock(13, 0), End: clock(18, 0)}}
		}

		p.Recruiters = append(p.Recruiters, r)
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h})
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(18, 0)}},
		Duration:   10 * time.Minute,
		Step:       5 * time.Minute,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, 1, s.Scores[0].Value, "the candidate is complete")
	require.Len(t, s.Interviews, 16)
	require.Equal(t, clock(11, 40), s.Interviews[0].Start)
}

// TestAJointInterviewCountsOnce plans a candidate who must meet R3 first,
// at 8:00, then R1 and R2 by 9:30: one hour each alone, which leaves no
// time, or one hour together. The time left is counted with the joint
// interview, which holds two meetings in one hour, and not as two hours.
func TestAJointInterviewCountsOnce(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "R1"}, {Name: "R2"},
			{Name: "R3", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(8, 30)}}},
		},
		Candidates: []planning.Candidate{{Name: "A", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(9, 30)}}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Duration: time.Hour},
			{Candidate: 0, Recruiter: 1, Duration: time.Hour},
			{Candidate: 0, Recruiter: 2, Duration: 30 * time.Minute},
		},
		JointGroups: [][]int{{0, 1}},
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}},
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, 1, s.Scores[0].Value, "the candidate is complete")
	require.Len(t, s.Interviews, 2)
}
