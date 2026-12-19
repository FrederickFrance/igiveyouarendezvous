package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// roundProblem is n candidates who each choose one of n companies, each
// company meeting one of them at a time of its own, scores[c][h] the score
// candidate c gives company h: candidate c meets company c, at time c.
func roundProblem(t *testing.T, scores [][]int, objectives ...Objective) (s *searcher, slots []holding) {
	t.Helper()

	n := len(scores)
	p := &Problem{}

	for h := range n {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h)), MaxMeetings: 1})
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + h))})
	}

	for c := range n {
		for h := range n {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: time.Duration(9+n) * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: append([]Objective{MaxCompleteCandidates}, objectives...),
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s = newSearcher(in, 1)
	require.True(t, s.reassigning)

	for c := range n {
		pl := s.roundPlaced(c, c)
		s.set(c, []placed{pl})
		slots = append(slots, holding{c, pl, n*c + c})
	}

	s.log = s.log[:0]

	return s, slots
}

// roundPlaced is candidate c meeting company h at the time of h.
func (s *searcher) roundPlaced(c, h int) placed {
	o := s.alone[len(s.plans)*c+h]

	return placed{o, s.in.options[o].starts[h]}
}

// cycleProblem is Ada, Ben and Cleo, who each choose one of Acme, Bolt and
// Core: each likes best the company the next one holds, and least the one
// the one before holds, so that any exchange of two leaves the sum of the
// scores higher, and only all three moving round lowers it.
func cycleProblem(t *testing.T, objectives ...Objective) (s *searcher, slots []holding) {
	t.Helper()

	return roundProblem(t, [][]int{{2, 1, 9}, {9, 2, 1}, {1, 9, 2}}, objectives...)
}

// The three move round, each to the company they like best, each company
// keeping its count of meetings.
func TestThreeCandidatesMoveRound(t *testing.T) {
	t.Parallel()

	s, slots := cycleProblem(t, MinPreferences)
	before := s.score()

	for c, sl := range slots {
		for _, other := range slots[c+1:] {
			sw := swap{c, other.c, sl.pl, other.pl,
				s.alternativeOf(c, sl.r, s.in.p.Requests[other.r].Recruiter),
				s.alternativeOf(other.c, other.r, s.in.p.Requests[sl.r].Recruiter)}
			require.True(t, s.swapAt(sw))
			require.Positive(t, compare(s.score(), before), "no exchange of two does better")
			s.undo()
		}
	}

	require.True(t, s.reassignAmong(slots))
	require.Equal(t, []int{1, 2, 0}, s.companies(), "Ada meets Bolt, Ben Core, Cleo Acme")
	require.Equal(t, []int{1, 1, 1}, s.withMeetings)
	require.Negative(t, compare(s.score(), before))

	s.undo()

	for c, sl := range slots {
		require.Equal(t, []placed{sl.pl}, s.plans[c])
	}
}

// The three have each an interview besides, with Desk, which stays where
// it is: they still move round.
func TestCandidatesMoveRoundWithOtherInterviews(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Core", MaxMeetings: 1}, {Name: "Desk"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}},
	}
	scores := [][]int{{2, 1, 9}, {9, 2, 1}, {1, 9, 2}}

	for c := range 3 {
		for h := range 3 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	for c := range 3 {
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 3})
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 15 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)

	var slots []holding

	for c := range 3 { // Ada meets Acme at nine and Desk at noon, Ben Bolt at ten and Desk at one…
		r := 3*c + c
		pl := placed{s.alone[r], s.in.options[s.alone[r]].starts[c]}
		desk := placed{s.alone[9+c], s.in.options[s.alone[9+c]].starts[3+c]}
		s.set(c, []placed{pl, desk})
		slots = append(slots, holding{c, pl, r})
	}

	s.log = s.log[:0]

	require.True(t, s.reassignAmong(slots))

	for c := range 3 {
		require.Len(t, s.plans[c], 2)
		require.Contains(t, s.plans[c], placed{s.alone[9+c], 3 + c}, "Desk stays")
	}

	require.Equal(t, []int{0, 0, 0}, s.regretsNow())
}

