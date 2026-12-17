package config

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

func at(hours, minutes int) time.Duration {
	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
}

// smallSchedule is a schedule of the small problem: A fixed, B not.
func smallSchedule() *planning.Schedule {
	return &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: at(10, 0), End: at(10, 30), Fixed: true},
			{Candidate: 1, Recruiters: []int{1, 2}, Requests: []int{3, 4}, Start: at(10, 0), End: at(11, 0)},
			{Candidate: 0, Recruiters: []int{1, 2}, Requests: []int{1, 2}, Start: at(11, 0), End: at(12, 0), Fixed: true},
		},
		Unscheduled: []int{5},
		Scores: []planning.Score{
			{Objective: planning.MaxPriorities, Priority: 2, Value: 1},
			{Objective: planning.MaxMeetings, Value: 5, Proven: true},
		},
	}
}

func TestWritePlan(t *testing.T) {
	t.Parallel()

	_, p, _ := smallProblem(t, "2026-11-03")

	var b bytes.Buffer
	require.NoError(t, WritePlan(&b, p, smallSchedule(), "2026-11-03", "2026-11-03", YAML))
	require.Equal(t, `from: 2026-11-03
to: 2026-11-03
candidates:
  A:
    fixed: true
    interviews:
      - date: 2026-11-03
        time: 10:00-10:30
        recruiters: [R1]
      - date: 2026-11-03
        time: 11:00-12:00
        recruiters: [R2, R3]
  B:
    fixed: false
    interviews:
      - date: 2026-11-03
        time: 10:00-11:00
        recruiters: [R2, R3]
scores:
  - {objective: priorities, priority: 2, value: 1, proven: false}
  - {objective: meetings, value: 5, proven: true}
`, b.String())

	// Without a period, the plan has no date.
	// The layout counts, not only the content: line by line.
	b.Reset()
	require.NoError(t, WritePlan(&b, p, smallSchedule(), "", "", JSON))
	require.Equal(t, strings.Split(`{
  "candidates": {
    "A": {
      "fixed": true,
      "interviews": [
        {"time": "10:00-10:30", "recruiters": ["R1"]},
        {"time": "11:00-12:00", "recruiters": ["R2", "R3"]}
      ]
    },
    "B": {
      "fixed": false,
      "interviews": [
        {"time": "10:00-11:00", "recruiters": ["R2", "R3"]}
      ]
    }
  },
  "scores": [
    {"objective": "priorities", "priority": 2, "value": 1, "proven": false},
    {"objective": "meetings", "value": 5, "proven": true}
  ]
}
`, "\n"), strings.Split(b.String(), "\n"))

	b.Reset()
	require.NoError(t, WritePlan(&b, p, &planning.Schedule{}, "", "", YAML))
	require.Equal(t, "candidates: {}\n", b.String())
}

func TestReadPlanReadsWhatWritePlanWrites(t *testing.T) {
	t.Parallel()

	_, p, _ := smallProblem(t, "2026-11-03")
	want := smallSchedule().Interviews

	for _, fm := range []Format{YAML, JSON} {
		var b bytes.Buffer
		require.NoError(t, WritePlan(&b, p, smallSchedule(), "2026-11-03", "2026-11-03", fm))

		plan, err := ReadPlan(b.Bytes(), p, false)
		require.NoError(t, err)
		require.Equal(t, "2026-11-03", plan.From)
		require.Empty(t, plan.Rejected)
		require.Empty(t, plan.Dropped)
		require.ElementsMatch(t, want, plan.Schedule.Interviews)

		plan, err = ReadPlan(b.Bytes(), p, true)
		require.NoError(t, err)

		for _, iv := range plan.Schedule.Interviews {
			require.True(t, iv.Fixed, "fix-all")
		}
	}
}

// Identical meetings are told apart in a plan file by their order: each
// interview takes the first meeting with its recruiters not taken yet.
func TestReadPlanOfMeetings(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("day: 08:00-12:00\nrecruiters: {Host: , Camera: , Guest: }\ncandidates:\n  Episode:\n" +
		"    meet: [Guest]\n    meetings:\n      - {with: [Host, Camera], duration: 1h, times: 2}\n      - {with: [Host, Guest], duration: 30m}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.Empty(t, s.Unscheduled)

	var b bytes.Buffer
	require.NoError(t, WritePlan(&b, p, s, "", "", YAML))

	plan, err := ReadPlan(b.Bytes(), p, true)
	require.NoError(t, err)
	require.Empty(t, plan.Rejected)

	var held []int
	for _, iv := range plan.Schedule.Interviews {
		held = append(held, iv.Requests...)
	}

	require.ElementsMatch(t, []int{0, 1, 2, 3, 4, 5, 6}, held, "every request once")

	again, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 10, Start: plan.Schedule})
	require.NoError(t, err)
	require.Empty(t, again.Unscheduled, "the fixed plan is kept")
}

