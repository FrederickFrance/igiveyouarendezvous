package config_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const dinners = `from: 2027-03-08
to: 2027-03-09
day: 20:00-22:00
duration: 2h
apart: [[Cleo, Dov], [Ada and Bert, Cleo, Dov]]
objectives: [meetings, encounters]
recruiters:
  Monday: {capacity: 6, min-capacity: 4}
  Tuesday: {capacity: 5}
candidates:
  Ada and Bert:
    seats: 2
    choose: {count: 1, among: [Monday, Tuesday]}
  Cleo: {meet: [Monday]}
  Dov: {meet: [Tuesday]}
`

// The keys of the dinners: the fewest seats of a recruiter, the seats of a
// candidate, those kept apart, and the objective.
func TestDinnersAreRead(t *testing.T) {
	t.Parallel()

	f, err := config.Parse([]byte(dinners))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	require.Equal(t, 4, p.Recruiters[0].MinCapacity)
	require.Zero(t, p.Recruiters[1].MinCapacity)
	require.Equal(t, 2, p.Candidates[0].Seats)
	require.Zero(t, p.Candidates[1].Seats)
	require.Equal(t, [][]int{{1, 2}, {0, 1, 2}}, p.Apart)
	require.Equal(t, []planning.Objective{planning.MaxMeetings, planning.MaxEncounters}, o.Objectives)

	for want, change := range map[string][2]string{
		`apart: "Zoe" is not a candidate of the file`:        {"[[Cleo, Dov]", "[[Cleo, Zoe]"},
		`apart: ["Cleo"]: a group is two candidates or more`: {"[[Cleo, Dov]", "[[Cleo]"},
		"the seats a candidate takes are 1 or more":          {"seats: 2", "seats: 0"},
		"a sitting of 7 seats at least, and of 6 at most":    {"min-capacity: 4", "min-capacity: 7"},
	} {
		f, err := config.Parse(bytes.Replace([]byte(dinners), []byte(change[0]), []byte(change[1]), 1))
		if err == nil {
			if p, o, err = f.Problem(string(f.From), string(f.To)); err == nil {
				err = p.Validate(o)
			}
		}

		require.ErrorContains(t, err, want)
	}
}

// What is left to plan keeps apart those who are left: a group of one is no
// group.
func TestWhatIsLeftKeepsPeopleApart(t *testing.T) {
	t.Parallel()

	f, err := config.Parse([]byte(dinners))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 200})
	require.NoError(t, err)
	require.NotEmpty(t, s.Interviews)
	require.NoError(t, planning.Check(p, o, s))
}