// Ada holds Acme at nine and would rather meet Bolt, whom Ben holds at
// ten, when Ada meets Desk: she meets Bolt at a time Bolt has free, as Ben
// moves on to Core and Cleo to Acme.
func TestAReassignmentTakesFreeTimes(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Core", MaxMeetings: 1}, {Name: "Desk"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}},
	}
	scores := [][]int{{2, 1, 9}, {9, 2, 1}, {1, 9, 2}}

	for c := range 3 {
		for h := range 3 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: 3})

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	slots := []holding{
		{0, placed{s.alone[0], 0}, 0}, // Ada, Acme at nine
		{1, placed{s.alone[4], 1}, 4}, // Ben, Bolt at ten
		{2, placed{s.alone[8], 2}, 8}, // Cleo, Core at eleven
	}

	s.set(0, []placed{slots[0].pl, {s.alone[9], 1}}) // and Ada, Desk at ten
	s.set(1, []placed{slots[1].pl})
	s.set(2, []placed{slots[2].pl})
	s.log = s.log[:0]

	require.True(t, s.reassignAmong(slots))
	require.Equal(t, []int{1, 2, 0}, s.companies())
	require.Contains(t, s.plans[0], placed{s.alone[9], 1}, "Desk stays")
	require.Equal(t, []int{0, 0, 0}, s.regretsNow())
	require.Equal(t, []int{1, 1, 1, 1}, s.withMeetings[:4])
}

// Against every way of giving the companies to the candidates, on random
// scores: the reassignment finds the best, the regret first or the sum.
func TestAReassignmentAgainstEveryPermutation(t *testing.T) {
	t.Parallel()

	for seed := range 60 {
		rnd := rand.New(rand.NewPCG(uint64(seed), 7))
		n := 3 + seed%2
		scores := make([][]int, n)

		for c := range scores {
			scores[c] = make([]int, n)
			for h := range scores[c] {
				scores[c][h] = 1 + rnd.IntN(9)
			}
		}

		for _, objectives := range [][]Objective{{MinPreferences}, {MinRegret, MinPreferences}} {
			s, slots := roundProblem(t, scores, objectives...)

			var best []int

			for _, perm := range permutations(n) {
				for c, h := range perm {
					s.set(c, []placed{s.roundPlaced(c, h)})
				}

				if score := s.score(); best == nil || compare(score, best) < 0 {
					best = score
				}

				s.undo()
			}

			moved := s.reassignAmong(slots)
			require.Zero(t, compare(s.score(), best), "seed %d, %v", seed, objectives)

			if !moved {
				require.Empty(t, s.log)
			}
		}
	}
}

// permutations returns every order of 0 to n-1.
func permutations(n int) [][]int {
	if n == 0 {
		return [][]int{{}}
	}

	var out [][]int

	for _, perm := range permutations(n - 1) {
		for i := range n {
			p := slices.Insert(slices.Clone(perm), i, n-1)
			out = append(out, p)
		}
	}

	return out
}

// The least sum of the scores leaves one candidate a regret of 4, where
// the least regret goes no higher than 3: with the regret first, the
// reassignment takes the latter.
func TestAReassignmentPutsTheRegretFirst(t *testing.T) {
	t.Parallel()

	scores := [][]int{{8, 5, 7}, {6, 7, 1}, {8, 7, 4}}

	s, slots := roundProblem(t, scores, MinRegret, MinPreferences)
	require.True(t, s.regretFirst)
	require.True(t, s.reassignAmong(slots))
	require.Equal(t, []int{3, 0, 3}, s.regretsNow())

	s, slots = roundProblem(t, scores, MinPreferences, MinRegret)
	require.False(t, s.regretFirst)
	require.True(t, s.reassignAmong(slots))
	require.Equal(t, []int{0, 0, 4}, s.regretsNow())
}

// companies is the recruiter of the first interview of each candidate.
func (s *searcher) companies() []int {
	out := make([]int, len(s.plans))

	for c, plan := range s.plans {
		out[c] = s.in.options[plan[0].option].recruiters[0]
	}

	return out
}

