package planning_test

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// profileSearched searches p with so and returns the schedule.
func profileSearched(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions) *planning.Schedule {
	t.Helper()

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)

	return s
}

// The default profile is the search without one: the same seed gives the
// same schedule, on one grid or two, with one worker or several.
func TestTheDefaultProfileIsTheSearchWithoutOne(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		for seed := range uint64(4) {
			p, o := tightHour(t, paused)
			so := planning.SearchOptions{Seed: seed, Iterations: 400, Workers: 2}
			without := profileSearched(t, p, o, so)

			pr := planning.DefaultProfile()
			so.Profile = &pr
			with := profileSearched(t, p, o, so)

			require.Equal(t, without.Interviews, with.Interviews, "paused %v, seed %d", paused, seed)
			require.Equal(t, without.Scores, with.Scores)
		}
	}
}

// Retime, Exact, Kempe and CutFrom, set in the options, go over the
// settings of the same names in the profile: the search is the one of the
// profile with them.
func TestTheSettingsOfTheOptionsGoOverTheProfile(t *testing.T) {
	t.Parallel()

	half, none, two := 0.5, 0.0, 2

	for seed := range uint64(3) {
		p, o := tightHour(t, true)

		given := planning.DefaultProfile()
		given.Retime, given.Exact, given.Kempe, given.CutFrom = 0.1, 0.2, 0.3, 0

		over := planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Profile: &given,
			Retime: &half, Exact: 0.4, Kempe: &none, CutFrom: &two}

		want := planning.DefaultProfile()
		want.Retime, want.Exact, want.Kempe, want.CutFrom = 0.5, 0.4, 0, 2
		in := planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Profile: &want}

		require.Equal(t, profileSearched(t, p, o, in).Interviews, profileSearched(t, p, o, over).Interviews, "seed %d", seed)
	}
}

// A profile whose settings do not hold is refused by Search; ProfileNamed
// knows the profiles built in, the default one first, and no other name.
func TestAWrongProfileIsRefused(t *testing.T) {
	t.Parallel()

	p, o := tightHour(t, false)

	wrong := planning.DefaultProfile()
	wrong.History = 0
	_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 10, Profile: &wrong})
	require.ErrorContains(t, err, "planning: profile: history is from 1 to 1000000 moves, not 0")

	require.Equal(t, "default", planning.Profiles()[0].Name)
	require.Equal(t, planning.DefaultProfile(), planning.Profiles()[0])

	for _, pr := range planning.Profiles() {
		named, err := planning.ProfileNamed(pr.Name)
		require.NoError(t, err)
		require.Equal(t, pr, named)
		require.NoError(t, pr.Validate(), pr.Name)
	}

	_, err = planning.ProfileNamed("nimble")
	require.ErrorContains(t, err, `planning: no such profile: "nimble"; the profiles are default`)
}

// A shake as long as a profile may make it, after every move, still stops
// when the context of the search is done; a longer one is refused.
func TestTheLongestShakeStillStopsOnTime(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "js" {
		t.Skip("a search stopped by the clock alone: WebAssembly runs one goroutine until it yields")
	}

	p, o := tightHour(t, false)
	pr := planning.DefaultProfile()
	pr.Stall, pr.Shake = 1, 1001
	require.ErrorContains(t, pr.Validate(), "shake is from 0 to 1000 moves, not 1001")

	pr.Shake = 1000
	require.NoError(t, pr.Validate())

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()

	done := make(chan struct{})

	go func() {
		defer close(done)

		_, _ = planning.Search(ctx, p, o, planning.SearchOptions{Workers: 2, Profile: &pr})
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Search did not stop 5 s after its context was done")
	}
}
