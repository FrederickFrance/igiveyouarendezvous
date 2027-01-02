package config_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const roomPeople = `
recruiters: {Ida: , Jules: }
candidates: {Alix: {meet: [Ida]}, Bo: {meet: [Jules]}}
`

// The rooms are how many there are, or the rooms by name: with the seats
// alone, with hours, with nothing, or as a list.
func TestTheWaysToWriteTheRooms(t *testing.T) {
	t.Parallel()

	nine, noon := 9*time.Hour, 12*time.Hour

	for text, want := range map[string]struct {
		count int
		rooms []planning.Room
	}{
		"rooms: 4":            {count: 4},
		"rooms: 0":            {},
		"rooms:":              {},
		"rooms: [Hopper, 12]": {rooms: []planning.Room{{Name: "Hopper"}, {Name: "12"}}},
		"rooms: {Hopper: 4, Yard: }": {
			rooms: []planning.Room{{Name: "Hopper", Seats: 4}, {Name: "Yard"}},
		},
		"rooms: {Hopper: {seats: 4, availability: 09:00-12:00}}": {
			rooms: []planning.Room{{Name: "Hopper", Seats: 4, Availability: []planning.Interval{{Start: nine, End: noon}}}},
		},
		"rooms: {Hopper: {availability: {2027-02-02: 09:00-12:00}}}": { // closed on the first day
			rooms: []planning.Room{{Name: "Hopper", Availability: []planning.Interval{{Start: planning.DayLength + nine, End: planning.DayLength + noon}}}},
		},
	} {
		f, err := config.Parse([]byte(text + "\n" + roomPeople))
		require.NoError(t, err, text)

		p, o, err := f.Problem("2027-02-01", "2027-02-02")
		require.NoError(t, err, text)
		require.Equal(t, want.count, o.Rooms, text)

		if strings.Contains(text, "seats: 4") { // every day
			require.Len(t, p.Rooms[0].Availability, 2)
			p.Rooms[0].Availability = p.Rooms[0].Availability[:1]
		}

		require.Equal(t, want.rooms, p.Rooms, text)
	}
}

// What the rooms refuse, told by its line.
func TestTheRoomsRefused(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"rooms: many":                               `rooms: how many there are, or their names, is expected, not "many"`,
		"rooms: {Hopper: large}":                    `how many people the room holds is expected, 1 or more, not "large"`,
		"rooms: {Hopper: 0}":                        "1 or more",
		"rooms: {Hopper: {seats: 0}}":               "a room holds 1 person or more",
		"rooms: {Hopper: {size: 4}}":                `unknown key "size" in rooms > Hopper`,
		"rooms: {Hopper: 4, hopper : 5, Hopper: 6}": "already given",
		"rooms: [{Hopper: 4}]":                      "a list holds names only",
	} {
		_, err := config.Parse([]byte(text + "\n" + roomPeople))
		require.ErrorContains(t, err, want, text)
		require.ErrorContains(t, err, "line 1", text)
	}
}

// A plan tells the room of each interview and reads it back; the table has
// a column for it.
func TestARoomGoesThroughThePlan(t *testing.T) {
	t.Parallel()

	f, err := config.Parse([]byte("rooms: {Hopper: 4, Monet: 2}\n" + roomPeople))
	require.NoError(t, err)

	p, o, err := f.Problem("2027-02-01", "")
	require.NoError(t, err)

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 200, Workers: 1})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2)

	for i := range s.Interviews { // in Hopper one after the other, or both at once
		s.Interviews[i].Fixed = i == 0
	}

	for _, fm := range []config.Format{config.YAML, config.JSON} {
		var plan bytes.Buffer
		require.NoError(t, config.WritePlan(&plan, p, s, "2027-02-01", "", fm))
		require.Contains(t, plan.String(), "room")

		back, err := config.ReadPlan(plan.Bytes(), p, false)
		require.NoError(t, err)

		for i := range s.Interviews {
			require.Equal(t, s.Interviews[i].Room, back.Schedule.Interviews[i].Room)
		}

		// A room that is not there any more is told, and another one is
		// found: the appointments stay. Without rooms by name, it is
		// nothing to the plan.
		wrong := strings.ReplaceAll(strings.ReplaceAll(plan.String(), "Hopper", "Vermeer"), "Monet", "Vermeer")
		back, err = config.ReadPlan([]byte(wrong), p, false)
		require.NoError(t, err)
		require.Empty(t, back.Rejected)
		require.Len(t, back.Rehoused, 2)
		require.Contains(t, back.Rehoused[0], ": Vermeer is not a room of the problem file any more")
		require.Len(t, back.Schedule.Interviews, 2)
		require.Zero(t, back.Schedule.Interviews[0].Room)

		bare := *p
		bare.Rooms = nil
		back, err = config.ReadPlan(plan.Bytes(), &bare, false)
		require.NoError(t, err)
		require.Zero(t, back.Schedule.Interviews[0].Room)
	}

	var table bytes.Buffer
	require.NoError(t, config.WriteCSV(&table, p, s, "2027-02-01", ','))
	require.Contains(t, table.String(), "recruiters,room,fixed")
	require.Contains(t, table.String(), ","+p.Rooms[s.Interviews[0].Room-1].Name+",yes")
}
