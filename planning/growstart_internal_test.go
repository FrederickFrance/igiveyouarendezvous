package planning

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// crowd is a problem of n candidates who each meet two or three of eight
// recruiters for half an hour, over two days: more than a day holds.
func crowd(rnd *rand.Rand, n int) (*Problem, Options) {
	p := &Problem{}

	for h := range 8 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h))})
	}

	for c := range n {
		p.Candidates = append(p.Candidates, Candidate{Name: "c" + string(rune('a'+c/26)) + string(rune('a'+c%26))})

		for _, h := range rnd.Perm(8)[:2+rnd.IntN(2)] {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	return p, Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}},
		Days:     2,
		Duration: 30 * time.Minute,
		MaxGap:   Gap{Duration: NoLimit},
		// The earliest interviews have no bound: a search is never over
		// before its moves are.
		Objectives: append(DefaultObjectives(), MinEndTimes),
	}
}

// Crowd is crowd, for the tests outside the package.
func Crowd(rnd *rand.Rand, n int) (*Problem, Options) { return crowd(rnd, n) }

// grown is a searcher of the problem after the first half of its growing
// start, with the schedule of that half as its best.
func grown(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	s := growingSearcher(t, p, o, seed)
	s.construct()
	s.current = s.snapshot()
	s.best = s.current
	require.True(t, s.growing())

	return s
}

// growing makes a searcher of the problem that is to make the growing
// start, as search does for a profile that asks for it.
func growingSearcher(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, seed)
	s.prof = DefaultProfile()
	s.retime, s.exact, s.kempe = s.prof.Retime, s.prof.Exact, s.prof.Kempe
	s.cutAt(s.prof.CutFrom)
	s.apply(prepare(in, nil))
	s.grow = true

	return s
}

// The growing start places the first half of the candidates, in the order
// of the greedy, and holds the others out: no move places one of them,
// however many are made. Then half of those held out come in, and all of
// them once fewer than a tenth are held out: 20 of 40, then 30, 35, 38 and
// 40. Everybody is then placed as the greedy would place them, or left out
// as it would leave them, and nothing is held any more.
func TestTheGrowingStartHoldsTheOthersOutStageAfterStage(t *testing.T) {
	t.Parallel()

	for seed := range uint64(6) {
		p, o := crowd(rand.New(rand.NewPCG(seed, 65)), 40)

		usual := growingSearcher(t, p, o, seed)
		usual.grow = false
		order := usual.construct()
		require.Len(t, order, 40)

		s := growingSearcher(t, p, o, seed)
		first := s.construct()
		require.Equal(t, order[:20], first, "seed %d: the first half, in the order of the greedy", seed)
		require.Equal(t, order[20:], s.heldOut, "seed %d", seed)
		require.True(t, s.growing())

		s.current = s.snapshot()
		s.best = s.current
		s.history = make([][]int, s.prof.History)

		for i := range s.history {
			s.history[i] = s.current.score
		}

		it := 0

		for _, inPlay := range []int{20, 30, 35, 38} {
			require.Equal(t, inPlay, s.inPlay, "seed %d", seed)
			require.Len(t, s.heldOut, 40-inPlay, "seed %d", seed)

			placed := 0

			for _, c := range order[:inPlay] {
				if len(s.plans[c]) > 0 {
					placed++
				}
			}

			require.Positive(t, placed, "seed %d", seed)

			for range 400 {
				it++
				s.log = s.log[:0]
				s.move()
			}

			for _, c := range s.heldOut {
				require.Empty(t, s.plans[c], "seed %d: %s is held out, and placed by a move", seed, p.Candidates[c].Name)
				require.Zero(t, s.possible[c], "seed %d", seed)
			}

			requireRules(t, s, "seed %d, %d in play", seed, inPlay)

			s.nextStage(it, false)

			// The search goes on from the schedule of those now in play.
			require.Equal(t, s.score(), s.current.score, "seed %d", seed)
			require.Equal(t, s.current.score, s.best.score, "seed %d: the best was of fewer candidates", seed)

			for _, past := range s.history {
				require.Equal(t, s.current.score, past, "seed %d: the history starts again", seed)
			}
		}

		require.False(t, s.growing(), "seed %d", seed)
		require.Equal(t, 40, s.inPlay)
		require.Equal(t, usual.possible, s.possible, "seed %d: what a candidate may hold is what it was", seed)
		requireRules(t, s, "seed %d, everybody in play", seed)
	}
}

