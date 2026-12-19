package planning

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestAHoleKeepsWhatIsAround cuts the fourth to sixth interviews of the hero
// out, again and again: the first three and the last four are where they
// were, and the plan stays whole.
func TestAHoleKeepsWhatIsAround(t *testing.T) {
	t.Parallel()

	changed := 0

	for seed := range uint64(5) {
		s := hero(t, seed)
		s.cutFrom = 8

		for range 30 {
			old := byTime(s.plans[0])

			s.log = s.log[:0]
			s.hole(0, old, 3, 6)

			plan := byTime(s.plans[0])
			require.Len(t, plan, 10, "seed %d", seed)
			require.Equal(t, old[:3], plan[:3], "seed %d: the beginning is kept", seed)
			require.Equal(t, old[6:], plan[6:], "seed %d: the end is kept", seed)

			if !slices.Equal(old, plan) {
				changed++
			}
		}
	}

	require.Positive(t, changed, "some holes change the plan")
}

// TestAHoleIsFilledBetween asks for the plans of the hero that begin with
// its first three interviews and end with its last four: the plan found
// holds them and the three between. An end moved back to just after the
// beginning leaves no room for the three: nothing is found.
func TestAHoleIsFilledBetween(t *testing.T) {
	t.Parallel()

	s := hero(t, 4)
	old := byTime(s.plans[0])

	s.set(0, nil)

	plan := s.bestPlacementBetween(0, old[:3], old[6:])
	require.Len(t, plan, 10)
	require.Equal(t, old[:3], plan[:3])
	require.Equal(t, old[6:], plan[6:])
	require.Nil(t, s.anchor, "the end kept is forgotten after the search")

	// The end moved so that it begins where the beginning ends.
	shift := old[6].start - (old[2].start + s.in.options[old[2].option].length)
	require.Positive(t, shift, "the hero's plan has the three between")

	var early []placed
	for _, pl := range old[6:] {
		pl.start -= shift
		early = append(early, pl)
	}

	require.Nil(t, s.bestPlacementBetween(0, old[:3], early), "no room between")
}

// TestTheEdgesOfADayAreKnown places the hero alone: the first interview
// opens the day of its recruiter and the last one closes the day of its
// own, as every interview does here, each recruiter meeting the hero once;
// with a second interview of the same recruiter later in the day, the first
// one still opens it and no longer closes it: with three heroes, every
// recruiter has one interview in the middle of the day.
func TestTheEdgesOfADayAreKnown(t *testing.T) {
	t.Parallel()

	s := hero(t, 1)

	for _, pl := range s.plans[0] {
		require.True(t, s.opensOrCloses(pl), "each recruiter meets the hero once")
	}

	p, o := heroes(3)
	s = gatherer(t, p, o, 2)
	s.greedy()

	opens, closes, neither := 0, 0, 0

	for _, plan := range s.plans {
		for _, pl := range plan {
			opt := &s.in.options[pl.option]
			u := s.unit(opt.recruiters[0], pl.start)

			switch {
			case pl.start == s.first[u]:
				opens++
			case pl.start+opt.length-1 == s.last[u]:
				closes++
			default:
				neither++
			}

			require.Equal(t, pl.start == s.first[u] || pl.start+opt.length-1 == s.last[u], s.opensOrCloses(pl))
		}
	}

	require.Equal(t, 10, opens, "one opening per recruiter")
	require.Equal(t, 10, closes, "one closing per recruiter")
	require.Equal(t, 10, neither, "and the hero in the middle of each day")
}

// TestTrimsAreDrawn runs the moves on heroes: some cuts kept are trims, and
// others not; every schedule passes Check.
func TestTrimsAreDrawn(t *testing.T) {
	t.Parallel()

	p, o := heroes(3)
	s := gatherer(t, p, o, 6)
	s.cutAt(2)
	s.greedy()

	for i := range 300 {
		s.log = s.log[:0]
		s.move()

		if i%30 == 0 {
			require.NoError(t, checkRules(p, o, standing(s)), "move %d", i)
		}
	}

	require.NoError(t, checkRules(p, o, standing(s)))
	require.Positive(t, s.trimmed, "trims are drawn")
	require.Less(t, s.trimmed, s.made[cutMove], "beginnings and ends are cut too")
}

