package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// trip plans example/trip.yaml, with the friend's availability replaced by
// hers when it is not empty and the objectives by those given when there
// are any, and returns who is at each visit. The search is given a number
// of moves and no time, so that the result is the same on every machine.
func trip(t *testing.T, name, friend, hers string, objectives ...planning.Objective) map[string][]string {
	t.Helper()

	text, err := os.ReadFile(filepath.Join("..", "example", name))
	require.NoError(t, err)

	if hers != "" {
		before, after, found := strings.Cut(string(text), "\n  "+friend+":")
		require.True(t, found, "the friend of the example")

		_, rest, found := strings.Cut(after, "\n\n")
		require.True(t, found)

		text = []byte(before + "\n  " + friend + ":\n    availability: " + hers + "\n\n" + rest)
	}

	f, err := Parse(text)
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	if len(objectives) > 0 {
		o.Objectives = objectives
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 20000})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	visits := map[string][]string{}

	for _, iv := range s.Interviews {
		for _, h := range iv.Recruiters {
			visits[p.Candidates[iv.Candidate].Name] = append(visits[p.Candidates[iv.Candidate].Name], p.Recruiters[h].Name)
		}
	}

	return visits
}

// The trip of the examples invites a friend to two visits. She comes to
// both when she is free, which is what the meetings among the objectives of
// the file are for, and the visits take place without her when she is not:
// a guest never costs a visit.
//
// They were once dropped — both of them, with every hour of the two days
// free — when she was away: the search held a visit with a guest complete
// only with the guest, and the objectives the file had then, without the
// meetings, gave it nothing else to hold the visit for. The last case below
// is that file.
func TestTheTripKeepsItsVisitsWithoutTheFriend(t *testing.T) {
	t.Parallel()

	for _, example := range []struct{ file, friend, market, cathedral string }{
		{"trip.yaml", "Friend", "The Christmas market", "The cathedral"},
		{filepath.Join("fr", "trip.yaml"), "Amie", "Le marché de Noël", "La cathédrale"},
	} {
		// As the file is: she is free on the first afternoon.
		visits := trip(t, example.file, example.friend, "")
		require.Contains(t, visits[example.market], example.friend, example.file)
		require.Contains(t, visits[example.cathedral], example.friend, example.file)

		// Away for the two days, with the objectives of the file and with
		// those it had: the presence of the recruiters right after the
		// priorities, and nothing that counts a meeting.
		for _, objectives := range [][]planning.Objective{
			nil,
			{planning.MaxPriorities, planning.MinRecruiterSpan, planning.MinDayEnds},
		} {
			visits = trip(t, example.file, example.friend, "none", objectives...)
			// The family, the town it is in, and the place.
			require.Len(t, visits[example.market], 3, "%s, %v: the market, without her", example.file, objectives)
			require.Len(t, visits[example.cathedral], 3, "%s, %v: the cathedral, without her", example.file, objectives)
			require.NotContains(t, visits[example.market], example.friend)
		}
	}
}

// The trip of the examples takes its trains at their hour. A journey is a
// length and no timetable, so each train is pinned by the platform before
// it and by getting off after it, and each town is a recruiter that every
// visit of that town meets: nothing is visited in the next town before the
// train gets there or after it has left, the first day starts at the
// station the train gets in at, and nothing follows it sooner than the
// journey from the station.
func TestTheTripTakesItsTrainsAtTheirHour(t *testing.T) {
	t.Parallel()

	for _, ex := range []struct{ file, us, town, next, nextPlace, station, arrival, platform, off string }{
		{"trip.yaml", "Us", "In town", "In the next town", "Next town", "Station",
			"Off the train", "On the platform", "Off the train in the next town"},
		{filepath.Join("fr", "trip.yaml"), "Nous", "En ville", "Dans la ville voisine", "Ville voisine", "Gare",
			"Descente du train", "Sur le quai", "Descente du train dans la ville voisine"},
	} {
		text, err := os.ReadFile(filepath.Join("..", "example", ex.file))
		require.NoError(t, err)

		f, err := Parse(text)
		require.NoError(t, err)

		p, o, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err)

		index := func(name string) int {
			for h := range p.Recruiters {
				if p.Recruiters[h].Name == name {
					return h
				}
			}

			t.Fatalf("%s: no recruiter %s", ex.file, name)

			return -1
		}

		us, town, next := index(ex.us), index(ex.town), index(ex.next)

		// In the file: every visit, which is what is not required, meets the
		// town it is in, and the required steps meet the family alone or
		// the people of the hotel.
		meets := func(c, h int) bool {
			for _, r := range p.Requests {
				if r.Candidate == c && r.Recruiter == h {
					return true
				}
			}

			return false
		}

		visits := 0

		for c, cand := range p.Candidates {
			require.True(t, meets(c, us), "%s: %s is ours", ex.file, cand.Name)

			if cand.Required {
				require.False(t, meets(c, town) || meets(c, next), "%s: %s is no visit", ex.file, cand.Name)

				continue
			}

			visits++

			require.Equal(t, cand.Place == ex.nextPlace, meets(c, next), "%s: %s, in the next town or not", ex.file, cand.Name)
			require.NotEqual(t, meets(c, town), meets(c, next), "%s: %s is in one town", ex.file, cand.Name)
		}

		require.Equal(t, 5, visits, ex.file)

		// In the schedule, for several seeds.
		for seed := range uint64(4) {
			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 5000})
			require.NoError(t, err, "%s, seed %d", ex.file, seed)
			require.NoError(t, planning.Check(p, o, s))

			at := map[string]planning.Interview{}
			first := s.Interviews[0]

			for _, iv := range s.Interviews {
				at[p.Candidates[iv.Candidate].Name] = iv

				if iv.Start < first.Start {
					first = iv
				}
			}

			require.Equal(t, ex.arrival, p.Candidates[first.Candidate].Name, "%s, seed %d: the stay starts off the train", ex.file, seed)
			require.Equal(t, ex.station, p.Candidates[first.Candidate].Place)

			platform, off := at[ex.platform], at[ex.off]
			require.Equal(t, planning.DayLength+9*time.Hour+5*time.Minute, platform.Start, "%s, seed %d", ex.file, seed)
			require.Equal(t, planning.DayLength+10*time.Hour+20*time.Minute, off.Start)

			for _, iv := range s.Interviews {
				cand := p.Candidates[iv.Candidate]

				// Nothing sooner after the arrival than the tram from the
				// station: 12 minutes to the old town, 20 to the hotel.
				if iv.Candidate != first.Candidate && iv.Start < planning.DayLength {
					require.GreaterOrEqual(t, iv.Start, first.End+12*time.Minute, "%s, seed %d: %s", ex.file, seed, cand.Name)
				}

				if cand.Place == ex.nextPlace && !cand.Required {
					require.GreaterOrEqual(t, iv.Start, off.End, "%s, seed %d: %s, after the train got in", ex.file, seed, cand.Name)
					require.Less(t, iv.End, planning.DayLength+17*time.Hour, "%s, seed %d: %s, before the train home", ex.file, seed, cand.Name)
				}
			}
		}
	}
}

