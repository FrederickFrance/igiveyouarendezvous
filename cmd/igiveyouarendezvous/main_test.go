package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// file writes a file of the test.
func file(t *testing.T, dir, name, text string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	return path
}

const fiveCandidates = `# five candidates for R1
duration: 1h
joint-groups: [[R1, R2]]
recruiters:
  R1:
  R2:
    duration: 30m
candidates:
  A: {meet: [R1, R2]}
  B: {meet: [R1]}
  C: {meet: [R1]}
  D: {meet: [R1]}
  E: {meet: [R1]}
`

func TestRunWithRest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", fiveCandidates)
	rest := filepath.Join(dir, "rest.yaml")

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-rest", rest, problem}, nil, &out, &out))

	text := out.String()
	require.Contains(t, text, "Day planned with the local search, on a 30 min grid")
	require.Contains(t, text, "R1 + R2", "A meets R1 and R2 together")
	require.Contains(t, text, "1. priority 1")
	require.Contains(t, text, "4/5")
	require.Contains(t, text, "To plan later:")

	left, err := os.ReadFile(rest)
	require.NoError(t, err)
	require.Contains(t, string(left), "# five candidates for R1", "the comments are kept")
	require.Equal(t, 1, strings.Count(string(left), "meet:"), "one candidate left:\n%s", left)

	// The next day plans the last one.
	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-rest", filepath.Join(dir, "done.json"), rest}, nil, &out, &out))
	require.Contains(t, out.String(), "All meetings are planned.")

	done, err := os.ReadFile(filepath.Join(dir, "done.json"))
	require.NoError(t, err)
	require.Contains(t, string(done), `"candidates": {}`, "in JSON, from the name")
}

func TestRunSearchFromStandardInput(t *testing.T) {
	t.Parallel()

	problem := `{
	"joint-groups": [["R2", "R3"]],
	"recruiters": {"R1": {}, "R2": {}, "R3": {}},
	"candidates": {
		"A": {"meet": ["R1", "R2", "R3"]},
		"B": {"meet": ["R3"]},
		"C": {"meet": ["R1", "R3"]}
	}
}`

	var out, progress bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-timeout", "2s", "-patience", "200ms", "-progress", "-"},
		strings.NewReader(problem), &out, &progress))
	require.Contains(t, out.String(), "Day planned with the local search")
	require.Contains(t, out.String(), "R2 + R3")
	require.Contains(t, out.String(), "All meetings are planned.")
	require.Contains(t, progress.String(), "priority 1 3")
}

