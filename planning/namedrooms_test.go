package planning_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// requireHoused checks the rooms of the schedule one interview against each
// other, without the code that gives them.
func requireHoused(t *testing.T, p *planning.Problem, s *planning.Schedule, where string) {
	t.Helper()

	for i, a := range s.Interviews {
		require.True(t, a.Room >= 1 && a.Room <= len(p.Rooms), "%s: interview %d has a room, not %d", where, i, a.Room)

		room, people := p.Rooms[a.Room-1], len(a.Recruiters)+1
		sits := p.Recruiters[a.Recruiters[0]].Capacity > 1

		if sits {
			people = 1 + p.Recruiters[a.Recruiters[0]].Capacity
		}

		if room.Seats > 0 {
			require.LessOrEqual(t, people, room.Seats, "%s: interview %d in %s", where, i, room.Name)
		}

		if room.Availability != nil {
			inside := false
			for _, iv := range room.Availability {
				inside = inside || iv.Start <= a.Start && a.End <= iv.End
			}

			require.True(t, inside, "%s: %s is free for interview %d", where, room.Name, i)
		}

		for j, b := range s.Interviews[:i] {
			if a.Start >= b.End || b.Start >= a.End {
				continue
			}

			if sits && a.Recruiters[0] == b.Recruiters[0] && len(b.Recruiters) == 1 {
				require.Equal(t, a.Room, b.Room, "%s: interviews %d and %d are one sitting", where, i, j)

				continue
			}

			require.NotEqual(t, a.Room, b.Room, "%s: interviews %d and %d at once in %s", where, i, j, room.Name)
		}
	}
}

// Three juries of three and three interviews of two at nine, with one large
// room and one small: each goes where it fits, and never two at once.
func TestEachInterviewGetsARoomThatHoldsIt(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Rooms: []planning.Room{{Name: "Hopper", Seats: 4}, {Name: "Monet", Seats: 2}}}
	for h := range 9 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
	}

	for c := range 6 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		r := planning.Request{Candidate: c, Recruiter: c}

		if c < 3 {
			r.With = []int{6, 7}
		}

		p.Requests = append(p.Requests, r)
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: 30 * time.Minute,
		Objectives: []planning.Objective{planning.MaxMeetings},
	}

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 6, "three hours and a half of rooms for three hours")
	requireHoused(t, p, s, "two rooms")

	for _, iv := range s.Interviews {
		if len(iv.Recruiters) == 3 {
			require.Equal(t, 1, iv.Room, "a jury only fits in Hopper")
		}
	}

	// Without the large room, no jury at all; and it is told as impossible.
	p.Rooms = p.Rooms[1:]
	s = searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 3)
	require.Equal(t, []int{0, 1, 2}, s.Impossible)
	require.Equal(t, s.Impossible, s.NoRoom, "for want of a room alone")
	requireHoused(t, p, s, "one small room")
	require.True(t, s.Scores[0].Proven)
}

