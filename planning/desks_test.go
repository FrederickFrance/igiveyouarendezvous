package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// fair returns a problem of a company, Acme, at desks desks, met by n
// candidates for an hour each, on a day of hours hours from nine.
func fair(desks, n, hours int) (*planning.Problem, planning.Options) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Acme", Desks: desks}}}

	for c := range n {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('A' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(9+hours, 0)}},
		Duration:   time.Hour,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxCompleteCandidates},
	}
}

// Four candidates for Acme in two hours: two desks hold them, two at once,
// each interview at its desk.
func TestTwoDesksHoldTwoInterviewsAtOnce(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 4, 2)
	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 4)
	require.Empty(t, s.Unscheduled)

	for _, iv := range s.Interviews {
		require.Equal(t, []int{0}, iv.Recruiters, "Acme, as given")
		require.Contains(t, []int{1, 2}, iv.Desk)
	}

	require.NotEqual(t, s.Interviews[0].Desk, s.Interviews[1].Desk, "two at once, two desks")

	p.Recruiters[0].Desks = 1
	s, err = search(context.Background(), p, o)
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2, "one desk: one at a time")
	require.Zero(t, s.Interviews[0].Desk)
}

// The desks of a recruiter are numbered in the order of their first
// interviews: the desk of the first interview is the first, an unused desk
// shows nowhere.
func TestTheDesksAreNumberedInOrder(t *testing.T) {
	t.Parallel()

	p, o := fair(3, 2, 1)
	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2)

	desks := []int{s.Interviews[0].Desk, s.Interviews[1].Desk}
	slices.Sort(desks)
	require.Equal(t, []int{1, 2}, desks, "the third desk unused")
}

// Acme comes for three meetings at most, whatever their desks: three of
// the four candidates meet them, and a schedule with all four breaks the
// rule.
func TestTheDesksShareTheMostMeetings(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 4, 2)
	p.Recruiters[0].MaxMeetings = 3

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 3)
	require.Len(t, s.Unscheduled, 1)

	all := &planning.Schedule{}
	for c := range 4 {
		all.Interviews = append(all.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(9+c/2, 0), End: clock(10+c/2, 0), Desk: 1 + c%2,
		})
	}

	require.ErrorContains(t, planning.Check(p, o, all), "Acme has 4 meetings, more than 3")
}

// Acme came for three meetings at least: the shortfall counts the meetings
// of both desks.
func TestTheDesksShareTheFewestMeetings(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 4, 2)
	p.Recruiters[0].MinMeetings = 3
	o.Objectives = []planning.Objective{planning.MinShortfall, planning.MaxCompleteCandidates}

	s := &planning.Schedule{Unscheduled: []int{2, 3}}
	for c := range 2 {
		s.Interviews = append(s.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(9, 0), End: clock(10, 0), Desk: 1 + c,
		})
	}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 1, scores[0].Value, "two of three")
}

// Bolt asks for nothing; Acme came for two meetings at least, and has two
// desks. Ada and Bea each meet Acme or Bolt, in the one hour there is: the
// first placements already know that a meeting at either desk of Acme
// brings them nearer their minimum, and both meet Acme.
func TestTheFirstPlacementsCountTheDesks(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Bolt"}, {Name: "Acme", Desks: 2, MinMeetings: 2}}}
	for c, name := range []string{"Ada", "Bea"} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: name})
		for h := range 2 {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Choice: 1})
		}
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MinShortfall, planning.MaxCompleteCandidates},
	}

	for seed := range uint64(20) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 1})
		require.NoError(t, err)

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Zero(t, scores[0].Value, "seed %d: both desks of Acme", seed)
	}
}

// Ada chooses two interviews among Acme, at two desks, and Bolt, free at
// ten only: she meets Acme once, whatever their desks, and a schedule that
// has her meet both desks breaks the rule.
func TestACandidateMeetsTheDesksOnce(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Recruiters[0].Name, p.Recruiters[1].Name = "Acme", "Bolt"
	p.Recruiters[0].Desks = 2
	p.Recruiters[1].Availability = []planning.Interval{{Start: clock(10, 0), End: clock(11, 0)}}
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 2, 0, 1)

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MaxMeetings},
	}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, 2, s.Scores[0].Value, "Acme and Bolt")

	twice := &planning.Schedule{Unscheduled: []int{1, 3}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 0), Desk: 2},
	}}
	require.ErrorContains(t, planning.Check(p, o, twice), "Ada meets Acme for two choices")
}

