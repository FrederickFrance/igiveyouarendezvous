package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The search counts the candidates share by share as it goes, from the
// meetings each placement holds, starting every candidate at none: after
// every move its counts must be those Evaluate finds on the plans, level by
// level. A candidate kept as they are, from a schedule to start from, is
// never planned, so the search leaves them out of its counts, and Evaluate
// has them on top. Forgetting the start at none, or the candidates kept,
// or counting a placement on a share it does not hold, fails here at the
// first move that tells.
func TestTheFairSharesFollowThePlans(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 30) {
		rnd := rand.New(rand.NewPCG(seed, 67))
		p, o := randomForum(rnd)

		for i := range p.Requests { // a forum: some meetings are a bonus
			p.Requests[i].Optional = rnd.IntN(2) == 0
		}

		o.Rooms = 0
		o.Objectives = slices.Insert(o.Objectives, rnd.IntN(len(o.Objectives)+1), MaxFairShare)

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

		requireShares(t, s, o, seed, 0)

		for move := 1; move <= 200; move++ {
			s.log = s.log[:0]
			s.move()
			requireShares(t, s, o, seed, move)
		}
	}
}

// requireShares compares the counts of MaxFairShare of the search with
// those Evaluate finds on its plans and the interviews kept.
func requireShares(t *testing.T, s *searcher, o Options, seed uint64, move int) {
	t.Helper()

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	for _, plan := range s.plans {
		for _, pl := range plan {
			sched.Interviews = append(sched.Interviews, s.interview(pl))
		}
	}

	scores, err := Evaluate(s.in.p, o, sched)
	require.NoError(t, err)

	// The candidates kept count in Evaluate and not in the search.
	held := make([]bool, len(s.in.p.Requests))
	for _, iv := range s.fixed {
		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	got, asked := meetingsHeldBy(s.in.p, held), s.in.p.meetingsAsked()
	kept := map[share]int{}

	for c, pinned := range s.pinned {
		if pinned && asked[c] > 0 {
			kept[shareOf(got[c], asked[c])]++
		}
	}

	internal := s.score()
	k := 0

	for i, cr := range s.crit {
		if cr.obj != MaxFairShare {
			continue
		}

		for scores[k].Objective != MaxFairShare {
			k++
		}

		require.Equal(t, share{scores[k].Held, scores[k].Asked}, cr.share)
		require.Equal(t, scores[k].Value-kept[cr.share], internal[i],
			"the candidates with %d/%d, seed %d after move %d", cr.share.held, cr.share.asked, seed, move)

		k++
	}
}

// Inserting a candidate weighs every placement against holding nothing,
// which counts one on the share nought: a placement that holds part of
// what they asked for is the better, though it counts one on its share.
// Anne asks for Rose and Sam together, Victor, and Wanda, who is never
// there: three of four is the most she can get, and she gets it.
func TestAPartOfWhatIsAskedBeatsNothing(t *testing.T) {
	t.Parallel()

	hour := func(from int) []Interval {
		return []Interval{{Start: time.Duration(from) * time.Hour, End: time.Duration(from+1) * time.Hour}}
	}
	p := &Problem{
		Recruiters: []Recruiter{
			{Name: "Rose", Availability: hour(9)}, {Name: "Sam", Availability: hour(9)},
			{Name: "Victor", Availability: hour(10)}, {Name: "Wanda", Availability: []Interval{}},
		},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Optional: true},
			{Candidate: 0, Recruiter: 2, Optional: true},
			{Candidate: 0, Recruiter: 3, Optional: true},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxFairShare, MaxMeetings},
	}

	plan := fairSearcher(t, p, o, 1).bestPlacement(0)
	require.Len(t, plan, 2, "the duo and Victor")
}

// fairSearcher is a searcher of p and o, ready, with nothing placed.
func fairSearcher(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	prep, err := prepare(in, nil)
	require.NoError(t, err)

	s, err := newSearcher(in, seed)
	require.NoError(t, err)
	s.apply(prep)

	return s
}

// Two placements of a candidate on the same share are told apart by the
// objectives that come after the fair share, and those before it come
// first. Anne asks for Victor, free all day: the earliest hour wins when it
// comes after; nothing at all wins when the fewest recruiters come before,
// whatever the share.
func TestAPlacementWeighsTheOtherObjectives(t *testing.T) {
	t.Parallel()

	day := []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: day}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0, Optional: true}},
	}

	for seed := range uint64(4) {
		o := Options{Day: day, Duration: time.Hour, Objectives: []Objective{MaxFairShare, MinEndTimes}}
		s := fairSearcher(t, p, o, seed)

		plan := s.bestPlacement(0)
		require.Len(t, plan, 1)
		require.Equal(t, 9*time.Hour, s.interview(plan[0]).Start, "seed %d: the earliest, not one of the hours at random", seed)

		o.Objectives = []Objective{MinRecruiters, MaxFairShare}
		require.Nil(t, fairSearcher(t, p, o, seed).bestPlacement(0), "seed %d: Victor stays at home", seed)
	}
}
