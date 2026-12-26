package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The search counts the meetings held with each recruiter as the plans are
// marked, and the recruiters share by share in score: after every move its
// counts must be those Evaluate finds on the plans and the interviews kept,
// level by level. Half the problems are a forum where a meeting may be a
// bonus and a choice counts for nobody, the others have an organisation
// whose meetings any delegate may hold; the first candidate's interviews
// are kept as they are in one problem in three. Forgetting the interviews
// kept, counting a meeting of the organisation for each copy, or a request
// that counts for nobody, fails here at the first move that tells. In one
// forum in two, the candidates' fair share is among the objectives too,
// before or after: the criteria of both are left out of what each placement
// counts, and those of MaxFairShare must still be those Evaluate finds.
func TestTheRecruiterSharesFollowThePlans(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 60) {
		rnd := rand.New(rand.NewPCG(seed, 79))

		var p *Problem

		var o Options

		if seed%2 == 0 {
			p, o = randomForum(rnd)
			for i := range p.Requests { // a forum: some meetings are a bonus
				p.Requests[i].Optional = rnd.IntN(2) == 0
			}

			// A choice between the first two recruiters of a candidate, one
			// time in three: asked of whichever comes, it counts for nobody.
			for i := 0; i+1 < len(p.Requests); i++ {
				a, b := &p.Requests[i], &p.Requests[i+1]
				if a.Candidate == b.Candidate && (i == 0 || p.Requests[i-1].Candidate != a.Candidate) && rnd.IntN(3) == 0 {
					a.Meeting, a.Choice = 1, 1
					b.Meeting, b.Choice, b.Optional = 1, 1, a.Optional
				}
			}

			o.Rooms = 0

			if seed%4 == 0 {
				o.Objectives = slices.Insert(slices.Clone(o.Objectives), rnd.IntN(len(o.Objectives)+1), MaxFairShare)
			}
		} else {
			p, o = randomOrganisation(rnd)
		}

		o.Objectives = slices.Insert(slices.Clone(o.Objectives), rnd.IntN(len(o.Objectives)+1), MaxRecruiterFairShare)
		both := slices.Contains(o.Objectives, MaxFairShare)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		var start *Schedule

		if seed%3 == 0 { // the first candidate's interviews, kept as they are
			first := newSearcher(in, seed)

			prep := prepare(in, nil)

			first.apply(prep)
			first.greedy()

			start = &Schedule{}
			for _, pl := range first.plans[0] {
				iv := first.interview(pl)
				iv.Fixed = true
				start.Interviews = append(start.Interviews, iv)
			}
		}

		prep := prepare(in, start)

		s := newSearcher(in, seed)
		s.apply(prep)
		s.greedy()

		requireRecruiterShares(t, s, o, seed, 0)

		for move := 1; move <= 200; move++ {
			s.log = s.log[:0]
			s.move()

			if move%5 == 0 { // the undoing too
				s.undo()
			}

			requireRecruiterShares(t, s, o, seed, move)

			if both {
				requireShares(t, s, o, seed, move)
			}
		}
	}
}

// requireRecruiterShares compares the counts of MaxRecruiterFairShare of the
// search with those Evaluate finds on its plans and the interviews kept.
func requireRecruiterShares(t *testing.T, s *searcher, o Options, seed uint64, move int) {
	t.Helper()

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	for _, plan := range s.plans {
		for _, pl := range plan {
			sched.Interviews = append(sched.Interviews, s.interview(pl))
		}
	}

	scores, err := Evaluate(s.in.p, o, sched)
	require.NoError(t, err)

	internal := s.score()
	k, levels := 0, 0

	for i, cr := range s.crit {
		if cr.obj != MaxRecruiterFairShare {
			continue
		}

		for scores[k].Objective != MaxRecruiterFairShare {
			k++
		}

		require.Equal(t, share{scores[k].Held, scores[k].Asked}, cr.share)
		require.Equal(t, scores[k].Value, internal[i],
			"the recruiters with %d/%d, seed %d after move %d", cr.share.held, cr.share.asked, seed, move)

		k++
		levels++
	}

	require.Positive(t, levels, "seed %d: some meeting is asked of a recruiter by name", seed)
}

