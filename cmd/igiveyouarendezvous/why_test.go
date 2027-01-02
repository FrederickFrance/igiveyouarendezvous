package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	whyProblem = `day: 09:00-12:00
duration: 1h
recruiters:
  Ada: {availability: 09:00-11:00}
  Bob: {max-meetings: 1}
candidates:
  Yan: {meet: [Ada]}
  Zoe: {meet: [Ada], availability: 09:00-10:00}
  Wim: {meet: [Bob], availability: 09:00-10:00}
  Una: {meet: [Bob], availability: 11:00-12:00}
  Tom: {meet: [Ada], availability: 11:00-12:00}
`
	whyPlan = `candidates:
  Yan: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}
  Wim: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Bob]}]}
`
)

// whyRun runs the flags on the plan, and returns what it says.
func whyRun(t *testing.T, flags ...string) (string, error) {
	t.Helper()

	dir := t.TempDir()
	args := append([]string{"-start", file(t, dir, "plan.yaml", whyPlan), "-iterations", "300", "-workers", "1"}, flags...)

	var out, notes bytes.Buffer

	err := run(t.Context(), append(args, file(t, dir, "problem.yaml", whyProblem)), nil, &out, &notes)

	return out.String(), err
}

func TestWhyNotReceived(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new.yaml")

	out, err := whyRun(t, "-why", "Zoe", "-out", path)
	require.NoError(t, err)
	require.Equal(t, `Why Zoe is not received

Who they are to meet:
  Ada, 1h: there at the same time 09:00-10:00, but never free for 1h in a row

What would be enough, any one of these:
  - 1 candidate called back (Yan 10:00-11:00 with Ada, instead of 09:00-10:00 with Ada): Zoe 09:00-10:00 with Ada
  - Zoe there 10:00-11:00 too: Zoe 10:00-11:00 with Ada
  - Yan left out, and Zoe in their place
`, out)

	// The plan written is the first of them.
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Regexp(t, `Zoe:\s+fixed: false\s+interviews:\s+- time: 09:00-10:00`, string(data))
	require.Regexp(t, `Yan:\s+fixed: false\s+interviews:\s+- time: 10:00-11:00`, string(data))
}

func TestWhySeveral(t *testing.T) {
	t.Parallel()

	out, err := whyRun(t, "-why", "Una", "-why", "Tom", "-why", "Wim")
	require.NoError(t, err)
	require.Equal(t, `Why Una is not received

Who they are to meet:
  Bob, 1h: there at the same time 11:00-12:00, but Bob holds 1 meeting already, the most written

What would be enough, any one of these:
  - Bob holding more than 1 meeting: Una 11:00-12:00 with Bob
  - Wim left out, and Una in their place

Why Tom is not received

Who they are to meet:
  Ada, 1h: never there at the same time

Even with nobody else to receive, the hours written do not allow it.

What would be enough, any one of these:
  - Tom there 10:00-11:00 too: Tom 10:00-11:00 with Ada
  - Ada there 11:00-12:00 too: Tom 11:00-12:00 with Ada

Wim is received: 09:00-10:00 with Bob
`, out)
}

// A way that changes the problem is no schedule of it: nothing is written.
func TestWhyWritesNothingThatDoesNotHold(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new.yaml")

	_, err := whyRun(t, "-why", "Una", "-out", path)
	require.NoError(t, err)
	require.NoFileExists(t, path)
}