// A schedule to check names the desk of each interview, or none: an
// interview without one takes the first desk free at its time. A desk the
// recruiter does not have is an error.
func TestTheDesksOfAScheduleGiven(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 1)
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s), "the first desk, then the second")

	s.Interviews[1].Desk = 3
	require.ErrorContains(t, planning.Check(p, o, s), "a desk that its recruiter does not have")

	s.Interviews[1].Desk = 1
	s.Interviews[0].Desk = 1
	require.ErrorContains(t, planning.Check(p, o, s), "Acme has two interviews at once")

	p.Recruiters[0].Desks = 0
	s.Interviews[0].Desk, s.Interviews[1].Desk = 0, 2
	s.Interviews[1].Start, s.Interviews[1].End = clock(10, 0), clock(11, 0)
	o.Day[0].End = clock(11, 0)
	require.ErrorContains(t, planning.Check(p, o, s), "a desk that its recruiter does not have")
}

// A request held at a desk is held, and one left out is told once, not once
// for each desk.
func TestTheRequestsLeftAtDesks(t *testing.T) {
	t.Parallel()

	p, o := fair(3, 4, 1)
	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Len(t, s.Interviews, 3)
	require.Len(t, s.Unscheduled, 1, "the fourth, once")

	held := []int{}
	for _, iv := range s.Interviews {
		held = append(held, iv.Requests...)
	}

	require.NotContains(t, held, s.Unscheduled[0])
	require.NoError(t, planning.Check(p, o, s))
}

// A schedule to start from keeps an interview fixed at its desk, the second,
// and the search plans the others around it.
func TestAFixedInterviewKeepsItsDesk(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 2)
	start := &planning.Schedule{Unscheduled: []int{1, 2}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 2, Fixed: true},
	}}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Start: start})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 3)

	i := slices.IndexFunc(s.Interviews, func(iv planning.Interview) bool { return iv.Candidate == 0 })
	require.Equal(t, 2, s.Interviews[i].Desk)
	require.True(t, s.Interviews[i].Fixed)
}

// Acme comes for two meetings at most, one of them fixed at the second
// desk: the search plans one more, not two.
func TestAFixedInterviewCountsAmongTheDesks(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 2)
	p.Recruiters[0].MaxMeetings = 2
	start := &planning.Schedule{Unscheduled: []int{1, 2}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 2, Fixed: true},
	}}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Start: start})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 2)
}

// The schedules told along the way are of the problem as given: each
// holds the problem's requests and recruiters, at their desks, as the one
// told in the end.
func TestTheProgressOfDesks(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 4, 2)
	told := 0

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500,
		Progress: func(pr planning.Progress) {
			require.NoError(t, planning.Check(p, o, pr.Schedule))
			told++
		}})
	require.NoError(t, err)
	require.Positive(t, told)
	require.NoError(t, planning.Check(p, o, s))
}

// Cleaning a schedule to start from keeps its desks, and drops what no
// longer fits: the third interview at ten, both desks taken.
func TestCleaningKeepsTheDesks(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 2)
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
	}}

	c, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, c.Schedule.Interviews, 2)
	require.Empty(t, c.Dropped)

	for _, iv := range c.Schedule.Interviews {
		require.Equal(t, []int{0}, iv.Recruiters)
		require.Equal(t, 2-iv.Candidate, iv.Desk)
	}
}

// Each desk is a day of its own for the objectives on the recruiters' days:
// two interviews at nine and one at eleven leave one desk idle an hour,
// not both.
func TestEachDeskHasItsDay(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 3)
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinRecruiterIdle}

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
		{Candidate: 2, Recruiters: []int{0}, Requests: []int{2}, Start: clock(11, 0), End: clock(12, 0), Desk: 1},
	}}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 60, scores[1].Value)

	s.Interviews[2].Desk = 2
	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 60, scores[1].Value, "the other desk, the same hour")
}

