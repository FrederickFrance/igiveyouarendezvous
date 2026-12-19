package planning

import (
	"math/rand/v2"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The gap window of a slot, looked up, is the one sort.Search finds over
// the starts of the slots, for every slot, length and gap, nights and
// breaks included, on problems over several days.
func TestTheGapSlotsAsSearched(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 20) {
		rnd := rand.New(rand.NewPCG(seed, 61))
		p, o := randomForum(rnd)
		o.Days = 1 + rnd.IntN(3)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		s := newSearcher(in, seed)
		minute, step := in.minute, int(in.g.step/time.Minute)

		for range 300 {
			at, length, gap := rnd.IntN(len(minute)), 1+rnd.IntN(3), rnd.IntN(3*24*60)
			length = min(length, len(minute)-at)
			start, end := minute[at], s.endMinutes(at, length)

			from := sort.Search(at, func(u int) bool { return minute[u]+step > start-gap })
			to := at + length + sort.Search(len(minute)-at-length, func(i int) bool { return minute[at+length+i] >= end+gap })

			gotFrom, gotTo := s.gapSlots(at, length, gap)
			require.Equal(t, [2]int{from, to}, [2]int{gotFrom, gotTo}, "seed %d, slot %d, length %d, gap %d", seed, at, length, gap)
		}
	}
}

// next visits the slots of a set in a window as a scan slot by slot does,
// across the words of the set.
func TestTheNextSlotOfASet(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(1, 62))

	for range 500 {
		n := 1 + rnd.IntN(300)
		b := newBitset(n)

		for range rnd.IntN(n + 1) {
			u := rnd.IntN(n)
			b.set(u, u+1, true)
		}

		from := rnd.IntN(n + 1)
		to := from + rnd.IntN(n-from+1)

		var want, got []int

		for u := from; u < to; u++ {
			if b.has(u) {
				want = append(want, u)
			}
		}

		for u := b.next(from, to); u >= 0 && len(got) <= n; u = b.next(u+1, to) { // bounded, should next go round
			got = append(got, u)
		}

		require.Equal(t, want, got, "%d slots, [%d, %d)", n, from, to)
	}
}

// trialWith gives the plan withPlaced gives, in a buffer used again and
// again, and leaves the plan it starts from as it was.
func TestATrialIsThePlanWithIt(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(1, 63))
	s := &searcher{}

	for range 500 {
		var plan []placed
		for _, u := range rnd.Perm(40)[:rnd.IntN(6)] {
			plan = append(plan, placed{option: rnd.IntN(9), start: u})
		}

		slices.SortFunc(plan, func(a, b placed) int { return a.start - b.start })
		before := slices.Clone(plan)

		pl := placed{option: rnd.IntN(9), start: 40 + rnd.IntN(40)}
		if len(plan) > 0 && rnd.IntN(2) == 0 {
			pl.start = plan[rnd.IntN(len(plan))].start + 1 + rnd.IntN(3)*40 // between two, or after them all
		}

		if slices.ContainsFunc(plan, func(o placed) bool { return o.start == pl.start }) {
			continue // two at once: any order, which fit refuses all the same
		}

		require.Equal(t, withPlaced(plan, pl), s.trialWith(plan, pl))
		require.Equal(t, before, plan)
	}
}