// TestATrimCutsAroundAnEdge draws where trims cut on three heroes, many
// times: the hole holds the interview drawn, one to half of the plan, and
// that interview opens or closes a day; every edge of a deep plan is drawn
// some time.
func TestATrimCutsAroundAnEdge(t *testing.T) {
	t.Parallel()

	p, o := heroes(3)
	s := gatherer(t, p, o, 7)
	s.cutAt(2)
	s.greedy()

	drawn := map[[2]int]bool{}

	for range 2000 {
		sp, ok := s.trimSpot()
		require.True(t, ok)
		require.LessOrEqual(t, sp.lo, sp.i)
		require.Less(t, sp.i, sp.hi)
		require.GreaterOrEqual(t, sp.hi-sp.lo, 1)
		require.LessOrEqual(t, sp.hi-sp.lo, len(sp.old)/2)
		require.LessOrEqual(t, sp.hi, len(sp.old))
		require.Equal(t, byTime(s.plans[sp.c]), sp.old)
		require.True(t, s.opensOrCloses(sp.old[sp.i]))

		drawn[[2]int{sp.c, sp.i}] = true
	}

	edges := 0

	for c, plan := range s.plans {
		for i, pl := range byTime(plan) {
			if s.opensOrCloses(pl) {
				edges++

				require.True(t, drawn[[2]int{c, i}], "edge %d of candidate %d drawn", i, c)
			}
		}
	}

	require.Len(t, drawn, edges)
}

// TestAJointInterviewOpensTheDayOfEither holds a joint interview at 9:00
// with two recruiters, one of whom has interviews at 8:00 and 10:00: it opens
// and closes the day of the other one, and so is an edge.
func TestAJointInterviewOpensTheDayOfEither(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "R1"}, {Name: "R2"}},
		Candidates: []Candidate{{Name: "Joint"}, {Name: "A"}, {Name: "B"}, {Name: "D"}, {Name: "E"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1},
			{Candidate: 0, Recruiter: 1, Meeting: 1},
			{Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 0},
			{Candidate: 3, Recruiter: 1},
			{Candidate: 4, Recruiter: 1},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		Objectives: []Objective{MaxCompleteCandidates},
	}

	s := gatherer(t, p, o, 1)
	joint := -1

	for _, o := range s.optionsOf[0] {
		if len(s.in.options[o].recruiters) == 2 {
			joint = o
		}
	}

	require.GreaterOrEqual(t, joint, 0, "the joint interview")

	// The first recruiter of the interview has interviews before and
	// after it; the second has none, whichever of R1 and R2 they are.
	first := s.in.options[joint].recruiters[0]
	early, late := 1, 2 // A and B meet R1
	if first == 1 {
		early, late = 3, 4 // D and E meet R2
	}

	start := s.in.minute[0]
	at := func(c, minute int) placed {
		return placed{s.optionsOf[c][0], minuteSlot(t, s, start+minute)}
	}

	s.set(early, []placed{at(early, 0)})
	s.set(late, []placed{at(late, 120)})
	s.set(0, []placed{{joint, minuteSlot(t, s, start+60)}})

	require.True(t, s.opensOrCloses(s.plans[0][0]), "it opens the day of the second recruiter")
}

// TestOnlyDeepPlansAreTrimmed adds to two heroes a visitor with two
// interviews, one of which opens or closes a day: from eight interviews,
// the trims never cut the visitor.
func TestOnlyDeepPlansAreTrimmed(t *testing.T) {
	t.Parallel()

	p, o := heroes(2)
	p.Candidates = append(p.Candidates, Candidate{Name: "Visitor", Duration: 10 * time.Minute})
	p.Requests = append(p.Requests, Request{Candidate: 2, Recruiter: 0}, Request{Candidate: 2, Recruiter: 3})

	s := gatherer(t, p, o, 3)
	s.greedy()
	require.Equal(t, 8, s.cutFrom)
	require.Len(t, s.plans[2], 2, "the visitor is placed")
	require.True(t, slices.ContainsFunc(s.plans[2], s.opensOrCloses), "an edge of the visitor")

	for range 500 {
		sp, ok := s.trimSpot()
		require.True(t, ok)
		require.NotEqual(t, 2, sp.c, "the visitor is never trimmed")
	}
}
