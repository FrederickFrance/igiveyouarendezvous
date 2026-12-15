package planning

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// pair returns a searcher where a meets recruiter A and b meets A as well
// when shared, else B, for half an hour, everyone free from nine to eleven:
// four slots, nine, half past nine, ten and half past ten.
func pair(t *testing.T, shared bool, rooms int, order ...Precedence) *searcher {
	t.Helper()

	p := &Problem{
		Recruiters:  []Recruiter{{Name: "A"}, {Name: "B"}},
		Candidates:  []Candidate{{Name: "a"}, {Name: "b"}},
		Requests:    []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}},
		Precedences: order,
	}

	if shared {
		p.Requests[1].Recruiter = 0
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
		Duration:   30 * time.Minute,
		MaxGap:     Gap{Duration: NoLimit},
		Rooms:      rooms,
		Objectives: []Objective{MaxMeetings},
	}
	require.NoError(t, p.Validate(o))

	return gatherer(t, p, o, 1)
}

// at returns the plan of candidate c with their one interview at slot u.
func at(s *searcher, c, u int) []placed {
	return []placed{{option: s.optionsOf[c][0], start: u}}
}

// TestAnEjectedCandidateGoesBackWhereTheyWere pushes a out of half past
// nine and puts b there with the same recruiter: when a is forced back in,
// it is at half past nine, and b, in the way, goes out.
func TestAnEjectedCandidateGoesBackWhereTheyWere(t *testing.T) {
	t.Parallel()

	s := pair(t, true, 0)
	s.set(0, at(s, 0, 1))
	s.set(0, nil)
	s.set(1, at(s, 1, 1))

	require.Equal(t, []int{1}, s.eject([]int{1}), "b is in the way")
	require.Equal(t, at(s, 0, 1), s.plans[0], "a is back at half past nine")
	require.Empty(t, s.plans[1])
	require.Equal(t, 1, s.heldBack)
}

// TestAPlanHeldBackIsACopy puts a back where they were, then moves them and
// pushes them out again in a move that is undone: a is where the move found
// them. Had the plan been the very memory of where a was, pushing them out
// would have written over it, and the log with it.
func TestAPlanHeldBackIsACopy(t *testing.T) {
	t.Parallel()

	s := pair(t, true, 0)
	s.set(0, at(s, 0, 1))
	s.set(0, nil)
	s.eject(nil)
	require.Equal(t, at(s, 0, 1), s.plans[0])

	s.log = s.log[:0]
	s.set(0, at(s, 0, 3))
	s.set(0, nil)
	s.undo()

	require.Equal(t, at(s, 0, 1), s.plans[0], "the move undone")
	require.Equal(t, at(s, 0, 3), s.lastHeld[0], "the plan a held last, in the undone move")
}

// TestTheLastPlanHeldIsRemembered moves a around: what is remembered is the
// plan a held when pushed out last, kept while a is in, and an undone move
// that took a in and out again counts.
func TestTheLastPlanHeldIsRemembered(t *testing.T) {
	t.Parallel()

	s := pair(t, false, 0)
	s.set(0, at(s, 0, 0))
	s.set(0, at(s, 0, 2))
	require.Empty(t, s.lastHeld[0], "a moved, never pushed out")

	s.set(0, nil)
	require.Equal(t, at(s, 0, 2), s.lastHeld[0])

	s.set(0, at(s, 0, 3))
	require.Equal(t, at(s, 0, 2), s.lastHeld[0], "kept while a is in")

	s.set(0, nil)
	require.Equal(t, at(s, 0, 3), s.lastHeld[0])

	s.log = s.log[:0]
	s.set(0, at(s, 0, 1))
	s.undo()
	require.Empty(t, s.plans[0])
	require.Equal(t, at(s, 0, 1), s.lastHeld[0], "an undone move counts")
	require.Empty(t, s.lastHeld[1], "b never held anything")
}

// TestARoomTakenKeepsAnEjectedCandidateFromWhereTheyWere has one room: b,
// who shares no recruiter with a, holds it at half past nine, where a was.
// Eject drops only those wanting a's recruiter, so a cannot go back there.
func TestARoomTakenKeepsAnEjectedCandidateFromWhereTheyWere(t *testing.T) {
	t.Parallel()

	s := pair(t, false, 1)
	s.set(0, at(s, 0, 1))
	s.set(0, nil)
	s.set(1, at(s, 1, 1))
	require.Nil(t, s.heldPlace(0), "the room is taken at half past nine")

	s.eject([]int{1})
	require.NotEqual(t, at(s, 0, 1), s.plans[0], "a is not back at half past nine")
	require.Equal(t, at(s, 1, 1), s.plans[1], "b stays")
	require.Zero(t, s.heldBack)

	for u, n := range s.atSlot {
		require.LessOrEqual(t, n, s.rooms, "slot %d", u)
	}

	s.set(1, at(s, 1, 2))
	require.Equal(t, at(s, 0, 1), s.heldPlace(0), "with b at ten, the room is free")
}

// TestAPrecedenceKeepsAnEjectedCandidateFromWhereTheyWere has b before a:
// with b at half past nine, a cannot go back to half past nine, before b is
// done; with b at nine, they can.
func TestAPrecedenceKeepsAnEjectedCandidateFromWhereTheyWere(t *testing.T) {
	t.Parallel()

	s := pair(t, false, 0, Precedence{Before: 1, After: 0})
	s.set(0, at(s, 0, 1))
	s.set(0, nil)

	s.set(1, at(s, 1, 1))
	require.Nil(t, s.heldPlace(0), "b is not done by half past nine")

	s.set(1, at(s, 1, 0))
	require.Equal(t, at(s, 0, 1), s.heldPlace(0), "b is done by then")
}

// TestEjectedCandidatesGoBackWithinTheRules runs the moves on a crowded
// morning with fewer rooms than recruiters and an order between candidates:
// candidates are put back where they were, though most often a room or the
// order is taken there, and every schedule along the way holds.
func TestEjectedCandidatesGoBackWithinTheRules(t *testing.T) {
	t.Parallel()

	p := &Problem{}
	for h := range 5 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: fmt.Sprint("R", h+1)})
	}

	for c := range 12 {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("c", c+1)})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: c % 5}, Request{Candidate: c, Recruiter: (c + 1) % 5})
	}

	p.Precedences = []Precedence{{Before: 0, After: 1}, {Before: 2, After: 3}, {Before: 4, After: 5}}

	o := Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration: 30 * time.Minute,
		MaxGap:   Gap{Duration: NoLimit},
		Rooms:    4,
	}
	require.NoError(t, p.Validate(o))

	back := 0

	for seed := range uint64(5) {
		s := gatherer(t, p, o, seed)
		s.greedy()

		for i := range 1000 {
			s.log = s.log[:0]
			s.move()
			require.NoError(t, checkRules(p, o, standing(s)), "seed %d, move %d", seed, i)
		}

		back += s.heldBack
	}

	require.Positive(t, back, "candidates go back where they were")
}
