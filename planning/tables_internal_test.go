package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// tables draws evenings larger than those the exhaustive search takes:
// five hosts, a dozen guests who come to one or two of them.
func tables(rnd *rand.Rand) (*Problem, Options) {
	p := &Problem{}

	for h := range 5 {
		r := Recruiter{Name: string(rune('P' + h)), Capacity: 3 + rnd.IntN(3)}
		r.MinCapacity = rnd.IntN(4)
		p.Recruiters = append(p.Recruiters, r)
	}

	for c := range 12 {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c)), Seats: rnd.IntN(3)})

		for k := range 1 + rnd.IntN(2) {
			for _, h := range rnd.Perm(5)[:3] {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: k + 1})
			}
		}
	}

	p.Apart = [][]int{rnd.Perm(12)[:3], rnd.Perm(12)[:2]}

	return p, Options{
		Day: []Interval{{Start: 18 * time.Hour, End: 21 * time.Hour}}, Duration: time.Hour, MaxGap: Gap{Duration: NoLimit},
		Objectives: []Objective{MaxMeetings, MaxEncounters, MinRecruiterSpan},
	}
}

// What the search counts of the tables, move after move, is what the plans
// hold: the seats, who is there, the tables short of their fewest seats and
// the pairs who met; and no schedule it goes on from has a short one.
func TestWhatTheSearchCountsOfTheTables(t *testing.T) {
	t.Parallel()

	met := 0

	for seed := range uint64(12) {
		p, given := tables(rand.New(rand.NewPCG(seed, 80)))

		o, err := p.withDefaults(given)
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))
		s.greedy()
		s.dissolve()
		require.True(t, s.fair(), "seed %d: the start has a table short of guests", seed)

		for move := range 300 {
			s.log = s.log[:0]
			s.move()

			if move%4 == 1 {
				s.undo()
			}

			require.True(t, s.fair(), "seed %d move %d", seed, move)
			require.False(t, s.filling || s.opening || s.joining, "seed %d move %d: a bar left standing", seed, move)

			f := newSearcher(in, seed)
			f.apply(prepare(in, nil))

			for c, plan := range s.plans {
				if len(plan) > 0 {
					f.set(c, slices.Clone(plan))
				}
			}

			require.Equal(t, f.score(), s.score(), "seed %d move %d", seed, move)
			require.Equal(t, f.short, s.short, "seed %d move %d", seed, move)
			require.Equal(t, f.met, s.met, "seed %d move %d", seed, move)

			for h := range s.sit {
				for slot := range s.sit[h] {
					a, b := s.sit[h][slot], f.sit[h][slot]
					require.Equal(t, b.seats, a.seats, "seed %d move %d", seed, move)
					require.ElementsMatch(t, b.who, a.who, "seed %d move %d", seed, move)
				}
			}

			s.best = s.snapshot()
			s.current = s.best.score
			sched := s.schedule()
			require.NoError(t, Check(p, o, sched), "seed %d move %d", seed, move)
			require.Equal(t, encounters(p, sched), s.pairs, "seed %d move %d", seed, move)

			met = max(met, s.pairs)
		}
	}

	require.Greater(t, met, 10, "too few pairs for the test to tell anything")
}

// twoTables is two evenings of tables of three, two at least, and four
// guests who may each go to either; seats gives the evening of each, none
// below nought.
func twoTables(t *testing.T, objectives []Objective, evenings ...int) *searcher {
	t.Helper()

	p := &Problem{Recruiters: []Recruiter{{Name: "Monday", Capacity: 3, MinCapacity: 2}, {Name: "Tuesday", Capacity: 3, MinCapacity: 2}}}

	for c := range evenings {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0, Choice: 1}, Request{Candidate: c, Recruiter: 1, Choice: 1})
	}

	o, err := p.withDefaults(Options{Day: []Interval{{Start: 19 * time.Hour, End: 20 * time.Hour}}, Duration: time.Hour, Objectives: objectives})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.apply(prepare(in, nil))

	for c, h := range evenings {
		if h >= 0 {
			s.set(c, seatOf(s, c, h))
		}
	}

	return s
}

// seatOf is the plan of candidate c at the table of recruiter h.
func seatOf(s *searcher, c, h int) []placed {
	k := slices.IndexFunc(s.optionsOf[c], func(o int) bool { return s.in.options[o].recruiters[0] == h })

	return []placed{{s.optionsOf[c][k], 0}}
}

