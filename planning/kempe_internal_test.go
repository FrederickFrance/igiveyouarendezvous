package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// forumOfFive is a morning of three hours where five recruiters, A to E,
// meet in pairs: m1 A and B at nine, m2 B and C at ten, m3 A and D at
// eleven, m4 D and E at ten. A waits at ten, between m1 and m3. No meeting
// moved alone closes that wait: m1 finds B at ten and A at eleven, m3 finds
// A at nine and D at ten, and the others, moved where they are free, open
// a wait of their own. Exchanging nine and ten along the chain of m1 — m1
// to ten, and m2, which B has there, to nine — closes it: nobody waits.
//
// With x, C has a fifth meeting, fixed at nine.
func forumOfFive(t *testing.T, cleo []Interval, x bool) (*searcher, *Problem, Options) {
	t.Helper()

	p := &Problem{Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C", Availability: cleo}, {Name: "D"}, {Name: "E"}}}

	for c, pair := range [][2]int{{0, 1}, {1, 2}, {0, 3}, {3, 4}} {
		p.Candidates = append(p.Candidates, Candidate{Name: "m" + itoa(uint64(c+1)), Together: true})

		for _, h := range pair {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	var start *Schedule

	if x {
		p.Candidates = append(p.Candidates, Candidate{Name: "x"})
		p.Requests = append(p.Requests, Request{Candidate: 4, Recruiter: 2})
		start = &Schedule{Interviews: []Interview{{
			Candidate: 4, Recruiters: []int{2}, Requests: []int{8}, Start: 9 * time.Hour, End: 10 * time.Hour, Fixed: true,
		}}}
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   time.Hour,
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxMeetings, MinRecruiterIdleSpread, MinRecruiterIdleMax, MinRecruiterIdle},
	}
	require.NoError(t, p.Validate(o))

	in, err := newInstance(p, o)
	require.NoError(t, err)

	prep, err := prepare(in, start)
	require.NoError(t, err)

	s, err := newSearcher(in, 1)
	require.NoError(t, err)

	s.apply(prep)

	for c, start := range []int{0, 1, 2, 1} {
		require.Len(t, s.optionsOf[c], 1)
		require.Empty(t, s.fits(c, []placed{{s.optionsOf[c][0], start}}))
		s.set(c, []placed{{s.optionsOf[c][0], start}})
	}

	s.log = s.log[:0]

	return s, p, o
}

// starts returns the start of the one interview of each of m1 to m4.
func starts(s *searcher) []int {
	out := make([]int, 4)
	for c := range out {
		out[c] = s.plans[c][0].start
	}

	return out
}

func TestAKempeChainClosesAWaitNoMoveOfOneCan(t *testing.T) {
	t.Parallel()

	s, p, o := forumOfFive(t, nil, false)
	before := s.score()
	require.Equal(t, []int{-8, 1, 1, 1}, before, "A waits one slot, an hour")

	// No meeting moved alone does better.
	for c := range s.plans {
		was := s.plans[c]

		for _, t2 := range s.in.options[was[0].option].starts {
			plan := []placed{{was[0].option, t2}}
			if t2 == was[0].start || s.fits(c, plan) != "" {
				continue
			}

			s.set(c, plan)
			require.Positive(t, compare(s.score(), before), "m%d at slot %d", c+1, t2)
			s.undo()
		}
	}

	require.True(t, s.kempeAt(0, s.plans[0][0], 1))
	require.Equal(t, []int{1, 0, 2, 1}, starts(s), "m1 and m2 change places, m3 and m4 stay")
	require.Equal(t, []int{-8, 0, 0, 0}, s.score(), "nobody waits")
	require.NoError(t, Check(p, o, standing(s)))

	// Along the other chain of m1, to eleven, m3 comes to nine: A still
	// waits, at ten.
	s.undo()
	require.Equal(t, []int{0, 1, 2, 1}, starts(s))
	require.True(t, s.kempeAt(0, s.plans[0][0], 2))
	require.Equal(t, []int{2, 1, 0, 1}, starts(s), "m1 and m3 change places")
	require.Equal(t, before, s.score())

	// The chain is the one of the interview drawn, not of the first at its
	// time: from m4, at ten with m2, to eleven, m4 and m3 change places,
	// and the wait closes the other way; m2 stays.
	s.undo()
	require.True(t, s.kempeAt(3, s.plans[3][0], 2))
	require.Equal(t, []int{0, 1, 1, 2}, starts(s), "m3 and m4 change places")
	require.Equal(t, []int{-8, 0, 0, 0}, s.score())
}

// The drawing tries every time of the day and keeps the best: from m1 or
// m2, the exchange of nine and ten; the search cannot miss it.
func TestAKempeExchangeKeepsTheBestTimeOfTheDay(t *testing.T) {
	t.Parallel()

	for seed := range uint64(20) {
		s, p, o := forumOfFive(t, nil, false)
		s.rnd = rand.New(rand.NewPCG(seed, 3))

		for range 40 {
			s.log = s.log[:0]
			before := s.score()

			if s.kempeExchange() && compare(s.score(), before) > 0 {
				s.undo()
			}
		}

		require.Equal(t, []int{-8, 0, 0, 0}, s.score(), "seed %d", seed)
		require.NoError(t, Check(p, o, standing(s)), "seed %d", seed)
	}
}

// An exchange where one of the chain may not go changes nothing: C is
// there from ten only, so m2 may not come to nine, and m1 stays where it
// is, though B would be free for it at ten.
func TestAKempeChainThatCannotMoveWholeChangesNothing(t *testing.T) {
	t.Parallel()

	s, _, _ := forumOfFive(t, []Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}, false)
	before := slices.Clone(s.score())

	require.False(t, s.kempeAt(0, s.plans[0][0], 1))
	require.Equal(t, []int{0, 1, 2, 1}, starts(s))
	require.Equal(t, before, s.score())
	require.Empty(t, s.log, "nothing to undo")

	// So when C has a meeting fixed at nine, found only once m1 is back in,
	// at ten: m2 may start at nine, but C is not free then.
	s, _, _ = forumOfFive(t, nil, true)
	before = slices.Clone(s.score())

	require.False(t, s.kempeAt(0, s.plans[0][0], 1))
	require.Equal(t, []int{0, 1, 2, 1}, starts(s))
	require.Equal(t, before, s.score())
	require.Empty(t, s.log, "everything is back")

	// Times that overlap, or past the day, are no exchange.
	require.False(t, s.kempeAt(0, s.plans[0][0], 0))
	require.False(t, s.kempeAt(0, s.plans[0][0], -1))
	require.False(t, s.kempeAt(0, s.plans[0][0], 3))
}

// TestTheCountersFollowTheKempeExchanges walks searches where half the
// moves are Kempe exchanges over the random forums of the counters, and
// after each move puts the counters and the plans to the same checks as
// TestTheCountersAgreeWithThePlans.
func TestTheCountersFollowTheKempeExchanges(t *testing.T) {
	t.Parallel()

	exchanged := 0

	for seed := range deepSeeds(t, 30) {
		rnd := rand.New(rand.NewPCG(seed, 0x6b656d7065))
		p, o := randomForum(rnd)

		s := gatherer(t, p, o, seed)
		s.kempe = 0.5
		s.greedy()

		for move := 1; move <= 300; move++ {
			s.log = s.log[:0]
			s.move()

			if move%4 == 0 {
				s.undo()
			}

			requireCounters(t, s, seed, move)
			requireValid(t, s, o, seed, move)
		}

		exchanged += s.kempes
	}

	require.Positive(t, exchanged, "some exchanges went through")
}

// TestTheKempeExchangesKeepTheTeamSittings walks the moves on the crowded
// morning of team sittings with Kempe exchanges among them: a chain takes a
// sitting whole, since its candidates share its members, and the schedule
// passes Check after every move.
func TestTheKempeExchangesKeepTheTeamSittings(t *testing.T) {
	t.Parallel()

	exchanged := 0

	for seed := range uint64(5) {
		s, p, o := teamed(t, seed, []Objective{MaxMeetings, MinRecruiterSpan, MaxTeamMembers, MinRecruiterIdle}, 5, 4)
		s.kempe = 0.5
		s.greedy()

		for i := range 400 {
			s.log = s.log[:0]
			s.move()

			if i%3 == 0 {
				s.undo()
			}

			require.NoError(t, Check(p, o, standing(s)), "seed %d, move %d", seed, i)
		}

		exchanged += s.kempes
	}

	require.Positive(t, exchanged, "some exchanges went through")
}

// The best time, not the first that fits: from m3, at eleven, nine would do
// (m3 and m1 change places, and A still waits), and ten is better (m3 and
// m4 change places, and nobody waits).
func TestAKempeExchangeTakesTheBestTimeNotTheFirst(t *testing.T) {
	t.Parallel()

	s, _, _ := forumOfFive(t, nil, false)

	require.True(t, s.kempeBest(2, s.plans[2][0]))
	require.Equal(t, []int{0, 1, 1, 2}, starts(s))
	require.Equal(t, []int{-8, 0, 0, 0}, s.score())
}

// interviewOf returns the placement of the interview of the first
// candidate with exactly recruiters, starting at start.
func interviewOf(t *testing.T, s *searcher, recruiters []int, start int) placed {
	t.Helper()

	for _, o := range s.optionsOf[0] {
		if slices.Equal(s.in.options[o].recruiters, recruiters) {
			return placed{o, start}
		}
	}

	require.FailNow(t, "no such option")

	return placed{}
}

// A candidate is in the chain like a recruiter: x meets A at nine and B at
// ten, apart; exchanging nine and ten from the interview with A takes the
// one with B along, x being busy at both times, and their plan comes back
// in the order of its times.
func TestAKempeChainFollowsTheCandidate(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}},
		Candidates: []Candidate{{Name: "x"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}, Duration: time.Hour, MaxGap: Gap{Duration: NoLimit}}
	require.NoError(t, p.Validate(o))

	s := gatherer(t, p, o, 1)
	plan := []placed{interviewOf(t, s, []int{0}, 0), interviewOf(t, s, []int{1}, 1)}
	require.Empty(t, s.fits(0, plan))
	s.set(0, plan)
	s.log = s.log[:0]

	require.True(t, s.kempeAt(0, s.plans[0][0], 1))
	require.Equal(t, []placed{interviewOf(t, s, []int{1}, 0), interviewOf(t, s, []int{0}, 1)}, s.plans[0])
	require.NoError(t, Check(p, o, standing(s)))
}

