package planning_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// halfHours are the options of a morning of half-hours, from nine to
// eleven.
func halfHours(objectives ...planning.Objective) planning.Options {
	return planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: 30 * time.Minute, Objectives: objectives,
	}
}

// Six half-hours asked of Ada, who has four; Bea has time for the two asked
// of her. Six of the eight meetings at best, and three of the four urgent
// ones... the limits come in the order of the objectives, and an objective
// that everybody may satisfy is left out.
func TestTheOutlookOfADayTooShort(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Bea"}, {Name: "Ada"}}}
	for c := range 8 {
		cand := planning.Candidate{Name: string(rune('a' + c)), Priority: 1}
		if c < 5 {
			cand.Priority = 2
		}

		p.Candidates = append(p.Candidates, cand)
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: min(1, (7-c)/2)})
	}

	look, err := p.Outlook(halfHours(planning.MinRecruiterBreaks, planning.MaxPriorities, planning.MaxMeetings))
	require.NoError(t, err)
	require.Equal(t, planning.Outlook{
		Limits: []planning.Limit{
			{Objective: planning.MaxPriorities, Priority: 2, Most: 4, All: 5},
			{Objective: planning.MaxMeetings, Most: 6, All: 8},
		},
		Short: []planning.Shortage{{Recruiter: 1, Asked: 3 * time.Hour, Free: 2 * time.Hour}},
	}, look)

	// A day longer by an hour, and nobody is short of time.
	o := halfHours(planning.MaxPriorities, planning.MaxMeetings)
	o.Day[0].End = clock(12, 0)
	look, err = p.Outlook(o)
	require.NoError(t, err)
	require.Equal(t, planning.Outlook{}, look)
}

// The desks of a recruiter give their time together, and the most meetings
// they hold bound it. The most short of time comes first.
func TestTheOutlookCountsTheDesksTogether(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Acme", Desks: 2}, {Name: "Bolt", Desks: 2, MaxMeetings: 5}}}
	for c := range 11 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1}, planning.Request{Candidate: c, Recruiter: 2})
	}

	o := halfHours(planning.MaxMeetings)
	o.MaxGap = planning.Gap{Duration: planning.NoLimit}

	look, err := p.Outlook(o)
	require.NoError(t, err)
	require.Equal(t, []planning.Shortage{
		{Recruiter: 2, Asked: 330 * time.Minute, Free: 150 * time.Minute},
		{Recruiter: 1, Asked: 330 * time.Minute, Free: 4 * time.Hour},
	}, look.Short)
	require.Equal(t, []planning.Limit{{Objective: planning.MaxMeetings, Most: 10, All: 22}}, look.Limits)
}

// Meetings of two recruiters at once are told, and not when a third joins
// one of them; a choice made once for the whole schedule tells nothing.
func TestTheOutlookTellsAForum(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bea"}, {Name: "Cleo"}}}
	for c := range 3 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Together: true})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c}, planning.Request{Candidate: c, Recruiter: (c + 1) % 3})
	}

	look, err := p.Outlook(halfHours(planning.MaxMeetings))
	require.NoError(t, err)
	require.True(t, look.Pairs)

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 2})
	look, err = p.Outlook(halfHours(planning.MaxMeetings))
	require.NoError(t, err)
	require.False(t, look.Pairs)

	p.Requests[0].Recruiter = 7
	_, err = p.Outlook(halfHours(planning.MaxMeetings))
	require.Error(t, err, "nobody of that number")
}

// Who can never be met is no matter of hours: somebody free on no day of
// the period is not among those the hours leave out.
func TestTheOutlookLeavesOutWhoCanNeverCome(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b", Availability: []planning.Interval{{Start: clock(20, 0), End: clock(21, 0)}}}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}

	look, err := p.Outlook(halfHours(planning.MaxCompleteCandidates, planning.MaxMeetings))
	require.NoError(t, err)
	require.Equal(t, planning.Outlook{}, look)
}

// An organisation counts with the candidates: Acme, met by its delegate, and
// five candidates ask for half an hour each of a day of two hours.
func TestTheOutlookCountsTheOrganisations(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Ada"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0}}},
	}

	for c := range 6 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})

		r := planning.Request{Candidate: c, Recruiter: 0}
		if c == 0 {
			r.Shared = 1
		}

		p.Requests = append(p.Requests, r)
	}

	look, err := p.Outlook(halfHours(planning.MaxCompleteCandidates))
	require.NoError(t, err)
	require.Len(t, look.Limits, 1)
	require.Equal(t, 6, look.Limits[0].All, "Acme, by its delegate, and the five others")
}

// The groups of a choice made once share nothing: the hours are those of
// whichever is chosen, and nothing is told.
func TestTheOutlookTellsNothingOfAChoiceMadeOnce(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Early"}, {Name: "Late"}, {Name: "Ada"}},
		Links:      []planning.Link{{Groups: [][]int{{0}, {1}}}},
	}

	for c := range 6 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Choice: 1}, planning.Request{Candidate: c, Recruiter: 1, Choice: 1},
			planning.Request{Candidate: c, Recruiter: 2})
	}

	look, err := p.Outlook(halfHours(planning.MaxMeetings))
	require.NoError(t, err)
	require.Equal(t, planning.Outlook{}, look)
}

// The most urgent are told by the days they have left.
func TestTheOutlookOfTheMostUrgent(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	for c := range 5 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), DaysLeft: 2})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	look, err := p.Outlook(halfHours(planning.MaxUrgency))
	require.NoError(t, err)
	require.Equal(t, []planning.Limit{{Objective: planning.MaxUrgency, DaysLeft: 2, Most: 4, All: 5}}, look.Limits)
}

// Somebody who can never have all they need is met by nobody: the time they
// ask of Ada, who has just enough for the others, does not make her short.
func TestTheOutlookAsksNothingForWhoCannotBeServed(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Cleo", Availability: []planning.Interval{{Start: clock(20, 0), End: clock(21, 0)}}}}}
	for c := range 5 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	p.Requests = append(p.Requests, planning.Request{Candidate: 4, Recruiter: 1})

	look, err := p.Outlook(halfHours(planning.MaxCompleteCandidates))
	require.NoError(t, err)
	require.Equal(t, planning.Outlook{}, look)
}
