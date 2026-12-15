package planning_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// indexed returns three problems that hold every kind of index a problem
// has, each valid: recruiters brought along, a panel, a joint group and a
// precedence; a team; an organisation.
func indexed() []*planning.Problem {
	five := []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"}, {Name: "Val"}, {Name: "Wes"}}
	two := []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}}

	return []*planning.Problem{{
		Recruiters:  five,
		Candidates:  two,
		Panels:      [][]int{{2, 3}},
		JointGroups: [][]int{{0, 4}},
		Precedences: []planning.Precedence{{Before: 0, After: 1}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 1, With: []int{4}}, {Candidate: 0, Recruiter: 2}, {Candidate: 0, Recruiter: 3},
			{Candidate: 1, Recruiter: 0},
		},
	}, {
		Recruiters: five,
		Candidates: two,
		Teams:      [][]int{{2, 3}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 1, Recruiter: 2, Meeting: 1, Team: 1}, {Candidate: 1, Recruiter: 3, Meeting: 1, Team: 1},
		},
	}, {
		Recruiters:    five,
		Candidates:    two,
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests:      []planning.Request{{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 0, Shared: 1}},
	}}
}

// slots returns a way to reach each index of p, by name: the field of a
// request, a member of a group, the end of a precedence. The number of a
// shared meeting is not an index, any number above zero names one, and
// only a negative one is wrong.
func slots(p *planning.Problem) map[string]func(*planning.Problem) *int {
	out := map[string]func(*planning.Problem) *int{}

	for i := range p.Requests {
		out[fmt.Sprintf("request %d candidate", i)] = func(q *planning.Problem) *int { return &q.Requests[i].Candidate }
		out[fmt.Sprintf("request %d recruiter", i)] = func(q *planning.Problem) *int { return &q.Requests[i].Recruiter }
		out[fmt.Sprintf("request %d team", i)] = func(q *planning.Problem) *int { return &q.Requests[i].Team }
		out[fmt.Sprintf("request %d shared meeting", i)] = func(q *planning.Problem) *int { return &q.Requests[i].Shared }

		for j := range p.Requests[i].With {
			out[fmt.Sprintf("request %d along %d", i, j)] = func(q *planning.Problem) *int { return &q.Requests[i].With[j] }
		}
	}

	groups := map[string]func(*planning.Problem) [][]int{
		"panel":       func(q *planning.Problem) [][]int { return q.Panels },
		"team":        func(q *planning.Problem) [][]int { return q.Teams },
		"joint group": func(q *planning.Problem) [][]int { return q.JointGroups },
	}
	for name, of := range groups {
		for g, group := range of(p) {
			for k := range group {
				out[fmt.Sprintf("%s %d member %d", name, g, k)] = func(q *planning.Problem) *int { return &of(q)[g][k] }
			}
		}
	}

	for g, org := range p.Organisations {
		for k := range org.Members {
			out[fmt.Sprintf("organisation %d member %d", g, k)] = func(q *planning.Problem) *int { return &q.Organisations[g].Members[k] }
		}
	}

	for i := range p.Precedences {
		out[fmt.Sprintf("precedence %d before", i)] = func(q *planning.Problem) *int { return &q.Precedences[i].Before }
		out[fmt.Sprintf("precedence %d after", i)] = func(q *planning.Problem) *int { return &q.Precedences[i].After }
	}

	return out
}

// clone copies p deep enough for one index of it to change.
func clone(p *planning.Problem) *planning.Problem {
	q := *p
	q.Requests = make([]planning.Request, len(p.Requests))

	copy(q.Requests, p.Requests)

	for i := range q.Requests {
		q.Requests[i].With = append([]int(nil), p.Requests[i].With...)
	}

	deep := func(groups [][]int) [][]int {
		var out [][]int
		for _, g := range groups {
			out = append(out, append([]int(nil), g...))
		}

		return out
	}
	q.Panels, q.Teams, q.JointGroups = deep(p.Panels), deep(p.Teams), deep(p.JointGroups)
	q.Organisations = append([]planning.Organisation(nil), p.Organisations...)

	for i := range q.Organisations {
		q.Organisations[i].Members = append([]int(nil), p.Organisations[i].Members...)
	}

	q.Precedences = append([]planning.Precedence(nil), p.Precedences...)

	return &q
}

// An index out of range, wherever it is in the problem, is an error of
// Validate and of Search, and never a panic: a file written by hand or by a
// model gets these wrong, and the checker is what is run on it first.
func TestAnIndexOutOfRangeIsAnErrorAndNotAPanic(t *testing.T) {
	t.Parallel()

	o := planning.Options{
		Day:      []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration: 30 * time.Minute,
	}

	for n, p := range indexed() {
		require.NoError(t, p.Validate(o), "problem %d", n)

		for name, at := range slots(p) {
			for _, bad := range []int{-1, 1000} {
				if bad > 0 && strings.HasSuffix(name, "shared meeting") {
					continue
				}

				q := clone(p)
				*at(q) = bad

				require.NotPanics(t, func() {
					require.Error(t, q.Validate(o), "problem %d, %s at %d", n, name, bad)
					_, err := planning.Search(t.Context(), q, o, planning.SearchOptions{Iterations: 1})
					require.Error(t, err, "problem %d, %s at %d", n, name, bad)
					_ = q.Doubts(o)
				}, "problem %d, %s at %d", n, name, bad)
			}
		}
	}
}

