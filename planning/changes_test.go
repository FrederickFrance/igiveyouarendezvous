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

// What the changes count, on a morning of two recruiters: Anne met them
// one after the other, Bruno met the first after her. An interview is kept
// when the same candidate meets the same recruiters from the same start to
// the same end, in whatever order the recruiters are written; anything
// else, moved, cancelled, joined to another or short of a recruiter, counts
// one, and so does one from the same start to another end. An interview of
// a candidate no longer in the problem is left out, and without a schedule
// to compare with nothing is counted.
func TestTheChangesCountWhatMovedOrWasCancelled(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 0},
		},
		JointGroups: [][]int{{0, 1}},
	}

	iv := func(c int, recruiters []int, requests []int, h int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: clock(h, 0), End: clock(h+1, 0)}
	}

	before := []planning.Interview{iv(0, []int{0}, []int{0}, 9), iv(0, []int{1}, []int{1}, 10), iv(1, []int{0}, []int{2}, 10)}

	for _, tc := range []struct {
		name     string
		previous []planning.Interview
		now      []planning.Interview
		want     int
	}{
		{"the same", before, before, 0},
		{"Bruno an hour later", before, []planning.Interview{before[0], before[1], iv(1, []int{0}, []int{2}, 11)}, 1},
		{"Bruno cancelled", before, before[:2], 1},
		{"Bruno for longer", before, []planning.Interview{before[0], before[1], {Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 30)}}, 1},
		{"Anne's two joined", before, []planning.Interview{iv(0, []int{0, 1}, []int{0, 1}, 9), before[2]}, 2},
		{"the recruiters in another order", []planning.Interview{iv(0, []int{1, 0}, []int{0, 1}, 9)}, []planning.Interview{iv(0, []int{0, 1}, []int{1, 0}, 9)}, 0},
		{"Sam no longer there", []planning.Interview{iv(0, []int{0, 1}, []int{0, 1}, 9)}, []planning.Interview{iv(0, []int{0}, []int{0}, 9)}, 1},
		{"the requests do not matter", before, []planning.Interview{iv(0, []int{0}, nil, 9), before[1], before[2]}, 0},
		{"a candidate no longer in the problem", append(slices.Clone(before), iv(2, []int{1}, nil, 9)), before, 0},
		{"one interview keeps one", append(slices.Clone(before), before[2]), before, 1},
		{"nothing to compare with", nil, before[:1], 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			o := planning.Options{Objectives: []planning.Objective{planning.MinChanges}}
			if tc.previous != nil {
				o.Previous = &planning.Schedule{Interviews: tc.previous}
			}

			scores, err := planning.Evaluate(p, o, &planning.Schedule{Interviews: tc.now})
			require.NoError(t, err)
			require.Equal(t, tc.want, scores[0].Value)
		})
	}
}

// What the changed agendas count, on the morning of the changes above, a
// third candidate, Carla, now asking for Sam: every person, candidate or
// recruiter, whose interviews are not what they were, each once, an
// interview moved, cancelled or added, joined to another or short of a
// recruiter. A candidate or a recruiter no longer in the problem is left
// out, and without a schedule to compare with nothing is counted.
func TestTheChangedAgendasCountThePeopleToTell(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 1},
		},
		JointGroups: [][]int{{0, 1}},
	}

	iv := func(c int, recruiters []int, requests []int, h int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: clock(h, 0), End: clock(h+1, 0)}
	}

	before := []planning.Interview{iv(0, []int{0}, []int{0}, 9), iv(0, []int{1}, []int{1}, 10), iv(1, []int{0}, []int{2}, 10)}

	for _, tc := range []struct {
		name     string
		previous []planning.Interview
		now      []planning.Interview
		want     int
	}{
		{"the same", before, before, 0},
		{"Bruno an hour later: Bruno and Rose", before, []planning.Interview{before[0], before[1], iv(1, []int{0}, []int{2}, 11)}, 2},
		{"Bruno cancelled: Bruno and Rose", before, before[:2], 2},
		{"Bruno for longer", before, []planning.Interview{before[0], before[1], {Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 30)}}, 2},
		{"Anne's two joined: Anne, Rose and Sam", before, []planning.Interview{iv(0, []int{0, 1}, []int{0, 1}, 9), before[2]}, 3},
		{"Bruno with Sam instead: Bruno, Rose and Sam", before, []planning.Interview{before[0], before[1], iv(1, []int{1}, nil, 11)}, 3},
		{"Carla added: Carla and Sam", before, append(slices.Clone(before), iv(2, []int{1}, []int{3}, 11)), 2},
		{"Anne's two moved: Anne, Rose and Sam, once each", before, []planning.Interview{iv(0, []int{0}, []int{0}, 11), iv(0, []int{1}, []int{1}, 12), before[2]}, 3},
		{"the recruiters in another order", []planning.Interview{iv(0, []int{1, 0}, []int{0, 1}, 9)}, []planning.Interview{iv(0, []int{0, 1}, []int{1, 0}, 9)}, 0},
		{"the requests do not matter", before, []planning.Interview{iv(0, []int{0}, nil, 9), before[1], before[2]}, 0},
		{"a candidate no longer in the problem", append(slices.Clone(before), iv(3, []int{1}, nil, 9)), before, 0},
		{"a recruiter no longer in the problem: Anne and Rose", append(before[1:], iv(0, []int{0, 2}, []int{0}, 9)), before, 2},
		{"one interview keeps one: Bruno and Rose", append(slices.Clone(before), before[2]), before, 2},
		{"nothing to compare with", nil, before, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			o := planning.Options{Objectives: []planning.Objective{planning.MinChangedAgendas}}
			if tc.previous != nil {
				o.Previous = &planning.Schedule{Interviews: tc.previous}
			}

			scores, err := planning.Evaluate(p, o, &planning.Schedule{Interviews: tc.now})
			require.NoError(t, err)
			require.Equal(t, tc.want, scores[0].Value)
		})
	}
}

