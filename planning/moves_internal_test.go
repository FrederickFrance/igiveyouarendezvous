package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// On fairs with scores and a maximum of meetings, and on the same without
// scores, without a maximum, or with the exact and Kempe moves turned on or
// off, a move drawn apart is tried only when it suits the problem, and the
// moves that suit are the ones each case calls for.
func TestTheRegistryDrawsOnlyTheMovesThatSuit(t *testing.T) {
	t.Parallel()

	drawn := [moveIDs]int{}

	for seed := range uint64(40) {
		rnd := rand.New(rand.NewPCG(seed, 23))
		p, o := randomChoosers(rnd)

		switch seed % 4 {
		case 1: // no scores
			for i := range p.Requests {
				p.Requests[i].Score = 0
			}

			o.Objectives = []Objective{MaxCompleteCandidates, MaxMeetings}
		case 2: // no maximum
			for h := range p.Recruiters {
				p.Recruiters[h].MaxMeetings = 0
			}
		}

		o, err := p.withDefaults(o)
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		s := newSearcher(in, seed)
		s.exact = float64(seed%3) * 0.05
		s.kempe = float64(seed%2) * DefaultKempe
		s.prof.Compound = float64(seed/2%2) * 0.2 // off in the default profile: a setting
		s.prof.Block = float64(seed/4%2) * 0.2

		// What each case calls for, in the order of the registry.
		suited := s.suited()
		require.Equal(t, s.kempe > 0, slices.Contains(suited, "kempe"), "seed %d", seed)
		require.Equal(t, s.exact > 0, slices.Contains(suited, "exact"), "seed %d", seed)
		require.Contains(t, suited, "swap", "seed %d: scores or a maximum", seed)
		require.Equal(t, seed%4 != 1, slices.Contains(suited, "reassign"), "seed %d: scores", seed)
		require.Equal(t, seed%4 == 0 || seed%4 == 3, slices.Contains(suited, "chain"), "seed %d: scores and a maximum", seed)
		require.NotContains(t, suited, "recompose", "seed %d: no teams", seed)
		require.Equal(t, s.prof.Compound > 0, slices.Contains(suited, "compound"), "seed %d: choices, and the setting", seed)
		require.Equal(t, s.prof.Block > 0, slices.Contains(suited, "block"), "seed %d: the setting", seed)

		s.greedy()

		for range 300 {
			s.log = s.log[:0]
			s.move()
		}

		for id := range apartMoves {
			if !registry[id].suits(s) {
				require.Zero(t, s.tried[id], "seed %d: %s does not suit", seed, registry[id].name)
			}

			require.GreaterOrEqual(t, s.tried[id], s.made[id], "seed %d: %s", seed, registry[id].name)
			drawn[id] += s.tried[id]
		}
	}

	for id := range apartMoves {
		if id != recomposeMove { // no teams on these fairs
			require.Positive(t, drawn[id], "%s is drawn where it suits", registry[id].name)
		}
	}
}

// A move a rule over several candidates takes back is made, but nothing
// the search could keep: it leaves no move to count as kept. The move a
// move leaves to count holds the rules. Here the recruiters' breaks must stay within
// one of each other's, which many moves break.
func TestAMoveTakenBackIsNotKept(t *testing.T) {
	t.Parallel()

	taken, back := 0, [moveIDs]int{}

	for seed := range uint64(20) {
		p, o := randomChoosers(rand.New(rand.NewPCG(seed, 29)))
		o.Day = []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}
		spread := 1
		o.BreakSpread = &spread

		o, err := p.withDefaults(o)
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		s := newSearcher(in, seed)
		s.greedy()

		for range 300 {
			s.log = s.log[:0]
			before := s.made
			s.move()

			if s.moved == noMove {
				for id := range moveIDs {
					back[id] += s.made[id] - before[id]
				}

				continue
			}

			require.Equal(t, 1, s.made[s.moved]-before[s.moved], "seed %d: the move made is counted", seed)

			require.True(t, s.fair(), "seed %d: %s against the rule", seed, registry[s.moved].name)
		}

		for id := range moveIDs {
			taken += s.made[id]
		}
	}

	require.Positive(t, taken)
	for _, id := range []moveID{reassignMove, retimeMove, ruinMove} {
		require.Positive(t, back[id], "%s taken back", registry[id].name)
	}
}

// On forums and on candidates with many interviews, cut on two, every kind
// of move the yields choose between is tried and made, and no kind is made
// more often than it is tried.
func TestEveryMoveMadeIsTried(t *testing.T) {
	t.Parallel()

	var tried, made [moveIDs]int

	for seed := range uint64(3) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 31)))
		deep := hero(t, seed)
		deep.cutAt(2)

		for _, s := range []*searcher{gatherer(t, p, o, seed), deep} {
			s.greedy()

			for range 400 {
				s.log = s.log[:0]
				s.move()
			}

			for id := range moveIDs {
				require.GreaterOrEqual(t, s.tried[id], s.made[id], "seed %d: %s", seed, registry[id].name)
				tried[id] += s.tried[id]
				made[id] += s.made[id]
			}
		}
	}

	for _, id := range []moveID{retimeMove, waveMove, cutMove, ruinMove} {
		require.Positive(t, made[id], "%s made", registry[id].name)
	}
}

// suited returns the names of the moves of the registry that suit the
// problem, in their order.
func (s *searcher) suited() []string {
	var names []string

	for id := range moveIDs {
		if registry[id].suits(s) {
			names = append(names, registry[id].name)
		}
	}

	return names
}