// The stages take the first quarter of the budget of the search, shared
// equally: of its moves, 4000 for four stages making 250 each; of its time
// when it has a time limit and no number of moves; and a hundred moves for
// each candidate in play when it has neither.
func TestTheStagesOfTheGrowingStartTakeAQuarterOfTheBudget(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(1, 65)), 40)

	s := grown(t, p, o, 1)
	s.planStages(t.Context(), SearchOptions{Iterations: 4000})
	require.Equal(t, 250, s.stageMoves)
	require.Equal(t, 250, s.stageEnd)
	require.False(t, s.stageOver(250, false))
	require.True(t, s.stageOver(251, false))

	s.nextStage(251, false)
	require.Equal(t, 501, s.stageEnd)

	s = grown(t, p, o, 1)
	s.planStages(t.Context(), SearchOptions{})
	require.Zero(t, s.stageMoves)
	require.Equal(t, 100*20, s.stageEnd)
	s.nextStage(2000, false)
	require.Equal(t, 2000+100*30, s.stageEnd)

	ctx, cancel := context.WithTimeout(t.Context(), 16*time.Second)
	defer cancel()

	s = grown(t, p, o, 1)
	s.planStages(ctx, SearchOptions{})
	require.InDelta(t, float64(time.Second), float64(s.stageTime), float64(100*time.Millisecond))
	require.False(t, s.stageOver(1_000_000, false), "by the time, not by the moves")

	s.stageUntil = time.Now().Add(-time.Millisecond)
	require.True(t, s.stageOver(1, false))

	// With a number of moves and a time limit, the moves count.
	s = grown(t, p, o, 1)
	s.planStages(ctx, SearchOptions{Iterations: 4000})
	require.Zero(t, s.stageTime)
	require.Equal(t, 250, s.stageMoves)

	// Fewer moves than stages to share them between: a move each.
	s = grown(t, p, o, 1)
	s.planStages(t.Context(), SearchOptions{Iterations: 3})
	require.Equal(t, 1, s.stageMoves)

	// No progress for the time of the patience ends the stage, whatever is
	// left of it; and so does a schedule at every bound (see
	// TestTheGrowingStartProvesNothingBeforeEverybodyIsInPlay).
	require.False(t, s.stageOver(1, false))
	require.True(t, s.stageOver(1, true))
}

// The stages, for twenty candidates, the fewest it is made for, for
// twenty-one and for thirty-nine: the first half, rounded up, then half of
// those held out, rounded up too, and all of them once fewer than a tenth
// of the candidates are held out. planStages counts them as nextStage
// makes them.
func TestTheStagesOfTheGrowingStartByTheNumberOfCandidates(t *testing.T) {
	t.Parallel()

	for n, want := range map[int][]int{
		20: {10, 15, 18, 19, 20},
		21: {11, 16, 19, 21},
		39: {20, 30, 35, 37, 39},
	} {
		p, o := crowd(rand.New(rand.NewPCG(4, 65)), n)

		s := grown(t, p, o, 4)
		s.planStages(t.Context(), SearchOptions{Iterations: 4 * 1000 * (len(want) - 1)})
		require.Equal(t, 1000, s.stageMoves, "%d candidates: %d stages", n, len(want)-1)

		got := []int{s.inPlay}
		for s.growing() {
			s.nextStage(0, false)
			got = append(got, s.inPlay)
		}

		require.Equal(t, want, got, "%d candidates", n)
	}
}

// With fewer than twenty candidates, the growing start is the greedy, and
// nothing is held out; and the long start, when it is asked too, is made
// as it is alone: the setting does nothing there.
func TestTheGrowingStartIsTheGreedyOfAFewCandidates(t *testing.T) {
	t.Parallel()

	p, o := crowd(rand.New(rand.NewPCG(2, 65)), 19)

	usual := growingSearcher(t, p, o, 2)
	usual.grow = false
	order := usual.construct()

	s := growingSearcher(t, p, o, 2)
	require.Equal(t, order, s.construct())
	require.False(t, s.growing())
	require.Equal(t, usual.plans, s.plans)

	p.Recruiters[0].Duration = time.Hour

	long := starting(t, p, o, 2)
	require.NotNil(t, long.long)
	long.construct()

	both := starting(t, p, o, 2)
	both.grow = true
	both.construct()
	require.False(t, both.growing())
	require.Equal(t, long.plans, both.plans)

	usual = starting(t, p, o, 2)
	usual.long = nil
	usual.construct()
	require.NotEqual(t, usual.plans, long.plans, "the long start is another start here")
}