// regretsNow is the regret of each candidate in the plans as they are.
func (s *searcher) regretsNow() []int {
	regrets := make([]int, len(s.plans))

	for c, plan := range s.plans {
		gain := 0
		for _, pl := range plan {
			gain += s.prefGain[pl.option]
		}

		regrets[c] = s.prefs.worst[c] + gain - s.prefs.best[c]
	}

	return regrets
}

// Once the best way is held, a reassignment does no better, and when it
// changes nothing, it says so.
func TestAReassignmentKeepsTheBest(t *testing.T) {
	t.Parallel()

	s, slots := cycleProblem(t, MinPreferences)
	require.True(t, s.reassignAmong(slots))

	s.log = s.log[:0]
	held := []holding{{0, s.plans[0][0], 1}, {1, s.plans[1][0], 5}, {2, s.plans[2][0], 6}}

	best := s.score()

	if !s.reassignAmong(held) {
		require.Empty(t, s.log)
	}

	require.Zero(t, compare(s.score(), best))
}

// Each candidate comes at their own time only, and likes best the company
// they hold: nothing would be better, and a reassignment says so, its log
// empty.
func TestAReassignmentThatCannotChangeSaysSo(t *testing.T) {
	t.Parallel()

	p := &Problem{}
	scores := [][]int{{1, 9, 9}, {9, 1, 9}, {9, 9, 1}}

	for h := range 3 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h)), MaxMeetings: 1})
		at := time.Duration(9+h) * time.Hour
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + h)), Availability: []Interval{{Start: at, End: at + time.Hour}}})
	}

	for c := range 3 {
		for h := range 3 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)

	var slots []holding

	for c := range 3 { // each meets company c, at the only time they have
		r := 3*c + c
		pl := placed{s.alone[r], s.in.options[s.alone[r]].starts[0]}
		s.set(c, []placed{pl})
		slots = append(slots, holding{c, pl, r})
	}

	s.log = s.log[:0]

	require.False(t, s.reassignAmong(slots))
	require.Empty(t, s.log)

	for c, sl := range slots {
		require.Equal(t, []placed{sl.pl}, s.plans[c])
	}
}

// Two candidates who would gain by exchanging are left to the exchanges
// (see swapChoices): a reassignment takes three or more.
func TestAReassignmentTakesThree(t *testing.T) {
	t.Parallel()

	s, slots := roundProblem(t, [][]int{{2, 1, 5}, {1, 2, 5}, {5, 5, 1}}, MinPreferences)
	require.False(t, s.reassignAmong(slots[:2]))
	require.Equal(t, []placed{slots[0].pl}, s.plans[0])
	require.Empty(t, s.log)
	require.True(t, s.reassignAmong(slots))
}

// Ada and Ben are met in the north, Cleo in the south, two hours away;
// Acme meets Ada at nine and Ben at ten, Bolt Cleo at nine, and Cleo would
// rather meet Acme. Each of her taking one of Acme's hours fits alone, but
// puts Acme in the north and the south an hour apart: the reassignment is
// not made.
func TestAReassignmentFitsAsAWhole(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 2}, {Name: "Bolt", MaxMeetings: 1}},
		Candidates: []Candidate{{Name: "Ada", Place: "North"}, {Name: "Ben", Place: "North"}, {Name: "Cleo", Place: "South"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 5}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 5},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 5}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 5},
			{Candidate: 2, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 2, Recruiter: 1, Choice: 1, Score: 9},
		},
		Travel: Travel{Journeys: []Journey{{From: "North", To: "South", Duration: 2 * time.Hour}}},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	starts := s.in.options[s.alone[0]].starts
	slots := []holding{{0, placed{s.alone[0], starts[0]}, 0}, {1, placed{s.alone[2], starts[1]}, 2}, {2, placed{s.alone[5], starts[0]}, 5}}

	for _, sl := range slots {
		s.set(sl.c, []placed{sl.pl})
	}

	s.log = s.log[:0]

	require.False(t, s.reassignAmong(slots))

	for _, sl := range slots {
		require.Equal(t, []placed{sl.pl}, s.plans[sl.c])
	}

	require.Empty(t, s.log)
}

