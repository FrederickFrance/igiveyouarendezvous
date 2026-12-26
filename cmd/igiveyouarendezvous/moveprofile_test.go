package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// -move-profile picks a profile built in, the default one when it is left
// out; a name the search does not know is refused, with the names it knows.
func TestTheMoveProfileFlagPicksABuiltInProfile(t *testing.T) {
	t.Parallel()

	var errs bytes.Buffer

	opts, err := parseFlags(nil, &errs)
	require.NoError(t, err)
	opts.files = disk

	pr, err := moveProfile(opts)
	require.NoError(t, err)
	require.Equal(t, planning.DefaultProfile(), pr)

	for _, want := range planning.Profiles() {
		opts, err := parseFlags([]string{"-move-profile", want.Name}, &errs)
		require.NoError(t, err)
		opts.files = disk

		pr, err := moveProfile(opts)
		require.NoError(t, err)
		require.Equal(t, want, pr)
	}

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	err = run(t.Context(), []string{"-iterations", "50", "-move-profile", "nimble", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, `-move-profile: planning: no such profile: "nimble"; the profiles are default`)
}

// -move-profile-file reads a profile in a file, named after it unless it
// names itself; the settings given on the command line go over it, and a
// profile chosen both ways is refused.
func TestTheMoveProfileFileIsRead(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "steady.yaml")
	require.NoError(t, os.WriteFile(path, []byte("history: 50\nkempe: 0.4\nswap: 0\n"), 0o600))

	var errs bytes.Buffer

	opts, err := parseFlags([]string{"-move-profile-file", path, "-kempe", "0.2"}, &errs)
	require.NoError(t, err)
	opts.files = disk

	pr, err := moveProfile(opts)
	require.NoError(t, err)

	want := planning.DefaultProfile()
	want.Name, want.History, want.Kempe, want.Swap = "steady", 50, 0.4, 0
	require.Equal(t, want, pr)

	opts.prof = &pr
	so := searchOptions(opts, nil, &errs)
	require.Equal(t, &pr, so.Profile)
	require.InDelta(t, 0.2, *so.Kempe, 1e-12, "-kempe goes over the profile")

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	require.NoError(t, run(t.Context(), []string{"-iterations", "200", "-workers", "1", "-move-profile-file", path, simple}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	err = run(t.Context(), []string{"-move-profile", "default", "-move-profile-file", path, simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, "one or the other")

	bad := filepath.Join(dir, "bad.yaml")
	require.NoError(t, os.WriteFile(bad, []byte("histry: 50\n"), 0o600))
	err = run(t.Context(), []string{"-move-profile-file", bad, simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, `bad.yaml: line 1: unknown key "histry"`)

	err = run(t.Context(), []string{"-move-profile-file", filepath.Join(dir, "none.yaml"), simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.Error(t, err)
}

// A profile file may ask for the long start: it is read into the profile
// the search is given, and the schedule written with it, on a problem whose
// meetings have several lengths, is one the search takes whole to resume
// from. What the long start does is checked where it is made, in planning.
func TestTheMoveProfileFileAsksForTheLongStart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "long.yaml")
	require.NoError(t, os.WriteFile(path, []byte("long-start: true\n"), 0o600))

	var errs bytes.Buffer

	opts, err := parseFlags([]string{"-move-profile-file", path}, &errs)
	require.NoError(t, err)
	opts.files = disk

	pr, err := moveProfile(opts)
	require.NoError(t, err)

	want := planning.DefaultProfile()
	want.Name, want.LongStart = "long", true
	require.Equal(t, want, pr)

	session := filepath.Join("..", "..", "example", "session.yaml") // interviews of 30 and 45 minutes
	out := filepath.Join(dir, "schedule.yaml")

	require.NoError(t, run(t.Context(), []string{"-iterations", "200", "-workers", "1", "-seed", "3", "-move-profile-file", path, "-out", out, session}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	// The plan it wrote is one the search takes whole, to resume from.
	var kept bytes.Buffer

	require.NoError(t, run(t.Context(), []string{"-iterations", "1", "-workers", "1", "-start", out, session}, nil, &bytes.Buffer{}, &kept))
	require.Contains(t, kept.String(), "interviews kept (0 fixed); fixed plans that no longer hold: 0; interviews dropped: 0,")
}

// A profile file may ask for the growing start: it is read into the profile
// the search is given, and a run with it on a problem of more than twenty
// candidates writes a schedule the search takes whole to resume from, and
// prints its progress, the last line being of everybody. What the growing
// start does is checked where it is made, in planning.
func TestTheMoveProfileFileAsksForTheGrowingStart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "grow.yaml")
	require.NoError(t, os.WriteFile(path, []byte("grow-start: true\n"), 0o600))

	var errs bytes.Buffer

	opts, err := parseFlags([]string{"-move-profile-file", path}, &errs)
	require.NoError(t, err)
	opts.files = disk

	pr, err := moveProfile(opts)
	require.NoError(t, err)

	want := planning.DefaultProfile()
	want.Name, want.GrowStart = "grow", true
	require.Equal(t, want, pr)

	// Twenty-four candidates who each meet two of four recruiters.
	var problem strings.Builder

	problem.WriteString("from: 2027-03-01\nto: 2027-03-02\nday: 09:00-17:00\nduration: 30m\nmax-gap: unlimited\n" +
		"recruiters:\n  Ada:\n  Bo:\n  Cy:\n  Dee:\ncandidates:\n")

	for c := range 24 {
		pair := [][2]string{{"Ada", "Bo"}, {"Bo", "Cy"}, {"Cy", "Dee"}, {"Dee", "Ada"}}[c%4]
		fmt.Fprintf(&problem, "  Candidate %02d: {meet: [%s, %s]}\n", c, pair[0], pair[1])
	}

	file := filepath.Join(dir, "problem.yaml")
	require.NoError(t, os.WriteFile(file, []byte(problem.String()), 0o600))

	out := filepath.Join(dir, "schedule.yaml")

	var progress bytes.Buffer

	require.NoError(t, run(t.Context(), []string{"-iterations", "400", "-workers", "1", "-seed", "3", "-progress",
		"-move-profile-file", path, "-out", out, file}, nil, &bytes.Buffer{}, &progress))
	require.Contains(t, progress.String(), "meetings 48", "everybody is planned at the end")

	var kept bytes.Buffer

	require.NoError(t, run(t.Context(), []string{"-iterations", "1", "-workers", "1", "-start", out, file}, nil, &bytes.Buffer{}, &kept))
	require.Contains(t, kept.String(), "48 interviews kept (0 fixed); fixed plans that no longer hold: 0; interviews dropped: 0,")
}

// -exact 0 goes over a profile that re-times days exactly, as the other
// settings do; left out, the profile's share stays.
func TestExactNoughtGoesOverTheProfile(t *testing.T) {
	t.Parallel()

	exacting := planning.DefaultProfile()
	exacting.Exact = 0.3

	var errs bytes.Buffer

	opts, err := parseFlags([]string{"-exact", "0"}, &errs)
	require.NoError(t, err)

	opts.prof = &exacting
	so := searchOptions(opts, nil, &errs)
	require.Zero(t, so.Profile.Exact)
	require.InDelta(t, 0.3, exacting.Exact, 1e-12, "the profile itself unchanged")

	opts, err = parseFlags(nil, &errs)
	require.NoError(t, err)

	opts.prof = &exacting
	so = searchOptions(opts, nil, &errs)
	require.InDelta(t, 0.3, so.Profile.Exact, 1e-12)
	require.Zero(t, so.Exact)

	opts, err = parseFlags([]string{"-exact", "0.1"}, &errs)
	require.NoError(t, err)

	opts.prof = &exacting
	require.InDelta(t, 0.1, searchOptions(opts, nil, &errs).Exact, 1e-12)
}

// The demo, in memory, reads a profile file from its inputs.
func TestTheDemoReadsAProfileFile(t *testing.T) {
	t.Parallel()

	problem, err := os.ReadFile(filepath.Join("..", "..", "example", "simple.yaml"))
	require.NoError(t, err)

	var errs bytes.Buffer

	_, _, err = runInMemory(t.Context(), []string{"-iterations", "100", "-workers", "1", "-moves", "-move-profile-file", "p.yaml"},
		string(problem), map[string]string{"p.yaml": "kempe: 0\nhistory: 5\n"}, &errs, nil)
	require.NoError(t, err)
	require.NotContains(t, errs.String(), "kempe ")

	_, _, err = runInMemory(t.Context(), []string{"-iterations", "100", "-move-profile-file", "q.yaml"},
		string(problem), map[string]string{}, &errs, nil)
	require.ErrorContains(t, err, "open q.yaml")
}

// -retime given goes over the profile, a negative share too, which gives
// the choice back to the search; left out, the profile's share stays.
func TestRetimeGoesOverTheProfile(t *testing.T) {
	t.Parallel()

	fixed := planning.DefaultProfile()
	fixed.Retime = 0.3

	var errs bytes.Buffer

	opts, err := parseFlags([]string{"-retime", "-1"}, &errs)
	require.NoError(t, err)

	opts.prof = &fixed
	so := searchOptions(opts, nil, &errs)
	require.Nil(t, so.Retime)
	require.InDelta(t, -1, so.Profile.Retime, 1e-12)
	require.InDelta(t, 0.3, fixed.Retime, 1e-12, "the profile itself unchanged")

	opts, err = parseFlags([]string{"-retime", "0.6"}, &errs)
	require.NoError(t, err)

	opts.prof = &fixed
	require.InDelta(t, 0.6, *searchOptions(opts, nil, &errs).Retime, 1e-12)

	opts, err = parseFlags(nil, &errs)
	require.NoError(t, err)

	opts.prof = &fixed
	so = searchOptions(opts, nil, &errs)
	require.Nil(t, so.Retime)
	require.InDelta(t, 0.3, so.Profile.Retime, 1e-12)
}

// A profile that is no profile is told before anything else, with -check
// too, which reads no profile otherwise.
func TestAWrongProfileIsToldFirst(t *testing.T) {
	t.Parallel()

	simple := filepath.Join("..", "..", "example", "simple.yaml")

	err := run(t.Context(), []string{"-check", "-move-profile", "nimble", simple}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, `no such profile: "nimble"`)

	err = run(t.Context(), []string{"-move-profile", "nimble", filepath.Join(t.TempDir(), "none.yaml")}, nil, &bytes.Buffer{}, &bytes.Buffer{})
	require.ErrorContains(t, err, `no such profile: "nimble"`, "before the problem file, which does not exist")
}
