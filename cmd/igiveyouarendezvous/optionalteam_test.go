package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// An optional meeting with a team that did not take place is said apart:
// Zoé is served by Solo without the team, whose lead is away, and that is
// neither a meeting to plan later nor members missing from a meeting held.
// Yves, who only meets the team, needs nothing: he is not among the
// candidates to serve, and his team is left to plan later.
func TestRunTellsTheOptionalTeamsNotHeld(t *testing.T) {
	t.Parallel()

	const problem = `day: 09:00-11:00
duration: 1h
objectives: [complete-candidates, meetings, team-members]
teams:
  Hiring: {members: [Lead, Ana], required: [Lead]}
recruiters:
  Lead: {availability: none}
  Ana:
  Solo:
candidates:
  Zoé: {meet: {Solo: {}, Hiring: {optional: true}}}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"}, strings.NewReader(problem), &out, &out))

	text := out.String()
	require.Contains(t, text, "complete-candidates   1/1")
	require.Contains(t, text, "\nAll the meetings that were needed are planned.\nOptional meetings with a team, not held: Zoé (Lead, Ana)\n")
	require.NotContains(t, text, "Team members who are not there")

	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"},
		strings.NewReader(problem+"  Yves: {meet: {Hiring: {optional: true}}}\n"), &out, &out))

	text = out.String()
	require.Contains(t, text, "complete-candidates   1/1", "Yves needs nothing: he is not counted")
	require.Contains(t, text, "\nTo plan later: Yves (Lead, Ana)\nOptional meetings with a team, not held: Zoé (Lead, Ana)\n")

	// Held without Ana, who is away, the team is a meeting that took
	// place: she is a member who is not there, as for any team.
	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms"},
		strings.NewReader(strings.Replace(strings.Replace(problem, "Lead: {availability: none}", "Lead:", 1), "  Ana:\n", "  Ana: {availability: none}\n", 1)), &out, &out))

	text = out.String()
	require.Contains(t, text, "\nAll meetings are planned.\nTeam members who are not there: Zoé (Ana)\n")
	require.NotContains(t, text, "Optional meetings with a team")
}