// What desks do not go with is refused, with the reason.
func TestWhatDesksDoNotGoWith(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		change func(*planning.Problem, *planning.Options)
		err    string
	}{
		"negative": {func(p *planning.Problem, _ *planning.Options) { p.Recruiters[1].Desks = -1 }, "negative number of desks"},
		"sitting": {func(p *planning.Problem, _ *planning.Options) { p.Recruiters[0].Capacity = 2 },
			"several candidates in one sitting too"},
		"joint": {func(p *planning.Problem, _ *planning.Options) { p.JointGroups = [][]int{{0, 1}} },
			"a joint group, a panel or a team"},
		"panel": {func(p *planning.Problem, _ *planning.Options) { p.Panels = [][]int{{0, 1}} },
			"a joint group, a panel or a team"},
		"along": {func(p *planning.Problem, _ *planning.Options) { p.Requests[2].With = []int{0} },
			"come along with another"},
		"optional": {func(p *planning.Problem, _ *planning.Options) { p.Requests[0].Optional = true },
			"cannot be optional"},
		"meeting": {func(p *planning.Problem, _ *planning.Options) { p.Requests[0].Meeting = 1 },
			"part of a meeting"},
		"together": {func(p *planning.Problem, _ *planning.Options) { p.Candidates[0].Together = true },
			"who meets everybody together"},
		"fair share": {func(_ *planning.Problem, o *planning.Options) {
			o.Objectives = append(o.Objectives, planning.MaxRecruiterFairShare)
		}, "cannot share the meetings out"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p, o := fair(2, 2, 2)
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Bolt"})
			p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: 1})
			tc.change(p, &o)

			require.ErrorContains(t, p.Validate(o), tc.err)

			_, err := search(context.Background(), p, o)
			require.ErrorContains(t, err, tc.err)
		})
	}
}

// Ada chooses two of Acme, at two desks, whom she scores 1, Bolt and Coil,
// 5: her best is Acme and one of the others, 6, not Acme twice. Meeting
// Acme and Bolt leaves her no regret.
func TestTheBestOfACandidateMeetsTheDesksOnce(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Recruiters[0].Desks = 2
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 2, 0, 1, 2)

	for i := range p.Requests {
		p.Requests[i].Score = []int{1, 5, 5}[p.Requests[i].Recruiter]
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MinRegret, planning.MinPreferences},
	}

	s := &planning.Schedule{Unscheduled: []int{1, 2, 3, 5}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{4}, Start: clock(10, 0), End: clock(11, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0}, p.Regrets(s))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)

	for _, sc := range scores {
		if sc.Objective == planning.MinRegret {
			require.Zero(t, sc.Value, "regret %d", sc.Regret)
		}
	}

	require.Equal(t, 6, scores[len(scores)-1].Value)
}

// A schedule where no recruiter holds two interviews at once is one with
// their desks and one without: each objective that the desks leave alone
// scores it the same either way. Any count of the problem searched with its
// desks that took a desk for a recruiter of its own would tell.
func TestTheDesksChangeNoScoreOfTheirOwn(t *testing.T) {
	t.Parallel()

	compared := 0

	for seed := range uint64(200) {
		p, o := randomDesks(rand.New(rand.NewPCG(seed, 56)))
		o.Objectives = append(o.Objectives, slices.DeleteFunc(deskObjectives(), func(obj planning.Objective) bool {
			return slices.Contains(o.Objectives, obj)
		})...)

		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200})
		require.NoError(t, err)

		if twoAtOnce(s) {
			continue
		}

		withDesks, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)

		one := *p
		one.Recruiters = slices.Clone(p.Recruiters)
		for h := range one.Recruiters {
			one.Recruiters[h].Desks = 0
		}

		flat := *s
		flat.Interviews = slices.Clone(s.Interviews)
		for i := range flat.Interviews {
			flat.Interviews[i].Desk = 0
		}

		require.NoError(t, planning.Check(&one, o, &flat), "seed %d", seed)

		without, err := planning.Evaluate(&one, o, &flat)
		require.NoError(t, err)
		require.Equal(t, without, withDesks, "seed %d, objectives %v", seed, o.Objectives)

		compared++
	}

	require.Greater(t, compared, 40, "enough schedules without two interviews at once")
}

