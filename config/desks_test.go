package config

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// twoDesks is a problem file of Acme, at two desks, and Bolt, met by Ada
// and Ben for an hour each.
func twoDesks(t *testing.T) (*planning.Problem, planning.Options) {
	t.Helper()

	f, err := Parse([]byte("day: 09:00-12:00\nduration: 1h\nrecruiters: {Acme: {desks: 2, max-meetings: 4}, Bolt: }\n" +
		"candidates:\n  Ada: {meet: [Acme]}\n  Ben: {meet: [Acme, Bolt]}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	return p, o
}

func TestDesksAreRead(t *testing.T) {
	t.Parallel()

	p, o := twoDesks(t)
	require.Equal(t, 2, p.Recruiters[0].Desks)
	require.Zero(t, p.Recruiters[1].Desks)
	require.Equal(t, 4, p.Recruiters[0].MaxMeetings)
	require.NoError(t, p.Validate(o))
}

// The plan writes the desk of each interview of a recruiter at several
// desks, and reads it back.
func TestThePlanKeepsTheDesks(t *testing.T) {
	t.Parallel()

	p, o := twoDesks(t)
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: at(9, 0), End: at(10, 0), Desk: 2},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: at(9, 0), End: at(10, 0), Desk: 1},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{2}, Start: at(10, 0), End: at(11, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, s, "", "", YAML))
	require.Equal(t, 2, strings.Count(buf.String(), "desk: "), "Acme's two, not Bolt's: %s", buf.String())

	plan, err := ReadPlan(buf.Bytes(), p, false)
	require.NoError(t, err)

	desks := map[int]int{} // [candidate]: their desk at Acme
	for _, iv := range plan.Schedule.Interviews {
		if iv.Recruiters[0] == 0 {
			desks[iv.Candidate] = iv.Desk
		} else {
			require.Zero(t, iv.Desk, "Bolt has none")
		}
	}

	require.Equal(t, map[int]int{0: 2, 1: 1}, desks)
}

// A plan that names a desk its recruiter does not have is refused, with
// its line.
func TestAPlanWithADeskThatIsNot(t *testing.T) {
	t.Parallel()

	p, _ := twoDesks(t)

	for _, tc := range []struct{ recruiter, desk, err string }{
		{"Acme", "3", "Ada: line 5: Acme has no desk 3"},
		{"Acme", "-1", "Ada: line 5: Acme has no desk -1"},
		{"Bolt", "2", "Ada: line 5: Bolt has no desk 2"},
	} {
		plan := "candidates:\n  Ada:\n    fixed: true\n    interviews:\n      - {time: 09:00-10:00, recruiters: [" + tc.recruiter + "], desk: " + tc.desk + "}\n"
		_, err := ReadPlan([]byte(plan), p, false)
		require.EqualError(t, err, tc.err, tc.recruiter+" "+tc.desk)
	}
}

// Desk 1 is the only desk of Bolt, at one desk: a plan written when he had
// two still reads, his interview at no desk.
func TestDeskOneOfARecruiterAtOneDesk(t *testing.T) {
	t.Parallel()

	p, _ := twoDesks(t)
	plan := "candidates:\n  Ada:\n    fixed: true\n    interviews:\n      - {time: 09:00-10:00, recruiters: [Bolt], desk: 1}\n"
	pl, err := ReadPlan([]byte(plan), p, false)
	require.NoError(t, err)
	require.Len(t, pl.Schedule.Interviews, 1)
	require.Zero(t, pl.Schedule.Interviews[0].Desk)
}

// The table has a column of the desks when a recruiter has desks, empty for
// the others, and none otherwise.
func TestTheTableShowsTheDesks(t *testing.T) {
	t.Parallel()

	p, _ := twoDesks(t)
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: at(9, 0), End: at(10, 0), Desk: 2},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{2}, Start: at(10, 0), End: at(11, 0)},
	}}

	var buf bytes.Buffer
	require.NoError(t, WriteCSV(&buf, p, s, "", ','))
	require.Equal(t, "\ufeffdate,start,end,candidate,recruiters,desk,fixed\n,09:00,10:00,Ada,Acme,2,no\n,10:00,11:00,Ben,Bolt,,no\n", buf.String())

	p.Recruiters[0].Desks = 1
	s.Interviews[0].Desk = 0
	buf.Reset()
	require.NoError(t, WriteCSV(&buf, p, s, "", ','))
	require.NotContains(t, buf.String(), "desk")
}
