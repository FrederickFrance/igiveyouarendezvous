package main

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The hours that two people prefer and cannot both have: told by name.
func TestTheWishesNotGrantedAreTold(t *testing.T) {
	t.Parallel()

	const day = `day: 09:00-12:00
duration: 1h
recruiters:
  Ada: {prefers: 09:00-11:00}
  Bob: {prefers: 09:00-10:00}
candidates:
  Ann: {meet: [Ada], prefers: 11:00-12:00, availability: 11:00-12:00}
  Max: {meet: [Ada]}
  Zoe: {meet: [Bob], prefers: 10:00-12:00}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-workers", "1"}, strings.NewReader(day), &out, &out))
	require.Regexp(t, `preferred-hours +2/5 +proven optimal`, out.String())
	require.Contains(t, out.String(), "\nNot at the hours they prefer:\n  Ada: 11:00-12:00 with Ann\n")
	require.Regexp(t, `\n  (Bob: 1[01]:00-1[12]:00 with Zoe|Zoe: 09:00-10:00 with Bob)\n`, out.String())
	require.NotContains(t, out.String(), "Ann: 11")

	withoutWishes := regexp.MustCompile(`(, )?prefers: [-0-9:]+`).ReplaceAllString(day, "")

	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-workers", "1"}, strings.NewReader(withoutWishes), &out, &out))
	require.NotContains(t, out.String(), "prefer")
}

// Without the objective, the list says that nothing was done for the wishes;
// and a sitting is told once.
func TestTheWishesNobodyCounts(t *testing.T) {
	t.Parallel()

	const day = `day: 09:00-10:00
duration: 1h
objectives: [meetings]
recruiters:
  Ada: {capacity: 3, prefers: 11:00-12:00}
candidates:
  Ann: {meet: [Ada]}
  Max: {meet: [Ada]}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-workers", "1"}, strings.NewReader(day), &out, &out))
	require.Contains(t, out.String(), "\nNot at the hours they prefer (preferred-hours is not among the objectives: nothing was done for it):\n  Ada: 09:00-10:00 with Ann, Max\n")
}

// A stand-in who would rather have other hours is told so.
func TestAStandInAtOtherHours(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var out, notes bytes.Buffer
	require.NoError(t, run(t.Context(), []string{
		"-away", "Ada",
		"-start", file(t, dir, "plan.yaml", "candidates: {Ann: {fixed: false, interviews: [{time: 09:00-10:00, recruiters: [Ada]}]}}\n"),
		file(t, dir, "problem.yaml", "day: 09:00-12:00\nduration: 1h\nrecruiters: {Ada: {stand-ins: [Bob]}, Bob: {prefers: 10:00-12:00}}\ncandidates: {Ann: {meet: [Ada]}}\n"),
	}, nil, &out, &notes))
	require.Contains(t, out.String(), "09:00-10:00 Ann with Bob, in place of Ada, at hours they would rather not\n")
}
