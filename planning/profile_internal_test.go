package planning

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"
)

// profiled searches a fair of randomChoosers with the profile pr, for 300
// moves, and returns what the moves did.
func profiled(t *testing.T, seed uint64, pr Profile) []MoveCount {
	t.Helper()

	p, o := randomChoosers(rand.New(rand.NewPCG(seed, 37)))

	return profiledOn(t, p, o, seed, pr, 300)
}

// profiledOn searches p with the profile pr, and returns what the moves
// did.
func profiledOn(t *testing.T, p *Problem, o Options, seed uint64, pr Profile, iterations int) []MoveCount {
	t.Helper()

	var counts []MoveCount

	_, err := Search(t.Context(), p, o, SearchOptions{
		Seed: seed, Iterations: iterations, Workers: 1, Profile: &pr,
		Moves: func(c []MoveCount) { counts = c },
	})
	require.NoError(t, err)

	return counts
}

// triedOf returns the moves of the kind named tried.
func triedOf(counts []MoveCount, name string) int {
	for _, c := range counts {
		if c.Move == name {
			return c.Tried
		}
	}

	panic(name)
}

// A move whose share in the profile is nought is never drawn, where the
// default profile draws it.
func TestAMoveWithNoShareIsNeverDrawn(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		off  func(*Profile)
	}{
		{"swap", func(pr *Profile) { pr.Swap = 0 }},
		{"reassign", func(pr *Profile) { pr.Reassign = 0 }},
		{"chain", func(pr *Profile) { pr.Chain = 0 }},
		{"kempe", func(pr *Profile) { pr.Kempe = 0 }},
		{"exact", func(pr *Profile) { pr.Exact = 0 }},
		{"wave", func(pr *Profile) { pr.Wave = 0 }},
		{"retime", func(pr *Profile) { pr.Retime = 0 }},
	} {
		on, off := 0, 0

		for seed := range uint64(8) {
			pr := DefaultProfile()
			pr.Exact = 0.1
			on += triedOf(profiled(t, seed, pr), c.name)

			c.off(&pr)
			off += triedOf(profiled(t, seed, pr), c.name)
		}

		require.Positive(t, on, c.name)
		require.Zero(t, off, c.name)
	}

	// The team sittings, whose members may change, and the candidates with
	// many interviews, whose plans are cut.
	recomposed, cut := [2]int{}, [2]int{}

	for seed := range uint64(6) {
		_, p, o := teamed(t, seed, []Objective{MaxMeetings, MinRecruiterSpan, MaxTeamMembers}, 5, 4)
		q, oq := heroes(2)

		for i, pr := range []Profile{DefaultProfile(), {}} {
			if i == 1 {
				pr = DefaultProfile()
				pr.Recompose, pr.CutFrom = 0, 0
			}

			recomposed[i] += triedOf(profiledOn(t, p, o, seed, pr, 300), "recompose")
			cut[i] += triedOf(profiledOn(t, q, oq, seed, pr, 300), "cut")
		}
	}

	require.Positive(t, recomposed[0], "recompose")
	require.Zero(t, recomposed[1], "recompose")
	require.Positive(t, cut[0], "cut")
	require.Zero(t, cut[1], "cut")
}

// A short stall shakes the schedule: the moves of the shakes are made on
// top of the moves of the search, which the default profile makes alone
// on so few moves.
func TestAShortStallShakes(t *testing.T) {
	t.Parallel()

	made := func(counts []MoveCount) int {
		n := 0
		for _, c := range counts {
			n += c.Made
		}

		return n
	}

	shaken := 0

	for seed := range uint64(4) {
		require.Equal(t, 300, made(profiled(t, seed, DefaultProfile())), "seed %d", seed)

		// A shake of one move makes it in place of the move of its turn.
		pr := DefaultProfile()
		pr.Stall, pr.Shake = 5, 1
		require.Equal(t, 300, made(profiled(t, seed, pr)), "seed %d", seed)

		pr.Shake = 4
		if made(profiled(t, seed, pr)) > 300 {
			shaken++
		}
	}

	require.Positive(t, shaken)
}

