package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// forum is a problem of meetings of two recruiters: each candidate stands
// for one, with two recruiters at once, all of one length and on one day.
func forum() (*Problem, Options) {
	p := &Problem{Recruiters: make([]Recruiter, 8), Candidates: make([]Candidate, 24)}
	for h := range p.Recruiters {
		p.Recruiters[h].Name = string(rune('A' + h))
	}

	for c := range p.Candidates {
		p.Candidates[c] = Candidate{Name: string(rune('a' + c)), Together: true}
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: c % 8}, Request{Candidate: c, Recruiter: (c + 1 + c/8) % 8})
	}

	return p, Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 14 * time.Hour}},
		Duration:   30 * time.Minute,
		Objectives: []Objective{MaxMeetings, MinRecruiterBreaks},
	}
}

// pairSearcher readies a search on the forum, changed or not.
func pairSearcher(t *testing.T, pr Profile, change func(*Problem, *Options)) *searcher {
	t.Helper()

	p, o := forum()
	if change != nil {
		change(p, &o)
	}

	o, err := p.withDefaults(o)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.prof = pr
	s.startKempe()

	return s
}

// The exchanges are to be drawn more often for meetings of two recruiters,
// held in one way only, all of one length and on one day.
func TestTheShareOfTheExchangesFollowsTheShapeOfTheProblem(t *testing.T) {
	t.Parallel()

	pr := DefaultProfile()
	require.InDelta(t, 0.1, pr.Kempe, 0)
	require.InDelta(t, 0.8, pr.KempePairs, 0)
	require.True(t, pairSearcher(t, pr, nil).pairing, "a forum")
	require.True(t, pairSearcher(t, pr, func(_ *Problem, o *Options) {
		o.Day = []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}, {Start: 13 * time.Hour, End: 17 * time.Hour}}
	}).pairing, "a day in two halves is one day")

	for name, change := range map[string]func(*Problem, *Options){
		"two days": func(_ *Problem, o *Options) { o.Days = 2 },
		"the first meeting on two days, the others on the second": func(p *Problem, o *Options) {
			o.Days = 2
			for c := 1; c < len(p.Candidates); c++ {
				p.Candidates[c].Availability = []Interval{{Start: 32 * time.Hour, End: 38 * time.Hour}}
			}
		},
		"the first meeting on two days, the others on the first": func(p *Problem, o *Options) {
			o.Days = 2
			for c := 1; c < len(p.Candidates); c++ {
				p.Candidates[c].Availability = []Interval{{Start: 8 * time.Hour, End: 14 * time.Hour}}
			}
		},
		"the first meeting on the first day, the others on the second": func(p *Problem, o *Options) {
			o.Days = 2
			p.Candidates[0].Availability = []Interval{{Start: 8 * time.Hour, End: 14 * time.Hour}}
			for c := 1; c < len(p.Candidates); c++ {
				p.Candidates[c].Availability = []Interval{{Start: 32 * time.Hour, End: 38 * time.Hour}}
			}
		},
		"the last meeting on two days, the others on the first": func(p *Problem, o *Options) {
			o.Days = 2
			for c := range len(p.Candidates) - 1 {
				p.Candidates[c].Availability = []Interval{{Start: 8 * time.Hour, End: 14 * time.Hour}}
			}
		},
		"the last meeting on two days, the others on the second": func(p *Problem, o *Options) {
			o.Days = 2
			for c := range len(p.Candidates) - 1 {
				p.Candidates[c].Availability = []Interval{{Start: 32 * time.Hour, End: 38 * time.Hour}}
			}
		},
		"two lengths":            func(p *Problem, _ *Options) { p.Recruiters[3].Duration = time.Hour },
		"two interviews for one": func(p *Problem, _ *Options) { p.Candidates[5].Together = false },
		"three at once": func(p *Problem, _ *Options) {
			p.Requests = append(p.Requests, Request{Candidate: 5, Recruiter: 2})
		},
		"one alone": func(p *Problem, _ *Options) { p.Requests = p.Requests[:len(p.Requests)-1] },
		"a choice": func(p *Problem, _ *Options) {
			p.Requests[1].Choice = 1
			p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: 4, Choice: 1})
		},
		"a team of two": func(p *Problem, _ *Options) {
			p.Teams = [][]int{{0, 1}}
			p.Candidates[0].Together = false
			p.Requests[0] = Request{Candidate: 0, Recruiter: 0, Meeting: 1, Team: 1}
			p.Requests[1] = Request{Candidate: 0, Recruiter: 1, Meeting: 1, Team: 1}
		},
		"a guest who may not come": func(p *Problem, _ *Options) { p.Requests[1].Optional = true },
	} {
		require.False(t, pairSearcher(t, pr, change).pairing, name)
	}

	pr.KempePairs = 0
	require.False(t, pairSearcher(t, pr, nil).pairing, "the same share everywhere")

	pr.Kempe, pr.KempePairs = 0, 0.8
	s := pairSearcher(t, pr, nil)
	require.False(t, s.pairing, "turned off, everywhere")
	require.Zero(t, s.kempe)
}