func TestReadPlanOfAPeriod(t *testing.T) {
	t.Parallel()

	_, p, _ := smallProblem(t, "2026-11-03")
	s := smallSchedule()
	s.Interviews[1].Start += 2 * planning.DayLength // B on Thursday 5th
	s.Interviews[1].End += 2 * planning.DayLength

	var b bytes.Buffer
	require.NoError(t, WritePlan(&b, p, s, "2026-11-03", "2026-11-06", YAML))
	require.Contains(t, b.String(), "from: 2026-11-03\nto: 2026-11-06\n")
	require.Contains(t, b.String(), "  B:\n    fixed: false\n    interviews:\n      - date: 2026-11-05\n        time: 10:00-11:00\n")

	plan, err := ReadPlan(b.Bytes(), p, false)
	require.NoError(t, err)
	require.Equal(t, "2026-11-03", plan.From)
	require.Equal(t, "2026-11-06", plan.To)
	require.ElementsMatch(t, s.Interviews, plan.Schedule.Interviews)
}

func TestReadPlanAndTheNamesThatChanged(t *testing.T) {
	t.Parallel()

	_, p, _ := smallProblem(t, "2026-11-03")

	plan, err := ReadPlan([]byte(`
candidates:
  Z:                         # gone, fixed
    fixed: true
    interviews: [{time: 9h-10h, recruiters: [R1]}]
  Y:                         # gone, not fixed
    fixed: false
    interviews: [{time: 9h-10h, recruiters: [R1]}]
  A:                         # a recruiter gone, fixed
    fixed: true
    interviews:
      - {time: 10h-10h30, recruiters: [R1]}
      - {time: 11h-12h, recruiters: [R2, Q]}
  B:                         # a recruiter gone, not fixed
    fixed: false
    interviews:
      - {time: 10h-11h, recruiters: [Q]}
  C:                         # meets R1, who they no longer need: Clean tells
    fixed: true
    interviews: [{time: 9h-10h, recruiters: [R1, R3]}]
`), p, false)
	require.NoError(t, err)

	require.Equal(t, []Rejected{
		{Candidate: -1, Name: "Z", Reason: "not in the problem file any more"},
		{Candidate: 0, Name: "A", Reason: "Q is not a recruiter of the problem file any more"},
	}, plan.Rejected)
	require.Equal(t, []string{"Y is not in the problem file any more", "B: Q is not a recruiter of the problem file any more"}, plan.Dropped)
	require.Equal(t, []planning.Interview{
		{Candidate: 2, Recruiters: []int{0, 2}, Requests: []int{5}, Start: at(9, 0), End: at(10, 0), Fixed: true},
	}, plan.Schedule.Interviews)
}

func TestReadPlanErrors(t *testing.T) {
	t.Parallel()

	_, p, _ := smallProblem(t, "2026-11-03")

	for text, msg := range map[string]string{
		"candidates:\n  A:\n    interviews: []":                                                                           `line 2: A: "fixed" is missing`,
		"candidates:\n  A:\n    fixed: true\n    interview: []":                                                           `line 4: unknown key "interview" in candidates > A`,
		"candidates:\n  A:\n    fixed: true\n    interviews:\n      - {time: 9h-8h, recruiters: [R1]}":                    "A: line 5: invalid time span",
		"candidates:\n  A:\n    fixed: true\n    interviews:\n      - {time: 9h-10h}":                                     "A: line 5: an interview without recruiters",
		"candidates:\n  A:\n    fixed: true\n    interviews:\n      - {time: 9h-10h, recruiters: [R1, ' R1']}":            "A: line 5: R1 is given twice",
		"candidates:\n  A:\n    fixed: maybe":                                                                             "A: line 3",
		"from: 3/11\ncandidates: {}":                                                                                      "invalid date",
		"from: 2026-11-04\nto: 2026-11-03\ncandidates: {}":                                                                "the period ends (2026-11-03) before it starts (2026-11-04)",
		"to: 2026-11-03\ncandidates: {}":                                                                                  "the end of the period is given, not its start",
		"from: 2026-11-03\ncandidates:\n  A:\n    fixed: true\n    interviews:\n      - {time: 9h-10h, recruiters: [R1]}": `A: line 6: the "date" of the interview is missing`,
		"candidates:\n  A:\n    fixed: true\n    interviews:\n      - {date: 2026-11-03, time: 9h-10h, recruiters: [R1]}": "A: line 5: an interview with a date in a plan without from and to",
		"from: 2026-11-03\nto: 2026-11-04\ncandidates:\n  A:\n    fixed: true\n    interviews:\n      - {date: 2026-11-05, time: 9h-10h, recruiters: [R1]}": "A: line 7: 2026-11-05 is out of the period of the plan, from 2026-11-03 to 2026-11-04",
		"candidates: {A: {fixed: true}, ' A ': {fixed: true}}": `"A" is already given`,
		"{\"candidates\": {}, \"extra\": 1}":                   `unknown key "extra"`,
		"{\"candidates\": ":                                    "line 1",
		"candidates: [A]":                                      "names are expected",
	} {
		_, err := ReadPlan([]byte(text), p, false)
		require.ErrorContains(t, err, msg, text)
	}
}

