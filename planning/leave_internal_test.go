package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sessionByHalfDays draws a recruiting session by half-days: one or two
// days with a lunch break or without one, three to five recruiters there
// in the morning, in the afternoon or all day, six to twelve candidates of
// one half-day or of the whole day who each meet one to three recruiters,
// interviews of one to three slots, and the ends of the candidates' days
// after the meetings, with the objectives given after them.
func sessionByHalfDays(rnd *rand.Rand, then ...Objective) (*Problem, Options) {
	day := []Interval{{Start: 9 * time.Hour, End: 15 * time.Hour}}
	halves := []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}, {Start: 12 * time.Hour, End: 15 * time.Hour}}

	if rnd.IntN(2) == 0 {
		day = []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}, {Start: 13*time.Hour + 30*time.Minute, End: 16*time.Hour + 30*time.Minute}}
		halves = day
	}

	p := &Problem{}

	for h := range 3 + rnd.IntN(3) {
		r := Recruiter{Name: fmt.Sprint("R", h+1)}
		if k := rnd.IntN(4); k < 2 {
			r.Availability = halves[k : k+1]
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	for c := range 6 + rnd.IntN(7) {
		cand := Candidate{Name: fmt.Sprint("c", c+1)}
		if k := rnd.IntN(3); k < 2 {
			cand.Availability = halves[k : k+1]
		}

		p.Candidates = append(p.Candidates, cand)

		for _, h := range rnd.Perm(len(p.Recruiters))[:1+rnd.IntN(3)] {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	step := time.Duration(15+15*rnd.IntN(2)) * time.Minute

	return p, Options{
		Days:       1 + rnd.IntN(2),
		Day:        day,
		Step:       step,
		Duration:   step * time.Duration(1+rnd.IntN(3)),
		MaxGap:     Gap{Duration: []time.Duration{NoLimit, time.Hour}[rnd.IntN(2)]},
		Objectives: append([]Objective{MaxMeetings, MinCandidateDayEnds}, then...),
	}
}

// TestTheEndsOfTheCandidatesDaysFollowTheMoves walks the moves of the
// search on sessions by half-days and, after each, reads the ends of the
// candidates' days in the schedule as it stands: what the search keeps is
// what Evaluate counts.
func TestTheEndsOfTheCandidatesDaysFollowTheMoves(t *testing.T) {
	t.Parallel()

	changes, twoDays := 0, 0

	for seed := range deepSeeds(t, 30) {
		p, o := sessionByHalfDays(rand.New(rand.NewPCG(seed, 61)), MinRecruiterSpan)
		require.NoError(t, p.Validate(o), "seed %d", seed)

		s := gatherer(t, p, o, seed)
		s.greedy()

		last := -1

		for move := range 150 {
			if move > 0 {
				s.log = s.log[:0]
				s.move()
			}

			sched := standing(s)
			require.NoError(t, checkRules(p, o, sched), "seed %d, move %d", seed, move)

			scores, err := Evaluate(p, o, sched)
			require.NoError(t, err)

			at := slices.IndexFunc(scores, func(sc Score) bool { return sc.Objective == MinCandidateDayEnds })
			got := s.score()[s.candEndAt]
			require.Equal(t, scores[at].Value, got, "seed %d, move %d", seed, move)

			if last >= 0 && got != last {
				changes++
			}

			last = got

			for _, plan := range s.plans {
				if len(plan) > 1 && s.in.day[plan[0].start] != s.in.day[plan[len(plan)-1].start] {
					twoDays++
				}
			}
		}
	}

	require.Positive(t, changes, "moves that change when the candidates leave")
	require.Positive(t, twoDays, "candidates who come on two days")
}

// TestThePlacementWeighsWhenTheCandidateLeaves takes each candidate out in
// turn and has the search place them again: the node of the placement it
// returns, built interview after interview as the search weighed it, says
// when the candidate leaves, as the plan does once it is theirs.
func TestThePlacementWeighsWhenTheCandidateLeaves(t *testing.T) {
	t.Parallel()

	several := 0

	for seed := range deepSeeds(t, 30) {
		p, o := sessionByHalfDays(rand.New(rand.NewPCG(seed, 61)))
		s := gatherer(t, p, o, seed)
		s.greedy()

		for range 40 {
			s.log = s.log[:0]
			s.move()
		}

		dst := make([]int, len(s.crit))

		for c := range p.Candidates {
			s.log = s.log[:0]
			s.set(c, nil)

			plan := s.bestPlacement(c)
			if plan == nil {
				continue
			}

			var n node
			for _, pl := range plan {
				n = s.extend(n, pl.option, pl.start)
			}

			s.vector(dst, c, &n)

			before := s.score()[s.candEndAt]
			s.set(c, plan)

			require.Equal(t, s.score()[s.candEndAt]-before, dst[s.candEndAt], "seed %d, candidate %d, plan %v", seed, c, plan)

			if len(plan) > 1 {
				several++
			}
		}
	}

	require.Positive(t, several, "candidates with several interviews")
}

// TestWithoutTheEndsOfTheCandidatesDaysNothingIsCounted keeps the count out
// of the placements when the objective is not asked for: every placement
// the search weighs comes through there.
func TestWithoutTheEndsOfTheCandidatesDaysNothingIsCounted(t *testing.T) {
	t.Parallel()

	p, o := sessionByHalfDays(rand.New(rand.NewPCG(1, 61)))
	o.Objectives = []Objective{MaxMeetings, MinEndTimes}

	s := gatherer(t, p, o, 1)
	require.Negative(t, s.candEndAt)

	opt := s.optionsOf[0][0]
	n := s.then(node{}, opt, s.in.options[opt].starts[0])
	require.Positive(t, n.endSum)
	require.Zero(t, n.lastEnds)

	o.Objectives = []Objective{MaxMeetings, MinCandidateDayEnds}
	s = gatherer(t, p, o, 1)

	opt = s.optionsOf[0][0]
	n = s.then(node{}, opt, s.in.options[opt].starts[0])
	require.Equal(t, s.clockEnd(s.in.options[opt].starts[0], s.in.options[opt].length), n.lastEnds)
}
