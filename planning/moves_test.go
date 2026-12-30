package planning_test

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// tightHour is seven candidates for three recruiters in one morning hour;
// with paused, a pause of two minutes after interviews of ten, which makes
// Search look on the grid of ten minutes first (see
// TestTheTwoGridsMakeOneSearch).
func tightHour(t *testing.T, paused bool) (*planning.Problem, planning.Options) {
	t.Helper()

	p := table(t, "| | Ada | Bo | Cy |\n| Di | X | X | |\n| Ed | | X | X |\n| Flo | X | | X |\n"+
		"| Gus | X | X | |\n| Hal | | X | X |\n| Ivy | X | | X |\n| Jo | X | X | X |\n")
	o := planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}},
		Duration: 10 * time.Minute,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings,
			planning.MinCandidateDayEnds, planning.MinRecruiterSpan},
	}

	if paused {
		o.MinGap = planning.Gap{Duration: 2 * time.Minute}
	}

	return p, o
}

// moved searches with SearchOptions.Moves and returns what it was told, once
// for each call.
func moved(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions) [][]planning.MoveCount {
	t.Helper()

	var told [][]planning.MoveCount

	so.Moves = func(counts []planning.MoveCount) { told = append(told, counts) }

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	return told
}

// requireMoveCounts checks the counts of one search: every kind of the
// registry once, in its order, each count within the one before it, and at
// least one move tried for each move of the search.
func requireMoveCounts(t *testing.T, counts []planning.MoveCount, moves int) {
	t.Helper()

	names := make([]string, len(counts))
	tried := 0

	for i, c := range counts {
		names[i] = c.Move
		tried += c.Tried

		require.GreaterOrEqual(t, c.Tried, c.Made, c.Move)
		require.GreaterOrEqual(t, c.Made, c.Kept, c.Move)
		require.GreaterOrEqual(t, c.Kept, c.Better, c.Move)
		require.GreaterOrEqual(t, c.Better, c.Best, c.Move)
		require.GreaterOrEqual(t, c.Best, 0, c.Move)
	}

	require.Equal(t, []string{"exact", "kempe", "recompose", "swap", "reassign", "chain", "compound", "block", "retime", "wave", "cut", "ruin"}, names)
	require.GreaterOrEqual(t, tried, moves, "a move tries one kind at least")
}

// The counts of the moves are told once, at the end, summed over the
// workers and over the two grids: the moves of the coarse one count too.
func TestTheMovesAreToldOnce(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		for _, workers := range []int{1, 3} {
			p, o := tightHour(t, paused)
			told := moved(t, p, o, planning.SearchOptions{Seed: 2, Iterations: 400, Workers: workers})

			require.Len(t, told, 1, "paused %v, %d workers", paused, workers)
			requireMoveCounts(t, told[0], 400*workers)
		}
	}
}

// With one worker on one grid, each new best schedule after the first one,
// the greedy's, is told by Progress and counted once as the Best of the
// move that gave it; the moves kept are fewer than the moves made, some of
// which the search turns down.
func TestEachBestIsCountedForItsMove(t *testing.T) {
	t.Parallel()

	for seed := range uint64(5) {
		p, o := tightHour(t, false)
		reports := 0
		told := moved(t, p, o, planning.SearchOptions{
			Seed: seed, Iterations: 500, Workers: 1,
			Progress: func(planning.Progress) { reports++ },
		})

		require.Len(t, told, 1)

		bests, kept, better, made := 0, 0, 0, 0
		for _, c := range told[0] {
			bests += c.Best
			kept += c.Kept
			better += c.Better
			made += c.Made
		}

		require.Equal(t, reports-1, bests, "seed %d", seed)
		require.Positive(t, kept, "seed %d: moves are kept", seed)
		require.LessOrEqual(t, kept, 500, "seed %d: one move kept at most for each", seed)
		require.Less(t, kept, made, "seed %d: late acceptance turns some moves down", seed)
		require.GreaterOrEqual(t, better, bests, "seed %d", seed)
		require.Less(t, better, kept, "seed %d: some moves kept are no better", seed)
	}
}

// Asking for the counts changes nothing in the search: the same seed gives
// the same schedule with them and without.
func TestTheMovesChangeNothing(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		p, o := tightHour(t, paused)
		so := planning.SearchOptions{Seed: 7, Iterations: 300, Workers: 2}

		without, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err)

		so.Moves = func([]planning.MoveCount) {}
		with, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err)

		require.Equal(t, without.Interviews, with.Interviews, "paused %v", paused)
		require.Equal(t, without.Scores, with.Scores, "paused %v", paused)
	}
}

