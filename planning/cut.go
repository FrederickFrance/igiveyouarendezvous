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
// Vanden Berghe, 2020):
//
//   - Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by
//     string removals for vehicle routing problems. Transportation
//     Science, 54(2), 417–433. https://doi.org/10.1287/trsc.2019.0914

// DefaultCutFrom is the interviews a candidate needs for a cut when
// SearchOptions.CutFrom is nil.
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

// cutEither cuts the beginning of a plan or its end, one or the other at
// random.
func (s *searcher) cutEither() bool {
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
// before the interviews kept (see bestPlacementTo).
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
	old := slices.Clone(s.plans[c])
	slices.SortFunc(old, func(a, b placed) int { return a.start - b.start })

	n := 1 + s.rnd.IntN(len(old)/2)
	before := s.neededHeld()

	s.set(c, nil) // the candidate's own interviews no longer stand in the way

	var plan []placed
	if atStart {
		plan = s.bestPlacementTo(c, old[n:])
	} else {
		plan = s.bestPlacementFrom(c, old[:len(old)-n])
	}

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