// twoAtOnce tells whether a recruiter of s holds two interviews at once.
func twoAtOnce(s *planning.Schedule) bool {
	for i, a := range s.Interviews {
		for _, b := range s.Interviews[:i] {
			if a.Start < b.End && b.Start < a.End && slices.ContainsFunc(a.Recruiters, func(h int) bool { return slices.Contains(b.Recruiters, h) }) {
				return true
			}
		}
	}

	return false
}

// Ada chooses two of 33 companies at two desks each: 66 desks, but 33
// recruiters that her choices share, within what the search keeps of them.
func TestManyRecruitersAtDesks(t *testing.T) {
	t.Parallel()

	p := companies(33)
	for h := range p.Recruiters {
		p.Recruiters[h].Desks = 2
	}

	all := make([]int, 33)
	for h := range all {
		all[h] = h
	}

	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 2, all...)

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MaxMeetings},
	}
	require.NoError(t, p.Validate(o))

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, 2, s.Scores[0].Value)
}

// deskObjectives are the objectives whose value a schedule does not change
// by moving an interview to another desk of its recruiter at the same time:
// what the exhaustive search, which seats each at the first desk free, can
// tell the best of.
func deskObjectives() []planning.Objective {
	return slices.DeleteFunc(withoutTeams(planning.AllObjectives()), func(obj planning.Objective) bool {
		switch obj {
		case planning.MinRecruiterSpan, planning.MinRecruiterBreaks, planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread,
			planning.MinRecruiterIdleMax, planning.MinRecruiters, planning.MinRecruiterHalfDays, planning.MinRecruiterPlaces,
			planning.MinRecruiterVisits, planning.MinRecruiterLoad, planning.MinPanelSpread, planning.MaxRecruiterFairShare,
			planning.MinChanges, planning.MinChangedAgendas, planning.MaxCompleteCandidates, planning.MinUncovered, planning.MinBusiestDays: // MinUncovered is refused
			return true
		default:
			return false
		}
	})
}

// On small problems with recruiters at several desks, alone or among
// others, by requests of their own or choices with scores, within counts
// of meetings: the search finds the best schedule the exhaustive search
// finds.
func TestDesksAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 8) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomDesks(rand.New(rand.NewPCG(seed, 55)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, objectives %v", seed, o.Objectives)
		})
	}
}

