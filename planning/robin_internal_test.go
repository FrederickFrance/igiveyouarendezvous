package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// robinProblem makes a searcher for recruiters and requests, each
// candidate choosing one of theirs, from nine to noon by the hour.
func robinProblem(t *testing.T, recruiters []Recruiter, candidates []string, requests []Request) *searcher {
	t.Helper()

	p := &Problem{Recruiters: recruiters, Requests: requests}
	for _, name := range candidates {
		p.Candidates = append(p.Candidates, Candidate{Name: name})
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinRegret, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	require.True(t, s.robbing)

	return s
}

// at is request r alone at the k-th of its times.
func (s *searcher) at(r, k int) placed {
	o := s.alone[r]

	return placed{o, s.in.options[o].starts[k]}
}

// robinUntil draws chains until one is made, a few hundred times at most.
func robinUntil(t *testing.T, s *searcher) {
	t.Helper()

	for range 300 {
		if s.robin() {
			return
		}
	}

	t.Fatal("no chain made")
}

// Ada would rather meet Acme than Bolt, but Acme has room for one meeting,
// Bea's, and Bea scores Cora as well as Acme: Bea gives her place on and
// meets Cora, and Ada takes Acme. Every count stays within its bounds, and
// the chain undone leaves the schedule as it was.
func TestAChainGivesAPlaceOn(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 2}},
		[]string{"Ada", "Bea"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
		})
	ada, bea := s.at(1, 0), s.at(2, 0)

	s.set(0, []placed{ada})
	s.set(1, []placed{bea})
	s.log = s.log[:0]
	before := s.score()

	robinUntil(t, s)
	require.Equal(t, []placed{s.at(0, 0)}, s.plans[0], "Ada meets Acme at nine")
	require.Equal(t, []placed{s.at(3, 0)}, s.plans[1], "Bea meets Cora at nine")
	require.Equal(t, []int{1, 0, 1}, s.withMeetings)
	require.Negative(t, compare(s.score(), before))

	s.undo()
	require.Equal(t, []placed{ada}, s.plans[0])
	require.Equal(t, []placed{bea}, s.plans[1])
}

// The same along two relays: Bea leaves Acme for Cora, who is full, Cid
// leaves Cora for Dyna, who has room, and Ada takes Acme.
func TestAChainOfTwoRelays(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 1}, {Name: "Dyna", MaxMeetings: 1}},
		[]string{"Ada", "Bea", "Cid"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
			{Candidate: 2, Recruiter: 2, Choice: 1, Score: 1}, {Candidate: 2, Recruiter: 3, Choice: 1, Score: 1},
		})

	s.set(0, []placed{s.at(1, 0)})
	s.set(1, []placed{s.at(2, 0)})
	s.set(2, []placed{s.at(4, 1)})
	s.log = s.log[:0]

	robinUntil(t, s)
	require.Equal(t, []placed{s.at(0, 0)}, s.plans[0], "Ada meets Acme")
	require.Equal(t, []placed{s.at(3, 0)}, s.plans[1], "Bea meets Cora, at her time")
	require.Equal(t, []placed{s.at(5, 1)}, s.plans[2], "Cid meets Dyna, at his time")
	require.Equal(t, []int{1, 0, 1, 1}, s.withMeetings)
}

// Bea meets Acme at nine, and Cora is taken at nine by Dee: Bea gives her
// place on at ten, Cora's first time free, and Ada takes Acme at nine.
func TestARelayTakesAnotherTime(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 2}},
		[]string{"Ada", "Bea", "Dee"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
			{Candidate: 2, Recruiter: 2},
		})

	s.set(0, []placed{s.at(1, 0)})
	s.set(1, []placed{s.at(2, 0)})
	s.set(2, []placed{s.at(4, 0)})
	s.log = s.log[:0]

	robinUntil(t, s)
	require.Equal(t, []placed{s.at(0, 0)}, s.plans[0], "Ada meets Acme at nine")
	require.Len(t, s.plans[1], 1)
	require.Equal(t, s.alone[3], s.plans[1][0].option, "Bea meets Cora")
	require.NotEqual(t, s.at(4, 0).start, s.plans[1][0].start, "not at nine, Dee's time")
}

// Bea scores Cora worse than Acme: no chain makes her give her place on,
// and nothing changes.
func TestNoRelayLosesByAChain(t *testing.T) {
	t.Parallel()

	s := robinProblem(t,
		[]Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 2}},
		[]string{"Ada", "Bea"},
		[]Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 2},
		})
	ada, bea := s.at(1, 0), s.at(2, 0)

	s.set(0, []placed{ada})
	s.set(1, []placed{bea})
	s.log = s.log[:0]

	for range 300 {
		require.False(t, s.robin())
	}

	require.Equal(t, []placed{ada}, s.plans[0])
	require.Equal(t, []placed{bea}, s.plans[1])
	require.Empty(t, s.log)
}

// Without a recruiter who holds at most so many meetings, or without scores,
// no chain is drawn: the moves of those problems stay what they were.
func TestNoChainsWithoutAMaximumAndScores(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		most  int
		score int
	}{{0, 1}, {1, 0}} {
		p := &Problem{
			Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: c.most}, {Name: "Bolt"}},
			Candidates: []Candidate{{Name: "Ada"}},
			Requests:   []Request{{Candidate: 0, Recruiter: 0, Choice: 1, Score: c.score}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: c.score}},
		}
		o, err := p.withDefaults(Options{
			Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
			MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinShortfall},
		})
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)
		require.False(t, newSearcher(in, 1).robbing, "%+v", c)
	}
}