func TestRunWithBreak(t *testing.T) {
	t.Parallel()

	// R1 is there before lunch, R2 after: A can only be planned without the break.
	problem := `
day: 08:00-14:00
breaks: 11:00-12:00
max-gap: unlimited
recruiters:
  R1: {availability: 10:00-11:00}
  R2: {availability: 12:00-13:00}
candidates:
  A: {meet: [R1, R2]}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "To plan later: A (R1, R2)")
}

func TestWorkerCount(t *testing.T) {
	t.Parallel()

	const problem = "recruiters: {R1: {}}\ncandidates:\n  A: {meet: [R1]}\n"
	for _, workers := range []string{"0", "-2", "1"} {
		t.Run(workers, func(t *testing.T) {
			t.Parallel()
			var out, stderr bytes.Buffer
			err := run(t.Context(), []string{"-workers", workers, "-iterations", "1"},
				strings.NewReader(problem), &out, &stderr)
			if workers == "1" {
				require.NoError(t, err)
				require.Contains(t, out.String(), "All meetings are planned.")
				return
			}
			require.ErrorContains(t, err, "-workers must be at least 1")
			require.Empty(t, out.String())
		})
	}
}

func TestRunErrors(t *testing.T) {
	t.Parallel()

	const problem = "recruiters: {R1: }\ncandidates:\n  A: {meet: [R1]}\n"

	in := func() *strings.Reader { return strings.NewReader(problem) }

	var out bytes.Buffer

	require.ErrorContains(t, run(t.Context(), []string{"-solver", "milp"}, in(), &out, &out),
		"not defined", "the local search is the only engine")
	require.ErrorContains(t, run(t.Context(), []string{"-config", "settings.yaml"}, in(), &out, &out),
		"not defined", "a single problem file")
	require.ErrorContains(t, run(t.Context(), []string{"-fix-all"}, in(), &out, &out), "-start")
	require.ErrorContains(t, run(t.Context(), []string{"-objectives", "speed"}, in(), &out, &out), "speed")
	require.ErrorContains(t, run(t.Context(), []string{"a.yaml", "b.yaml"}, in(), &out, &out), "one problem file is expected, not 2")
	require.ErrorIs(t, run(t.Context(), []string{"missing.yaml"}, nil, &out, &out), os.ErrNotExist)
	require.ErrorContains(t, run(t.Context(), nil, strings.NewReader("recruiters: {}\ncandidates: {}\nbreak: 12h-13h\n"), &out, &out),
		`line 3: unknown key "break"`)
	require.ErrorContains(t, run(t.Context(), nil, strings.NewReader("recruiters: {}\ncandidates:\n  A: {meet: [R9]}\n"), &out, &out),
		`"R9" is not a recruiter of the file`)

	nowhere := filepath.Join(t.TempDir(), "no", "such", "dir", "plan.json")
	require.Error(t, run(t.Context(), []string{"-patience", "10ms", "-out", nowhere}, in(), &out, &out))
	require.Error(t, run(t.Context(), []string{"-patience", "10ms", "-rest", nowhere}, in(), &out, &out))
	require.Error(t, run(t.Context(), []string{"-patience", "10ms", "-csv", nowhere}, in(), &out, &out))
	require.ErrorContains(t, run(t.Context(), []string{"-csv-separator", "|"}, in(), &out, &out), `-csv-separator: invalid separator "|"`)
	require.ErrorIs(t, run(t.Context(), []string{"-start", nowhere}, in(), &out, &out), os.ErrNotExist)
	require.Error(t, run(t.Context(), []string{"-date", "tomorrow"}, in(), &out, &out))

	bad := file(t, t.TempDir(), "plan.yaml", "candidates:\n  A: {interviews: []}\n")
	require.ErrorContains(t, run(t.Context(), []string{"-start", bad}, in(), &out, &out), bad+`: line 2: A: "fixed" is missing`)
}

// -csv writes the schedule as a table, for a spreadsheet.
func TestRunCSV(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	table := filepath.Join(dir, "schedule.csv")

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-date", "2026-11-09", "-csv", table, "-csv-separator", ";"},
		strings.NewReader("day: 09:00-11:00\nrecruiters: {R1: , R2: }\ncandidates:\n  A: {meet: {R1: 1, R2: 2}}\n"), &out, &out))

	data, err := os.ReadFile(table)
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSuffix(strings.TrimPrefix(string(data), "\ufeff"), "\n"), "\n")
	require.Equal(t, []string{"date;start;end;candidate;recruiters;fixed", "2026-11-09;09:00;10:00;A;R1;no", "2026-11-09;10:00;11:00;A;R2;no"}, lines)
}

// An interrupted search prints and writes its best schedule, and says it was
// cut short by its error, the exit code 130: a script that sends the plan on
// does not take it for the search's last word.
func TestRunInterrupted(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel() // as if Ctrl+C was pressed at once: the first schedule is printed

	plan := filepath.Join(t.TempDir(), "plan.yaml")

	var out, errs bytes.Buffer
	err := run(ctx, []string{"-timeout", "1m", "-patience", "0", "-out", plan},
		strings.NewReader("recruiters: {R1: , R2: }\ncandidates:\n  A: {meet: [R1, R2]}\n  B: {meet: [R1]}\n"), &out, &errs)
	require.ErrorIs(t, err, errInterrupted)
	require.Equal(t, errInterrupted, err, "said above, with the schedule")
	require.Contains(t, errs.String(), "interrupted: here is the best schedule found so far")
	require.Contains(t, out.String(), "Day planned with the local search")
	require.FileExists(t, plan)
}

func TestRunOutAndStart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", "recruiters: {R1: , R2: }\ncandidates:\n  A: {meet: [R1, R2]}\n  B: {meet: [R1]}\n  C: {meet: [R2]}\n")
	plan := filepath.Join(dir, "plan.json")

	var first bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-out", plan, problem}, nil, &first, &first))

	saved, err := os.ReadFile(plan)
	require.NoError(t, err)
	require.Contains(t, string(saved), `"A": {
      "fixed": false,`, "nobody is fixed until they are convened")
	require.Contains(t, string(saved), `"objective": "priorities"`)

	// Resume from the file, writing it again in YAML; B is no longer in the
	// problem.
	file(t, dir, "problem.yaml", "recruiters: {R1: , R2: }\ncandidates:\n  A: {meet: [R1, R2]}\n  C: {meet: [R2]}\n")

	again := filepath.Join(dir, "plan.yaml")

	var out, errs bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-start", plan, "-out", again, problem}, nil, &out, &errs))
	require.Contains(t, errs.String(), "interviews dropped: 1")
	require.Contains(t, errs.String(), "B is not in the problem file any more")
	require.Contains(t, out.String(), "All meetings are planned.")

	saved, err = os.ReadFile(again)
	require.NoError(t, err)
	require.Contains(t, string(saved), "  A:\n    fixed: false\n")
}

func TestRunFixedPlans(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	plan := file(t, dir, "plan.yaml", `from: 2026-11-03
candidates:
  A:
    fixed: false
    interviews: [{date: 2026-11-03, time: 08:00-09:00, recruiters: [R1]}]
  B:
    fixed: false
    interviews: [{date: 2026-11-03, time: 09:00-10:00, recruiters: [R1]}]
  C:
    fixed: true
    interviews: [{date: 2026-11-03, time: 10:00-11:00, recruiters: [R1]}]
  Z:
    fixed: true
    interviews: [{date: 2026-11-03, time: 11:00-12:00, recruiters: [R1]}]
`)

	// Since the convocations, R1 only comes at 9:00, B needs R2 too, and Z
	// is gone.
	problem := file(t, dir, "problem.yaml", `
recruiters:
  R1: {availability: 09:00-12:00}
  R2:
candidates:
  A: {meet: [R1], availability: {2026-11-03: 08:00-12:00}}
  B: {meet: [R1, R2]}
  C: {meet: [R1]}
`)

	var out, errs bytes.Buffer
	err := run(t.Context(), []string{"-date", "2026-11-03", "-patience", "100ms", "-start", plan, "-fix-all", problem}, nil, &out, &errs)
	require.ErrorIs(t, err, errAlerts, "exit code 2")

	text := out.String()
	require.True(t, strings.HasPrefix(text, "ALERTS: fixed appointments that no longer hold; their candidates are planned again"), text)
	require.Contains(t, text, "  Z: not in the problem file any more\n    now: not in the problem file, not planned\n")
	require.Contains(t, text, "  A: R1 is not available 08:00-09:00\n    now: ")
	require.Contains(t, text, "  B: new meetings since the plan, with R2")
	require.Contains(t, text, "10:00-11:00   C           R1           fixed", "C still holds")
	require.Contains(t, errs.String(), "fixed plans that no longer hold: 3")
	require.Contains(t, errs.String(), "warning: 3 fixed plans no longer hold")

	require.ErrorContains(t, run(t.Context(), []string{"-date", "2026-11-04", "-start", plan, problem}, nil, &out, &errs),
		"is the schedule of 2026-11-03, not of 2026-11-04")
	undated := file(t, dir, "undated.yaml", "recruiters: {R1: }\ncandidates:\n  C: {meet: [R1]}\n")
	require.ErrorContains(t, run(t.Context(), []string{"-start", plan, undated}, nil, &out, &errs),
		"is the schedule of 2026-11-03, not of a day without date")
}

func TestRunDate(t *testing.T) {
	t.Parallel()

	problem := `recruiters: {R1: }
candidates:
  A:
    meet: [R1]
    availability:
      2026-11-03: 09:00-10:00
      2026-11-04: none
  B: {meet: [R1]}
`

	var out, errs bytes.Buffer
	require.ErrorContains(t, run(t.Context(), nil, strings.NewReader(problem), &out, &errs),
		"availabilities are given by date (2026-11-03, 2026-11-04): choose the period with -from and -to, or the day with -date")
	require.ErrorContains(t, run(t.Context(), []string{"-date", "2026-11-03", "-to", "2026-11-04"}, strings.NewReader(problem), &out, &errs),
		"-date is one day: give it, or -from and -to, not both")
	require.ErrorContains(t, run(t.Context(), []string{"-to", "2026-11-04"}, strings.NewReader(problem), &out, &errs),
		"the end of the period is given, not its start")
	require.ErrorContains(t, run(t.Context(), []string{"-from", "2026-11-04", "-to", "2026-11-03"}, strings.NewReader(problem), &out, &errs),
		"the period ends (2026-11-03) before it starts (2026-11-04)")

	require.NoError(t, run(t.Context(), []string{"-date", "2026-11-03", "-patience", "100ms"},
		strings.NewReader(problem), &out, &errs))
	require.Contains(t, out.String(), "Day 2026-11-03 planned with")
	require.Contains(t, out.String(), "09:00-10:00   A")
	require.Contains(t, out.String(), "recruiters            1/1")

	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-date", "2026-11-06", "-patience", "100ms"},
		strings.NewReader(problem), &out, &errs))
	require.Contains(t, errs.String(), "no availability is given in 2026-11-06")
	require.Contains(t, out.String(), "To plan later: A (R1)")

	out.Reset()
	errs.Reset()
	require.NoError(t, run(t.Context(), []string{"-from", "2026-11-07", "-to", "2026-11-08", "-patience", "100ms"},
		strings.NewReader(problem), &out, &errs))
	require.Contains(t, errs.String(), "no working day in 2026-11-07 to 2026-11-08 (weekdays, closed): nothing can be planned")
	require.Contains(t, out.String(), "To plan later: A (R1), B (R1)")
}

// interviewsOf returns the interviews of candidate name in the printed
// schedule: "Mon 2026-11-09 09:00-10:00 R2", in the order of time.
func interviewsOf(text, name string) []string {
	var ivs []string

	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		if len(f) >= 5 && f[3] == name { // day, date, time, candidate, recruiters, fixed
			ivs = append(ivs, strings.Join([]string{f[0], f[1], f[2], f[4]}, " "))
		}
	}

	return ivs
}

// A week with a closed Wednesday, three days at least between two
// interviews, and an order for A: R2, then R1.
func TestRunPeriod(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", `from: 2026-11-09
to: 2026-11-13
closed: [2026-11-11]
day: 09:00-12:00
min-gap: 3d
max-gap: unlimited
recruiters:
  R1:
  R2:
candidates:
  A: {meet: {R1: 2, R2: 1}}
  B:
    meet: [R1, R2]
    availability: {2026-11-10: 09:00-10:00, 2026-11-13: 11:00-12:00}
`)
	plan := filepath.Join(dir, "plan.yaml")

	var out, errs bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-out", plan, problem}, nil, &out, &errs))

	text := out.String()
	require.Contains(t, text, "Period 2026-11-09 to 2026-11-13 planned with the local search")
	require.Contains(t, text, "All meetings are planned.")
	require.Contains(t, text, "recruiters ")
	require.Contains(t, text, "/8", "2 recruiters, 4 working days")

	b := interviewsOf(text, "B")
	require.Len(t, b, 2, text)
	require.True(t, strings.HasPrefix(b[0], "Tue 2026-11-10 09:00-10:00 "), b)
	require.True(t, strings.HasPrefix(b[1], "Fri 2026-11-13 11:00-12:00 "), b)

	a := interviewsOf(text, "A")
	require.Len(t, a, 2, text)
	require.True(t, strings.HasSuffix(a[0], " R2") && strings.HasSuffix(a[1], " R1"), "R2 first: %v", a)
	require.Contains(t, []string{"Mon", "Tue"}, a[0][:3], "three days before the second one: %v", a)
	require.Contains(t, []string{"Thu", "Fri"}, a[1][:3], a)

	saved, err := os.ReadFile(plan)
	require.NoError(t, err)
	require.Contains(t, string(saved), "from: 2026-11-09\nto: 2026-11-13\n")
	require.Contains(t, string(saved), "      - date: 2026-11-10\n        time: 09:00-10:00\n")

	// The plan holds for its period only; -to replaces the end of the file.
	require.ErrorContains(t, run(t.Context(), []string{"-to", "2026-11-12", "-start", plan, problem}, nil, &out, &errs),
		"is the schedule of 2026-11-09 to 2026-11-13, not of 2026-11-09 to 2026-11-12")
	require.ErrorContains(t, run(t.Context(), []string{"-date", "2026-11-09", "-start", plan, problem}, nil, &out, &errs),
		"is the schedule of 2026-11-09 to 2026-11-13, not of 2026-11-09")

	// Resumed, it plans the same.
	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-start", plan, "-fix-all", problem}, nil, &out, &errs))
	require.Equal(t, a, interviewsOf(out.String(), "A"))
	require.Equal(t, b, interviewsOf(out.String(), "B"))

	// From Thursday on (-from replaces the start of the file), A and B
	// need more days.
	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-from", "2026-11-12", "-patience", "100ms", problem}, nil, &out, &errs))
	require.Contains(t, out.String(), "Period 2026-11-12 to 2026-11-13 planned with")
	require.Contains(t, out.String(), "To plan later: A (R1, R2), B (R1, R2)")
}

func TestRunExample(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"problem.yaml", "problem.json"} {
		var out bytes.Buffer
		require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-seed", "3",
			filepath.Join("..", "..", "example", name)}, nil, &out, &out))
		require.Contains(t, out.String(), "Period 2026-11-09 to 2026-11-13 planned with", name)
		require.Contains(t, out.String(), "All meetings are planned.", name)

		out.Reset()
		require.NoError(t, run(t.Context(), []string{"-date", "2026-11-10", "-patience", "200ms", "-seed", "3",
			filepath.Join("..", "..", "example", name)}, nil, &out, &out))
		require.Contains(t, out.String(), "Day 2026-11-10 planned with", name)
	}
}

// The file of the beginner's tutorial (README): no date, everybody planned,
// and the file of the next day has nobody left.
func TestRunTutorial(t *testing.T) {
	t.Parallel()

	tomorrow := filepath.Join(t.TempDir(), "tomorrow.yaml")

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-rest", tomorrow,
		filepath.Join("..", "..", "example", "simple.yaml")}, nil, &out, &out))
	require.Contains(t, out.String(), "All meetings are planned.")

	left, err := os.ReadFile(tomorrow)
	require.NoError(t, err)
	require.Contains(t, string(left), "candidates: {}")
}

func TestListObjectives(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-list-objectives"}, nil, &out, &out))
	require.Contains(t, out.String(), "recruiter-span")
}

// A, on their last day, goes before B, who may come another day.
func TestRunUrgency(t *testing.T) {
	t.Parallel()

	problem := `day: 08:00-09:00
recruiters: {R1: }
candidates:
  B: {meet: [R1]}
  A:
    meet: [R1]
    availability: {2026-11-03: 08:00-09:00, 2026-11-04: none}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-date", "2026-11-03", "-patience", "100ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "08:00-09:00   A")
	require.Contains(t, out.String(), "2. last day")
	require.Contains(t, out.String(), "To plan later: B (R1)")
}