// Two meetings of Host and Camera, the second at rank 2, after the
// interview with Guest at rank 1, the first at any time: held at nine, the
// one of any time, and at eleven the one of rank 2. The plan writes the rank
// of a meeting that has one, and the plan read back holds each meeting where
// it was: matched in the order of the file, rank 2 would come at nine,
// before rank 1, and the plan be refused.
func TestThePlanTellsTwoMeetingsOfTheSamePeopleApartByRank(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
recruiters: {Host: , Camera: , Guest: }
candidates:
  Episode:
    meet: {Guest: 1}
    meetings:
      - {with: [Host, Camera], duration: 1h}
      - {with: [Host, Camera], duration: 1h, rank: 2}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	byRank := func(rank int) []int {
		var out []int

		for r, req := range p.Requests {
			if req.Meeting > 0 && req.Rank == rank {
				out = append(out, r)
			}
		}

		return out
	}

	guest := slices.IndexFunc(p.Requests, func(r planning.Request) bool { return r.Meeting == 0 })
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: byRank(0), Start: at(9, 0), End: at(10, 0)},
		{Candidate: 0, Recruiters: []int{2}, Requests: []int{guest}, Start: at(10, 0), End: at(11, 0)},
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: byRank(2), Start: at(11, 0), End: at(12, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, s, "", "", YAML))
	require.Equal(t, 1, strings.Count(buf.String(), "rank: 2"), buf.String())

	plan, err := ReadPlan(buf.Bytes(), p, true)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 3)
	require.Equal(t, byRank(0), plan.Schedule.Interviews[0].Requests)
	require.Equal(t, byRank(2), plan.Schedule.Interviews[2].Requests)
	require.NoError(t, planning.Check(p, o, plan.Schedule))
}

// The scores a plan records say which level each is of: the priority, the
// days left, and, for the shares and the load, the share and the rank, or
// the lines of fair-share and of recruiter-load read as the same objective
// over and over.
func TestThePlanSaysWhichLevelEachScoreIsOf(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Ana"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	s := &planning.Schedule{Scores: []planning.Score{
		{Objective: planning.MaxFairShare, Held: 1, Asked: 2, Value: 3},
		{Objective: planning.MaxRecruiterFairShare, Held: 2, Asked: 3, Value: 1},
		{Objective: planning.MinRecruiterLoad, Rank: 1, Value: 90},
		{Objective: planning.MinRecruiterLoad, Rank: 2, Value: 60},
	}}

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, s, "", "", YAML))

	for _, line := range []string{"share: 1/2", "share: 2/3", "rank: 1", "rank: 2"} {
		require.Contains(t, buf.String(), line)
	}

	_, err := ReadPlan(buf.Bytes(), p, false)
	require.NoError(t, err, "the scores are for information, and read back all the same")
}

// A rank written in a plan is 1 or more: 0 is none written.
func TestARankOfAPlanIsOneOrMore(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "R"}},
		Candidates: []planning.Candidate{{Name: "A"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}

	_, err := ReadPlan([]byte("candidates:\n  A:\n    fixed: true\n    interviews:\n      - {time: 09:00-10:00, recruiters: [R], rank: -1}\n"), p, false)
	require.EqualError(t, err, "A: line 5: the rank of an interview is 1 or more")
}

