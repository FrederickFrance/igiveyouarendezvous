package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const differentProblem = `from: 2026-11-02
to: 2026-11-03
day: 09:00-12:00
duration: 1h
objectives: [meetings, regret, recruiter-span]
recruiters: {Ada: }
candidates:
  Cy: {meet: [Ada]}
  Di: {meet: [Ada]}
  Ed: {meet: [Ada]}
  Flo: {meet: [Ada], availability: {2026-11-09: 09:00-10:00}}
`

// Three schedules side by side, and a plan for each, to start from once one
// is chosen.
func TestSeveralSchedulesSideBySide(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", differentProblem)
	plan := filepath.Join(dir, "plan.yaml")

	var out, stderr bytes.Buffer

	// The fourth plan of an earlier run is none of these.
	old := file(t, dir, "plan-4.yaml", "x")
	require.NoError(t, run(t.Context(), []string{"-iterations", "400", "-workers", "1", "-different", "2", "-out", plan, problem}, nil, &out, &stderr))
	require.Contains(t, out.String(), "warning: "+old+" is of another run\n")
	require.NoError(t, os.Remove(old))
	out.Reset()

	require.NoError(t, run(t.Context(), []string{"-iterations", "4000", "-workers", "1", "-different", "2", "-out", plan, problem}, nil, &out, &stderr))

	text := out.String()
	require.Regexp(t, `(?m)^Candidate +Schedule 1 +Schedule 2$`, text)
	require.Regexp(t, `(?m)^Cy +\w{3} 2026-11-0[23] \d\d:00-\d\d:00 +\w{3} 2026-11-0[23] \d\d:00-\d\d:00$`, text)
	require.NotContains(t, text, "Flo", "nobody receives them in any")
	require.Regexp(t, `(?m)^meetings +3/4 +3/4$`, text)
	require.Regexp(t, `(?m)^Schedule 2 receives \d candidates? of 3 at none of the times of schedule 1\.$`, text)
	require.NotContains(t, text, "no other one was found")
	require.NotContains(t, text, "warning")
	require.Contains(t, text, "Schedule 1: "+filepath.Join(dir, "plan-1.yaml")+"\nSchedule 2: "+filepath.Join(dir, "plan-2.yaml")+"\n")
	require.NoFileExists(t, plan)

	second, err := os.ReadFile(filepath.Join(dir, "plan-2.yaml"))
	require.NoError(t, err)

	row := func(name string) []string {
		return regexp.MustCompile(`(?m)^` + name + ` +\S+ (\S+) (\S+) +\S+ (\S+) (\S+)$`).FindStringSubmatch(text)
	}

	for _, name := range []string{"Cy", "Di", "Ed"} {
		require.Regexp(t, `(?s)`+name+`:.*?`+row(name)[3]+`.*?`+row(name)[4], string(second), name)
	}

	cy := row("Cy")

	// The plan chosen makes the table, and nobody moves.
	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-start", filepath.Join(dir, "plan-2.yaml"), "-fix-all", "-iterations", "50", "-csv", filepath.Join(dir, "t.csv"), problem}, nil, &out, &stderr))

	table, err := os.ReadFile(filepath.Join(dir, "t.csv"))
	require.NoError(t, err)
	require.Contains(t, string(table), cy[3]+","+strings.Replace(cy[4], "-", ",", 1)+",Cy,Ada,yes")
}

// One way only to receive them: it comes alone, and that is said.
func TestASingleScheduleIsSaidToBeAlone(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	only := "duration: 1h\nrecruiters: {Ada: {availability: 09:00-10:00}}\ncandidates: {Cy: {meet: [Ada]}}\n"
	require.NoError(t, run(t.Context(), []string{"-iterations", "400", "-different", "3"}, strings.NewReader(only), &out, &out))
	require.Contains(t, out.String(), "In the time given, no other one was found that serves as well and is really different.")
	require.Contains(t, out.String(), "To keep one of them, give -out plan.yaml: one plan is written for each.")
	require.NotContains(t, out.String(), "Schedule 2")
}

func TestWhatDifferentRefuses(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		want string
		args []string
	}{
		{"-different: from 2 schedules to 6", []string{"-different", "1"}},
		{"-different: from 2 schedules to 6", []string{"-different", "7"}},
		{"-different makes schedules to choose from, before they are announced: neither -call-back nor -late with it", []string{"-different", "2", "-start", "x", "-late", "5"}},
		{"-different makes schedules to choose from, before they are announced: neither -call-back nor -late with it", []string{"-different", "2", "-start", "x", "-call-back", "1"}},
		{"-different writes the plans only (-out): choose one, then make its table, its page, its calendars or the rest from it, with -start", []string{"-different", "2", "-page", "x.html"}},
	} {
		require.EqualError(t, run(t.Context(), c.args, nil, &bytes.Buffer{}, &bytes.Buffer{}), c.want)
	}
}

// The times of a candidate are those of their day, whole, and of each day.
func TestTheTimesOfACandidate(t *testing.T) {
	t.Parallel()

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Start: 9 * time.Hour, End: 10 * time.Hour}, {Candidate: 1, Start: 9 * time.Hour, End: 10 * time.Hour},
		{Candidate: 0, Start: 11 * time.Hour, End: 12 * time.Hour}, {Candidate: 0, Start: 33 * time.Hour, End: 34 * time.Hour},
	}}
	pe := period{dates: []string{"2026-11-02", "2026-11-03"}}

	require.Equal(t, "Mon 2026-11-02 09:00-12:00, Tue 2026-11-03 09:00-10:00", timesOf(s, 0, pe))
	require.Equal(t, "-", timesOf(s, 2, pe))
}

// What each schedule reaches is its own.
func TestTheScoresOfEachSchedule(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}, Candidates: []planning.Candidate{{Name: "Cy"}}}
	worth := func(span int) planning.Different {
		return planning.Different{Schedule: &planning.Schedule{Scores: []planning.Score{{Objective: planning.MinRecruiterSpan, Value: span}}}}
	}

	var out strings.Builder

	printDifferent(&out, p, []planning.Different{worth(60), worth(75), worth(90)}, period{})
	require.Regexp(t, `recruiter-span +1h00 +1h15 +1h30\n`, out.String())
	require.Contains(t, out.String(), "Schedule 3 receives 0 candidates of 0 at none of the times of those before.")
}
