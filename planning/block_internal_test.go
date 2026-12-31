package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// wedged is a day where nothing waits and nothing can move alone. Ann
// meets the first recruiter then the second one, half an hour each, and
// Ben meets the two together, between: the three interviews touch, for
// the recruiters. They start at that hour, of a day that starts at eight.
func wedged(t *testing.T, hour time.Duration, change func(*Problem, *Options)) (*searcher, *Problem, Options) {
	t.Helper()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "First"}, {Name: "Second"}},
		Candidates: []Candidate{{Name: "Ann"}, {Name: "Ben", Together: true}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1},
			{Candidate: 1, Recruiter: 0}, {Candidate: 1, Recruiter: 1},
		},
	}
	given := Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		Duration:   30 * time.Minute,
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxMeetings, MinRecruiterBreaks, MinDayEnds},
	}

	if change != nil {
		change(p, &given)
	}

	o, err := p.withDefaults(given)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.apply(prepare(in, nil))

	at := func(o int, h time.Duration) placed {
		k := slices.IndexFunc(in.options[o].starts, func(st int) bool { return in.g.time(st) == h })
		require.GreaterOrEqual(t, k, 0)

		return placed{o, in.options[o].starts[k]}
	}

	find := func(c int, requests ...int) int {
		k := slices.IndexFunc(in.options, func(opt option) bool {
			return opt.candidate == c && slices.Equal(opt.requests, requests)
		})
		require.GreaterOrEqual(t, k, 0)

		return k
	}

	s.set(0, []placed{at(find(0, 0), hour), at(find(0, 1), hour+time.Hour)})
	s.set(1, []placed{at(find(1, 2, 3), hour+30*time.Minute)})
	s.log = s.log[:0]

	return s, p, o
}

// startsOf are the hours of the interviews of a schedule, in their order.
func startsOf(s *searcher) []time.Duration {
	var out []time.Duration

	for _, plan := range s.plans {
		for _, pl := range plan {
			out = append(out, s.in.g.time(pl.start))
		}
	}

	slices.Sort(out)

	return out
}

// Three interviews that touch leave together, for the earliest hour of the
// day: none of them can leave alone without opening a break, which counts
// more. Grown on one side only, from the middle, the block is two of them,
// and it moves nowhere better.
func TestABlockOfInterviewsMovesTogether(t *testing.T) {
	t.Parallel()

	s, p, o := wedged(t, 9*time.Hour, nil)

	require.Len(t, s.growBlock(0, 0, blockWhole), 3, "the three touch")
	require.Len(t, s.growBlock(0, 1, blockWhole), 3, "from whichever of them")
	require.Len(t, s.growBlock(1, 0, blockWhole), 3)
	require.Len(t, s.growBlock(1, 0, blockAfter), 2, "Ben, and Ann with the second")
	require.Len(t, s.growBlock(1, 0, blockBefore), 2, "Ben, and Ann with the first")
	require.Len(t, s.growBlock(0, 0, blockBefore), 1, "nothing comes before the first of them")
	require.Len(t, s.growBlock(0, 1, blockAfter), 1, "nothing comes after the last")

	require.True(t, s.shiftBest(s.growBlock(1, 0, blockWhole)))
	require.Equal(t, []time.Duration{8 * time.Hour, 8*time.Hour + 30*time.Minute, 9 * time.Hour}, startsOf(s))

	s.best = s.snapshot()
	s.current = s.best.score
	require.NoError(t, Check(p, o, s.schedule()))

	// Undone, the move leaves the schedule as it was.
	s.undo()
	require.Equal(t, []time.Duration{9 * time.Hour, 9*time.Hour + 30*time.Minute, 10 * time.Hour}, startsOf(s))
}

// A wait ends a block, and so does the end of the day of another
// interview: what does not touch stays.
func TestAWaitEndsABlock(t *testing.T) {
	t.Parallel()

	s, _, _ := wedged(t, 9*time.Hour, nil)

	ann := slices.Clone(s.plans[0])
	ann[1].start++ // the second meeting of Ann, a slot later than the end of Ben's
	s.set(0, nil)
	s.set(0, ann)
	s.log = s.log[:0]

	require.Len(t, s.growBlock(1, 0, blockWhole), 2, "Ben, and Ann with the first: the second waits")

	// With a pause of the recruiters as long as that wait, the two touch.
	paused, _, _ := wedged(t, 9*time.Hour, func(p *Problem, _ *Options) {
		for h := range p.Recruiters {
			p.Recruiters[h].MinGap = 30 * time.Minute
		}
	})

	plan := slices.Clone(paused.plans[0])
	half := paused.in.options[plan[0].option].length
	plan[1].start += 2 * half
	ben := slices.Clone(paused.plans[1])
	ben[0].start += half

	for c, pl := range [][]placed{plan, ben} {
		paused.set(c, nil)
		paused.set(c, pl)
	}

	paused.log = paused.log[:0]

	require.Len(t, paused.growBlock(1, 0, blockWhole), 3, "half an hour between, and half an hour asked for")
}