// Two meetings of Host and Camera, of an hour and of half an hour, held the
// short one first: each interview read back holds the meeting of its
// length, which the order of the file would have the other way round.
func TestThePlanTellsTwoMeetingsOfTheSamePeopleApartByLength(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
recruiters: {Host: , Camera: }
candidates:
  Episode:
    meetings:
      - {with: [Host, Camera], duration: 1h}
      - {with: [Host, Camera], duration: 30m}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	of := func(length time.Duration) []int {
		var out []int

		for r, req := range p.Requests {
			if req.Duration == length {
				out = append(out, r)
			}
		}

		return out
	}

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: of(30 * time.Minute), Start: at(9, 0), End: at(9, 30)},
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: of(time.Hour), Start: at(9, 30), End: at(10, 30)},
	}}
	require.NoError(t, planning.Check(p, o, s))

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, s, "", "", YAML))

	plan, err := ReadPlan(buf.Bytes(), p, true)
	require.NoError(t, err)
	require.Equal(t, of(30*time.Minute), plan.Schedule.Interviews[0].Requests)
	require.Equal(t, of(time.Hour), plan.Schedule.Interviews[1].Requests)
	require.NoError(t, planning.Check(p, o, plan.Schedule))
}

// A plan of 0.49 writes no rank. Ana meets Ada and Bruno twice, the first
// time at rank 1, before Cleo at rank 2: the meeting of nine is read as that
// of rank 1, and the plan holds whole, as the rank once told nothing apart.
func TestAPlanWithoutRanksReadsBack(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-10
day: 09:00-13:00
duration: 1h
recruiters: {Ada: , Bruno: , Cleo: }
candidates:
  Ana:
    meet: {Cleo: 2}
    meetings:
      - {with: [Ada, Bruno], rank: 1}
      - {with: [Ada, Bruno]}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`from: 2026-12-10
to: 2026-12-10
candidates:
  Ana:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 09:00-10:00, recruiters: [Ada, Bruno]}
      - {date: 2026-12-10, time: 10:00-11:00, recruiters: [Cleo]}
      - {date: 2026-12-10, time: 11:00-12:00, recruiters: [Ada, Bruno]}
`), p, true)
	require.NoError(t, err)

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Len(t, cleaned.Schedule.Interviews, 3)
	require.NoError(t, planning.Check(p, o, cleaned.Schedule))
}

