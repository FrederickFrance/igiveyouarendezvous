package config

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// forum is a problem file of four companies, with candidates who choose
// among them; candidates is the text of the candidates key.
func forum(t *testing.T, candidates string) (*planning.Problem, planning.Options, error) {
	t.Helper()

	f, err := Parse([]byte("day: 09:00-12:00\nduration: 1h\nrecruiters: {Acme: , Bolt: , Coil: , Dyna: }\ncandidates:\n" + candidates))
	if err != nil {
		return nil, planning.Options{}, err
	}

	return f.Problem("", "")
}

func TestChooseMakesAChoiceForEachInterview(t *testing.T) {
	t.Parallel()

	p, _, err := forum(t, `  Ada:
    meet: [Dyna, [Acme, Bolt]]
    choose: {count: 2, among: {Acme: 3, Bolt: 1, Coil: 2}}
`)
	require.EqualError(t, err, "line 7: candidate Ada: Acme is in meet and in choose: one to meet in any case, or one to choose")
	require.Nil(t, p)

	p, o, err := forum(t, `  Ada:
    meet: [Dyna]
    choose: {count: 2, among: {Acme: 3, Bolt: 1, Coil: 2}}
  Ben:
    choose:
      - {among: [Acme, Bolt]}
      - {count: 2, among: [Bolt, Coil, Dyna]}
`)
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	type req struct{ candidate, recruiter, choice, score int }

	var got []req
	for _, r := range p.Requests {
		got = append(got, req{r.Candidate, r.Recruiter, r.Choice, r.Score})
	}

	require.Equal(t, []req{
		{0, 3, 0, 0},
		{0, 0, 1, 3}, {0, 1, 1, 1}, {0, 2, 1, 2},
		{0, 0, 2, 3}, {0, 1, 2, 1}, {0, 2, 2, 2},
		{1, 0, 1, 0}, {1, 1, 1, 0},
		{1, 1, 2, 0}, {1, 2, 2, 0}, {1, 3, 2, 0},
		{1, 1, 3, 0}, {1, 2, 3, 0}, {1, 3, 3, 0},
	}, got)
}

func TestTheMistakesOfChoose(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"{count: 0, among: [Acme]}":          "line 7: choose: count is how many to choose, 1 or more",
		"{count: 2, among: [Acme]}":          "line 7: candidate Ada: choose 2 among 1",
		"{among: [Acme, Acme]}":              "line 7: candidate Ada: Acme is given twice in one choose",
		"{among: [Acme, Zed]}":               "line 7: candidate Ada: \"Zed\" is not a recruiter of the file: choose is among recruiters",
		"{among: {Acme: 0}}":                 "line 7: choose: Acme: a score is a whole number, from 1, the best, to 99",
		"{among: {Acme: 100}}":               "line 7: choose: Acme: a score is a whole number, from 1, the best, to 99",
		"{among: []}":                        "line 7: choose: among names nobody",
		"{count: 2}":                         "line 7: choose: among is missing, the recruiters to choose from",
		"{count: 1, among: [Acme], rank: 1}": "line 7: choose: unknown key \"rank\" (known: among, count)",
		"[Acme, Bolt]":                       "line 7: choose is expected as {count: 3, among: [recruiter 1, recruiter 2, ...]}",
	} {
		_, _, err := forum(t, "  Ada:\n    meet: [Dyna]\n    choose: "+text+"\n")
		require.ErrorContains(t, err, want, text)
	}

	_, _, err := forum(t, "  Ada:\n    together: true\n    meet: [Dyna]\n    choose: {among: [Acme]}\n")
	require.ErrorContains(t, err, "together makes one meeting of meet: no interviews to choose besides")
}

// A candidate who only chooses needs no meet.
func TestACandidateWhoOnlyChooses(t *testing.T) {
	t.Parallel()

	p, o, err := forum(t, "  Ada:\n    choose: {count: 2, among: [Acme, Bolt, Coil]}\n")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Len(t, p.Requests, 6)
}

