package main

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The room left above what is held is told while it is not proven, and only
// when it says something: under what is asked for.
func TestTheRoomLeftIsTold(t *testing.T) {
	t.Parallel()

	require.Equal(t, "519/543, at most 522", outOf(planning.Score{Value: 519, Bound: 522}, 543))
	require.Equal(t, "522/543", outOf(planning.Score{Value: 522, Bound: 522, Proven: true}, 543))
	require.Equal(t, "519/543", outOf(planning.Score{Value: 519, Bound: 543}, 543), "all of them: nothing new")
	require.Equal(t, "522/543", outOf(planning.Score{Value: 522, Bound: 522}, 543), "reached, after one that is not proven")
	require.Equal(t, "519/543", outOf(planning.Score{Value: 519}, 543), "no bound")

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}}, Candidates: []planning.Candidate{{Name: "x"}, {Name: "y"}, {Name: "z"}},
		Requests: []planning.Request{{Candidate: 0}, {Candidate: 1}, {Candidate: 2}},
	}
	require.Equal(t, "1/3, at most 2", scoreText(p, nil, period{}, planning.Score{Objective: planning.MaxMeetings, Value: 1, Bound: 2}))
	require.Equal(t, "1/3, at most 2", scoreText(p, nil, period{}, planning.Score{Objective: planning.MaxCompleteCandidates, Value: 1, Bound: 2}))
}