// The two trips, English and French, are one problem: the same lengths,
// the same windows, the same meetings, name for name in the order of the
// files. And what pins the trains is written, step by step: the place and
// the window of each, just as long as itself; the hours each town is
// there, from a train to the next; the pause of the group, which sets the
// steps five minutes apart; and the return to the hotel at night. A train
// moved in one file only, a platform without its station or a town there
// all day made a file that still planned, and said something else.
func TestTheTripPinsEveryStepInBothLanguages(t *testing.T) {
	t.Parallel()

	read := func(file string) (*planning.Problem, planning.Options) {
		text, err := os.ReadFile(filepath.Join("..", "example", file))
		require.NoError(t, err)

		f, err := Parse(text)
		require.NoError(t, err)

		p, o, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err)

		return p, o
	}

	en, eo := read("trip.yaml")
	fr, fo := read(filepath.Join("fr", "trip.yaml"))

	// One problem in two languages.
	require.Equal(t, eo.Day, fo.Day)
	require.Equal(t, eo.MinGap, fo.MinGap)
	require.Equal(t, eo.MaxGap, fo.MaxGap)
	require.Equal(t, eo.Objectives, fo.Objectives)
	require.Len(t, fr.Recruiters, len(en.Recruiters))
	require.Len(t, fr.Candidates, len(en.Candidates))
	require.Len(t, fr.Requests, len(en.Requests))

	for h, r := range en.Recruiters {
		other := fr.Recruiters[h]
		require.Equal(t, r.Duration, other.Duration, "%s, %s", r.Name, other.Name)
		require.Equal(t, r.MinGap, other.MinGap, "%s, %s", r.Name, other.Name)
		require.Equal(t, r.Availability, other.Availability, "%s, %s", r.Name, other.Name)
		require.Equal(t, places(r.Bases, true), places(other.Bases, true), "%s, %s", r.Name, other.Name)
		require.Equal(t, places(r.Bases, false), places(other.Bases, false), "%s, %s", r.Name, other.Name)
	}

	for c, cand := range en.Candidates {
		other := fr.Candidates[c]
		require.Equal(t, cand.Duration, other.Duration, "%s, %s", cand.Name, other.Name)
		require.Equal(t, cand.Required, other.Required, "%s, %s", cand.Name, other.Name)
		require.Equal(t, cand.Priority, other.Priority, "%s, %s", cand.Name, other.Name)
		require.Equal(t, cand.Availability, other.Availability, "%s, %s", cand.Name, other.Name)
		require.Equal(t, cand.Place == "", other.Place == "", "%s, %s", cand.Name, other.Name)
	}

	for i, r := range en.Requests {
		other := fr.Requests[i]
		require.Equal(t, [2]int{r.Candidate, r.Recruiter}, [2]int{other.Candidate, other.Recruiter}, "request %d", i)
		require.Equal(t, r.Optional, other.Optional, "request %d", i)
	}

	// The steps, in the English file; the French one has the same.
	day := func(d, fromH, fromM, toH, toM int) []planning.Interval {
		at := time.Duration(d) * planning.DayLength

		return []planning.Interval{{
			Start: at + time.Duration(fromH)*time.Hour + time.Duration(fromM)*time.Minute,
			End:   at + time.Duration(toH)*time.Hour + time.Duration(toM)*time.Minute,
		}}
	}

	steps := map[string]struct {
		place  string
		window []planning.Interval
	}{
		"Off the train":                  {"Station", day(0, 11, 50, 11, 55)},
		"On the platform":                {"Station", day(1, 9, 5, 9, 15)},
		"Train to the next town":         {"", day(1, 9, 20, 10, 15)},
		"Off the train in the next town": {"Next town", day(1, 10, 20, 10, 25)},
		"On the platform, to go home":    {"Next town", day(1, 16, 55, 17, 5)},
		"Train home":                     {"", day(1, 17, 10, 18, 10)},
	}

	seen := 0

	for _, cand := range en.Candidates {
		step, ok := steps[cand.Name]
		if !ok {
			continue
		}

		seen++

		require.True(t, cand.Required, cand.Name)
		require.Equal(t, step.place, cand.Place, cand.Name)
		require.Equal(t, step.window, cand.Availability, cand.Name)
		require.Equal(t, step.window[0].End-step.window[0].Start, cand.Duration, "%s: a window just as long as itself", cand.Name)
	}

	require.Equal(t, len(steps), seen)

	recruiter := func(name string) planning.Recruiter {
		for _, r := range en.Recruiters {
			if r.Name == name {
				return r
			}
		}

		t.Fatalf("no recruiter %s", name)

		return planning.Recruiter{}
	}

	require.Equal(t, 5*time.Minute, recruiter("Us").MinGap)

	// The night is at the hotel: the first day ends there, the second
	// starts from there, and the days that start or end on a train have no
	// place of the kind.
	require.Equal(t, []string{"", "Hotel"}, recruiter("Us").Bases.StartsAt)
	require.Equal(t, []string{"Hotel", ""}, recruiter("Us").Bases.EndsAt)
	require.Equal(t, append(day(0, 11, 50, 21, 0), day(1, 8, 0, 9, 5)...), recruiter("In town").Availability)
	require.Equal(t, day(1, 10, 20, 16, 55), recruiter("In the next town").Availability)

	// And the two lines are all that says so: no meeting at the hotel in
	// the evening stands in for them.
	for _, cand := range en.Candidates {
		if cand.Place == "Hotel" {
			require.Less(t, cand.Availability[len(cand.Availability)-1].End, planning.DayLength+19*time.Hour, cand.Name)
		}
	}
}