// The plan of interviews chosen reads back to as many choices, whatever
// their order of time, and a plan that meets a company twice does not.
func TestTheChoicesReadBack(t *testing.T) {
	t.Parallel()

	p, o, err := forum(t, "  Ada:\n    choose: {count: 3, among: {Acme: 1, Bolt: 2, Coil: 3, Dyna: 4}}\n")
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`candidates:
  Ada:
    fixed: false
    interviews:
      - {time: 11:00-12:00, recruiters: [Acme]}
      - {time: 09:00-10:00, recruiters: [Coil]}
      - {time: 10:00-11:00, recruiters: [Dyna]}
`), p, false)
	require.NoError(t, err)

	kept, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Empty(t, kept.Dropped)
	require.NoError(t, planning.Check(p, o, kept.Schedule))

	choices := map[int]bool{}
	for _, iv := range plan.Schedule.Interviews {
		choices[p.Requests[iv.Requests[0]].Choice] = true
	}

	require.Len(t, choices, 3)

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, plan.Schedule, "", "", YAML))
	require.NotContains(t, buf.String(), "score", "the scores stay with the problem")

	twice, err := ReadPlan([]byte(`candidates:
  Ada:
    fixed: false
    interviews:
      - {time: 09:00-10:00, recruiters: [Acme]}
      - {time: 10:00-11:00, recruiters: [Acme]}
      - {time: 11:00-12:00, recruiters: [Bolt]}
`), p, false)
	require.NoError(t, err)

	// Two interviews with Acme for three choices: two of them may not be
	// held by the second one, though it would make the most choices held.
	short, err := ReadPlan([]byte(`candidates:
  Ada:
    fixed: false
    interviews:
      - {time: 09:00-10:00, recruiters: [Acme]}
      - {time: 10:00-11:00, recruiters: [Acme]}
`), p, false)
	require.NoError(t, err)

	for _, iv := range append(short.Schedule.Interviews, twice.Schedule.Interviews...) {
		require.Len(t, iv.Requests, 1, "an interview with one company holds one choice")
	}

	cleaned, err := planning.Clean(p, o, twice.Schedule)
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 3, "Acme twice is not kept, nor the rest of the plan")
	require.Contains(t, cleaned.Dropped[0].Reason, "Ada meets Acme for two choices")
}

// The recruiters to choose among count for the days left: as many as the
// candidate chooses are enough on a date, and limit nobody when they are
// there every day.
func TestTheDaysLeftOfACandidateWhoChooses(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
recruiters:
  R1:
  R2:
    availability:
      2026-11-03: 09:00-12:00
      2026-11-04: none
      2026-11-05: 09:00-12:00
  R3:
    availability:
      2026-11-03: none
      2026-11-04: none
      2026-11-05: 09:00-12:00
candidates:
  B: {choose: {among: [R2, R3]}}            # R2 or R3: the 3rd and the 5th
  C: {choose: {count: 2, among: [R2, R1]}}  # both: the days of R2
  D: {choose: {count: 1, among: [R2, R1]}}  # R1 is there every day
  E: {choose: {count: 2, among: [R2, R3, R1]}} # R1 and one of the others: the 3rd and the 5th
`))
	require.NoError(t, err)

	p, _, err := f.Problem("2026-11-03", "")
	require.NoError(t, err)
	require.Equal(t, 2, p.Candidates[0].DaysLeft)
	require.Equal(t, 2, p.Candidates[1].DaysLeft)
	require.Equal(t, 0, p.Candidates[2].DaysLeft)
	require.Equal(t, 2, p.Candidates[3].DaysLeft)
}

// The meetings a recruiter wants, at least and at most, are read from the
// file.
func TestTheMeetingsOfARecruiterAreRead(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("recruiters:\n  Acme: {min-meetings: 3, max-meetings: 6}\n  Bolt:\ncandidates:\n  Ada: {choose: {among: [Acme, Bolt]}}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, [2]int{3, 6}, [2]int{p.Recruiters[0].MinMeetings, p.Recruiters[0].MaxMeetings})
	require.Equal(t, [2]int{0, 0}, [2]int{p.Recruiters[1].MinMeetings, p.Recruiters[1].MaxMeetings})
}

// A member of a jury of meet is met in any case: not one to choose.
func TestAMemberOfAJuryOfMeetIsNotOneToChoose(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("panels:\n  Jury: {members: [Acme, Bolt]}\nrecruiters: {Acme: , Bolt: , Coil: }\n" +
		"candidates:\n  Ada:\n    meet: [Jury]\n    choose: {among: [Bolt, Coil]}\n"))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.EqualError(t, err, "line 7: candidate Ada: Bolt is in meet and in choose: one to meet in any case, or one to choose")
}