// A candidate and an opening that may not go together cost never: more
// than any one cost of each candidate together, so that the Hungarian
// method takes it only when nothing else is left.
func TestAReassignmentAvoidsWhatCannotBe(t *testing.T) {
	t.Parallel()

	s, slots := cycleProblem(t, MinPreferences)
	options := [][]int{{s.alone[0], s.alone[1], -1}, {s.alone[3], s.alone[4], s.alone[5]}, {s.alone[6], s.alone[7], s.alone[8]}}
	cost, never := s.reassignCosts(slots, options)

	most := 0

	for i := range cost {
		for j, o := range options[i] {
			if o >= 0 {
				most = max(most, cost[i][j])
			}
		}
	}

	require.Equal(t, never, cost[0][2])
	require.Greater(t, never, len(cost)*most)
}

// Acme's interview is held by one candidate who can meet only Bolt, and
// Bolt's by another who can meet only Bolt too: Bolt would gain a meeting,
// its stand-in taking Acme's interview, which no stand-in of Bolt may
// have. There is no reassignment.
func TestAStandInTakesNoOpeningOfAnother(t *testing.T) {
	t.Parallel()

	const acme, bolt = 0, 1

	openings := []opening{{acme, 0, 1}, {bolt, 1, 1}, {bolt, 2, 1}}
	never := 100
	cost := [][]int{{never, 1, 1}, {never, 1, 1}}

	_, ok := reassignColumns(cost, never, openings, []int{acme, bolt}, []int{0, 1})
	require.False(t, ok)

	columns, ok := reassignColumns([][]int{{1, 5, 5}, {5, 1, 5}}, never, openings, []int{acme, bolt}, []int{0, 1})
	require.True(t, ok)
	require.Equal(t, []int{0, 1}, columns, "and the stand-in of Bolt at two")
}

// The same reassignment, made again and again from the same plans with as
// good ways to go as one another, gives the same plans every time: a seed
// gives the same schedule.
func TestAReassignmentIsTheSameEveryTime(t *testing.T) {
	t.Parallel()

	var first [][]placed

	for range 40 {
		s, slots := roundProblem(t, [][]int{{1, 1, 1, 1}, {1, 1, 1, 1}, {1, 1, 1, 1}, {2, 1, 1, 1}}, MinPreferences)
		require.True(t, s.reassignAmong(slots))

		if first == nil {
			first = slices.Clone(s.plans)

			continue
		}

		require.Equal(t, first, s.plans)
	}
}

// Without scores, an objective on them gives the reassignments nothing to
// weigh: none is drawn, and the moves stay what they were.
func TestNoReassignmentWithoutScores(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 2}, {Name: "Bolt", MinMeetings: 1}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MinShortfall, MaxCompleteCandidates, MinRegret, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	require.True(t, s.swapping, "the counts of meetings")
	require.NotNil(t, s.prefGain, "the objectives")
	require.False(t, s.reassigning)
}

// The companies set no most: everyone would rather meet Acme, and only the
// stand-ins keep each company at one meeting.
func TestTheStandInsKeepTheCounts(t *testing.T) {
	t.Parallel()

	p := &Problem{}

	for h := range 3 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h))})
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + h))})
	}

	for c := range 3 {
		for h, score := range []int{1, 5, 9} {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: score})
		}
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)

	var slots []holding

	for c := range 3 { // a meets Acme at nine, b Bolt at ten, c Core at eleven
		r := 3*c + c
		pl := placed{s.alone[r], c}
		s.set(c, []placed{pl})
		slots = append(slots, holding{c, pl, r})
	}

	s.log = s.log[:0]

	s.reassignAmong(slots)

	counts := map[int]int{}
	for _, plan := range s.plans {
		for _, pl := range plan {
			counts[s.in.options[pl.option].recruiters[0]]++
		}
	}

	require.Equal(t, map[int]int{0: 1, 1: 1, 2: 1}, counts)
}