// At desks, which Search plans as clones of their recruiters, and before
// the changes of a replanning, which take a search of their own first, the
// counts are told once too.
func TestTheMovesOfEveryWayOfSearchingAreToldOnce(t *testing.T) {
	t.Parallel()

	// A search may stop before its moves are spent, once everything is
	// proven: some moves are made all the same, on one of these fairs.
	desks := 0

	for seed := range uint64(6) {
		p, o := randomDesks(rand.New(rand.NewPCG(seed, 11)))
		told := moved(t, p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 2})
		require.Len(t, told, 1, "seed %d", seed)
		requireMoveCounts(t, told[0], 0)

		for _, c := range told[0] {
			desks += c.Tried
		}
	}

	require.Positive(t, desks, "moves at desks")

	// The changes last, so that the search on the objectives before them
	// comes first.
	q, o2, _ := replanned(t, rand.New(rand.NewPCG(4, 73)), 4, planning.MinChanges)
	o2.Objectives = append(slices.DeleteFunc(o2.Objectives, func(obj planning.Objective) bool { return obj == planning.MinChanges }), planning.MinChanges)
	require.Greater(t, len(o2.Objectives), 1)

	told := moved(t, q, o2, planning.SearchOptions{Seed: 3, Iterations: 600, Workers: 1})
	require.Len(t, told, 1)
	requireMoveCounts(t, told[0], 600)
}

// madeOf sums the moves made of every kind.
func madeOf(counts []planning.MoveCount) int {
	n := 0
	for _, c := range counts {
		n += c.Made
	}

	return n
}

// Each move of the search ends in one kind made, a move drawn apart, a
// retiming, a wave, a cut or a ruin: with no shake, the moves made are the
// moves of the search, over all its phases, the coarse grid and the turns
// on the objectives before the changes included.
func TestEveryPhaseCountsEachMoveOnce(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		for _, workers := range []int{1, 3} {
			p, o := tightHour(t, paused)
			told := moved(t, p, o, planning.SearchOptions{Seed: 2, Iterations: 400, Workers: workers})
			require.Len(t, told, 1)
			require.Equal(t, 400*workers, madeOf(told[0]), "paused %v, %d workers", paused, workers)
		}
	}

	// The changes last: the turns on the objectives before them take half
	// of the moves, the search on all of them the rest.
	q, o, first := replanned(t, rand.New(rand.NewPCG(4, 73)), 4, planning.MinChanges)
	o.Objectives = append(slices.DeleteFunc(o.Objectives, func(obj planning.Objective) bool { return obj == planning.MinChanges }), planning.MinChanges)

	for _, start := range []*planning.Schedule{nil, first} {
		told := moved(t, q, o, planning.SearchOptions{Seed: 3, Iterations: 600, Workers: 1, Start: start})
		require.Len(t, told, 1)
		require.Equal(t, 600, madeOf(told[0]), "start %v", start != nil)
	}
}

// A replanning where a required candidate can no longer be held: no turn
// on the objectives before the changes gives a schedule to go on from,
// since none holds them, and Search refuses its schedule in the end. The
// moves of the turns are counted all the same, with the others, and told
// once; and they are moves of the budget, which the search on all the
// objectives does not take again.
func TestTheTurnsAreCountedWhenARequiredCandidateIsLeftOut(t *testing.T) {
	t.Parallel()

	p := table(t, "| | R1 | R2 |\n| A | X | X |\n| B | X | |\n| Train | X | |\n")
	for r := range p.Requests {
		p.Requests[r].Duration = time.Hour
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(18, 0)}},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan, planning.MinChanges},
	}

	first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200, Workers: 1})
	require.NoError(t, err)

	// The train now leaves before the day starts.
	p.Candidates[2].Required = true
	p.Candidates[2].Availability = []planning.Interval{{Start: clock(8, 0), End: clock(9, 0)}}
	o.Previous = first

	var told [][]planning.MoveCount

	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{
		Seed: 3, Iterations: 600, Workers: 1,
		Moves: func(c []planning.MoveCount) { told = append(told, c) },
	})
	require.ErrorContains(t, err, "required, and left out")
	require.Len(t, told, 1, "told although Search refuses the schedule")
	require.Equal(t, 600, madeOf(told[0]), "the moves of the turns counted, and within the budget")
}