// The sentences that depend on the case, on problems of their own.
func TestWhySaysWhatIsTrue(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, problem, plan string
		flags               []string
		want                []string
		none                string
	}{
		{
			"too short", "recruiters: {Ada: {availability: 09:00-09:30}}\ncandidates: {Zoe: {meet: [Ada]}}", "{}", nil,
			[]string{"Ada, 1h: there at the same time 09:00-09:30, which is too short\n", "the hours written do not allow it", "  - Ada there 09:30-10:00 too: Zoe 09:00-10:00 with Ada\n"}, "fit",
		},
		{
			"a longer day", "recruiters: {Ada: }\ncandidates: {Ann: {meet: [Ada]}, Max: {meet: [Ada]}, Zoe: {meet: [Ada]}}",
			"{Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}, Max: {fixed: false, interviews: [{time: 10:00-11:00, recruiters: [Ada]}]}}", nil,
			[]string{"  - a longer day, 11:00-12:00 too: Zoe 11:00-12:00 with Ada\n", "  - one of these left out, and Zoe in their place: Ann, Max\n"}, "called back",
		},
		{
			"a longer day, and hours of her own", "recruiters: {Ada: {availability: 09:00-11:00}}\ncandidates: {Ann: {meet: [Ada]}, Max: {meet: [Ada]}, Zoe: {meet: [Ada]}}",
			"{Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}, Max: {fixed: false, interviews: [{time: 10:00-11:00, recruiters: [Ada]}]}}", nil,
			[]string{"  - a longer day, 11:00-12:00 too, and Ada there 11:00-12:00 too: Zoe 11:00-12:00 with Ada\n"}, "rooms",
		},
		{
			"a number of rooms", "rooms: 1\nrecruiters: {Ada: , Bob: }\ncandidates: {Ann: {meet: [Ada]}, Max: {meet: [Ada]}, Zoe: {meet: [Bob]}}",
			"{Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}, Max: {fixed: false, interviews: [{time: 10:00-11:00, recruiters: [Ada]}]}}", nil,
			[]string{"still free 09:00-11:00\n  (the rooms are not counted here)\n", "  - one more room: Zoe"}, "called back",
		},
		{
			"one more in a day", "recruiters: {Ada: {max-per-day: 1}}\ncandidates: {Ann: {meet: [Ada]}, Zoe: {meet: [Ada]}}",
			"{Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}}", nil,
			[]string{"  - Ada with more than 1 interview in a day: Zoe 10:00-11:00 with Ada\n"}, "called back",
		},
		{
			"one more in her day", "recruiters: {Ada: , Bob: }\ncandidates: {Zoe: {meet: [Ada, Bob], max-per-day: 1}}", "{}", nil,
			[]string{"  - Zoe with more than 1 interview in a day: Zoe "}, "called back",
		},
		{
			"a guest who is not there", "recruiters: {Ada: , Bob: {availability: 10:00-11:00}}\ncandidates: {Zoe: {meet: {Ada: {}, Bob: {optional: true}}, together: true, availability: 09:00-10:00}}",
			"{Zoe: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}}", nil,
			[]string{"Zoe is received: 09:00-10:00 with Ada, without Bob, invited as a guest\n"}, "Why",
		},
		{
			"another room", "rooms: {Small: 2, Big: 4}\nrecruiters: {Ada: {availability: 09:00-10:00}, Bob: {availability: 09:00-10:00}}\ncandidates: {Ann: {meet: [Ada]}, Zoe: {meet: [Bob], seats: 3}}",
			"{Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada], room: Big}]}}", nil,
			[]string{"(the rooms are not counted here)", "  - Ann, same time, another room: 09:00-10:00 with Ada, in Small, instead of 09:00-10:00 with Ada, in Big: Zoe 09:00-10:00 with Bob, in Big\n"}, "called back",
		},
		{
			"out of time", "recruiters: {Ada: }\ncandidates: {Zoe: {meet: [Ada]}}", "{}", []string{"-timeout", "1ns"},
			[]string{"The time ran out before everything was looked for"}, "Nothing was found",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			args := append([]string{"-start", file(t, dir, "plan.yaml", "candidates: "+tt.plan+"\n"), "-why", "Zoe", "-iterations", "300", "-workers", "1"}, tt.flags...)

			var out, notes bytes.Buffer

			require.NoError(t, run(t.Context(), append(args, file(t, dir, "problem.yaml", "day: 09:00-11:00\nduration: 1h\n"+tt.problem+"\n")), nil, &out, &notes))

			for _, want := range tt.want {
				require.Contains(t, out.String(), want)
			}

			require.NotContains(t, out.String(), tt.none)
		})
	}
}

// Somebody who stops it is not told to give it more time.
func TestWhyStopped(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var out, notes bytes.Buffer

	require.NoError(t, run(ctx, []string{"-start", file(t, dir, "plan.yaml", whyPlan), "-why", "Zoe", file(t, dir, "problem.yaml", whyProblem)}, nil, &out, &notes))
	require.Contains(t, out.String(), "\nStopped before everything was looked for.\n")
	require.NotContains(t, out.String(), "-timeout")
}

// A schedule that leaves somebody else out is not written for them.
func TestWhyWritesNobodyOut(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "new.yaml")

	var out, notes bytes.Buffer

	require.NoError(t, run(t.Context(), []string{
		"-why", "Zoe", "-out", path, "-iterations", "300", "-workers", "1",
		"-start", file(t, dir, "plan.yaml", "candidates: {A: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}, B: {fixed: false, interviews: [{time: 10:00-11:00, recruiters: [Ada]}]}, "+
			"C: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Bob]}]}, D: {fixed: false, interviews: [{time: 10:00-11:00, recruiters: [Bob]}]}}\n"),
		file(t, dir, "problem.yaml", "day: 09:00-11:00\nduration: 1h\nrecruiters: {Ada: {max-meetings: 2}, Bob: {max-meetings: 2}}\n"+
			"candidates: {A: {meet: [Ada]}, B: {meet: [Ada]}, C: {meet: [Bob]}, D: {meet: [Bob]}, Zoe: {meet: [Ada, Bob], availability: 09:00-11:00}}\n"),
	}, nil, &out, &notes))
	require.Contains(t, out.String(), "No single change was found that would be enough. Together, these would:\n  - ")
	require.Contains(t, out.String(), " left out: Zoe ")
	require.Contains(t, notes.String(), "note: nothing is written: no schedule was found that receives them, and everybody else still")
	require.NoFileExists(t, path)
}

func TestWhyRefuses(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		flags []string
		want  string
	}{
		{[]string{"-why", " "}, "-why: who is not received? a candidate"},
		{[]string{"-why", "Ada"}, "-why: Ada is a recruiter: ask for a candidate"},
		{[]string{"-why", "Zut"}, "-why: no candidate is called Zut"},
		{[]string{"-why", "Zoe", "-late", "10m"}, "-why only explains: neither -late, -away, -if-away, -call-back, -different nor -rest with it"},
		{[]string{"-why", "Zoe", "-if-away"}, "-why only explains: neither -late, -away, -if-away, -call-back, -different nor -rest with it"},
		{[]string{"-why", "Zoe", "-why", "Una", "-out", "x.yaml"}, "-why writes the schedule that receives one candidate: ask for one at a time"},
	} {
		_, err := whyRun(t, tt.flags...)
		require.EqualError(t, err, tt.want, "%v", tt.flags)
	}

	var out bytes.Buffer

	err := run(t.Context(), []string{"-why", "Zoe", file(t, t.TempDir(), "problem.yaml", whyProblem)}, nil, &out, &out)
	require.EqualError(t, err, "-why is about a schedule: give it with -start")
}
