package main

import (
	"bytes"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// -moves prints, on the standard error output, once the search is over, a
// line for each kind of move tried, under a header; without it, nothing.
func TestTheMovesFlagPrintsEachKindTried(t *testing.T) {
	t.Parallel()

	problem := file(t, t.TempDir(), "problem.yaml", fiveCandidates)

	var out, errs bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-patience", "0", "-workers", "1", "-moves", problem}, nil, &out, &errs))

	require.NotContains(t, out.String(), "tried", "not with the schedule")

	lines := strings.Split(strings.TrimSpace(errs.String()), "\n")
	header := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "move ") })
	require.GreaterOrEqual(t, header, 0, errs.String())
	require.Regexp(t, `^move +tried +made +kept +better +best$`, lines[header])

	row := regexp.MustCompile(`^([a-z]+) +(\d+) +(\d+) +(\d+) +(\d+) +(\d+)$`)
	kinds := []string{}

	for _, l := range lines[header+1:] {
		m := row.FindStringSubmatch(l)
		if m == nil {
			break
		}

		kinds = append(kinds, m[1])
		require.NotEqual(t, "0", m[2], "a kind printed was tried: %s", l)
	}

	require.Contains(t, kinds, "ruin")

	errs.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-patience", "0", "-workers", "1", problem}, nil, &out, &errs))
	require.NotContains(t, errs.String(), "tried")
}

// printMoves leaves out the kinds never tried, and keeps the order it is
// given.
func TestPrintMovesLeavesOutTheKindsNeverTried(t *testing.T) {
	t.Parallel()

	var w bytes.Buffer
	printMoves(&w, []planning.MoveCount{
		{Move: "exact"},
		{Move: "wave", Tried: 12, Made: 10, Kept: 9, Better: 3, Best: 1},
		{Move: "ruin", Tried: 7, Made: 7, Kept: 2},
	})

	require.Equal(t, ""+
		"move            tried       made       kept     better       best\n"+
		"wave               12         10          9          3          1\n"+
		"ruin                7          7          2          0          0\n", w.String())
}
