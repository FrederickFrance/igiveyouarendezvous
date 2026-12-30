package planning

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// heroes is a problem of n candidates who each meet the same ten
// recruiters for ten minutes in a morning, waiting allowed: some recruiters
// are there all morning, some until 10:30, some from 9:00.
func heroes(n int) (*Problem, Options) {
	p := &Problem{}

	hours := [][]Interval{nil, {{Start: 8 * time.Hour, End: 10*time.Hour + 30*time.Minute}}, {{Start: 9 * time.Hour, End: 12 * time.Hour}}}
	for h := range 10 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: fmt.Sprint("R", h+1), Availability: hours[h%3]})
	}

	for c := range n {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("Hero", c+1), Duration: 10 * time.Minute})

		for h := range 10 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	return p, Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 12 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxCompleteCandidates, MinRecruiterSpan, MinEndTimes}, // the last has no bound: the search is not over before its moves
	}
}

func TestACutFromOfOneOrBelowNoughtIsRefused(t *testing.T) {
	t.Parallel()

	p, o := heroes(2)
	from := func(n int) *int { return &n }

	for _, tc := range []struct {
		name string
		from *int
		err  error
	}{
		{"below nought", from(-1), errCutFrom},
		{"one", from(1), errCutFrom},
		{"nought", from(0), nil},
		{"two", from(2), nil},
		{"more than any candidate has", from(100), nil},
		{"left out", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := Search(t.Context(), p, o, SearchOptions{Iterations: 10, CutFrom: tc.from})
			if tc.err == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.err)
			}
		})
	}
}

// TestTheCutsWaitForACandidateWithThatManyParts sets the threshold of a
// candidate with ten interviews: up to ten it stands, above it the cuts are
// off, as they are below two. A forum, where nobody has eight interviews,
// starts without cuts.
func TestTheCutsWaitForACandidateWithThatManyParts(t *testing.T) {
	t.Parallel()

	s := hero(t, 1)
	require.Equal(t, DefaultCutFrom, s.cutFrom, "the default")

	for _, tc := range []struct{ n, want int }{{2, 2}, {8, 8}, {10, 10}, {11, 0}, {1, 0}, {0, 0}, {-3, 0}} {
		s.cutAt(tc.n)
		require.Equal(t, tc.want, s.cutFrom, "from %d", tc.n)
	}

	p, o := randomForum(rand.New(rand.NewPCG(7, 0x9e3779b97f4a7c15)))
	forum := gatherer(t, p, o, 7)

	most := 0
	for _, mask := range forum.fullMask {
		most = max(most, bits.OnesCount64(mask))
	}

	require.Less(t, most, DefaultCutFrom, "a forum of short plans")
	require.Zero(t, forum.cutFrom, "so no cuts")
	require.False(t, forum.cuttable())
}

// TestAPlanHasNoMoreInterviewsThanParts is what lets cutAt turn the cuts off
// from the parts alone: whatever the moves do, a plan never holds more
// interviews than its candidate has parts.
func TestAPlanHasNoMoreInterviewsThanParts(t *testing.T) {
	t.Parallel()

	for seed := range uint64(4) {
		p, o := randomForum(rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15)))
		forum := gatherer(t, p, o, seed)
		deep := hero(t, seed)
		deep.cutAt(2) // cuts nearly every time

		for _, s := range []*searcher{forum, deep} {
			s.greedy()

			for range 300 {
				s.log = s.log[:0]
				s.move()

				for c, plan := range s.plans {
					require.LessOrEqual(t, len(plan), bits.OnesCount64(s.fullMask[c]), "seed %d, candidate %d", seed, c)
				}
			}
		}
	}
}

// TestTheCutFromReachesEveryWorker searches four heroes: with the cuts
// off, nought or more interviews than anybody has, the schedule is the
// same and not the one of the default. With two workers, the result is
// the one of a single worker of either seed, the cuts off for both, on five
// seeds.
func TestTheCutFromReachesEveryWorker(t *testing.T) {
	t.Parallel()

	p, o := heroes(4)
	o.Objectives = []Objective{MaxMeetings, MinDayEnds, MinRecruiterIdleSpread}

	search := func(seed uint64, workers int, from *int) *Schedule {
		s, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 80, Workers: workers, CutFrom: from})
		require.NoError(t, err)

		return s
	}

	nought, many, eight := 0, 100, DefaultCutFrom

	off := search(3, 1, &nought)
	require.Equal(t, off.Interviews, search(3, 1, &many).Interviews, "off either way")
	require.Equal(t, search(3, 1, nil).Interviews, search(3, 1, &eight).Interviews, "nil is the default")
	require.NotEqual(t, off.Interviews, search(3, 1, nil).Interviews, "the cuts make a difference here")

	for seed := range uint64(5) {
		both := fmt.Sprint(search(seed, 2, &nought).Interviews)
		first, second := fmt.Sprint(search(seed, 1, &nought).Interviews), fmt.Sprint(search(seed+1, 1, &nought).Interviews)
		require.True(t, both == first || both == second, "seed %d: the result of one worker or the other", seed)
	}
}