// On Wednesday: X failed and is withdrawn, A is convened, B is not yet, and
// N arrives. A stays on Monday, B and N go from Wednesday on.
func TestRunNotBefore(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	plan := file(t, dir, "plan.yaml", `from: 2026-11-09
to: 2026-11-13
candidates:
  A:
    fixed: true
    interviews:
      - {date: 2026-11-09, time: 09:00-10:00, recruiters: [R1]}
      - {date: 2026-11-09, time: 10:00-11:00, recruiters: [R2]}
  X:
    fixed: true
    interviews:
      - {date: 2026-11-10, time: 09:00-10:00, recruiters: [R1]}
      - {date: 2026-11-10, time: 10:00-11:00, recruiters: [R2]}
  B:
    fixed: false
    interviews:
      - {date: 2026-11-09, time: 11:00-12:00, recruiters: [R1]}
`)
	problem := file(t, dir, "problem.yaml", `from: 2026-11-09
to: 2026-11-13
day: 09:00-12:00
recruiters: {R1: , R2: }
candidates:
  A: {meet: [R1, R2]}
  B: {meet: [R1]}
  N: {meet: [R2]}
`)

	var out, errs bytes.Buffer
	err := run(t.Context(), []string{"-patience", "100ms", "-start", plan, "-not-before", "2026-11-11", problem}, nil, &out, &errs)
	require.ErrorIs(t, err, errAlerts, "X is withdrawn: their appointments are to cancel")

	text := out.String()
	require.Contains(t, text, "  X: not in the problem file any more\n")
	require.Contains(t, text, "Period 2026-11-09 to 2026-11-13 planned with the local search, new interviews from Wed 2026-11-11, on a")
	require.Equal(t, []string{"Mon 2026-11-09 09:00-10:00 R1", "Mon 2026-11-09 10:00-11:00 R2"}, interviewsOf(text, "A"))
	require.Contains(t, errs.String(), "  Mon 2026-11-09 11:00-12:00 B with R1: before the first day of new interviews\n")

	for _, name := range []string{"B", "N"} {
		ivs := interviewsOf(text, name)
		require.Len(t, ivs, 1, text)
		require.Contains(t, []string{"Wed", "Thu", "Fri"}, ivs[0][:3], "%s: %v", name, ivs)
	}

	require.Contains(t, text, "All meetings are planned.")

	require.ErrorContains(t, run(t.Context(), []string{"-not-before", "2026-11-16", problem}, nil, &out, &errs),
		"not-before: 2026-11-16 is out of the period, from 2026-11-09 to 2026-11-13")
	require.ErrorContains(t, run(t.Context(), []string{"-not-before", "Wednesday", problem}, nil, &out, &errs),
		`-not-before: invalid date "Wednesday"`)
}

