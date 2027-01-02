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
	// Bea was at half past nine: she withdraws, and Dan comes, who is free
	// at nine only, when Alix is there.
	toldDay = `day: 09:00-10:30
duration: 30m
objectives: [meetings]
recruiters: {Ada: }
candidates:
  Alix: {meet: [Ada]}
  Cyr: {meet: [Ada]}
  Dan: {meet: [Ada], availability: 09:00-09:30}
`
	toldPlan = `candidates:
  Alix: {fixed: false, interviews: [{time: 09:00-09:30, recruiters: [Ada]}]}
  Bea: {fixed: false, interviews: [{time: 09:30-10:00, recruiters: [Ada]}]}
  Cyr: {fixed: false, interviews: [{time: 10:00-10:30, recruiters: [Ada]}]}
`
)

// toldFiles writes the day and the plan, and returns their paths.
func toldFiles(t *testing.T, plan string) (string, string, string) {
	t.Helper()

	dir := t.TempDir()
	day, told := filepath.Join(dir, "day.yaml"), filepath.Join(dir, "told.yaml")
	require.NoError(t, os.WriteFile(day, []byte(toldDay), 0o600))
	require.NoError(t, os.WriteFile(told, []byte(plan), 0o600))

	return dir, day, told
}

// The list tells what nobody called back brings, then what one call does,
// for whom, and writes a plan for each.
func TestWhatEachCallBackBrings(t *testing.T) {
	t.Parallel()

	dir, day, told := toldFiles(t, toldPlan)

	var out, notes bytes.Buffer
	require.NoError(t, run(t.Context(), []string{
		"-iterations", "3000", "-workers", "1", "-start", told, "-out", filepath.Join(dir, "plan.yaml"), "-call-back", "0-2", day,
	}, nil, &out, &notes))

	text := out.String()
	require.Contains(t, text, "Nobody called back\n  meetings 2\n")
	require.Contains(t, text, "1 candidate called back\n  meetings 3\n")
	require.Contains(t, text, "    Alix: 09:30-10:00 with Ada, instead of 09:00-09:30 with Ada\n")
	require.Contains(t, text, "    Dan, new: 09:00-09:30 with Ada\n")
	require.Contains(t, text, "    to tell too, their day changes: Ada\n")
	require.NotContains(t, text, "2 candidates")

	one, err := os.ReadFile(filepath.Join(dir, "plan-1.yaml"))
	require.NoError(t, err)
	require.Contains(t, string(one), "Dan")

	nobody, err := os.ReadFile(filepath.Join(dir, "plan-0.yaml"))
	require.NoError(t, err)
	require.NotContains(t, string(nobody), "Dan")
}

// With a number, one schedule, and who is called back at its end.
func TestAsManyCallBacksAtMost(t *testing.T) {
	t.Parallel()

	_, day, told := toldFiles(t, toldPlan)

	for most, want := range map[string]string{"0": "\n0 candidates called back\n", "1": "\n1 candidate called back\n    Alix: 09:30-10:00"} {
		var out bytes.Buffer
		require.NoError(t, run(t.Context(), []string{"-iterations", "3000", "-workers", "1", "-start", told, "-call-back", most, day}, nil, &out, &out))
		require.Contains(t, out.String(), "Objectives, most important first")
		require.Contains(t, out.String(), want)
	}
}

// Those whose appointments no longer hold are called back in any case: the
// number comes on top of them.
func TestTheCallBacksComeOnTop(t *testing.T) {
	t.Parallel()

	_, day, told := toldFiles(t, strings.Replace(toldPlan, "Alix: {fixed: false, interviews: [{time: 09:00-09:30",
		"Alix: {fixed: false, interviews: [{time: 08:00-08:30", 1))

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "3000", "-workers", "1", "-start", told, "-call-back", "0", day}, nil, &out, &out))
	require.Contains(t, out.String(), "\n1 candidate called back\n    Alix: 09:30-10:00 with Ada, instead of 08:00-08:30 with Ada\n")
}

