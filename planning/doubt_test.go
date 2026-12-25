package planning_test

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// pinned returns a problem with one candidate of one hour, free for exactly
// that hour: the shape of an appointment that is already fixed.
func pinned(t *testing.T, required bool) (*planning.Problem, planning.Options) {
	t.Helper()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Platform"}},
		Candidates: []planning.Candidate{{
			Name:         "Train to the next town",
			Together:     true,
			Required:     required,
			Duration:     time.Hour,
			Availability: []planning.Interval{{Start: clock(9, 10), End: clock(10, 10)}},
		}},
		Requests: []planning.Request{{Candidate: 0, Recruiter: 0}},
	}

	return p, planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(20, 0)}}}
}

// A window of exactly the right length is a slip of the pen on an ordinary
// candidate — the file copies a schedule back instead of asking for one —
// and the point on a required candidate: the train leaves at 09:10 whatever
// the search would prefer.
func TestDoubtsLeaveAPinnedRequiredCandidateAlone(t *testing.T) {
	t.Parallel()

	p, o := pinned(t, false)
	require.NoError(t, p.Validate(o))

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Equal(t, "Train to the next town", doubts[0].About)
	require.Contains(t, doubts[0].Text, "leaves the search nothing to choose")

	p, o = pinned(t, true)
	require.NoError(t, p.Validate(o))
	require.Empty(t, p.Doubts(o))
}

// A candidate who can never be served is reported whether they are required
// or not: required says the day falls apart without them, which makes an
// impossible window worse and not better.
func TestDoubtsReportARequiredCandidateWithoutRoom(t *testing.T) {
	t.Parallel()

	p, o := pinned(t, true)
	p.Candidates[0].Availability = []planning.Interval{{Start: clock(9, 10), End: clock(9, 40)}}
	require.NoError(t, p.Validate(o))

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Contains(t, doubts[0].Text, "they cannot be served at all")
}

// A guest is invited for the meetings held, for the time spent with them,
// or for the shares, and for nothing else: without any of these objectives
// no guest ever comes, and the file that says "optional" plans as if the
// word were not there. It is said once, with the first of them, and not at
// all when the objective is there or when nobody is optional.
func TestDoubtsReportGuestsNothingPaysFor(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}, {Name: "Cathedral"}, {Name: "Friend"}},
		Candidates: []planning.Candidate{
			{Name: "The cathedral", Together: true, Duration: time.Hour},
			{Name: "A drink", Duration: time.Hour},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1},
			{Candidate: 0, Recruiter: 2, Optional: true},
			{Candidate: 1, Recruiter: 2, Optional: true},
		},
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(18, 0)}},
		Objectives: []planning.Objective{planning.MaxPriorities, planning.MinRecruiterSpan, planning.MinDayEnds},
	}

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Equal(t, "objectives", doubts[0].About)
	require.Equal(t, `2 optional meetings (the first: The cathedral with Friend) and nothing to hold them for: `+
		`a guest costs their time like anybody, and only "meetings", "guest-time" and "fair-share" count them, `+
		`and "recruiter-fair-share" a guest asked by name — add one of them to the objectives, before those `+
		`on the recruiters' time, or the guests all stay at home`,
		doubts[0].Text)

	// With the meetings among the objectives, wherever they rank, the
	// guests' time, or a share: a guest held is a larger share of what the
	// candidate asked for, and of what was asked of the recruiter.
	objectives := o.Objectives
	for _, obj := range []planning.Objective{planning.MaxMeetings, planning.MaxGuestTime, planning.MaxFairShare,
		planning.MaxRecruiterFairShare} {
		o.Objectives = append(slices.Clone(objectives), obj)
		require.Empty(t, p.Doubts(o), obj)
	}

	// The recruiters' share counts the guests asked by name, not those of a
	// choice, asked of whichever comes.
	p.Requests[3].Choice, p.Requests[3].Meeting = 1, 1
	p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: 1, Optional: true, Choice: 1, Meeting: 1})
	o.Objectives = append(slices.Clone(objectives), planning.MaxRecruiterFairShare)
	doubts = p.Doubts(o)
	require.Len(t, doubts, 1)
	require.True(t, strings.HasPrefix(doubts[0].Text, "2 optional meetings (the first: A drink with Friend)"), doubts[0].Text)

	p.Requests = p.Requests[:4]
	p.Requests[3].Choice, p.Requests[3].Meeting = 0, 0

	// With the objectives of the program, which count the meetings.
	o.Objectives = nil
	require.Empty(t, p.Doubts(o))

	// Without a guest: the friend is needed, at the cathedral and for the
	// drink.
	o.Objectives = []planning.Objective{planning.MaxPriorities}
	p.Requests[2].Optional, p.Requests[3].Optional = false, false
	require.Empty(t, p.Doubts(o))
}