// The placements see the shares of the recruiters when they are the first
// of the objectives of the problem, and then only: the vector of a plan
// gets what the plan changes of them — Victor, asked by three guests,
// leaves the share of nobody met for that of one in three — and behind
// another objective, or without the shares, it is left as it was. A
// required candidate, or a guest who stays with the visit, puts a
// criterion of the search before those of the shares, which are the first
// objective all the same; an objective that counts nothing in the problem
// and comes first — the urgency, nobody having days left — makes them the
// second. The counts of the meetings held are those of before in every
// case.
func TestThePlacementsSeeTheSharesWhenTheyRankFirst(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name       string
		objectives []Objective
		required   bool
		continuous bool
		sees       bool
	}{
		{name: "alone", objectives: []Objective{MaxRecruiterFairShare}, sees: true},
		{name: "first", objectives: []Objective{MaxRecruiterFairShare, MaxPriorities}, sees: true},
		{name: "first, a required candidate", objectives: []Objective{MaxRecruiterFairShare}, required: true, sees: true},
		{name: "first, a guest who stays", objectives: []Objective{MaxRecruiterFairShare}, continuous: true, sees: true},
		{name: "second", objectives: []Objective{MaxPriorities, MaxRecruiterFairShare}},
		{name: "second, a required candidate", objectives: []Objective{MaxPriorities, MaxRecruiterFairShare}, required: true},
		{name: "behind the urgency of nobody", objectives: []Objective{MaxUrgency, MaxRecruiterFairShare}},
		{name: "no objective", objectives: []Objective{MaxPriorities, MinRecruiterSpan}},
	} {
		p := &Problem{Recruiters: []Recruiter{{Name: "Victor"}, {Name: "Wanda", Continuous: c.continuous}}}

		for g := range 3 {
			p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("guest ", g)})
			p.Requests = append(p.Requests, Request{Candidate: g, Recruiter: 0, Optional: true})
		}

		// Somebody meets Wanda: required or not, with Wanda as a guest who
		// stays or as anybody.
		p.Candidates = append(p.Candidates, Candidate{Name: "the visit", Required: c.required})
		p.Requests = append(p.Requests, Request{Candidate: 3, Recruiter: 0}, Request{Candidate: 3, Recruiter: 1, Optional: c.continuous})

		o := Options{
			Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}, Duration: time.Hour,
			Objectives: c.objectives,
		}

		in, err := newInstance(p, o)
		require.NoError(t, err, c.name)

		s := newSearcher(in, 1)
		s.prof = DefaultProfile()
		s.retime, s.exact, s.kempe = s.prof.Retime, s.prof.Exact, s.prof.Kempe
		s.cutAt(s.prof.CutFrom)
		s.apply(prepare(in, nil))

		if c.required || c.continuous {
			require.True(t, s.crit[0].required || s.crit[0].broken, "%s: no criterion of the search comes first: the test tests nothing", c.name)
		}

		option := slices.IndexFunc(in.options, func(o option) bool { return o.candidate == 0 && len(o.requests) == 1 })
		require.GreaterOrEqual(t, option, 0, c.name)

		held := slices.Clone(s.rfHeld)
		vec := make([]int, len(s.crit))
		s.recruiterSharesOf(vec, []placed{{option: option, start: in.options[option].starts[0]}})

		require.Equal(t, held, s.rfHeld, "%s: the meetings held are counted by the plans that are marked", c.name)

		if !c.sees {
			require.Equal(t, make([]int, len(s.crit)), vec, c.name)

			continue
		}

		down, up := slices.Index(vec, -1), slices.Index(vec, 1)
		require.GreaterOrEqual(t, down, s.rfFrom, "%s: Victor leaves a share", c.name)
		require.GreaterOrEqual(t, up, s.rfFrom, "%s: for another", c.name)
		require.Less(t, max(down, up), s.rfTo, "%s: among the criteria of the shares", c.name)

		vec[down], vec[up] = 0, 0
		require.Equal(t, make([]int, len(s.crit)), vec, "%s: and nothing else", c.name)
	}
}