// Interviews of an hour on a grid of twenty minutes: the free times a
// recruiter is offered for are an hour apart, from each other and from the
// interviews freed, so that two candidates never meet it at once.
func TestTheFreeTimesStandApart(t *testing.T) {
	t.Parallel()

	p := &Problem{}
	scores := [][]int{{2, 1, 9}, {9, 2, 1}, {1, 9, 2}}

	for h := range 3 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h)), MaxMeetings: 1})
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + h))})
	}

	p.Recruiters = append(p.Recruiters, Recruiter{Name: "Desk"})

	for c := range 3 {
		for h := range 3 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: 3, Duration: 20 * time.Minute}) // a grid of twenty minutes

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	length := s.in.options[s.alone[0]].length
	require.Equal(t, 3, length, "three steps of the grid")

	var slots []holding

	for c := range 3 {
		r := 3*c + c
		pl := placed{s.alone[r], 3 * c}
		s.set(c, []placed{pl})
		slots = append(slots, holding{c, pl, r})
	}

	for _, sl := range slots {
		s.set(sl.c, nil)
	}

	openings, _, _ := s.reassignOpenings(slots)

	for i, a := range openings {
		for _, b := range openings[i+1:] {
			if a.h == b.h {
				require.False(t, a.start-length < b.start && b.start < a.start+length, "%v and %v overlap", a, b)
			}
		}
	}
}

// A reassignment empties the plans of its candidates on the way: the last
// plans they held stay what they were, and, the reassignment undone, are
// whole plans, never one without the interview it frees.
func TestAReassignmentKeepsTheLastPlansHeld(t *testing.T) {
	t.Parallel()

	s, slots := cycleProblem(t, MinPreferences)
	desk := []placed{{s.alone[2], 2}}
	s.lastHeld[0] = slices.Clone(desk)
	s.lastHeld[1] = nil

	require.True(t, s.reassignAmong(slots))
	require.Equal(t, desk, s.lastHeld[0])
	require.Empty(t, s.lastHeld[1])

	s, slots = otherInterviewsProblem(t)
	require.True(t, s.reassignAmong(slots))

	s.undo()

	for c := range 3 {
		require.NotEqual(t, 1, len(s.lastHeld[c]), "%d: a plan without its choice: %v", c, s.lastHeld[c])
	}
}

// Only one interview of each candidate, and only those as long as the
// first, take part in a reassignment.
func TestWhatAReassignmentTakes(t *testing.T) {
	t.Parallel()

	s := swapProblem(t, 2*time.Hour)
	starts := s.in.options[s.alone[0]].starts
	ada, ada2 := holding{0, placed{s.alone[0], starts[0]}, 0}, holding{0, placed{s.alone[1], starts[1]}, 1}
	ben := holding{1, placed{s.alone[3], starts[1]}, 3}

	require.Equal(t, []holding{ada}, s.reassignable([]holding{ada, ada2, ben}), "Ada once, Ben's two hours apart")
	require.Equal(t, []holding{ben}, s.reassignable([]holding{ben, ada}))
	require.Empty(t, s.reassignable(nil))
}

// The openings of a reassignment are the interviews freed and the times
// their recruiters have free, each once: a recruiter at a time it holds an
// interview freed is not offered again as free.
func TestTheOpeningsOfAReassignment(t *testing.T) {
	t.Parallel()

	s, slots := cycleProblem(t, MinPreferences)
	for _, sl := range slots {
		s.set(sl.c, nil)
	}

	openings, recruiters, quotas := s.reassignOpenings(slots)
	seen := map[opening]bool{}

	for _, op := range openings {
		require.False(t, seen[op], "%v twice", op)
		seen[op] = true
	}

	for _, sl := range slots {
		require.True(t, seen[opening{s.in.p.Requests[sl.r].Recruiter, sl.pl.start, 1}], "the interview of %d", sl.c)
	}

	require.Equal(t, []int{0, 1, 2}, recruiters, "in the order of the interviews freed")
	require.Equal(t, []int{2, 2, 2}, quotas, "each company has two hours free of three")
	require.Len(t, openings, 9)
}