// Half an hour is left in each of two rooms at both ends of the morning:
// slot by slot there is a room for everybody, and none for an hour between
// the two. The schedule returned leaves somebody out rather than two in one
// room.
func TestARoomIsKeptUntilTheEnd(t *testing.T) {
	t.Parallel()

	// Hopper holds juries, Monet does not. Two juries of half an hour, at
	// nine and at half past ten, are in Hopper; two interviews of an hour,
	// at nine and at half past nine, overlap: one of them is in Hopper too.
	p := &planning.Problem{
		Rooms:      []planning.Room{{Name: "Hopper", Seats: 3}, {Name: "Monet", Seats: 2}},
		Recruiters: []planning.Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}},
	}

	at := func(from, to int) []planning.Interval {
		return []planning.Interval{{Start: clock(9, from), End: clock(9, to)}}
	}

	for c, when := range [][]planning.Interval{at(0, 30), at(60, 90), at(0, 60), at(30, 90)} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Availability: when})

		r := planning.Request{Candidate: c, Recruiter: 0, With: []int{1}, Duration: 30 * time.Minute}
		if c >= 2 {
			r = planning.Request{Candidate: c, Recruiter: c, Duration: time.Hour}
		}

		p.Requests = append(p.Requests, r)
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 30)}}, Duration: 30 * time.Minute,
		Objectives: []planning.Objective{planning.MaxMeetings}, MaxGap: planning.Gap{Duration: planning.NoLimit},
	}

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 3, "one has to stay out")
	requireHoused(t, p, s, "three of four")

	all := &planning.Schedule{Step: 30 * time.Minute}
	for c, r := range p.Requests {
		iv := planning.Interview{Candidate: c, Recruiters: append([]int{r.Recruiter}, r.With...), Requests: []int{c}, Start: p.Candidates[c].Availability[0].Start}
		iv.End = iv.Start + r.Duration
		all.Interviews = append(all.Interviews, iv)
	}

	require.ErrorContains(t, planning.Check(p, o, all), "no room at 10:00 for 3 people, with those")

	// To start from it, one is left out and told, and the others have a room.
	cleaned, err := planning.Clean(p, o, all)
	require.NoError(t, err)
	require.Len(t, cleaned.Schedule.Interviews, 3)
	requireHoused(t, p, cleaned.Schedule, "to start from")
	require.Len(t, cleaned.Dropped, 1)
	require.Contains(t, cleaned.Dropped[0].Reason, "no room is left for it")

	p.Rooms[1].Seats = 3
	require.NoError(t, planning.Check(p, o, all), "with two rooms that hold a jury")
}

// What Check says of the rooms of a schedule given.
func TestTheRoomsOfAScheduleGiven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Rooms: []planning.Room{
			{Name: "Hopper", Seats: 3, Availability: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}},
			{Name: "Monet", Seats: 2}, {Name: "Yard"},
		},
		Recruiters: []planning.Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0, With: []int{1}}, {Candidate: 1, Recruiter: 2}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: 30 * time.Minute}

	check := func(jury, single, at int) error {
		return planning.Check(p, o, &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0}, Start: clock(9, at), End: clock(9, at+30), Room: jury},
			{Candidate: 1, Recruiters: []int{2}, Requests: []int{1}, Start: clock(9, at), End: clock(9, at+30), Room: single},
		}})
	}

	require.NoError(t, check(1, 2, 0))
	require.NoError(t, check(3, 0, 60), "one is found for the second")
	require.NoError(t, check(0, 0, 0))
	require.ErrorContains(t, check(2, 1, 0), "3 people in room Monet at 09:00, which holds 2")
	require.ErrorContains(t, check(1, 2, 60), "room Hopper cannot be used at 10:00")
	require.ErrorContains(t, check(3, 3, 0), "two interviews in room Yard at 09:00")
	require.ErrorContains(t, check(4, 2, 0), "a room that is not there")
	require.ErrorContains(t, check(1, -1, 0), "a room that is not there")

	p.Rooms = nil
	require.ErrorContains(t, check(0, 1, 0), "a room that is not there")
}

// The rooms that make no sense are refused.
func TestTheRoomsAreChecked(t *testing.T) {
	t.Parallel()

	for want, rooms := range map[string][]planning.Room{
		"room 2 has no name":             {{Name: "Hopper"}, {}},
		"two rooms are named Hopper":     {{Name: "Hopper"}, {Name: "Hopper"}},
		"a negative number of seats":     {{Name: "Hopper", Seats: -1}},
		"room Hopper: ":                  {{Name: "Hopper", Availability: []planning.Interval{{Start: clock(10, 0), End: clock(9, 0)}}}},
		"either counted (Options.Rooms)": {{Name: "Hopper"}},
	} {
		p, o := hall(t, 2, 0)
		p.Rooms = rooms

		if want == "either counted (Options.Rooms)" {
			o.Rooms = 1
		}

		_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 10})
		require.ErrorContains(t, err, want)
	}
}