// randomChoosers is a small fair where each candidate chooses one or two of
// a few recruiters, scored 1 to 3, who hold one to three meetings at most;
// their interviews one after the other, or apart, or as they come.
func randomChoosers(rnd *rand.Rand) (*Problem, Options) {
	p := &Problem{}
	for h := range 3 + rnd.IntN(3) {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h)), MaxMeetings: 1 + rnd.IntN(3)})
	}

	for c := range 6 + rnd.IntN(6) {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
		scores := make([]int, len(p.Recruiters))
		for h := range scores {
			scores[h] = 1 + rnd.IntN(3)
		}

		for k := range 1 + rnd.IntN(2) { // one or two choices among them all, as choose has it
			for h := range p.Recruiters {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: k + 1, Score: scores[h]})
			}
		}
	}

	o := Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinRegret, MinPreferences},
	}

	switch rnd.IntN(3) { // the rules of a plan, which a relay at another time may break
	case 0:
		o.MaxGap = Gap{} // one after the other
	case 1:
		o.MinGap = Gap{Duration: 30 * time.Minute}
		o.Duration = 30 * time.Minute
	}

	return p, o
}

// scoresHeld returns the sum of the scores each candidate holds.
func (s *searcher) scoresHeld() []int {
	out := make([]int, len(s.plans))

	for c, plan := range s.plans {
		for _, pl := range plan {
			for _, r := range s.in.options[pl.option].requests {
				out[c] += s.in.p.Requests[r].Score
			}
		}
	}

	return out
}

// On small random fairs, every chain made leaves a schedule that holds, the
// rules of each plan kept, each count within its bounds, no candidate holding worse scores than before
// and one holding better; undone, it leaves the schedule as it was.
func TestEveryChainHolds(t *testing.T) {
	t.Parallel()

	made := 0

	for seed := range deepSeeds(t, 120) {
		rnd := rand.New(rand.NewPCG(seed, 58))
		p, o := randomChoosers(rnd)

		o, err := p.withDefaults(o)
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		s := newSearcher(in, seed)
		require.True(t, s.robbing, "seed %d", seed)
		s.apply(prepare(in, nil))
		s.greedy()
		s.log = s.log[:0]

		for range 200 {
			before, plans := s.scoresHeld(), slices.Clone(s.plans)

			made1 := s.robin()
			require.False(t, s.ignoreMost, "seed %d: the most of each recruiter's meetings is counted again", seed)

			if !made1 {
				require.Empty(t, s.log, "seed %d: nothing changed", seed)

				continue
			}

			made++

			require.NoError(t, Check(p, o, s.schedule()), "seed %d", seed)

			for h, n := range s.withMeetings {
				require.LessOrEqual(t, n, p.Recruiters[h].MaxMeetings, "seed %d", seed)
			}

			after, better := s.scoresHeld(), false
			for c := range after {
				require.LessOrEqual(t, after[c], before[c], "seed %d, candidate %d worse off", seed, c)
				better = better || after[c] < before[c]
			}

			require.True(t, better, "seed %d", seed)

			if rnd.IntN(2) == 0 {
				s.undo()
				require.Equal(t, plans, s.plans, "seed %d", seed)
			}

			s.log = s.log[:0]
		}
	}

	require.Positive(t, made)
}

// Bea meets Dyna at nine, then Acme at ten, her interviews one after the
// other; Cora, whom she scores as well as Acme, is free only at noon, Dee
// and Eve holding her at ten and eleven. Bea at Cora at noon would wait two
// hours: no chain gives Ada Acme through her.
func TestARelayKeepsTheRulesOfItsPlan(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Cora", MaxMeetings: 3}, {Name: "Dyna"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Bea"}, {Name: "Dee"}, {Name: "Eve"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 2, Choice: 1, Score: 1},
			{Candidate: 1, Recruiter: 3},
			{Candidate: 2, Recruiter: 2}, {Candidate: 3, Recruiter: 2},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, Duration: time.Hour,
		Objectives: []Objective{MaxCompleteCandidates, MinRegret, MinPreferences}, // MaxGap zero: one after the other
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	require.True(t, s.robbing)

	s.set(0, []placed{s.at(1, 2)})             // Ada, Bolt at eleven
	s.set(1, []placed{s.at(4, 0), s.at(2, 1)}) // Bea, Dyna at nine and Acme at ten
	s.set(2, []placed{s.at(5, 1)})             // Dee, Cora at ten
	s.set(3, []placed{s.at(6, 2)})             // Eve, Cora at eleven
	require.NoError(t, Check(p, o, s.schedule()))
	s.log = s.log[:0]

	for range 300 {
		require.False(t, s.robin())
	}

	require.Empty(t, s.log)
}

// Ada meets Bolt at eleven, then Dyna at noon, one after the other. Acme,
// whom she scores better, has room, but Fay holds Acme at eleven: Ada at
// Acme at nine or ten would wait before noon, and she keeps Bolt.
func TestTheFirstCandidateKeepsTheRulesOfTheirPlan(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 3}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Dyna"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Fay"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 0, Recruiter: 2},
			{Candidate: 1, Recruiter: 0},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, Duration: time.Hour,
		Objectives: []Objective{MaxCompleteCandidates, MinRegret, MinPreferences}, // MaxGap zero: one after the other
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	require.True(t, s.robbing)

	s.set(0, []placed{s.at(1, 2), s.at(2, 3)}) // Ada, Bolt at eleven and Dyna at noon
	s.set(1, []placed{s.at(3, 2)})             // Fay, Acme at eleven
	require.NoError(t, Check(p, o, s.schedule()))
	s.log = s.log[:0]

	for range 300 {
		require.False(t, s.robin())
	}

	require.Empty(t, s.log)
}