// On a grid of half hours, an exchange takes only interviews of one length,
// at times that do not overlap: p, A and B for half an hour at nine, cannot
// go to ten, where A has r for an hour, though p at ten and r at nine would
// both fit; nor r to half past nine, over its own time.
func TestAKempeChainKeepsToOneLengthAndApartTimes(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}},
		Candidates: []Candidate{{Name: "p", Together: true}, {Name: "r", Together: true, Duration: time.Hour}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 0}, {Candidate: 1, Recruiter: 2}},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}, Duration: 30 * time.Minute, MaxGap: Gap{Duration: NoLimit}}
	require.NoError(t, p.Validate(o))

	s := gatherer(t, p, o, 1)
	for c, start := range []int{0, 2} {
		plan := []placed{{s.optionsOf[c][0], start}}
		require.Empty(t, s.fits(c, plan))
		s.set(c, plan)
	}

	s.log = s.log[:0]

	require.Equal(t, 2, s.in.options[s.plans[1][0].option].length, "r lasts two slots")
	require.False(t, s.kempeAt(0, s.plans[0][0], 2), "r is not of the chain of p")
	require.True(t, s.kempeAt(0, s.plans[0][0], 1), "p alone to half past nine")
	s.undo()

	// r, two slots long, does not exchange with half past nine, which it
	// overlaps, though it would fit there.
	r := s.plans[1][0]
	require.False(t, s.kempeAt(1, r, 1))
	s.set(1, nil)
	require.Empty(t, s.fits(1, []placed{{r.option, 1}}), "r would fit at half past nine")
}

