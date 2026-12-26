package planning_test

import (
	"context"
	"math"
	"math/rand/v2"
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
