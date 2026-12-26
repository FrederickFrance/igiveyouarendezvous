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

	if length := s.prof.sharedHistory(expectedMoves(it-1, passed, pacing*s.pace)); length != len(s.history) {
		s.resetHistory(length)
	}

	s.pace = 0
}

// expectedMoves is the number of moves a search makes in the whole of its
// time, at the pace of those it made in the time passed.
func expectedMoves(made int, passed, whole time.Duration) float64 {
	return float64(made) * float64(whole) / float64(passed)
}
