package planning

import (
	"context"
	"slices"
	"time"
)

// goBackTimes is how many times the search goes back to its best schedule by
// default (see Profile.GoBack): the first time after a quarter of it.
// Measured against never, with paired seeds, for searches given their moves
// and for timed ones. A history of one move from the start, which never lets
// anything worse in, does better on tight problems and in short searches, and
// worse on some problems with room and time.
const goBackTimes = 3

// startGoingBack notes when the run starts and the time it has, which the
// returns share when it is not given moves. Without either there is none.
func (s *searcher) startGoingBack(ctx context.Context) {
	s.wentBack, s.backTime = 0, 0

	if deadline, ok := ctx.Deadline(); ok {
		s.backFrom = time.Now()
		s.backTime = deadline.Sub(s.backFrom)
	}
}

// goBackDue tells whether the next return is due before move it: they share
// the moves of the run in equal parts, or its time when it is not given
// moves. One waits while the current schedule is better than the best one
// noted: a shake has just found it, and the next move notes it.
func (s *searcher) goBackDue(it, iterations int) bool {
	if s.wentBack >= s.prof.GoBack || compare(s.current.score, s.best.score) < 0 {
		return false
	}

	part, parts := s.wentBack+1, s.prof.GoBack+1

	if iterations > 0 {
		return it > iterations*part/parts
	}

	return s.backTime > 0 && time.Since(s.backFrom) >= s.backTime/time.Duration(parts)*time.Duration(part)
}

// goBack makes the best schedule of the search the current one again, and
// forgets the history of the acceptance.
//
// The late acceptance keeps a move that is no worse than the schedule of a
// while ago: that is how the search leaves a dead end, and also how it
// drifts away from the best schedule it found, for good when time is short.
// With nothing in the history but the score of its best schedule, it keeps
// from there nothing worse than that schedule, but for a shake (see
// Profile.Stall) and for Profile.Deviation: it looks for a good place
// first, then makes the most of the best one. It may still keep a move
// worse than the schedule it has, once that one is better than the one it
// went back to; the next return takes the best found since for limit. A
// growing start holds candidates out, whose best schedule is not one of the
// whole problem: its returns are let go by. Its stages take the first
// quarter of the search: with three returns, the first comes as the last
// candidates do.
func (s *searcher) goBack() {
	s.wentBack++

	if s.growing() {
		return
	}

	s.log = s.log[:0]
	s.putAll(s.best.plans)

	s.current = s.snapshot()
	s.log = s.log[:0]

	for i := range s.history {
		s.history[i] = s.current.score
	}
}

// putAll makes plans, a whole schedule the search held once, the current
// one.
func (s *searcher) putAll(plans [][]placed) {
	var differ []int

	for c := range plans {
		if !slices.Equal(plans[c], s.plans[c]) {
			differ = append(differ, c)
			s.set(c, nil)
		}
	}

	for _, c := range differ {
		s.set(c, plans[c])
	}
}