// Plans that the program writes, read back whole: the interviews of a
// candidate are matched together, not each in turn taking the best for it.
func TestTheInterviewsOfACandidateAreMatchedTogether(t *testing.T) {
	t.Parallel()

	const ab = "recruiters: [Ada, Bruno]"

	for _, c := range []struct{ name, problem, interviews string }{
		{"a jury that sits at nine, before a meeting of the same people", `
panels:
  J: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-10:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: [J], meetings: [{with: [Ada, Bruno]}]}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, ` + ab + `}
      - {date: 2026-12-10, time: 10:00-11:00, ` + ab + `}`},
		{"a jury that sits late, after a meeting of the same people", `
panels:
  J: {members: [Ada, Bruno], availability: {2026-12-10: 11:00-12:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: [J], meetings: [{with: [Ada, Bruno]}]}
`, `
      - {date: 2026-12-10, time: 11:00-12:00, ` + ab + `}
      - {date: 2026-12-10, time: 12:00-13:00, ` + ab + `}`},
		{"two juries of the same people, one sitting within the other", `
panels:
  J1: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-11:00}}
  J2: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-10:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: [J1, J2]}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, ` + ab + `}
      - {date: 2026-12-10, time: 10:00-11:00, ` + ab + `}`},
		{"an interview without a rank in a plan that gives ranks", `
recruiters:
  Ada: {availability: [09:00-10:00, 11:00-12:00]}
  Bruno:
  Cleo: {availability: 10:00-11:00}
candidates:
  Ana:
    meet: {Cleo: 1}
    meetings:
      - {with: [Ada, Bruno], rank: 2}
      - {with: [Ada, Bruno]}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, ` + ab + `}
      - {date: 2026-12-10, time: 10:00-11:00, recruiters: [Cleo], rank: 1}
      - {date: 2026-12-10, time: 11:00-12:00, ` + ab + `, rank: 2}`},
		{"a plan without ranks, the meeting of rank 2 first in the problem", `
recruiters: {Ada: , Bruno: }
candidates:
  Ana:
    meetings:
      - {with: [Ada, Bruno], rank: 2}
      - {with: [Ada, Bruno], rank: 1}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, ` + ab + `}
      - {date: 2026-12-10, time: 10:00-11:00, ` + ab + `}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			f, err := Parse([]byte("from: 2026-12-10\nday: 09:00-13:00\nduration: 1h\n" + c.problem))
			require.NoError(t, err)

			p, o, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err)

			plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:\n  Ana:\n    fixed: true\n    interviews:"+
				c.interviews+"\n"), p, true)
			require.NoError(t, err)

			cleaned, err := planning.Clean(p, o, plan.Schedule)
			require.NoError(t, err)
			require.Empty(t, cleaned.Rejected)
			require.Len(t, cleaned.Schedule.Interviews, strings.Count(c.interviews, "date:"))
			require.NoError(t, planning.Check(p, o, cleaned.Schedule))
		})
	}
}

// Two meetings of the same people, one of rank 1, either way round in time:
// the rank the plan writes tells which interview holds which, and an
// interview without one, in a plan that gives ranks, holds the meeting of
// no rank.
func TestTheRankOfThePlanTellsTheMeetingsApart(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-10
day: 09:00-13:00
duration: 1h
recruiters: {Ada: , Bruno: }
candidates:
  Ana:
    meetings:
      - {with: [Ada, Bruno], rank: 1}
      - {with: [Ada, Bruno]}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`from: 2026-12-10
to: 2026-12-10
candidates:
  Ana:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 09:00-10:00, recruiters: [Ada, Bruno]}
      - {date: 2026-12-10, time: 10:00-11:00, recruiters: [Ada, Bruno], rank: 1}
`), p, true)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 2)
	require.Zero(t, rankAmong(p, plan.Schedule.Interviews[0].Requests), "nine: the meeting of no rank")
	require.Equal(t, 1, rankAmong(p, plan.Schedule.Interviews[1].Requests), "ten: the meeting of rank 1")

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
}

// Which meeting an interview holds, when either would hold: a jury alone
// rather than the jury and the member met on their own, if they may; in a
// plan of 0.49, the first meeting of the problem, rank 1, at nine, as 0.49
// read it.
func TestAnInterviewHoldsWhatThePlanMeant(t *testing.T) {
	t.Parallel()

	read := func(problem, interviews string) (*planning.Problem, *Plan) {
		f, err := Parse([]byte("from: 2026-12-10\nday: 09:00-13:00\nduration: 1h\n" + problem))
		require.NoError(t, err)

		p, o, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err)

		plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:\n  Ana:\n    fixed: true\n    interviews:"+interviews+"\n"), p, true)
		require.NoError(t, err)

		cleaned, err := planning.Clean(p, o, plan.Schedule)
		require.NoError(t, err)
		require.Empty(t, cleaned.Rejected)

		return p, plan
	}

	p, plan := read(`
panels:
  J: {members: [Ada, Bruno]}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: {J: {}, Bruno: {optional: true}}}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, recruiters: [Ada, Bruno]}`)
	require.Len(t, plan.Schedule.Interviews[0].Requests, 1, "the jury alone")
	require.NotEmpty(t, p.Requests[plan.Schedule.Interviews[0].Requests[0]].With, "the jury")

	twice := `
recruiters: {Ada: , Bruno: , Cleo: }
candidates:
  Ana:
    meet: {Cleo: 2}
    meetings:
      - {with: [Ada, Bruno], rank: 1}
      - {with: [Ada, Bruno]}
`

	p, plan = read(twice, `
      - {date: 2026-12-10, time: 09:00-10:00, recruiters: [Ada, Bruno]}
      - {date: 2026-12-10, time: 10:00-11:00, recruiters: [Ada, Bruno]}
      - {date: 2026-12-10, time: 11:00-12:00, recruiters: [Cleo]}`)
	require.Equal(t, 1, rankAmong(p, plan.Schedule.Interviews[0].Requests), "0.49: nine holds the first meeting")
	require.Zero(t, rankAmong(p, plan.Schedule.Interviews[1].Requests))
}

// More of the plans the program writes, read back whole: a jury and its
// members met together (joint-groups); a jury sitting at half past nine
// among a dozen meetings alike; two juries of the same people in two rooms,
// the plan telling the room; a meeting with Host and one of two cameras.
func TestMorePlansReadBack(t *testing.T) {
	t.Parallel()

	var alike strings.Builder

	for k := range 12 {
		if k != 1 {
			fmt.Fprintf(&alike, "\n      - {date: 2026-12-10, time: %s, recruiters: [Ada, Bruno]}", clockOf(9*60+30*k))
		}
	}

	for _, c := range []struct{ name, problem, plan string }{
		{"a jury and its members met together", `day: 09:00-13:00
