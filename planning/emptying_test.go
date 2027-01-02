package planning_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// emptyingDoubts returns the doubts about an objective at its best when
// nothing is held, listed before what holds the meetings.
func emptyingDoubts(p *planning.Problem, o planning.Options, objectives ...planning.Objective) []string {
	o.Objectives = objectives

	var out []string

	for _, d := range p.Doubts(o) {
		if strings.Contains(d.Text, "nothing is held") {
			out = append(out, d.About+": "+d.Text)
		}
	}

	return out
}

// nothingHeld is the doubt about objective name when nothing before it
// holds anybody.
func nothingHeld(name string) []string {
	return []string{`objectives: "` + name + `" before every objective that holds the meetings: no schedule does better on it ` +
		`than the one that holds nothing, so nothing is held — list it after "complete-candidates" or "meetings"`}
}

// leftOut is the doubt about the candidates that nothing before objective
// name asks for, when it asks for others.
func leftOut(candidates, first, name string) []string {
	return []string{`objectives: ` + candidates + ` (the first: ` + first + `) asked for by nothing listed before "` + name +
		`", which is at its best when nothing is held: they are met only where it loses nothing — list ` +
		`"complete-candidates" or "meetings" before it`}
}

// jurors is a morning of four recruiters, two of them a jury, and three
// candidates at two places: a problem every objective has something to say
// about.
func jurors() (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Candidates: []planning.Candidate{{Name: "Ana", Place: "north"}, {Name: "Bea", Place: "south"}, {Name: "Cal", Place: "north"}},
		Panels:     [][]int{{2, 3}},
		Travel:     planning.Travel{Default: new(30 * time.Minute)},
	}

	for _, name := range []string{"Sam", "Tom", "Uma", "Val"} {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: name, Duration: 30 * time.Minute})
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0}, planning.Request{Candidate: c, Recruiter: 1})
	}

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 2}, planning.Request{Candidate: 0, Recruiter: 3})

	return p, planning.Options{
		Day:    []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}},
		MaxGap: planning.Gap{Duration: planning.NoLimit},
	}
}

// An objective at its best when nothing is held, listed before the
// meetings, keeps them all away: -check names it, whichever it is, and
// says nothing of the others. The search is the judge of which is which:
// what the doubt is raised for holds nothing, and the rest holds something.
func TestAnObjectiveBestWithNothingHeldIsADoubtBeforeTheMeetings(t *testing.T) {
	t.Parallel()

	p, o := jurors()
	doubted := 0

	for _, obj := range planning.AllObjectives() {
		if obj.Maximised() || obj == planning.MaxFairShare || obj == planning.MaxRecruiterFairShare ||
			obj == planning.MinUncovered { // refused with journeys
			continue
		}

		o.Objectives = []planning.Objective{obj, planning.MaxMeetings}
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 2000, Workers: 1})
		require.NoError(t, err, obj)

		doubts := emptyingDoubts(p, o, obj, planning.MaxMeetings)

		if len(s.Interviews) == 0 {
			require.Equal(t, nothingHeld(obj.String()), doubts, obj)
			require.Equal(t, doubts, emptyingDoubts(p, o, obj), "%v alone", obj)

			doubted++
		} else {
			require.Empty(t, doubts, "%v holds %d interviews", obj, len(s.Interviews))
		}

		require.Empty(t, emptyingDoubts(p, o, planning.MaxMeetings, obj), "%v after the meetings", obj)
		require.Empty(t, emptyingDoubts(p, o, planning.MaxCompleteCandidates, obj), "%v after the candidates", obj)
	}

	require.Equal(t, 12, doubted, "the objectives that the first interview costs")

	// The first of them is the one named, and once.
	require.Equal(t, nothingHeld("span"),
		emptyingDoubts(p, o, planning.MinSpan, planning.MinRecruiterLoad, planning.MaxCompleteCandidates))
	require.Equal(t, nothingHeld("interviews"),
		emptyingDoubts(p, o, planning.MinCandidateWait, planning.MinInterviews, planning.MinSpan, planning.MaxMeetings),
		"the waits before it hold nobody")

	require.Empty(t, emptyingDoubts(p, o), "the default order")
	require.Empty(t, emptyingDoubts(p, o, planning.MinCandidateWait, planning.MaxMeetings), "nothing of the kind")

	// What compares with a schedule to start from holds its meetings, when
	// there is one: without it, it counts nothing and holds nobody.
	for _, obj := range []planning.Objective{planning.MinChanges, planning.MinChangedAgendas} {
		require.Equal(t, nothingHeld("interviews"), emptyingDoubts(p, o, obj, planning.MinInterviews, planning.MaxMeetings), obj)

		with := o
		with.Previous = &planning.Schedule{}
		require.Empty(t, emptyingDoubts(p, with, obj, planning.MinInterviews, planning.MaxMeetings), obj)
	}

	// A request naming nobody: Validate says so, and the doubts say nothing,
	// where they once stumbled on it.
	broken := *p
	broken.Requests = append(slices.Clone(p.Requests), planning.Request{Candidate: 9, Recruiter: 0})
	o.Objectives = []planning.Objective{planning.MaxRecruiterFairShare, planning.MinInterviews, planning.MaxMeetings}
	require.Error(t, broken.Validate(o))
	require.NotPanics(t, func() { require.Empty(t, broken.Doubts(o)) })
}

