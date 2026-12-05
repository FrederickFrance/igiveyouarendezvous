package planning

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// twoWaiting returns a searcher on a morning of half hours where X meets c1
// and c2, and Y meets c3, c4 and c5, everybody once, and every recruiter
// must wait as often as every other (with a spread, when spread is set).
func twoWaiting(t *testing.T, spread bool, objectives ...Objective) *searcher {
	t.Helper()

	p := &Problem{Recruiters: []Recruiter{{Name: "X"}, {Name: "Y"}}}

	for c, h := range []int{0, 0, 1, 1, 1} {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('1' + c))})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   30 * time.Minute,
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: objectives,
	}

	if spread {
		zero := 0
		o.BreakSpread = &zero
	}

	require.NoError(t, p.Validate(o))

	return gatherer(t, p, o, 1)
}

// planAt returns the plan of candidate c at slot u, of their one option.
func planAt(s *searcher, c, u int) []placed {
	return []placed{{option: s.optionsOf[c][0], start: u}}
}

// TestAMendTakesBackTheLastInsertionsFirst has c3, c4 and c5 put back with Y
// at nine, ten and eleven, while X meets c1 and c2 one after the other: Y
// waits twice and X never. Taking c5 back leaves Y waiting once, which is
// still not fair; taking c4 back too leaves Y with one interview, which is
// nothing to compare, and there it stops: c3 stays, and so do c1 and c2,
// who were not put back by this move.
func TestAMendTakesBackTheLastInsertionsFirst(t *testing.T) {
	t.Parallel()

	s := twoWaiting(t, true)
	s.set(0, planAt(s, 0, 0))
	s.set(1, planAt(s, 1, 1))

	s.log = s.log[:0]
	for _, c := range []int{2, 3, 4} {
		s.set(c, planAt(s, c, 2*(c-2)))
		s.inserted = append(s.inserted, c)
	}

	require.False(t, s.fair())

	s.mend()

	require.True(t, s.fair())
	require.True(t, s.mended)
	require.Equal(t, [][]placed{planAt(s, 0, 0), planAt(s, 1, 1), planAt(s, 2, 0), nil, nil}, s.plans)
}

// TestAMendLeavesAFairMoveAlone puts c3 and c4 back one after the other with
// Y, who then never waits, as X: nothing is taken back.
func TestAMendLeavesAFairMoveAlone(t *testing.T) {
	t.Parallel()

	s := twoWaiting(t, true)
	s.set(0, planAt(s, 0, 0))
	s.set(1, planAt(s, 1, 1))

	for _, c := range []int{2, 3} {
		s.set(c, planAt(s, c, c-2))
		s.inserted = append(s.inserted, c)
	}

	s.mend()

	require.False(t, s.mended)
	require.Equal(t, [][]placed{planAt(s, 0, 0), planAt(s, 1, 1), planAt(s, 2, 0), planAt(s, 3, 1), nil}, s.plans)
}

// TestAMendCannotUndoWhatTheRuinBroke has X wait once, after a ruin, while Y
// meets c3, c4 and c5 one after the other: the rule is broken whatever this
// move puts back, so taking back c5, the one insertion, mends nothing, and
// the move is not marked as mended (its caller takes it back whole).
func TestAMendCannotUndoWhatTheRuinBroke(t *testing.T) {
	t.Parallel()

	s := twoWaiting(t, true)
	s.set(0, planAt(s, 0, 0))
	s.set(1, planAt(s, 1, 2))
	s.set(2, planAt(s, 2, 0))
	s.set(3, planAt(s, 3, 1))

	s.set(4, planAt(s, 4, 2))
	s.inserted = append(s.inserted, 4)

	s.mend()

	require.False(t, s.fair())
	require.False(t, s.mended)
	require.Nil(t, s.plans[4])
}

// TestRecreateKnowsWhatItPutBack rebuilds c3, c4 and c5 in one pass (the
// meetings first) and in two (the complete candidates first): either way,
// what mend may take back is what this rebuild put back, in its order, and
// nothing of the rebuild before.
func TestRecreateKnowsWhatItPutBack(t *testing.T) {
	t.Parallel()

	for _, objectives := range [][]Objective{{MaxMeetings}, {MaxCompleteCandidates, MaxMeetings}} {
		s := twoWaiting(t, false, objectives...)

		s.recreate([]int{0}, false)
		require.Equal(t, []int{0}, s.inserted, "%v", objectives)

		s.recreate([]int{4, 2, 3}, false)
		require.Equal(t, []int{4, 2, 3}, s.inserted, "%v", objectives)

		for _, c := range []int{2, 3, 4} {
			require.NotEmpty(t, s.plans[c], "%v", objectives)
		}
	}
}

// TestAMendedMoveIsKeptOnlyWhenNoWorse weighs a move against the current
// schedule and the one of the history: worse than the first and better
// than the second, it is kept unless it was mended; better or as good as
// the current schedule, it is kept either way, even when the history holds
// a better schedule still.
func TestAMendedMoveIsKeptOnlyWhenNoWorse(t *testing.T) {
	t.Parallel()

	s := twoWaiting(t, true, MaxMeetings)
	s.history = make([][]int, lahcHistory)
	s.current.score = []int{-3}
	s.history[7] = []int{-1}

	for _, mended := range []bool{false, true} {
		s.mended = mended

		require.Equal(t, !mended, s.accepts([]int{-2}, 7), "worse than the current schedule, mended %v", mended)
		require.True(t, s.accepts([]int{-4}, 7), "better, mended %v", mended)
		require.True(t, s.accepts([]int{-3}, 7), "as good, mended %v", mended)
		require.False(t, s.accepts([]int{0}, 7), "worse than both, mended %v", mended)

		s.history[8] = []int{-5}
		require.True(t, s.accepts([]int{-3}, 8), "as good as the current schedule, worse than the history, mended %v", mended)
		require.False(t, s.accepts([]int{-2}, 8), "worse than both, mended %v", mended)
	}
}

// TestAMoveForgetsTheMendOfTheLastOne: whatever the move before did, a move
// that mends nothing is not taken for a mended one.
func TestAMoveForgetsTheMendOfTheLastOne(t *testing.T) {
	t.Parallel()

	s := twoWaiting(t, false)
	s.greedy()

	for range 50 {
		s.mended = true
		s.log = s.log[:0]
		s.move()
		require.False(t, s.mended)
	}
}

// TestTheMovesMendAndHoldTheRules walks the moves of the search on random
// forums with the same waiting asked for everybody: some moves are mended,
// every schedule along the way holds, and a mended move is never left
// breaking the rule.
func TestTheMovesMendAndHoldTheRules(t *testing.T) {
	t.Parallel()

	mended := 0

	for seed := range deepSeeds(t, 12) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x6c62272e07bb0142)))
		spread := rand.New(rand.NewPCG(seed, 1)).IntN(2)
		o.BreakSpread = &spread

		in, err := newInstance(p, o)
		require.NoError(t, err)

		prep, err := prepare(in, nil)
		require.NoError(t, err)

		s, err := newSearcher(in, seed)
		require.NoError(t, err)

		s.apply(prep)
		s.greedy()

		for move := 1; move <= 300; move++ {
			s.log = s.log[:0]
			s.move()

			if s.mended {
				mended++

				require.True(t, s.fair(), "seed %d, move %d: a mended move holds the rule", seed, move)
			}

			requireValid(t, s, o, seed, move)
		}
	}

	require.Positive(t, mended, "mended moves")
}