// randomDesks returns a small problem of three recruiters, the first at
// two or three desks, the second at two now and then, met by two or three
// candidates, by a request of their own or one or two choices among them,
// with scores now and then, and counts of meetings.
func randomDesks(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := companies(3)
	p.Recruiters[0].Desks = 2 + rnd.IntN(2)

	for h := range p.Recruiters {
		p.Recruiters[h].Duration = []time.Duration{30 * time.Minute, time.Hour}[rnd.IntN(2)]
	}

	if rnd.IntN(2) == 0 {
		p.Recruiters[1].Desks = 2
	}

	p.Candidates = []planning.Candidate{{Name: "A"}, {Name: "B"}}

	switch rnd.IntN(3) { // A, as large as the exhaustive search allows
	case 0:
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 0})
	case 1:
		p.Requests = append(p.Requests, among(0, 1, 1, 0, 1+rnd.IntN(2))...)
	default:
		p.Requests = append(p.Requests, among(0, 1, 2, 0, 1, 2)...)
	}

	if rnd.IntN(2) == 0 { // B: Acme, or one of Acme and another
		p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: 0})
	} else {
		p.Requests = append(p.Requests, among(1, 1, 1, 0, 1+rnd.IntN(2))...)
	}

	if rnd.IntN(2) == 0 { // C, for Acme too: two at once, or later
		p.Candidates = append(p.Candidates, planning.Candidate{Name: "C"})
		p.Requests = append(p.Requests, planning.Request{Candidate: 2, Recruiter: 0})
	}

	scores := rnd.IntN(2) == 0
	if scores {
		for c := range p.Candidates {
			score := []int{1 + rnd.IntN(5), 1 + rnd.IntN(5), 1 + rnd.IntN(5)}

			for i := range p.Requests {
				if r := &p.Requests[i]; r.Candidate == c && r.Choice > 0 {
					r.Score = score[r.Recruiter]
				}
			}
		}
	}

	if rnd.IntN(3) == 0 {
		p.Recruiters[0].MaxMeetings = 1 + rnd.IntN(2)
	}

	short := rnd.IntN(4) == 0
	if short {
		p.Recruiters[0].MinMeetings, p.Recruiters[0].MaxMeetings = 3, 0
	}

	first := []planning.Objective{planning.MaxCompleteCandidates}
	if short {
		first = []planning.Objective{planning.MinShortfall, planning.MaxCompleteCandidates}
	}

	all := slices.DeleteFunc(deskObjectives(), func(obj planning.Objective) bool { return slices.Contains(first, obj) })
	if !scores {
		all = slices.DeleteFunc(all, func(obj planning.Objective) bool { return obj == planning.MinPreferences || obj == planning.MinRegret })
	}

	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(9, 30)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, planning.NoLimit}[rnd.IntN(2)]},
		Objectives: append(first, all[:1+rnd.IntN(3)]...),
	}
}

// Ada and Bea met Acme at nine, at its two desks: the same schedule, or
// the same with their desks swapped, changes nothing, for them or for
// Acme; and a search from it keeps both.
func TestTheChangesCountTheRecruitersNotTheirDesks(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 1)
	previous := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
	}}
	o.Objectives = []planning.Objective{planning.MinChanges, planning.MinChangedAgendas}
	o.Previous = previous

	swapped := &planning.Schedule{Interviews: slices.Clone(previous.Interviews)}
	swapped.Interviews[0].Desk, swapped.Interviews[1].Desk = 2, 1

	for _, s := range []*planning.Schedule{previous, swapped} {
		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Zero(t, scores[0].Value, "changes")
		require.Zero(t, scores[1].Value, "changed agendas")
	}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300, Start: previous})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2, "both kept")
	require.Zero(t, s.Scores[0].Value)
	require.Zero(t, s.Scores[1].Value)
}

// A request naming a candidate or a recruiter who is not there is an
// error, desks or not, and never a panic.
func TestTheDesksOfSomeoneWhoIsNotThere(t *testing.T) {
	t.Parallel()

	for _, req := range []planning.Request{{Candidate: 0, Recruiter: 5}, {Candidate: 0, Recruiter: -1}, {Candidate: 5, Recruiter: 0}} {
		p, o := fair(2, 1, 1)
		p.Requests = append(p.Requests, req)

		require.ErrorContains(t, p.Validate(o), "unknown", "%+v", req)
		require.ErrorContains(t, planning.Check(p, o, &planning.Schedule{}), "unknown", "%+v", req)

		_, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10})
		require.ErrorContains(t, err, "unknown", "%+v", req)
	}
}

// Ada's request of Acme (two desks) held at the third desk of Coil (three
// desks) is refused: a request of Acme, not of Coil.
func TestARequestAtTheDeskOfAnother(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 1, 1)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Coil", Desks: 3})

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 3},
	}}
	require.Error(t, planning.Check(p, o, s))
}

// Ada, without a desk, and Bea, at desk 1, meet Acme at nine: Bea's desk
// is placed first, and Ada takes the second, whatever their order; both
// stay fixed in a search from them.
func TestADeskToTakeAfterThoseGiven(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 2)
	s := &planning.Schedule{Unscheduled: []int{2}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 1, Fixed: true},
	}}
	require.NoError(t, planning.Check(p, o, s))

	r, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 100, Start: s})
	require.NoError(t, err)

	for _, iv := range r.Interviews {
		if iv.Candidate < 2 {
			require.True(t, iv.Fixed, "%+v", iv)
			require.Equal(t, clock(9, 0), iv.Start)
			require.Equal(t, 2-iv.Candidate, iv.Desk, "Bea at the desk given, Ada at the other")
		}
	}
}