// A move whose share in the profile is all is drawn far more than on the
// default share; the share of exact re-timings in the options goes over
// the profile's.
func TestAMoveWithAllTheShareIsDrawnMore(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name string
		all  func(*Profile)
	}{
		{"swap", func(pr *Profile) { pr.Swap = 1 }},
		{"reassign", func(pr *Profile) { pr.Swap, pr.Reassign = 0, 1 }},
		{"chain", func(pr *Profile) { pr.Swap, pr.Reassign, pr.Chain = 0, 0, 1 }},
	} {
		usual, all := 0, 0

		for seed := range uint64(6) {
			usual += triedOf(profiled(t, seed, DefaultProfile()), c.name)

			pr := DefaultProfile()
			c.all(&pr)
			all += triedOf(profiled(t, seed, pr), c.name)
		}

		require.Greater(t, all, 2*usual, c.name)
	}

	exact := 0

	for seed := range uint64(4) {
		p, o := randomChoosers(rand.New(rand.NewPCG(seed, 37)))
		pr := DefaultProfile()

		_, err := Search(t.Context(), p, o, SearchOptions{
			Seed: seed, Iterations: 300, Workers: 1, Profile: &pr, Exact: 0.2,
			Moves: func(c []MoveCount) { exact += triedOf(c, "exact") },
		})
		require.NoError(t, err)
	}

	require.Positive(t, exact, "SearchOptions.Exact over the profile's nought")
}

// The late acceptance history is as long as the profile says.
func TestTheHistoryIsTheProfiles(t *testing.T) {
	t.Parallel()

	p, o := randomChoosers(rand.New(rand.NewPCG(3, 41)))
	o, err := p.withDefaults(o)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 3)
	s.prof.History = 7
	s.run(t.Context(), SearchOptions{Iterations: 20}, func(*searcher, int) {})
	require.Len(t, s.history, 7)
}

// Nought noise never puts a candidate back at random; one in one always
// does; the default one in noiseRate sometimes.
func TestTheNoiseIsTheProfiles(t *testing.T) {
	t.Parallel()

	p, o := randomChoosers(rand.New(rand.NewPCG(5, 43)))
	o, err := p.withDefaults(o)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 5)
	noisy := func(noise int) int {
		s.prof.Noise = noise
		n := 0

		for range 400 {
			if s.noise() {
				n++
			}
		}

		return n
	}

	require.Zero(t, noisy(0))
	require.Equal(t, 400, noisy(1))
	require.InDelta(t, 400/noiseRate, noisy(noiseRate), 30)
}

// A ruin drawn at random takes out a third of the candidates served, up to
// the profile's Ruin, and up to three when few are served, unless the
// profile says fewer.
func TestARuinTakesAtMostTheProfiles(t *testing.T) {
	t.Parallel()

	s := &searcher{}

	for _, c := range []struct{ ruin, served, bound int }{
		{20, 1, 1}, {20, 2, 2}, {20, 5, 3}, {20, 30, 10}, {20, 90, 20},
		{1, 5, 1}, {1, 90, 1}, {2, 5, 2}, {2, 90, 2}, {5, 9, 3}, {5, 90, 5},
	} {
		s.prof.Ruin = c.ruin
		require.Equal(t, c.bound, s.ruinBound(c.served), "ruin %d, %d served", c.ruin, c.served)
	}
}

// Every worker goes by the profile, not only the first.
func TestEveryWorkerGoesByTheProfile(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3) {
		p, o := randomChoosers(rand.New(rand.NewPCG(seed, 37)))
		pr := DefaultProfile()
		pr.Swap = 0

		var counts []MoveCount

		_, err := Search(t.Context(), p, o, SearchOptions{
			Seed: seed, Iterations: 300, Workers: 3, Profile: &pr,
			Moves: func(c []MoveCount) { counts = c },
		})
		require.NoError(t, err)
		require.Zero(t, triedOf(counts, "swap"), "seed %d", seed)
	}
}

// The seats gather chose are given back after the profile's stall
// at the latest.
func TestTheThawFollowsTheProfilesStall(t *testing.T) {
	t.Parallel()

	s := &searcher{optionsOf: [][]int{{1, 2}, {3, 4}}, frozen: [][]int{{1}, {3, 4}}}
	s.prof = DefaultProfile()
	s.prof.Stall = 7
	s.freeze()
	require.Equal(t, 7, s.thawAfter)
}

// profileSchedules returns the interviews found for a few seeds with pr.
func profileSchedules(t *testing.T, pr Profile) [][]Interview {
	t.Helper()

	var all [][]Interview

	for seed := range uint64(4) {
		p, o := randomChoosers(rand.New(rand.NewPCG(seed, 37)))
		s, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Profile: &pr})
		require.NoError(t, err)

		all = append(all, s.Interviews)
	}

	return all
}

// The profile's noise and ruin reach the rebuilds and the ruins:
// changing them changes the search.
func TestTheNoiseAndTheRuinReachTheSearch(t *testing.T) {
	t.Parallel()

	base := profileSchedules(t, DefaultProfile())

	for _, c := range []struct {
		name string
		set  func(*Profile)
	}{
		{"noise", func(pr *Profile) { pr.Noise = 1 }},
		{"ruin", func(pr *Profile) { pr.Ruin = 1 }},
	} {
		pr := DefaultProfile()
		c.set(&pr)

		other := profileSchedules(t, pr)
		require.NotEqual(t, base, other, c.name)
	}
}