// Two indexes out of range need a second request to be reached: a request
// with no team in a meeting with a team, whose recruiter is unknown; and a
// candidate unknown who meets a panel with two ranks. Both were named, in
// the message of the check that saw them, before any check of the indexes.
func TestAnIndexOutOfRangeReachedThroughAnotherCheckIsAnError(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute}

	team := indexed()[1]
	team.Requests = append(team.Requests, planning.Request{Candidate: 1, Recruiter: 1000, Meeting: 1})

	panel := indexed()[0]
	panel.Requests = append(panel.Requests,
		planning.Request{Candidate: 1000, Recruiter: 2, Rank: 1}, planning.Request{Candidate: 1000, Recruiter: 3, Rank: 2})

	for name, p := range map[string]*planning.Problem{"one along a team": team, "a panel at two ranks": panel} {
		require.NotPanics(t, func() {
			require.ErrorContains(t, p.Validate(o), "unknown candidate or recruiter", name)
		}, name)
	}
}

// Evaluate refuses a problem that does not hold together and a schedule
// whose indexes name nobody, and never panics on them; a schedule that
// breaks a rule it evaluates all the same.
func TestEvaluateRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute}
	p := indexed()[0]

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 200, Seed: 1})
	require.NoError(t, err)
	require.NotEmpty(t, s.Interviews)

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)

	copyOf := func() *planning.Schedule {
		c := *s
		c.Interviews = nil

		for _, iv := range s.Interviews {
			iv.Requests, iv.Recruiters = slices.Clone(iv.Requests), slices.Clone(iv.Recruiters)
			c.Interviews = append(c.Interviews, iv)
		}

		c.Unscheduled = slices.Clone(s.Unscheduled)

		return &c
	}

	for name, spoil := range map[string]func(*planning.Schedule){
		"candidate":          func(c *planning.Schedule) { c.Interviews[0].Candidate = 1000 },
		"negative candidate": func(c *planning.Schedule) { c.Interviews[0].Candidate = -1 },
		"request":            func(c *planning.Schedule) { c.Interviews[0].Requests[0] = 1000 },
		"negative request":   func(c *planning.Schedule) { c.Interviews[0].Requests[0] = -1 },
		"recruiter":          func(c *planning.Schedule) { c.Interviews[0].Recruiters[0] = 1000 },
		"unscheduled":        func(c *planning.Schedule) { c.Unscheduled = append(c.Unscheduled, 1000) },
	} {
		c := copyOf()
		spoil(c)

		require.NotPanics(t, func() {
			_, err := planning.Evaluate(p, o, c)
			require.Error(t, err, name)
		}, name)
	}

	q := clone(p)
	q.Requests[0].Recruiter = 1000
	require.NotPanics(t, func() {
		_, err := planning.Evaluate(q, o, s)
		require.ErrorContains(t, err, "unknown candidate or recruiter")
	}, "a problem that does not hold together")

	// Two interviews of Ana at once break a rule, and are still evaluated.
	c := copyOf()
	for i := range c.Interviews {
		if c.Interviews[i].Candidate == 0 {
			c.Interviews[i].Start, c.Interviews[i].End = s.Interviews[0].Start, s.Interviews[0].End
		}
	}

	again, err := planning.Evaluate(p, o, c)
	require.NoError(t, err)
	require.Len(t, again, len(scores))
}

// The planning takes a year at most: the grids of a longer period fill the
// memory before anything is planned.
func TestAPeriodOfMoreThanAYearIsRefused(t *testing.T) {
	t.Parallel()

	p := indexed()[1]
	o := planning.Options{Day: []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute}

	o.Days = planning.MaxDays
	require.NoError(t, p.Validate(o))

	o.Days = planning.MaxDays + 1
	require.ErrorContains(t, p.Validate(o), "a period of 367 days: 366 at most")
}

// The ends of four hundred interviews on the last day of a year add up past
// the largest time.Duration; Evaluate counts them in minutes all the same.
func TestTheEndsOfALongPeriodAddUpInMinutes(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Sam"}}}
	s := &planning.Schedule{}
	last := time.Duration(planning.MaxDays-1)*planning.DayLength + 10*time.Hour

	for c := range 400 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("C", c)})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		s.Interviews = append(s.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: last - time.Hour, End: last,
		})
	}

	o := planning.Options{
		Days:       planning.MaxDays,
		Day:        []planning.Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MinEndTimes},
	}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 400*int(last/time.Minute), scores[0].Value)
}

// The scores the search gives are those Evaluate gives of its schedule: it
// counts them without checking the problem again, which it has checked
// once.
func TestTheScoresOfTheSearchAreThoseOfEvaluate(t *testing.T) {
	t.Parallel()

	o := planning.Options{
		Day: []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings, planning.MinEndTimes, planning.MinRecruiterSpan},
	}

	for n, p := range indexed() {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
		require.NoError(t, err, "problem %d", n)

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)

		for i := range scores {
			require.Equal(t, scores[i].Value, s.Scores[i].Value, "problem %d, %v", n, scores[i].Objective)
		}
	}
}