// replanned draws a problem of randomCrossing, plans it, then changes it
// the way a week changes: a recruiter or a candidate with other hours, a
// request now optional, or a candidate more. It returns the problem
// changed, with the schedule of the first one to compare with and obj, an
// objective that compares with it, at a random place among some
// objectives, and that schedule.
func replanned(t *testing.T, rnd *rand.Rand, seed uint64, obj planning.Objective) (*planning.Problem, planning.Options, *planning.Schedule) {
	t.Helper()

	p, o := randomCrossing(rnd)
	for c := range p.Candidates { // the first plan must exist
		p.Candidates[c].Required = false
	}

	first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
	require.NoError(t, err, "seed %d", seed)

	windows := []planning.Interval{{Start: clock(8, 0), End: clock(9, 30)}, {Start: clock(9, 30), End: clock(11, 0)}, {Start: clock(8, 30), End: clock(10, 30)}}

	switch rnd.IntN(4) {
	case 0:
		h := rnd.IntN(len(p.Recruiters))
		p.Recruiters[h].Availability = []planning.Interval{windows[rnd.IntN(len(windows))]}
	case 1:
		c := rnd.IntN(len(p.Candidates))
		p.Candidates[c].Availability = []planning.Interval{windows[rnd.IntN(len(windows))]}
	case 2: // all of a choice alike (see Request.Choice)
		k := rnd.IntN(len(p.Requests))
		r := p.Requests[k]

		// The request, and the other alternatives of its choice.
		of := func(i int) bool {
			q := &p.Requests[i]

			return i == k || q.Candidate == r.Candidate && r.Choice > 0 && q.Choice == r.Choice && q.Meeting == r.Meeting
		}

		for i := range p.Requests {
			if of(i) {
				p.Requests[i].Optional = !r.Optional
			}
		}

		if p.Validate(o) != nil { // a guest's own length, say, which only a guest may have: undone
			for i := range p.Requests {
				if of(i) {
					p.Requests[i].Optional = r.Optional
				}
			}
		}
	default:
		p.Candidates = append(p.Candidates, planning.Candidate{Name: "D"})
		p.Requests = append(p.Requests, planning.Request{Candidate: len(p.Candidates) - 1, Recruiter: rnd.IntN(len(p.Recruiters))})
	}

	o.Previous = first
	o.Objectives = slices.Insert(slices.Clone(o.Objectives[:min(len(o.Objectives), 3)]), rnd.IntN(min(len(o.Objectives), 3)+1), obj)

	return p, o, first
}

// TestChangesAgainstBruteForce replans the small problems of the crossings
// after a change, from the schedule made before it and with the changes
// anywhere among the objectives, and compares the search with every
// schedule there is: first, the changes keep what can be kept; second or
// later, they must not cost what comes before them, which is what the
// search on those objectives alone, first, is for.
func TestChangesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o, first := replanned(t, rand.New(rand.NewPCG(seed, 73)), seed, planning.MinChanges)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: searchIterations, Start: first})

			cancel()

			best := bestSchedule(t, p, o)
			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			for i, sc := range s.Scores {
				if sc.Objective == planning.MinChanges {
					require.GreaterOrEqual(t, best.values[i], sc.Bound, "seed %d: the best schedule beats the bound of the changes", seed)
				}
			}
		})
	}
}