// The candidates a recruiter receives at once leave together, on any side:
// they are one sitting.
func TestASittingIsABlock(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Host", Capacity: 3}},
		Candidates: []Candidate{{Name: "Ann"}, {Name: "Ben"}, {Name: "Cy"}},
		Requests:   []Request{{Candidate: 0}, {Candidate: 1}, {Candidate: 2}},
	}

	o, err := p.withDefaults(Options{Day: []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour, Objectives: []Objective{MaxMeetings, MinDayEnds}})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.apply(prepare(in, nil))

	last := in.options[0].starts[len(in.options[0].starts)-1]
	for c := range 3 {
		s.set(c, []placed{{s.optionsOf[c][0], last}})
	}

	s.log = s.log[:0]

	for side := range blockSides {
		require.Len(t, s.growBlock(0, 0, side), 3, "side %d", side)
	}

	require.True(t, s.shiftBlock())

	for c := range 3 {
		require.Zero(t, s.plans[c][0].start, "the first hour, for the three")
	}
}

// When a block has nowhere to go, the move changes nothing, and says so.
func TestABlockWithNowhereToGo(t *testing.T) {
	t.Parallel()

	s, _, _ := wedged(t, 8*time.Hour, func(_ *Problem, o *Options) {
		o.Day = []Interval{{Start: 8 * time.Hour, End: 9*time.Hour + 30*time.Minute}}
	})

	before, scores := plansOf(s), s.score()

	require.False(t, s.shiftBest(s.growBlock(1, 0, blockWhole)))
	require.Equal(t, before, plansOf(s))
	require.Equal(t, scores, s.score())
	require.Empty(t, s.log, "nothing to undo")

	// Nor is there anything to move in an empty schedule.
	s.set(0, nil)
	s.set(1, nil)
	s.log = s.log[:0]

	require.False(t, s.shiftBlock())
	require.Empty(t, s.log)
}

// The block move is a setting, a share like the others.
func TestTheBlockMoveIsASetting(t *testing.T) {
	t.Parallel()

	pr := Profiles()[0]
	pr.Block = 0.05
	require.NoError(t, pr.Validate())

	pr.Block = 1.5
	require.ErrorContains(t, pr.Validate(), "block is a share, between 0 and 1")

	s, _, _ := wedged(t, 9*time.Hour, nil)

	s.prof.Block = 0
	require.NotContains(t, s.suited(), "block")

	s.prof.Block = 0.5
	require.Contains(t, s.suited(), "block")

	drawn := 0

	for range 1000 {
		if registry[blockMove].drawn(s) {
			drawn++
		}
	}

	require.InDelta(t, 500, drawn, 100)
}