// The gaps of the candidates the grid does not hold (Piper Halliwell): a
// step written in the file keeps its grid, and -check says what a pause or
// a longest wait loses on it; without a step the grid divides the pause,
// and a longest wait cut by a minute or two is no news.
func TestDoubtsReportTheGapsTheGridDoesNotHold(t *testing.T) {
	t.Parallel()

	p := table(t, "| | Ada | Bo |\n| Cy | X | X |\n")
	morning := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}
	gap := func(d time.Duration) planning.Gap { return planning.Gap{Duration: d} }

	for _, tc := range []struct {
		name string
		o    planning.Options
		want []planning.Doubt
	}{{
		name: "a written step and a pause of two minutes",
		o:    planning.Options{Day: morning, Duration: 10 * time.Minute, Step: 10 * time.Minute, MinGap: gap(2 * time.Minute), MaxGap: gap(planning.NoLimit)},
		want: []planning.Doubt{{About: "min-gap", Text: "2 min is not a multiple of the step, 10 min: two interviews " +
			"of a candidate are then 10 min apart at least, not 2 min — leave the step out, or write one that divides both, such as 2 min"}},
	}, {
		name: "a written step and a longest wait of 25 minutes",
		o:    planning.Options{Day: morning, Duration: 10 * time.Minute, Step: 10 * time.Minute, MaxGap: gap(25 * time.Minute)},
		want: []planning.Doubt{{About: "max-gap", Text: "25 min is not a multiple of the step, 10 min: a candidate " +
			"waits 20 min at most between two interviews, not up to 25 min — write a step that divides both, such as 5 min"}},
	}, {
		name: "a longest wait shorter than the grid",
		o:    planning.Options{Day: morning, Duration: 30 * time.Minute, MaxGap: gap(20 * time.Minute)},
		want: []planning.Doubt{{About: "max-gap", Text: "20 min is not a multiple of the step, 30 min: a candidate " +
			"has their interviews one after the other, with no wait at all, not up to 20 min — write a step that divides both, such as 10 min"}},
	}, {
		name: "the grid divides the pause",
		o:    planning.Options{Day: morning, Duration: 10 * time.Minute, MinGap: gap(2 * time.Minute), MaxGap: gap(25 * time.Minute)},
	}, {
		name: "a pause in days",
		o:    planning.Options{Day: morning, Duration: 10 * time.Minute, Step: 10 * time.Minute, MinGap: planning.Gap{Days: 1}, MaxGap: gap(planning.NoLimit)},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got []planning.Doubt

			for _, d := range p.Doubts(tc.o) {
				if d.About == "min-gap" || d.About == "max-gap" {
					got = append(got, d)
				}
			}

			require.Equal(t, tc.want, got)
		})
	}
}

