package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Half an hour lost between two interviews that cannot move: told as a
// time, on the screen and to a program.
func TestTheTimeLostIsToldAsATime(t *testing.T) {
	t.Parallel()

	const day = `duration: 30m
objectives: [meetings, recruiter-crumbs]
recruiters: {Ada: }
candidates:
  Alix: {meet: [Ada], availability: 09:00-09:30}
  Bo: {meet: [Ada], availability: 10:00-10:30}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "200"}, strings.NewReader(day), &out, &out))
	require.Regexp(t, `recruiter-crumbs +30 min`, out.String())
	require.Equal(t, "minutes", scoreUnit(planning.MinRecruiterCrumbs))
}
