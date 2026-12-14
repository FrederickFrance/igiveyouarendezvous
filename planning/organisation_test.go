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

// acme is a problem with an organisation: Acme sends Alice and Bruno, and
// asks for Rose and Sam, whom either may see; Bruno also asks for Tom, on
// his own account, and Carla, of no organisation, for Rose.
func acme() *planning.Problem {
	return &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Alice"}, {Name: "Bruno"}, {Name: "Carla"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 0, Recruiter: 1, Shared: 2},
			{Candidate: 1, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 1, Shared: 2},
			{Candidate: 1, Recruiter: 2},
			{Candidate: 2, Recruiter: 0},
		},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
	}
}

// What the meetings and the complete candidates count with an
// organisation: a meeting of Acme once, whichever delegate holds it; Acme
// as one candidate, complete when Rose and Sam are both seen, by one
// delegate or the other; Bruno complete with Tom, his own; Alice, who asks
// for nothing of her own, never. Held by two delegates, which Check
// refuses, a meeting of Acme still counts once: the counts take a list of
// delegates, not the first.
func TestAnOrganisationCountsAsOneCandidate(t *testing.T) {
	t.Parallel()

	p := acme()
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}

	require.NoError(t, p.Validate(o))

	iv := func(c, h, r, at int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{h}, Requests: []int{r}, Start: clock(at, 0), End: clock(at+1, 0)}
	}

	for _, tc := range []struct {
		name       string
		interviews []planning.Interview
		want       []int
		check      string
	}{
		{"shared out", []planning.Interview{iv(0, 0, 0, 9), iv(1, 1, 3, 9), iv(1, 2, 4, 10), iv(2, 0, 5, 10)}, []int{3, 4}, ""},
		{"all by Alice", []planning.Interview{iv(0, 0, 0, 9), iv(0, 1, 1, 10), iv(2, 0, 5, 10)}, []int{2, 3}, ""},
		{"Sam missing", []planning.Interview{iv(0, 0, 0, 9), iv(1, 2, 4, 10), iv(2, 0, 5, 10)}, []int{2, 3}, ""},
		{
			"Rose twice", []planning.Interview{iv(0, 0, 0, 9), iv(1, 0, 2, 10), iv(1, 1, 3, 11), iv(2, 0, 5, 11)}, []int{2, 3},
			"shared meeting 1 is held by [Alice Bruno]: one delegate holds a meeting of the organisation",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := &planning.Schedule{Interviews: tc.interviews}
			held := map[int]bool{}

			for _, iv := range tc.interviews {
				for _, r := range iv.Requests {
					held[r] = true
				}
			}

			for r := range p.Requests {
				if !held[r] {
					s.Unscheduled = append(s.Unscheduled, r)
				}
			}

			scores, err := planning.Evaluate(p, o, s)
			require.NoError(t, err)
			require.Equal(t, tc.want, values(scores))

			if tc.check == "" {
				require.NoError(t, planning.Check(p, o, s))
			} else {
				require.EqualError(t, planning.Check(p, o, s), tc.check)
			}
		})
	}
}

// The organisations are checked: a delegate of one organisation at most, a
// meeting of an organisation held by its delegates only, and of one
// organisation, and the copies of a delegate one meeting of theirs.
func TestTheOrganisationsAreChecked(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}

	for _, tc := range []struct {
		name   string
		change func(p *planning.Problem)
		want   string
	}{
		{"no delegates", func(p *planning.Problem) {
			p.Organisations = append(p.Organisations, planning.Organisation{Name: "Void"})
		}, "planning: organisation Void has no delegates"},
		{"a delegate twice", func(p *planning.Problem) {
			p.Organisations[0].Members = []int{0, 1, 0}
		}, "planning: organisation Acme: Alice is given twice"},
		{"two organisations", func(p *planning.Problem) {
			p.Organisations = append(p.Organisations, planning.Organisation{Name: "Bolt", Members: []int{1, 2}})
		}, "planning: Bruno is a delegate of Acme and of Bolt: of one organisation at most"},
		{"not a delegate", func(p *planning.Problem) {
			p.Requests[5].Shared = 1
		}, "planning: Carla holds a meeting of an organisation and is the delegate of none"},
		{"of two organisations", func(p *planning.Problem) {
			p.Organisations = append(p.Organisations, planning.Organisation{Name: "Bolt", Members: []int{2}})
			p.Requests[5].Shared = 1
		}, "planning: shared meeting 1 is of Acme and of Bolt: of one organisation only"},
		{"in two meetings", func(p *planning.Problem) {
			p.Requests[1].Shared = 1
		}, "planning: Alice holds shared meeting 1 in two meetings of theirs: it is one"},
		{"own and shared", func(p *planning.Problem) {
			p.Requests[3].Meeting, p.Requests[4].Meeting = 1, 1
		}, "planning: Bruno: a meeting or a choice is of their organisation or their own, not both"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := acme()
			tc.change(p)
			require.EqualError(t, p.Validate(o), tc.want)
		})
	}

	fair := o
	fair.Objectives = []planning.Objective{planning.MaxFairShare, planning.MaxMeetings}
	require.EqualError(t, acme().Validate(fair),
		"planning: fair-share does not share the meetings of the organisations out: leave one or the other out")
}