duration: 30m
joint-groups: [[Ada, Bruno]]
panels:
  J1: {members: [Ada, Bruno]}
  J2: {members: [Cleo, Dan]}
recruiters:
  Ada: {availability: 09:00-09:30}
  Bruno: {availability: 09:00-09:30}
  Cleo:
  Dan:
candidates:
  Ana: {meet: {Ada: {}, Bruno: {}, J1: {choice: j}, J2: {choice: j}}}
`, `
      - {date: 2026-12-10, time: 09:00-09:30, recruiters: [Ada, Bruno]}`},
		{"a jury among meetings alike", `day: 09:00-15:00
duration: 30m
panels:
  J: {members: [Ada, Bruno], availability: {2026-12-10: 09:30-10:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: [J], meetings: [{with: [Ada, Bruno], times: 11}]}
`, `
      - {date: 2026-12-10, time: 09:30-10:00, recruiters: [Ada, Bruno]}` + alike.String()},
		{"two juries of the same people in two rooms", `day: 09:00-13:00
duration: 30m
travel: {default: 30m}
panels:
  J1: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-10:00}, place: Room X}
  J2: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-12:00}, place: Room Y}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: {J1: {choice: j}, J2: {choice: j}}}
`, `
      - {date: 2026-12-10, time: 09:30-10:00, recruiters: [Ada, Bruno], place: Room Y}`},
		{"a meeting with Host and one of two cameras", `day: 09:00-13:00
duration: 1h
recruiters: {Host: , Cam1: , Cam2: }
candidates:
  Ana: {meetings: [{with: [Host, [Cam1, Cam2]]}]}
`, `
      - {date: 2026-12-10, time: 09:00-10:00, recruiters: [Host, Cam2]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			f, err := Parse([]byte("from: 2026-12-10\n" + c.problem))
			require.NoError(t, err)

			p, o, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err)

			plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:\n  Ana:\n    fixed: true\n    interviews:"+c.plan+"\n"), p, true)
			require.NoError(t, err)

			cleaned, err := planning.Clean(p, o, plan.Schedule)
			require.NoError(t, err)
			require.Empty(t, cleaned.Rejected)
			require.NoError(t, planning.Check(p, o, cleaned.Schedule))

			if strings.Contains(c.plan, "place:") {
				require.Equal(t, "Room Y", placeAmong(p, cleaned.Schedule.Interviews[0].Requests))

				var b bytes.Buffer
				require.NoError(t, WritePlan(&b, p, cleaned.Schedule, "2026-12-10", "2026-12-10", YAML))
				require.Contains(t, b.String(), "place: Room Y", "the plan tells the room")
			}
		})
	}
}

// clockOf writes minutes since midnight as the time of a half-hour
// interview.
func clockOf(m int) string {
	return fmt.Sprintf("%02d:%02d-%02d:%02d", m/60, m%60, (m+30)/60, (m+30)%60)
}

