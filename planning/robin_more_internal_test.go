package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// On small random fairs where some recruiters sit at two desks, every chain
// made leaves a schedule that holds, as given: each company within its
// most, met once by each candidate, no relay worse off.
func TestEveryChainHoldsAtDesks(t *testing.T) {
	t.Parallel()

	made := 0

	for seed := range deepSeeds(t, 120) {
		rnd := rand.New(rand.NewPCG(seed, 59))
		p, o := randomChoosers(rnd)

		for h := range p.Recruiters {
			if rnd.IntN(2) == 0 {
				p.Recruiters[h].Desks = 2
			}
		}

		if !p.hasDesks() {
			p.Recruiters[0].Desks = 2
		}

		q, d := p.withDesks()
		require.NotNil(t, d)

		o, err := q.withDefaults(o)
		require.NoError(t, err)

		in, err := newInstance(q, o)
		require.NoError(t, err, "seed %d", seed)

		s := newSearcher(in, seed)
		require.True(t, s.robbing, "seed %d", seed)
		s.apply(prepare(in, nil))
		s.greedy()
		s.log = s.log[:0]

		for range 200 {
			before := s.scoresHeld()

			if !s.robin() {
				require.Empty(t, s.log, "seed %d", seed)

				continue
			}

			made++

			require.NoError(t, Check(p, o, d.out(s.schedule())), "seed %d", seed)

			count := make([]int, len(p.Recruiters))
			for c, plan := range s.plans {
				met := map[int]bool{}
				for _, pl := range plan {
					for _, r := range s.in.options[pl.option].requests {
						h := q.company(q.Requests[r].Recruiter)
						require.False(t, met[h], "seed %d: candidate %d meets company %d twice", seed, c, h)
						met[h] = true
						count[h]++
					}
				}
			}

			for h, n := range count {
				if most := p.Recruiters[h].MaxMeetings; most > 0 {
					require.LessOrEqual(t, n, most, "seed %d: company %d", seed, h)
				}
			}

			after := s.scoresHeld()
			for c := range after {
				require.LessOrEqual(t, after[c], before[c], "seed %d, candidate %d worse off", seed, c)
			}

			s.log = s.log[:0]
		}
	}

	require.Positive(t, made)
}

// Ada holds Bolt and would rather meet Acme, both full; Bea, who holds Acme,
// scores Bolt as well: the chain ends at Bolt, the recruiter Ada leaves.
func TestAChainEndsAtTheRecruiterLeft(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}},
		[]string{"Ada", "Bea"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 2}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 2},
		})

	s.set(0, []placed{s.at(1, 0)})
	s.set(1, []placed{s.at(2, 1)})
	s.log = s.log[:0]

	robinUntil(t, s)
	require.Equal(t, s.alone[0], s.plans[0][0].option, "Ada meets Acme")
	require.Equal(t, s.alone[3], s.plans[1][0].option, "Bea meets Bolt")
	require.Equal(t, []int{1, 1}, s.withMeetings)
}

// Bea's interview with Acme is fixed: no chain moves it, though she scores
// Cora, who has room, as well.
func TestAChainNeverMovesAFixedInterview(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 2}},
		[]string{"Ada", "Bea"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
		})

	s.apply(prepare(s.in, &Schedule{Interviews: []Interview{
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: 9 * time.Hour, End: 10 * time.Hour, Fixed: true},
	}}))
	require.True(t, s.pinned[1])
	s.set(0, []placed{s.at(1, 1)})
	s.log = s.log[:0]

	for range 300 {
		require.False(t, s.robin())
	}

	require.Empty(t, s.plans[1])
	require.True(t, slices.ContainsFunc(s.fixed, func(iv Interview) bool { return iv.Candidate == 1 && iv.Recruiters[0] == 0 }))
}

// The search draws the chains, on a share of the moves of their own.
func TestTheSearchDrawsChains(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 2}},
		[]string{"Ada", "Bea"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
		})

	s.set(0, []placed{s.at(1, 0)})
	s.set(1, []placed{s.at(2, 0)})

	for range 400 {
		s.log = s.log[:0]
		s.drawnApart()
		s.undo()
	}

	require.Positive(t, s.made[robinMove])
}