// Ada chooses one of Acme and Bolt and one of Core and Desk, and holds Core,
// her best there: holding Bolt, her worst of the other choice, leaves her a
// regret of 4, her other interview counted.
func TestTheRegretOfACandidateWithTwoChoices(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}, {Name: "Core"}, {Name: "Desk"}},
		Candidates: []Candidate{{Name: "Ada"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 5},
			{Candidate: 0, Recruiter: 2, Choice: 2, Score: 1}, {Candidate: 0, Recruiter: 3, Choice: 2, Score: 5},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinRegret, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.set(0, []placed{{s.alone[2], 1}}) // Core at ten

	require.Equal(t, 4, s.regretHolding(0, s.alone[1]))
	require.Equal(t, 0, s.regretHolding(0, s.alone[0]))
}

// otherInterviewsProblem is the cycle of Ada, Ben and Cleo, each with an
// interview besides, with Desk, at noon, one and two.
func otherInterviewsProblem(t *testing.T) (*searcher, []holding) {
	t.Helper()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}, {Name: "Core", MaxMeetings: 1}, {Name: "Desk"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}},
	}
	scores := [][]int{{2, 1, 9}, {9, 2, 1}, {1, 9, 2}}

	for c := range 3 {
		for h := range 3 {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: scores[c][h]})
		}
	}

	for c := range 3 {
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 3})
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 15 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)

	var slots []holding

	for c := range 3 {
		r := 3*c + c
		pl := placed{s.alone[r], c}
		s.set(c, []placed{pl, {s.alone[9+c], 3 + c}})
		slots = append(slots, holding{c, pl, r})
	}

	s.log = s.log[:0]

	return s, slots
}

// Acme keeps a quarter of an hour between two interviews, and holds Ada's
// at nine and Ben's at eleven; Bolt holds Cleo's at ten, and Cleo would
// rather meet Acme. Acme is not offered at ten, too close to nine and
// eleven: Cleo meets Acme at one of its hours, and the reassignment holds.
func TestTheFreeTimesKeepTheGap(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MinGap: 15 * time.Minute}, {Name: "Bolt"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 2},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 5},
			{Candidate: 2, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 2, Recruiter: 1, Choice: 1, Score: 5},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	slots := []holding{{0, placed{s.alone[0], 0}, 0}, {1, placed{s.alone[2], 2}, 2}, {2, placed{s.alone[5], 1}, 5}}

	for _, sl := range slots {
		s.set(sl.c, []placed{sl.pl})
	}

	s.log = s.log[:0]

	for _, sl := range slots {
		s.set(sl.c, nil)
	}

	openings, _, _ := s.reassignOpenings(slots)
	require.NotContains(t, openings, opening{0, 1, 1}, "Acme at ten")

	s.undo()
	s.log = s.log[:0]

	require.True(t, s.reassignAmong(slots))
	require.Equal(t, []int{1, 0, 0}, s.companies(), "Ada meets Bolt, Ben and Cleo Acme")
	sum := 0
	for _, plan := range s.plans {
		for _, r := range s.in.options[plan[0].option].requests {
			sum += s.in.p.Requests[r].Score
		}
	}

	require.Equal(t, 2+1+1, sum)
}

// More candidates than a reassignment takes, and more free times than it
// offers: the search draws among them, and two searches of the same seed
// draw the same, each company keeping its count.
func TestTheReassignmentsOfASeed(t *testing.T) {
	t.Parallel()

	run := func() [][]placed {
		p := &Problem{}
		rnd := rand.New(rand.NewPCG(3, 9))

		for h := range 3 {
			p.Recruiters = append(p.Recruiters, Recruiter{Name: string(rune('A' + h))})
		}

		for c := range 30 {
			p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprintf("c%02d", c)})

			for h := range 3 {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1, Score: 1 + rnd.IntN(5)})
			}
		}

		o, err := p.withDefaults(Options{
			Day: []Interval{{Start: 8 * time.Hour, End: 20 * time.Hour}}, Duration: 15 * time.Minute,
			MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
		})
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		s := newSearcher(in, 7)

		for c := range 30 { // company c%3, at the c/3-th quarter of an hour
			r := 3*c + c%3
			s.set(c, []placed{{s.alone[r], c / 3}})
		}

		for range 50 {
			s.log = s.log[:0]
			s.reassign()
		}

		counts := make([]int, 3)
		for _, plan := range s.plans {
			counts[s.in.options[plan[0].option].recruiters[0]]++
		}

		require.Equal(t, []int{10, 10, 10}, counts)

		return slices.Clone(s.plans)
	}

	first, second := run(), run()
	require.Equal(t, first, second)
}