// What is listed before it may hold nobody although it is there to hold
// somebody: the urgency when nobody has days left, the guests' time without
// a guest, the members of the teams without a team, the recruiters' shares
// when nobody is asked by name, the candidates served when nobody needs
// anything. Nothing is held then either.
func TestAnObjectiveThatHoldsNobodyHoldsNothingBack(t *testing.T) {
	t.Parallel()

	_, o := jurors()

	// Ana and Bea meet Sam or Tom, whichever: asked of nobody by name.
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}},
		Requests:   slices.Concat(either(0, 0, 1), either(1, 0, 1)),
	}
	o.Duration = time.Hour

	for _, first := range []planning.Objective{
		planning.MaxUrgency, planning.MaxGuestTime, planning.MaxTeamMembers, planning.MaxRecruiterFairShare,
	} {
		require.Equal(t, nothingHeld("interviews"), emptyingDoubts(p, o, first, planning.MinInterviews, planning.MaxMeetings), first)

		s, err := planning.Search(context.Background(), p, planning.Options{
			Day: o.Day, Duration: o.Duration, Objectives: []planning.Objective{first, planning.MinInterviews, planning.MaxMeetings},
		}, planning.SearchOptions{Seed: 1, Iterations: 500, Workers: 1})
		require.NoError(t, err, first)
		require.Empty(t, s.Interviews, first)
	}

	for _, first := range []planning.Objective{
		planning.MaxCompleteCandidates, planning.MaxPriorities, planning.MaxMeetings, planning.MaxFairShare,
	} {
		require.Empty(t, emptyingDoubts(p, o, first, planning.MinInterviews), first)
	}

	// With days left for one of them, the urgency chooses its candidates,
	// and that may be what is meant: nothing is said.
	p.Candidates[1].DaysLeft = 1
	require.Empty(t, emptyingDoubts(p, o, planning.MaxUrgency, planning.MinInterviews, planning.MaxMeetings))

	// Nobody needs anything: the candidates served count nobody, by level
	// or not, and the urgency no more.
	for r := range p.Requests {
		p.Requests[r].Optional = true
	}

	for _, first := range []planning.Objective{planning.MaxCompleteCandidates, planning.MaxPriorities, planning.MaxUrgency} {
		require.Equal(t, nothingHeld("recruiters"), emptyingDoubts(p, o, first, planning.MinRecruiters, planning.MaxMeetings), first)
	}

	require.Empty(t, emptyingDoubts(p, o, planning.MaxMeetings, planning.MinRecruiters), "the meetings count the guests")
	require.Empty(t, emptyingDoubts(p, o, planning.MaxFairShare, planning.MinRecruiters), "and so do the shares")

	// A required candidate is held whatever the order, and counted by none
	// of the candidates served, which ask for nobody else when Anne alone
	// needs something: Bea, who meets a guest only, is left out.
	p.Candidates[0].Required = true
	for r := range p.Requests {
		p.Requests[r].Optional = p.Requests[r].Candidate == 1
	}

	for _, first := range []planning.Objective{planning.MaxCompleteCandidates, planning.MaxPriorities} {
		require.Equal(t, leftOut("1 candidate", "Bea", "recruiter-span"),
			emptyingDoubts(p, o, first, planning.MinRecruiterSpan, planning.MaxMeetings), first)
	}

	// Anne is required on her last day, Bea needs her meeting and has no
	// day left: the urgency asks for neither.
	for r := range p.Requests {
		p.Requests[r].Optional = false
	}

	p.Candidates[0].DaysLeft, p.Candidates[1].DaysLeft = 1, 0
	require.Equal(t, leftOut("1 candidate", "Bea", "recruiter-span"),
		emptyingDoubts(p, o, planning.MaxUrgency, planning.MinRecruiterSpan, planning.MaxMeetings))
	require.Empty(t, emptyingDoubts(p, o, planning.MaxCompleteCandidates, planning.MinRecruiterSpan, planning.MaxMeetings),
		"Bea is counted")
}