// The step a doubt of the maximum gap proposes holds it: written, the
// doubt is gone, and the search uses the gap. In the problem a deep run
// drew (see halfHourBest), where every interview lasts an hour and the
// candidates wait 30 minutes at most, the schedule is 30 minutes shorter
// with the step of 30 minutes the doubt names than on the grid of an hour.
func TestTheStepADoubtProposesHoldsTheMaximumGap(t *testing.T) {
	t.Parallel()

	gapDoubts := func(p *planning.Problem, o planning.Options) []planning.Doubt {
		var got []planning.Doubt

		for _, d := range p.Doubts(o) {
			if d.About == "max-gap" {
				got = append(got, d)
			}
		}

		return got
	}

	p, o := halfHourBest()
	require.Equal(t, []planning.Doubt{{About: "max-gap", Text: "30 min is not a multiple of the step, 1h: a candidate " +
		"has their interviews one after the other, with no wait at all, not up to 30 min — write a step that divides both, such as 30 min"}},
		gapDoubts(p, o))

	coarse, err := search(t.Context(), p, o)
	require.NoError(t, err)

	o.Step = 30 * time.Minute
	require.Empty(t, gapDoubts(p, o))

	fine, err := search(t.Context(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, fine))

	span := func(s *planning.Schedule) int {
		for _, sc := range s.Scores {
			if sc.Objective == planning.MinSpan {
				return sc.Value
			}
		}

		t.Fatal("no span among the scores")

		return 0
	}
	require.Equal(t, 180, span(coarse))
	require.Equal(t, 150, span(fine))

	// The other steps the doubts name, written: no doubt left either.
	q := table(t, "| | Ada | Bo |\n| Cy | X | X |\n")
	morning := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}

	for _, c := range []struct{ length, gap, step time.Duration }{
		{10 * time.Minute, 25 * time.Minute, 5 * time.Minute},
		{30 * time.Minute, 20 * time.Minute, 10 * time.Minute},
	} {
		require.Empty(t, gapDoubts(q, planning.Options{Day: morning, Duration: c.length, Step: c.step, MaxGap: planning.Gap{Duration: c.gap}}))
	}
}

// The step a doubt of the grid names is one to write as it is read: read
// from the text and written, it leaves no doubt of the grid, the search
// takes it, and it is the same in the two doubts of a file — a step that
// held the minimum gap and not the maximum one answered one doubt and left
// the other.
func TestTheStepADoubtNamesAnswersEveryDoubtOfTheGrid(t *testing.T) {
	t.Parallel()

	named := regexp.MustCompile(`such as (?:(\d+)h)?(?:(\d+)(?: min)?)?$`)

	read := func(text string) time.Duration {
		m := named.FindStringSubmatch(text)
		require.NotNil(t, m, text)

		hours, _ := strconv.Atoi(m[1])
		minutes, _ := strconv.Atoi(m[2])

		return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	}

	ofTheGrid := func(p *planning.Problem, o planning.Options) []planning.Doubt {
		var got []planning.Doubt

		for _, d := range p.Doubts(o) {
			if d.About == "max-gap" || d.About == "min-gap" {
				got = append(got, d)
			}
		}

		return got
	}

	p := table(t, "| | Ada | Bo |\n| Cy | X | X |\n")
	morning := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}

	for _, c := range []struct {
		length, step, low, high, want time.Duration
		doubts                        int
	}{
		{20 * time.Minute, 20 * time.Minute, 0, 25 * time.Minute, 5 * time.Minute, 1},
		{30 * time.Minute, 30 * time.Minute, 0, 20 * time.Minute, 10 * time.Minute, 1},
		{30 * time.Minute, 30 * time.Minute, 20 * time.Minute, time.Hour, 10 * time.Minute, 1},
		{30 * time.Minute, 30 * time.Minute, 20 * time.Minute, 45 * time.Minute, 5 * time.Minute, 2},
		{time.Hour, time.Hour, 45 * time.Minute, 90 * time.Minute, 15 * time.Minute, 2},
		{time.Hour, 0, 0, 30 * time.Minute, 30 * time.Minute, 1},
	} {
		o := planning.Options{Day: morning, Duration: c.length, Step: c.step}
		o.MinGap.Duration, o.MaxGap.Duration = c.low, c.high

		doubts := ofTheGrid(p, o)
		require.Len(t, doubts, c.doubts, "%+v", c)

		for _, d := range doubts {
			require.Equal(t, c.want, read(d.Text), d.Text)
		}

		if c.doubts == 2 {
			require.Contains(t, doubts[0].Text, "write one that divides it and the maximum gap, such as")
			require.Contains(t, doubts[1].Text, "write a step that divides it and the minimum gap, such as")
		}

		o.Step = c.want
		require.Empty(t, ofTheGrid(p, o), "%+v, with the step named", c)

		sched, err := search(t.Context(), p, o)
		require.NoError(t, err, "%+v, with the step named", c)
		require.NoError(t, planning.Check(p, o, sched))
	}
}