// A rebuild that leaves a guest alone at a table sends them to the one that
// is held: the move is mended, and the others stay.
func TestAGuestLeftAloneJoinsTheTableThatIsHeld(t *testing.T) {
	t.Parallel()

	s := twoTables(t, []Objective{MaxMeetings}, 0, 0, 1)
	require.Equal(t, 1, s.short)

	s.inserted = append(s.inserted[:0], 2)
	s.mend()

	require.True(t, s.fair())
	require.True(t, s.mended)
	require.Equal(t, 3, s.sit[0][0].seats, "the three on Monday")
	require.Equal(t, seatOf(s, 2, 0), s.plans[2])
}

// A guest is placed where they meet the most people they have not met.
func TestAGuestGoesToTheNewFaces(t *testing.T) {
	t.Parallel()

	s := twoTables(t, []Objective{MaxMeetings, MaxEncounters}, 0, 0, 1, 1, -1)
	s.met[pairOf(4, 0)], s.met[pairOf(4, 1)] = 1, 1 // seen elsewhere

	for range 20 {
		require.Equal(t, seatOf(s, 4, 1), s.bestPlacement(4), "Tuesday, with the two they do not know")
	}
}

// While guests fill a table, no other opens until it has enough of them,
// and one only opens where enough of them could come.
func TestATableIsFilledBeforeAnotherOpens(t *testing.T) {
	t.Parallel()

	s := twoTables(t, []Objective{MaxMeetings}, -1, -1, -1)
	s.fill([]int{0, 1, 2})
	require.True(t, s.mayOpen(0, 0, 0))
	require.True(t, s.mayOpen(1, 0, 0))

	s.set(0, seatOf(s, 0, 0))
	require.False(t, s.mayOpen(1, 0, 1), "Monday waits for its second guest")

	s.set(1, seatOf(s, 1, 0))
	require.True(t, s.mayOpen(1, 0, 2))

	s.set(0, nil)
	s.set(1, nil)
	s.fill([]int{0})
	require.False(t, s.mayOpen(0, 0, 0), "one guest is not enough")
}

// Those who go to open a table are of one track first, that of the first
// of them, and as many as two tables take at least, and a few.
func TestAPartyIsOfOneTrackFirst(t *testing.T) {
	t.Parallel()

	evenings := make([]int, 14)
	for c := range evenings {
		evenings[c] = -1
	}

	s := twoTables(t, []Objective{MaxMeetings}, evenings...)
	for c := range s.track {
		s.track[c] = int32(c % 2)
	}

	require.Equal(t, []int{3, 1, 5, 7, 2, 4, 6}, s.party([]int{3, 2, 1, 4, 5, 6, 7}))
	require.Len(t, s.party([]int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}), 9, "twice two, and five")
	require.Empty(t, s.party(nil))
}

// A guest a table can do without is borrowed for another one, and a guest
// it needs is not.
func TestGuestsAreBorrowedFromTheTablesWithMoreThanEnough(t *testing.T) {
	t.Parallel()

	s := twoTables(t, []Objective{MaxMeetings}, 0, 0, 0, -1)
	pool := s.borrow([]int{3}, 3)
	require.Len(t, pool, 2, "one of the three, with the fourth: enough for a table")
	require.Equal(t, 2, s.sit[0][0].seats)
	require.Zero(t, s.short)

	require.Equal(t, []int{pool[1]}, s.borrow([]int{pool[1]}, pool[1]), "the two left are needed there")
}

// The exchange of two choices suits the tables when who meets whom counts.
func TestTheChoicesOfTablesAreExchanged(t *testing.T) {
	t.Parallel()

	require.True(t, twoTables(t, []Objective{MaxMeetings, MaxEncounters}, 0, 0, 1, 1).swapping)
	require.False(t, twoTables(t, []Objective{MaxMeetings}, 0, 0, 1, 1).swapping)
}

// The last guest of a table may leave it: nobody is left at a table short
// of guests. One alone where a single guest is enough was never borrowed
// for another table, which could then never be held.
func TestTheLastGuestMayLeave(t *testing.T) {
	t.Parallel()

	s := twoTables(t, []Objective{MaxMeetings}, -1, -1, -1)
	s.in.p.Recruiters[0].MinCapacity = 1
	s.set(0, seatOf(s, 0, 0))
	require.Zero(t, s.short)
	require.True(t, s.canLeave(0), "alone, where one is enough")

	s.set(1, seatOf(s, 1, 1))
	s.set(2, seatOf(s, 2, 1))
	require.False(t, s.canLeave(1), "the other one would be alone, and two are needed")
	require.False(t, s.canLeave(2))
}
