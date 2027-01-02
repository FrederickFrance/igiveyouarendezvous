package planning

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// worthOfTheBest is the most that claims held together are worth, every set
// of them tried.
func worthOfTheBest(claims []claim, hours []int) int {
	best := 0

	for set := range 1 << len(claims) {
		left := append([]int(nil), hours...)
		worth, fits := 0, true

		for j, cl := range claims {
			if set>>j&1 == 0 {
				continue
			}

			worth += cl.worth

			for _, t := range cl.takes {
				left[t.of] -= t.slots
				fits = fits && left[t.of] >= 0
			}
		}

		if fits {
			best = max(best, worth)
		}
	}

	return best
}

// No set of claims is worth more than the bound, whatever they take; and
// when each takes the same of one time only, as interviews of one length
// with one recruiter do, the bound is what the best set is worth.
func TestNoClaimsAreWorthMoreThanTheirBound(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(85, 1))
	reached := 0

	for range 3000 {
		hours := make([]int, 1+rnd.IntN(4))
		for i := range hours {
			hours[i] = rnd.IntN(9)
		}

		claims := make([]claim, 1+rnd.IntN(9))
		for j := range claims {
			claims[j].worth = rnd.IntN(4)

			for i := range hours {
				if rnd.IntN(2) == 0 {
					claims[j].takes = append(claims[j].takes, taking{i, rnd.IntN(4)})
				}
			}
		}

		best, bound := worthOfTheBest(claims, hours), mostWorth(claims, hours)
		require.GreaterOrEqual(t, bound, best, "%v sharing %v", claims, hours)

		if bound == best {
			reached++
		}

		for j := range claims {
			claims[j].takes = []taking{{rnd.IntN(len(hours)), 1}}
		}

		require.Equal(t, worthOfTheBest(claims, hours), mostWorth(claims, hours), "%v sharing %v", claims, hours)
	}

	require.Greater(t, reached, 2000)
}

// Eleven people who need both an hour of Ada, who has five, and one of Bea,
// who has eight, are worth two each: ten at most. A descent that prices Bea
// first says sixteen, and no price alone lowers that.
func TestTheMostShortOfTimeIsPricedFirst(t *testing.T) {
	t.Parallel()

	claims := make([]claim, 11)
	by := make([][]taking, 2)

	for j := range claims {
		claims[j] = claim{2, []taking{{0, 1}, {1, 1}}}
		by[0], by[1] = append(by[0], taking{j, 1}), append(by[1], taking{j, 1})
	}

	hours := []int{8, 5}

	stuck := []float64{0, 0}
	lowerPrices(claims, by, hours, []int{0, 1}, stuck)
	require.Equal(t, 16, worthAt(claims, by, hours, stuck))
	require.Equal(t, 10, mostWorth(claims, hours))
}

// What takes five slots of four is never held, however much it is worth: it
// must not count for a part of its worth.
func TestAClaimTooLongIsWorthNothing(t *testing.T) {
	t.Parallel()

	require.Equal(t, 1, mostWorth([]claim{{worth: 3, takes: []taking{{0, 5}}}, {worth: 1, takes: []taking{{0, 4}}}}, []int{4}))
}

// Any prices give a bound, those of a descent gone astray included.
func TestAnyPricesBoundTheClaims(t *testing.T) {
	t.Parallel()

	claims := []claim{{1, []taking{{0, 1}, {1, 1}}}, {1, []taking{{1, 1}, {2, 1}}}, {1, []taking{{0, 1}, {2, 1}}}}
	by := [][]taking{{{0, 1}, {2, 1}}, {{0, 1}, {1, 1}}, {{1, 1}, {2, 1}}}
	hours := []int{1, 1, 1}

	require.Equal(t, 1, worthAt(claims, by, hours, []float64{0.5, 0.5, 0.5}), "one and a half, and claims are whole")
	require.Equal(t, 3, worthAt(claims, by, hours, []float64{0, 0, 0}))
	require.Equal(t, 3, worthAt(claims, by, hours, []float64{1, 1, 1}))
	require.Equal(t, 2, worthAt(claims, by, hours, []float64{-4, 0.7, 0.7}))
	require.Equal(t, 1, mostWorth(claims, hours), "three pairs of three people, an hour each")

	// Worth two each, they are worth three together at those prices, and
	// so two.
	for j := range claims {
		claims[j].worth = 2
	}

	require.Equal(t, 3, worthAt(claims, by, hours, []float64{1, 1, 1}))
	require.Equal(t, 2, mostWorth(claims, hours))
}

// hoursOf readies the search of a problem and returns the slots each
// recruiter can give.
func hoursOf(t *testing.T, p *Problem, given Options) (*searcher, []int) {
	t.Helper()

	o, err := p.withDefaults(given)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	free := s.freeHours()

	return s, free
}

// The time of a recruiter is what whole interviews fill in each run of it,
// and a recruiter of several candidates at once has it as many times.
func TestTheHoursARecruiterCanFill(t *testing.T) {
	t.Parallel()

	at := func(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }
	p := &Problem{
		Recruiters: []Recruiter{
			{Name: "Ada"},
			{Name: "Bea", Availability: []Interval{{Start: at(9, 0), End: at(9, 50)}, {Start: at(10, 10), End: at(11, 0)}}},
			{Name: "Cleo", Capacity: 3},
			{Name: "Dora"},
		},
		Candidates: []Candidate{{Name: "x"}, {Name: "y"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 2},
			{Candidate: 1, Recruiter: 1, Duration: 20 * time.Minute},
		},
	}
	_, free := hoursOf(t, p, Options{
		Day:      []Interval{{Start: at(9, 0), End: at(11, 0)}, {Start: at(12, 0), End: at(12, 40)}},
		Duration: 30 * time.Minute, Step: 10 * time.Minute, Objectives: []Objective{MaxMeetings},
	})

	require.Equal(t, 12+3, free[0], "two hours, and half an hour of the last forty minutes")
	require.Equal(t, 5+5, free[1], "half an hour and twenty minutes, twice")
	require.Equal(t, 3*(12+3), free[2], "three at once")
	require.Zero(t, free[3], "nobody asks for Dora")
}

// The most meetings of a recruiter count their own only: joined by others,
// they give more time than those last.
func TestTheMostMeetingsBoundTheHours(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ada", MaxMeetings: 2}, {Name: "Bea"}},
		Candidates: []Candidate{{Name: "x"}, {Name: "y"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}, Duration: time.Hour, Step: time.Hour, Objectives: []Objective{MaxMeetings}}

	s, _ := hoursOf(t, p, o)
	most, ok := s.mostHours([]int{0})
	require.True(t, ok)
	require.Equal(t, 2, most)

	_, ok = s.mostHours([]int{1})
	require.False(t, ok, "Bea has no most")
	_, ok = s.mostHours([]int{0, 1})
	require.False(t, ok, "two people")

	p.Requests = append(p.Requests, Request{Candidate: 1, Recruiter: 1, With: []int{0}})
	s, _ = hoursOf(t, p, o)
	_, ok = s.mostHours([]int{0})
	require.False(t, ok, "Ada joins a meeting of Bea's")
}