// Two gaps have no step to name, and the doubt says so rather than name
// one that does nothing or that the search refuses. A gap that is no whole
// number of minutes, when every step is one: the doubt named the step of
// the file, 30 min for a gap of 30m30s, and stayed. And a step so fine,
// over a long period, that the search takes no such grid: it named 5 min
// over eight months, which ended on "time slots".
func TestADoubtOfTheGridNamesNoStepTheSearchRefuses(t *testing.T) {
	t.Parallel()

	p := table(t, "| | Ada | Bo |\n| Cy | X | X |\n")
	morning := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}

	texts := func(o planning.Options) []string {
		var got []string

		for _, d := range p.Doubts(o) {
			if d.About == "max-gap" || d.About == "min-gap" {
				got = append(got, d.String())
			}
		}

		return got
	}

	o := planning.Options{Day: morning, Duration: 30 * time.Minute, Step: 30 * time.Minute}
	o.MaxGap.Duration = 30*time.Minute + 30*time.Second
	require.Equal(t, []string{"max-gap: 30m30s is not a multiple of the step, 30 min: a candidate waits 30 min at most " +
		"between two interviews, not up to 30m30s — write the gap in whole minutes: a step is a whole number of " +
		"minutes, and none holds 30m30s"}, texts(o))

	o.MaxGap.Duration = 45 * time.Second
	require.Equal(t, []string{"max-gap: 45s is not a multiple of the step, 30 min: a candidate has their interviews " +
		"one after the other, with no wait at all, not up to 45s — write the gap in whole minutes: a step is a whole " +
		"number of minutes, and none holds 45s"}, texts(o))

	// A whole minimum gap beside it still has its step, which is not the
	// one of a gap no step holds.
	o.MinGap.Duration, o.MaxGap.Duration = 20*time.Minute, 50*time.Minute+30*time.Second
	require.Len(t, texts(o), 2)
	require.Contains(t, texts(o)[0], "such as 10 min")
	require.Contains(t, texts(o)[1], "none holds 50m30s")

	// 240 days of three hours: 2160 starts every twenty minutes, 8640 every
	// five, and 43200 every minute, which is more than the search takes.
	long := planning.Options{Day: morning, Days: 240, Duration: 20 * time.Minute, Step: 20 * time.Minute}
	long.MaxGap.Duration = 25 * time.Minute
	require.Equal(t, []string{"max-gap: 25 min is not a multiple of the step, 20 min: a candidate waits 20 min at most " +
		"between two interviews, not up to 25 min — write a step that divides both, such as 5 min"}, texts(long))

	long.MaxGap.Duration = 27 * time.Minute
	require.Equal(t, []string{"max-gap: 27 min is not a multiple of the step, 20 min: a candidate waits 20 min at most " +
		"between two interviews, not up to 27 min — no step holds it over this period: the one that would, 1 min, " +
		"makes more starts than the search takes — change the gap, or plan a shorter period"}, texts(long))

	long.Step = time.Minute
	require.ErrorContains(t, p.Validate(long), "time slots")

	long.Step, long.MaxGap.Duration = 5*time.Minute, 25*time.Minute
	require.NoError(t, p.Validate(long))
	require.Empty(t, texts(long))
}

// Ana is free from nine to noon for an interview of three hours, and the
// break at half past ten cuts the morning in two: never three hours in a
// row, which -check says, where the morning read as one stretch.
func TestDoubtsTakeTheBreaksOutOfTheRoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Ana", Duration: 3 * time.Hour}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{
		Day:    []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Breaks: []planning.Interval{{Start: clock(10, 30), End: clock(11, 0)}},
	}
	require.NoError(t, p.Validate(o))

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Equal(t, "Ana", doubts[0].About)
	require.Contains(t, doubts[0].Text, "never free for 3h in a row, the length of their longest interview, but for 1h30 at most")
	require.Contains(t, doubts[0].Text, "they cannot be served at all")
}
