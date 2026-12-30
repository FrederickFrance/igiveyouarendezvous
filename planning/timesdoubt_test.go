package planning_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A meeting whose own times cannot hold it is never held, and nothing but
// a doubt says so: the search takes the other alternative, or leaves the
// candidate out. Times outside the hours of the day, a stretch shorter
// than the meeting, times that a break cuts in two: each is told, with the
// room there is and the length it takes. Times that hold the meeting are
// not; nor are those that the people alone forbid — a jury that sits when
// this candidate is away sits for the others — nor those that are all on
// closed days.
func TestDoubtsReportAMeetingItsOwnTimesCannotHold(t *testing.T) {
	t.Parallel()

	step := func(times ...planning.Interval) (*planning.Problem, planning.Options) {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Early train"}, {Name: "Late train"}},
			Candidates: []planning.Candidate{{Name: "On the platform", Together: true, Duration: 10 * time.Minute}},
			Requests: []planning.Request{
				{Candidate: 0, Recruiter: 0},
				{Candidate: 0, Recruiter: 1, Choice: 1, Availability: times},
				{Candidate: 0, Recruiter: 2, Choice: 1, Availability: []planning.Interval{{Start: clock(10, 5), End: clock(10, 15)}}},
			},
		}

		return p, planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit}}
	}

	doubts := func(p *planning.Problem, o planning.Options) []string {
		require.NoError(t, p.Validate(o))

		var out []string

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "times given to") {
				out = append(out, d.String())
			}
		}

		return out
	}

	// The hour of the train, as it is: nothing to tell.
	p, o := step(planning.Interval{Start: clock(9, 5), End: clock(9, 15)})
	require.Empty(t, doubts(p, o))

	// Seven o'clock, on a day that starts at eight.
	p, o = step(planning.Interval{Start: clock(7, 0), End: clock(7, 10)})
	require.Equal(t, []string{"On the platform: meets Early train at times given to this meeting that cannot hold it: " +
		"0 min in a row at most within the hours of the day, and it lasts 10 min — it is never held"}, doubts(p, o))

	// Five minutes for a step of ten, twice.
	p, o = step(planning.Interval{Start: clock(9, 5), End: clock(9, 10)}, planning.Interval{Start: clock(9, 20), End: clock(9, 25)})
	require.Equal(t, []string{"On the platform: meets Early train at times given to this meeting that cannot hold it: " +
		"5 min in a row at most within the hours of the day, and it lasts 10 min — it is never held"}, doubts(p, o))

	// Ten minutes, that a break cuts in two.
	p, o = step(planning.Interval{Start: clock(9, 5), End: clock(9, 15)})
	o.Breaks = []planning.Interval{{Start: clock(9, 10), End: clock(9, 12)}}
	require.Equal(t, []string{"On the platform: meets Early train at times given to this meeting that cannot hold it: " +
		"5 min in a row at most within the hours of the day and outside the breaks, and it lasts 10 min — it is never held"}, doubts(p, o))

	// The breaks are those of every day: the second day has them too.
	p, o = step(planning.Interval{Start: planning.DayLength + clock(9, 5), End: planning.DayLength + clock(9, 15)})
	o.Days, o.Breaks = 2, []planning.Interval{{Start: clock(9, 10), End: clock(9, 12)}}
	require.Len(t, doubts(p, o), 1)
	require.Contains(t, doubts(p, o)[0], "5 min in a row at most within the hours of the day and outside the breaks")

	// Given, and none: "none" in a file. Nothing is on an open day: not told.
	p, o = step()
	p.Requests[1].Availability = []planning.Interval{}
	require.Empty(t, doubts(p, o))

	// The candidate is away at the hour of the early train: the people are
	// not counted, and the late train is theirs.
	p, o = step(planning.Interval{Start: clock(9, 5), End: clock(9, 15)})
	p.Candidates[0].Availability = []planning.Interval{{Start: clock(10, 0), End: clock(12, 0)}}
	require.Empty(t, doubts(p, o))

	// The times are on the second day, which is closed: a pattern that does
	// not apply on a day that does not exist is no slip. Open, seven
	// o'clock is before the day starts.
	p, o = step(planning.Interval{Start: planning.DayLength + clock(7, 0), End: planning.DayLength + clock(7, 10)})
	o.Days, o.Closed = 2, []int{1}
	require.Empty(t, doubts(p, o))

	o.Closed = nil
	require.Len(t, doubts(p, o), 1)

	// Times on a closed day and, too short, on an open one: the open day is
	// looked at, whichever comes first.
	short := planning.Interval{Start: clock(9, 5), End: clock(9, 10)}
	for _, closed := range []int{0, 1} {
		open := 1 - closed
		p, o = step(
			planning.Interval{Start: time.Duration(closed)*planning.DayLength + clock(9, 5), End: time.Duration(closed)*planning.DayLength + clock(9, 15)},
			planning.Interval{Start: time.Duration(open)*planning.DayLength + short.Start, End: time.Duration(open)*planning.DayLength + short.End})
		o.Days, o.Closed = 2, []int{closed}
		require.Len(t, doubts(p, o), 1, "day %d closed", closed)
		require.Contains(t, doubts(p, o)[0], "5 min in a row at most", "day %d closed", closed)
	}
}

