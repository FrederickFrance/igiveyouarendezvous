package planning

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestACutKeepsTheEnd cuts the beginning of the plan of a candidate with ten
// interviews again and again: the second half of what stood before each cut
// is still there after it, the plan stays whole, and the cuts are kept or
// undone, never left half done.
func TestACutKeepsTheEnd(t *testing.T) {
	t.Parallel()

	changed := 0

	for seed := range uint64(5) {
		s := hero(t, seed)
		s.cutFrom = 8

		for range 50 {
			before := byStart(s.plans[0])

			s.log = s.log[:0]
			s.cutStart()

			after := byStart(s.plans[0])
			require.Len(t, after, 10, "seed %d: the plan stays whole", seed)
			require.Equal(t, before[5:], after[5:], "seed %d: the second half is kept", seed)

			if !slices.Equal(before, after) {
				changed++
			}
		}
	}

	require.Positive(t, changed, "some cuts change the plan")
}

// TestABeginningIsFoundBeforeTheEnd asks for the plans that end with the
// last six interviews of the hero: the plan found ends with them and holds
// all ten. An end that begins with the morning leaves no time before it:
// nothing is found.
func TestABeginningIsFoundBeforeTheEnd(t *testing.T) {
	t.Parallel()

	s := hero(t, 3)
	old := byStart(s.plans[0])

	s.set(0, nil)

	plan := s.bestPlacementBetween(0, nil, old[4:])
	require.Len(t, plan, 10)
	require.Equal(t, old[4:], plan[4:])
	require.Nil(t, s.anchor, "the end kept is forgotten after the search")

	early := old[9]
	early.start = s.in.options[early.option].starts[0]
	require.Nil(t, s.bestPlacementBetween(0, nil, []placed{early}), "the first start of the morning leaves no time")
}

// TestABeginningJoinsTheEndBackToBack keeps the end of a plan whose
// interviews must follow one another at once: the beginning found ends
// where the end begins.
func TestABeginningJoinsTheEndBackToBack(t *testing.T) {
	t.Parallel()

	for seed := range uint64(5) {
		p, o := heroes(1)
		o.MaxGap = Gap{}

		s := gatherer(t, p, o, seed)
		s.greedy()
		require.Len(t, s.plans[0], 10)

		old := byStart(s.plans[0])
		// The end moves an hour later, so the beginning must move with it.
		var late []placed
		for _, pl := range old[6:] {
			pl.start += 6
			late = append(late, pl)
		}

		s.set(0, nil)

		plan := s.bestPlacementBetween(0, nil, late)
		require.NotNil(t, plan, "seed %d", seed)
		require.Equal(t, late, plan[6:], "seed %d", seed)

		for i := 1; i < len(plan); i++ {
			require.Equal(t, plan[i-1].start+s.in.options[plan[i-1].option].length, plan[i].start,
				"seed %d: back to back, interview %d", seed, i)
		}
	}
}

// TestACutAtStartGivesValidSchedules cuts the beginnings of the plans of
// three heroes again and again, from two interviews, twenty minutes at most
// between two of them: every schedule passes Check.
func TestACutAtStartGivesValidSchedules(t *testing.T) {
	t.Parallel()

	p, o := heroes(3)
	o.MaxGap = Gap{Duration: 20 * time.Minute}

	changed := 0

	for seed := range uint64(4) {
		s := gatherer(t, p, o, seed)
		s.cutAt(2)
		s.greedy()

		for i := range 200 {
			s.log = s.log[:0]

			// Every other move is a cut of a beginning, so that they are
			// sure to come; the others are drawn as the search draws them.
			if i%2 == 0 {
				before := slices.Clone(s.plans)
				if s.cutStart() && !slices.EqualFunc(before, s.plans, slices.Equal) {
					changed++
				}
			} else {
				s.move()
			}

			require.NoError(t, checkRules(p, o, standing(s)), "seed %d, move %d", seed, i)
		}
	}

	require.Positive(t, changed, "some cuts change the schedule")
}

// TestBothEndsAreCut runs the moves on heroes: some of the cuts kept are of
// beginnings, and others of ends, besides the trims.
func TestBothEndsAreCut(t *testing.T) {
	t.Parallel()

	p, o := heroes(3)
	s := gatherer(t, p, o, 5)
	s.cutAt(2)
	s.greedy()

	for range 300 {
		s.log = s.log[:0]
		s.move()
	}

	require.Positive(t, s.startCuts, "beginnings are cut")
	require.Less(t, s.startCuts+s.trimmed, s.made[cutMove], "and ends")
}

