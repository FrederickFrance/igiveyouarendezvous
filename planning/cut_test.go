package planning

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// hero is a candidate who meets ten recruiters for ten minutes, all there
// the whole morning, waiting allowed.
func hero(t *testing.T, seed uint64) *searcher {
	t.Helper()

	p := &Problem{Candidates: []Candidate{{Name: "Hero", Duration: 10 * time.Minute}}}

	for h := range 10 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: fmt.Sprint("R", h+1)})
		p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: h})
	}

	o := Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxCompleteCandidates, MinRecruiterSpan},
	}

	s := gatherer(t, p, o, seed)
	s.greedy()
	require.Len(t, s.plans[0], 10)

	return s
}

func byStart(plan []placed) []placed {
	plan = slices.Clone(plan)
	slices.SortFunc(plan, func(a, b placed) int { return a.start - b.start })

	return plan
}

// TestACutKeepsTheBeginning cuts the end of the plan of a candidate with ten
// interviews again and again: the first half of what stood before each cut
// is still there after it, the plan stays whole, and the cuts are kept or
// undone, never left half done.
func TestACutKeepsTheBeginning(t *testing.T) {
	t.Parallel()

	changed := 0

	for seed := range uint64(5) {
		s := hero(t, seed)
		s.cutFrom = 8

		for range 50 {
			before := byStart(s.plans[0])

			s.log = s.log[:0]
			s.cutEnd()

			after := byStart(s.plans[0])
			require.Len(t, after, 10, "seed %d: the plan stays whole", seed)
			require.Equal(t, before[:5], after[:5], "seed %d: the first half is kept", seed)

			if !slices.Equal(before, after) {
				changed++
			}
		}
	}

	require.Positive(t, changed, "some cuts change the plan")
}

// TestACutNeedsACandidateWithEnoughInterviews draws a cut only when some
// plan has cutFrom interviews or more: the hero has ten. Nought is no cuts;
// one never comes here (see cutAt).
func TestACutNeedsACandidateWithEnoughInterviews(t *testing.T) {
	t.Parallel()

	s := hero(t, 1)

	for _, tc := range []struct {
		from     int
		cuttable bool
	}{{0, false}, {2, true}, {10, true}, {11, false}} {
		s.cutFrom = tc.from
		require.Equal(t, tc.cuttable, s.cuttable(), "from %d interviews", tc.from)
	}
}

// TestAnEndIsFoundAfterTheBeginning asks for the plans that begin with the
// first four interviews of the hero: the plan found begins with them and
// holds all ten. A beginning that ends at noon leaves no time for the rest:
// nothing is found.
func TestAnEndIsFoundAfterTheBeginning(t *testing.T) {
	t.Parallel()

	s := hero(t, 3)
	old := byStart(s.plans[0])

	s.set(0, nil)

	plan := s.bestPlacementFrom(0, old[:4])
	require.Len(t, plan, 10)
	require.Equal(t, old[:4], plan[:4])

	late := old[0]
	late.start = s.in.options[late.option].starts[len(s.in.options[late.option].starts)-1]
	require.Nil(t, s.bestPlacementFrom(0, []placed{late}), "the last start of the morning leaves no time")
}

// TestACutThatChangesNothingIsUndone gives each of the ten recruiters of
// the hero one slot of ten minutes: the end put back is always the end
// taken out, and the cut says so, so that the search tries another move.
func TestACutThatChangesNothingIsUndone(t *testing.T) {
	t.Parallel()

	p := &Problem{Candidates: []Candidate{{Name: "Hero", Duration: 10 * time.Minute}}}

	for h := range 10 {
		at := 8*time.Hour + time.Duration(h)*10*time.Minute
		p.Recruiters = append(p.Recruiters, Recruiter{Name: fmt.Sprint("R", h+1), Availability: []Interval{{Start: at, End: at + 10*time.Minute}}})
		p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: h})
	}

	o := Options{Day: []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}}, Objectives: []Objective{MaxCompleteCandidates}}

	s := gatherer(t, p, o, 1)
	s.greedy()
	require.Len(t, s.plans[0], 10)

	s.cutFrom = 8
	before := byStart(s.plans[0])

	for range 20 {
		s.log = s.log[:0]
		require.False(t, s.cutEnd(), "nothing else fits")
		require.Equal(t, before, byStart(s.plans[0]))
	}
}

// TestACutWithNoEndPutsThePlanBack starts from a plan the insertion could
// not have made: the hero meets the recruiters in an order (Request.Rank),
// and the plan holds the last of them first. No end fits after such a
// beginning: the cut puts the plan back as it was.
func TestACutWithNoEndPutsThePlanBack(t *testing.T) {
	t.Parallel()

	s := hero(t, 2)
	old := byStart(s.plans[0])

	for i := range s.in.p.Requests {
		s.in.p.Requests[i].Rank = i + 1
	}

	p, o := s.in.p, s.in.o
	s = gatherer(t, p, o, 2)
	s.cutFrom = 8

	// The interviews of the greedy plan, the last request first.
	reversed := slices.Clone(old)
	for i := range reversed {
		reversed[i].option = old[len(old)-1-i].option
	}

	s.set(0, reversed)
	s.log = s.log[:0]

	require.False(t, s.cutEnd())
	require.Equal(t, reversed, s.plans[0], "the plan is put back")
}