// Still more: a jury without a room of its own and one with, the plan
// saying none (place: ""); a meeting with one of nine and one of nine (81 ways), the
// last of each held; sixteen meetings of the same people, eight of rank 2
// listed before eight of rank 1, in a plan of 0.49 without ranks.
func TestStillMorePlansReadBack(t *testing.T) {
	t.Parallel()

	var sixteen strings.Builder

	for k := range 16 {
		fmt.Fprintf(&sixteen, "\n      - {date: 2026-12-10, time: %s, recruiters: [Ada, Bruno]}", clockOf(8*60+30*k))
	}

	nine := func(prefix string) string {
		names := make([]string, 9)
		for i := range names {
			names[i] = fmt.Sprintf("%s%d", prefix, i+1)
		}

		return strings.Join(names, ", ")
	}

	for _, c := range []struct{ name, problem, plan, room string }{
		{"a jury without a room and one with", `day: 09:00-13:00
duration: 30m
travel: {default: 30m}
panels:
  J1: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-12:00}, place: Room X}
  J2: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-12:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {place: Hall, meet: {J1: {choice: j}, J2: {choice: j}}}
`, `
      - {date: 2026-12-10, time: 11:30-12:00, recruiters: [Ada, Bruno], place: ""}`, ""},
		{"one of nine and one of nine", `day: 09:00-13:00
duration: 30m
recruiters: {Host: , ` + strings.ReplaceAll(nine("C")+", "+nine("D"), ",", ":,") + `: }
candidates:
  Ana: {meetings: [{with: [Host, [` + nine("C") + `], [` + nine("D") + `]]}]}
`, `
      - {date: 2026-12-10, time: 09:00-09:30, recruiters: [Host, C9, D9]}`, "-"},
		{"eight and eight meetings alike, rank 2 first", `day: 08:00-18:00
duration: 30m
recruiters: {Ada: , Bruno: }
candidates:
  Ana:
    meetings:
      - {with: [Ada, Bruno], times: 8, rank: 2}
      - {with: [Ada, Bruno], times: 8, rank: 1}
`, sixteen.String(), "-"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			f, err := Parse([]byte("from: 2026-12-10\n" + c.problem))
			require.NoError(t, err)

			p, o, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err)

			plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:\n  Ana:\n    fixed: true\n    interviews:"+c.plan+"\n"), p, true)
			require.NoError(t, err)

			cleaned, err := planning.Clean(p, o, plan.Schedule)
			require.NoError(t, err)
			require.Empty(t, cleaned.Rejected)
			require.Len(t, cleaned.Schedule.Interviews, strings.Count(c.plan, "date:"))
			require.NoError(t, planning.Check(p, o, cleaned.Schedule))

			if c.room != "-" {
				require.Equal(t, c.room, placeAmong(p, cleaned.Schedule.Interviews[0].Requests), "the room")
			}
		})
	}
}

// A room named as a number, a boolean or nothing in YAML is written so
// that it reads back as that room.
func TestARoomReadsBackWhateverItsName(t *testing.T) {
	t.Parallel()

	for _, room := range []string{"101", "true", "null", "~", "Salle É"} {
		f, err := Parse(fmt.Appendf(nil, `from: 2026-12-10
day: 09:00-13:00
duration: 30m
travel: {default: 30m}
panels:
  J1: {members: [Ada, Bruno], place: Room X}
  J2: {members: [Ada, Bruno], place: %q}
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meet: {J1: {choice: j}, J2: {choice: j}}}
`, room))
		require.NoError(t, err)

		p, _, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err)

		j2 := slices.IndexFunc(p.Requests, func(r planning.Request) bool { return r.Place != "" && r.Place != "Room X" })
		s := &planning.Schedule{Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{j2}, Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute,
		}}}

		var b bytes.Buffer
		require.NoError(t, WritePlan(&b, p, s, "2026-12-10", "2026-12-10", YAML))

		plan, err := ReadPlan(b.Bytes(), p, true)
		require.NoError(t, err, room)
		require.Equal(t, p.Requests[j2].Place, placeAmong(p, plan.Schedule.Interviews[0].Requests), "%s:\n%s", room, b.String())
	}
}

