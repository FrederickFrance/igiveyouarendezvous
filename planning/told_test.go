package planning_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// told searches p with so and returns the reports of its progress, in
// their order, and the schedule it returns.
func told(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions) ([]planning.Progress, *planning.Schedule) {
	t.Helper()

	var reports []planning.Progress

	so.Progress = func(pr planning.Progress) { reports = append(reports, pr) }

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)

	return reports, s
}

// sameScores tells whether two reports tell the same scores, values and
// proofs.
func sameScores(a, b planning.Progress) bool {
	return slices.EqualFunc(a.Scores, b.Scores, func(x, y planning.Score) bool { return x.Value == y.Value && x.Proven == y.Proven })
}

// changesSecond is a replanning of replanned, the changes second: the
// search takes turns on the meetings alone before it searches on all the
// objectives.
func changesSecond(t *testing.T, seed, stream uint64) (*planning.Problem, planning.Options, *planning.Schedule) {
	t.Helper()

	p, o, first := replanned(t, rand.New(rand.NewPCG(seed, stream)), seed, planning.MinChanges)
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinChanges, planning.MinRecruiterSpan}

	return p, o, first
}

// requireToldOnce checks the reports of a search: each on all the
// objectives, no scores told twice in a row along the way, and the last
// schedule told is the one the search returns, which alone may come with the scores told before it, when it is
// another schedule.
func requireToldOnce(t *testing.T, reports []planning.Progress, s *planning.Schedule, context string, args ...any) {
	t.Helper()

	where := fmt.Sprintf(context, args...)
	require.NotEmpty(t, reports, where)

	for i, pr := range reports {
		require.Len(t, pr.Scores, len(s.Scores), "%s: report %d, on all the objectives", where, i)
	}

	for i := 1; i < len(reports)-1; i++ {
		require.False(t, sameScores(reports[i-1], reports[i]), "%s: report %d told twice", where, i)
	}

	last := reports[len(reports)-1]
	require.Equal(t, s.Interviews, last.Schedule.Interviews, "%s: the last told is the result", where)

	// The last report repeats the scores of the one before for another
	// schedule, or for the same one with the bounds the search has for it,
	// which the phase before told it without; never for nothing.
	if n := len(reports); n > 1 && slices.Equal(reports[n-2].Scores, last.Scores) {
		require.NotEqual(t, reports[n-2].Schedule.Interviews, last.Schedule.Interviews, "%s: the same schedule told twice", where)
	}

	require.Equal(t, s.Scores, last.Scores, "%s: with its scores, their proofs and their bounds", where)
}

// No scores are told twice in a row along the way: a schedule the search
// keeps for its own criteria, finer than the objectives, with the scores
// told last, is not a new report, on one grid or two, with one worker or
// several. And the last schedule told is the result (R12): when the search
// ends on a schedule it did not tell, another worker's or one of the same
// scores, it tells it then, the only report that may repeat the scores of
// the one before.
func TestTheProgressTellsEachScoreOnceAndTheResultLast(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		for _, workers := range []int{1, 3} {
			for seed := range uint64(10) {
				p, o := tightHour(t, paused)
				reports, s := told(t, p, o, planning.SearchOptions{Seed: seed, Iterations: 600, Workers: workers})
				requireToldOnce(t, reports, s, "paused %v, %d workers, seed %d", paused, workers, seed)
			}
		}
	}

	// Desks, which Search plans as clones of their recruiters.
	for seed := range uint64(4) {
		p, o := fair(2, 6, 2)
		reports, s := told(t, p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 2})
		requireToldOnce(t, reports, s, "desks, seed %d", seed)
	}
}

// The same on replannings, the changes second, short and long, where the
// search on all the objectives often ends on a schedule better for its own
// criteria alone: seed 28 of stream 83, stopped after 40 moves, ended on
// one it had not told, with the scores told last.
func TestTheProgressOfAReplanningTellsTheResultLast(t *testing.T) {
	t.Parallel()

	cases := []struct{ seed, stream uint64 }{{28, 83}}
	for seed := range uint64(12) {
		cases = append(cases, struct{ seed, stream uint64 }{seed, 79})
	}

	repeated := 0

	for _, c := range cases {
		for _, moves := range []int{40, 100, 600} {
			for _, workers := range []int{1, 3} {
				p, o, first := changesSecond(t, c.seed, c.stream)
				reports, s := told(t, p, o, planning.SearchOptions{Seed: c.seed, Iterations: moves, Workers: workers, Start: first})
				requireToldOnce(t, reports, s, "seed %d, stream %d, %d moves, %d workers", c.seed, c.stream, moves, workers)

				if n := len(reports); n > 1 && sameScores(reports[n-2], reports[n-1]) {
					repeated++
				}
			}
		}
	}

	require.Positive(t, repeated, "some searches end on a schedule they had not told, with the scores told last")
}

