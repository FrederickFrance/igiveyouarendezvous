package planning_test

import (
	"slices"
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
			"waits 20 min at most between two interviews, not up to 25 min"}},
	}, {
		name: "a longest wait shorter than the grid",
		o:    planning.Options{Day: morning, Duration: 30 * time.Minute, MaxGap: gap(20 * time.Minute)},
		want: []planning.Doubt{{About: "max-gap", Text: "20 min is not a multiple of the step, 30 min: a candidate " +
			"has their interviews one after the other, with no wait at all, not up to 20 min"}},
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