// Every example, in English and in French, runs and plans everybody — with
// one exception, trip.yaml, whose point is that something is left out: it
// keeps a bonus for the child and a guest who may not be free, so how much
// of it fits depends on the time the search was given. Asking it to plan
// everybody made the suite depend on the speed of the machine, and it
// failed under -race on the build server while passing everywhere else.
func TestRunEveryExample(t *testing.T) {
	t.Parallel()

	names, err := filepath.Glob(filepath.Join("..", "..", "example", "*.*"))
	require.NoError(t, err)

	french, err := filepath.Glob(filepath.Join("..", "..", "example", "fr", "*.yaml"))
	require.NoError(t, err)

	for _, name := range append(names, french...) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer
			require.NoError(t, run(t.Context(), []string{"-patience", "300ms", name}, nil, &out, &out))

			// The indispensable ones need no assertion of their own: Search
			// returns an error when one of them is left out, so NoError above
			// has already said they are all held.
			if filepath.Base(name) == "trip.yaml" {
				require.Contains(t, out.String(), "Objectives, most important first")

				return
			}

			require.Contains(t, out.String(), "All meetings are planned.")
		})
	}
}

// Every example passes -check with nothing to look into. The examples are
// what a reader copies, so a slip of the pen in one of them teaches the slip
// — and -check is the program's own opinion of what a slip looks like, so
// an example it complains about is either a bad example or a bad complaint.
// Either way it is a bug. This is not hypothetical: example/fr/trip.yaml
// shipped in v0.11.0 with two journeys written as 72h to forbid a link,
// which is exactly the mistake -check was written to catch, and no test
// looked.
func TestEveryExamplePassesTheCheck(t *testing.T) {
	t.Parallel()

	names, err := filepath.Glob(filepath.Join("..", "..", "example", "*.*"))
	require.NoError(t, err)

	french, err := filepath.Glob(filepath.Join("..", "..", "example", "fr", "*.yaml"))
	require.NoError(t, err)

	for _, name := range append(names, french...) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var out bytes.Buffer

			// No error at all: -check answers with errDoubts as soon as it has
			// anything to report, so NoError is the whole assertion. The report
			// goes in the failure message, since that is what has to be read.
			require.NoError(t, run(t.Context(), []string{"-check", name}, nil, &out, &out), out.String())
			require.Contains(t, out.String(), "nothing in it looks like a slip of the pen")
		})
	}
}

