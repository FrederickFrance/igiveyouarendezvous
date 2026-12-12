package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Acme sends Alice and Bruno to see Rose, Sam and Tom; Bruno also sees
// Victor, and Carla sees Rose. The organisation counts as one candidate,
// its meetings once, and what is left of them is said under its name.
func TestRunCountsAnOrganisationAsOneCandidate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	file := filepath.Join(dir, "acme.yaml")
	problem := `day: 09:00-10:00
duration: 30m
organisations:
  Acme: {members: [Alice, Bruno], meet: [Rose, Sam, Tom]}
recruiters: {Rose: , Sam: , Tom: , Victor: }
candidates:
  Alice:
  Bruno: {meet: [Victor]}
  Carla: {meet: [Rose]}
`
	require.NoError(t, os.WriteFile(file, []byte(problem), 0o600))

	run1 := func(text string, args ...string) string {
		require.NoError(t, os.WriteFile(file, []byte(text), 0o600))

		var out bytes.Buffer

		require.NoError(t, run(t.Context(), append([]string{"-iterations", "500", "-workers", "1", "-objectives", "complete-candidates,meetings"}, append(args, file)...), nil, &out, &out))

		return strings.Join(strings.Fields(out.String()), " ")
	}

	text := run1(problem)
	require.Contains(t, text, "1. complete-candidates 3/3 proven optimal", "Acme, Bruno and Carla")
	require.Contains(t, text, "2. meetings 5/5 proven optimal", "Rose, Sam and Tom once, Victor, Rose for Carla")
	require.Contains(t, text, "All meetings are planned.")

	// Without a priority of its own, the organisation counts at 1, with
	// everybody else here.
	text = run1(problem, "-objectives", "priorities,meetings")
	require.Contains(t, text, "1. priority 1 3/3")

	text = run1(strings.Replace(problem, "Tom: ,", "Tom: {availability: 11:00-12:00},", 1))
	require.Contains(t, text, "1. complete-candidates 2/3", "Acme without Tom")
	require.Contains(t, text, "To plan later: Acme (Tom)")

	require.NoError(t, os.WriteFile(file, []byte(problem), 0o600))

	var out bytes.Buffer

	require.NoError(t, run(t.Context(), []string{"-check", file}, nil, &out, &out))
	require.Contains(t, out.String(), "3 candidates, 4 recruiters, 5 meetings")
}
