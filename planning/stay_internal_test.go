package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// sessionForStays is a session of sessionByHalfDays (see there) asked for
// the stays of the candidates, with at times a break in the day, a day
// written in two parts that touch, the first of two days kept for the
// interviews already fixed (Options.NotBefore), and candidates free in two
// parts of a morning, so that their arrival is not always the opening.
func sessionForStays(rnd *rand.Rand, then ...Objective) (*Problem, Options) {
	p, o := sessionByHalfDays(rnd)
	o.Objectives = append([]Objective{MaxMeetings, MinCandidateStays}, then...)

	if len(o.Day) == 1 {
		switch rnd.IntN(3) {
		case 0:
			o.Breaks = []Interval{{Start: 12 * time.Hour, End: 12*time.Hour + 30*time.Minute}}
		case 1: // a day written in two parts that touch, which the options join
			o.Day = []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}, {Start: 12 * time.Hour, End: 15 * time.Hour}}
		}
	}

	if o.Days == 2 && rnd.IntN(2) == 0 {
		o.NotBefore = 1
	}

	for c := range p.Candidates {
		if rnd.IntN(4) == 0 {
			p.Candidates[c].Availability = []Interval{
				{Start: 9 * time.Hour, End: 10 * time.Hour}, {Start: 10*time.Hour + 30*time.Minute, End: 12 * time.Hour},
			}
		}
	}

	return p, o
}

// The runs of free slots of the search and the free parts of the times are
// the same arrivals: at every slot a candidate is free, and at a slot they
// are not, for a fixed interview kept there, which arrives when it starts.
func TestTheRunsAreTheFreeParts(t *testing.T) {
	t.Parallel()

	split, late := 0, 0

	for seed := range deepSeeds(t, 30) {
		p, o := sessionForStays(rand.New(rand.NewPCG(seed, 62)))
		require.NoError(t, p.Validate(o), "seed %d", seed)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		withDefaults, err := o.withDefaults()
		require.NoError(t, err)

		for c := range p.Candidates {
			parts := p.freeParts(c, withDefaults)
			if len(parts) > withDefaults.days() {
				split++
			}

			for t0 := range in.g.slots {
				at := in.g.time(t0)
				require.Equal(t, arrival(parts, at), time.Duration(in.minute[in.arrival(c, t0)])*time.Minute, "seed %d, candidate %d, slot %d", seed, c, t0)

				if in.availC[c][t0] && in.arrival(c, t0) != t0 && in.minute[in.arrival(c, t0)]%(24*60) > 9*60 {
					late++
				}
			}
		}
	}

	require.Positive(t, split, "candidates free in several parts of a day")
	require.Positive(t, late, "arrivals after the opening")
}

// TestTheStaysFollowTheMoves walks the moves of the search on sessions by
// half-days and, after each, reads the stays of the candidates in the
// schedule as it stands: what the search keeps is what Evaluate counts.
func TestTheStaysFollowTheMoves(t *testing.T) {
	t.Parallel()

	changes := 0

	for seed := range deepSeeds(t, 30) {
		p, o := sessionForStays(rand.New(rand.NewPCG(seed, 62)), MinRecruiterSpan)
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

			at := slices.IndexFunc(scores, func(sc Score) bool { return sc.Objective == MinCandidateStays })
			got := s.score()[s.stayAt]
			require.Equal(t, scores[at].Value, got, "seed %d, move %d", seed, move)

			if last >= 0 && got != last {
				changes++
			}

			last = got
		}
	}

	require.Positive(t, changes, "moves that change the stays")
}

// TestThePlacementWeighsTheStay takes each candidate out in turn and has the
// search place them again: the node of the placement it returns says what
// the candidate stays, as the plan does once it is theirs.
func TestThePlacementWeighsTheStay(t *testing.T) {
	t.Parallel()

	several := 0

	for seed := range deepSeeds(t, 30) {
		p, o := sessionForStays(rand.New(rand.NewPCG(seed, 62)))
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

			before := s.score()[s.stayAt]
			s.set(c, plan)

			require.Equal(t, s.score()[s.stayAt]-before, dst[s.stayAt], "seed %d, candidate %d, plan %v", seed, c, plan)

			if len(plan) > 1 {
				several++
			}
		}
	}

	require.Positive(t, several, "candidates with several interviews")
}

// TestWithoutTheStaysNothingIsCounted keeps the stays out of the placements,
// and the runs out of the instance, when the objective is not asked for:
// every placement the search weighs comes through there.
func TestWithoutTheStaysNothingIsCounted(t *testing.T) {
	t.Parallel()

	p, o := sessionForStays(rand.New(rand.NewPCG(1, 62)))
	o.Objectives = []Objective{MaxMeetings, MinCandidateDayEnds}

	s := gatherer(t, p, o, 1)
	require.Negative(t, s.stayAt)
	require.Nil(t, s.in.freeRuns)

	opt := s.optionsOf[0][0]
	start := s.in.options[opt].starts[0]
	n := s.then(node{}, opt, start)
	require.Positive(t, n.lastEnds)
	require.Zero(t, n.stays)

	o.Objectives = []Objective{MaxMeetings, MinCandidateStays}
	s = gatherer(t, p, o, 1)

	opt = s.optionsOf[0][0]
	start = s.in.options[opt].starts[0]
	n = s.then(node{}, opt, start)
	arrive := s.in.minute[s.in.arrival(s.in.options[opt].candidate, start)] - s.in.day[start]*int(DayLength/time.Minute)
	require.Equal(t, s.clockEnd(start, s.in.options[opt].length)-arrive, n.stays)
}