// Plans of 0.49 give no place: a reading without a room is not preferred
// to a jury with one. Ana meets Ada and Bruno, together, and the jury of
// the two in Room X, or another in Room Y; Bob and Cleo, the jury of Ada
// and Bruno in Room X one after the other, or another without a room,
// which would have Ada and Bruno go from the Hall to the Lobby at once.
// Written by 0.50, a plan says the room, or none.
func TestThePlacesOfAPlanOf049(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ name, problem, plan string }{
		{"a jury and its members met together", `joint-groups: [[Ada, Bruno]]
panels:
  J1: {members: [Ada, Bruno], place: Room X}
  J2: {members: [Cleo, Dan], place: Room Y}
recruiters: {Ada: , Bruno: , Cleo: {availability: 11:00-12:00}, Dan: {availability: 11:00-12:00}}
candidates:
  Ana: {meet: {Ada: , Bruno: , J1: {choice: j}, J2: {choice: j}}}
`, `
  Ana:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 09:00-09:30, recruiters: [Ada, Bruno]}`},
		{"one after the other in Room X", `panels:
  J1: {members: [Ada, Bruno], place: Room X}
  J2: {members: [Ada, Bruno]}
recruiters: {Ada: {availability: 09:00-10:00}, Bruno: {availability: 09:00-10:00}}
candidates:
  Bob: {place: Hall, meet: {J1: {choice: j}, J2: {choice: j}}}
  Cleo: {place: Lobby, meet: {J1: {choice: j}, J2: {choice: j}}}
`, `
  Bob:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 09:00-09:30, recruiters: [Ada, Bruno]}
  Cleo:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 09:30-10:00, recruiters: [Ada, Bruno]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			f, err := Parse([]byte("from: 2026-12-10\nday: 09:00-12:00\nduration: 30m\ntravel: {default: 30m}\n" + c.problem))
			require.NoError(t, err)

			p, o, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err)

			plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:"+c.plan+"\n"), p, true)
			require.NoError(t, err)

			cleaned, err := planning.Clean(p, o, plan.Schedule)
			require.NoError(t, err)
			require.Empty(t, cleaned.Rejected)
			require.NoError(t, planning.Check(p, o, cleaned.Schedule))

			for _, iv := range cleaned.Schedule.Interviews {
				require.Equal(t, "Room X", placeAmong(p, iv.Requests), "the first jury, as 0.49 read it")
			}

			// Written by 0.50: the room each holds, read back so.
			var b bytes.Buffer
			require.NoError(t, WritePlan(&b, p, cleaned.Schedule, "2026-12-10", "2026-12-10", YAML))
			require.Contains(t, b.String(), "place: Room X")

			again, err := ReadPlan(b.Bytes(), p, true)
			require.NoError(t, err)
			require.Equal(t, cleaned.Schedule.Interviews, again.Schedule.Interviews)
		})
	}
}

// A plan says place: "" for a jury of a choice without a room, where
// another has one, and nothing where no jury has one.
func TestAPlanSaysAJuryHasNoRoom(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-10
day: 09:00-12:00
duration: 30m
travel: {default: 30m}
panels:
  J1: {members: [Ada, Bruno], place: Room X}
  J2: {members: [Ada, Bruno]}
recruiters: {Ada: , Bruno: , Cleo: }
candidates:
  Ana: {meet: {J1: {choice: j}, J2: {choice: j}, Cleo: }}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	j2 := slices.IndexFunc(p.Requests, func(r planning.Request) bool { return r.Choice > 0 && r.Place == "" })
	cleo := slices.IndexFunc(p.Requests, func(r planning.Request) bool { return r.Choice == 0 })
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{j2}, Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute},
		{Candidate: 0, Recruiters: []int{2}, Requests: []int{cleo}, Start: 9*time.Hour + 30*time.Minute, End: 10 * time.Hour},
	}}

	var b bytes.Buffer
	require.NoError(t, WritePlan(&b, p, s, "2026-12-10", "2026-12-10", YAML))
	require.Equal(t, 1, strings.Count(b.String(), "place:"), b.String())
	require.Contains(t, b.String(), `place: ""`)

	plan, err := ReadPlan(b.Bytes(), p, true)
	require.NoError(t, err)
	require.Equal(t, []int{j2}, plan.Schedule.Interviews[0].Requests, "the jury without a room")

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
}

// A plan that holds both of a choice, Dan and Eve, says so: Clean tells
// that one of them is enough, rather than of an interview holding nothing.
func TestAPlanWithBothOfAChoiceSaysOneIsEnough(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-10
day: 09:00-13:00
duration: 30m
recruiters: {Dan: , Eve: }
candidates:
  Ana: {meet: {Dan: {choice: k}, Eve: {choice: k}}}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`from: 2026-12-10
to: 2026-12-10
candidates:
  Ana:
    fixed: true
    interviews:
      - {date: 2026-12-10, time: 10:30-11:00, recruiters: [Dan]}
      - {date: 2026-12-10, time: 11:00-11:30, recruiters: [Eve]}
`), p, true)
	require.NoError(t, err)

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Len(t, cleaned.Rejected, 1)
	require.Contains(t, cleaned.Rejected[0].Reason, "one choice of which is enough")
}

// A candidate met by twenty recruiters together has one interview, read back
// whole, at once.
func TestTwentyRecruitersMetTogetherReadBack(t *testing.T) {
	t.Parallel()

	var names []string
	for i := range 20 {
		names = append(names, fmt.Sprint("R", i+1))
	}

	f, err := Parse([]byte("from: 2026-12-10\nday: 09:00-13:00\nduration: 1h\nrecruiters: {" + strings.Join(names, ": , ") +
		": }\ncandidates:\n  Ana: {meet: [" + strings.Join(names, ", ") + "], together: true}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	plan, err := ReadPlan([]byte("from: 2026-12-10\nto: 2026-12-10\ncandidates:\n  Ana:\n    fixed: true\n    interviews:\n"+
		"      - {date: 2026-12-10, time: 09:00-10:00, recruiters: ["+strings.Join(names, ", ")+"]}\n"), p, true)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews[0].Requests, 20)

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
}
