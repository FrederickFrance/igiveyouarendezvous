package planning_test

import (
	"context"
	"math"
	"math/rand/v2"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A search that is given its moves is the search of before, move for
// move, whatever the share of its profile: the share is for a time limit
// and no number of moves.
func TestASearchGivenItsMovesIsTheSameWhateverTheShare(t *testing.T) {
	t.Parallel()

	for seed := range uint64(4) {
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 69)), 40)

		search := func(share float64) *planning.Schedule {
			pr := planning.DefaultProfile()
			pr.HistoryShare = share

			// With a time limit too, as the command line always has one:
			// the moves decide.
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
			defer cancel()

			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 2000, Profile: &pr})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))

			return s
		}

		none, shared, hundredth := search(0), search(0.03), search(0.0001)

		for _, s := range []*planning.Schedule{shared, hundredth} {
			require.True(t, slicesEqualInterviews(none.Interviews, s.Interviews), "seed %d", seed)
			require.Equal(t, none.Scores, s.Scores, "seed %d", seed)
		}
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
// several workers, a patience, a history of the profile shorter than ten
// moves, a share of all the moves — with a time limit that has passed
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
// share of the moves its search expected, ten at least and the length it
// had at most: to the move.
func explained(h planning.HistoryChange, share float64) bool {
	return h.To == int(min(max(math.Round(float64(h.Expected)*share), 10), float64(h.From)))
}

// The search tells when it makes its history again, shorter: once for
// each search a worker makes, with the lengths before and after, the moves
// the search had made and those it counted it would make. The calls come
// one at a time, with those of the progress: a call that stays a while
// would see another come in. A search that is given its moves tells
// nothing, nor does the search of the default profile, which has no
// share.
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

		require.Equal(t, 1000, h.From)
		require.Equal(t, 10, h.To, "a ten-thousandth of the moves: ten at least")
		require.GreaterOrEqual(t, h.Made, 20, "twenty moves at least tell a pace")
		require.GreaterOrEqual(t, h.Expected, h.Made, "the moves expected in all are no fewer than those made")
		require.True(t, explained(h, share), "%+v", h)
		require.Positive(t, h.Elapsed)
		require.Less(t, h.Elapsed, limit)
	}

	// Given its moves, with a time limit too: nothing is made again, and
	// nothing told. Nor with the default profile.
	for name, so := range map[string]planning.SearchOptions{
		"given its moves":     {Seed: 3, Workers: 1, Profile: &short, Iterations: 500},
		"the default profile": {Seed: 3, Workers: 1},
	} {
		so.HistoryChanged = func(h planning.HistoryChange) {
			require.Fail(t, "a history told as made again", "%s: %+v", name, h)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		_, err := planning.Search(ctx, p, o, so)

		cancel()

		require.NoError(t, err, name)
	}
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
		Seed: 3, Workers: 1, Profile: &short,
		HistoryChanged: func(h planning.HistoryChange) { told = append(told, h) },
	})
	require.NoError(t, err)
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
