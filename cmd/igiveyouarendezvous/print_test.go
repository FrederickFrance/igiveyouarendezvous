package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The end of the days reads as a time of day: one day, or the average of
// several.
func TestDayEndText(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "R"}}, Candidates: []planning.Candidate{{Name: "A"}, {Name: "B"}}}
	at := func(day, hour int) planning.Interview {
		start := time.Duration(day)*planning.DayLength + time.Duration(hour)*time.Hour
		return planning.Interview{Recruiters: []int{0}, Start: start, End: start + time.Hour}
	}

	oneDay := &planning.Schedule{Interviews: []planning.Interview{at(0, 9), at(0, 17)}}
	require.Equal(t, "ends at 18:00", scoreText(p, oneDay, period{}, planning.Score{Objective: planning.MinDayEnds, Value: 18 * 60}))

	twoDays := &planning.Schedule{Interviews: []planning.Interview{at(0, 9), at(1, 15)}}
	require.Equal(t, "average end 13:00, over 2 days",
		scoreText(p, twoDays, period{}, planning.Score{Objective: planning.MinDayEnds, Value: 10*60 + 16*60}))

	require.Equal(t, "0", scoreText(p, &planning.Schedule{}, period{}, planning.Score{Objective: planning.MinDayEnds}))

	require.Equal(t, "day-end 18:00, day-end 1560", progressText([]planning.Score{
		{Objective: planning.MinDayEnds, Value: 18 * 60}, {Objective: planning.MinDayEnds, Value: 26 * 60},
	}), "a time of day for one day; the sum of several days as it is")
}

// The ends of the candidates' days are times of day too, added over the
// candidates and the days they come: the schedule says when they leave on
// average, and the progress gives minutes.
func TestCandidatesDayEndText(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "X"}}, Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}}}
	at := func(candidate, day, hour int) planning.Interview {
		start := time.Duration(day)*planning.DayLength + time.Duration(hour)*time.Hour
		return planning.Interview{Candidate: candidate, Recruiters: []int{0}, Start: start, End: start + time.Hour}
	}

	// a is through at twelve and b at ten.
	oneDay := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, 9), at(0, 0, 11), at(1, 0, 9)}}
	require.Equal(t, "leave at 11:00 on average",
		scoreText(p, oneDay, period{}, planning.Score{Objective: planning.MinCandidateDayEnds, Value: 12*60 + 10*60}))

	// a comes twice, and leaves at ten then at fourteen; b at eleven. The
	// mornings and the afternoon each get their own average.
	twoDays := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, 9), at(0, 1, 13), at(1, 1, 10)}}
	require.Equal(t, "leave at 11:40 on average (morning 10:30, afternoon 14:00)",
		scoreText(p, twoDays, period{}, planning.Score{Objective: planning.MinCandidateDayEnds, Value: 10*60 + 14*60 + 11*60}))

	require.Equal(t, "0", scoreText(p, &planning.Schedule{}, period{}, planning.Score{Objective: planning.MinCandidateDayEnds}))

	require.Equal(t, "minutes", scoreUnit(planning.MinCandidateDayEnds))
	require.Equal(t, "min", scoreDirection(planning.MinCandidateDayEnds))
	require.Equal(t, "minutes", scoreUnit(planning.MinCandidateStays))
	require.Equal(t, "min", scoreDirection(planning.MinCandidateStays))
}

// The free time inside the recruiters' days is a time like their span: it
// is written in hours, and told as minutes to whoever reads the progress.
func TestTheIdleTimeOfTheRecruitersIsWrittenAsATime(t *testing.T) {
	t.Parallel()

	for _, obj := range []planning.Objective{
		planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax,
	} {
		for value, want := range map[int]string{0: "0 min", 45: "45 min", 60: "1h00", 630: "10h30"} {
			require.Equal(t, want,
				scoreText(&planning.Problem{}, &planning.Schedule{}, period{}, planning.Score{Objective: obj, Value: value}), obj)
		}

		require.Equal(t, "minutes", scoreUnit(obj), obj)
		require.Equal(t, "min", scoreDirection(obj), obj)
	}

	// The breaks are counted, however long each one is.
	for _, obj := range []planning.Objective{planning.MinRecruiterBreaks, planning.MinCandidateBreaks} {
		require.Equal(t, "3", scoreText(&planning.Problem{}, &planning.Schedule{}, period{}, planning.Score{Objective: obj, Value: 3}), obj)
		require.Equal(t, "count", scoreUnit(obj), obj)
	}
}

// A meeting impossible only because it is held with an absent person, at
// once or in a panel, is explained by the absence alone.
func TestImpossibleWithAbsentPeople(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Host"}, {Name: "Guest"}, {Name: "J1"}, {Name: "J2"}, {Name: "R"}},
		Candidates: []planning.Candidate{{Name: "Show", Together: true}, {Name: "A"}, {Name: "B"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, // the show, with the absent guest
			{Candidate: 1, Recruiter: 2}, {Candidate: 1, Recruiter: 3}, // A and the panel, J1 absent
			{Candidate: 2, Recruiter: 4}, // B never free with R
		},
		Panels: [][]int{{2, 3}},
	}
	s := &planning.Schedule{Impossible: []int{0, 1, 2, 3, 4}}
	s.Absent.Recruiters = []int{1, 2}

	var b strings.Builder
	printImpossible(&b, p, s)
	require.Equal(t, "\nImpossible, available at no time of the period: Guest, J1\nImpossible, never free together long enough: B (R)\n", b.String())
}