// The sittings of a panel are times of the same kind, the same for
// everybody the panel hears: a sitting shorter than the defences is told
// once, of the panel and not of each candidate, with whom it was to hear.
// The meetings of another length are told apart, and those the sitting
// holds are not told.
func TestDoubtsReportTheSittingOfAPanelOnce(t *testing.T) {
	t.Parallel()

	sitting := []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}

	jury := func(lengths ...time.Duration) (*planning.Problem, planning.Options) {
		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bruno"}, {Name: "Chloé"}}}

		for c, length := range lengths {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('P' + c)), Duration: length})
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1, With: []int{0, 2}, Availability: sitting})
		}

		return p, planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit}}
	}

	doubts := func(p *planning.Problem, o planning.Options) []string {
		require.NoError(t, p.Validate(o))

		var out []string

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "sit together") || strings.Contains(d.Text, "sits at") || strings.Contains(d.Text, "times given to") {
				out = append(out, d.String())
			}
		}

		return out
	}

	const room = ": 30 min in a row at most within the hours of the day, and "

	// Half an hour for a defence of half an hour: nothing to tell.
	p, o := jury(30*time.Minute, 30*time.Minute)
	require.Empty(t, doubts(p, o))

	p, o = jury(time.Hour)
	require.Equal(t, []string{"Bruno + Ada + Chloé: sit together at times that cannot hold their meeting with P" +
		room + "it lasts 1h — it is never held"}, doubts(p, o))

	p, o = jury(time.Hour, time.Hour)
	require.Equal(t, []string{"Bruno + Ada + Chloé: sit together at times that cannot hold their meetings with P and Q" +
		room + "each lasts 1h — none is ever held"}, doubts(p, o))

	// Five candidates: one the sitting holds, three of an hour, one of
	// three quarters, told apart and in the order of the file.
	p, o = jury(45*time.Minute, time.Hour, 30*time.Minute, time.Hour, time.Hour)
	require.Equal(t, []string{
		"Bruno + Ada + Chloé: sit together at times that cannot hold their meeting with P" + room + "it lasts 45 min — it is never held",
		"Bruno + Ada + Chloé: sit together at times that cannot hold their meetings with Q and 2 others" + room + "each lasts 1h — none is ever held",
	}, doubts(p, o))

	// Another panel, with the same sitting, is another doubt.
	p, o = jury(time.Hour, time.Hour)
	p.Requests[1].With = []int{0}
	require.Equal(t, []string{
		"Bruno + Ada + Chloé: sit together at times that cannot hold their meeting with P" + room + "it lasts 1h — it is never held",
		"Bruno + Ada: sit together at times that cannot hold their meeting with Q" + room + "it lasts 1h — it is never held",
	}, doubts(p, o))

	// A panel is told by the name the file gives it: two juries of the same
	// people are two doubts, each by its name.
	p, o = jury(time.Hour, time.Hour, time.Hour)
	p.Requests[0].PanelName, p.Requests[1].PanelName, p.Requests[2].PanelName = "Jury of Monday", "Jury of Tuesday", "Jury of Monday"
	require.Equal(t, []string{
		"Jury of Monday (Bruno + Ada + Chloé): sits at times that cannot hold its meetings with P and R" + room + "each lasts 1h — none is ever held",
		"Jury of Tuesday (Bruno + Ada + Chloé): sits at times that cannot hold its meeting with Q" + room + "it lasts 1h — it is never held",
	}, doubts(p, o))

	// A panel of one, met by its name, is a panel still: told once, of it,
	// and not of each candidate as the times of a meeting of theirs.
	p, o = jury(time.Hour, time.Hour, time.Hour)
	for r := range p.Requests {
		p.Requests[r].With, p.Requests[r].PanelName = nil, "Morning sitting"
	}

	require.Equal(t, []string{
		"Morning sitting (Bruno): sits at times that cannot hold its meetings with P and 2 others" + room + "each lasts 1h — none is ever held",
	}, doubts(p, o))
}