// TestOrganisationsAgainstBruteForce compares the search with every
// schedule there is on small problems with an organisation, whose two
// delegates share one or two meetings, with or without a guest, among
// meetings of their own and of other candidates.
func TestOrganisationsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := planning.RandomOrganisation(rand.New(rand.NewPCG(seed, 101)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: searchIterations})

			cancel()

			best := bestSchedule(t, p, o)
			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			for i, sc := range s.Scores {
				if sc.Objective.Maximised() && sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d: the best schedule beats the bound of %v", seed, sc.Objective)
				}
			}
		})
	}
}

// What remains after a schedule: a meeting of Acme that no delegate held,
// for every delegate; nothing of one a delegate held, the other delegate's
// copy included; and the organisations themselves.
func TestTheRemainingProblemKeepsTheMeetingsOfAnOrganisationNobodyHeld(t *testing.T) {
	t.Parallel()

	p := acme()
	s := &planning.Schedule{
		Interviews:  []planning.Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)}},
		Unscheduled: []int{1, 2, 3, 4, 5},
	}

	next := s.Remaining(p)
	require.Equal(t, p.Organisations, next.Organisations)
	require.Equal(t, []planning.Request{p.Requests[1], p.Requests[3], p.Requests[4], p.Requests[5]}, next.Requests,
		"Sam for Alice and Bruno, Tom for Bruno, Rose for Carla; not Rose for Bruno, Alice saw her")
}

// An organisation counts at its own priority and its own days left, not
// those of its delegates: Acme, of priority 3 (and Carla, of none, 1), on
// its last day (and nobody else known); without a priority, at 1, with
// Carla.
func TestAnOrganisationCountsAtItsOwnPriorityAndDaysLeft(t *testing.T) {
	t.Parallel()

	p := acme()
	p.Organisations[0].Priority, p.Organisations[0].DaysLeft = 3, 1
	p.Candidates[0].Priority, p.Candidates[1].Priority = 2, 2
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxPriorities, planning.MaxUrgency},
	}
	iv := func(c, h, r, at int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{h}, Requests: []int{r}, Start: clock(at, 0), End: clock(at+1, 0)}
	}
	s := &planning.Schedule{Interviews: []planning.Interview{iv(0, 0, 0, 9), iv(1, 1, 3, 9), iv(1, 2, 4, 10), iv(2, 0, 5, 10)}}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)

	type level struct {
		obj                   planning.Objective
		priority, days, value int
	}

	got := make([]level, len(scores))
	for i, sc := range scores {
		got[i] = level{sc.Objective, sc.Priority, sc.DaysLeft, sc.Value}
	}

	require.Contains(t, got, level{planning.MaxPriorities, 3, 0, 1}, "Acme at 3")
	require.Contains(t, got, level{planning.MaxPriorities, 2, 0, 1}, "Bruno at 2, Alice asking for nothing")
	require.Contains(t, got, level{planning.MaxPriorities, 1, 0, 1}, "Carla at 1")
	require.Contains(t, got, level{planning.MaxUrgency, 0, 1, 1}, "Acme on its last day")

	p.Organisations[0].Priority = 0
	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)

	for _, sc := range scores {
		if sc.Objective == planning.MaxPriorities && sc.Priority == 1 {
			require.Equal(t, 2, sc.Value, "Acme at 1, with Carla")
		}
	}
}

// A delegate's meeting fixed in the schedule to start from holds the
// meeting of the organisation: the other delegate does not hold it again,
// and Acme is complete once Sam is seen too.
func TestAFixedDelegateHoldsTheMeetingOfTheOrganisation(t *testing.T) {
	t.Parallel()

	p := acme()
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true},
	}}

	for seed := range uint64(5) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Start: start})
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
		require.Equal(t, []int{3, 4}, values(s.Scores), "seed %d: Acme, Bruno, Carla; Rose, Sam, Tom, Rose", seed)

		for _, iv := range s.Interviews {
			require.False(t, iv.Candidate == 1 && slices.Contains(iv.Recruiters, 0), "seed %d: Bruno sees Rose again", seed)
		}
	}
}