// The night at the hotel is the two lines of the family, and nothing else
// of the file: the lit streets are open until 21:00, when the day of the
// family ends, 25 min from the hotel. A schedule that keeps the family
// there until 21:00 is refused for the journey, and the same schedule is
// accepted once the two lines are taken out.
//
// The examples once kept a required meeting at the hotel in the evening
// beside the two lines: it brought the family back by itself, the lines
// took no time out of any visit, and no test of the example could tell
// whether they were read.
func TestTheTripSleepsAtTheHotelByItsTwoLines(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"trip.yaml", filepath.Join("fr", "trip.yaml")} {
		text, err := os.ReadFile(filepath.Join("..", "example", name))
		require.NoError(t, err)

		f, err := Parse(text)
		require.NoError(t, err)

		p, o, err := f.Problem(string(f.From), string(f.To))
		require.NoError(t, err)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 20000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		// The lit streets are the visit of the first day whose place opens
		// until the end of the day: the same in both languages.
		streets := -1

		for h, r := range p.Recruiters {
			if len(r.Availability) == 1 && r.Availability[0] == (planning.Interval{Start: 16*time.Hour + 30*time.Minute, End: 21 * time.Hour}) {
				streets = h
			}
		}

		require.GreaterOrEqual(t, streets, 0, name)

		late := *s
		late.Interviews = slices.Clone(s.Interviews)

		moved := false

		for i, iv := range late.Interviews {
			if slices.Contains(iv.Recruiters, streets) {
				late.Interviews[i].Start, late.Interviews[i].End = 20*time.Hour, 21*time.Hour
				moved = true
			}
		}

		require.True(t, moved, name)
		slices.SortStableFunc(late.Interviews, func(a, b planning.Interview) int { return int(a.Start - b.Start) })

		err = planning.Check(p, o, &late)
		require.ErrorContains(t, err, "ends the day at 21:00", name)
		require.ErrorContains(t, err, "less than the journey of 25m", name)

		without := *p
		without.Recruiters = slices.Clone(p.Recruiters)

		for h := range without.Recruiters {
			without.Recruiters[h].Bases = nil
		}

		require.NoError(t, planning.Check(&without, o, &late), name)
	}
}

// places tells which days start from a place (starts), or end at one,
// whatever its name in the language of the file; nil without any.
func places(b *planning.Bases, starts bool) []bool {
	if b == nil {
		return nil
	}

	names := b.EndsAt
	if starts {
		names = b.StartsAt
	}

	out := make([]bool, len(names))
	for d, name := range names {
		out[d] = name != ""
	}

	return out
}
