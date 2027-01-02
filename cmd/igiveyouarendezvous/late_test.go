package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const (
	lateProblem = `from: 2026-11-02
to: 2026-11-03
day: 09:00-12:00
breaks: 10:30-10:45
duration: 45m
recruiters: {Ada: , Bob: }
candidates:
  Cy: {meet: [Ada]}
  Di: {meet: [Ada]}
  Ed: {meet: [Ada]}
  Flo: {meet: [Bob]}
`
	latePlan = `from: 2026-11-02
to: 2026-11-03
candidates:
  Cy: {fixed: true, interviews: [{date: 2026-11-02, time: 09:00-09:45, recruiters: [Ada]}]}
  Di: {fixed: true, interviews: [{date: 2026-11-02, time: 09:45-10:30, recruiters: [Ada]}]}
  Ed: {fixed: true, interviews: [{date: 2026-11-02, time: 11:15-12:00, recruiters: [Ada]}]}
  Flo: {fixed: true, interviews: [{date: 2026-11-02, time: 11:00-11:45, recruiters: [Bob]}]}
`
)

// lateRun plans nothing and returns what -late says, with its error.
func lateRun(t *testing.T, flags ...string) (string, error) {
	t.Helper()

	dir := t.TempDir()
	args := append([]string{"-start", file(t, dir, "plan.yaml", latePlan)}, flags...)

	var out bytes.Buffer

	err := run(t.Context(), append(args, file(t, dir, "problem.yaml", lateProblem)), nil, &out, &out)

	return out.String(), err
}

// Who has a new time, and who has none any more.
func TestTheNewTimesOfALateDay(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	plan, table := filepath.Join(dir, "new.yaml"), filepath.Join(dir, "new.csv")

	out, err := lateRun(t, "-late", "20m", "-now", "2026-11-02 09:30", "-out", plan, "-csv", table, "-ics", filepath.Join(dir, "calendars"))
	require.ErrorIs(t, err, errAlerts, "somebody is to be planned again")
	require.Equal(t, `Everybody: 20m late at Mon 2026-11-02 09:30

To tell:
  Di with Ada: 10:45-11:30, instead of 09:45-10:30

No longer fits in the day:
  Ed with Ada, told 11:15-12:00: 11:30-12:15 at best, out of the hours of Ed and Ada
`, out)

	text, err := os.ReadFile(plan)
	require.NoError(t, err)
	require.Contains(t, string(text), "10:45-11:30")
	require.NotContains(t, string(text), "11:15-12:00")

	text, err = os.ReadFile(table)
	require.NoError(t, err)
	require.Contains(t, string(text), "2026-11-02,10:45,11:30,Di,Ada,yes")
	require.FileExists(t, filepath.Join(dir, "calendars", "Di.ics"))
}

func TestWhoIsLate(t *testing.T) {
	t.Parallel()

	out, err := lateRun(t, "-late", "10", "-late-for", "bob", "-now", "2026-11-02 9:30")
	require.EqualError(t, err, "-late-for: nobody is called bob, neither a recruiter nor a candidate", out)

	out, err = lateRun(t, "-late", "15", "-late-for", "Bob", "-now", "2026-11-02 9:30")
	require.NoError(t, err)
	require.Equal(t, "Bob: 15m late at Mon 2026-11-02 09:30\n\nTo tell:\n  Flo with Bob: 11:15-12:00, instead of 11:00-11:45\n\nThe appointments told after 11:00 stay as they are.\n", out)

	// Di is late, and Ada is busy with nobody else before Ed.
	out, err = lateRun(t, "-late", "1h", "-late-for", "Di", "-now", "2026-11-02 9:30")
	require.ErrorIs(t, err, errAlerts)
	require.Contains(t, out, "Di: 1h late at Mon 2026-11-02 09:30\n")

	// Nobody comes after Ed.
	out, err = lateRun(t, "-late", "5m", "-now", "2026-11-02 11:20", "-late-for", "Ada")
	require.NoError(t, err)
	require.Equal(t, "Ada: 5m late at Mon 2026-11-02 11:20\n\nNobody to tell: the waits of the day take it in.\n", out)
}

