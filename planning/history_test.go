package planning_test

import (
	"context"
	"math"
	"math/rand/v2"
	"reflect"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A search that is given its moves knows how many it makes: with a share,
// its history is their share from its first move, and it tells so before
// it starts. Nothing is measured: the same seed gives the same schedule,
// on every machine. A share that gives the history of the profile, or
// more, changes nothing: the search is that of a profile without a share,
// move for move.
//
// The share was once for a time limit alone, and a search given its moves
// kept the history of its profile whatever the share.
func TestASearchGivenItsMovesTakesItsShareFromTheStart(t *testing.T) {
	t.Parallel()

	const moves = 2000

	differs := false

	for _, seed := range []uint64{0, 5, 8} { // the best is found with either history in most of the others
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 69)), 40)

		search := func(share float64) (*planning.Schedule, []planning.HistoryChange) {
			pr := planning.DefaultProfile()
			pr.HistoryShare = share

			var told []planning.HistoryChange

			// With a time limit too, as the command line always has one:
			// the moves decide.
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
			defer cancel()

			s, err := planning.Search(ctx, p, o, planning.SearchOptions{
				Seed: seed, Workers: 1, Iterations: moves, Profile: &pr,
				HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
			})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))

			return s, told
		}

		same := func(a, b *planning.Schedule) bool {
			return slicesEqualInterviews(a.Interviews, b.Interviews) && reflect.DeepEqual(a.Scores, b.Scores)
		}

		none, told := search(0)
		require.Empty(t, told, "no share, nothing told")

		// Half of two thousand moves is the history of the profile.
		whole, told := search(0.5)
		require.Empty(t, told, "the history it has: nothing told")
		require.True(t, same(none, whole), "seed %d", seed)

		short, told := search(0.06)
		require.Len(t, told, 1, "once, for the one search of the one worker")

		h := told[0]
		require.Zero(t, h.Worker)
		require.True(t, h.Given, "given, not counted at a pace")
		require.Zero(t, h.Made, "known from the start")
		require.Equal(t, moves, h.Expected)
		require.Equal(t, 1000, h.From)
		require.Equal(t, 120, h.To, "six hundredths of two thousand moves")
		require.True(t, explained(h, 0.06))

		again, _ := search(0.06)
		require.True(t, same(short, again), "seed %d: the same seed, the same schedule", seed)

		differs = differs || !same(none, short)
	}

	require.True(t, differs, "a history of a hundred and twenty moves searches as one of a thousand does")

	// Several workers, as the program has by default: each is given the
	// moves, each has their share from the start and tells it, and the
	// same seed still gives the same schedule.
	p, o := planning.Crowd(rand.New(rand.NewPCG(7, 69)), 40)

	pr := planning.DefaultProfile()
	pr.HistoryShare = 0.06

	three := func() (*planning.Schedule, []planning.HistoryChange) {
		var told []planning.HistoryChange

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
			Seed: 7, Workers: 3, Iterations: moves, Profile: &pr,
			HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
		})
		require.NoError(t, err)

		return s, told
	}

	first, told := three()
	require.Len(t, told, 3, "once for each of the three workers")

	workers := []int{}

	for _, h := range told {
		workers = append(workers, h.Worker)

		require.True(t, h.Given)
		require.Zero(t, h.Made)
		require.Equal(t, moves, h.Expected, "each worker is given the moves")
		require.Equal(t, 120, h.To)
	}

	require.ElementsMatch(t, []int{0, 1, 2}, workers)

	second, _ := three()
	require.True(t, slicesEqualInterviews(first.Interviews, second.Interviews), "three workers, the same seed, the same schedule")
	require.Equal(t, first.Scores, second.Scores)
}

// The turns before the changes of a replanning are given moves of their
// own, which are not those the search was given: they keep the history of
// the profile and tell nothing. The search on all the objectives, which
// comes after them with the moves that are left, takes its share of
// those.
func TestTheTurnsBeforeTheChangesKeepTheHistoryOfTheProfile(t *testing.T) {
	t.Parallel()

	const (
		share = 0.1
		moves = 3000
	)

	p, o := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 60)
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinEndTimes}

	first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 50})
	require.NoError(t, err)

	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinEndTimes, planning.MinChanges, planning.MinRecruiterSpan}
	o.Previous = first

	short := planning.DefaultProfile()
	short.HistoryShare = share

	var told []planning.HistoryChange

	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{
		Seed: 3, Workers: 1, Iterations: moves, Profile: &short, Start: first,
		HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
	})
	require.NoError(t, err)
	require.Len(t, told, 1, "the search on all the objectives, and no turn: %+v", told)

	h := told[0]
	require.True(t, h.Given)
	require.Zero(t, h.Made)
	require.LessOrEqual(t, h.Expected, moves-500, "a turn at least was made before")
	require.GreaterOrEqual(t, h.Expected, moves/2, "the turns have half of the moves at most")
	require.True(t, explained(h, share), "%+v", h)
}