// drawAtMost keeps everything up to most, drawing nothing; past it, most
// drawn, the same for the same seed.
func TestDrawAtMost(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(1, 2))
	require.Equal(t, []int{1, 2, 3}, drawAtMost(rnd, []int{1, 2, 3}, 3))
	require.Equal(t, rand.New(rand.NewPCG(1, 2)).Uint64(), rnd.Uint64(), "nothing drawn")

	items := []int{1, 2, 3, 4, 5, 6, 7, 8}
	drawn := drawAtMost(rand.New(rand.NewPCG(4, 5)), slices.Clone(items), 3)
	require.Len(t, drawn, 3)
	require.Subset(t, items, drawn)
	require.Equal(t, drawn, drawAtMost(rand.New(rand.NewPCG(4, 5)), slices.Clone(items), 3))
}

// Acme is at two desks: the interviews held at both are Acme's, which a
// reassignment draws together.
func TestTheHeldChoicesOfADeskAreTheRecruiters(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Acme", Desks: 2}, {Name: "Bolt"}}}
	for c := range 3 {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0, Choice: 1, Score: 1}, Request{Candidate: c, Recruiter: 1, Choice: 1, Score: 2})
	}

	q, d := p.withDesks()
	require.NotNil(t, d)

	o, err := q.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(q, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	desk2 := d.copies[2][1] // b's request of Acme, at the second desk
	s.set(0, []placed{{s.alone[0], 0}})
	s.set(1, []placed{{s.alone[desk2], 0}})
	s.set(2, []placed{{s.alone[5], 1}}) // c meets Bolt

	held := s.heldChoices()
	require.Len(t, held, 2)
	require.Len(t, held[0], 2, "both desks of Acme")
	require.Len(t, held[1], 1)
}

// The search draws the reassignments, on a share of the moves of their
// own, on a problem with scores.
func TestTheSearchReassigns(t *testing.T) {
	t.Parallel()

	s, _ := cycleProblem(t, MinPreferences)

	for range 400 {
		s.log = s.log[:0]
		s.drawnApart()
	}

	require.Positive(t, s.made[reassignMove])
}

// The weights of the regrets make one candidate more at a regret outweigh
// any number fewer below it, and turn to squares where they would grow too
// large.
func TestTheWeightsOfTheRegrets(t *testing.T) {
	t.Parallel()

	s := &searcher{}
	weight := s.regretWeights(map[int]bool{0: true, 3: true, 7: true}, 4)
	require.Equal(t, map[int]int{0: 0, 3: 1, 7: 5}, weight)

	many := map[int]bool{}
	for r := range 40 {
		many[r] = true
	}

	weight = s.regretWeights(many, 30)
	require.Equal(t, 39*39, weight[39], "squares past the limit")
	require.Zero(t, weight[0])
}

// assignmentOf gives the column of each row, whose costs add up to the
// least total, as a search of every assignment finds it.
func TestTheColumnsOfAnAssignment(t *testing.T) {
	t.Parallel()

	cost := [][]int{{4, 1, 3}, {2, 0, 5}, {3, 2, 2}}
	total, columns := assignmentOf(cost)
	require.Equal(t, 5, total)
	require.Equal(t, []int{1, 0, 2}, columns)

	sum := 0
	for i, j := range columns {
		sum += cost[i][j]
	}

	require.Equal(t, total, sum)
}