// What the flag refuses.
func TestTheCallBacksTheFlagRefuses(t *testing.T) {
	t.Parallel()

	_, day, told := toldFiles(t, toldPlan)

	for value, want := range map[string]string{
		"two": "is how many candidates at most", "-1": "is how many candidates at most", "1-3": "from nobody, such as 0-3",
	} {
		var out bytes.Buffer
		require.ErrorContains(t, run(t.Context(), []string{"-start", told, "-call-back", value, day}, nil, &out, &out), want)
	}

	var out bytes.Buffer
	require.ErrorContains(t, run(t.Context(), []string{"-call-back", "1", day}, nil, &out, &out), "of the -start schedule")
	require.ErrorContains(t, run(t.Context(), []string{"-start", told, "-call-back", "0-1", "-csv", "x.csv", day}, nil, &out, &out), "writes the plans only")
}

// Nobody is called back, and Bo changes rooms all the same: the one he was
// told is taken by a jury that fits nowhere else. It is told.
func TestAnotherRoomIsTold(t *testing.T) {
	t.Parallel()

	const (
		day = `day: 09:00-09:30
duration: 30m
objectives: [meetings]
rooms: {Hopper: 3, Monet: 2}
panels: [[Ida, Jules]]
recruiters: {Ida: , Jules: , Nils: }
candidates:
  Alix: {meet: [Ida, Jules]}
  Bo: {meet: [Nils]}
`
		plan = `candidates:
  Bo: {fixed: false, interviews: [{time: 09:00-09:30, recruiters: [Nils], room: Hopper}]}
`
	)

	told := filepath.Join(t.TempDir(), "told.yaml")
	require.NoError(t, os.WriteFile(told, []byte(plan), 0o600))

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "500", "-workers", "1", "-start", told, "-call-back", "0"}, strings.NewReader(day), &out, &out))
	require.Contains(t, out.String(), "\n0 candidates called back\n")
	require.Contains(t, out.String(), "    Bo, same time, another room: Monet, instead of Hopper\n")
}

// Bea withdraws, and nobody is called back: Ada is told all the same, she
// had half past nine with her. Dan was told Cid, who is no longer there: he
// is called back, and not a newcomer, with what he was told.
func TestThoseWhoAreGoneAreCounted(t *testing.T) {
	t.Parallel()

	const (
		day = `day: 09:00-10:30
duration: 30m
objectives: [meetings]
recruiters: {Ada: , Ben: }
candidates:
  Alix: {meet: [Ada]}
  Dan: {meet: [Ben]}
`
		alone = `candidates:
  Alix: {fixed: false, interviews: [{time: 09:00-09:30, recruiters: [Ada]}]}
  Bea: {fixed: false, interviews: [{time: 09:30-10:00, recruiters: [Ada]}]}
`
	)

	plan := func(text string, most string) string {
		told := filepath.Join(t.TempDir(), "told.yaml")
		require.NoError(t, os.WriteFile(told, []byte(text), 0o600))

		var out, notes bytes.Buffer
		require.NoError(t, run(t.Context(), []string{"-iterations", "500", "-workers", "1", "-start", told, "-call-back", most}, strings.NewReader(day), &out, &notes))

		return out.String()
	}

	require.Contains(t, plan(alone, "0-1"), "Nobody called back\n  meetings 2\n    Dan, new: ")
	require.Regexp(t, `to tell too, their day changes: Ada, Ben\n`, plan(alone, "0"))

	gone := alone + "  Dan: {fixed: false, interviews: [{time: 09:00-09:30, recruiters: [Cid]}]}\n"
	require.Contains(t, plan(gone, "0-1"), "1 candidate called back\n  meetings 2\n    Dan: ")
	require.NotContains(t, plan(gone, "0-1"), "Nobody")

	text := plan(gone, "0")
	require.Contains(t, text, "\n1 candidate called back\n    Dan: ")
	require.Contains(t, text, "with Ben, instead of 09:00-09:30 with Cid\n")
	require.NotContains(t, text, "Dan, new")
	require.Regexp(t, `to tell too, their day changes: Ada, Ben, Cid\n`, text)
}
