package planning

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// Of the schedules offered, the one to go on from is the best on all the
// objectives and, of two as good, the one of the first worker, then the
// first that worker found: whatever the order the workers are heard in,
// each telling its own in the order it finds them.
func TestTheScheduleToGoOnFromIgnoresTheRaceOfTheWorkers(t *testing.T) {
	t.Parallel()

	scores := func(meetings, changes int) []Score {
		return []Score{{Objective: MaxMeetings, Value: meetings}, {Objective: MinChanges, Value: changes}}
	}

	type offer struct {
		sched  *Schedule
		scores []Score
		worker int
	}

	offers := []offer{
		{&Schedule{}, scores(4, 2), 0}, // worker 0's first,
		{&Schedule{}, scores(5, 3), 0}, // a better one: the one to go on from,
		{&Schedule{}, scores(5, 3), 0}, // and one as good, found after it
		{&Schedule{}, scores(5, 3), 1}, // worker 1's, as good: the first worker's stays
		{&Schedule{}, scores(5, 4), 2}, // worker 2's, with more changes
		{&Schedule{}, scores(4, 0), 2}, // then with fewer meetings
	}
	want := offers[1].sched

	// Every order in which the workers may be heard: all of them, but those
	// where a worker's own schedules change places.
	orders, order := 0, []int{0, 1, 2, 3, 4, 5}

	var each func(k int)

	each = func(k int) {
		if k == len(order) {
			at := func(i int) int { return slices.Index(order, i) }
			if at(0) > at(1) || at(1) > at(2) || at(4) > at(5) {
				return
			}

			orders++

			var pick chosen

			better := 0

			for _, i := range order {
				if pick.offer(offers[i].sched, offers[i].scores, offers[i].worker) {
					better++
				}
			}

			require.Same(t, want, pick.sched, "heard in the order %v", order)
			require.Equal(t, scores(5, 3), pick.scores)
			require.Positive(t, better, "the first one at least is better than all before")

			return
		}

		for i := k; i < len(order); i++ {
			order[k], order[i] = order[i], order[k]
			each(k + 1)
			order[k], order[i] = order[i], order[k]
		}
	}

	each(0)
	require.Equal(t, 60, orders, "6!/(3! 2!) orders")

	// The first worker's, heard after another worker's as good, takes its
	// place, and keeps it against its own later ones and worse ones. Only
	// the first one and those with better scores are better than all those
	// before: a turn that finds none of them is the last.
	var pick chosen

	require.True(t, pick.offer(offers[3].sched, offers[3].scores, 1), "the first offered")
	require.False(t, pick.offer(offers[1].sched, offers[1].scores, 0), "the first worker's, as good: no better")
	require.Same(t, want, pick.sched, "but taken")
	require.False(t, pick.offer(offers[2].sched, offers[2].scores, 0), "the same worker's, as good, found later")
	require.False(t, pick.offer(offers[3].sched, offers[3].scores, 1), "another worker's, as good")
	require.False(t, pick.offer(offers[4].sched, offers[4].scores, 0), "worse")
	require.Same(t, want, pick.sched)

	fewer := &Schedule{}
	require.True(t, pick.offer(fewer, scores(5, 2), 2), "fewer changes")
	require.Same(t, fewer, pick.sched)
	require.True(t, pick.offer(offers[0].sched, scores(6, 9), 1), "more meetings, whatever the changes")
	require.Same(t, offers[0].sched, pick.sched)
}

// The turns before the changes are told each new best of each worker, with
// its worker, and the progress nothing: from the same schedule to start
// from, every worker is heard from its first schedule on, in the order of
// its own moves, though another worker told the same one before. The
// progress of the other searches tells a schedule only when it is better
// than the one told last, whoever found it: one first schedule.
func TestTheTurnsAreToldEachBestOfEachWorker(t *testing.T) {
	t.Parallel()

	better := 0

	for seed := range uint64(4) {
		p, o := randomChoosers(rand.New(rand.NewPCG(seed, 59)))

		start, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 2, Workers: 1})
		require.NoError(t, err)

		for _, each := range []bool{true, false} {
			var (
				first [3]int // the reports of each worker at its first schedule
				moves [3]int // the moves of the last report of each worker
				n     int
			)

			heard := func(pr Progress) {
				n++

				if pr.Iterations == 0 {
					first[pr.worker]++
				}

				require.GreaterOrEqual(t, pr.Iterations, moves[pr.worker], "seed %d: worker %d, in the order of its moves", seed, pr.worker)
				moves[pr.worker] = pr.Iterations
			}

			so := SearchOptions{Seed: seed, Iterations: 200, Workers: 3, Start: start, Progress: heard}
			if each {
				so.bests, so.Progress = heard, func(Progress) { t.Error("the progress is told nothing") }
			}

			_, _, err := search(t.Context(), p, o, so, phase{}, 0)
			require.NoError(t, err)

			if each {
				require.Equal(t, [3]int{1, 1, 1}, first, "seed %d: each worker's first schedule", seed)

				better += n - 3
			} else {
				require.Equal(t, 1, first[0]+first[1]+first[2], "seed %d: one first schedule, the same for all", seed)
			}
		}
	}

	require.Positive(t, better, "and their better ones")
}
