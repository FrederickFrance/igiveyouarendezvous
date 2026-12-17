package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// feasible tells whether the network holds got[h] units of each holder h:
// no more than they ask for or can hold, served within the capacities of
// the servers and of the rooms.
func (n *shareNet) feasible(got []int) bool {
	holders := len(n.hold)
	f := newFlowNet(3 + holders + len(n.units) + len(n.serve))
	want := 0

	for h := range holders {
		if got[h] > n.asked[h] || got[h] > n.hold[h] {
			return false
		}

		f.arc(0, 2+h, got[h])
		want += got[h]
	}

	end := 1
	if n.rooms > 0 {
		end = 2 + holders + len(n.units) + len(n.serve)
		f.arc(end, 1, n.rooms)
	}

	for u, servers := range n.units {
		f.arc(2+n.holder[u], 2+holders+u, 1)

		for _, r := range servers {
			f.arc(2+holders+u, 2+holders+len(n.units)+r, 1)
		}
	}

	for r, c := range n.serve {
		f.arc(2+holders+len(n.units)+r, end, c)
	}

	flow := 0
	for f.augment(0, 1) {
		flow++
	}

	return flow == want
}

// sortedShares returns the shares of got, as fractions held/asked, the
// least first, without the holders who ask for nothing.
func (n *shareNet) sortedShares(got []int) []share {
	var out []share

	for h, k := range got {
		if n.asked[h] > 0 {
			out = append(out, shareOf(k, n.asked[h]))
		}
	}

	slices.SortFunc(out, share.compare)

	return out
}

// randomShareNet is a small network: a few holders asking for one to four
// units each, held by one of one to three of a few servers of small
// capacities, and, half the time, by rooms of a small capacity in all.
func randomShareNet(rnd *rand.Rand) *shareNet {
	holders, servers := 1+rnd.IntN(4), 1+rnd.IntN(3)
	n := &shareNet{hold: make([]int, holders), serve: make([]int, servers), asked: make([]int, holders)}

	for h := range holders {
		n.asked[h] = 1 + rnd.IntN(4)
		n.hold[h] = 1 + rnd.IntN(n.asked[h]+1)

		for range n.asked[h] {
			var on []int

			for r := range servers {
				if rnd.IntN(2) == 0 {
					on = append(on, r)
				}
			}

			n.units = append(n.units, on)
			n.holder = append(n.holder, h)
		}
	}

	for r := range servers {
		n.serve[r] = rnd.IntN(4)
	}

	if rnd.IntN(2) == 0 { // the rooms, half the time
		n.rooms = 1 + rnd.IntN(5)
	}

	return n
}

// The evenest sharing the greedy finds is the evenest there is: of every
// way the network can hold units, none has shares, the least first, that
// are lexicographically greater. Shares of holders who ask for different
// numbers of units are compared as fractions.
func TestTheGreedySharingIsTheEvenest(t *testing.T) {
	t.Parallel()

	for seed := range uint64(3000) {
		n := randomShareNet(rand.New(rand.NewPCG(seed, 103)))
		got := n.fairest()
		require.True(t, n.feasible(got), "seed %d: the greedy holds what the network cannot", seed)

		best := n.sortedShares(got)
		k := make([]int, len(n.hold))

		var walk func(h int)

		walk = func(h int) {
			if h == len(k) {
				if n.feasible(k) {
					other := n.sortedShares(k)
					require.GreaterOrEqual(t, compareShares(best, other), 0,
						"seed %d: %v (%s) beats the greedy %v (%s)", seed, k, fmt.Sprint(other), got, fmt.Sprint(best))
				}

				return
			}

			for v := range min(n.asked[h], n.hold[h]) + 1 {
				k[h] = v
				walk(h + 1)
			}
		}

		walk(0)
	}
}

// compareShares compares two sorted vectors of shares lexicographically.
func compareShares(a, b []share) int {
	for i := range min(len(a), len(b)) {
		if c := a[i].compare(b[i]); c != 0 {
			return c
		}
	}

	return len(a) - len(b)
}
