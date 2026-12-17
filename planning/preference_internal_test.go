package planning

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTheLeastScoresOfTwinChoicesAreTheBestOnes(t *testing.T) {
	t.Parallel()

	twin := func(ch int) scoredChoice {
		return scoredChoice{key: choiceKey{0, 0, ch}, recruiters: []int{0, 1, 2, 3}, scores: []int{2, 1, 3, 1}, juries: make([]bool, 4), worst: 3, least: 1}
	}

	// The two ones and the two: 1 + 1 + 2, as CSPLib counts the best three.
	require.Equal(t, 4, leastScores([]scoredChoice{twin(1), twin(2), twin(3)}))
}

func TestAChoiceThatCannotBeHeldCountsItsWorstScore(t *testing.T) {
	t.Parallel()

	// Two choices of Ada's only: one of them goes without.
	one := func(ch int) scoredChoice {
		return scoredChoice{key: choiceKey{0, 0, ch}, recruiters: []int{0}, scores: []int{1}, juries: []bool{false}, worst: 4, least: 1}
	}
	one2 := one(2)
	one2.recruiters, one2.scores, one2.juries, one2.worst = []int{0, 1}, []int{1, 4}, []bool{false, false}, 4

	require.Equal(t, 1+4, leastScores([]scoredChoice{one(1), one2}))
	require.Equal(t, 1+4, leastScores([]scoredChoice{one(1), one(2)}))
}

func TestTheChoicesOfAMeetingTakeTheirLeastScore(t *testing.T) {
	t.Parallel()

	ch := scoredChoice{key: choiceKey{0, 1, 1}, recruiters: []int{0, 1}, scores: []int{3, 2}, juries: []bool{false, false}, worst: 3, least: 2}
	other := ch
	other.key = choiceKey{0, 2, 1}

	require.Equal(t, 4, leastScores([]scoredChoice{ch, other}))
}

// The Hungarian method against every assignment, on small random tables.
func TestTheAssignmentIsTheLeastOne(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(3, 9))

	for range 300 {
		n := 1 + rnd.IntN(4)
		m := n + rnd.IntN(3)
		cost := make([][]int, n)

		for i := range cost {
			cost[i] = make([]int, m)
			for j := range cost[i] {
				cost[i][j] = 1 + rnd.IntN(9)
				if rnd.IntN(4) == 0 {
					cost[i][j] = unassignable
				}
			}

			cost[i][rnd.IntN(m)] = 1 + rnd.IntN(9) // something for every row
		}

		require.Equal(t, everyAssignment(cost), min(assignment(cost), unassignable), "%v", cost)
	}
}

// everyAssignment is the least cost of an assignment, by trying them all;
// unassignable when every one of them takes a pair that may not go together.
func everyAssignment(cost [][]int) int {
	best := unassignable
	used := make([]bool, len(cost[0]))

	var walk func(i, total int)

	walk = func(i, total int) {
		if i == len(cost) {
			best = min(best, total)

			return
		}

		for j, c := range cost[i] {
			if !used[j] && c < unassignable {
				used[j] = true
				walk(i+1, total+c)
				used[j] = false
			}
		}
	}

	walk(0, 0)

	return best
}

func TestThePreferencesHeld(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}, {Name: "Coil"}},
		Candidates: []Candidate{{Name: "Ada"}},
	}

	for ch := 1; ch <= 2; ch++ {
		for h, sc := range []int{1, 2, 5} {
			p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: h, Choice: ch, Score: sc})
		}
	}

	pr := p.preferences()
	require.Equal(t, []int{10}, pr.worst)
	require.Equal(t, []int{3}, pr.best)
	require.Equal(t, 7, pr.most)

	held := make([]bool, len(p.Requests))
	require.Equal(t, []int{10}, p.preferencesHeld(held, pr))

	held[0], held[5] = true, true // Acme, then Coil
	require.Equal(t, []int{6}, p.preferencesHeld(held, pr))
}

// Acme alone in one choice, Acme with a jury in another: both can be held
// (see Problem.sharedChoices), and the least sum is 1 + 1, not 1 + 5.
func TestAJuryIsNotTheRecruiterAlone(t *testing.T) {
	t.Parallel()

	plain := scoredChoice{key: choiceKey{0, 0, 1}, recruiters: []int{0, 1}, scores: []int{1, 5}, juries: []bool{false, false}, worst: 5, least: 1}
	jury := scoredChoice{key: choiceKey{0, 0, 2}, recruiters: []int{0, 3}, scores: []int{1, 5}, juries: []bool{true, false}, worst: 5, least: 1}

	require.Equal(t, 2, leastScores([]scoredChoice{plain, jury}))
}
