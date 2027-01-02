package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	awayProblem = `from: 2026-11-02
to: 2026-11-03
day: 09:00-12:00
duration: 30m
max-gap: unlimited
panels: [[Ada, Dan]]
recruiters:
  Ada: {stand-ins: [Bob, Cid]}
  Bob:
  Cid: {stand-ins: [Bob]}
  Dan:
  Eve:
candidates:
  Una: {meet: [Ada]}
  Val: {meet: [Ada]}
  Wim: {meet: [Ada, Dan]}
  Wes: {meet: [Bob]}
  Xia: {meet: [Bob]}
  Yan: {meet: [Cid]}
  Zoe: {meet: [Ada]}
`
	awayPlan = `from: 2026-11-02
to: 2026-11-03
candidates:
  Una: {fixed: true, interviews: [{date: 2026-11-02, time: 09:00-09:30, recruiters: [Ada]}]}
  Val: {fixed: true, interviews: [{date: 2026-11-02, time: 09:30-10:00, recruiters: [Ada]}]}
  Wim: {fixed: true, interviews: [{date: 2026-11-02, time: 10:00-10:30, recruiters: [Ada, Dan]}]}
  Xia: {fixed: true, interviews: [{date: 2026-11-02, time: 09:30-10:00, recruiters: [Bob]}]}
  Yan: {fixed: true, interviews: [{date: 2026-11-02, time: 09:30-10:00, recruiters: [Cid]}]}
  Zoe: {fixed: true, interviews: [{date: 2026-11-03, time: 09:00-09:30, recruiters: [Ada]}]}
`
)

// awayRun runs the flags on a plan of the problem, and returns what it says.
func awayRun(t *testing.T, plan string, flags ...string) (string, error) {
	t.Helper()

	dir := t.TempDir()
	args := append([]string{"-start", file(t, dir, "plan.yaml", plan)}, flags...)

	var out bytes.Buffer

	err := run(t.Context(), append(args, file(t, dir, "problem.yaml", awayProblem)), nil, &out, &out)

	return out.String(), err
}

func TestWhoStandsIn(t *testing.T) {
	t.Parallel()

	out, err := awayRun(t, awayPlan, "-away", "Ada")
	require.ErrorIs(t, err, errAlerts)
	require.Equal(t, `Away: Ada

At the times told, with a stand-in:
  Mon 2026-11-02 09:00-09:30 Una with Bob, in place of Ada
  Mon 2026-11-02 10:00-10:30 Wim with Bob + Dan, Bob in place of Ada
  Tue 2026-11-03 09:00-09:30 Zoe with Bob, in place of Ada

Nobody can hold, to call:
  Mon 2026-11-02 09:30-10:00 Val with Ada: Bob is with Xia 09:30-10:00; Cid is with Yan 09:30-10:00
`, out)
}

// The plan written is one to go on from: with a delay, another absence, or a
// new search that keeps every appointment.
func TestAPlanWithStandInsGoesOn(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new.yaml")

	out, err := awayRun(t, awayPlan, "-away", "Ada", "-away-on", "2026-11-02 10:00-12:00", "-out", path)
	require.NoError(t, err)
	require.Contains(t, out, "Away Mon 2026-11-02 10:00-12:00: Ada\n")
	require.NotContains(t, out, "Una")

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	require.Regexp(t, `recruiters: \[Bob, Dan\]\s+in-place-of:\s+Bob: Ada\n`, string(data))

	out, err = awayRun(t, string(data), "-late", "10m", "-now", "2026-11-02 09:40")
	require.NoError(t, err)
	require.Contains(t, out, "note: Bob stands in for Ada with Wim\n")
	require.Contains(t, out, "Wim with Bob + Dan: 10:10-10:40, instead of 10:00-10:30")

	out, err = awayRun(t, string(data), "-fix-all", "-iterations", "50", "-workers", "1")
	require.NoError(t, err)
	require.Contains(t, out, "6 interviews kept (6 fixed); fixed plans that no longer hold: 0")
	require.Contains(t, out, "All meetings are planned.")
}

func TestWhatEachAbsenceWouldDo(t *testing.T) {
	t.Parallel()

	out, err := awayRun(t, strings.Replace(awayPlan, "  Yan:", "  Wes: {fixed: true, interviews: [{date: 2026-11-02, time: 11:00-11:30, recruiters: [Bob]}]}\n  Yan:", 1), "-if-away")
	require.NoError(t, err)
	require.Equal(t, `If one of them did not come, appointments held all the same, at the times told:
  Bob  0 of 2  (nobody stands in for them)
  Ada  3 of 4  (Bob 3)
  Cid  0 of 1  (none of their stand-ins can, then)
  Dan  0 of 1  (nobody stands in for them)
`, out)
}

func TestNobodyToReplace(t *testing.T) {
	t.Parallel()

	out, err := awayRun(t, awayPlan, "-away", "Bob", "-away-on", "2026-11-03")
	require.NoError(t, err)
	require.Equal(t, "Away Tue 2026-11-03: Bob\n\nNo appointment then: nothing changes.\n", out)
}

func TestAwayRefuses(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		flags []string
		want  string
	}{
		{[]string{"-away", "Una"}, "-away: no recruiter is called Una"},
		{[]string{"-away", " "}, "-away: who is away? a recruiter"},
		{[]string{"-away-on", "2026-11-02"}, "-away-on is when those of -away are away, which is not given: -away NAME"},
		{[]string{"-away", "Ada", "-if-away"}, "-if-away tells what each absence would do, and -away is one: choose one"},
		{[]string{"-away", "Ada", "-late", "10m"}, "-away keeps the times told and plans nothing: neither -late, -call-back, -different nor -rest with it"},
		{[]string{"-if-away", "-call-back", "2"}, "-if-away keeps the times told and plans nothing: neither -late, -call-back, -different nor -rest with it"},
		{[]string{"-if-away", "-out", "x.yaml"}, "-if-away only tells, and has no schedule to write"},
		{[]string{"-away", "Ada", "-away-on", ""}, `-away-on: when? "2026-11-03", "2026-11-03 10:20-18:00"`},
		{[]string{"-away", "Ada", "-away-on", "2026-11-09"}, "-away-on: 2026-11-09 is no day of the schedule"},
		{[]string{"-away", "Ada", "-away-on", "10:00-11:00"}, `-away-on: of which day? -away-on "2026-11-02 10:00-11:00"`},
		{[]string{"-away", "Ada", "-away-on", "2026-11-02 11:00-10:00"}, `-away-on: invalid time span "11:00-10:00": it ends before it starts`},
	} {
		_, err := awayRun(t, awayPlan, tt.flags...)
		require.EqualError(t, err, tt.want, "%v", tt.flags)
	}

	var out bytes.Buffer

	err := run(t.Context(), []string{"-away", "Ada", file(t, t.TempDir(), "problem.yaml", awayProblem)}, nil, &out, &out)
	require.EqualError(t, err, "-away is about a schedule: give it with -start")
}