// A panel met in the one interview of a candidate, with others who have
// times of their own: the sittings and those times are taken together, and
// the two that never meet are told of both, the panel by its name, in
// whatever order the file writes them.
func TestDoubtsTakeTheSittingsOfAPanelWithTheTimesOfAVisit(t *testing.T) {
	t.Parallel()

	visit := func(first, second planning.Request) []string {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Guide"}, {Name: "Ana"}, {Name: "Bea"}},
			Candidates: []planning.Candidate{{Name: "Visit", Together: true, Duration: time.Hour}},
			Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, first, second},
		}
		o := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit}}

		require.NoError(t, p.Validate(o))

		var told []string

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "times given to") || strings.Contains(d.Text, "sit") {
				told = append(told, d.String())
			}
		}

		return told
	}

	guide := planning.Request{Candidate: 0, Recruiter: 1, Availability: []planning.Interval{{Start: clock(14, 0), End: clock(16, 0)}}}
	jury := planning.Request{
		Candidate: 0, Recruiter: 2, With: []int{3}, PanelName: "Jury 1",
		Availability: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
	}

	const text = " in one meeting, at times given to each that are never the same for long enough: " +
		"0 min in a row at most within the hours of the day, and it lasts 1h — it is never held"

	require.Equal(t, []string{"Visit: meets Guide and Jury 1 (Ana + Bea)" + text}, visit(guide, jury))
	require.Equal(t, []string{"Visit: meets Jury 1 (Ana + Bea) and Guide" + text}, visit(jury, guide))

	// The same hours: nothing to tell.
	jury.Availability = guide.Availability
	require.Empty(t, visit(jury, guide))

	// A sitting is compared with the length of the visit it is held in, and
	// not with that of its own part: two hours of sitting for a defence
	// that lasts three because of us.
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us", Duration: 3 * time.Hour}, {Name: "Ana"}, {Name: "Bea"}},
		Candidates: []planning.Candidate{{Name: "Defence", Together: true}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, With: []int{2}, PanelName: "Jury 1", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit},
		Duration: 30 * time.Minute,
	}

	require.NoError(t, p.Validate(o))

	var told []string
	for _, d := range p.Doubts(o) {
		if strings.Contains(d.Text, "sits at") {
			told = append(told, d.String())
		}
	}

	require.Equal(t, []string{"Jury 1 (Ana + Bea): sits at times that cannot hold its meeting with Defence: " +
		"2h in a row at most within the hours of the day, and it lasts 3h — it is never held"}, told)
}