// The examples of other uses (README): meetings with everybody at once, and
// the programme of a colloquium.
func TestRunOtherUses(t *testing.T) {
	t.Parallel()

	for name, want := range map[string][]string{
		"show.yaml": {
			"Thu 2026-11-19 ", // the only day when Ada and Grace are both there
			"   graphs for everybody              Camille (host) + Ada + Grace",
			"   the joys of operations research   Camille (host) + Ada + Blaise + Grace",
		},
		"colloquium.yaml": {"Mon 2026-11-16 09:00-09:30   colloquium   opening", "Wed 2026-11-18 16:30-17:00   colloquium   closing"},
		// Saturday, while Lou is there (14:00-19:00): from two or from three,
		// which the objectives count the same.
		"roleplay.yaml": {"Sat 2026-11-28 1", ":00   the spell of Zandar   Morgane (game master) + Lou + Max + Noé"},
	} {
		var out bytes.Buffer
		require.NoError(t, run(t.Context(), []string{"-patience", "200ms", filepath.Join("..", "..", "example", name)}, nil, &out, &out))
		require.Contains(t, out.String(), "All meetings are planned.", name)

		for _, line := range want {
			require.Contains(t, out.String(), line, name)
		}
	}

	// Without a time when everybody is free, no recording rather than pieces.
	problem := `day: 09:00-12:00
recruiters:
  host:
  guest: {availability: 11:00-12:00}
  other guest: {availability: 09:00-11:00}
candidates:
  episode: {meet: [host, guest, other guest], together: true}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "To plan later: episode (host, guest, other guest)")
	require.Contains(t, out.String(), "Impossible, never free together long enough: episode (host, guest, other guest)\n")
}

// The example of a group exercise (README): Farah holds two sittings, one
// for each job, and everybody then meets a manager alone.
func TestRunSittings(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"sitting.yaml", filepath.Join("fr", "sitting.yaml")} {
		var out bytes.Buffer

		require.NoError(t, run(t.Context(),
			[]string{"-iterations", "20000", "-patience", "0", filepath.Join("..", "..", "example", name)}, nil, &out, &out))
		require.Contains(t, out.String(), "All meetings are planned.", name)

		sittings := map[string][]string{} // by time, who sits with Farah

		for line := range strings.SplitSeq(out.String(), "\n") {
			if f := strings.Fields(line); len(f) > 2 && strings.Contains(f[0], ":") && f[2] == "Farah" {
				sittings[f[0]] = append(sittings[f[0]], f[1])
			}
		}

		var groups [][]string
		for _, who := range sittings {
			groups = append(groups, who)
		}

		require.ElementsMatch(t, [][]string{{"Anselme", "Bertille", "Clovis"}, {"Domitille", "Eudes", "Flavie"}}, groups, name)
	}
}

// The order of the objectives is a choice (README, "An order for your
// case"): on the selection panel, the default order holds the meetings with
// 8 days of recruiters, who wait ten and a half hours between interviews;
// with the waiting before the days, 9 days and nobody waits.
func TestTheOrderOfTheObjectivesIsAChoice(t *testing.T) {
	t.Parallel()

	first, then := "priorities,urgency,meetings", "recruiters,recruiter-half-days,interviews,recruiter-span"

	for _, tc := range []struct {
		objectives string
		want       []string
	}{
		{first + "," + then + ",recruiter-idle", []string{"meetings 24/24", "recruiters 8/15", "recruiter-span 30h00", "recruiter-idle 10h30"}},
		{first + ",recruiter-idle," + then, []string{"meetings 24/24", "recruiter-idle 0 min", "recruiters 9/15", "recruiter-span 19h30"}},
	} {
		for _, name := range []string{"panel.yaml", filepath.Join("fr", "panel.yaml")} {
			var out bytes.Buffer

			require.NoError(t, run(t.Context(), []string{
				"-iterations", "20000", "-patience", "0", "-workers", "1",
				"-objectives", tc.objectives, filepath.Join("..", "..", "example", name),
			}, nil, &out, &out))

			text := strings.Join(strings.Fields(out.String()), " ")
			for _, want := range tc.want {
				require.Contains(t, text, want, "%s, %s", name, tc.objectives)
			}
		}
	}
}

// The candidates leave earlier when the order asks for them first (README,
// "An order for your case"): on the recruiting session by half-days, the
// default order lets them leave at 13:20 on average and its recruiters stay
// 19 h 30 between them; the order of the example, 13:02 and 21 h 30; with
// the earliest interviews in place of the ends of the candidates' days,
// 13:05. Each half-day leaves at its own time, and with the stays in place
// of the ends, where the half-days are set, the recruiters stay 21 h 30 and
// the candidates 2h02 on average.
func TestTheCandidatesLeaveEarlierWhenAskedFirst(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		objectives string
		want       []string
	}{
		{
			"priorities,urgency,meetings,recruiters,recruiter-half-days,interviews,recruiter-span,candidate-day-end",
			[]string{"meetings 28/28", "recruiter-span 19h30", "candidate-day-end leave at 13:20 on average"},
		},
		{"", []string{"meetings 28/28", "candidate-day-end leave at 13:02 on average (morning 10:32, afternoon 15:32)", "recruiter-span 21h30", "All meetings are planned."}},
		{"meetings,earliest,candidate-day-end", []string{"meetings 28/28", "candidate-day-end leave at 13:05 on average"}},
		{"meetings,candidate-stay,recruiter-span", []string{"meetings 28/28", "candidate-stay stay 2h02 on average", "recruiter-span 21h30"}},
	} {
		for _, name := range []string{"session.yaml", filepath.Join("fr", "session.yaml")} {
			args := []string{"-iterations", "20000", "-patience", "0", "-workers", "1"}
			if tc.objectives != "" {
				args = append(args, "-objectives", tc.objectives)
			}

			var out bytes.Buffer

			require.NoError(t, run(t.Context(), append(args, filepath.Join("..", "..", "example", name)), nil, &out, &out))

			text := strings.Join(strings.Fields(out.String()), " ")
			for _, want := range tc.want {
				require.Contains(t, text, want, "%s, %q", name, tc.objectives)
			}
		}
	}
}

// Somebody available on no day of the period: one line names them, rather
// than a meeting with each of their candidates.
func TestRunNamesThePeopleAbsentAllThePeriod(t *testing.T) {
	t.Parallel()

	const problem = `from: 2026-12-07
to: 2026-12-11
recruiters:
  Ines: {availability: {2026-12-09: none, 2026-12-16: 09:00-12:00}}
  Hugo:
  Lea: {availability: 08:00-09:00}
candidates:
  A: {meet: [Ines, Hugo]}
  B: {meet: [Ines]}
  C: {meet: [Hugo, Lea], availability: 10:00-12:00}
  D: {meet: [Hugo]}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "\nImpossible, available at no time of the period: Ines\n"+
		"Impossible, never free together long enough: C (Lea)\n")
}

