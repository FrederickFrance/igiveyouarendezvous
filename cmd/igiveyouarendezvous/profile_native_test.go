//go:build !(js && wasm)

package main

import (
	"bytes"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A run writes the profiles asked for, which go tool pprof reads: gzipped
// protocol buffers.
func TestTheProfilesOfARun(t *testing.T) { //nolint:paralleltest // one CPU profile at a time in a process
	if f := flag.Lookup("test.cpuprofile"); f != nil && f.Value.String() != "" {
		t.Skip("go test -cpuprofile profiles the tests already: one CPU profile at a time in a process")
	}

	dir := t.TempDir()
	cpu, mem := filepath.Join(dir, "cpu.prof"), filepath.Join(dir, "mem.prof")

	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-cpuprofile", cpu, "-memprofile", mem},
		strings.NewReader(fiveCandidates), io.Discard, io.Discard))

	for _, path := range []string{cpu, mem} {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.True(t, bytes.HasPrefix(data, []byte{0x1f, 0x8b}), "%s: gzipped, as pprof writes", path)
	}
}

// A profile is a file of its own, as the other outputs: never the problem
// file, nor the plan to start from, nor the file of another output.
func TestTheProfilesAreFilesOfTheirOwn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", "recruiters: {R1: }\ncandidates:\n  A: {meet: [R1]}\n")
	csv, plan := filepath.Join(dir, "plan.csv"), filepath.Join(dir, "plan.yaml")

	for args, want := range map[string]string{
		"-cpuprofile " + problem:                     "-cpuprofile " + problem + " would write over the problem file",
		"-memprofile " + problem:                     "-memprofile " + problem + " would write over the problem file",
		"-csv " + csv + " -memprofile " + csv:        "-csv and -memprofile write the same file, " + csv,
		"-cpuprofile " + csv + " -memprofile " + csv: "-cpuprofile and -memprofile write the same file, " + csv,
		"-start " + plan + " -cpuprofile " + plan:    "-cpuprofile " + plan + " would write over the plan to start from",
		"-out " + plan + " -memprofile " + plan:      "-out and -memprofile write the same file, " + plan,
	} {
		err := run(t.Context(), append(strings.Fields(args), problem), strings.NewReader(""), io.Discard, io.Discard)
		require.EqualError(t, err, want, args)
	}
}

// The error of a run is the same with its profiles written: exitCode tells
// some by their value, such as the bare errInterrupted of a search stopped
// after a schedule was found. A profile that fails is the error of a run
// that went well; after one that did not, its exit code stays, and the
// failure is said all the same, which exitCode would not say of alerts,
// doubts or an interruption.
func TestTheProfilesKeepTheErrorOfTheRun(t *testing.T) {
	t.Parallel()

	other := errors.New("no such file")

	for _, err := range []error{nil, errInterrupted, errAlerts, errDoubts, other} {
		var said strings.Builder
		require.Equal(t, err, withProfiles(err, nil, &said))
		require.Empty(t, said.String())

		failed := errors.New("disk full")
		got := withProfiles(err, failed, &said)

		if err == nil {
			require.Equal(t, failed, got)
			require.Empty(t, said.String())

			continue
		}

		require.Equal(t, err, got)
		require.Equal(t, "error: disk full\n", said.String(), "%v", err)
	}

	code, _ := exitCode(withProfiles(errInterrupted, nil, io.Discard))
	require.Equal(t, 130, code)
}

// A profile that cannot be written stops the run before the search, not
// after it: a directory for a file, a folder that is not there.
func TestAProfileThatCannotBeWrittenStopsTheRunAtOnce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "problem.yaml", fiveCandidates)

	for _, flag := range []string{"-cpuprofile", "-memprofile"} {
		for _, path := range []string{dir, filepath.Join(dir, "no", "such", "x.prof")} {
			var out strings.Builder

			start := time.Now()
			err := run(t.Context(), []string{"-timeout", "1m", "-patience", "0", flag, path, problem}, strings.NewReader(""), &out, io.Discard)

			require.ErrorContains(t, err, flag+": ", path)
			require.Empty(t, out.String(), "%s %s: no schedule", flag, path)
			require.Less(t, time.Since(start), 30*time.Second, "%s %s: before the search", flag, path)
		}
	}
}
