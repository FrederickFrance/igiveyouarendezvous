package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Acme wants two interviews at most: of three candidates who would all
// rather meet Acme, one meets Bolt.
func TestTheMostMeetingsOfARecruiter(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[0].MaxMeetings = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Choice: 1, Score: 1},
			planning.Request{Candidate: c, Recruiter: 1, Choice: 1, Score: 2})
	}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinPreferences}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 3)
	require.Equal(t, 4, s.Scores[1].Value) // 1 + 1 + 2

	acme := 0
	for _, iv := range s.Interviews {
		if iv.Recruiters[0] == 0 {
			acme++
		}
	}

	require.Equal(t, 2, acme)
}

func TestASchedulePastTheMostMeetingsIsRefused(t *testing.T) {
	t.Parallel()

	p := companies(1)
	p.Recruiters[0].MaxMeetings = 1
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}}
	o := dayOptions()

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0)},
	}}

	require.EqualError(t, planning.Check(p, o, s), "Company 1 has 2 meetings, more than 1")

	// The search holds one of them.
	found, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, found))
	require.Len(t, found.Interviews, 1)
}

// A candidate who meets Acme twice, in two meetings, counts two: the one
// meeting Acme has room for is all of the candidate's plan can hold.
func TestTheMostMeetingsCountEachMeeting(t *testing.T) {
	t.Parallel()

	p := companies(1)
	p.Recruiters[0].MaxMeetings = 1
	p.Candidates = []planning.Candidate{{Name: "Shoot"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0, Meeting: 1}, {Candidate: 0, Recruiter: 0, Meeting: 2}}
	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MaxMeetings}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Empty(t, s.Interviews, "the shoot needs both meetings, and Acme holds one")
}

// Bolt came for two interviews: listed first, the shortfall sends two
// candidates to Bolt, though they would rather meet Acme.
func TestTheShortfallBringsARecruiterToTheirMinimum(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[1].MinMeetings = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Choice: 1, Score: 1},
			planning.Request{Candidate: c, Recruiter: 1, Choice: 1, Score: 3})
	}

	o := dayOptions()

	for want, objectives := range map[int][]planning.Objective{
		1 + 3 + 3: {planning.MinShortfall, planning.MaxCompleteCandidates, planning.MinPreferences},
		1 + 1 + 1: {planning.MaxCompleteCandidates, planning.MinPreferences, planning.MinShortfall},
	} {
		o.Objectives = objectives

		s, err := search(context.Background(), p, o)
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		for _, sc := range s.Scores {
			if sc.Objective == planning.MinPreferences {
				require.Equal(t, want, sc.Value, "%v", objectives)
			}

			if sc.Objective == planning.MinShortfall && objectives[0] == planning.MinShortfall {
				require.Zero(t, sc.Value)
				require.True(t, sc.Proven)
			}
		}
	}
}

func TestTheMeetingsOfARecruiterAreNotNegative(t *testing.T) {
	t.Parallel()

	for _, r := range []planning.Recruiter{
		{Name: "Acme", MinMeetings: -1},
		{Name: "Acme", MaxMeetings: -1},
		{Name: "Acme", MinMeetings: 3, MaxMeetings: 2},
	} {
		p := &planning.Problem{Recruiters: []planning.Recruiter{r}}

		require.ErrorContains(t, p.Validate(dayOptions()), "neither negative, and the fewest no more than the most")
	}
}

// Bolt came for two meetings and has one: the shortfall is one; with none,
// two; Acme, who asked for nothing, adds nothing.
func TestTheShortfallOfASchedule(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[1].MinMeetings = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1}}
	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MinShortfall}

	for want, s := range map[int]*planning.Schedule{
		2: {Unscheduled: []int{0, 1}},
		1: {Interviews: []planning.Interview{{Candidate: 0, Recruiters: []int{1}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0)}}},
	} {
		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Equal(t, want, scores[0].Value)
	}
}