// A shoot over two days in a row (README, other uses): each day gathers its
// whole team, thanks to the panels, or the shoot is not planned.
func TestRunShootOverDays(t *testing.T) {
	t.Parallel()

	problem := `from: 2026-11-16
to: 2026-11-20
day: 09:00-18:00
min-gap: 1d
max-gap: 1d
panels:
  - [Ada day 1, Blaise day 1]
  - [Ada day 2, Blaise day 2]
recruiters:
  Ada day 1: {availability: {2026-11-17: 09:00-18:00, 2026-11-18: 09:00-18:00}}
  Blaise day 1: {availability: {2026-11-16: 09:00-18:00, 2026-11-18: 09:00-18:00}}
  Ada day 2: {availability: {2026-11-17: 09:00-18:00, 2026-11-19: 09:00-18:00}}
  Blaise day 2: {availability: {2026-11-17: 09:00-18:00, 2026-11-19: 09:00-18:00}}
candidates:
  the shoot:
    duration: 6h
    meet: {Ada day 1: 1, Blaise day 1: 1, Ada day 2: 2, Blaise day 2: 2}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "Wed 2026-11-18 ")
	require.Contains(t, out.String(), "the shoot   Ada day 1 + Blaise day 1")
	require.Contains(t, out.String(), "Thu 2026-11-19 ")
	require.Contains(t, out.String(), "the shoot   Ada day 2 + Blaise day 2")

	// Blaise is no longer there on the 18th: no two days in a row with the
	// whole team, so no shoot, rather than Ada and Blaise on separate days.
	out.Reset()
	problem = strings.Replace(problem, "Blaise day 1: {availability: {2026-11-16: 09:00-18:00, 2026-11-18: 09:00-18:00}}",
		"Blaise day 1: {availability: {2026-11-16: 09:00-18:00}}", 1)
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms"}, strings.NewReader(problem), &out, &out))
	require.Contains(t, out.String(), "To plan later: the shoot")
}

// A person without availability when others have one may be an oversight:
// the command says who is available whenever the day allows.
func TestRunNotesPeopleWithoutAvailability(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"},
		strings.NewReader("day: 09:00-17:00\nrecruiters:\n  R1: {availability: 09:00-12:00}\n  R2: {availability: 14:00-17:00}\ncandidates:\n  A: {meet: [R1, R2]}\n"), &out, &errs))
	require.Contains(t, errs.String(), "note: no availability for A: available whenever the day allows (09:00-17:00)\n")

	// As many without as with one: the day is the rule, on purpose.
	errs.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"},
		strings.NewReader("recruiters:\n  R1: {availability: 09:00-12:00}\n  R2:\ncandidates:\n  A: {meet: [R1, R2]}\n"), &out, &errs))
	require.NotContains(t, errs.String(), "no availability")

	// Nobody has one: the day is everybody's, on purpose.
	errs.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"},
		strings.NewReader("recruiters:\n  R1:\ncandidates:\n  A: {meet: [R1]}\n"), &out, &errs))
	require.NotContains(t, errs.String(), "no availability")
}

// The schedule shows the places, and a note names a place that no journey
// names.
func TestRunShowsThePlaces(t *testing.T) {
	t.Parallel()

	const tour = "day: 08:00-20:00\nduration: 2h\nrecruiters: {Host: }\ncandidates:\n" +
		"  S1: {meet: [Host], place: Paris}\n  S2: {meet: [Host], place: Lyonn}\n" +
		"travel:\n  default: 3h\n  journeys: [[Paris, Lyon, 2h]]\n"

	var out, errs bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-objectives", "meetings,earliest"}, strings.NewReader(tour), &out, &errs))
	require.Contains(t, out.String(), "Time          Candidate   Place   Recruiters")
	require.Contains(t, errs.String(), "note: no journey names Lyonn: the default, 3h, applies (a typo?)\n")
	require.Regexp(t, `08:00-10:00 +S\d +\w+ +Host`, out.String())
	require.Regexp(t, `13:00-15:00 +S\d +\w+ +Host`, out.String(), "3 hours between the two")
}

func TestIterationLimit(t *testing.T) {
	t.Parallel()
	args := []string{"-seed", "3", "-iterations", "2000", "-workers", "1", filepath.Join("..", "..", "example", "simple.yaml")}
	var first, second bytes.Buffer
	opts, err := parseFlags(args, &first)
	require.NoError(t, err)
	require.Equal(t, 2000, searchOptions(opts, nil, &first).Iterations)
	require.NoError(t, run(t.Context(), args, nil, &first, &bytes.Buffer{}))
	require.NoError(t, run(t.Context(), args, nil, &second, &bytes.Buffer{}))
	require.NotEmpty(t, first.String())
	require.Equal(t, first.String(), second.String())
	_, err = parseFlags([]string{"-iterations", "-1"}, &first)
	require.ErrorContains(t, err, "-iterations")
}

// TestCutFrom passes the flag to the search, the default when it is left
// out, and lets the search refuse a value that is no threshold.
func TestCutFrom(t *testing.T) {
	t.Parallel()

	var errs bytes.Buffer

	opts, err := parseFlags(nil, &errs)
	require.NoError(t, err)
	require.Equal(t, planning.DefaultCutFrom, *searchOptions(opts, nil, &errs).CutFrom)

	opts, err = parseFlags([]string{"-cut-from", "0"}, &errs)
	require.NoError(t, err)
	require.Zero(t, *searchOptions(opts, nil, &errs).CutFrom)

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	require.NoError(t, run(t.Context(), []string{"-iterations", "50", "-workers", "1", "-cut-from", "2", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	err = run(t.Context(), []string{"-iterations", "50", "-cut-from", "1", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, "for a cut")
}

// TestKempe passes the share of Kempe exchanges to the search, the default
// when it is left out, nought when asked, and lets the search refuse one
// that is no share.
func TestKempe(t *testing.T) {
	t.Parallel()

	var errs bytes.Buffer

	opts, err := parseFlags(nil, &errs)
	require.NoError(t, err)
	require.InDelta(t, planning.DefaultKempe, *searchOptions(opts, nil, &errs).Kempe, 1e-12)

	opts, err = parseFlags([]string{"-kempe", "0"}, &errs)
	require.NoError(t, err)
	require.Zero(t, *searchOptions(opts, nil, &errs).Kempe)

	opts, err = parseFlags([]string{"-kempe", "0.3"}, &errs)
	require.NoError(t, err)
	require.InDelta(t, 0.3, *searchOptions(opts, nil, &errs).Kempe, 1e-12)

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	require.NoError(t, run(t.Context(), []string{"-iterations", "200", "-workers", "1", "-kempe", "0.5", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	err = run(t.Context(), []string{"-iterations", "50", "-kempe", "1.5", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, "exchange two times along a chain")
}

// A hiring team receives the candidates two at a time: Jules, who has room
// for two, and Kenza when she comes in; everybody is planned, and the
// members who could not come are said apart.
func TestRunAHiringTeam(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "500ms", filepath.Join("..", "..", "example", "team.yaml")}, nil, &out, &out))

	for _, line := range []string{
		"2. meetings         12/12   proven optimal",
		"3. team-members     14/18",
		"Inès (lead) + Jules + Kenza",
		"All meetings are planned.",
		"Team members who are not there: ",
	} {
		require.Contains(t, out.String(), line)
	}
}

// The exit codes, and what is left to say of the error once the schedule or
// the report is printed.
func TestTheExitCodes(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		err  error
		code int
		said string
	}{
		{nil, 0, ""},
		{errAlerts, 2, ""},
		{errDoubts, 2, ""},
		{errInterrupted, 130, ""},
		{fmt.Errorf("%w before any schedule was found", errInterrupted), 130, "interrupted before any schedule was found"},
		{flag.ErrHelp, 1, ""},
		{errors.New("no such file"), 1, "no such file"},
	} {
		code, said := exitCode(c.err)
		require.Equal(t, c.code, code, "%v", c.err)
		require.Equal(t, c.said, said, "%v", c.err)
	}
}

// An output never goes over the problem file or the plan to start from,
// under its name or another (a link), nor two outputs to one file; the plan
// of -start is written again with -out, as a search goes on.
func TestTheOutputsAreFilesOfTheirOwn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", "recruiters: {R1: }\ncandidates:\n  A: {meet: [R1]}\n")
	plan := filepath.Join(dir, "plan.yaml")

	link := filepath.Join(dir, "link.yaml") // the problem by another name
	if err := os.Symlink(problem, link); err != nil {
		t.Skip("no links here")
	}

	for args, want := range map[string]string{
		"-rest " + problem:               "-rest " + problem + " would write over the problem file",
		"-out " + problem:                "-out " + problem + " would write over the problem file",
		"-out " + plan + " -csv " + plan: "-out and -csv write the same file, " + plan,
		"-csv " + filepath.Join(dir, "x.csv") + " -rest " + dir + "/./x.csv": "-csv and -rest write the same file, " + dir + "/./x.csv",
		"-start " + plan + " -rest " + plan:                                  "-rest " + plan + " would write over the plan to start from",
		"-rest " + link:                                                      "-rest " + link + " would write over the problem file",
	} {
		err := run(t.Context(), append(strings.Fields(args), problem), strings.NewReader(""), io.Discard, io.Discard)
		require.EqualError(t, err, want, args)
	}

	require.NoError(t, run(t.Context(), []string{"-timeout", "1s", "-iterations", "20", "-out", plan, problem}, strings.NewReader(""), io.Discard, io.Discard))
	require.NoError(t, run(t.Context(), []string{"-timeout", "1s", "-iterations", "20", "-start", plan, "-out", plan, problem},
		strings.NewReader(""), io.Discard, io.Discard), "the plan to go on from, written again")
}
