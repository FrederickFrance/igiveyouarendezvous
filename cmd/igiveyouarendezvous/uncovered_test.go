package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The appointments that depend on one person, by name; and nothing when the
// objective is not there.
func TestTheInterviewsNobodyCouldTake(t *testing.T) {
	t.Parallel()

	const day = `day: 09:00-11:00
duration: 1h
objectives: [meetings, uncovered]
recruiters:
  Ada: {stand-ins: [Bob]}
  Bob: {stand-ins: [Ada], availability: 09:00-10:00}
  Cid:
candidates:
  Ann: {meet: [Ada]}
  Max: {meet: [Bob]}
  Zoe: {meet: [Cid]}
`

	plan := func(text string, flags ...string) string {
		var out bytes.Buffer
		if err := run(t.Context(), append(flags, "-iterations", "300", "-workers", "1"), strings.NewReader(text), &out, &out); err != nil {
			require.ErrorContains(t, err, "things to look into") // -check, of a doubt
		}

		return out.String()
	}

	out := plan(day)
	require.Regexp(t, `uncovered +1/2 `, out)
	require.Contains(t, out, "\nNobody could stand in, should they not come:\n  Ada: 10:00-11:00 with Ann\n")
	require.Contains(t, out, "\nNobody is written to stand in for them (stand-ins), and their interviews are not counted: Cid\n")

	require.NotContains(t, plan(strings.Replace(day, ", uncovered", "", 1)), "stand in")
	require.NotContains(t, plan(day, "-check"), "counts nothing")
	require.Contains(t, plan(strings.NewReplacer("stand-ins: [Bob]", "", "stand-ins: [Ada], ", "").Replace(day), "-check"), "it counts nothing")
}