// A recruiter stays in one room when nothing drives them out of it, and an
// interview announced in a room stays there.
func TestPeopleKeepTheirRoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Rooms: []planning.Room{{Name: "R1"}, {Name: "R2"}, {Name: "R3"}}}
	for h := range 3 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
	}

	for c := range 9 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c % 3})
	}

	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: 30 * time.Minute}

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 9)

	in := map[int]int{} // [recruiter]: their room

	for _, iv := range s.Interviews {
		if in[iv.Recruiters[0]] == 0 {
			in[iv.Recruiters[0]] = iv.Room
		}

		require.Equal(t, in[iv.Recruiters[0]], iv.Room, "%s stays in one room", p.Recruiters[iv.Recruiters[0]].Name)
	}

	// Announced: the first interview, moved to another room by hand.
	start := &planning.Schedule{Interviews: []planning.Interview{s.Interviews[0]}}
	start.Interviews[0].Fixed = true
	start.Interviews[0].Room = start.Interviews[0].Room%3 + 1

	again, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 500, Workers: 1, Start: start})
	require.NoError(t, err)
	require.Len(t, again.Interviews, 9)
	requireHoused(t, p, again, "from an announced one")

	for _, iv := range again.Interviews {
		if iv.Fixed {
			require.Equal(t, start.Interviews[0].Room, iv.Room)
		}
	}

	// Not announced, a schedule given keeps its rooms all the same when the
	// interviews stay: nobody is moved for nothing.
	for i := range s.Interviews {
		s.Interviews[i].Room = s.Interviews[i].Room%3 + 1
	}

	kept, err := planning.Clean(p, o, s)
	require.NoError(t, err)
	require.Equal(t, s.Interviews, kept.Schedule.Interviews)
}

// Against the exhaustive search, on days too short for everybody and rooms
// of all sizes and hours: every interview has its room, what is said proven
// is the best there is, the bounds are not beaten, and the best is nearly
// always found.
func TestTheRoomsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried := 0, 0

	for seed := range planning.DeepSeeds(t, 300) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 87))
		p, o := tightProblem(rnd)
		o.Rooms = 0

		for r := range 1 + rnd.IntN(3) {
			room := planning.Room{Name: string(rune('X' + r)), Seats: []int{0, 2, 2, 3}[rnd.IntN(4)]}
			if rnd.IntN(3) == 0 {
				room.Availability = []planning.Interval{{Start: clock(9, 30*rnd.IntN(2)), End: clock(10, 30*rnd.IntN(2))}}
			}

			p.Rooms = append(p.Rooms, room)
		}

		best := bestSchedule(t, p, o)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
		requireHoused(t, p, s, fmt.Sprint("seed ", seed))
		require.Equal(t, -1, wrongProof(s.Scores, best.values), "seed %d: %v against %v", seed, s.Scores, best.values)
		require.Equal(t, -1, wrongBound(s.Scores, best.each), "seed %d: %v against %v", seed, s.Scores, best.each)

		for i, v := range best.values {
			if s.Scores[i].Value != v {
				missed++

				break
			}
		}
	}

	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
}

// Larger problems, where the lengths differ and the rooms run out: slot by
// slot there are enough of them, and yet not always one until the end. The
// schedule returned has a room for everybody all the same.
func TestTheRoomsOfLargerProblems(t *testing.T) {
	t.Parallel()

	for seed := range planning.DeepSeeds(t, 20) {
		rnd := rand.New(rand.NewPCG(seed, 88))
		p := &planning.Problem{Rooms: []planning.Room{
			{Name: "R1", Seats: 2}, {Name: "R2", Seats: 2}, {Name: "R3", Seats: 3},
			{Name: "R4", Seats: 4, Availability: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}},
		}}

		for h := range 8 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
		}

		for c := range 40 {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: "c" + string(rune('A'+c))})
			who := rnd.Perm(8)
			p.Requests = append(p.Requests, planning.Request{
				Candidate: c, Recruiter: who[0], With: who[1:][:max(0, rnd.IntN(4)-1)],
				Duration: time.Duration(1+rnd.IntN(4)) * 15 * time.Minute,
			})
		}

		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}}, Duration: 30 * time.Minute, Step: 15 * time.Minute,
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterBreaks},
		}

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 3000, Workers: 1})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
		requireHoused(t, p, s, "a larger one")
		require.Greater(t, len(s.Interviews), 15, "seed %d", seed)
	}
}