// In meetings, a recruiter is named once, and a meeting with an absent
// person is explained by the absence alone.
func TestImpossibleMeetings(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Host"}, {Name: "Camera"}, {Name: "Guest"}},
		Candidates: []planning.Candidate{{Name: "Episode"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1},
			{Candidate: 0, Recruiter: 0, Meeting: 2}, {Candidate: 0, Recruiter: 1, Meeting: 2},
			{Candidate: 0, Recruiter: 0, Meeting: 3}, {Candidate: 0, Recruiter: 2, Meeting: 3},
		},
	}

	var b strings.Builder
	printImpossible(&b, p, &planning.Schedule{Impossible: []int{0, 1, 2, 3}})
	require.Equal(t, "\nImpossible, never free together long enough: Episode (Host, Camera)\n", b.String())

	s := &planning.Schedule{Impossible: []int{4, 5}}
	s.Absent.Recruiters = []int{2}

	b.Reset()
	printImpossible(&b, p, s)
	require.Equal(t, "\nImpossible, available at no time of the period: Guest\n", b.String())
}

// A meeting may be impossible for a journey alone, from where a recruiter
// starts the day or to where they end it, the hours meeting well enough:
// said apart, with the keys to look at, and not as hours that never meet.
// The schedule tells which (Schedule.OutOfReach), meeting by meeting: the
// museum is out of reach with the group and its hours never meet those of
// the guide, so it is on both lines, each with its own.
func TestImpossibleMeetingsOutOfReachOfWhereTheDayStarts(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Us", Bases: &planning.Bases{StartsAt: []string{"Hotel"}}},
			{Name: "Guide"},
		},
		Candidates: []planning.Candidate{{Name: "Museum", Place: "Museum"}, {Name: "Walk"}, {Name: "Castle", Place: "Castle"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 1}, {Candidate: 0, Recruiter: 1},
		},
	}

	var b strings.Builder
	printImpossible(&b, p, &planning.Schedule{Impossible: []int{0, 1, 2, 3}, OutOfReach: []int{0}})
	require.Equal(t, "\nImpossible, never free together long enough: Walk (Us), Castle (Guide), Museum (Guide)\n"+
		"Impossible, never free together long enough once the journey from where the day starts, or to where it "+
		"ends, is counted (starts-at, ends-at): Museum (Us)\n", b.String())

	b.Reset()
	printImpossible(&b, p, &planning.Schedule{Impossible: []int{0}, OutOfReach: []int{0}})
	require.Equal(t, "\nImpossible, never free together long enough once the journey from where the day starts, or "+
		"to where it ends, is counted (starts-at, ends-at): Museum (Us)\n", b.String())

	// A place and a recruiter who starts somewhere do not make a journey
	// the reason: the schedule says it, or the hours are.
	b.Reset()
	printImpossible(&b, p, &planning.Schedule{Impossible: []int{0}})
	require.Equal(t, "\nImpossible, never free together long enough: Museum (Us)\n", b.String())
}

// The program says which, from a file to its output. The defence is held
// before one of two juries, each in its room, half an hour from the inn
// where one member of each wakes up, and the candidate is free from nine
// to ten: the journey of the second member, who is not the one the meeting
// is named after, is all that forbids it. The breakfast is at the inn
// itself, in hours that never meet: no journey is to blame.
//
// Both were once on the wrong line: the program looked for a place and at
// the first recruiter of the meeting, and at the place of the candidate
// when an alternative has its own.
func TestTheProgramSaysWhichMeetingsAJourneyAloneForbids(t *testing.T) {
	t.Parallel()

	problem := `from: 2027-12-13
day: 09:00-18:00
duration: 1h
travel:
  journeys:
    - [Inn, Museum, 30m]
    - [Inn, Castle, 30m]
    - [Museum, Castle, 30m]
panels:
  Jury A: {members: [Lead, Second], place: Museum}
  Jury B: {members: [Lead, Third], place: Castle}
recruiters:
  Lead:
  Second:
    starts-at: Inn
  Third:
    starts-at: Inn
  Us:
    starts-at: Inn
    availability: 14:00-18:00
candidates:
  Defence:
    meet: {Jury A: {choice: jury}, Jury B: {choice: jury}}
    availability: 09:00-10:00
  Breakfast:
    meet: [Us]
    place: Inn
    availability: 09:00-10:00
`

	var out, notes bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-seed", "1", "-iterations", "300", "-"}, strings.NewReader(problem), &out, &notes))
	require.Contains(t, out.String(), "\nImpossible, never free together long enough: Breakfast (Us)\n")
	require.Contains(t, out.String(), "\n"+impossibleFar+" Defence (Lead + Second, Lead + Third)\n")
}

