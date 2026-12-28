package planning

import (
	"context"
	"math"
	"time"
)

// This file holds the length of the late acceptance history when a share
// of the moves of the search bounds it (see Profile.HistoryShare).

const (
	// minSharedHistory is the shortest history a share of the moves gives
	// to a profile whose History is no shorter: with ten moves only, a
	// search accepts little more than what is no worse than its current
	// schedule, and stops in the first hollow.
	minSharedHistory = 100
	// historyShare is the share of the default profile (see
	// Profile.HistoryShare): a search of some thirty thousand moves or more
	// keeps the thousand of lahcHistory, and a shorter one no longer spends
	// much of its time comparing with where it started from. Late
	// acceptance has its history go with the time there is (Burke & Bykov,
	// 2017).
	//
	// References:
	//
	//   - Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
	//     heuristic. European Journal of Operational Research, 258(1),
	//     70–78. https://doi.org/10.1016/j.ejor.2016.07.012
	historyShare = 0.03
	// pacing is the part of the time of a search, one in so many, after
	// which the search tells how many moves it will make, and the moves it
	// must have made by then.
	pacing = 20
)

// HistoryChange tells that a search made its late acceptance history
// again, shorter, a share of the moves it will make bounding it (see
// Profile.HistoryShare and SearchOptions.HistoryChanged). Each search a
// worker makes counts for itself — a phase of a fine grid, a combination
// of links — and Made and Expected are its own, those To was counted
// from; Elapsed alone is on the clock of the whole search, as the time of
// a Progress is.
type HistoryChange struct {
	// Elapsed is the time since the whole search started.
	Elapsed time.Duration
	// Worker is the worker whose search it is, from nought.
	Worker int
	// Made is the number of moves this search of the worker had made, and
	// Expected the number it then counted it would make in all, at the
	// pace of those: To is the share of Expected, a hundred moves at
	// least and From at most.
	Made, Expected int
	// Given tells that the search was given its moves, and knew them from
	// the start: Made is then nought and Expected the moves given, those
	// of this search — half of them for each of two grids, its part for a
	// combination of links, what the turns have left for the search that
	// follows them in a replanning. They are the moves it may make: a
	// time limit or a patience that ends it sooner changes nothing to its
	// history.
	Given bool
	// From and To are the lengths of the history before and after.
	From, To int
}

// sharedHistory is the length of the history of a search that makes that
// many moves, for a profile with a share: the share of them, a
// hundred at least, and never more than its History, which the share only
// shortens.
func (pr Profile) sharedHistory(moves float64) int {
	return int(min(max(math.Round(moves*pr.HistoryShare), minSharedHistory), float64(pr.History)))
}

// startHistory makes the history of a run that starts, from the current
// schedule. Without a share of the moves it is History moves long. With
// one, a run that is given its moves knows how many it makes: its history
// is their share from the start, and it tells so (see
// SearchOptions.HistoryChanged); a run with a time limit and no number of
// moves starts with History, and notes when it will tell how many moves
// it makes (see paceHistory). A turn before the changes of a replanning,
// whose moves are its own and not those the search was given, keeps
// History, with a time limit too, and so does a run with neither moves
// nor a time limit.
func (s *searcher) startHistory(ctx context.Context, so SearchOptions) {
	s.resetHistory(s.prof.History)

	s.pace = 0

	if s.prof.HistoryShare <= 0 || so.turns {
		return
	}

	if so.Iterations > 0 {
		if length := s.prof.sharedHistory(float64(so.Iterations)); length != len(s.history) {
			from := len(s.history)

			s.resetHistory(length)

			if s.shortened != nil {
				s.shortened(true, 0, so.Iterations, from, length)
			}
		}

		return
	}

	if deadline, ok := ctx.Deadline(); ok {
		s.paced = time.Now()
		s.pace = deadline.Sub(s.paced) / pacing
	}
}

// resetHistory makes the history that many moves long, from the current
// schedule.
func (s *searcher) resetHistory(length int) {
	s.history = make([][]int, length)

	for i := range s.history {
		s.history[i] = s.current.score
	}
}

// paceHistory sets the length of the history of a run with a time limit
// and no number of moves, once: when a part of its time has passed (see
// pacing), the moves it has made tell how many it will make in all, and
// the share of those bounds the history. A run that will make enough
// moves keeps the history it has, and goes on as it would have without a
// share; the history of another is made again, shorter, from the current
// schedule. It is called before move it.
func (s *searcher) paceHistory(it int) {
	if s.pace <= 0 || it <= pacing {
		return
	}

	passed := time.Since(s.paced)
	if passed < s.pace {
		return
	}

	if expected, length := s.prof.paced(it-1, passed, pacing*s.pace); length != len(s.history) {
		from := len(s.history)

		s.resetHistory(length)

		if s.shortened != nil {
			s.shortened(false, it-1, expected, from, length)
		}
	}

	s.pace = 0
}

// paced is what a search that made that many moves in the time passed
// expects of the whole of its time: the moves it will make at that pace,
// a whole number, and the length their share gives its history. The
// length is the share of the number told, to the move: the moves are
// rounded first.
func (pr Profile) paced(made int, passed, whole time.Duration) (expected, length int) {
	moves := math.Round(expectedMoves(made, passed, whole))

	return int(moves), pr.sharedHistory(moves)
}

// expectedMoves is the number of moves a search makes in the whole of its
// time, at the pace of those it made in the time passed.
func expectedMoves(made int, passed, whole time.Duration) float64 {
	return float64(made) * float64(whole) / float64(passed)
}
