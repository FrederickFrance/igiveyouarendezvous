package planning

import (
	"math/bits"
	"slices"
)

// A cut takes the first or the last interviews of one candidate out and puts
// back the best it finds in their place, the rest of the plan kept: a
// rebuild of a few interviews where a ruin rebuilds the whole chain of each
// candidate it takes, which, for a candidate with dozens of interviews back
// to back, is most of the time of the search. The room it frees goes to the
// candidates left out, as after a wave. It is one end of a chain cut off and
// put back, as strings of customers are taken out of routes (Christiaens &
// Vanden Berghe, 2020). A trim does the same around an interview that opens
// or closes the day of one of its recruiters, so that the day may begin
// later or end sooner:
//
//   - Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by
//     string removals for vehicle routing problems. Transportation
//     Science, 54(2), 417–433. https://doi.org/10.1287/trsc.2019.0914

// DefaultCutFrom is the interviews a candidate needs for a cut in the
// default profile (see Profile.CutFrom).
const DefaultCutFrom = 8

// cutAt sets the interviews a candidate needs for a cut, and turns the cuts
// off when no candidate has that many parts to hold: a plan holds each part
// once, so it never has more interviews than its candidate has parts, and
// the moves of such a problem then never look for a cut. Below two, there
// are no cuts.
func (s *searcher) cutAt(n int) {
	s.cutFrom = 0

	if n < 2 {
		return
	}

	for _, mask := range s.fullMask {
		if bits.OnesCount64(mask) >= n {
			s.cutFrom = n

			return
		}
	}
}

// cuttable tells whether some candidate has enough interviews for a cut. It
// draws nothing.
func (s *searcher) cuttable() bool {
	if s.cutFrom == 0 {
		return false
	}

	for _, plan := range s.plans {
		if len(plan) >= s.cutFrom {
			return true
		}
	}

	return false
}

// cutEither trims a plan a third of the time (see trim), and otherwise cuts
// its beginning or its end, one or the other at random.
func (s *searcher) cutEither() bool {
	if s.rnd.IntN(3) == 0 {
		if !s.trim() {
			return false
		}

		s.trimmed++

		return true
	}

	if s.rnd.IntN(2) == 0 {
		if !s.cutStart() {
			return false
		}

		s.startCuts++

		return true
	}

	return s.cutEnd()
}

// cutEnd cuts the end of the plan of a candidate with at least cutFrom
// interviews, one to half of them, and puts back the best end found after
// the interviews kept, then the candidates left out, as many as a wave
// does. It tells whether the schedule changed; when not, the move is undone.
func (s *searcher) cutEnd() bool {
	return s.cut(false)
}

// cutStart is cutEnd for the beginning of the plan: the best beginning found
// before the interviews kept (see hole).
func (s *searcher) cutStart() bool {
	return s.cut(true)
}

// cut is cutEnd, or cutStart when atStart.
func (s *searcher) cut(atStart bool) bool {
	var deep []int

	for c, plan := range s.plans {
		if len(plan) >= s.cutFrom {
			deep = append(deep, c)
		}
	}

	if len(deep) == 0 {
		return false
	}

	c := deep[s.rnd.IntN(len(deep))]
	old := byTime(s.plans[c])
	n := 1 + s.rnd.IntN(len(old)/2)

	if atStart {
		return s.hole(c, old, 0, n)
	}

	return s.hole(c, old, len(old)-n, len(old))
}

// byTime returns a copy of plan in the order of time.
func byTime(plan []placed) []placed {
	plan = slices.Clone(plan)
	slices.SortFunc(plan, func(a, b placed) int { return a.start - b.start })

	return plan
}

// hole takes the interviews old[lo:hi] of candidate c out, old being their
// plan in the order of time, and puts back the best it finds between those
// kept before and after, then the candidates left out, as many as a wave
// does. It tells whether the schedule changed; when not, the move is undone.
func (s *searcher) hole(c int, old []placed, lo, hi int) bool {
	before := s.neededHeld()

	s.set(c, nil) // the candidate's own interviews no longer stand in the way

	plan := s.bestPlacementBetween(c, old[:lo], old[hi:])
	if plan == nil {
		s.undo()

		return false
	}

	s.replace(c, plan)

	changed := !slices.Equal(plan, old)

	var idle []int

	for k, other := range s.plans {
		if len(other) == 0 && k != c && s.possible[k] != 0 {
			idle = append(idle, k)
		}
	}

	if len(idle) > 0 {
		s.rnd.Shuffle(len(idle), func(a, b int) { idle[a], idle[b] = idle[b], idle[a] })
		idle = idle[:min(len(idle), waveIdle)]

		if s.needing {
			slices.SortStableFunc(idle, func(a, b int) int { return needFirst(s.needed[a], s.needed[b]) })
		}

		s.recreate(idle, true)

		for _, k := range idle {
			changed = changed || len(s.plans[k]) > 0
		}
	}

	if !changed {
		s.undo()

		return false
	}

	if s.needing && s.neededHeld() < before || !s.fair() {
		s.undo()
	}

	return true
}

// trim cuts a hole in the plan of a candidate with at least cutFrom
// interviews around one that opens or closes the day of one of its
// recruiters (see hole): one to half of the interviews of the candidate,
// that one among them. The others of the plan stay where they are, and the
// day of the recruiter may begin later or end sooner.
func (s *searcher) trim() bool {
	sp, ok := s.trimSpot()
	if !ok {
		return false
	}

	return s.hole(sp.c, sp.old, sp.lo, sp.hi)
}

// spot is where a trim cuts: the plan of candidate c in the order of time,
// old, the interview at i, which opens or closes the day of a recruiter,
// and the hole old[lo:hi] around it.
type spot struct {
	c, i, lo, hi int
	old          []placed
}

// trimSpot draws where a trim cuts: an interview that opens or closes the
// day of one of its recruiters, of a candidate with at least cutFrom
// interviews, uniformly, then the length of the hole, one to half of the
// interviews, and its place around the interview.
func (s *searcher) trimSpot() (spot, bool) {
	type edge struct{ c, i int } // candidate, index in the plan in the order of time

	var edges []edge

	for c, plan := range s.plans {
		if len(plan) < s.cutFrom {
			continue
		}

		for i, pl := range byTime(plan) {
			if s.opensOrCloses(pl) {
				edges = append(edges, edge{c, i})
			}
		}
	}

	if len(edges) == 0 {
		return spot{}, false
	}

	e := edges[s.rnd.IntN(len(edges))]
	old := byTime(s.plans[e.c])
	m := 1 + s.rnd.IntN(len(old)/2)
	first, last := max(0, e.i-m+1), min(e.i, len(old)-m)
	lo := first + s.rnd.IntN(last-first+1)

	return spot{c: e.c, i: e.i, lo: lo, hi: lo + m, old: old}, true
}

// opensOrCloses tells whether interview pl is the first or the last of the
// day of one of its recruiters.
func (s *searcher) opensOrCloses(pl placed) bool {
	opt := &s.in.options[pl.option]

	for _, h := range opt.recruiters {
		u := s.unit(h, pl.start)
		if pl.start == s.first[u] || pl.start+opt.length-1 == s.last[u] {
			return true
		}
	}

	return false
}