// The block move, called again and again on tight problems drawn at
// random, among moves of the search: when it fails, nothing has changed
// and there is nothing to undo; when it succeeds, what the searcher counts
// move after move is what its plans hold, the scores are those of a
// searcher given the same plans afresh, the rules hold, everybody has the
// interviews they had, and undone it leaves the plans and the scores of
// before.
func TestTheBlockMoveOnTightProblemsDrawnAtRandom(t *testing.T) {
	t.Parallel()

	made, together, undone := 0, 0, 0

	for seed := range uint64(120) {
		p, given := tightChoices(rand.New(rand.NewPCG(seed, 78)))

		o, err := p.withDefaults(given)
		if err != nil {
			continue
		}

		in, err := newInstance(p, o)
		if err != nil {
			continue
		}

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))
		s.greedy()

		fresh := func() []int {
			f := newSearcher(in, seed)
			f.apply(prepare(in, nil))

			for c, plan := range s.plans {
				if len(plan) > 0 {
					f.set(c, slices.Clone(plan))
				}
			}

			return f.score()
		}

		options := func(plans [][]placed) [][]int {
			out := make([][]int, len(plans))

			for c, plan := range plans {
				for _, pl := range plan {
					out[c] = append(out[c], pl.option)
				}

				slices.Sort(out[c])
			}

			return out
		}

		for move := 1; move <= 60; move++ {
			s.log = s.log[:0]

			if move%3 == 0 { // a move of the search now and then, for the schedule to change
				s.move()
				s.log = s.log[:0]
			}

			before, scores := plansOf(s), s.score()
			ok := s.shiftBlock()

			requireCounters(t, s, seed, move)
			require.Equal(t, fresh(), s.score(), "seed %d move %d: the scores kept are not those of the plans", seed, move)

			if !ok {
				require.Equal(t, before, plansOf(s), "seed %d move %d: the move failed, and the plans changed", seed, move)
				require.Empty(t, s.log, "seed %d move %d: the move failed, and left something to undo", seed, move)
				require.Equal(t, scores, s.score(), "seed %d move %d: the move failed, and the scores changed", seed, move)

				continue
			}

			require.NotEqual(t, before, plansOf(s), "seed %d move %d: made, and nothing moved", seed, move)
			require.Equal(t, options(before), options(plansOf(s)), "seed %d move %d: the interviews changed, not their times alone", seed, move)

			// The spread of the breaks may be broken: the search takes such
			// a move back, as it does here.
			if s.fair() {
				requireValid(t, s, o, seed, move)

				made++

				if moved := movedIn(before, s.plans); moved > 1 {
					together++
				}
			}

			if move%2 == 0 || !s.fair() {
				undone++

				s.undo()
				require.Equal(t, before, plansOf(s), "seed %d move %d: undone", seed, move)
				require.Equal(t, scores, s.score(), "seed %d move %d: undone", seed, move)
				requireCounters(t, s, seed, move)
			}
		}
	}

	require.Greater(t, made, 100, "too few block moves made for the test to tell anything")
	require.Greater(t, together, 50, "too few of them move several candidates")
	require.Positive(t, undone)
}

// movedIn counts the candidates whose plan is another.
func movedIn(before, after [][]placed) int {
	n := 0

	for c := range before {
		if !slices.Equal(before[c], after[c]) {
			n++
		}
	}

	return n
}

// A whole search with the block move, on its share and on every draw it
// may have: the schedule keeps the rules, and its scores are those
// Evaluate gives it.
func TestASearchWithTheBlockMoveKeepsTheRules(t *testing.T) {
	t.Parallel()

	searched, blocks := 0, 0

	for seed := range uint64(60) {
		p, o := tightChoices(rand.New(rand.NewPCG(seed, 78)))

		for _, share := range []float64{0.05, 1} {
			prof := DefaultProfile()
			prof.Block = share

			s, err := Search(t.Context(), p, o, SearchOptions{
				Seed: seed, Workers: 1 + int(seed%2), Iterations: 300, Profile: &prof,
				Moves: func(counts []MoveCount) {
					for _, c := range counts {
						if c.Move == "block" {
							blocks += c.Made
						}
					}
				},
			})
			if err != nil { // a problem the draw made no problem, or a required candidate nobody can hold
				continue
			}

			searched++

			require.NoError(t, Check(p, o, s), "seed %d, share %v", seed, share)

			scores, err := Evaluate(p, o, s)
			require.NoError(t, err)
			require.Len(t, s.Scores, len(scores))

			for i := range scores {
				require.Equal(t, scores[i].Value, s.Scores[i].Value, "seed %d, share %v: score %d", seed, share, i)
			}
		}
	}

	require.Greater(t, searched, 40)
	require.Positive(t, blocks, "no block move made in any search: the test tells nothing")
}

// A block stays on its day, though another day would be better: the hours of
// a day are those of its people that day, and the other moves change days.
func TestABlockStaysOnItsDay(t *testing.T) {
	t.Parallel()

	s, _, _ := wedged(t, 34*time.Hour, func(_ *Problem, o *Options) { // ten o'clock, the second day
		o.Days = 2
		o.Objectives = []Objective{MaxMeetings, MinEndTimes}
	})

	require.True(t, s.shiftBest(s.growBlock(1, 0, blockWhole)))
	require.Equal(t, []time.Duration{32 * time.Hour, 32*time.Hour + 30*time.Minute, 33 * time.Hour}, startsOf(s), "at eight, and the second day still")
}