// Whatever ends the search, everybody is in play before it returns, and
// nothing is told before: a run of the searcher tells no schedule while it
// holds a candidate out, and holds nobody out at the end, with a handful
// of moves, with enough for all the stages, and with a context that is
// done at once.
func TestTheGrowingStartTellsNothingBeforeEverybodyIsInPlay(t *testing.T) {
	t.Parallel()

	for seed := range uint64(5) {
		p, o := crowd(rand.New(rand.NewPCG(seed, 65)), 40)

		done, cancel := context.WithCancel(t.Context())
		cancel()

		for name, run := range map[string]struct {
			ctx   context.Context //nolint:containedctx // a table of contexts
			moves int
		}{
			"three moves":       {t.Context(), 3},
			"a part of a stage": {t.Context(), 100},
			"every stage":       {t.Context(), 2000},
			"done at once":      {done, 0},
		} {
			s := growingSearcher(t, p, o, seed)
			told := 0

			s.run(run.ctx, SearchOptions{Iterations: run.moves}, func(s *searcher, _ int) {
				told++

				require.False(t, s.growing(), "seed %d, %s: told while candidates are held out", seed, name)
			})

			require.False(t, s.growing(), "seed %d, %s", seed, name)
			require.Positive(t, told, "seed %d, %s", seed, name)
			requireRules(t, s, "seed %d, %s", seed, name)

			planned := 0

			for c := range p.Candidates {
				if len(s.best.plans[c]) > 0 {
					planned++
				}
			}

			require.Greater(t, planned, 20, "seed %d, %s: more than the first half is planned", seed, name)
		}
	}
}

// A schedule of some of the candidates is never proven the best there is:
// the bounds are those of the problem. Forty candidates who each meet a
// recruiter of their own: the first half, each at nine, has no recruiter
// wait for anybody, which is the bound of that objective. The search
// would stop there, before its first move, and return what the greedy
// makes of the rest; it lets the others in, and stops once everybody is in
// play, the schedule being then proven for good.
func TestTheGrowingStartProvesNothingBeforeEverybodyIsInPlay(t *testing.T) {
	t.Parallel()

	p := &Problem{}

	for c := range 40 {
		name := string(rune('A'+c/26)) + string(rune('a'+c%26))

		p.Recruiters = append(p.Recruiters, Recruiter{Name: "r" + name})
		p.Candidates = append(p.Candidates, Candidate{Name: "c" + name})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: c})
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}},
		Duration:   30 * time.Minute,
		Objectives: []Objective{MinRecruiterIdleMax},
	}

	s := growingSearcher(t, p, o, 3)
	s.construct()
	s.current = s.snapshot()
	s.best = s.current

	require.True(t, s.growing())

	proven := s.proven(s.best.score)
	require.True(t, proven[len(proven)-1], "the first half alone is at the bound")
	require.False(t, s.provenBest(), "and is not proven while candidates are held out")

	// A schedule at every bound leaves nothing to search for with those in
	// play: the stages follow one another at once, and the search stops at
	// the proof with everybody in play, not at the first move with half of
	// them, nor after a quarter of its budget.
	s = growingSearcher(t, p, o, 3)
	s.run(t.Context(), SearchOptions{Iterations: 400}, func(*searcher, int) {})
	require.False(t, s.growing())
	require.True(t, s.provenBest())
	require.Positive(t, s.moves, "not at the first move")
	require.Less(t, s.moves, 10, "nor after the stages")

	planned := 0

	for c := range p.Candidates {
		planned += len(s.best.plans[c])
	}

	require.Greater(t, planned, 30, "everybody came in, though the objective asks for nobody")
}

// The stages by the time of a search with a time limit: they are gone
// through in its first quarter, and everybody is in play well before the
// end, where a stage that never ended left it to the last moment. And a
// search that makes no progress for the time of its patience lets the
// others in instead of stopping with half of the candidates in play, and
// is given its patience again: the patience ended it in the first stage,
// on the schedule the greedy made of the others.
//
// The test reads the clock, and counts no move: how many moves a machine
// makes in a second is not what it is about. It once asked for more than
// ten moves after everybody had come in, and failed under the race
// detector on a busy machine, which made six.
func TestTheStagesAreGoneThroughByTheTimeAndByThePatience(t *testing.T) {
	t.Parallel()

	const (
		limit    = 1200 * time.Millisecond
		patience = 60 * time.Millisecond
	)

	p, o := crowd(rand.New(rand.NewPCG(5, 65)), 40)

	for name, so := range map[string]SearchOptions{
		"a time limit":             {},
		"a time limit, a patience": {Patience: patience},
	} {
		ctx, cancel := context.WithTimeout(t.Context(), limit)

		s := growingSearcher(t, p, o, 5)

		var all time.Time // when everybody was in play

		start := time.Now()

		s.run(ctx, so, func(*searcher, int) {
			if all.IsZero() {
				all = time.Now()
			}
		})

		end := time.Now()

		cancel()

		require.False(t, s.growing(), name)
		require.False(t, all.IsZero(), name)

		if so.Patience == 0 {
			require.Less(t, all.Sub(start), limit*6/10, "%s: the stages take the first quarter of the time", name)
		} else {
			require.GreaterOrEqual(t, end.Sub(all), patience, "%s: the patience starts again when everybody is in play", name)
		}
	}
}