// The length is that of the interview the meeting is held in, and the
// times are those of every meeting it holds. A meeting on its own lasts
// its own length, the entry's before the candidate's. A candidate met by
// everybody at once has one interview, as long as its longest part: a
// train that gives half an hour to a visit that lasts an hour because of
// us, a friend who has an hour for a lunch whose every table takes longer,
// a guide and a driver who each have their hour and never the same one.
func TestDoubtsOfTheTimesOfAMeetingCountItsWholeInterview(t *testing.T) {
	t.Parallel()

	const (
		day   = " in a row at most within the hours of the day, and it lasts "
		never = " — it is never held"
	)

	options := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit}}

	doubts := func(p *planning.Problem, o planning.Options) []string {
		require.NoError(t, p.Validate(o))

		var out []string

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "times given to") {
				out = append(out, d.String())
			}
		}

		return out
	}

	span := func(fromHour, fromMinute, toHour, toMinute int) []planning.Interval {
		return []planning.Interval{{Start: clock(fromHour, fromMinute), End: clock(toHour, toMinute)}}
	}

	// On its own, with no choice: an hour that the times cannot hold.
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}},
		Candidates: []planning.Candidate{{Name: "Zoe", Duration: time.Hour}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0, Availability: span(9, 0, 9, 30)}},
	}
	require.Equal(t, []string{"Zoe: meets Ada at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, options))

	// The length of the entry comes before the candidate's: a quarter of an
	// hour is held, an hour and a half is not, whatever the candidate's.
	p.Requests[0].Duration = 15 * time.Minute
	require.Empty(t, doubts(p, options))

	p.Candidates[0].Duration, p.Requests[0].Duration = 15*time.Minute, 90*time.Minute
	require.Equal(t, []string{"Zoe: meets Ada at times given to this meeting that cannot hold it: 30 min" + day + "1h30" + never}, doubts(p, options))

	// A guest whose times cannot hold the visit never comes.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Friend"}},
		Candidates: []planning.Candidate{{Name: "Visit", Together: true, Duration: time.Hour}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Optional: true, Availability: span(9, 0, 9, 30)},
		},
	}
	require.Equal(t, []string{"Visit: meets Friend at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, options))

	// A guest who would stay a quarter of an hour still joins a visit of an
	// hour, and is there for all of it: half an hour does not hold it.
	p.Requests[1].Duration = 15 * time.Minute
	require.Equal(t, []string{"Visit: meets Friend at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, options))

	// A guest who has an hour, for a lunch that has no length of its own
	// and whose every table takes longer: the lunch is as long as the
	// shortest table, and the guest is never there.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Friend"}, {Name: "Bistro"}, {Name: "Stall"}},
		Candidates: []planning.Candidate{{Name: "Lunch", Together: true}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Optional: true, Availability: span(12, 0, 13, 0)},
			{Candidate: 0, Recruiter: 2, Choice: 1, Duration: 90 * time.Minute},
			{Candidate: 0, Recruiter: 3, Choice: 1, Duration: 75 * time.Minute},
		},
	}
	require.Equal(t, []string{"Lunch: meets Friend at times given to this meeting that cannot hold it: 1h" + day + "1h15" + never}, doubts(p, options))

	// The guest of the afternoon, for a visit whose guide has the morning:
	// the guide's times are no slip, the guest's are never theirs.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Guide"}, {Name: "Friend"}},
		Candidates: []planning.Candidate{{Name: "Visit", Together: true, Duration: time.Hour}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Availability: span(9, 0, 10, 0)},
			{Candidate: 0, Recruiter: 2, Optional: true, Availability: span(14, 0, 15, 0)},
		},
	}
	require.Equal(t, []string{"Visit: meets Friend at times given to this meeting that are never those given to Guide for long enough: " +
		"0 min" + day + "1h" + never}, doubts(p, options))

	// The visit lasts an hour because of us; the train gives half an hour.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us", Duration: time.Hour}, {Name: "Train"}},
		Candidates: []planning.Candidate{{Name: "Platform", Together: true}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Availability: span(9, 0, 9, 30)},
		},
	}

	o := options
	o.Duration = 30 * time.Minute
	require.Equal(t, []string{"Platform: meets Train at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, o))

	// Every table of the lunch takes longer than the hour the friend has;
	// with a table of an hour, the friend's hour holds it.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Friend"}, {Name: "Bistro"}, {Name: "Stall"}},
		Candidates: []planning.Candidate{{Name: "Lunch", Together: true, Duration: time.Hour}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Availability: span(12, 0, 13, 0)},
			{Candidate: 0, Recruiter: 2, Choice: 1, Duration: 90 * time.Minute},
			{Candidate: 0, Recruiter: 3, Choice: 1, Duration: 75 * time.Minute},
		},
	}
	require.Equal(t, []string{"Lunch: meets Friend at times given to this meeting that cannot hold it: 1h" + day + "1h15" + never}, doubts(p, options))

	p.Requests[3].Duration = time.Hour
	require.Empty(t, doubts(p, options))

	// A table that would take ten minutes, and gives half an hour: the lunch
	// with it still lasts the hour of the lunch, which its times do not
	// hold. It is never the one taken.
	p.Requests[1].Availability = nil
	p.Requests[2].Duration, p.Requests[2].Availability = 10*time.Minute, span(12, 0, 12, 30)
	require.Equal(t, []string{"Lunch: meets Bistro at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, options))

	// A guide in the morning and a driver in the afternoon, for one visit:
	// each has the hour, never the same one. Told once, of both.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Guide"}, {Name: "Driver"}, {Name: "Cook"}},
		Candidates: []planning.Candidate{{Name: "Visit", Together: true, Duration: time.Hour}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Availability: span(9, 0, 10, 0)},
			{Candidate: 0, Recruiter: 2, Availability: span(14, 0, 15, 0)},
		},
	}
	require.Equal(t, []string{"Visit: meets Guide and Driver in one meeting, at times given to each that are never the same for long enough: " +
		"0 min" + day + "1h" + never}, doubts(p, options))

	// Half an hour in common is still not the hour.
	p.Requests[2].Availability = span(9, 30, 10, 30)
	require.Equal(t, []string{"Visit: meets Guide and Driver in one meeting, at times given to each that are never the same for long enough: " +
		"30 min" + day + "1h" + never}, doubts(p, options))

	// The same hour: nothing to tell. Not met together, each has its own
	// interview, and the two hours need not be the same.
	p.Requests[2].Availability = span(9, 0, 10, 0)
	require.Empty(t, doubts(p, options))

	// The same hour of the second day, or of the day after a closed one:
	// the times are taken together on every day, and nothing is told.
	later := options
	later.Days = 3

	for _, day := range []int{1, 2} {
		at := []planning.Interval{{Start: time.Duration(day)*planning.DayLength + clock(9, 0), End: time.Duration(day)*planning.DayLength + clock(10, 0)}}
		p.Requests[1].Availability, p.Requests[2].Availability = at, at
		later.Closed = []int{day - 1}
		require.Empty(t, doubts(p, later), "day %d", day)
	}

	// Three who each have the hour, and never the same: told once, of all
	// three.
	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 3, Availability: span(16, 0, 17, 0)})
	p.Requests[1].Availability, p.Requests[2].Availability = span(9, 0, 10, 0), span(14, 0, 15, 0)
	require.Equal(t, []string{"Visit: meets Guide, Driver and Cook in one meeting, at times given to each that are never the same for long enough: " +
		"0 min" + day + "1h" + never}, doubts(p, options))

	p.Requests = p.Requests[:3]
	p.Requests[2].Availability = span(9, 0, 10, 0)

	p.Requests[2].Availability = span(14, 0, 15, 0)
	p.Candidates[0].Together = false
	require.Empty(t, doubts(p, options))

	// One that cannot hold the visit alone is told for itself, and is not
	// held against the other.
	p.Candidates[0].Together = true
	p.Requests[2].Availability = span(14, 0, 14, 30)
	require.Equal(t, []string{"Visit: meets Driver at times given to this meeting that cannot hold it: 30 min" + day + "1h" + never}, doubts(p, options))

	// An alternative whose times are never those of a part that is always
	// held: the cook of the morning, for a visit whose driver has the
	// afternoon. The other cook has no times, and is the one taken.
	p.Requests[2].Availability = span(14, 0, 15, 0)
	p.Requests[1].Choice, p.Requests[1].Availability = 1, span(9, 0, 10, 0)
	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 3, Choice: 1})
	require.Equal(t, []string{"Visit: meets Guide at times given to this meeting that are never those given to Driver for long enough: " +
		"0 min" + day + "1h" + never}, doubts(p, options))

	// When the parts that are always held never meet, that is what is told:
	// the alternative is not blamed for it as well.
	p.Requests[0].Availability = span(16, 0, 17, 0)
	require.Equal(t, []string{"Visit: meets Us and Driver in one meeting, at times given to each that are never the same for long enough: " +
		"0 min" + day + "1h" + never}, doubts(p, options))
}

