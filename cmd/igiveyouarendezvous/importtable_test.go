package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const importedPoll = ",02/11/2026,02/11/2026,\r\n,9h-10h,10h-11h,\r\nAda,Oui,Oui,\r\nBo,Oui,Si nécessaire,\r\nBo,Non,Oui,\r\n"

// From the answers of a poll to a schedule, by way of a problem file that
// can be read over.
func TestFromAPollToASchedule(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	poll := file(t, dir, "poll.csv", importedPoll)
	settings := file(t, dir, "settings.yaml", "duration: 1h\nday: 09:00-17:00\nrecruiters: {Ada: }\n")
	into := filepath.Join(dir, "problem.yaml")

	var out, stderr bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-import", poll, "-into", into, settings}, nil, &out, &stderr))
	require.Equal(t, poll+`: 1 candidate, 1 recruiter
  new in the file: Bo
  days: Mon 2026-11-02
  answered several times, the last answer kept: Bo
  answers "if need be", taken for a yes: 1
  nothing says whom they meet: every recruiter, for those who are new

Written: `+into+`. Read it over, then:
  igiveyouarendezvous -check `+into+`
  igiveyouarendezvous `+into+"\n", out.String())
	require.Empty(t, stderr.String())

	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "200", into}, nil, &out, &stderr))
	require.Contains(t, out.String(), "10:00-11:00   Bo")

	// The file may have been worked on since: it is not written over.
	before, err := os.ReadFile(into)
	require.NoError(t, err)

	err = run(t.Context(), []string{"-import", poll, "-into", into}, nil, &out, &stderr)
	require.EqualError(t, err, "-into: "+into+" is there already: give another name, or take it away")

	after, err := os.ReadFile(into)
	require.NoError(t, err)
	require.Equal(t, before, after)
}

// Without a problem file, the table is all there is; "-" reads it from the
// standard input, and a name in .json writes one.
func TestImportingWithoutAFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	table := file(t, dir, "table.csv", "Name,Meet,Comment\nBo,Ada,hello\n")

	var out bytes.Buffer

	alone := filepath.Join(dir, "alone.yaml")
	require.NoError(t, run(t.Context(), []string{"-import", table, "-into", alone}, strings.NewReader("not: read"), &out, &out))
	require.Contains(t, out.String(), "  columns not read: Comment\n")
	require.NotContains(t, out.String(), "answered")

	text, err := os.ReadFile(alone)
	require.NoError(t, err)
	require.Equal(t, "day: 09:00-17:00\nrecruiters:\n  Ada:\ncandidates:\n  Bo:\n    meet: [Ada]\n", string(text))

	piped := filepath.Join(dir, "piped.json")
	require.NoError(t, run(t.Context(), []string{"-import", table, "-into", piped, "-"}, strings.NewReader("duration: 20m"), &out, &out))

	text, err = os.ReadFile(piped)
	require.NoError(t, err)
	require.JSONEq(t, `{"duration": "20m", "recruiters": {"Ada": null}, "candidates": {"Bo": {"meet": ["Ada"]}}}`, string(text))
}

// The demo has the table, the file and the result in memory.
func TestImportingInTheDemo(t *testing.T) {
	t.Parallel()

	args := []string{"-import", "table.csv", "-into", "problem.yaml", "-import-dates", "dmy", "-"}

	output, files, err := runInMemory(t.Context(), args, "recruiters: {Ada: }", map[string]string{"table.csv": importedPoll}, &bytes.Buffer{}, nil)
	require.NoError(t, err)
	require.Contains(t, output, "table.csv: 1 candidate, 1 recruiter\n")
	require.Contains(t, files["problem.yaml"], "from: 2026-11-02\n")
}

func TestWhatImportingRefuses(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	table := file(t, dir, "table.csv", "Name,Meet,02/11/2026\nBo,Ada,Yes\n")
	into := filepath.Join(dir, "problem.yaml")

	for _, c := range []struct {
		want string
		args []string
	}{
		{"-import: which file to write? -into problem.yaml", []string{"-import", table}},
		{"-into and -import-dates are of the table of -import, which is not given", []string{"-into", into}},
		{"-into and -import-dates are of the table of -import, which is not given", []string{"-import-dates", "dmy"}},
		{`-import-dates: "fr" is "dmy", the day first, or "mdy", the month first`, []string{"-import", table, "-into", into, "-import-dates", "fr"}},
		{table + ": line 1: 02/11/2026: is it 2 November or 11 February? say how the dates are written, day first (dmy) or month first (mdy)", []string{"-import", table, "-into", into}},
		{"-into " + table + " would write over the problem file", []string{"-import", "x.csv", "-into", table, table}},
	} {
		require.EqualError(t, run(t.Context(), c.args, nil, &bytes.Buffer{}, &bytes.Buffer{}), c.want)
	}

	require.ErrorIs(t, run(t.Context(), []string{"-import", filepath.Join(dir, "none.csv"), "-into", into}, nil, &bytes.Buffer{}, &bytes.Buffer{}), os.ErrNotExist)
	require.ErrorContains(t, run(t.Context(), []string{"-import", table, "-into", dir}, nil, &bytes.Buffer{}, &bytes.Buffer{}), "-into: ", "a directory")
	require.ErrorIs(t, run(t.Context(), []string{"-import", table, "-into", into, filepath.Join(dir, "none.yaml")}, nil, &bytes.Buffer{}, &bytes.Buffer{}), os.ErrNotExist)
	require.Error(t, run(t.Context(), []string{"-import", table, "-into", into, "-"}, strings.NewReader("colour: red"), &bytes.Buffer{}, &bytes.Buffer{}), "a file that does not hold")
	require.NoFileExists(t, into)
}