// The guests' time, the members of the teams and the recruiters' shares
// bring along the candidates who happen to have a guest, a team or a
// recruiter asked by name: the others, that nothing before it asks for, are
// met only where it loses nothing, and -check counts them.
func TestTheCandidatesNothingAsksForAreCounted(t *testing.T) {
	t.Parallel()

	_, o := jurors()
	o.Duration = time.Hour

	// Ana meets Sam, with Tom if he can; Bea meets the team of Uma and Val;
	// Cal meets Sam or Tom, and Dan meets Tom.
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"}, {Name: "Val"}},
		Candidates: []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}, {Name: "Cal"}, {Name: "Dan"}},
		Teams:      [][]int{{2, 3}},
		Requests: slices.Concat([]planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1, Optional: true},
			{Candidate: 1, Recruiter: 2, Meeting: 1, Team: 1}, {Candidate: 1, Recruiter: 3, Meeting: 1, Team: 1, Optional: true},
		}, either(2, 0, 1), []planning.Request{{Candidate: 3, Recruiter: 1}}),
	}
	require.NoError(t, p.Validate(o))

	require.Equal(t, leftOut("3 candidates", "Bea", "recruiter-load"),
		emptyingDoubts(p, o, planning.MaxGuestTime, planning.MinRecruiterLoad, planning.MaxMeetings), "Ana has a guest")
	require.Equal(t, leftOut("3 candidates", "Ana", "interviews"),
		emptyingDoubts(p, o, planning.MaxTeamMembers, planning.MinInterviews, planning.MaxMeetings), "Bea meets a team")
	require.Equal(t, leftOut("2 candidates", "Bea", "earliest"),
		emptyingDoubts(p, o, planning.MaxRecruiterFairShare, planning.MinEndTimes, planning.MaxMeetings), "Ana and Dan ask by name")
	require.Equal(t, leftOut("1 candidate", "Cal", "span"),
		emptyingDoubts(p, o, planning.MaxGuestTime, planning.MaxTeamMembers, planning.MaxRecruiterFairShare, planning.MinSpan),
		"together they leave Cal")

	// And so it is: the guests' time brings Ana, and the load keeps the
	// three others at home.
	s, err := planning.Search(context.Background(), p, planning.Options{
		Day: o.Day, Duration: o.Duration,
		Objectives: []planning.Objective{planning.MaxGuestTime, planning.MinRecruiterLoad, planning.MaxMeetings},
	}, planning.SearchOptions{Seed: 1, Iterations: 1000, Workers: 1})
	require.NoError(t, err)
	require.NotEmpty(t, s.Interviews)

	for _, iv := range s.Interviews {
		require.Equal(t, 0, iv.Candidate, "Ana alone, with Sam then with her guest")
	}

	// A candidate the schedule is no answer without is there whatever the
	// order, and the others are counted beside them.
	p.Candidates[3].Required = true
	require.Equal(t, leftOut("3 candidates", "Ana", "recruiters"), emptyingDoubts(p, o, planning.MinRecruiters, planning.MaxMeetings))
	require.Equal(t, leftOut("2 candidates", "Bea", "recruiters"),
		emptyingDoubts(p, o, planning.MaxGuestTime, planning.MinRecruiters, planning.MaxMeetings))

	// The urgency of candidates who have no days left chooses nobody, and
	// silences nothing.
	p.Candidates[3].Required = false
	require.Equal(t, leftOut("1 candidate", "Cal", "span"), emptyingDoubts(p, o,
		planning.MaxGuestTime, planning.MaxTeamMembers, planning.MaxRecruiterFairShare, planning.MaxUrgency, planning.MinSpan))

	// Everybody asked for: nothing to say.
	p.Requests = slices.Concat(p.Requests[:4], []planning.Request{{Candidate: 2, Recruiter: 0}, {Candidate: 3, Recruiter: 1}})
	require.Empty(t, emptyingDoubts(p, o, planning.MaxGuestTime, planning.MaxTeamMembers, planning.MaxRecruiterFairShare, planning.MinSpan))

	// Meeting them may serve what is listed before it, such as a wait that
	// an interview fills: nothing is said. The waits and the breaks of the
	// candidates gain nothing by another candidate: it is said.
	for _, between := range []planning.Objective{
		planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax,
		planning.MinRecruiterBreaks, planning.MinPanelSpread,
	} {
		require.Empty(t, emptyingDoubts(p, o, planning.MaxGuestTime, between, planning.MinRecruiterLoad, planning.MaxMeetings), between)
	}

	for _, between := range []planning.Objective{planning.MinCandidateWait, planning.MinCandidateBreaks} {
		require.Equal(t, leftOut("2 candidates", "Cal", "recruiter-load"),
			emptyingDoubts(p, o, planning.MaxGuestTime, planning.MaxTeamMembers, between, planning.MinRecruiterLoad, planning.MaxMeetings),
			between)
	}
	require.Equal(t, nothingHeld("recruiter-load"),
		emptyingDoubts(p, o, planning.MinRecruiterIdle, planning.MinRecruiterLoad, planning.MaxMeetings), "nobody to serve it with")
}

