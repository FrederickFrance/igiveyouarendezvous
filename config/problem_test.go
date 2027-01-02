package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const small = `# The day
day: 08:00-17:00   # everybody
breaks: 12:00-13:30
duration: 1h
step: 15m
max-gap: unlimited
joint-groups: [[R2, R3]]
max-joint-size: 2
objectives: [meetings, recruiters]
recruiters:
  # the first one
  R1:
    duration: 30m
    availability: 09:00-11:00
  R2:
  R3: {}
candidates:
  A:
    meet: [R1, R2, R3]   # all of them
    priority: 2
    availability:
      2026-11-03: 10:00-12:00, 14:00-16:00
  B:
    meet:
      - R2
      - R3
  C:
    meet: [R3]
`

func smallProblem(t *testing.T, date string) (*File, *planning.Problem, planning.Options) {
	t.Helper()

	f, err := Parse([]byte(small))
	require.NoError(t, err)

	p, o, err := f.Problem(date, "")
	require.NoError(t, err)

	return f, p, o
}

func TestProblem(t *testing.T) {
	t.Parallel()

	_, p, o := smallProblem(t, "2026-11-03")

	h := func(hours, minutes int) time.Duration {
		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	}

	require.Equal(t, planning.Options{
		Day:          []planning.Interval{{Start: h(8, 0), End: h(17, 0)}},
		Breaks:       []planning.Interval{{Start: h(12, 0), End: h(13, 30)}},
		Duration:     time.Hour,
		Step:         15 * time.Minute,
		Days:         1,
		MaxGap:       planning.Gap{Duration: planning.NoLimit},
		MaxJointSize: 2,
		Objectives:   []planning.Objective{planning.MaxMeetings, planning.MinRecruiters},
	}, o)

	require.Equal(t, &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "R1", Duration: 30 * time.Minute, Availability: []planning.Interval{{Start: h(9, 0), End: h(11, 0)}}},
			{Name: "R2"},
			{Name: "R3"},
		},
		Candidates: []planning.Candidate{
			{Name: "A", Priority: 2, DaysLeft: 1, Availability: []planning.Interval{{Start: h(10, 0), End: h(12, 0)}, {Start: h(14, 0), End: h(16, 0)}}},
			{Name: "B"},
			{Name: "C"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 0, Recruiter: 2},
			{Candidate: 1, Recruiter: 1}, {Candidate: 1, Recruiter: 2},
			{Candidate: 2, Recruiter: 2},
		},
		JointGroups: [][]int{{1, 2}},
	}, p)

	_, p, _ = smallProblem(t, "2026-11-04")
	require.Empty(t, p.Candidates[0].Availability, "A is absent on the other dates")
	require.NotNil(t, p.Candidates[0].Availability)

	f, err := Parse([]byte(small))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.ErrorContains(t, err, "line 18: candidate A: the availability is given by date: give the period to plan")

	_, _, err = f.Problem("tomorrow", "")
	require.ErrorContains(t, err, "invalid date")

	require.Equal(t, []string{"2026-11-03"}, f.Dates())
}

