package planning

import (
	"math/rand/v2"
	"slices"
	"testing"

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
			first, err := newSearcher(in, seed)
			require.NoError(t, err, "seed %d", seed)

			prep, err := prepare(in, nil)
			require.NoError(t, err, "seed %d", seed)

			first.apply(prep)
			first.greedy()

			start = &Schedule{}
			for _, pl := range first.plans[0] {
				iv := first.interview(pl)
				iv.Fixed = true
				start.Interviews = append(start.Interviews, iv)
			}
		}

		prep, err := prepare(in, start)
		require.NoError(t, err, "seed %d", seed)

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)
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
