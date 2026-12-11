package config

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A hiring team of three, the lead required; one candidate meets it, then
// Léon alone.
const hiring = `day: 09:00-12:00
duration: 30m
teams:
  Hiring: {members: [Inès, Jules, Kenza], required: [Inès]}
recruiters: {Inès: , Jules: , Kenza: , Léon: }
candidates:
  Agathe: {meet: {Hiring: 1, Léon: 2}}
`

// A team in meet becomes one request per member, in one meeting of their
// own, the lead needed and the others optional; the meetings given with
// meetings come after it.
func TestATeamIsOneMeetingOfItsMembers(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(hiring))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, [][]int{{0, 1, 2}}, p.Teams)
	require.Equal(t, []planning.Request{
		{Candidate: 0, Recruiter: 0, Rank: 1, Meeting: 1, Team: 1},
		{Candidate: 0, Recruiter: 1, Rank: 1, Meeting: 1, Team: 1, Optional: true},
		{Candidate: 0, Recruiter: 2, Rank: 1, Meeting: 1, Team: 1, Optional: true},
		{Candidate: 0, Recruiter: 3, Rank: 2},
	}, p.Requests)

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 2)

	// required: [] lets any one member meet the candidate; left out, all of
	// them are needed.
	f, err = Parse([]byte(replace(hiring, "required: [Inès]", "required: []")))
	require.NoError(t, err)

	p, _, err = f.Problem("", "")
	require.NoError(t, err)

	for _, r := range p.Requests[:3] {
		require.True(t, r.Optional)
	}

	f, err = Parse([]byte(replace(hiring, ", required: [Inès]", "")))
	require.NoError(t, err)

	p, _, err = f.Problem("", "")
	require.NoError(t, err)

	for _, r := range p.Requests[:3] {
		require.False(t, r.Optional)
	}

	// A meeting of the meetings key comes after the team, numbered after it.
	f, err = Parse([]byte(replace(hiring, "Agathe: {meet: {Hiring: 1, Léon: 2}}",
		"Agathe: {meet: [Hiring], meetings: [{with: [Jules, Léon]}]}")))
	require.NoError(t, err)

	p, _, err = f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, 2, p.Requests[3].Meeting)
	require.Equal(t, 2, p.Requests[4].Meeting)
}

// optional: true on a team makes the meeting with it optional as a whole:
// every request of it says so, the members keeping what the team needs of
// them; Agathe, served by Léon, is then served when Inès, whom the team
// cannot do without, is away.
func TestATeamMayBeOptionalAsAWhole(t *testing.T) {
	t.Parallel()

	text := replace(hiring, "Agathe: {meet: {Hiring: 1, Léon: 2}}", "Agathe: {meet: {Hiring: {rank: 1, optional: true}, Léon: 2}}")
	text = replace(text, "Inès: ,", "Inès: {availability: none},")

	f, err := Parse([]byte(text))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []planning.Request{
		{Candidate: 0, Recruiter: 0, Rank: 1, Meeting: 1, Team: 1, OptionalMeeting: true},
		{Candidate: 0, Recruiter: 1, Rank: 1, Meeting: 1, Team: 1, Optional: true, OptionalMeeting: true},
		{Candidate: 0, Recruiter: 2, Rank: 1, Meeting: 1, Team: 1, Optional: true, OptionalMeeting: true},
		{Candidate: 0, Recruiter: 3, Rank: 2},
	}, p.Requests)

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 1, "Léon alone: the team without Inès is not met")
	require.Equal(t, []int{3}, s.Interviews[0].Recruiters)
}

// replace replaces old, which must be there, by with in text.
func replace(text, old, with string) string {
	if !strings.Contains(text, old) {
		panic("nothing to replace: " + old)
	}

	return strings.Replace(text, old, with, 1)
}

func TestTeamErrors(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, teams, meet, want string }{
		{"a recruiter's name", "  Inès: {members: [Jules]}", "[Inès]", "also a recruiter"},
		{"a panel's name", "  Jury: {members: [Jules]}", "[Jury]", "also a panel"},
		{"no members", "  T: {members: []}", "[T]", "T has no members"},
		{"unknown member", "  T: {members: [Zoé]}", "[T]", `T: "Zoé" is not a recruiter`},
		{"a member twice", "  T: {members: [Jules, Jules]}", "[T]", "Jules is given twice"},
		{"required, not a member", "  T: {members: [Jules], required: [Inès]}", "[T]", `"Inès" is required and not a member`},
		{"required twice", "  T: {members: [Jules], required: [Jules, Jules]}", "[T]", "Jules is required twice"},
		{"an unknown key", "  T: {members: [Jules], room: A}", "[T]", "room"},
		{"a choice", "  T: {members: [Jules]}", "{T: {choice: x}, Inès: {choice: x}}", "a team is not one of a choice"},
		{"a place", "  T: {members: [Jules]}", "{T: {place: Lyon}}", "a team has no place of its own"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			text := "panels:\n  Jury: {members: [Inès, Jules]}\nteams:\n" + tc.teams +
				"\nrecruiters: {Inès: , Jules: }\ncandidates:\n  S: {meet: " + tc.meet + "}\n"

			f, err := Parse([]byte(text))
			if err == nil {
				_, _, err = f.Problem("", "")
			}

			require.ErrorContains(t, err, tc.want)
		})
	}
}