// The days left count the dates on which a candidate and all their
// recruiters are available, from the day planned on.
func TestDaysLeft(t *testing.T) {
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
candidates:
  A: {meet: [R1]}                       # never limited
  B: {meet: [R1, R2]}                   # limited by R2
  C:
    meet: [R1]
    availability: {2026-11-04: 08:00-09:00, 2026-11-06: 10:00-11:00}
  D:
    meet: [R2]
    availability: {2026-11-03: none, 2026-11-05: 08:00-12:00, 2026-11-06: 08:00-12:00}
  E: {meetings: [{with: [R1, R2]}]}     # limited by R2 in the meeting, as B
  F: {meet: {R1: {}, R2: {optional: true}}} # R2 a guest, who is not needed: never limited
  G: {meetings: [{with: [R1, [R2, R3]]}]} # R3 will do for R2, and is there every day: never limited
`))
	require.NoError(t, err)

	for date, want := range map[string][]int{
		"2026-11-03": {0, 2, 2, 1, 2, 0, 0},
		"2026-11-04": {0, 1, 2, 1, 1, 0, 0},
		"2026-11-05": {0, 1, 1, 1, 1, 0, 0},
		"2026-11-06": {0, 0, 1, 0, 0, 0, 0},
		"2026-11-07": {0, 0, 0, 0, 0, 0, 0},
	} {
		p, _, err := f.Problem(date, "")
		require.NoError(t, err)

		got := make([]int, len(p.Candidates))
		for c, cand := range p.Candidates {
			got[c] = cand.DaysLeft
		}

		require.Equal(t, want, got, date)
	}

	// A day of "none" by default: only the dates given count.
	f, err = Parse([]byte("day: none\nrecruiters: {R1: }\ncandidates:\n  A: {meet: [R1], availability: {2026-11-03: 8h-9h}}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("2026-11-03", "")
	require.NoError(t, err)
	require.Equal(t, 0, p.Candidates[0].DaysLeft, "R1 is never available")
}

func TestJSONAndYAMLGiveTheSameProblem(t *testing.T) {
	t.Parallel()

	fromYAML, err := Load(filepath.Join("..", "example", "problem.yaml"))
	require.NoError(t, err)

	fromJSON, err := Load(filepath.Join("..", "example", "problem.json"))
	require.NoError(t, err)

	require.Equal(t, []string{"2026-11-09", "2026-11-10", "2026-11-12", "2026-11-13"}, fromYAML.Dates())
	require.Equal(t, fromYAML.Dates(), fromJSON.Dates())

	for _, period := range [][2]string{{string(fromYAML.From), string(fromYAML.To)}, {"2026-11-10", ""}, {"2026-11-12", "2026-11-20"}} {
		py, oy, err := fromYAML.Problem(period[0], period[1])
		require.NoError(t, err)

		pj, oj, err := fromJSON.Problem(period[0], period[1])
		require.NoError(t, err)

		require.Equal(t, py, pj, period)
		require.Equal(t, oy, oj, period)
		require.Len(t, py.Requests, 9)
	}

	p, o, err := fromYAML.Problem(string(fromYAML.From), string(fromYAML.To))
	require.NoError(t, err)
	require.Equal(t, 5, o.Days)
	require.Equal(t, []int{2}, o.Closed, "Wednesday 11th is closed")
	require.Equal(t, []planning.Request{
		{Candidate: 3, Recruiter: 0, Rank: 1}, {Candidate: 3, Recruiter: 1}, {Candidate: 3, Recruiter: 4, Rank: 2},
	}, p.Requests[6:], "candidate D: recruiter 1, then 5")
	require.Equal(t, []planning.Interval{
		{Start: 3*planning.DayLength + at(9, 0), End: 3*planning.DayLength + at(12, 0)},
		{Start: 4*planning.DayLength + at(14, 0), End: 4*planning.DayLength + at(17, 0)},
	}, p.Candidates[3].Availability, "on Thursday and Friday, days 3 and 4")
	require.Equal(t, []int{0, 1, 0, 2}, []int{p.Candidates[0].DaysLeft, p.Candidates[1].DaysLeft, p.Candidates[2].DaysLeft, p.Candidates[3].DaysLeft})
}

func TestPeriodOfTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
weekdays: [Monday, sat]
closed: [2026-11-02]
min-gap: 3d
max-gap: unlimited
recruiters: {R: {availability: {2026-11-07: 9h-10h}}}
candidates:
  A: {meet: [R], availability: 8h-12h}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("2026-11-01", "2026-11-09") // Sunday to Monday
	require.NoError(t, err)
	require.Equal(t, 9, o.Days)
	require.Equal(t, []int{0, 1, 2, 3, 4, 5, 7}, o.Closed, "Monday 2nd is closed, Saturday 7th and Monday 9th are open")
	require.Equal(t, planning.Gap{Days: 3}, o.MinGap)
	require.Equal(t, planning.Gap{Duration: planning.NoLimit}, o.MaxGap)
	require.Len(t, p.Candidates[0].Availability, 9, "every day, closed or not: planning skips the closed days")
	require.Equal(t, []planning.Interval{{Start: 6*planning.DayLength + at(9, 0), End: 6*planning.DayLength + at(10, 0)}}, p.Recruiters[0].Availability)
	require.Equal(t, 1, p.Candidates[0].DaysLeft)

	for text, msg := range map[string]string{
		"weekdays: [mon, lundi]\nrecruiters: {}\ncandidates: {}": `line 1: invalid day of the week "lundi"`,
		"recruiters: {}\ncandidates: {}\nclosed: [soon]":         `line 3: invalid date "soon"`,
		"closed: [[2026-11-11]]\nrecruiters: {}\ncandidates: {}": "line 1: a date is expected",
		"max-wait: 0\nrecruiters: {}\ncandidates: {}":            "line 1: max-wait is replaced by max-gap",
	} {
		_, err := Parse([]byte(text))
		require.ErrorContains(t, err, msg, text)
	}
}

// A mistake of indentation is reported on its own line. With yaml v3, the
// error named the line before, often an empty one, or a comment, sometimes
// ten lines above; the key that is out of place is on line 6 here.
func TestASyntaxErrorNamesTheLineOfTheMistake(t *testing.T) {
	t.Parallel()

	text := "day: 09:00-17:00\nduration: 45m\n\nobjectives: [meetings]\n\n  Marc:\n    duration: 30m\ncandidates:\n  Ann: {meet: [Marc]}\n"

	_, err := Parse([]byte(text))
	require.EqualError(t, err, "yaml: line 6: did not find expected key")
}

// An error of yaml about a value is given on its line, once; an error of
// this package, which names its line itself, is given as it is written,
// even nested in names (see ownError).
func TestTheErrorsOfTheFileNameTheirLineOnce(t *testing.T) {
	t.Parallel()

	for text, msg := range map[string]string{
		"recruiters: {R: }\ncandidates:\n  A: {meet: [R], priority: maybe}":               "A: line 3: cannot construct !!str `maybe` into int",
		"recruiters:\n  R: {duration: soon}\ncandidates: {}":                              `R: line 2: invalid duration "soon" (examples: 45m, 1h30, 90)`,
		"recruiters: {R: }\ncandidates:\n  A: {}":                                         `A: line 3: "meet" is missing: the recruiters to meet (or "meetings")`,
		"recruiters: {R: }\ncandidates: {}\ntravel:\n  journeys: [[Paris, ' Paris', 2h]]": "line 4: a journey from Paris to itself",
	} {
		_, err := Parse([]byte(text))
		require.EqualError(t, err, msg, text)
	}
}

func TestProblemFileErrors(t *testing.T) {
	t.Parallel()

	for text, msg := range map[string]string{
		"recruiters: {R: }": `"candidates" is missing`,
		"candidates: {}":    `"recruiters" is missing`,
		"[1]":               "keys are expected",
		"recruiters: {}\ncandidates: {}\nbreak: 12h-13h":                        `line 3: unknown key "break" in the top level`,
		"recruiters:\n  R:\n    durations: 1h\ncandidates: {}":                  `line 3: unknown key "durations" in recruiters > R`,
		"recruiters: {R: }\ncandidates:\n  A:\n    meets: [R]":                  `line 4: unknown key "meets" in candidates > A`,
		"recruiters: {R: }\ncandidates:\n  A: {}":                               `A: line 3: "meet" is missing`,
		"recruiters: {R: }\ncandidates:\n  A:\n    meet:":                       `A: line 4: "meet" is missing`,
		"recruiters: {R: }\ncandidates:\n  A: {meet: [R], priority: 0}":         "the priority is 1 or more",
		"recruiters: {R: }\ncandidates:\n  A: {meet: {{}: 1}}":                  "A: line 3: the name of a recruiter is expected before the colon, such as {Ada: 1}",
		"recruiters: {R: }\ncandidates:\n  A: {meet: {[R]: 1}}":                 "A: line 3: the name of a recruiter is expected before the colon",
		"recruiters: {R: }\ncandidates:\n  A: {meet: {' ': 1}}":                 "A: line 3: an empty name",
		"recruiters: {R: }\ncandidates:\n  A: {meet: {R: 15m}, together: true}": "line 3: together, everybody meets at once: no durations in meet",
		"recruiters: [R]\ncandidates: {}":                                       "line 1: names are expected",
		"recruiters:\n  R:\n  ' R ':\ncandidates: {}":                           `line 3: "R" is already given line 2`,
		"recruiters:\n  '': {}\ncandidates: {}":                                 "line 2: an empty name",
		"recruiters:\n  R: {duration: soon}\ncandidates: {}":                    "R: line 2: invalid duration",
		"recruiters: {}\ncandidates: {}\nday: 25h-26h":                          "invalid time",
		"recruiters:\n  R: {availability: 9h-12h, 14h-16h}\ncandidates: {}":     `unknown key "14h-16h" in recruiters > R (known: availability, capacity, continuous, desks, duration, ends-at, max-meetings, max-per-day, min-capacity, min-gap, min-meetings, prefers, stand-ins, starts-at); between braces, write the time spans between quotes`,
		"{\"recruiters\": {}, \"candidates\": {}, \"x\": 1}":                    `unknown key "x"`,
	} {
		_, err := Parse([]byte(text))
		require.ErrorContains(t, err, msg, text)
	}

	for text, msg := range map[string]string{
		"recruiters: {R: }\ncandidates:\n  A: {meet: [S]}":                      `line 3: candidate A: "S" is not a recruiter of the file`,
		"recruiters: {R: }\ncandidates:\n  A: {meet: [R, R]}":                   "line 3: candidate A: R is given twice",
		"recruiters: {R: }\ncandidates: {}\njoint-groups: [[R, S]]":             `joint-groups: "S" is not a recruiter`,
		"recruiters: {R: }\ncandidates: {}\nobjectives: [fun]":                  "objectives: planning: unknown objective",
		"recruiters:\n  R: {availability: {2026-11-03: 8h-9h}}\ncandidates: {}": "line 2: recruiter R: the availability is given by date",
	} {
		f, err := Parse([]byte(text))
		require.NoError(t, err, text)

		_, _, err = f.Problem("", "")
		require.ErrorContains(t, err, msg, text)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Parallel()

	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)

	path := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"recruiters": {}}`), 0o600))

	_, err = Load(path)
	require.ErrorContains(t, err, path+`: "candidates" is missing`)
}

