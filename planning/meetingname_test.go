package planning_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The name of a meeting is that of all its requests, and a request outside
// meetings has none: what a plan writes of the one it holds is then
// sure.
func TestTheNameOfAMeetingIsOne(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bruno"}},
		Candidates: []planning.Candidate{{Name: "Ana"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, MeetingName: "jury"},
			{Candidate: 0, Recruiter: 1, Meeting: 1, MeetingName: "jury"},
		},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}}
	require.NoError(t, p.Validate(o))

	p.Requests[1].MeetingName = "Jury"
	require.ErrorContains(t, p.Validate(o), `planning: Ana: a meeting with two names, "jury" and "Jury"`)

	p.Requests[1] = planning.Request{Candidate: 0, Recruiter: 1, MeetingName: "solo"}
	require.ErrorContains(t, p.Validate(o), `planning: Ana meets Bruno outside meetings, and gives the meeting a name, "solo"`)
}
