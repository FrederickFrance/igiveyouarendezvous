package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

func growProfile() *planning.Profile {
	pr := planning.DefaultProfile()
	pr.GrowStart = true

	return &pr
}

// The growing start is a setting of the profile files, off in the default
// profile and in every profile built in.
func TestTheGrowingStartIsOffByDefault(t *testing.T) {
	t.Parallel()

	require.False(t, planning.DefaultProfile().GrowStart)

	for _, pr := range planning.Profiles() {
		require.False(t, pr.GrowStart, pr.Name)
	}
}

// It does nothing with fewer than twenty candidates, nor when the search
// keeps an interview of a schedule to start from: the run is the usual
// one, move for move.
func TestTheGrowingStartIsForAnEmptyScheduleOfManyCandidates(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3) {
		few, fo := planning.Crowd(rand.New(rand.NewPCG(seed, 65)), 19)
		so := planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1}
		usual := profileSearched(t, few, fo, so)
		counts := moved(t, few, fo, so)

		so.Profile = growProfile()
		require.Equal(t, usual.Interviews, profileSearched(t, few, fo, so).Interviews, "seed %d: nineteen candidates", seed)
		require.Equal(t, counts, moved(t, few, fo, so), "seed %d: move for move", seed)

		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 65)), 40)

		first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 30, Workers: 1})
		require.NoError(t, err)

		so = planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Start: first}
		usual = profileSearched(t, p, o, so)
		counts = moved(t, p, o, so)

		so.Profile = growProfile()
		require.Equal(t, usual.Interviews, profileSearched(t, p, o, so).Interviews, "seed %d: resumed", seed)
		require.Equal(t, counts, moved(t, p, o, so), "seed %d: resumed, move for move", seed)

		// Nor from one fixed plan, with thirty-nine candidates left to
		// place: the whole plan of one candidate, kept where it is.
		one := &planning.Schedule{}

		for _, iv := range first.Interviews {
			if iv.Candidate == first.Interviews[0].Candidate {
				iv.Fixed = true
				one.Interviews = append(one.Interviews, iv)
			}
		}

		so = planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Start: one}
		usual = profileSearched(t, p, o, so)
		counts = moved(t, p, o, so)

		so.Profile = growProfile()
		require.Equal(t, usual.Interviews, profileSearched(t, p, o, so).Interviews, "seed %d: one plan fixed", seed)
		require.Equal(t, counts, moved(t, p, o, so), "seed %d: one plan fixed, move for move", seed)

		// Nor from the plans of a few candidates, kept and not fixed, with
		// more than twenty left to place.
		some := &planning.Schedule{}

		for _, iv := range first.Interviews {
			if iv.Candidate < 5 {
				some.Interviews = append(some.Interviews, iv)
			}
		}

		so = planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Start: some}
		usual = profileSearched(t, p, o, so)
		counts = moved(t, p, o, so)

		so.Profile = growProfile()
		require.Equal(t, usual.Interviews, profileSearched(t, p, o, so).Interviews, "seed %d: a few plans kept", seed)
		require.Equal(t, counts, moved(t, p, o, so), "seed %d: a few plans kept, move for move", seed)

		// From an empty schedule of forty candidates it is another run.
		so = planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1}
		counts = moved(t, p, o, so)
		so.Profile = growProfile()
		require.NotEqual(t, counts, moved(t, p, o, so), "seed %d: the growing start is made", seed)
	}
}

// A search with the growing start gives a schedule that keeps the rules,
// the same run after run, whatever ends it: a handful of moves, enough for
// every stage, several workers, a time limit; what it tells is told once
// everybody is in play, in one way, and it returns the same schedule with
// a listener and without (see requireOneWay); and it leaves
// nobody out that the usual search plans when the days hold everybody.
func TestTheGrowingStartGivesAValidScheduleWhateverEndsTheSearch(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3) {
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 65)), 40)

		for _, moves := range []int{1, 7, 300} {
			for _, workers := range []int{1, 2} {
				// With a listener and without, twice the same search: the
				// same schedule (see requireOneWay).
				so := planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers, Profile: growProfile()}
				requireOneWay(t, p, o, so, fmt.Sprintf("the growing start, seed %d, %d moves, %d workers", seed, moves, workers))
			}
		}

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: seed, Workers: 2, Profile: growProfile()})

		cancel()

		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		usual, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 600, Workers: 1})
		require.NoError(t, err)

		grown, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 600, Workers: 1, Profile: growProfile()})
		require.NoError(t, err)
		require.InDelta(t, len(usual.Interviews), len(grown.Interviews), 8, "seed %d: about as many meetings", seed)
	}
}

// The long start is not made with the growing one: asked together, on a
// problem whose meetings have two lengths, the run is the one of the
// growing start alone, move for move.
func TestTheLongStartIsNotMadeWithTheGrowingOne(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3) {
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 65)), 40)
		p.Recruiters[0].Duration = time.Hour
		require.True(t, planning.TwoLengths(p, o))

		so := planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Profile: growProfile()}
		grown := profileSearched(t, p, o, so)
		counts := moved(t, p, o, so)

		so.Profile.LongStart = true
		require.Equal(t, grown.Interviews, profileSearched(t, p, o, so).Interviews, "seed %d", seed)
		require.Equal(t, counts, moved(t, p, o, so), "seed %d: move for move", seed)

		// Which the long start alone is not.
		long := planning.DefaultProfile()
		long.LongStart = true
		so.Profile = &long
		require.NotEqual(t, counts, moved(t, p, o, so), "seed %d: the long start alone is another run", seed)
	}
}

// Every worker makes a growing start of its own: with two workers and four
// stages of twenty-five moves, a quarter of four hundred, nothing is told
// before the hundredth move of the worker that tells it. A worker that
// started as usual would tell its schedule at once.
func TestEveryWorkerMakesAGrowingStartOfItsOwn(t *testing.T) {
	t.Parallel()

	for seed := range uint64(4) {
		p, o := planning.Crowd(rand.New(rand.NewPCG(seed, 65)), 40)

		for _, workers := range []int{1, 2, 3} {
			told := 0

			_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
				Seed: seed, Iterations: 400, Workers: workers, Profile: growProfile(),
				Progress: func(pr planning.Progress) {
					told++

					require.GreaterOrEqual(t, pr.Iterations, 100, "seed %d, %d workers", seed, workers)
				},
			})
			require.NoError(t, err)
			require.Positive(t, told)
		}
	}
}