func TestNext(t *testing.T) {
	t.Parallel()

	f, p, _ := smallProblem(t, "2026-11-03")

	// B met everybody, A and C nobody.
	s := &planning.Schedule{Unscheduled: []int{0, 1, 2, 5}}

	next, err := f.Next(p, s)
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, next.Write(&b, YAML))

	want := strings.Replace(small, "  B:\n    meet:\n      - R2\n      - R3\n", "", 1)
	want = strings.Replace(want, "day: 08:00-17:00   # everybody", "day: 08:00-17:00 # everybody", 1)
	want = strings.Replace(want, "    meet: [R1, R2, R3]   # all of them", "    meet: [R1, R2, R3] # all of them", 1)
	require.Equal(t, want, b.String(), "the comments are kept")

	np, _, err := next.Problem("2026-11-03", "")
	require.NoError(t, err)
	require.Equal(t, []planning.Request{
		{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 0, Recruiter: 2}, {Candidate: 1, Recruiter: 2},
	}, np.Requests)

	// The original is unchanged.
	require.Len(t, f.Candidates, 3)

	// Everybody served.
	done, err := f.Next(p, &planning.Schedule{})
	require.NoError(t, err)
	require.Empty(t, done.Candidates)

	b.Reset()
	require.NoError(t, done.Write(&b, JSON))
	require.Contains(t, b.String(), `"candidates": {}`)

	_, err = (&File{}).Next(p, s)
	require.Error(t, err)
	require.Error(t, (&File{}).Write(&b, YAML))
}

func TestWriteConvertsTheProblemFile(t *testing.T) {
	t.Parallel()

	f, err := Load(filepath.Join("..", "example", "problem.yaml"))
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, f.Write(&b, JSON))

	back, err := Parse(b.Bytes())
	require.NoError(t, err)

	want, err := Load(filepath.Join("..", "example", "problem.json"))
	require.NoError(t, err)

	p1, o1, err := back.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	p2, o2, err := want.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	require.Equal(t, p2, p1)
	require.Equal(t, o2, o1)

	b.Reset()
	require.NoError(t, back.Write(&b, YAML))
	require.Contains(t, b.String(), "  candidate A:\n    meet: [recruiter 1, recruiter 2, recruiter 3]\n")
}

func TestNotBefore(t *testing.T) {
	t.Parallel()

	const text = `from: 2026-11-09   # the week
to: 2026-11-13
not-before: 2026-11-11
recruiters:
  R: {availability: 9h-10h}
candidates:
  A:
    meet: [R]
    availability: {2026-11-09: 9h-10h, 2026-11-12: 9h-10h}
  B: {meet: [R]}
`

	f, err := Parse([]byte(text))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.Equal(t, 2, o.NotBefore)
	require.Equal(t, 1, p.Candidates[0].DaysLeft, "Monday is gone, Thursday is left")

	_, _, err = f.Problem("2026-11-12", "2026-11-13")
	require.EqualError(t, err, "not-before: 2026-11-11 is out of the period, from 2026-11-12 to 2026-11-13")

	_, _, err = f.Problem("", "")
	require.EqualError(t, err, "not-before: 2026-11-11 needs a period to plan, from and to")

	// The file of the rest is for another period.
	next, err := f.Next(p, &planning.Schedule{Unscheduled: []int{0}})
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, next.Write(&b, YAML))
	require.Equal(t, `recruiters:
  R: {availability: 9h-10h}
candidates:
  A:
    meet: [R]
    availability: {2026-11-09: 9h-10h, 2026-11-12: 9h-10h}
`, b.String())
}

// Everybody served: the file of the rest stays readable, the comment of the
// candidates kept.
func TestNextWithNobodyLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("recruiters: # the people\n  R:\ncandidates: # the episodes\n  A: {meet: [R]}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	next, err := f.Next(p, &planning.Schedule{})
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, next.Write(&b, YAML))
	require.Equal(t, "recruiters: # the people\n  R:\ncandidates: {} # the episodes\n", b.String())

	_, err = Parse(b.Bytes())
	require.NoError(t, err)
}

func TestPanelsOfTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("panels: [[R2, R3]]\nrecruiters: {R1: , R2: , R3: }\ncandidates:\n  A: {meet: [R1, R2, R3]}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, [][]int{{1, 2}}, p.Panels)

	f, err = Parse([]byte("panels: [[R2, R9]]\nrecruiters: {R1: , R2: }\ncandidates: {}\n"))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.EqualError(t, err, `panels: "R9" is not a recruiter of the file`)
}

// The gap of the recruiters: theirs, or else the one of the file; 0 removes
// it for one of them.
func TestRecruiterGapsOfTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte("recruiter-min-gap: 10m\nrecruiters:\n  R1:\n  R2: {min-gap: 12h}\n  R3: {min-gap: 0}\ncandidates: {}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []time.Duration{10 * time.Minute, 12 * time.Hour, 0},
		[]time.Duration{p.Recruiters[0].MinGap, p.Recruiters[1].MinGap, p.Recruiters[2].MinGap})
}