func TestWhatALateDayRefuses(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		want string
		args []string
	}{
		{"-late: how late? -late 20m", []string{"-late", "0"}},
		{`-late: invalid duration "soon" (examples: 45m, 1h30, 90)`, []string{"-late", "soon"}},
		{"-late-for: who is late? a recruiter or a candidate", []string{"-late", "5", "-late-for", " "}},
		{"-late-for and -now are of the delay of -late, which is not given: -late 20m", []string{"-now", "9:00"}},
		{"-late-for and -now are of the delay of -late, which is not given: -late 20m", []string{"-late-for", "Ada"}},
		{"-late keeps the order of the day and plans nothing: neither -call-back nor -rest with it", []string{"-late", "5", "-rest", "x.yaml"}},
		{"-late keeps the order of the day and plans nothing: neither -call-back nor -rest with it", []string{"-late", "5", "-call-back", "1"}},
		{`-now: of which day? -now "2026-11-02 9:00"`, []string{"-late", "5", "-now", "9:00"}},
		{"-now: 2026-11-09 is no day of the schedule", []string{"-late", "5", "-now", "2026-11-09 9:00"}},
		{`-now: invalid time "noon" (examples: 08:30, 8h30, 14h)`, []string{"-late", "5", "-now", "2026-11-02 noon"}},
	} {
		_, err := lateRun(t, c.args...)
		require.EqualError(t, err, c.want)
	}

	_, err := lateRun(t, "-late", "5", "-from", "2026-11-03")
	require.ErrorContains(t, err, "is the schedule of 2026-11-02 to 2026-11-03, not of 2026-11-03")

	var out bytes.Buffer
	require.EqualError(t, run(t.Context(), []string{"-late", "5"}, nil, &out, &out), "-late sets the day of a schedule again: give it with -start")
}

// The clock of the computer, when nobody says what time it is.
func TestTheTimeItIs(t *testing.T) {
	t.Parallel()

	clock := time.Date(2026, 11, 3, 10, 20, 40, 0, time.Local)

	two := period{dates: []string{"2026-11-02", "2026-11-03"}}
	at, err := lateOptions{}.at(two, clock)
	require.NoError(t, err)
	require.Equal(t, 34*time.Hour+20*time.Minute, at)

	_, err = lateOptions{}.at(period{dates: []string{"2026-11-02"}}, clock)
	require.EqualError(t, err, "today, 2026-11-03, is no day of the schedule: say when it is with -now")

	at, err = lateOptions{}.at(period{}, clock)
	require.NoError(t, err)
	require.Equal(t, 10*time.Hour+20*time.Minute, at)

	at, err = lateOptions{now: "9h05"}.at(period{dates: []string{"2026-11-02"}}, clock)
	require.NoError(t, err)
	require.Equal(t, 9*time.Hour+5*time.Minute, at)
}

// The end of the delay is told when somebody comes after it, that day.
func TestWhereTheDelayEnds(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}, Candidates: []planning.Candidate{{Name: "Cy"}, {Name: "Di"}, {Name: "Ed"}}}
	at := func(c int, start time.Duration) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{0}, Start: start, End: start + time.Hour}
	}

	for next, want := range map[time.Duration]bool{8 * time.Hour: false, 12 * time.Hour: true, 34 * time.Hour: false} {
		day := &planning.Postponed{
			Schedule: &planning.Schedule{Interviews: []planning.Interview{at(0, 9*time.Hour+10*time.Minute), at(1, next)}},
			Moved:    []planning.Interview{at(0, 9*time.Hour)}, To: []planning.Interval{{Start: 9*time.Hour + 10*time.Minute, End: 10*time.Hour + 10*time.Minute}}, After: -1,
		}

		var out strings.Builder

		printLate(&out, p, day, period{}, planning.Late{Now: 9 * time.Hour, By: 10 * time.Minute, Recruiter: -1, Candidate: -1})
		require.Contains(t, out.String(), "Everybody: 10m late at 09:00\n\nTo tell:\n  Cy with Ada: 09:10-10:10, instead of 09:00-10:00\n")
		require.Equal(t, want, strings.Contains(out.String(), "The appointments told after 09:00 stay as they are."), next)

		day.After = 2
		printLate(&out, p, day, period{}, planning.Late{Now: 9 * time.Hour, By: 10 * time.Minute, Recruiter: -1, Candidate: 0})
		require.Contains(t, out.String(), "Cy goes after Ed, who is received in the meantime.")
	}
}