// An organisation counts as one candidate served, complete with the
// meetings its delegates share out, and has its days left: its delegates
// are asked for through it, who need nothing on their own account.
func TestTheDelegatesOfAnOrganisationAreAskedForThroughIt(t *testing.T) {
	t.Parallel()

	_, o := jurors()
	o.Duration = time.Hour

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Sam"}},
		Candidates:    []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests:      []planning.Request{{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 0, Shared: 1}},
	}
	require.NoError(t, p.Validate(o))

	for _, first := range []planning.Objective{planning.MaxCompleteCandidates, planning.MaxPriorities} {
		require.Empty(t, emptyingDoubts(p, o, first, planning.MinInterviews, planning.MaxMeetings), first)
	}

	require.Equal(t, nothingHeld("interviews"),
		emptyingDoubts(p, o, planning.MaxUrgency, planning.MinInterviews, planning.MaxMeetings), "no days left")

	p.Organisations[0].DaysLeft = 2
	require.Empty(t, emptyingDoubts(p, o, planning.MaxUrgency, planning.MinInterviews, planning.MaxMeetings), "those of the organisation")

	// The days of a delegate are not those of the organisation.
	p.Organisations[0].DaysLeft = 0
	p.Candidates[0].DaysLeft = 2
	require.Equal(t, nothingHeld("interviews"), emptyingDoubts(p, o, planning.MaxUrgency, planning.MinInterviews, planning.MaxMeetings))
}