func TestMeetingsOfTheFile(t *testing.T) {
	t.Parallel()

	const episode = "duration: 20m\nrecruiters: {Host: , Camera: , Guest: }\ncandidates:\n  Episode:\n"

	f, err := Parse([]byte(episode + "    duration: 30m\n    meet: [Guest]\n    meetings:\n" +
		"      - {with: [Host, Camera], duration: 1h, times: 2}\n" +
		"      - {with: [Host, Camera, ' Guest'], rank: 2}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []planning.Request{
		{Candidate: 0, Recruiter: 2},
		{Candidate: 0, Recruiter: 0, Duration: time.Hour, Meeting: 1}, {Candidate: 0, Recruiter: 1, Duration: time.Hour, Meeting: 1},
		{Candidate: 0, Recruiter: 0, Duration: time.Hour, Meeting: 2}, {Candidate: 0, Recruiter: 1, Duration: time.Hour, Meeting: 2},
		{Candidate: 0, Recruiter: 0, Rank: 2, Duration: 30 * time.Minute, Meeting: 3},
		{Candidate: 0, Recruiter: 1, Rank: 2, Duration: 30 * time.Minute, Meeting: 3},
		{Candidate: 0, Recruiter: 2, Rank: 2, Duration: 30 * time.Minute, Meeting: 3},
	}, p.Requests, "the candidate's duration when the meeting has none")

	// Without meet, and without the candidate's duration: the file's.
	f, err = Parse([]byte(episode + "    meetings: [{with: [Host]}]\n"))
	require.NoError(t, err)

	p, _, err = f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []planning.Request{{Candidate: 0, Recruiter: 0, Duration: 20 * time.Minute, Meeting: 1}}, p.Requests)

	for text, want := range map[string]string{
		"    meetings: [[Host]]":                                                       "Episode: line 5: a meeting is {with: [recruiters], duration: 1h}, with times or a rank if needed",
		"    meetings: [{duration: 1h}]":                                               "Episode: line 5: a meeting without anybody: with lists the recruiters met at once",
		"    meetings: [{with: []}]":                                                   "Episode: line 5: a meeting without anybody: with lists the recruiters met at once",
		"    meetings: [{with: Host}]":                                                 "Episode: line 5: with lists the recruiters met at once, such as [Host, Camera], or [Host, [Camera 1, Camera 2]] for one camera of two",
		"    meetings: [{with: [Host], times: 0}]":                                     "Episode: line 5: times is the number of such meetings, 1 or more",
		"    meetings: [{with: [Host], times: 1000000000}]":                            "Episode: line 5: times is 1000000000: a candidate holds 64 interviews at most",
		"    meetings: [{with: [Host], duration: 2}]":                                  "Episode: line 5: the duration of a meeting has its unit, such as 45m or 1h",
		"    meetings: [{with: [Host], rank: first}]":                                  "Episode: line 5: the rank of a meeting is 1, 2... or X for any time",
		"    meetings: [{with: [Host], length: 1h}]":                                   `Episode: line 5: unknown key "length" in a meeting (known: duration, name, rank, times, with)`,
		"    meet: [Host, Camera]\n    together: true\n    meetings: [{with: [Host]}]": "Episode: line 5: together makes one meeting of meet: write it in meetings instead",
		"    priority: 2":                                                              `Episode: line 5: "meet" is missing: the recruiters to meet (or "meetings")`,
	} {
		_, err := Parse([]byte(episode + text + "\n"))
		require.EqualError(t, err, want, text)
	}

	for text, want := range map[string]string{
		"    meetings: [{with: [Host, Nobody]}]": `line 5: candidate Episode: "Nobody" is not a recruiter of the file`,
		"    meetings: [{with: [Host, Host]}]":   "line 5: candidate Episode: Host is given twice in one meeting",
	} {
		f, err := Parse([]byte(episode + text + "\n"))
		require.NoError(t, err, text)

		_, _, err = f.Problem("", "")
		require.EqualError(t, err, want, text)
	}
}