// noDraw is a source of randomness that must not be drawn from.
type noDraw struct{}

func (noDraw) Uint64() uint64 { panic("a draw where none was asked for") }

// The moves drawn on a share of their own draw nothing when their share is
// nought and there is no team to recompose: the moves of a seed stay what
// they were before them.
func TestNoughtSharesDrawNothing(t *testing.T) {
	t.Parallel()

	s, _, _ := forumOfFive(t, nil, false)
	require.Zero(t, s.exact)
	require.Zero(t, s.kempe)
	require.False(t, s.recomposing)

	s.rnd = rand.New(noDraw{})

	require.NotPanics(t, func() { require.False(t, s.drawnApart()) })
}

// TestAShareOfNoughtDrawsNothing: deciding whether a move is drawn apart
// takes nothing from the random numbers when the share of Kempe exchanges
// is nought, so that the moves of a seed stay what they were before the
// exchanges existed; at the default, it takes at least one.
func TestAShareOfNoughtDrawsNothing(t *testing.T) {
	t.Parallel()

	for seed := range uint64(10) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x6e6f75676874)))

		for _, tc := range []struct {
			share float64
			draws bool
		}{{0, false}, {DefaultKempe, true}} {
			moved, kept := gatherer(t, p, o, seed), gatherer(t, p, o, seed)
			require.False(t, moved.recomposing, "seed %d: no team to recompose", seed)

			moved.kempe = tc.share
			moved.greedy()
			kept.greedy()
			moved.drawnApart()

			require.Equal(t, tc.draws, moved.rnd.Uint64() != kept.rnd.Uint64(), "seed %d, share %v", seed, tc.share)
		}
	}
}
