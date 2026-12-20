package planning_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// halfHourBest is a problem whose best schedule starts on half-hours, and
// that the search plans every hour: every interview lasts an hour, in a day
// of whole hours. R, a guest who is continuous, sees C then A without
// leaving, and B waits 30 minutes at most between Q and P: C at 08:30 with P
// and R, A and B at 09:30, B with Q at 08:00, which no schedule on the hours
// equals. A deep run drew it (seed 65101954 of the guests).
func halfHourBest() (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "P", Duration: time.Hour},
			{Name: "Q", Duration: time.Hour},
			{Name: "R", Duration: time.Hour, Continuous: true},
		},
		Candidates: []planning.Candidate{
			{Name: "A", Priority: 2, DaysLeft: 2},
			{Name: "B", Priority: 2, Availability: []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}}},
			{Name: "C", Priority: 1, DaysLeft: 2, Together: true},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 2},
			{Candidate: 1, Recruiter: 1},
			{Candidate: 1, Recruiter: 2, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1, Duration: time.Hour},
			{Candidate: 2, Recruiter: 2},
			{Candidate: 2, Recruiter: 0},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		MaxGap:     planning.Gap{Duration: 30 * time.Minute},
		Objectives: []planning.Objective{planning.MaxPriorities, planning.MinSpan, planning.MinRecruiterVisits, planning.MaxMeetings},
	}

	return p, o
}

// A best schedule that is off the grid of the search is not one the search
// gives up: started from it on a grid that holds it, the search keeps it.
// On its own grid it can only drop the interviews of the half-hours, as
// Clean says, and a step the problem writes is left as it is: there, a
// schedule off the grid is still reported.
func TestTheBestOffTheGridIsKeptOnAGridThatHoldsIt(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	p, o := halfHourBest()
	best := bestSchedule(t, p, o)
	require.Equal(t, []int{2, 1, 150, 3, 5}, best.values)

	step, off, err := planning.GridOf(p, o, best.sched)
	require.NoError(t, err)
	require.Equal(t, time.Hour, step)
	require.True(t, off, "the best schedule starts on half-hours")

	cleaned, err := planning.Clean(p, o, best.sched)
	require.NoError(t, err)
	require.NotEmpty(t, cleaned.Dropped, "the search drops what is off its grid")

	finer, other := gridOfTheBest(t, best)
	require.True(t, other)
	require.Equal(t, 30*time.Minute, finer.Step)
	require.Equal(t, best.values, keptFrom(t, best))

	// What the search finds on its own grid is on it, and needs no other.
	s, err := search(t.Context(), p, o)
	require.NoError(t, err)

	_, off, err = planning.GridOf(p, o, s)
	require.NoError(t, err)
	require.False(t, off)

	// A step that is written is the problem's: nothing is changed to it.
	written := best
	written.options.Step = time.Hour

	_, other = gridOfTheBest(t, written)
	require.False(t, other)
	require.NotEqual(t, best.values, keptFrom(t, written))
}

// In a deep run, the search that does not find a best schedule its grid
// does not hold has missed it: a line of the misses, which notes that the
// best is off the grid, and no failure. Not in parallel: it sets the
// environment.
func TestABestOffTheGridIsAMissOfTheGrid(t *testing.T) {
	if testing.Short() {
		t.Skip("exhaustive search")
	}

	name := filepath.Join(t.TempDir(), "misses")
	t.Setenv("DEEP_MISSES", name)
	t.Setenv("DEEP_FROM", "65101954")
	t.Setenv("DEEP_SEEDS", "1")
	t.Setenv("DEEP_LIMIT", "")

	p, o := halfHourBest()
	best := bestSchedule(t, p, o)

	s, err := search(t.Context(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	told := &failedForGood{TB: t}
	require.NotPanics(t, func() { requireBest(told, best, s.Scores, "seed %d", 65101954) })
	require.Empty(t, told.message)

	text, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Equal(t,
		"TestABestOffTheGridIsAMissOfTheGrid: [2 1 180 3 5] instead of [2 1 150 3 5], which is off the grid of the search; seed 65101954\n",
		string(text))
}