func TestTravelOfTheFile(t *testing.T) {
	t.Parallel()

	const shoots = "recruiters: {Host: }\ncandidates:\n  S1: {meet: [Host], place: Paris}\n  S2: {meet: [Host], place: ' Lyon '}\n  S3: {meet: [Host]}\n"

	f, err := Parse([]byte(shoots + "travel:\n  default: 3h\n  journeys:\n    - [Paris, Lyon, 2h]\n    - [Lyon, Saint-Étienne, 45m]\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []string{"Paris", "Lyon", ""}, []string{p.Candidates[0].Place, p.Candidates[1].Place, p.Candidates[2].Place})
	require.Equal(t, planning.Travel{Default: new(3 * time.Hour), Journeys: []planning.Journey{
		{From: "Paris", To: "Lyon", Duration: 2 * time.Hour},
		{From: "Lyon", To: "Saint-Étienne", Duration: 45 * time.Minute},
	}}, p.Travel)
	require.Nil(t, f.PlacesWithoutJourney())

	// Without a default, two places need a journey or a chain of them, and
	// the chain is enough: Paris to Nice is Paris to Lyon and Lyon to Nice,
	// and the file does not have to repeat the sum. The file alone cannot
	// tell a pair that is missing from one that is merely not written down
	// — only the chains say which — so this is planning's error and not a
	// refusal to read the file.
	f, err = Parse([]byte(shoots + "travel:\n  journeys: [[Lyon, Paris, 2h]]\n"))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.NoError(t, err)

	f, err = Parse([]byte(shoots + "  S4: {meet: [Host], place: Nice}\ntravel:\n  journeys:\n    - [Lyon, Paris, 2h]\n    - [Lyon, Nice, 5h]\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o), "Paris to Nice is reached through Lyon")

	// Nothing at all links Nice, and there is no default: refused.
	f, err = Parse([]byte(shoots + "  S4: {meet: [Host], place: Nice}\ntravel:\n  journeys: [[Lyon, Paris, 2h]]\n"))
	require.NoError(t, err)

	p, o, err = f.Problem("", "")
	require.NoError(t, err)
	require.EqualError(t, p.Validate(o),
		"planning: travel: nothing links Paris and Nice: give the journey, such as [Paris, Nice, 2h], "+
			"or a journey to a place between them, or a travel.default")

	// With journeys and a default, a place that no journey names may be a typo.
	f, err = Parse([]byte(shoots + "  S4: {meet: [Host], place: Lyonn}\ntravel:\n  default: 3h\n  journeys: [[Lyon, Paris, 2h]]\n"))
	require.NoError(t, err)
	require.Equal(t, []string{"Lyonn"}, f.PlacesWithoutJourney())

	for text, want := range map[string]string{
		"travel: [Paris, Lyon]":                                              "line 3: travel has a default and journeys, such as [Paris, Lyon, 2h]",
		"travel:\n  journeys: [[Paris, Lyon]]":                               "line 4: a journey is [from, to, time], such as [Paris, Lyon, 2h]",
		"travel:\n  journeys: [[Paris, [Lyon], 2h]]":                         "line 4: a journey is [from, to, time], such as [Paris, Lyon, 2h]",
		"travel:\n  journeys: [[Paris, '', 2h]]":                             "line 4: a journey without a place",
		"travel:\n  journeys: [[Paris, ' Paris', 2h]]":                       "line 4: a journey from Paris to itself",
		"travel:\n  journeys: [[Paris, Lyon, 2]]":                            "line 4: Paris to Lyon: the time of a journey has its unit, such as 2h or 90m",
		"travel:\n  journeys: [[Paris, Lyon, soon]]":                         `line 4: Paris to Lyon: invalid duration "soon" (examples: 45m, 1h30, 90)`,
		"travel:\n  journeys:\n  - [Paris, Lyon, 2h]\n  - [Lyon, Paris, 3h]": "line 6: Lyon to Paris is already given line 5",
	} {
		_, err := Parse([]byte("recruiters: {}\ncandidates: {}\n" + text))
		require.EqualError(t, err, want, text)
	}

	_, err = Parse([]byte("recruiters: {}\ncandidates: {}\ntravel:\n  speed: 80"))
	require.ErrorContains(t, err, "speed")
}

func TestWithoutAvailability(t *testing.T) {
	t.Parallel()

	for text, want := range map[string][]string{
		"recruiters: {R1: {availability: 9h-12h}, R2: {availability: 14h-16h}}\ncandidates:\n  A: {meet: [R1]}\n  B: {meet: [R2], availability: none}\n": {"A"},
		"recruiters: {R1: {availability: 9h-12h}, R2: }\ncandidates:\n  A: {meet: [R1]}\n  B: {meet: [R2], availability: none}\n":                        nil,
		"recruiters: {R1: , R2: }\ncandidates:\n  A: {meet: [R1]}\n":                                                                                     nil,
		"recruiters: {R1: {availability: 9h-12h}}\ncandidates:\n  show: {meet: [R1], together: true}\n":                                                  nil,
	} {
		f, err := Parse([]byte(text))
		require.NoError(t, err)
		require.Equal(t, want, f.WithoutAvailability(), text)
	}
}

// A visit that took place is not in the file of the rest, whether its
// guest came or not. The friend who missed the cathedral once kept the
// whole visit in the file of what was left: her meeting was not held, the
// candidate therefore had something left, and a candidate is kept whole —
// so the next day planned the cathedral again.
func TestNextDropsAVisitHeldWithoutItsGuest(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Us: , Friend: , Cathedral: , Museum: }
candidates:
  The cathedral:
    meet: {Us: {}, Cathedral: {}, Friend: {optional: true}}
    together: true
  The museum:
    meet: {Us: {}, Museum: {}, Friend: {optional: true}}
    together: true
  A drink:
    meet: {Friend: {optional: true}}
  A walk:
    meet: {Friend: {optional: true}, Us: {optional: true}}
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	friend := func(candidate string) int {
		return slices.IndexFunc(p.Requests, func(r planning.Request) bool {
			return p.Candidates[r.Candidate].Name == candidate && r.Optional
		})
	}

	// The cathedral was visited without the friend; the museum, the drink
	// and the walk were not held at all.
	var left []int

	for r, req := range p.Requests {
		if name := p.Candidates[req.Candidate].Name; name != "The cathedral" || r == friend(name) {
			left = append(left, r)
		}
	}

	candidates := func() []string {
		next, err := f.Next(p, &planning.Schedule{Unscheduled: left})
		require.NoError(t, err)

		var names []string
		for _, c := range next.Candidates {
			names = append(names, c.Name)
		}

		return names
	}

	require.Equal(t, []string{"The museum", "A drink", "A walk"}, candidates(),
		"the cathedral is visited: it is gone, the friend's absence changes nothing")

	// Once the drink is held, it is gone too; and so is the walk once the
	// friend has come, though not everybody did: a candidate is kept whole
	// or not at all, and a walk that took place is not planned again.
	left = slices.DeleteFunc(left, func(r int) bool { return r == friend("A drink") || r == friend("A walk") })
	require.Equal(t, []string{"The museum"}, candidates())
}

// One recruiter among several reaches the library as a choice of the
// candidate, numbered from 1 for each candidate, whether written as a list
// within the list, with the key choice, or in a meeting.
func TestAChoiceOfTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
recruiters: {Manager: , Ada: , Ben: , Cleo: , Host: , Camera 1: , Camera 2: }
candidates:
  A:
    meet: [Manager, [Ada, Ben, Cleo]]
  B:
    meet: {Manager: 1, Ada: {rank: 2, choice: assessor}, Ben: {rank: 2, choice: assessor}}
  Shoot:
    meetings: [{with: [Host, [Camera 1, Camera 2]], times: 2}]
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	type request struct {
		candidate, recruiter string
		meeting, choice      int
	}

	var got []request
	for _, r := range p.Requests {
		got = append(got, request{p.Candidates[r.Candidate].Name, p.Recruiters[r.Recruiter].Name, r.Meeting, r.Choice})
	}

	require.Equal(t, []request{
		{"A", "Manager", 0, 0}, {"A", "Ada", 0, 1}, {"A", "Ben", 0, 1}, {"A", "Cleo", 0, 1},
		{"B", "Manager", 0, 0}, {"B", "Ada", 0, 1}, {"B", "Ben", 0, 1},
		{"Shoot", "Host", 1, 0}, {"Shoot", "Camera 1", 1, 1}, {"Shoot", "Camera 2", 1, 1},
		{"Shoot", "Host", 2, 0}, {"Shoot", "Camera 1", 2, 1}, {"Shoot", "Camera 2", 2, 1},
	}, got)

	// The alternatives of one choice share their rank: the library says so.
	f, err = Parse([]byte("recruiters: {Ada: , Ben: }\ncandidates:\n  A: {meet: {Ada: {rank: 1, choice: x}, Ben: {rank: 2, choice: x}}}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.ErrorContains(t, p.Validate(o), "the alternatives Ada and Ben of one choice differ in rank or in being optional")
}

// A choice needs one of its alternatives on a day, not all of them: the
// days left of a candidate who meets Ada or Ben are those on which either is
// there.
func TestDaysLeftWithAChoice(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
recruiters:
  Manager:
  Ada:
    availability: {2026-11-03: 09:00-12:00, 2026-11-04: none, 2026-11-05: 09:00-12:00, 2026-11-06: none}
  Ben:
    availability: {2026-11-03: none, 2026-11-04: 09:00-12:00, 2026-11-05: none, 2026-11-06: 09:00-12:00}
candidates:
  Either: {meet: [Manager, [Ada, Ben]]}
  Both: {meet: [Manager, Ada, Ben]}
  Named: {meet: {Manager: , Ada: {choice: one}, Ben: {choice: one}}}
`))
	require.NoError(t, err)

	p, _, err := f.Problem("2026-11-04", "")
	require.NoError(t, err)
	require.Equal(t, 3, p.Candidates[0].DaysLeft, "the 4th with Ben, the 5th with Ada, the 6th with Ben")
	require.Equal(t, 0, p.Candidates[1].DaysLeft, "never both")
	require.Equal(t, 3, p.Candidates[2].DaysLeft)
}

// In a visit, a guest or one of a choice may have their own length: the
// visit lasts the longer when they come. Everybody else still takes the
// candidate's.
func TestAGuestMayLengthenAVisitInTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Us: , Guide: , Museum: , Bistro: , Market: }
candidates:
  The museum:
    meet: {Us: {}, Museum: {}, Guide: {optional: true, duration: 1h30m}}
    duration: 1h
    together: true
  Lunch:
    meet: {Us: {}, Bistro: {choice: lunch}, Market: {choice: lunch, duration: 45m}}
    duration: 30m
    together: true
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	lengths := map[string]time.Duration{}
	for _, r := range p.Requests {
		lengths[p.Candidates[r.Candidate].Name+"/"+p.Recruiters[r.Recruiter].Name] = r.Duration
	}

	require.Equal(t, map[string]time.Duration{
		"The museum/Us": 0, "The museum/Museum": 0, "The museum/Guide": 90 * time.Minute,
		"Lunch/Us": 0, "Lunch/Bistro": 0, "Lunch/Market": 45 * time.Minute,
	}, lengths)

	_, err = Parse([]byte(`recruiters: {Us: , Museum: }
candidates:
  The museum:
    meet: {Us: {duration: 2h}, Museum: {}}
    together: true
`))
	require.ErrorContains(t, err, "no durations in meet but for a guest (optional) or one of a choice")
}

// A guest who, once away, stays away for the day.
func TestAContinuousGuestInTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Us: , Friend: {continuous: true}}
candidates:
  The market: {meet: {Us: {}, Friend: {optional: true}}, together: true, duration: 1h}
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.False(t, p.Recruiters[0].Continuous)
	require.True(t, p.Recruiters[1].Continuous)
}

// One of a choice may say where the candidate is met when it is chosen:
// lunch at the bistro in the old town or at the café of the next town.
func TestAPlaceForOneOfAChoiceInTheFile(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Us: , Bistro: , Café: }
travel: {journeys: [[Old town, Next town, 1h]]}
candidates:
  Lunch:
    meet: {Us: {}, Bistro: {choice: lunch, place: Old town}, Café: {choice: lunch, place: Next town}}
    duration: 30m
    together: true
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	places := map[string]string{}
	for _, r := range p.Requests {
		places[p.Recruiters[r.Recruiter].Name] = r.Place
	}

	require.Equal(t, map[string]string{"Us": "", "Bistro": "Old town", "Café": "Next town"}, places)

	// Written with spaces too many, the place is the one of the journeys,
	// as a candidate's is.
	f, err = Parse([]byte(`recruiters: {Us: , Bistro: , Café: }
travel: {journeys: [[Old town, Next town, 1h]]}
candidates:
  Lunch:
    meet: {Us: {}, Bistro: {choice: lunch, place: ' Old  town '}, Café: {choice: lunch, place: Next town}}
    duration: 30m
    together: true
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.True(t, slices.ContainsFunc(p.Requests, func(r planning.Request) bool { return r.Place == "Old town" }))

	_, err = Parse([]byte(`recruiters: {Us: , Bistro: }
candidates:
  Lunch:
    meet: {Us: {}, Bistro: {place: [Old town]}}
`))
	require.ErrorContains(t, err, "place names where the candidate is met with this one of a choice")
}

// A candidate written without anything is refused as one written with an
// empty mapping: both lack the recruiters to meet. An empty list of them is
// still a choice the file may make.
func TestACandidateWithoutAnythingIsRefused(t *testing.T) {
	t.Parallel()

	const missing = `"meet" is missing: the recruiters to meet (or "meetings")`

	for text, line := range map[string]int{
		"recruiters:\n  Bob:\ncandidates:\n  Alice:\n":                 4,
		"recruiters:\n  Bob:\ncandidates:\n  Alice: {}\n":              4,
		"recruiters: {Bob}\ncandidates: {Alice}\n":                     2,
		`{"recruiters": {"Bob": null}, "candidates": {"Alice": null}}`: 1,
	} {
		_, err := Parse([]byte(text))
		require.EqualError(t, err, fmt.Sprintf("Alice: line %d: %s", line, missing), text)
	}

	for _, text := range []string{
		"recruiters:\n  Bob:\ncandidates:\n  Alice:\n    meet: []\n",
		"recruiters:\n  Bob:\ncandidates:\n  Alice:\n    meetings: [{with: [Bob]}]\n",
	} {
		_, err := Parse([]byte(text))
		require.NoError(t, err, text)
	}
}

// unscheduledBut returns the requests of p, but those held, as a schedule
// of nothing else: what Next reads of a schedule.
func unscheduledBut(p *planning.Problem, held func(planning.Request) bool) *planning.Schedule {
	s := &planning.Schedule{}

	for r := range p.Requests {
		if !held(p.Requests[r]) {
			s.Unscheduled = append(s.Unscheduled, r)
		}
	}

	return s
}

// Who is to be kept apart from somebody met already is kept apart from
// those who are left: a group of one is no group.
func TestTheNextFileKeepsApartThoseWhoAreLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`apart: [[Ann, Ben], [Ann, Ben, Cy]]
recruiters: {Sam: {capacity: 3}}
candidates:
  Ann: {meet: [Sam]}
  Ben: {meet: [Sam]}
  Cy: {meet: [Sam]}
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	next, err := f.Next(p, unscheduledBut(p, func(r planning.Request) bool { return r.Candidate == 0 }))
	require.NoError(t, err)

	np, no, err := next.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, np.Validate(no))
	require.Equal(t, [][]int{{0, 1}}, np.Apart, "Ben and Cy")
}

// The file of what is left reads back, and holds what is left: Alice, met,
// takes her precedence over Bob with her; Bob, who met Mia for Acme, stays
// to meet Noah for it, and Acme no longer asks for Mia. A file the next
// period cannot read is a file to write again by hand.
func TestTheNextFileHoldsWhatIsLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Sam: , Mia: , Noah: }
candidates:
  Alice: {meet: [Sam]}
  Bob: {meet: [Sam]}
precedences: [[Alice, Bob]]
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	next, err := f.Next(p, unscheduledBut(p, func(r planning.Request) bool { return r.Candidate == 0 }))
	require.NoError(t, err)

	np, no, err := next.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, np.Validate(no))
	require.Equal(t, []planning.Candidate{{Name: "Bob"}}, np.Candidates)
	require.Empty(t, np.Precedences, "Alice, met, came first")

	f, err = Parse([]byte(`recruiters: {Sam: , Mia: , Noah: }
organisations:
  Acme: {members: [Alice, Bob], meet: [Mia, Noah]}
candidates:
  Alice: {meet: [Sam]}
  Bob: {meet: [Sam]}
`))
	require.NoError(t, err)

	p, _, err = f.Problem("", "")
	require.NoError(t, err)

	mia := slices.IndexFunc(p.Recruiters, func(r planning.Recruiter) bool { return r.Name == "Mia" })

	// Bob met Mia for Acme, and nobody else met anybody.
	next, err = f.Next(p, unscheduledBut(p, func(r planning.Request) bool { return r.Candidate == 1 && r.Recruiter == mia && r.Shared > 0 }))
	require.NoError(t, err)

	np, no, err = next.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, np.Validate(no))
	require.Len(t, np.Candidates, 2, "Alice and Bob, with Sam to meet")
	require.Len(t, np.Organisations, 1)

	for _, req := range np.Requests {
		if req.Shared > 0 {
			require.Equal(t, "Noah", np.Recruiters[req.Recruiter].Name, "only Noah is left for Acme")
		}
	}

	require.True(t, slices.ContainsFunc(np.Requests, func(r planning.Request) bool {
		return np.Candidates[r.Candidate].Name == "Bob" && r.Shared == 0 && np.Recruiters[r.Recruiter].Name == "Sam"
	}), "Bob, who met Mia for Acme only, still meets Sam on his own account")

	// Bob also met Sam: he stays for Acme alone, and Alice for Sam and Acme.
	next, err = f.Next(p, unscheduledBut(p, func(r planning.Request) bool {
		return r.Candidate == 1 && (r.Shared == 0 || r.Recruiter == mia)
	}))
	require.NoError(t, err)

	np, no, err = next.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, np.Validate(no))
	require.Len(t, np.Candidates, 2)
	require.False(t, slices.ContainsFunc(np.Requests, func(r planning.Request) bool {
		return np.Candidates[r.Candidate].Name == "Bob" && r.Shared == 0
	}), "Bob has met Sam")

	// Acme held both: it goes, and Bob with it, as he met Sam too.
	next, err = f.Next(p, unscheduledBut(p, func(r planning.Request) bool { return r.Candidate == 1 }))
	require.NoError(t, err)

	np, no, err = next.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, np.Validate(no))
	require.Equal(t, []string{"Alice"}, func() []string {
		var out []string
		for _, c := range np.Candidates {
			out = append(out, c.Name)
		}

		return out
	}())
	require.Empty(t, np.Organisations)
}

// A recruiter says where they are at the start and at the end of their
// days with starts-at and ends-at: one place for every day, or a place by
// date, the other days having none. A date that is not a day of the period
// is left out, as for an availability: the same file is planned over a part
// of its dates.
func TestARecruiterSaysWhereTheirDaysStartAndEnd(t *testing.T) {
	t.Parallel()

	const file = `
from: 2027-06-07
to: 2027-06-09
travel:
  journeys:
    - [Hotel, Museum, 30m]
recruiters:
  Us:
    starts-at: {2027-06-08: Hotel, 2027-06-09: Hotel}
    ends-at: Hotel
  Guide:
candidates:
  Museum: {meet: [Us, Guide], place: Museum}
`

	f, err := Parse([]byte(file))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []string{"", "Hotel", "Hotel"}, p.Recruiters[0].Bases.StartsAt)
	require.Equal(t, []string{"Hotel", "Hotel", "Hotel"}, p.Recruiters[0].Bases.EndsAt)
	require.Nil(t, p.Recruiters[1].Bases)

	for text, msg := range map[string]string{
		"starts-at: {2027-06-08: Hotel, 2027-06-09: Hotel}":  "",
		"starts-at: {2027-06-08: Hotel, 2027-06-08: Inn}":    "already given",
		"starts-at: {tuesday: Hotel}":                        "line 9:",
		"starts-at: [Hotel]":                                 "a place is expected, or a place for each date",
		"starts-at: {2027-06-08: [Hotel]}":                   "a place is expected",
		"starts-at: {2027-06-08: ''}":                        "a place is expected",
		"starts-at: ''":                                      "a place is expected, or a place for each date",
		"starts-at: '   '":                                   "a place is expected, or a place for each date",
		"starts-at: {}":                                      "a place is expected, or a place for each date",
		"starts-at: {2027-06-08: ~}":                         "a place is expected: leave the date out for a day without one",
		"starts-at: {2027-06-08: }":                          "a place is expected: leave the date out for a day without one",
		"starts-at: {2027-06-08: Hotel, ' 2027-06-08': Inn}": "2027-06-08 is given twice",
	} {
		if msg == "" {
			continue
		}

		f, err := Parse([]byte(strings.Replace(file, "starts-at: {2027-06-08: Hotel, 2027-06-09: Hotel}", text, 1)))
		if err == nil {
			_, _, err = f.Problem(string(f.From), string(f.To))
		}

		require.ErrorContains(t, err, msg, text)
	}

	// Planned over its last two days, the file keeps the places of those.
	p, _, err = f.Problem("2027-06-08", "2027-06-09")
	require.NoError(t, err)
	require.Equal(t, []string{"Hotel", "Hotel"}, p.Recruiters[0].Bases.StartsAt)

	p, _, err = f.Problem("2027-06-07", "2027-06-07")
	require.NoError(t, err)
	require.Equal(t, []string{""}, p.Recruiters[0].Bases.StartsAt)
	require.Equal(t, []string{"Hotel"}, p.Recruiters[0].Bases.EndsAt)

	// A period with no working day has nothing to plan, and says so: the
	// places of the recruiters do not make it a division by nought.
	f, err = Parse([]byte(strings.Replace(file, "to: 2027-06-09", "to: 2027-06-09\nweekdays: [sat]", 1)))
	require.NoError(t, err)

	p, o, err = f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NotPanics(t, func() { _ = p.Validate(o) })
}

// The place a day starts from is a name like the others: written with
// spaces to spare it is the place of the journeys all the same, and
// written once and named again, &hotel and *hotel, it is read by date as
// it is alone. Nothing after the colon is no place, and neither is "~".
//
// The name was once only trimmed, so that "Old  town" was a place nothing
// linked; an alias was refused by date and read alone; and "~" by date was
// a place named "~", linked to the others by the default if there was one.
func TestAPlaceOfTheDayIsReadAsAPlaceIs(t *testing.T) {
	t.Parallel()

	const file = `
from: 2027-06-07
to: 2027-06-08
travel:
  journeys:
    - [Old town, Museum, 30m]
recruiters:
  Us:
    ends-at: {2027-06-07: &inn "  Old   town "}
    starts-at: {2027-06-08: *inn}
  Guide:
    starts-at: "Old  town"
candidates:
  Museum: {meet: [Us, Guide], place: Museum}
`

	f, err := Parse([]byte(file))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []string{"Old town", ""}, p.Recruiters[0].Bases.EndsAt)
	require.Equal(t, []string{"", "Old town"}, p.Recruiters[0].Bases.StartsAt)
	require.Equal(t, []string{"Old town", "Old town"}, p.Recruiters[1].Bases.StartsAt)
}

// Without a period, the file plans one day without date. A place for every
// day is the place of that day; a place by date says nothing of it, and is
// refused as an availability by date is.
//
// It was once read and ignored without a word: the visit was planned at
// nine, half an hour from an inn the file had named for nothing.
func TestAPlaceOfTheDayInAFileWithoutDates(t *testing.T) {
	t.Parallel()

	const file = `
day: 09:00-18:00
travel:
  journeys:
    - [Inn, Museum, 30m]
recruiters:
  Us:
    starts-at: Inn
candidates:
  Museum: {meet: [Us], place: Museum}
`

	f, err := Parse([]byte(file))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, &planning.Bases{StartsAt: []string{"Inn"}}, p.Recruiters[0].Bases)

	f, err = Parse([]byte(strings.Replace(file, "starts-at: Inn", "starts-at: {2027-12-13: Inn}", 1)))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.EqualError(t, err, "line 7: recruiter Us: starts-at: the place is given by date: give the period to plan")

	f, err = Parse([]byte(strings.Replace(file, "starts-at: Inn", "ends-at: {2027-12-13: Inn}", 1)))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.EqualError(t, err, "line 7: recruiter Us: ends-at: the place is given by date: give the period to plan")
}

// The places somebody is at are those of the candidates, of the
// alternatives of their choices, of the panels, and those the recruiters
// start and end their days at: the default of the journeys answers for
// each of them that no journey names, and the note that says so names
// them all.
//
// Only the places of the candidates were once counted. A lodge the day
// starts from, linked to the visits by the default alone, was left out of
// the note; and -check advised to take the default out as never
// consulted, after which the file was refused: nothing linked the lodge.
func TestThePlacesOfTheDayAreAmongThoseOfTheFile(t *testing.T) {
	t.Parallel()

	const file = `
from: 2027-12-13
day: 09:00-18:00
travel:
  default: 20m
  journeys:
    - [Site, Museum, 30m]
recruiters:
  Us:
    starts-at: Lodge
candidates:
  Ann: {meet: [Us], place: Site}
  Bob: {meet: [Us], place: Museum}
`

	f, err := Parse([]byte(file))
	require.NoError(t, err)
	require.Equal(t, []string{"Lodge"}, f.PlacesWithoutJourney())
	require.Empty(t, doubtsOf(t, file), "the default links the lodge: it is consulted")

	// Without the lodge the matrix is complete, and the default is dead.
	without := strings.Replace(file, "    starts-at: Lodge\n", "", 1)

	f, err = Parse([]byte(without))
	require.NoError(t, err)
	require.Nil(t, f.PlacesWithoutJourney())
	require.Len(t, doubtsOf(t, without), 1)
	require.Contains(t, doubtsOf(t, without)[0], "the default is never consulted")

	// The place of an alternative, of a panel, or where a day ends: the same.
	for _, text := range []string{
		strings.Replace(without, "Bob: {meet: [Us], place: Museum}",
			"Bob: {meet: {Us: {choice: c, place: Museum}, Guide: {choice: c, place: Cellar}}}\n", 1) + "",
		strings.Replace(without, "recruiters:", "panels:\n  Jury: {members: [Us, Guide], place: Cellar}\nrecruiters:", 1),
		strings.Replace(without, "  Us:\n", "  Us:\n    ends-at: {2027-12-13: Cellar}\n", 1),
	} {
		text = strings.Replace(text, "  Us:\n", "  Guide:\n  Us:\n", 1)

		f, err = Parse([]byte(text))
		require.NoError(t, err, text)
		require.Equal(t, []string{"Cellar"}, f.PlacesWithoutJourney(), text)
		require.Empty(t, doubtsOf(t, text), text)
	}
}

// A place given for a day the program plans nothing on is read and
// dropped, as the hours of an availability are: said, by date outside the
// period and by day without interviews. And any place is said when no
// candidate is met at one: there is no journey to count.
func TestDoubtsOnAPlaceOfTheDayThatSaysNothing(t *testing.T) {
	t.Parallel()

	const file = `
from: 2027-12-13
to: 2027-12-15
closed: [2027-12-14]
travel:
  journeys:
    - [Inn, Museum, 30m]
recruiters:
  Us:
    starts-at: {2027-12-13: Inn, 2027-12-14: Inn, 2027-12-20: Inn}
    ends-at: {2027-12-15: Inn, 2027-12-18: Inn, 2027-12-19: Inn}
candidates:
  Museum: {meet: [Us], place: Museum}
`

	require.Equal(t, []string{
		"Us: starts-at gives a place on Tue 2027-12-14, a day with no interviews: the place is read and dropped — " +
			"correct the date, or open the day",
		"Us: starts-at gives a place on Mon 2027-12-20, outside the period 2027-12-13 to 2027-12-15: the place is " +
			"read and dropped — correct the date, or widen from and to",
		"Us: ends-at gives a place on Sat 2027-12-18 and Sun 2027-12-19, outside the period 2027-12-13 to 2027-12-15: " +
			"the place is read and dropped — correct the date, or widen from and to",
	}, doubtsOf(t, file))

	require.Empty(t, doubtsOf(t, strings.NewReplacer(", 2027-12-14: Inn, 2027-12-20: Inn", "",
		", 2027-12-18: Inn, 2027-12-19: Inn", "").Replace(file)))

	require.Equal(t, []string{
		"Us: starts-at names Inn, and no candidate is met at a place (key place): there is no journey to count, " +
			"and the line changes nothing — give the candidates their places, or take it out",
	}, doubtsOf(t, `
from: 2027-12-13
recruiters:
  Us:
    starts-at: Inn
candidates:
  Museum: {meet: [Us]}
`))
}

// A setting with nothing after its colon, or "~", is a setting left out,
// whether of the file, of a recruiter or of a candidate: the file of a
// stay whose hotel is still to be written is the file without it. A name
// is no setting — with nothing after its colon it is somebody, with the
// settings of the file — and where a value is expected by date nothing is
// refused, since a date left out says it already (see
// TestAPlaceOfTheDayIsReadAsAPlaceIs).
func TestASettingWithNothingAfterItsColonIsLeftOut(t *testing.T) {
	t.Parallel()

	const file = `
from: 2027-06-07
to: 2027-06-08
day: 09:00-17:00
duration: 1h
%s
travel:
  journeys:
    - [Hotel, Museum, 30m]
recruiters:
  Us:
    ends-at: Hotel
%s
candidates:
  Museum:
    meet: [Us]
    place: Museum
%s
`

	read := func(top, recruiter, candidate string) (*planning.Problem, planning.Options) {
		f, err := Parse(fmt.Appendf(nil, file, top, recruiter, candidate))
		require.NoError(t, err, "%q %q %q", top, recruiter, candidate)

		p, o, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err, "%q %q %q", top, recruiter, candidate)
		require.NoError(t, p.Validate(o))

		return p, o
	}

	p, o := read("", "", "")
	require.Equal(t, []string{"Hotel", "Hotel"}, p.Recruiters[0].Bases.EndsAt)
	require.Nil(t, p.Recruiters[0].Bases.StartsAt, "no place to start from")

	for _, key := range []string{"starts-at", "availability", "min-gap", "desks", "duration", "max-meetings"} {
		for _, nothing := range []string{"", " ~", " null"} {
			q, oq := read("", "    "+key+":"+nothing, "")
			require.Equal(t, p, q, "%s:%s", key, nothing)
			require.Equal(t, o, oq, "%s:%s", key, nothing)
		}
	}

	for _, key := range []string{"availability", "priority", "duration", "meetings", "required", "track"} {
		for _, nothing := range []string{"", " ~"} {
			q, oq := read("", "", "    "+key+":"+nothing)
			require.Equal(t, p, q, "%s:%s", key, nothing)
			require.Equal(t, o, oq, "%s:%s", key, nothing)
		}
	}

	for _, key := range []string{"max-gap", "min-gap", "step", "breaks", "objectives", "rooms"} {
		for _, nothing := range []string{"", " ~"} {
			q, oq := read(key+":"+nothing, "", "")
			require.Equal(t, p, q, "%s:%s", key, nothing)
			require.Equal(t, o, oq, "%s:%s", key, nothing)
		}
	}

	// The place of every evening with nothing after its colon is no place at all.
	f, err := Parse([]byte(strings.Replace(fmt.Sprintf(file, "", "", ""), "ends-at: Hotel", "ends-at:", 1)))
	require.NoError(t, err)

	q, _, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.Nil(t, q.Recruiters[0].Bases, "neither an evening nor a morning")

	// A name with nothing after its colon is somebody, not nobody.
	q, _ = read("", "  Guide:", "")
	require.Len(t, q.Recruiters, 2)
	require.Equal(t, "Guide", q.Recruiters[1].Name)

	// The recruiters and the candidates themselves, with nothing after
	// their colon, are none, where the key left out is a file that misses
	// it.
	_, err = Parse([]byte("recruiters:\ncandidates:\n"))
	require.NoError(t, err)

	_, err = Parse([]byte("recruiters:\n"))
	require.ErrorContains(t, err, `"candidates" is missing`)

	// By date, nothing is refused: the date left out says it.
	for text, msg := range map[string]string{
		"    availability: {2027-06-07: }":  "no time span",
		"    availability: {2027-06-07: ~}": "invalid time span",
		"    starts-at: {2027-06-08: }":     "a place is expected: leave the date out for a day without one",
		"    starts-at: {2027-06-08: ~}":    "a place is expected: leave the date out for a day without one",
	} {
		f, err := Parse(fmt.Appendf(nil, file, "", text, ""))
		if err == nil {
			_, _, err = f.Problem(string(f.From), string(f.To))
		}

		require.ErrorContains(t, err, msg, text)
	}
}
