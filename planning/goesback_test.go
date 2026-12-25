package planning_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// requireOneWay checks what a listener and a caller may count on, whatever
// the phases a search goes through: no report is worse than the one
// before; the search returns no worse than a schedule it told; the last
// schedule told is the one it returns, with its scores, their proofs and
// their bounds; and it returns the same schedule when nobody listens.
func requireOneWay(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions, where string) {
	t.Helper()

	reports, s := told(t, p, o, so)
	require.NotEmpty(t, reports, where)

	for i, pr := range reports {
		if i > 0 {
			require.GreaterOrEqual(t, worse(t, reports[i-1].Scores, pr.Scores), 0, "%s: report %d is worse than the one before", where, i)
		}

		require.GreaterOrEqual(t, worse(t, pr.Scores, s.Scores), 0, "%s: the result is worse than report %d", where, i)
		require.NoError(t, planning.Check(p, o, pr.Schedule), "%s: report %d", where, i)
	}

	last := reports[len(reports)-1]
	require.Equal(t, s.Interviews, last.Schedule.Interviews, "%s: the last told is the result", where)
	require.Equal(t, s.Scores, last.Scores, "%s: with its scores, their proofs and their bounds", where)
	require.NoError(t, planning.Check(p, o, s), where)

	so.Progress = nil

	alone, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err, where)
	require.Equal(t, s.Interviews, alone.Interviews, "%s: the same schedule when nobody listens", where)
	require.Equal(t, s.Scores, alone.Scores, "%s: the same scores when nobody listens", where)
}

// A replanning searches in phases: turns on the objectives before the
// changes, then all the objectives, from the best of the turns with the
// candidates left out placed again. That start is often worse than what the
// turns told, when leaving a candidate out pays, the meetings not being the
// first objective: it was told all the same, as progress, after a better
// schedule; with two or three moves the search ended there, and returned
// worse than a schedule it had told. And a schedule told by the turns,
// without bounds, was not told again with those the search had for it at
// the end, though it returned it with them.
func TestAReplanningNeverGoesBackOnWhatItTold(t *testing.T) {
	t.Parallel()

	lists := [][]planning.Objective{
		{planning.MinRecruiterSpan, planning.MinChanges},
		{planning.MinRecruiterSpan, planning.MinChanges, planning.MaxMeetings},
		{planning.MinRecruiterIdleMax, planning.MinChanges},
		{planning.MaxMeetings, planning.MinChanges, planning.MinRecruiterSpan},
		{planning.MaxMeetings, planning.MinRecruiterSpan, planning.MinChangedAgendas},
	}

	for l, list := range lists {
		for seed := range uint64(40) {
			p, o, first := replanned(t, rand.New(rand.NewPCG(seed, 79)), seed, planning.MinChanges)
			o.Objectives = list

			for _, moves := range []int{2, 3, 10, 600} {
				for _, workers := range []int{1, 2} {
					requireOneWay(t, p, o, planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers, Start: first},
						fmt.Sprintf("list %d, seed %d, %d moves, %d workers", l, seed, moves, workers))
				}
			}
		}
	}
}

// The same of the two grids, a coarse one then the fine one, with the
// turns of a replanning between them: the search on the fine grid starts
// from the schedule of the coarse one, and returns no worse.
func TestTheFineGridNeverGoesBackOnWhatTheCoarseOneTold(t *testing.T) {
	t.Parallel()

	// The objectives of pausedAgain, the meetings first; then two lists
	// where leaving a candidate out pays, and the turns may end below what
	// the coarse grid found: the search returns the schedule of the coarse
	// grid, and tells it last.
	lists := [][]planning.Objective{
		nil,
		{planning.MinRecruiterSpan, planning.MaxMeetings, planning.MinChanges},
		{planning.MinCandidateDayEnds, planning.MinChanges, planning.MaxMeetings},
	}

	for l, list := range lists {
		for seed := range uint64(20) {
			p, o := pausedAgain(t, seed)
			if list != nil {
				o.Objectives = list
			}

			for _, moves := range []int{4, 6, 10, 40, 400} {
				for _, workers := range []int{1, 2} {
					requireOneWay(t, p, o, planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers},
						fmt.Sprintf("list %d, seed %d, %d moves, %d workers", l, seed, moves, workers))
				}
			}
		}
	}
}

// Without a replanning either: when the meetings are not the first
// objective, the search on the fine grid, which places again the candidates
// the coarse one left out, often starts below the schedule it was handed,
// and with a few moves it ended there, below a schedule the coarse grid
// had told.
func TestTheFineGridReturnsNoWorseThanTheCoarseOne(t *testing.T) {
	t.Parallel()

	lists := [][]planning.Objective{
		{planning.MinRecruiterSpan, planning.MaxMeetings},
		{planning.MinCandidateDayEnds, planning.MaxMeetings},
		{planning.MinRecruiterIdleMax, planning.MaxMeetings, planning.MinRecruiterSpan},
		{planning.MaxCompleteCandidates, planning.MaxMeetings, planning.MinCandidateDayEnds, planning.MinRecruiterSpan},
	}

	for l, list := range lists {
		for _, pause := range []time.Duration{2 * time.Minute, 5 * time.Minute} {
			p, o := tightHour(t, true)
			o.Objectives = list
			o.MinGap = planning.Gap{Duration: pause}

			for seed := range uint64(20) {
				for _, moves := range []int{2, 6, 10, 40} {
					for _, workers := range []int{1, 2} {
						requireOneWay(t, p, o, planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers},
							fmt.Sprintf("list %d, a pause of %v, seed %d, %d moves, %d workers", l, pause, seed, moves, workers))
					}
				}
			}
		}
	}
}