// The meeting of an organisation is one line of the file, copied to each
// of its delegates: its times are told once, of the organisation, and not
// of each delegate.
func TestDoubtsReportTheTimesOfAMeetingOfAnOrganisationOnce(t *testing.T) {
	t.Parallel()

	short := []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Rose"}, {Name: "Victor"}, {Name: "Wanda"}},
		Candidates:    []planning.Candidate{{Name: "Alice", Duration: time.Hour}, {Name: "Bruno", Duration: time.Hour}, {Name: "Chloe", Duration: time.Hour}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1, 2}}},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 1},
			planning.Request{Candidate: c, Recruiter: 0, Shared: 1, Availability: short},
			planning.Request{Candidate: c, Recruiter: 2, Shared: 2, Availability: short})
	}

	o := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(19, 0)}}, MaxGap: planning.Gap{Duration: planning.NoLimit}}
	require.NoError(t, p.Validate(o))

	var told []string

	for _, d := range p.Doubts(o) {
		if strings.Contains(d.Text, "times given to") {
			told = append(told, d.String())
		}
	}

	const text = " at times given to this meeting that cannot hold it: 30 min in a row at most within the hours of the day, and it lasts 1h — it is never held"

	require.Equal(t, []string{"Acme: meets Rose" + text, "Acme: meets Wanda" + text}, told)

	// The meeting is held when one delegate holds their copy: with a
	// delegate whose meetings last half an hour, the half hour of Rose and
	// of Wanda holds it, and nothing is told. Twenty minutes hold nobody's:
	// told with the length of the shortest, whoever comes first.
	doubts := func() []string {
		var told []string

		require.NoError(t, p.Validate(o))

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "times given to") {
				told = append(told, d.String())
			}
		}

		return told
	}

	p.Candidates[2].Duration = 30 * time.Minute
	require.Empty(t, doubts())

	for r := range p.Requests {
		if p.Requests[r].Shared == 1 {
			p.Requests[r].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 20)}}
		}
	}

	require.Equal(t, []string{"Acme: meets Rose at times given to this meeting that cannot hold it: 20 min in a row at most " +
		"within the hours of the day, and it lasts 30 min — it is never held"}, doubts())

	// The alternatives of a choice of the organisation are one meeting of
	// it, and each is told for itself: Wanda, whose twenty minutes hold
	// nobody's copy, and not Rose, when hers hold one.
	for r := range p.Requests {
		switch req := &p.Requests[r]; req.Shared {
		case 1:
			req.Choice, req.Availability = 1, short
		case 2:
			req.Shared, req.Choice = 1, 1
			req.Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 20)}}
		}
	}

	require.Equal(t, []string{"Acme: meets Wanda at times given to this meeting that cannot hold it: 20 min in a row at most " +
		"within the hours of the day, and it lasts 30 min — it is never held"}, doubts())
}

