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
	// to a profile whose History is no shorter.
	minSharedHistory = 10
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
	// pace of those: To is the share of Expected, ten moves at least and
	// From at most.
	Made, Expected int
	// From and To are the lengths of the history before and after.
	From, To int
}

// sharedHistory is the length of the history of a search that makes that
// many moves, for a profile with a share: the share of them, ten at
// least, and never more than its History, which the share only shortens.
func (pr Profile) sharedHistory(moves float64) int {
	return int(min(max(math.Round(moves*pr.HistoryShare), minSharedHistory), float64(pr.History)))
}

// startHistory makes the history of a run that starts, from the current
// schedule: History moves long. With a share of the moves, a time limit
// and no number of moves, it notes when the run will tell how many moves
// it makes (see paceHistory); a run that is given its moves, or no time
// limit, keeps History to its end.
func (s *searcher) startHistory(ctx context.Context, so SearchOptions) {
	s.resetHistory(s.prof.History)

	s.pace = 0

	if deadline, ok := ctx.Deadline(); ok && s.prof.HistoryShare > 0 && so.Iterations == 0 {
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
			s.shortened(it-1, expected, from, length)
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