// With half an hour between two interviews of a desk, nine to ten and ten
// to eleven, without desks given, are at two desks.
func TestADeskToTakeKeepsTheGap(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 2)
	p.Recruiters[0].MinGap = 30 * time.Minute
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))
}

// Desk 1 is the only desk of a recruiter who has one, as in a plan written
// when they had two: accepted, and kept fixed. Desk 2 is not theirs: Check
// refuses it, and cleaning a schedule to start from rejects it for that,
// whether some recruiter has desks or none.
func TestDeskOneIsTheOnlyDesk(t *testing.T) {
	t.Parallel()

	for _, others := range []int{0, 2} {
		p, o := fair(1, 2, 2)
		if others > 0 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Coil", Desks: others})
		}

		start := &planning.Schedule{Unscheduled: []int{1}, Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1, Fixed: true},
		}}
		require.NoError(t, planning.Check(p, o, start), "others %d", others)

		_, err := planning.Evaluate(p, o, start)
		require.NoError(t, err, "others %d", others)

		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 100, Start: start})
		require.NoError(t, err)

		i := slices.IndexFunc(s.Interviews, func(iv planning.Interview) bool { return iv.Candidate == 0 })
		require.True(t, s.Interviews[i].Fixed, "others %d: %+v", others, s.Interviews)
		require.Equal(t, clock(9, 0), s.Interviews[i].Start)

		start.Interviews[0].Desk = 2
		require.ErrorContains(t, planning.Check(p, o, start), "desk", "others %d", others)

		_, err = planning.Evaluate(p, o, start)
		require.ErrorContains(t, err, "desk", "others %d", others)

		c, err := planning.Clean(p, o, start)
		require.NoError(t, err)
		require.Len(t, c.Rejected, 1, "others %d", others)
		require.Contains(t, c.Rejected[0].Reason, "desk")
		require.Equal(t, 2, c.Rejected[0].Interviews[0].Desk, "as given")
	}
}

// Cleaning keeps the desks of the schedule to start from, in what it keeps
// as in what it drops: Ada at desk 2, Bea at desk 1, and Cy at desk 2,
// whose time no longer suits him.
func TestCleaningKeepsTheDesksGiven(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 3, 3)
	p.Candidates[2].Availability = []planning.Interval{{Start: clock(11, 0), End: clock(12, 0)}}
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0), Desk: 1},
		{Candidate: 2, Recruiters: []int{0}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 0), Desk: 2},
	}}

	c, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, c.Dropped, 1)
	require.Equal(t, 2, c.Dropped[0].Interview.Desk)

	for _, iv := range c.Schedule.Interviews {
		require.Equal(t, start.Interviews[iv.Candidate].Desk, iv.Desk, "%+v", iv)
	}
}

// Ada was at desk 2 at nine, beside Bea at desk 1, fixed: the first
// placements already know that Ada at nine, at the other desk, keeps her
// interview as it was.
func TestTheFirstPlacementsKeepAnInterviewAtAnotherDesk(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 3)
	previous := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
	}}
	o.Objectives = []planning.Objective{planning.MinChanges}
	o.Previous = previous

	start := &planning.Schedule{Unscheduled: []int{0}, Interviews: []planning.Interview{
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 1, Fixed: true},
	}}

	for seed := range uint64(10) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 1, Start: start})
		require.NoError(t, err)
		require.Zero(t, s.Scores[0].Value, "seed %d: %+v", seed, s.Interviews)
	}
}