// Given its moves, each search a worker makes has its part of them, and
// takes its share of that part: the coarser grid and the finer one a half
// each, and each combination of a link its own.
func TestEachSearchGivenItsMovesTakesTheShareOfItsOwn(t *testing.T) {
	t.Parallel()

	const (
		share = 0.1
		moves = 3000
	)

	short := planning.DefaultProfile()
	short.HistoryShare = share

	grids, og := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 40)
	og.MinGap = planning.Gap{Duration: 2 * time.Minute}

	links, ol := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 40)
	links.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	for name, c := range map[string]struct {
		p *planning.Problem
		o planning.Options
	}{"two grids": {grids, og}, "two combinations": {links, ol}} {
		var told []planning.HistoryChange

		_, err := planning.Search(t.Context(), c.p, c.o, planning.SearchOptions{
			Seed: 3, Workers: 1, Iterations: moves, Profile: &short,
			HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
		})
		require.NoError(t, err, name)
		require.Len(t, told, 2, name)

		for _, h := range told {
			require.True(t, h.Given, name)
			require.Zero(t, h.Made, name)
			require.Equal(t, moves/2, h.Expected, name)
			require.Equal(t, 150, h.To, "%s: a tenth of fifteen hundred moves", name)
		}

		require.LessOrEqual(t, told[0].Elapsed, told[1].Elapsed, name)
	}
}

// A search with a time limit whose history is made again, as short as it
// gets or by a share one may set, gives a schedule that keeps the rules.
func TestASearchWhoseHistoryIsShortenedKeepsTheRules(t *testing.T) {
	t.Parallel()

	for seed, share := range []float64{0.0001, 0.0001, 0.03} {
		p, o := planning.Crowd(rand.New(rand.NewPCG(uint64(seed), 69)), 40)

		pr := planning.DefaultProfile()
		pr.HistoryShare = share

		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)

		s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: uint64(seed), Workers: 1, Profile: &pr})

		cancel()

		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.NotEmpty(t, s.Interviews)
	}
}

// The searches that make several runs, or that end early, keep the rules
// with a history made again as short as it gets: the phases of a fine
// grid, the combinations of links, the long and the growing starts,
// several workers, a patience, a history of the profile shorter than a
// hundred moves, a share of all the moves — with a time limit that has passed
// already, one too short for a move, and one long enough for the history
// to be made again. Nothing is timed here but the limits.
func TestTheSearchesOfSeveralRunsKeepTheRulesWithAShortHistory(t *testing.T) {
	t.Parallel()

	short := func(change func(*planning.Profile)) *planning.Profile {
		pr := planning.DefaultProfile()
		pr.HistoryShare = 0.0001

		if change != nil {
			change(&pr)
		}

		return &pr
	}

	for name, prepare := range map[string]func(p *planning.Problem, o *planning.Options, so *planning.SearchOptions){
		"the default profile": func(*planning.Problem, *planning.Options, *planning.SearchOptions) {},
		"a short history":     func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) { so.Profile = short(nil) },
		"a share of all the moves": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.HistoryShare = 1 })
		},
		"a history of four moves": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.History = 4 })
		},
		"a history of one move": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.History = 1 })
		},
		"shakes": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.Stall = 30 })
		},
		"a long start": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.LongStart = true })
		},
		"a growing start": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile = short(func(pr *planning.Profile) { pr.GrowStart = true })
		},
		"three workers": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile, so.Workers = short(nil), 3
		},
		"a fine grid": func(_ *planning.Problem, o *planning.Options, so *planning.SearchOptions) {
			so.Profile, so.Workers = short(nil), 2
			o.MinGap = planning.Gap{Duration: 10 * time.Minute}
		},
		"links": func(p *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile, so.Workers = short(nil), 2
			p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}, {Groups: [][]int{{2}, {3}}}}
		},
		"a patience": func(_ *planning.Problem, _ *planning.Options, so *planning.SearchOptions) {
			so.Profile, so.Patience = short(nil), 20*time.Millisecond
		},
	} {
		for _, limit := range []time.Duration{-time.Second, time.Nanosecond, 3 * time.Millisecond, 200 * time.Millisecond} {
			p, o := planning.Crowd(rand.New(rand.NewPCG(7, 909)), 40)
			so := planning.SearchOptions{Seed: 5, Workers: 1}
			prepare(p, &o, &so)

			ctx, cancel := context.WithTimeout(t.Context(), limit)
			s, err := planning.Search(ctx, p, o, so)

			cancel()

			require.NoError(t, err, "%s, %v", name, limit)
			require.NoError(t, planning.Check(p, o, s), "%s, %v", name, limit)
		}
	}

	// A search cancelled on its way, before and after the twentieth of
	// its time.
	for _, after := range []time.Duration{time.Millisecond, 40 * time.Millisecond} {
		p, o := planning.Crowd(rand.New(rand.NewPCG(8, 909)), 40)

		ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
		timer := time.AfterFunc(after, cancel)

		s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 3, Workers: 2, Profile: short(nil)})

		timer.Stop()
		cancel()

		require.NoError(t, err, "cancelled after %v", after)
		require.NoError(t, planning.Check(p, o, s), "cancelled after %v", after)
	}
}

