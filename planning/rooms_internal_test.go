package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// An interview announced takes a room from the others: the one it is in,
// larger than it needs or not, or one of its size when it is not told.
func TestTheRoomOfAnInterviewKeptIsCounted(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Rooms:      []Room{{Name: "Hopper", Seats: 3}, {Name: "Monet", Seats: 2}},
		Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}},
		Candidates: []Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1, With: []int{2}}},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}, Duration: 30 * time.Minute, Step: 30 * time.Minute}

	for room, want := range map[int][2]int{0: {1, 0}, 1: {1, 1}, 2: {1, 0}} {
		in, err := newInstance(p, o)
		require.NoError(t, err)

		start := &Schedule{Interviews: []Interview{{Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute, Fixed: true, Room: room}}}
		s := newSearcher(in, 0)
		s.apply(prepare(in, start))

		require.Equal(t, []int{2, 3}, s.count.need)
		require.Equal(t, want, [2]int{s.count.held[0][0], s.count.held[1][0]}, "in room %d, of those for two and for three", room)
		require.Zero(t, s.count.held[0][1], "gone at half past nine")
	}
}

// The first of two alike goes to the first room, which is the only one that
// stays open long enough for the second: the walk goes back on it. And when
// there is no way, it says that it is sure.
func TestTheWalkGoesBackOnItsChoices(t *testing.T) {
	t.Parallel()

	at := func(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }
	p := &Problem{
		Rooms:      []Room{{Name: "Hopper", Seats: 2}, {Name: "Monet", Seats: 2, Availability: []Interval{{Start: at(9, 0), End: at(10, 0)}}}},
		Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}},
		Candidates: []Candidate{{Name: "a"}, {Name: "b"}},
	}
	o := Options{Day: []Interval{{Start: at(9, 0), End: at(12, 0)}}}
	stays := func(end time.Duration) []*stay {
		return staysOf(p, []Interview{
			{Candidate: 0, Recruiters: []int{0}, Start: at(9, 0), End: at(9, 30)}, {Candidate: 1, Recruiters: []int{1}, Start: at(9, 0), End: end},
		})
	}

	two := stays(at(10, 30))
	stuck, _ := newHousing(p, o).walkDay(two)
	require.Nil(t, stuck)
	require.Equal(t, []int{2, 1}, []int{two[0].room, two[1].room})

	stuck, sure := newHousing(p, o).walkDay(stays(at(12, 30)))
	require.NotNil(t, stuck, "no room is open at noon")
	require.True(t, sure)
}

// Nine interviews at once in eight rooms, no two alike: there is no way, and
// too many to go through them all. The walk says that it is not sure.
func TestTheWalkSaysWhenItIsNotSure(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "A"}}}
	for r := range 8 {
		p.Rooms = append(p.Rooms, Room{Name: "R" + itoa(uint64(r)), Seats: 10 + r})
	}

	var interviews []Interview

	for c := range 9 {
		p.Candidates = append(p.Candidates, Candidate{Name: "c" + itoa(uint64(c))})
		interviews = append(interviews, Interview{Candidate: c, Recruiters: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour})
	}

	stuck, sure := newHousing(p, Options{Day: []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}}).walkDay(staysOf(p, interviews))
	require.NotNil(t, stuck)
	require.False(t, sure)
}

// An interview announced in a room is not sent out of it by one that is
// looking for a room.
func TestTheRepairLeavesTheAnnouncedInTheirRoom(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Rooms:      []Room{{Name: "Hopper", Seats: 3}, {Name: "Monet", Seats: 2}},
		Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}},
		Candidates: []Candidate{{Name: "a"}, {Name: "b"}},
	}
	h := newHousing(p, Options{Day: []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}})
	stays := staysOf(p, []Interview{
		{Candidate: 0, Recruiters: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour, Room: 1},
		{Candidate: 1, Recruiters: []int{1, 2}, Start: 9 * time.Hour, End: 10 * time.Hour},
	})
	require.NoError(t, h.place(stays))
	require.Len(t, h.fill(stays, nil, quickRepair), 1, "only Hopper holds three")
	require.Equal(t, 1, stays[0].room)
}