// A replanning with several workers gives the same schedule run after run:
// the schedule the search on all the objectives goes on from, of those the
// turns before the changes find, does not depend on which worker is heard
// first. The workers together, then one after another in three orders: on
// these, the race of the workers gave one schedule or another.
func TestAReplanningIsTheSameWhateverTheRaceOfTheWorkers(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ seed, stream uint64 }{{20, 79}, {21, 79}, {28, 79}, {31, 79}, {33, 79}, {9, 80}, {20, 80}, {3, 81}} {
		p, o, first := changesSecond(t, c.seed, c.stream)
		so := planning.SearchOptions{Seed: c.seed, Iterations: 600, Workers: 3, Start: first}

		want, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err)

		for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}} {
			s, err := planning.Search(t.Context(), p, o, planning.InOrder(so, order...))
			require.NoError(t, err)
			require.Equal(t, want.Interviews, s.Interviews, "seed %d, stream %d, the workers in the order %v", c.seed, c.stream, order)

			_, from := planning.TurnsBefore(t.Context(), p, o, planning.InOrder(so, order...))
			_, together := planning.TurnsBefore(t.Context(), p, o, so)
			require.NotNil(t, from)
			require.NotNil(t, together)
			require.Equal(t, together.Interviews, from.Interviews, "seed %d, stream %d, the turns in the order %v", c.seed, c.stream, order)
		}

		for run := range 3 {
			s, err := planning.Search(t.Context(), p, o, so)
			require.NoError(t, err)
			require.Equal(t, want.Interviews, s.Interviews, "seed %d, stream %d, run %d", c.seed, c.stream, run)
		}
	}
}

// pausedAgain is a replanning of tightHour with its pause, after a candidate
// and a recruiter change their hours, the changes third: with no schedule
// to start from, the search goes through the coarse grid, then the turns
// before the changes, then all the objectives.
func pausedAgain(t *testing.T, seed uint64) (*planning.Problem, planning.Options) {
	t.Helper()

	p, o := tightHour(t, true)

	first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 100, Workers: 1})
	require.NoError(t, err)

	rnd := rand.New(rand.NewPCG(seed, 7))
	p.Candidates[rnd.IntN(len(p.Candidates))].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}
	p.Recruiters[rnd.IntN(len(p.Recruiters))].Availability = []planning.Interval{{Start: clock(9, 10), End: clock(10, 0)}}

	o.Previous = first
	o.Objectives = slices.Insert(slices.Clone(o.Objectives), 2, planning.MinChanges)

	return p, o
}

// The turns before the changes do not tell again what the coarse grid told
// last: their first schedule is the one it stopped on. And the three
// phases end on the result, told last, the same whatever the race of the
// workers.
func TestTheTurnsDoNotRepeatWhatTheCoarseGridTold(t *testing.T) {
	t.Parallel()

	for _, workers := range []int{1, 3} {
		for seed := range uint64(10) {
			p, o := pausedAgain(t, seed)
			so := planning.SearchOptions{Seed: seed, Iterations: 600, Workers: workers}

			reports, s := told(t, p, o, so)
			requireToldOnce(t, reports, s, "%d workers, seed %d", workers, seed)

			if workers == 3 {
				again, err := planning.Search(t.Context(), p, o, planning.InOrder(so, 2, 1, 0))
				require.NoError(t, err)
				require.Equal(t, s.Interviews, again.Interviews, "seed %d: the workers in another order", seed)
			}
		}
	}
}

// The turns before the changes stop at the first one that finds nothing
// better on all the objectives. With the budget of one turn, of two and of
// four: when the second turn finds nothing better than the first, the
// turns of the longest budget stop there too, on the same schedule, and
// leave the rest of the moves to the search on all the objectives.
func TestTheTurnsStopAtTheFirstThatFindsNothingBetter(t *testing.T) {
	t.Parallel()

	stopped, went := 0, 0

	for seed := range uint64(12) {
		for _, workers := range []int{1, 3} {
			p, o, first := changesSecond(t, seed, 79)
			turns := func(moves int) (int, *planning.Schedule, []planning.Score) {
				used, from := planning.TurnsBefore(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers, Start: first})
				require.NotNil(t, from, "seed %d", seed)

				scores, err := planning.Evaluate(p, o, from)
				require.NoError(t, err)

				return used, from, scores
			}

			_, _, one := turns(1000) // half of the budget, 500 moves: one turn
			used2, from2, two := turns(2000)
			used4, from4, four := turns(4000)

			require.GreaterOrEqual(t, worse(t, one, two), 0, "seed %d: a turn more is no worse", seed)
			require.GreaterOrEqual(t, worse(t, two, four), 0, "seed %d", seed)

			if worse(t, one, two) == 0 { // nothing better in the second turn
				stopped++

				require.Equal(t, used2, used4, "seed %d, %d workers: no third turn", seed, workers)
				require.Equal(t, from2.Interviews, from4.Interviews, "seed %d, %d workers", seed, workers)
			} else {
				went++

				require.GreaterOrEqual(t, used4, used2, "seed %d, %d workers", seed, workers)
			}
		}
	}

	require.Positive(t, stopped, "some turns find nothing better")
	t.Logf("stopped after the second turn %d times, went on %d times", stopped, went)
}