// The share of the moves is a share: between nought and one, and a
// number. Nought is no share, and one the whole of the moves.
func TestTheShareOfTheHistoryIsAShare(t *testing.T) {
	t.Parallel()

	for _, share := range []float64{-0.1, 1.5, math.NaN(), math.Inf(1)} {
		pr := planning.DefaultProfile()
		pr.HistoryShare = share

		require.ErrorContains(t, pr.Validate(), "history-share is a share, between 0 and 1", "%v", share)
	}

	for _, share := range []float64{0, 0.03, 1} {
		pr := planning.DefaultProfile()
		pr.HistoryShare = share

		require.NoError(t, pr.Validate(), "%v", share)
	}
}

// explained tells whether the length a history was made again at is the
// share of the moves its search expected, a hundred at least and the length it
// had at most: to the move.
func explained(h planning.HistoryChange, share float64) bool {
	return h.To == int(min(max(math.Round(float64(h.Expected)*share), 100), float64(h.From)))
}

// The search tells when it makes its history again, shorter: once for
// each search a worker makes, with the lengths before and after, the moves
// the search had made and those it counted it would make. The calls come
// one at a time, with those of the progress: a call that stays a while
// would see another come in. The search of the default profile, which
// has no share, tells nothing.
func TestTheSearchTellsWhenItShortensItsHistory(t *testing.T) {
	t.Parallel()

	p, o := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 40)

	const (
		share = 0.0001
		limit = 2 * time.Second
	)

	short := planning.DefaultProfile()
	short.HistoryShare = share

	var (
		told     []planning.HistoryChange
		inside   atomic.Int32
		overlaps atomic.Int32
	)

	enter := func(stay time.Duration) {
		if inside.Add(1) > 1 {
			overlaps.Add(1)
		}

		time.Sleep(stay)
		inside.Add(-1)
	}

	so := planning.SearchOptions{
		Seed: 3, Workers: 2, Profile: &short,
		HistoryChanged: func(h planning.HistoryChange) {
			told = append(told, h)

			enter(150 * time.Millisecond)
		},
		Progress: func(planning.Progress) { enter(time.Millisecond) },
	}

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	s, err := planning.Search(ctx, p, o, so)

	cancel()

	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Zero(t, overlaps.Load(), "a call came in while another was inside")

	// On one thread (WebAssembly) the workers run one at a time, and the
	// second may not have its turn in time to tell.
	if runtime.GOOS == "js" {
		require.NotEmpty(t, told)
		require.LessOrEqual(t, len(told), 2)
	} else {
		require.Len(t, told, 2, "once for each of the two workers")
	}

	workers := map[int]bool{}

	for _, h := range told {
		require.Contains(t, []int{0, 1}, h.Worker)
		require.False(t, workers[h.Worker], "worker %d tells twice", h.Worker)

		workers[h.Worker] = true

		require.False(t, h.Given, "counted at a pace")
		require.Equal(t, 1000, h.From)
		require.Equal(t, 100, h.To, "a ten-thousandth of the moves: a hundred at least")
		require.GreaterOrEqual(t, h.Made, 20, "twenty moves at least tell a pace")
		require.GreaterOrEqual(t, h.Expected, h.Made, "the moves expected in all are no fewer than those made")
		require.True(t, explained(h, share), "%+v", h)
		require.Positive(t, h.Elapsed)
		require.Less(t, h.Elapsed, limit)
	}

	// The default profile has a share, and tells the same: three
	// hundredths of the moves.
	usual := []planning.HistoryChange{}

	ctx, cancel = context.WithTimeout(t.Context(), limit)
	_, err = planning.Search(ctx, p, o, planning.SearchOptions{
		Seed: 3, Workers: 1,
		HistoryChanged: func(h planning.HistoryChange) { usual = append(usual, h) },
	})

	cancel()

	require.NoError(t, err)

	for _, h := range usual { // none on a machine fast enough for thirty thousand moves
		require.True(t, explained(h, 0.03), "%+v", h)
	}

	// Without a share nothing is made again, and nothing told.
	none := planning.DefaultProfile()
	none.HistoryShare = 0

	ctx, cancel = context.WithTimeout(t.Context(), 300*time.Millisecond)
	_, err = planning.Search(ctx, p, o, planning.SearchOptions{
		Seed: 3, Workers: 1, Profile: &none,
		HistoryChanged: func(h planning.HistoryChange) { require.Fail(t, "a history told as made again", "%+v", h) },
	})

	cancel()

	require.NoError(t, err)
}