// An exchange brings nobody in: the search turns to that share once the best
// schedule cannot be better on who is met, looks every 50 moves, and does
// not turn back.
func TestTheExchangesComeOnceWhoIsMetIsSettled(t *testing.T) {
	t.Parallel()

	pr := DefaultProfile()
	pr.KempePairs = 0.05 // less than elsewhere is a share too
	s := pairSearcher(t, pr, nil)

	require.InDelta(t, 0.1, s.kempe, 0)
	require.Len(t, s.bound, 2)

	s.best.score = []int{s.bound[0] + 1, s.bound[1]}
	s.paceKempe(50)
	require.InDelta(t, 0.1, s.kempe, 0, "somebody may still come in")

	s.best.score = []int{s.bound[0], s.bound[1] + 9}
	s.paceKempe(99)
	require.InDelta(t, 0.1, s.kempe, 0, "not looked at each move")

	s.heldOut = []int{0}
	s.paceKempe(100)
	require.InDelta(t, 0.1, s.kempe, 0, "a candidate is held out")

	s.heldOut = nil
	s.paceKempe(100)
	require.InDelta(t, 0.05, s.kempe, 0)

	s.best.score = []int{s.bound[0] + 1, 0}
	s.paceKempe(150)
	require.InDelta(t, 0.05, s.kempe, 0, "once and for all")

	s.startKempe()
	require.InDelta(t, 0.1, s.kempe, 0, "another run starts again")
	require.True(t, s.pairing)

	// Two objectives on who is met come before the times: the first one alone
	// is not enough.
	s = pairSearcher(t, pr, func(_ *Problem, o *Options) {
		o.Objectives = []Objective{MinShortfall, MaxMeetings, MinRecruiterBreaks}
	})
	s.best.score = []int{s.bound[0], s.bound[1] + 1, 0}
	s.paceKempe(50)
	require.InDelta(t, 0.1, s.kempe, 0, "a meeting may still come in")

	s.best.score = []int{s.bound[0], s.bound[1], s.bound[2] + 1}
	s.paceKempe(100)
	require.InDelta(t, 0.05, s.kempe, 0)

	// Elsewhere, never.
	s = pairSearcher(t, pr, func(_ *Problem, o *Options) { o.Days = 2 })
	s.best.score = []int{s.bound[0], s.bound[1] + 9}
	s.paceKempe(50)
	require.InDelta(t, 0.1, s.kempe, 0)
}

// How many objectives that takes depends on their order: all those listed
// before the first one that the times decide.
func TestHowManyObjectivesTheExchangesWaitFor(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		objectives []Objective
		first      int // how many objectives come before the times
	}{
		{[]Objective{MaxMeetings, MinRecruiterBreaks}, 1},
		{[]Objective{MinShortfall, MaxMeetings, MinRecruiterIdle}, 2},
		{[]Objective{MaxCompleteCandidates, MaxMeetings, MinRecruiters, MinRecruiterHalfDays, MinInterviews}, 3},
		{[]Objective{MinRecruiterBreaks, MaxMeetings}, 0},
		{[]Objective{MaxMeetings, MinChanges, MinRecruiterBreaks}, 1},
		{[]Objective{MaxMeetings, MinChangedAgendas}, 1},
	} {
		s := pairSearcher(t, DefaultProfile(), func(_ *Problem, o *Options) { o.Objectives = c.objectives })
		require.Len(t, s.bound, len(c.objectives), "one criterion each")

		s.best.score = append([]int(nil), s.bound...)
		for i := c.first; i < len(s.bound); i++ {
			s.best.score[i]++
		}

		require.True(t, s.onlyTimes(), "%v: %d settled", c.objectives, c.first)

		if c.first > 0 {
			s.best.score[c.first-1]++
			require.False(t, s.onlyTimes(), "%v: %d settled", c.objectives, c.first-1)
		}
	}

	// What the search puts before the objectives counts too, and the guests
	// who come back are a matter of times.
	for _, c := range []struct {
		crit  []criterion
		score []int
		want  bool
	}{
		{[]criterion{{required: true}, {obj: MinRecruiterBreaks}}, []int{1, 0}, false},
		{[]criterion{{required: true}, {obj: MinRecruiterBreaks}}, []int{0, 1}, true},
		{[]criterion{{obj: MaxMeetings}, {returns: true}}, []int{0, 1}, true},
		{[]criterion{{obj: MaxMeetings}, {returns: true}}, []int{1, 1}, false},
	} {
		s := &searcher{crit: c.crit, bound: []int{0, 0}}
		s.best.score = c.score
		require.Equal(t, c.want, s.onlyTimes(), "%v, %v", c.crit, c.score)
	}

	// Nothing for an exchange to better.
	s := pairSearcher(t, DefaultProfile(), func(_ *Problem, o *Options) { o.Objectives = []Objective{MaxMeetings, MinRecruiters} })
	s.best.score = s.bound
	require.False(t, s.onlyTimes())
}

// The search goes by it, and a share given goes over it.
func TestAShareOfExchangesGivenGoesOverTheShape(t *testing.T) {
	t.Parallel()

	tried := func(so SearchOptions) float64 {
		// Everybody is served at once, but half the recruiters are away for
		// an hour each at another time: the breaks are never proven the
		// fewest, and the search goes on to its last move.
		p, o := forum()
		for h := range 4 {
			away := time.Duration(9+h) * time.Hour
			p.Recruiters[h].Availability = []Interval{{Start: 8 * time.Hour, End: away}, {Start: away + time.Hour, End: 14 * time.Hour}}
		}

		so.Iterations, so.Workers = 4000, 2

		var moves []MoveCount

		so.Moves = func(m []MoveCount) { moves = m }

		_, err := Search(t.Context(), p, o, so)
		require.NoError(t, err)

		all, exchanges := 0, 0

		for _, m := range moves {
			switch m.Move {
			case "kempe":
				exchanges = m.Tried
			case "ruin": // the last resort of the moves not drawn apart
				all = m.Tried
			}
		}

		require.Greater(t, all+exchanges, 1000, "the search goes on")

		return float64(exchanges) / float64(all+exchanges)
	}

	given := 0.1
	require.Greater(t, tried(SearchOptions{}), 0.7)
	require.Less(t, tried(SearchOptions{Kempe: &given}), 0.2)

	given = 0
	require.Zero(t, tried(SearchOptions{Kempe: &given}))
}