// TestChangedAgendasAgainstBruteForce is TestChangesAgainstBruteForce for
// the changed agendas: first, they keep every agenda they can as it was,
// the new candidate's interviews too, which they then leave out; second
// or later, they must not cost what comes before them.
func TestChangedAgendasAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o, first := replanned(t, rand.New(rand.NewPCG(seed, 89)), seed, planning.MinChangedAgendas)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: searchIterations, Start: first})

			cancel()

			best := bestSchedule(t, p, o)
			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			for i, sc := range s.Scores {
				if sc.Objective == planning.MinChangedAgendas {
					require.GreaterOrEqual(t, best.values[i], sc.Bound, "seed %d: the best schedule beats the bound of the agendas", seed)
				}
			}
		})
	}
}

// The progress of a replanning, the changes second, is told on all the
// objectives, the search on those before the changes included, and only
// when it is better on all of them, or as good and newly proven: whoever
// draws it sees one curve per objective, going the right way. The last
// report alone may come with the scores told before it: it tells the
// schedule the search returns, when it is another one (see
// TestTheProgressOfAReplanningTellsTheResultLast).
func TestTheProgressOfAReplanningTellsEveryObjective(t *testing.T) {
	t.Parallel()

	// Stream 83, seed 28: the search on all the objectives told a schedule
	// twice in a row with the same scores, the second one better for its
	// own criteria alone.
	cases := []struct{ seed, stream uint64 }{{28, 83}}
	for seed := range uint64(20) {
		cases = append(cases, struct{ seed, stream uint64 }{seed, 79})
	}

	for _, c := range cases {
		seed := c.seed
		p, o, first := replanned(t, rand.New(rand.NewPCG(seed, c.stream)), seed, planning.MinChanges)
		o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinChanges, planning.MinRecruiterSpan}

		var reports []planning.Progress

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 600, Workers: 1, Start: first, Progress: func(pr planning.Progress) {
			reports = append(reports, pr)
		}})
		require.NoError(t, err, "seed %d", seed)
		require.NotEmpty(t, reports, "seed %d", seed)
		require.Equal(t, s.Interviews, reports[len(reports)-1].Schedule.Interviews, "seed %d: the last told is the result", seed)

		for i, pr := range reports {
			objectives := make([]planning.Objective, len(pr.Scores))
			for k, sc := range pr.Scores {
				objectives[k] = sc.Objective
			}

			require.Equal(t, o.Objectives, objectives, "seed %d, report %d", seed, i)
			require.Equal(t, pr.Scores, pr.Schedule.Scores, "seed %d, report %d", seed, i)

			if i > 0 { // better, or as good and newly proven
				was := reports[i-1].Scores
				require.GreaterOrEqual(t, worse(t, was, pr.Scores), 0, "seed %d, report %d: worse than the one before", seed, i)

				if i < len(reports)-1 {
					require.NotEqual(t, proofs(was), proofs(pr.Scores), "seed %d, report %d: told twice", seed, i)
				}

				require.GreaterOrEqual(t, pr.Iterations, reports[i-1].Iterations, "seed %d, report %d", seed, i)
			}
		}
	}
}

// Anne met Rose at nine and Bruno met Sam at nine; now Anne comes at ten
// only, and Carla, new, asks for Rose or Sam. Anne's interview moves, which
// changes Anne's agenda and Rose's: Carla goes to Rose too, whose agenda
// changes anyway, not to Sam, whose agenda is left as it was. Three people
// to tell, not four.
func TestTheNewInterviewsGoWhereTheAgendasChangeAnyway(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose", Duration: time.Hour}, {Name: "Sam", Duration: time.Hour}},
		Candidates: []planning.Candidate{
			{Name: "Anne", Availability: []planning.Interval{{Start: clock(10, 0), End: clock(12, 0)}}},
			{Name: "Bruno"}, {Name: "Carla"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1},
			{Candidate: 2, Recruiter: 0, Choice: 1}, {Candidate: 2, Recruiter: 1, Choice: 1},
		},
	}
	previous := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{1}, Start: clock(9, 0), End: clock(10, 0)},
	}}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinChangedAgendas},
		Previous:   previous,
	}

	for seed := range uint64(5) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Start: previous})
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
		require.Equal(t, []int{3, 3}, values(s.Scores), "seed %d", seed)

		for _, iv := range s.Interviews {
			if iv.Candidate == 2 {
				require.Equal(t, []int{0}, iv.Recruiters, "seed %d: Carla with Rose", seed)
			}
		}
	}
}