// Each search a worker makes counts for itself. With a gap of the
// candidates that makes the grid finer, the coarse grid is searched first,
// for half of the time, then the fine one: each tells its history made
// again, with its own moves — those its length was counted from, and not
// those of the search before added — on the clock of the whole search. A
// recruiter at two desks changes nothing to it.
//
// The moves were once added from one search to the next, as those of the
// progress are: a history of 18 moves was told with some 5,651 moves
// expected, of which it was no share.
func TestEachSearchOfAWorkerTellsItsOwnMoves(t *testing.T) {
	t.Parallel()

	p, o := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 40)
	p.Recruiters[0].Desks = 2
	o.MinGap = planning.Gap{Duration: 2 * time.Minute}

	const share = 0.02

	short := planning.DefaultProfile()
	short.HistoryShare = share

	var told []planning.HistoryChange

	limit := 2 * time.Second

	// A machine that is busy, or that looks for data races, may be too slow
	// for the fine grid to make the moves its pace is counted on: it has
	// more time then.
	for {
		told = nil

		ctx, cancel := context.WithTimeout(t.Context(), limit)
		_, err := planning.Search(ctx, p, o, planning.SearchOptions{
			Seed: 3, Workers: 1, Profile: &short,
			HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
		})

		cancel()

		require.NoError(t, err)

		if len(told) == 2 || limit > 20*time.Second {
			break
		}

		limit *= 4
	}

	require.Len(t, told, 2, "the coarse grid, then the fine one")
	require.Less(t, told[0].Elapsed, limit/2, "the coarse grid has the first half of the time")
	require.Greater(t, told[1].Elapsed, limit/2, "the fine grid starts when half of the time has passed")
	require.Less(t, told[1].Elapsed, limit)

	for _, h := range told {
		require.Zero(t, h.Worker)
		require.Equal(t, 1000, h.From)
		require.GreaterOrEqual(t, h.Made, 20)
		require.GreaterOrEqual(t, h.Expected, h.Made)
		require.True(t, explained(h, share), "the length is the share of the moves told: %+v", h)
	}
}

// With links, each combination is a search of its own, with its half of
// the time, and each tells its history made again: the time told is that
// of the whole search, the combination before counted, and the moves are
// those of the combination.
func TestTheHistoriesOfLinksAreToldOnTheClockOfTheWholeSearch(t *testing.T) {
	t.Parallel()

	p, o := planning.Crowd(rand.New(rand.NewPCG(11, 71)), 40)
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	const (
		share = 0.02
		limit = 2 * time.Second
	)

	short := planning.DefaultProfile()
	short.HistoryShare = share

	var told []planning.HistoryChange

	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()

	_, err := planning.Search(ctx, p, o, planning.SearchOptions{
		Seed: 5, Workers: 1, Profile: &short,
		HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
	})
	require.NoError(t, err)
	require.Len(t, told, 2, "once for each of the two combinations")
	require.Less(t, told[0].Elapsed, limit/2)
	require.Greater(t, told[1].Elapsed, limit/2, "the time of the first combination counts for the second")
	require.Less(t, told[1].Elapsed, limit)

	for _, h := range told {
		require.GreaterOrEqual(t, h.Made, 20)
		require.GreaterOrEqual(t, h.Expected, h.Made)
		require.True(t, explained(h, share), "the length is the share of the moves told: %+v", h)
	}
}

func slicesEqualInterviews(a, b []planning.Interview) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i].Candidate != b[i].Candidate || a[i].Start != b[i].Start || len(a[i].Recruiters) != len(b[i].Recruiters) {
			return false
		}

		for k := range a[i].Recruiters {
			if a[i].Recruiters[k] != b[i].Recruiters[k] {
				return false
			}
		}
	}

	return true
}