// A schedule resumed with rooms written at random, on days where they are
// scarce: whatever it would rather keep, each interview has its room in the
// end. Looking for them twice in two ways once gave none at all.
func TestAResumedScheduleHasItsRooms(t *testing.T) {
	t.Parallel()

	for seed := range planning.DeepSeeds(t, 40) {
		rnd := rand.New(rand.NewPCG(seed, 91))
		p := &planning.Problem{Rooms: []planning.Room{{Name: "R1", Seats: 2}, {Name: "R2", Seats: 2}, {Name: "R3", Seats: 3}, {Name: "R4", Seats: 4}, {Name: "R5"}}}

		for h := range 12 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
		}

		for c := range 45 {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: "c" + string(rune('A'+c))})
			who := rnd.Perm(12)
			p.Requests = append(p.Requests, planning.Request{
				Candidate: c, Recruiter: who[0], With: who[1:][:max(0, rnd.IntN(4)-1)], Duration: time.Duration(1+rnd.IntN(4)) * 15 * time.Minute,
			})
		}

		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}}, Duration: 30 * time.Minute, Step: 15 * time.Minute,
			Objectives: []planning.Objective{planning.MaxMeetings},
		}

		first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 1500, Workers: 1})
		require.NoError(t, err)

		for i := range first.Interviews { // yesterday's rooms, wrong as they are
			first.Interviews[i].Room = rnd.IntN(len(p.Rooms) + 1)
		}

		again, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1, Start: first})
		require.NoError(t, err)
		requireHoused(t, p, again, fmt.Sprint("seed ", seed))
		require.GreaterOrEqual(t, len(again.Interviews), len(first.Interviews)-1, "seed %d", seed)
	}
}

// A jury needs the large room, and nobody else does: four meetings of an
// hour fill both rooms for two hours, and the search says that a fifth never
// fits. The hours of the large room bound the juries alone.
func TestTheHoursOfTheLargeRoomAreForThoseWhoNeedIt(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Rooms: []planning.Room{{Name: "Hopper", Seats: 3}, {Name: "Monet", Seats: 2}}}
	for h := range 6 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
	}

	for c := range 5 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		r := planning.Request{Candidate: c, Recruiter: c}

		if c == 0 {
			r.With = []int{5}
		}

		p.Requests = append(p.Requests, r)
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour, Objectives: []planning.Objective{planning.MaxMeetings},
	}

	s := searchPeriod(t, p, o)
	require.Equal(t, 4, s.Scores[0].Value)
	require.Equal(t, 4, s.Scores[0].Bound)
	require.True(t, s.Scores[0].Proven)

	for c := 1; c < 5; c++ { // all juries: the large room alone, two of them
		p.Requests[c].With = []int{5}
	}

	s = searchPeriod(t, p, o)
	require.Equal(t, 2, s.Scores[0].Value)
	require.True(t, s.Scores[0].Proven)
}

// The candidates of one sitting are in one room.
func TestASittingIsInOneRoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Rooms:      []planning.Room{{Name: "Hopper"}, {Name: "Monet"}},
		Recruiters: []planning.Recruiter{{Name: "A", Capacity: 2}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}, Duration: 30 * time.Minute}

	check := func(a, b int) error {
		return planning.Check(p, o, &planning.Schedule{Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(9, 30), Room: a},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 0), End: clock(9, 30), Room: b},
		}})
	}

	require.NoError(t, check(1, 1))
	require.NoError(t, check(0, 2))
	require.ErrorContains(t, check(1, 2), "one sitting in two rooms, Monet and Hopper, at 09:00")
}

// The want of a room is told of a recruiter at several desks too.
func TestTheDesksTellTheWantOfARoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Rooms:      []planning.Room{{Name: "Booth", Seats: 1}},
		Recruiters: []planning.Recruiter{{Name: "Acme", Desks: 2}},
		Candidates: []planning.Candidate{{Name: "a"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}, Duration: 30 * time.Minute}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 100, Workers: 1})
	require.NoError(t, err)
	require.Equal(t, []int{0}, s.Impossible)
	require.Equal(t, []int{0}, s.NoRoom)
}