// The members of a panel written as a list hold one interview: their times,
// each long enough and never the same, are told once, as those of a visit
// are, and so is a member whose times are too short for the longest of
// them. With no panel, or with one who may be left out, there are two
// interviews, or one without them, and nothing to tell.
func TestDoubtsTakeTheTimesOfThePanelTogether(t *testing.T) {
	t.Parallel()

	at := func(from, to int) []planning.Interval {
		return []planning.Interval{{Start: time.Duration(from) * time.Hour, End: time.Duration(to) * time.Hour}}
	}

	doubts := func(change func(p *planning.Problem)) []string {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Ed"}, {Name: "Flo"}, {Name: "Guy"}},
			Candidates: []planning.Candidate{{Name: "Zoe", Duration: time.Hour}},
			Panels:     [][]int{{0, 1}},
			Requests: []planning.Request{
				{Candidate: 0, Recruiter: 0, Availability: at(9, 10)},
				{Candidate: 0, Recruiter: 1, Availability: at(14, 15)},
				{Candidate: 0, Recruiter: 2, Availability: at(16, 17)},
			},
		}
		o := planning.Options{Day: at(8, 19), MaxGap: planning.Gap{Duration: planning.NoLimit}}

		change(p)
		require.NoError(t, p.Validate(o))

		var told []string

		for _, d := range p.Doubts(o) {
			if strings.Contains(d.Text, "times given to") {
				told = append(told, d.String())
			}
		}

		return told
	}

	const end = " in a row at most within the hours of the day, and it lasts "

	require.Equal(t, []string{"Zoe: meets Ed and Flo in one meeting, at times given to each that are never the same for long enough: 0 min" +
		end + "1h — it is never held"}, doubts(func(*planning.Problem) {}))
	require.Equal(t, []string{"Zoe: meets Ed at times given to this meeting that cannot hold it: 1h" + end + "2h — it is never held"},
		doubts(func(p *planning.Problem) { p.Requests[1].Duration, p.Requests[1].Availability = 2*time.Hour, nil }))
	require.Empty(t, doubts(func(p *planning.Problem) { p.Requests[1].Availability = at(9, 10) }), "the same hour")
	require.Empty(t, doubts(func(p *planning.Problem) { p.Panels = nil }), "two interviews")
	require.Empty(t, doubts(func(p *planning.Problem) { p.Requests[1].Optional = true }), "Ed alone")
	require.Empty(t, doubts(func(p *planning.Problem) {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Hal"})
		p.Panels = [][]int{{0, 1}, {2, 3}}
		p.Requests[1].Availability = at(9, 10)
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 3, Availability: at(16, 17)})
	}), "two panels, each at an hour of its own")
}