// The same, for the agendas: Ada and Bea at nine keep theirs and Acme's as
// they were, from the first placements on, Bea fixed at either desk or
// both of them to place.
func TestTheFirstPlacementsKeepTheAgendasAtTheirDesks(t *testing.T) {
	t.Parallel()

	for _, fixed := range []int{1, 2, 0} { // Bea's desk, fixed; 0: none fixed
		p, o := fair(2, 2, 3)
		previous := &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 3 - max(fixed, 1)},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: max(fixed, 1)},
		}}
		o.Objectives = []planning.Objective{planning.MinChangedAgendas}
		o.Previous = previous

		var start *planning.Schedule
		if fixed > 0 {
			bea := previous.Interviews[1]
			bea.Fixed = true
			start = &planning.Schedule{Unscheduled: []int{0}, Interviews: []planning.Interview{bea}}
		}

		for seed := range uint64(10) {
			s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 1, Start: start})
			require.NoError(t, err)
			require.Zero(t, s.Scores[0].Value, "Bea at %d, seed %d: %+v", fixed, seed, s.Interviews)
		}
	}
}

// Ada had nine o'clock at one desk and Bea, fixed, the other; a search
// from Ada at ten brings her back to nine, at her desk: the agendas the
// search counts are those of Acme, whatever the desks.
func TestTheSearchBringsAnAgendaBackAtItsDesk(t *testing.T) {
	t.Parallel()

	for _, bea := range []int{1, 2} {
		p, o := fair(2, 2, 3)
		previous := &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 3 - bea},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: bea},
		}}
		o.Objectives = []planning.Objective{planning.MinChangedAgendas}
		o.Previous = previous

		start := &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(10, 0), End: clock(11, 0), Desk: bea},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: bea, Fixed: true},
		}}

		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Start: start})
		require.NoError(t, err)
		require.Zero(t, s.Scores[0].Value, "Bea at %d: %+v", bea, s.Interviews)
	}
}

// Ada met Acme at nine, at desk 1, beside Bea, fixed at desk 2, and Bolt at
// eleven, who is now free from ten to eleven only: Ada's agenda changes
// whatever happens, and Acme's stays as it was with Ada at nine, which the
// search finds from Ada at eleven.
func TestTheFixedAgendaOfADesk(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Acme", Desks: 2}, {Name: "Bolt", Availability: []planning.Interval{{Start: clock(10, 0), End: clock(11, 0)}}}},
		Candidates: []planning.Candidate{{Name: "Ada"}, {Name: "Bea"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MinChangedAgendas},
		Previous: &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 2},
			{Candidate: 0, Recruiters: []int{1}, Requests: []int{2}, Start: clock(11, 0), End: clock(12, 0)},
		}},
	}

	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(11, 0), End: clock(12, 0), Desk: 1},
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 2, Fixed: true},
	}}
	require.NoError(t, planning.Check(p, o, start))

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Start: start})
	require.NoError(t, err)
	require.Equal(t, 2, s.Scores[0].Value, "Ada and Bolt, not Acme: %+v", s.Interviews)
}

// Acme has two desks, and no fifth: cleaning a schedule to start from
// rejects Ada at desk 5, as given.
func TestAWrongDeskIsRejectedAsGiven(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 2)
	start := &planning.Schedule{Unscheduled: []int{1}, Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 5, Fixed: true},
	}}

	c, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, c.Rejected, 1)
	require.Contains(t, c.Rejected[0].Reason, "desk")
	require.Equal(t, 5, c.Rejected[0].Interviews[0].Desk)
}

