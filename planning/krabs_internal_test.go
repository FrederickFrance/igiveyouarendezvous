package planning

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// slowGaps is countGaps, slot by slot: the runs of free slots between the
// first and the last busy one, [from, to) counted as busy.
func slowGaps(busy bitset, first, last, from, to int) int {
	taken := func(t int) bool { return !busy.free(t, t+1) || t >= from && t < to }
	gaps, idle := 0, false

	seen := false

	for t := first; t <= last; t++ {
		if !taken(t) {
			idle = seen

			continue
		}

		if idle {
			gaps++
		}

		seen, idle = true, false
	}

	return gaps
}

// The waits of a day are counted a word of 64 slots at a time, on days that
// start and end anywhere in a word, or spread over several.
func TestTheGapsAreCountedByWordsAsSlotBySlot(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(84, 1))

	for range 5000 {
		busy := newBitset(200)
		first := rnd.IntN(200)
		last := first + rnd.IntN(200-first)
		share := rnd.Float64()

		for u := first; u <= last; u++ {
			if u == first || u == last || rnd.Float64() < share {
				busy[u>>6] |= 1 << (u & 63)
			}
		}

		from := first + rnd.IntN(last-first+1)
		to := from + rnd.IntN(last-from+2)

		require.Equal(t, slowGaps(busy, first, last, from, to), countGaps(busy, first, last, from, to),
			"%x from %d to %d, with [%d, %d)", []uint64(busy), first, last, from, to)
	}
}

// The interviews an exchange may move are listed once for all the times
// tried: the exchange kept is the one found by listing them at each time.
func TestAnExchangeListsItsInterviewsOnce(t *testing.T) {
	t.Parallel()

	each := func(s *searcher, c int, pl placed) bool {
		day, best, ties := s.in.day[pl.start], -1, 0

		var top []int

		for b := day * s.perDay; b < (day+1)*s.perDay; b++ {
			if !s.kempeAt(c, pl, b) {
				continue
			}

			score := s.score()
			s.undo()

			switch k := compare(score, top); {
			case best < 0 || k < 0:
				best, ties, top = b, 1, score
			case k == 0:
				ties++
				if s.rnd.IntN(ties) == 0 {
					best = b
				}
			}
		}

		return best >= 0 && s.kempeAt(c, pl, best)
	}

	moved := 0

	for seed := range uint64(30) {
		a, b := pairSearcher(t, DefaultProfile(), nil), pairSearcher(t, DefaultProfile(), nil)
		a.construct()
		b.construct()
		a.rnd, b.rnd = rand.New(rand.NewPCG(seed, 84)), rand.New(rand.NewPCG(seed, 84))

		for range 30 {
			c := a.rnd.IntN(len(a.plans))
			require.Equal(t, c, b.rnd.IntN(len(b.plans)))

			if len(a.plans[c]) == 0 {
				continue
			}

			a.log, b.log = a.log[:0], b.log[:0]
			done := a.kempeBest(c, a.plans[c][0])
			require.Equal(t, each(b, c, b.plans[c][0]), done)
			require.Equal(t, b.plans, a.plans)
			require.Equal(t, b.score(), a.score())

			if done {
				moved++
			}
		}
	}

	require.Greater(t, moved, 300)
}

// The candidates a ruin takes out are the caller's: the next ruin, which
// lists the served ones in the same buffer, leaves them alone.
func TestTheVictimsOfARuinAreKept(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.construct()

	taken := 0

	for range 200 {
		s.log = s.log[:0]
		victims := s.ruin()
		taken += len(victims)
		kept := slices.Clone(victims)
		s.undo()

		s.ruin()
		s.undo()
		require.Equal(t, kept, victims)
	}

	require.Greater(t, taken, 200)
}

// The search keeps the score of the schedule it holds, and not the schedule:
// whatever the last move was, kept, undone, a shake or a return, the score
// is that of the plans.
func TestTheScoreHeldIsThatOfThePlans(t *testing.T) {
	t.Parallel()

	shaken := 0

	for moves := 1; moves <= 120; moves++ {
		s := crowdSearcher(t)
		s.prof.Stall, s.prof.Shake = 5, 3
		s.run(t.Context(), SearchOptions{Iterations: moves}, func(*searcher, int) {})
		require.Equal(t, s.score(), s.current, "after %d moves", moves)

		if compare(s.current, s.best.score) != 0 {
			shaken++
		}
	}

	require.Positive(t, shaken)
}