// minuteSlot returns the slot that starts at minute m of the period.
func minuteSlot(t *testing.T, s *searcher, m int) int {
	t.Helper()

	slot := slices.Index(s.in.minute, m)
	require.GreaterOrEqual(t, slot, 0, "no slot at minute %d", m)

	return slot
}

// optionHolding returns the option that holds request r alone.
func optionHolding(t *testing.T, s *searcher, r int) int {
	t.Helper()

	for _, o := range s.optionsOf[s.in.p.Requests[r].Candidate] {
		if slices.Equal(s.in.options[o].requests, []int{r}) {
			return o
		}
	}

	require.Fail(t, "no option holds the request alone", "request %d", r)

	return -1
}

// TestTheEndKeptKeepsTheGapsOfItsRecruiters meets a recruiter who needs
// half an hour between two interviews twice: a beginning that ends ten
// minutes before the end kept with them does not join it; one that ends
// half an hour before does.
func TestTheEndKeptKeepsTheGapsOfItsRecruiters(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "R1", MinGap: 30 * time.Minute}},
		Candidates: []Candidate{{Name: "C", Duration: 10 * time.Minute}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1},
			{Candidate: 0, Recruiter: 0, Meeting: 2},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxCompleteCandidates},
	}

	s := gatherer(t, p, o, 1)
	first, second := optionHolding(t, s, 0), optionHolding(t, s, 1)
	start := s.in.minute[0]

	s.anchor = []placed{{second, minuteSlot(t, s, start+120)}} // at 10:00
	s.anchorMask = s.optMask[second]

	near := []placed{{first, minuteSlot(t, s, start+110)}} // 9:50 to 10:00
	require.False(t, s.joins(0, s.extend(node{}, first, near[0].start), near), "ten minutes is too short")

	far := []placed{{first, minuteSlot(t, s, start+80)}} // 9:20 to 9:30
	require.True(t, s.joins(0, s.extend(node{}, first, far[0].start), far), "half an hour is enough")
}

// TestTheEndKeptKeepsTheRanks keeps the meeting of rank 1 as the end: a
// beginning holding the meeting of rank 2 does not join it, while the
// meeting of rank 1 joins an end of rank 2.
func TestTheEndKeptKeepsTheRanks(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "R1"}, {Name: "R2"}},
		Candidates: []Candidate{{Name: "C", Duration: 10 * time.Minute}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Rank: 1},
			{Candidate: 0, Recruiter: 1, Rank: 2},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxCompleteCandidates},
	}

	s := gatherer(t, p, o, 1)
	one, two := optionHolding(t, s, 0), optionHolding(t, s, 1)

	s.anchor, s.anchorMask = []placed{{one, 6}}, s.optMask[one]
	require.False(t, s.joins(0, node{mask: s.optMask[two]}, nil), "rank 2 before rank 1")

	s.anchor, s.anchorMask = []placed{{two, 6}}, s.optMask[two]
	require.True(t, s.joins(0, node{mask: s.optMask[one]}, nil), "rank 1 before rank 2")
}

// TestAnEndWithNoTimeBeforeItCostsNothing keeps an end that begins at the
// first start of the morning: no interview fits before it, and none is
// even tried.
func TestAnEndWithNoTimeBeforeItCostsNothing(t *testing.T) {
	t.Parallel()

	s := hero(t, 2)
	old := byStart(s.plans[0])

	s.set(0, nil)

	early := old[9]
	early.start = s.in.options[early.option].starts[0]

	work := s.work
	require.Nil(t, s.bestPlacementBetween(0, nil, []placed{early}))
	require.Equal(t, work, s.work, "no placement tested")
}

// TestABeginningHoldsNothingTwice cuts the beginnings of heroes whose
// first objective counts the meetings, where an interview held twice would
// count twice: no plan holds a request twice.
func TestABeginningHoldsNothingTwice(t *testing.T) {
	t.Parallel()

	for seed := range uint64(4) {
		p, o := heroes(1)
		o.Objectives = []Objective{MaxMeetings, MinRecruiterSpan}

		s := gatherer(t, p, o, seed)
		s.greedy()
		s.cutFrom = 8

		for range 40 {
			s.log = s.log[:0]
			s.cutStart()

			var held uint64

			for _, pl := range s.plans[0] {
				require.Zero(t, held&s.optMask[pl.option], "seed %d: a request held twice", seed)
				held |= s.optMask[pl.option]
			}
		}
	}
}