// Ada meets Acme (two desks) in schedules that name someone or something
// not there: a recruiter, a request, a candidate, some just past the last,
// where the desks of the problem searched are. Each is refused, as without
// desks, and never a panic: by Check and Evaluate; by cleaning, which
// rejects it as given; and by a search from it, whose schedule holds
// together.
func TestASchedulesNamingWhatIsNotThere(t *testing.T) {
	t.Parallel()

	bea := planning.Interview{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0), Desk: 1, Fixed: true}

	for name, iv := range map[string]planning.Interview{
		"recruiter and request": {Candidate: 0, Recruiters: []int{1}, Requests: []int{2}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		"recruiter":             {Candidate: 0, Recruiters: []int{1}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		"request":               {Candidate: 0, Recruiters: []int{0}, Requests: []int{2}, Start: clock(9, 0), End: clock(10, 0)},
		"far request":           {Candidate: 0, Recruiters: []int{0}, Requests: []int{99}, Start: clock(9, 0), End: clock(10, 0)},
		"negative":              {Candidate: 0, Recruiters: []int{0}, Requests: []int{-1}, Start: clock(9, 0), End: clock(10, 0)},
		"candidate":             {Candidate: 7, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
	} {
		p, o := fair(2, 2, 2)
		iv.Fixed = true
		s := &planning.Schedule{Interviews: []planning.Interview{bea, iv}}

		require.Error(t, planning.Check(p, o, s), name)

		_, err := planning.Evaluate(p, o, s)
		require.Error(t, err, name)

		c, err := planning.Clean(p, o, s)
		require.NoError(t, err, name)
		require.Len(t, c.Rejected, 1, name)
		require.Equal(t, []planning.Interview{iv}, c.Rejected[0].Interviews, "%s: as given", name)

		r, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 20, Start: s})
		require.NoError(t, err, name)
		require.NoError(t, planning.Check(p, o, r), "%s: %+v", name, r.Interviews)
	}
}

// Ada at desk 1 from nine to ten, at Paris, and Bea without a desk from ten,
// at Lyon, half an hour away: Bea takes the other desk, the journey being
// too long for the first.
func TestADeskToTakeKeepsTheJourneys(t *testing.T) {
	t.Parallel()

	p, o := fair(2, 2, 2)
	p.Candidates[0].Place, p.Candidates[1].Place = "Paris", "Lyon"
	p.Travel = planning.Travel{Journeys: []planning.Journey{{From: "Paris", To: "Lyon", Duration: 30 * time.Minute}}}
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Desk: 1},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))
}

// On small problems with desks and a schedule before, moved about at
// random, the scores a search tells of changes and changed agendas are
// those Evaluate gives its schedule, which holds together, the same seed
// giving the same schedule.
func TestTheChangesOfDesksAsEvaluated(t *testing.T) {
	t.Parallel()

	for seed := range uint64(100) {
		rnd := rand.New(rand.NewPCG(seed, 77))
		p, o := randomDesks(rnd)

		first, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed + 1000, Iterations: 30, Workers: 1})
		require.NoError(t, err)

		previous := &planning.Schedule{}

		for _, iv := range first.Interviews {
			switch rnd.IntN(4) {
			case 0:
				continue // cancelled since
			case 1:
				iv.Start, iv.End = iv.Start+30*time.Minute, iv.End+30*time.Minute
			case 2:
				iv.Desk = min(iv.Desk, 1+rnd.IntN(2))
			}

			previous.Interviews = append(previous.Interviews, iv)
		}

		o.Objectives = append([]planning.Objective{planning.MinChangedAgendas, planning.MinChanges}, o.Objectives...)
		o.Previous = previous
		so := planning.SearchOptions{Seed: seed, Iterations: 1 + rnd.IntN(200), Workers: 1}

		s, err := planning.Search(context.Background(), p, o, so)
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)

		for i := range scores {
			require.Equal(t, scores[i].Value, s.Scores[i].Value, "seed %d, %v", seed, scores[i].Objective)
		}

		again, err := planning.Search(context.Background(), p, o, so)
		require.NoError(t, err)
		require.Equal(t, s.Interviews, again.Interviews, "seed %d", seed)
	}
}

// A recruiter who is gone is not taken for the second desk of another: the
// interview they held is changed, whoever holds it now.
func TestSomeoneGoneIsNobodysSecondDesk(t *testing.T) {
	t.Parallel()

	const gone = 2 // past the two recruiters of the problem

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Desks: 2}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinChanges},
		Previous: &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
			{Candidate: 1, Recruiters: []int{gone}, Start: clock(9, 0), End: clock(10, 0)},
		}},
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2)
	require.Equal(t, 1, s.Scores[1].Value, "b no longer meets who they were to meet")
	require.Equal(t, []int{gone}, o.Previous.Interviews[1].Recruiters, "the schedule given is left as it was")

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 1, scores[1].Value)

	cleaned, err := planning.Clean(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 1, cleaned.Schedule.Scores[1].Value)
}