// The warning has to show even when every meeting is planned: that is
// exactly when a journey that does not hold goes unnoticed.
func TestShortcutsAreReportedEvenWhenAllIsPlanned(t *testing.T) {
	t.Parallel()

	problem := `travel:
  default: 12m
  journeys:
    - [Ici, Loin, 72h]
    - [Ailleurs, Autre, 15m]
recruiters:
  R1:
candidates:
  A: {meet: [R1], place: Ici}
  B: {meet: [R1], place: Loin}
`

	var out, notes bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-timeout", "2s", "-patience", "200ms", "-"},
		strings.NewReader(problem), &out, &notes))

	require.Contains(t, out.String(), "All meetings are planned.")
	require.Contains(t, out.String(),
		"Journey shortened by a way through other places: Ici to Loin, 72h00 given, 24 min through other places.")
}

// Of a choice held, the alternatives that could never be held are no
// loss: they are not reported. Of a choice not held, they are, a whole jury
// by all its names.
func TestImpossibleAlternativesOfAChoiceHeld(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana"}, {Name: "Bea"}, {Name: "Cal"}, {Name: "Dan"}},
		Candidates: []planning.Candidate{{Name: "Student"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, With: []int{1}, Choice: 1},
			{Candidate: 0, Recruiter: 2, With: []int{3}, Choice: 1},
		},
	}

	var b strings.Builder
	printImpossible(&b, p, &planning.Schedule{
		Interviews: []planning.Interview{{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0}}},
		Impossible: []int{1},
	})
	require.Empty(t, b.String())

	b.Reset()
	printImpossible(&b, p, &planning.Schedule{Impossible: []int{1}})
	require.Equal(t, "\nImpossible, never free together long enough: Student (Cal + Dan)\n", b.String())
}

// The place shown is that of the alternative held, when it has one: the
// room of the jury chosen, not the candidate's.
func TestThePlaceShownIsThatOfTheAlternativeHeld(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana"}, {Name: "Bea"}},
		Candidates: []planning.Candidate{{Name: "Student", Place: "Hall"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Place: "Room A"},
			{Candidate: 0, Recruiter: 1, Choice: 1},
		},
	}

	require.Equal(t, "Room A", p.PlaceOf(planning.Interview{Candidate: 0, Requests: []int{0}}))
	require.Equal(t, "Hall", p.PlaceOf(planning.Interview{Candidate: 0, Requests: []int{1}}))
}

// The candidates of the mornings and those of the afternoons leave at very
// different times: the average of both says little, so each half-day gets
// its own when both come, a candidate counting in the half-day of their
// first interview. The morning ends where the longest break starts, at
// noon without breaks.
func TestCandidatesDayEndByHalfDay(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "X"}}, Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}, {Name: "c"}}}
	at := func(candidate int, hour, minute int) planning.Interview {
		start := time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute
		return planning.Interview{Candidate: candidate, Recruiters: []int{0}, Start: start, End: start + time.Hour}
	}

	// a leaves at ten and b at half past eleven, c at four.
	s := &planning.Schedule{Interviews: []planning.Interview{at(0, 9, 0), at(1, 10, 30), at(2, 15, 0)}}
	sc := planning.Score{Objective: planning.MinCandidateDayEnds, Value: 10*60 + 11*60 + 30 + 16*60}
	require.Equal(t, "leave at 12:30 on average (morning 10:45, afternoon 16:00)", scoreText(p, s, period{}, sc))

	// With a break from eleven to half past one, b starts in the morning
	// still; with one from ten, b is of the afternoon.
	require.Equal(t, "leave at 12:30 on average (morning 10:45, afternoon 16:00)", scoreText(p, s, period{morningEnd: 11 * time.Hour}, sc))
	require.Equal(t, "leave at 12:30 on average (morning 10:00, afternoon 13:45)", scoreText(p, s, period{morningEnd: 10 * time.Hour}, sc))

	// Only mornings: the average says it all.
	s = &planning.Schedule{Interviews: []planning.Interview{at(0, 9, 0), at(1, 10, 30)}}
	sc.Value = 10*60 + 11*60 + 30
	require.Equal(t, "leave at 10:45 on average", scoreText(p, s, period{}, sc))
}

// The stays are minutes added over the candidates and the days they come:
// the schedule says how long they stay on average.
func TestCandidatesStayText(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "X"}}, Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}}}
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour},
		{Candidate: 1, Recruiters: []int{0}, Start: 14 * time.Hour, End: 15 * time.Hour},
	}}

	require.Equal(t, "stay 1h30 on average", scoreText(p, s, period{}, planning.Score{Objective: planning.MinCandidateStays, Value: 60 + 120}))
	require.Equal(t, "stay 45 min on average", scoreText(p, s, period{}, planning.Score{Objective: planning.MinCandidateStays, Value: 90}))
	require.Equal(t, "0", scoreText(p, &planning.Schedule{}, period{}, planning.Score{Objective: planning.MinCandidateStays}))
}