// With several workers, the turns go on from the best schedule of all the
// workers on all the objectives, the first worker's of two as good: the one
// the workers find each alone, with their own seeds, whichever is heard
// first when they search together. (Each alone is what each does together
// in the first turn only, the one these moves leave time for: the next one
// starts every worker from the schedule of the best.)
func TestTheTurnsGoOnFromTheBestOfAllTheWorkers(t *testing.T) {
	t.Parallel()

	others := 0

	for seed := range uint64(20) {
		p, o, first := changesSecond(t, seed, 79)
		so := planning.SearchOptions{Seed: seed, Iterations: 600, Workers: 3, Start: first}

		_, together := planning.TurnsBefore(t.Context(), p, o, so)
		require.NotNil(t, together, "seed %d", seed)

		_, last := planning.TurnsBefore(t.Context(), p, o, planning.InOrder(so, 2, 1, 0))
		require.NotNil(t, last, "seed %d", seed)
		require.Equal(t, together.Interviews, last.Interviews, "seed %d: the last worker heard first", seed)

		var (
			want *planning.Schedule
			best []planning.Score
			from int
		)

		for w := range 3 {
			alone := so
			alone.Seed, alone.Workers = seed+uint64(w), 1

			_, own := planning.TurnsBefore(t.Context(), p, o, alone)
			require.NotNil(t, own, "seed %d, worker %d", seed, w)

			scores, err := planning.Evaluate(p, o, own)
			require.NoError(t, err)

			if want == nil || worse(t, best, scores) > 0 {
				want, best, from = own, scores, w
			}
		}

		require.Equal(t, want.Interviews, together.Interviews, "seed %d: the schedule of worker %d", seed, from)

		if from > 0 {
			others++
		}
	}

	require.Positive(t, others, "some come from another worker than the first")
}

// A turn as good on the objectives before the changes and better on the
// others is a better one: the turns go on from its schedule. Seed 145 of
// stream 79, with one worker: a turn after the first finds the meetings of
// the first with a shorter day, 270 minutes against 330, which the turns
// used to leave aside.
func TestATurnAsGoodBeforeTheChangesAndBetterAfterIsTakenOn(t *testing.T) {
	t.Parallel()

	p, o, first := changesSecond(t, 145, 79)

	_, from := planning.TurnsBefore(t.Context(), p, o, planning.SearchOptions{Seed: 145, Iterations: 40, Workers: 1, Start: first})
	require.NotNil(t, from)

	scores, err := planning.Evaluate(p, o, from)
	require.NoError(t, err)
	require.Equal(t, []int{5, 0, 270}, []int{scores[0].Value, scores[1].Value, scores[2].Value}, "meetings, changes, minutes of the recruiters")
}

// The schedules told are the listener's, to keep or to change: one who
// empties each schedule it is told hears the same reports as one who leaves
// them alone, and the search returns the same schedule.
func TestTheSchedulesToldAreTheListenersToChange(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ seed, stream uint64 }{{28, 83}, {0, 79}, {1, 79}, {2, 79}} {
		for _, moves := range []int{40, 600} {
			p, o, first := changesSecond(t, c.seed, c.stream)
			so := planning.SearchOptions{Seed: c.seed, Iterations: moves, Workers: 1, Start: first}

			reports, want := told(t, p, o, so)

			heard := 0
			so.Progress = func(pr planning.Progress) {
				heard++
				pr.Schedule.Interviews = nil
			}

			s, err := planning.Search(t.Context(), p, o, so)
			require.NoError(t, err)
			require.Equal(t, want.Interviews, s.Interviews, "seed %d, %d moves", c.seed, moves)
			require.Len(t, reports, heard, "seed %d, %d moves: as many reports", c.seed, moves)
		}
	}
}
