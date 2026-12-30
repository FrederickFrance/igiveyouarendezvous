package config

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// twoTrainsByStep is a morning with two trains to the next town, the hour
// of each step written once, on the step, for each train: the trains have
// no availability of their own.
const twoTrainsByStep = `
day: 08:00-19:00
max-gap: unlimited
objectives: [priorities, recruiter-span]

one-of:
  - [[Train of 08:45, In the next town from 09:45], [Train of 10:45, In the next town from 11:45]]

recruiters:
  Us:
    min-gap: 5m
  Train of 08:45:
  Train of 10:45:
  In the next town from 09:45:
    availability: 09:45-16:30
  In the next town from 11:45:
    availability: 11:45-16:30
  Market:
    availability: 11:00-18:00

candidates:
  On the platform:
    meet: {Us: {}, Train of 08:45: {choice: train, availability: 08:30-08:40}, Train of 10:45: {choice: train, availability: 10:30-10:40}}
    together: true
    duration: 10m
    required: true
  The ride:
    meet: {Us: {}, Train of 08:45: {choice: train, availability: 08:45-09:35}, Train of 10:45: {choice: train, availability: 10:45-11:35}}
    together: true
    duration: 50m
    required: true
  Off the train:
    meet: {Us: {}, Train of 08:45: {choice: train, availability: 09:40-09:45}, Train of 10:45: {choice: train, availability: 11:40-11:45}}
    together: true
    duration: 5m
    required: true
  The market:
    meet: {Us: {}, In the next town from 09:45: {choice: there}, In the next town from 11:45: {choice: there}, Market: {}}
    together: true
    duration: 2h
`

// twoTrainsByTrain is the same morning written without times on the
// entries: each train has the hours of its three steps, and each step those
// of both trains.
const twoTrainsByTrain = `
day: 08:00-19:00
max-gap: unlimited
objectives: [priorities, recruiter-span]

one-of:
  - [[Train of 08:45, In the next town from 09:45], [Train of 10:45, In the next town from 11:45]]

recruiters:
  Us:
    min-gap: 5m
  Train of 08:45:
    availability: 08:30-08:40, 08:45-09:35, 09:40-09:45
  Train of 10:45:
    availability: 10:30-10:40, 10:45-11:35, 11:40-11:45
  In the next town from 09:45:
    availability: 09:45-16:30
  In the next town from 11:45:
    availability: 11:45-16:30
  Market:
    availability: 11:00-18:00

candidates:
  On the platform:
    meet: {Us: {}, Train of 08:45: {choice: train}, Train of 10:45: {choice: train}}
    availability: 08:30-08:40, 10:30-10:40
    together: true
    duration: 10m
    required: true
  The ride:
    meet: {Us: {}, Train of 08:45: {choice: train}, Train of 10:45: {choice: train}}
    availability: 08:45-09:35, 10:45-11:35
    together: true
    duration: 50m
    required: true
  Off the train:
    meet: {Us: {}, Train of 08:45: {choice: train}, Train of 10:45: {choice: train}}
    availability: 09:40-09:45, 11:40-11:45
    together: true
    duration: 5m
    required: true
  The market:
    meet: {Us: {}, In the next town from 09:45: {choice: there}, In the next town from 11:45: {choice: there}, Market: {}}
    together: true
    duration: 2h
`

// An entry of meet may have times of its own, every day or by date: they
// are those of its request, over the period, and of no other. Times given
// of which none is in the period stay given: the meeting is then never
// held, where one without times is held at any.
func TestAMeetingHasTimesOfItsOwn(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
from: 2027-12-14
to: 2027-12-15
day: 08:00-19:00
recruiters: {Us: , Early: , Late: , Guide: }
candidates:
  Step:
    meet: {Us: {}, Early: {choice: train, availability: 09:00-09:10}, Late: {choice: train, availability: {2027-12-15: "10:00-10:10, 11:00-11:10"}}}
    together: true
    duration: 10m
  Visit:
    meet: {Us: 1, Guide: {rank: 2, availability: {2027-12-13: 09:00-10:00}}}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Len(t, p.Requests, 5)

	at := func(day, h, m int) time.Duration {
		return time.Duration(day)*planning.DayLength + time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	}

	require.Nil(t, p.Requests[0].Availability, "Us, at any time")
	require.Equal(t, []planning.Interval{{Start: at(0, 9, 0), End: at(0, 9, 10)}, {Start: at(1, 9, 0), End: at(1, 9, 10)}},
		p.Requests[1].Availability, "every day")
	require.Equal(t, []planning.Interval{{Start: at(1, 10, 0), End: at(1, 10, 10)}, {Start: at(1, 11, 0), End: at(1, 11, 10)}},
		p.Requests[2].Availability, "by date: the second day alone")
	require.Nil(t, p.Requests[3].Availability)
	require.NotNil(t, p.Requests[4].Availability, "given, and none of it in the period: never, and not at any time")
	require.Empty(t, p.Requests[4].Availability)

	// The dates of these times are dates of the file, as those of the
	// people are.
	require.Equal(t, []string{"2027-12-13", "2027-12-15"}, f.Dates())

	// A meeting never held is one the schedule leaves, and says so.
	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 300})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Contains(t, s.Unscheduled, 4, "the guide, whose times are before the period")

	for _, iv := range s.Interviews {
		if slices.Contains(iv.Requests, 1) {
			require.Equal(t, 9*time.Hour, iv.Start%planning.DayLength, "the early train, at its hour")
		}

		if slices.Contains(iv.Requests, 2) {
			require.Contains(t, []time.Duration{at(1, 10, 0), at(1, 11, 0)}, iv.Start, "the late train, at one of its hours")
		}
	}
}

// The two ways of writing the two trains are one problem: the hours on the
// trains and on the steps, or once, on each step for each train. Either
// way the steps are at the hours of one train, all three of the same and
// with it, whatever the seed; and the day is as good, and takes the same
// train. The searches are not compared move for move: they are not the
// same search.
func TestTheTimesOfAStepAreThoseOfItsTrain(t *testing.T) {
	t.Parallel()

	hours := map[string][2]time.Duration{ // the hour of each step, by the early train and by the late one
		"On the platform": {8*time.Hour + 30*time.Minute, 10*time.Hour + 30*time.Minute},
		"The ride":        {8*time.Hour + 45*time.Minute, 10*time.Hour + 45*time.Minute},
		"Off the train":   {9*time.Hour + 40*time.Minute, 11*time.Hour + 40*time.Minute},
	}

	// plan returns the scores of the day, and the train it takes: 0 or 1.
	plan := func(file string, seed uint64) ([]planning.Score, int) {
		f, err := Parse([]byte(file))
		require.NoError(t, err)

		p, o, err := f.Problem("", "")
		require.NoError(t, err)
		require.NoError(t, p.Validate(o))

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 4000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Len(t, s.Interviews, 4, "seed %d: the three steps and the visit", seed)

		train, steps := -1, 0

		for _, iv := range s.Interviews {
			h, step := hours[p.Candidates[iv.Candidate].Name]
			if !step {
				continue
			}

			steps++

			took := slices.Index(h[:], iv.Start)
			require.GreaterOrEqual(t, took, 0, "seed %d: %s at %v, the hour of no train", seed, p.Candidates[iv.Candidate].Name, iv.Start)

			if train < 0 {
				train = took
			}

			require.Equal(t, train, took, "seed %d: the steps of one train", seed)
			require.Contains(t, iv.Recruiters, 1+took, "seed %d: with the train it is the hour of", seed)
			require.NotContains(t, iv.Recruiters, 2-took, "seed %d: and not with the other", seed)
		}

		require.Equal(t, 3, steps, "seed %d", seed)

		return s.Scores, train
	}

	for seed := range uint64(6) {
		scores, train := plan(twoTrainsByStep, seed)
		other, same := plan(twoTrainsByTrain, seed)

		require.Equal(t, other, scores, "seed %d: as good a day, written the other way", seed)
		require.Equal(t, same, train, "seed %d: and the same train", seed)
		require.Equal(t, 1, train, "seed %d: the later train, the shorter morning: the market opens at 11:00", seed)
	}
}

// What an entry of meet cannot have times for, and what its times must
// be: a team and a panel have none of their own from an entry, times by
// date need the period, and nothing after the colon is not times.
func TestTheTimesOfAMeetingAreChecked(t *testing.T) {
	t.Parallel()

	const head = "day: 08:00-19:00\nrecruiters: {Us: , Ada: , Bob: }\n"

	for file, msg := range map[string]string{
		head + "teams: {Crew: {members: [Ada, Bob]}}\ncandidates:\n  Visit:\n    meet: {Crew: {availability: 09:00-10:00}}\n":  "Crew: a team has no times of its own: give them to the candidate, or to its members",
		head + "panels: {Jury: {members: [Ada, Bob]}}\ncandidates:\n  Visit:\n    meet: {Jury: {availability: 09:00-10:00}}\n": "Jury: a panel sits at its own times, given in panels",
		head + "candidates:\n  Visit:\n    meet: {Us: {availability: {2027-12-14: 09:00-10:00}}}\n":                            "candidate Visit: Us: the availability is given by date: give the period to plan",
		head + "candidates:\n  Visit:\n    meet: {Us: {availability: }}\n":                                                     "Us: availability is when this meeting may be held, such as 08:30-08:40, or by date",
		head + "candidates:\n  Visit:\n    meet: {Us: {availability: ~}}\n":                                                    "Us: availability is when this meeting may be held",
		head + "candidates:\n  Visit:\n    meet: {Us: {}, Ada: {availability: soon}}\n":                                        `line 5: Ada: invalid time span "soon"`,
		head + "candidates:\n  Visit:\n    meet: {Us: {}, Ada: {availability: {tomorrow: 09:00-10:00}}}\n":                     "line 5: Ada: ",
		head + "candidates:\n  Visit:\n    meet: {Us: {}, Ada: {availability: 09:00-10:00, 11:00-12:00}}\n": `Ada: unknown key "11:00-12:00" (known: availability, choice, duration, rank, optional, place); ` +
			`between braces, write the time spans between quotes: "09:00-12:00, 14:00-16:00"`,
		head + "candidates:\n  Visit:\n    meet: {Us: {availability: 09:00-10:00, times: 2}}\n":                                                              `unknown key "times" (known: availability, choice, duration, rank, optional, place)`,
		head + "organisations:\n  Firm: {members: [Visit], meet: {Ada: {availability: {2027-12-14: 09:00-10:00}}}}\ncandidates:\n  Visit:\n    meet: [Us]\n": "organisation Firm: Ada: the availability is given by date: give the period to plan",
	} {
		f, err := Parse([]byte(file))
		if err == nil {
			_, _, err = f.Problem("", "")
		}

		require.ErrorContains(t, err, msg, file)
	}

	// "none" is times too: the meeting is written, and never held.
	f, err := Parse([]byte(head + "candidates:\n  Visit:\n    meet: {Us: {}, Ada: {optional: true, availability: none}}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.NotNil(t, p.Requests[1].Availability)
	require.Empty(t, p.Requests[1].Availability)

	// The meetings of an organisation have their times as those of a
	// candidate do: each delegate's copy has them.
	f, err = Parse([]byte(head + "organisations:\n  Firm: {members: [Visit, Tour], meet: {Ada: {availability: 09:00-10:00}}}\ncandidates:\n  Visit:\n    meet: [Us]\n  Tour:\n    meet: [Bob]\n"))
	require.NoError(t, err)

	p, o, err = f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	shared := 0

	for _, r := range p.Requests {
		if r.Recruiter == 1 {
			shared++

			require.Equal(t, []planning.Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}, r.Availability)
		} else {
			require.Nil(t, r.Availability)
		}
	}

	require.Equal(t, 2, shared, "one copy for each delegate")

	// By date, over a period: the times of the day that is in it, and the
	// date is one of the file's.
	f, err = Parse([]byte("from: 2027-12-14\nto: 2027-12-15\n" + head +
		"organisations:\n  Firm: {members: [Visit], meet: {Ada: {availability: {2027-12-15: 09:00-10:00}}}}\ncandidates:\n  Visit:\n    meet: [Us]\n"))
	require.NoError(t, err)
	require.Equal(t, []string{"2027-12-15"}, f.Dates())

	p, o, err = f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []planning.Interval{{Start: planning.DayLength + 9*time.Hour, End: planning.DayLength + 10*time.Hour}}, p.Requests[1].Availability)
}

// A recruiter without availability is told as such when most people have
// one, since it may be an oversight. Not one whose every meeting gives its
// own times: a train whose steps each say their hour has hours enough.
// Named once without times, in an entry, a meeting or a team, it is told
// like the others.
func TestARecruiterTimedByItsMeetingsHasHoursEnough(t *testing.T) {
	t.Parallel()

	const file = `
day: 08:00-19:00
recruiters:
  Us: {availability: 08:30-18:30}
  Museum: {availability: 10:00-12:30}
  Market: {availability: 09:00-14:00}
  Train:
  Guide:
%s
candidates:
  On the platform:
    meet: {Us: {}, Train: {availability: 08:30-08:40}}
    together: true
  The ride:
    meet: {Us: {}, Train: {availability: 08:45-09:35}}
    together: true
  The museum:
    meet: {Us: {}, Museum: {}%s}
    together: true
%s
`

	for name, c := range map[string]struct {
		top, entry, more string
		want             []string
	}{
		"each step its hour":       {"", "", "", []string{"Guide"}},
		"the guide too":            {"", ", Guide: {availability: 10:00-12:00}", "", nil},
		"once without times":       {"", ", Train: {}", "", []string{"Train", "Guide"}},
		"in a meeting":             {"", "", "  The market:\n    availability: 09:00-14:00\n    meetings: [{with: [Us, Train]}]\n", []string{"Train", "Guide"}},
		"in a team":                {"teams: {Crew: {members: [Train, Guide]}}", "", "", []string{"Train", "Guide"}},
		"in a choose":              {"", "", "  The market:\n    availability: 09:00-14:00\n    choose: {count: 1, among: [Train, Guide]}\n", []string{"Train", "Guide"}},
		"in a panel":               {"panels: [[Train, Guide]]", "", "", []string{"Train", "Guide"}},
		"in a panel with a name":   {"panels: {Jury: {members: [Train, Guide]}}", "", "", []string{"Train", "Guide"}},
		"in an organisation, free": {"organisations: {Firm: {members: [The museum], meet: [Train]}}", "", "", []string{"Train", "Guide"}},
	} {
		f, err := Parse(fmt.Appendf(nil, file, c.top, c.entry, c.more))
		require.NoError(t, err, name)
		require.Equal(t, c.want, f.WithoutAvailability(), name)
	}
}

// An anchor is how a file writes a value once: the alias of times is read
// in an entry of meet as it is for a person, and so is that of a length.
func TestAnAliasIsReadInAnEntryOfMeet(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
day: 08:00-18:00
recruiters:
  Us: {availability: &morning "09:00-10:00, 11:00-12:00", duration: &short 20m}
  Guide:
candidates:
  Visit:
    meet: {Us: {}, Guide: {availability: *morning, duration: *short}}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []planning.Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}, {Start: 11 * time.Hour, End: 12 * time.Hour}}, p.Requests[1].Availability)
	require.Equal(t, 20*time.Minute, p.Requests[1].Duration)

	// Times by date are a value like another.
	f, err = Parse([]byte(`
from: 2027-12-13
day: 08:00-18:00
recruiters:
  Us: {availability: &monday {2027-12-13: 09:00-10:00}}
  Guide:
candidates:
  Visit:
    meet: {Us: {}, Guide: {availability: *monday}}
`))
	require.NoError(t, err)

	p, o, err = f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []planning.Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}, p.Requests[1].Availability)

	// A value that is wrong is told at the line of the entry, where the
	// alias is, and not at the line of its anchor.
	for value, msg := range map[string]string{
		"{optional: *short}":     "Visit: line 7: Guide: optional is true or false",
		"{availability: *short}": `Visit: line 7: Guide: invalid time span "20m"`,
		"{choice: *nothing}":     "Visit: line 7: Guide: choice names the choice",
		"{place: *nothing}":      "Visit: line 7: Guide: place names where the candidate is met",
	} {
		_, err = Parse([]byte("day: 08:00-18:00\nrecruiters:\n  Us: {duration: &short 20m}\n  Guide: &nothing\n" +
			"candidates:\n  Visit:\n    meet: {Us: {}, Guide: " + value + "}\n"))
		require.ErrorContains(t, err, msg, value)
	}

	// The whole of an entry too: a rank, a length, or its mapping.
	f, err = Parse([]byte(`
day: 08:00-18:00
recruiters: {Us: , Guide: , Cook: , Driver: , Porter: }
candidates:
  Visit:
    meet: {Us: &first 1, Guide: *first, Cook: &entry {rank: 2, duration: 20m, availability: 14:00-15:00}, Driver: *entry, Porter: &quick 10m}
  Tour:
    meet: {Us: *quick}
`))
	require.NoError(t, err)

	p, o, err = f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, 1, p.Requests[1].Rank, "Guide")
	require.Equal(t, p.Requests[2], func() planning.Request { r := p.Requests[3]; r.Recruiter = p.Requests[2].Recruiter; return r }(), "Driver, as Cook")
	require.Equal(t, 2, p.Requests[3].Rank)
	require.Equal(t, 20*time.Minute, p.Requests[3].Duration)
	require.Equal(t, []planning.Interval{{Start: 14 * time.Hour, End: 15 * time.Hour}}, p.Requests[3].Availability)
	require.Equal(t, 10*time.Minute, p.Requests[5].Duration, "Tour, with Us")
}

// The times of a meeting count for the days a candidate has left
// (urgency) as those of the people do: who meets somebody on one date only
// can only come on that date. One of the alternatives of a choice is
// enough, each on the dates of its own times; a guest is not needed; and
// the meetings of an organisation count for it the same way.
func TestTheTimesOfAMeetingCountForTheDaysLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
from: 2027-12-13
to: 2027-12-15
day: 08:00-18:00
recruiters:
  R: {availability: 09:00-12:00}
  S:
  T: {availability: {2027-12-13: 09:00-12:00, 2027-12-14: 09:00-12:00}}
organisations:
  Firm:
    members: [Plain]
    meet: {S: {choice: stand, availability: {2027-12-14: 10:00-11:00}}, T: {choice: stand, availability: {2027-12-14: 14:00-15:00}}}
candidates:
  One date:
    meet: {R: {availability: {2027-12-13: 09:00-10:00}}}
    availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00, 2027-12-15: 08:00-18:00}
  Plain:
    meet: [R]
    availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00}
  One of two:
    meet: {R: {choice: who, availability: {2027-12-13: 09:00-10:00}}, S: {choice: who, availability: {2027-12-15: 09:00-10:00}}}
    availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00, 2027-12-15: 08:00-18:00}
  A guest:
    meet: {R: {}, S: {optional: true, availability: {2027-12-13: 09:00-10:00}}}
    availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00, 2027-12-15: 08:00-18:00}
  Both:
    meet: {T: {availability: {2027-12-14: 09:00-10:00, 2027-12-15: 09:00-10:00}}}
  Every day:
    meet: {T: {availability: 09:00-10:00}}
  Only the meeting:
    meet: {R: {availability: {2027-12-14: 09:00-10:00}}}
  Never, or one date:
    meet: {R: {choice: who, availability: none}, S: {choice: who, availability: {2027-12-13: 09:00-10:00}}}
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	left := map[string]int{}
	for _, c := range p.Candidates {
		left[c.Name] = c.DaysLeft
	}

	require.Equal(t, map[string]int{
		"One date":           1, // the 13th, the date of the meeting, of the three the candidate has
		"Plain":              2,
		"One of two":         2, // the 13th with R, the 15th with S
		"A guest":            3, // complete without the guest
		"Both":               1, // the 14th: the recruiter is away on the 15th, the meeting on the 13th
		"Every day":          2, // times every day take no date away: those of the recruiter
		"Only the meeting":   1, // nobody is given by date, the meeting is
		"Never, or one date": 1, // times every day count too: none is never, and leaves the other alternative
	}, left)

	require.Equal(t, 1, p.Organisations[0].DaysLeft, "the 14th, the date of both alternatives of its meeting, of the two its delegate has")
}

// The times of a meeting are written as those of a person, with the same
// slips, and -check tells them the same way, of the candidate or of the
// organisation whose entry it is: a date outside the period, a date that
// is closed, a day of the week without interviews, no day at all, days off
// only. Times given every day, and dates the period holds, are no slip.
func TestDoubtsOnTheTimesOfAMeetingThatAreDropped(t *testing.T) {
	t.Parallel()

	doubts := doubtsOf(t, `
from: 2027-12-13
to: 2027-12-19
closed: [2027-12-14]
recruiters: {Us: , Guide: , Clerk: , Rose: , Night train: }
organisations:
  Acme: {members: [Fine], meet: {Rose: {availability: {2027-12-27: 09:00-10:00}}}}
candidates:
  Spaced:
    meet: {Us: {}, Night  train: {availability: {2027-12-21: 22:00-23:00}}}
  Late:
    meet: {Us: {}, Guide: {availability: {2027-12-20: 10:00-11:00, 2027-12-13: 10:00-11:00}}}
  Closed:
    meet: {Us: {}, Guide: {availability: {2027-12-14: 10:00-11:00}}}
  Weekend:
    meet: {Us: {}, Guide: {availability: {2027-12-18: 10:00-11:00}}}
  Empty:
    meet: {Us: {}, Clerk: {availability: {}}}
  Off:
    meet: {Us: {}, Clerk: {availability: {2027-12-13: none, 2027-12-15: none}}}
  Fine:
    meet: {Us: {}, Guide: {availability: {2027-12-15: 10:00-11:00}}, Clerk: {availability: 10:00-11:00}}
`)

	require.Equal(t, []string{
		"Spaced: meets Night train on Tue 2027-12-21, outside the period 2027-12-13 to 2027-12-19: the hours are read and dropped — " +
			"correct the date, or widen from and to",
		"Late: meets Guide on Mon 2027-12-20, outside the period 2027-12-13 to 2027-12-19: the hours are read and dropped — " +
			"correct the date, or widen from and to",
		"Closed: meets Guide on Tue 2027-12-14, a day with no interviews: closed lists the date — take it out of closed, " +
			"or move the hours to an open day",
		"Weekend: meets Guide on Sat 2027-12-18, a day with no interviews: weekdays is not given, so only Monday to Friday " +
			"are open — list sat in weekdays, or move the hours to an open day",
		"Empty: the availability of the meeting with Clerk is written by date and lists no day, so it is never held — " +
			"list the days it may be held, with their hours, or leave the key out when it may be held every day",
		"Off: the availability of the meeting with Clerk lists only days off, with none: by date, the days that are not listed " +
			"are days off too, so it is never held — list the days it may be held, with their hours, and leave the days off out",
		"Acme: meets Rose on Mon 2027-12-27, outside the period 2027-12-13 to 2027-12-19: the hours are read and dropped — " +
			"correct the date, or widen from and to",
	}, doubts)
}

// Whose dates the file gives: those of people, those of meetings.
func TestGivenByDate(t *testing.T) {
	t.Parallel()

	for file, want := range map[string][2]bool{
		"recruiters: {Us: }\ncandidates:\n  A: {meet: [Us]}\n":                                                                                             {false, false},
		"recruiters: {Us: {availability: {2027-12-13: 09:00-10:00}}}\ncandidates:\n  A: {meet: [Us]}\n":                                                    {true, false},
		"recruiters: {Us: }\ncandidates:\n  A: {meet: [Us], availability: {2027-12-13: 09:00-10:00}}\n":                                                    {true, false},
		"recruiters: {Us: }\ncandidates:\n  A: {meet: {Us: {availability: {2027-12-13: 09:00-10:00}}}}\n":                                                  {false, true},
		"recruiters: {Us: }\norganisations:\n  O: {members: [A], meet: {Us: {availability: {2027-12-13: 09:00-10:00}}}}\ncandidates:\n  A: {meet: [Us]}\n": {false, true},
		"recruiters: {Us: {availability: {2027-12-14: 09:00-10:00}}}\ncandidates:\n  A: {meet: {Us: {availability: {2027-12-13: 09:00-10:00}}}}\n":         {true, true},
	} {
		f, err := Parse([]byte(file))
		require.NoError(t, err, file)

		people, meetings := f.GivenByDate()
		require.Equal(t, want, [2]bool{people, meetings}, file)
	}
}

// Who the note on the people without availability names, beyond the
// recruiter of TestARecruiterTimedByItsMeetingsHasHoursEnough: a recruiter
// timed by the meeting of an organisation alone is not named, nor one whose
// name the entry writes with two spaces; a guest's entry without times
// makes them free like any other; and a candidate whose every meeting
// gives its own times has hours enough too, unless something else of
// theirs is held at any time.
func TestWhoIsToldWithoutAvailability(t *testing.T) {
	t.Parallel()

	const file = `
day: 08:00-19:00
recruiters:
  Us: {availability: 08:30-18:30}
  Museum: {availability: 10:00-12:30}
  Market: {availability: 09:00-14:00}
  Shop: {availability: 09:00-18:00}
  Night train:
  Guide:
%s
candidates:
  Zoe:
    availability: 09:00-17:00
    meet: [Us]
%s
`

	const timed = "{Museum: {availability: 10:00-11:00}, Market: {availability: 11:00-12:00}}"

	for name, c := range map[string]struct {
		top, more string
		want      []string
	}{
		"nobody meets them":       {"", "", []string{"Night train", "Guide"}},
		"an organisation, timed":  {"organisations: {Firm: {members: [Zoe], meet: {Night train: {availability: 10:00-11:00}}}}", "", []string{"Guide"}},
		"an organisation, free":   {"organisations: {Firm: {members: [Zoe], meet: [Night train]}}", "", []string{"Night train", "Guide"}},
		"two spaces in the entry": {"", "  Ann:\n    availability: 09:00-17:00\n    meet: {Night  train: {availability: 10:00-11:00}}\n", []string{"Guide"}},
		"a guest without times": {
			"", "  Ann:\n    availability: 09:00-17:00\n    meet: {Us: {}, Night train: {availability: 10:00-11:00}}\n" +
				"  Bob:\n    availability: 09:00-17:00\n    meet: {Us: {}, Night train: {optional: true}}\n",
			[]string{"Night train", "Guide"},
		},
		"a candidate, every meeting timed": {"", "  Ann:\n    meet: " + timed + "\n", []string{"Night train", "Guide"}},
		"a candidate, one meeting free": {
			"", "  Ann:\n    meet: {Museum: {availability: 10:00-11:00}, Market: {}}\n",
			[]string{"Night train", "Guide", "Ann"},
		},
		"a candidate, timed, and a meeting": {
			"", "  Ann:\n    meet: " + timed + "\n    meetings: [{with: [Us, Shop]}]\n",
			[]string{"Night train", "Guide", "Ann"},
		},
		"a candidate, timed, who chooses": {
			"", "  Ann:\n    meet: " + timed + "\n    choose: {count: 1, among: [Us, Shop]}\n",
			[]string{"Night train", "Guide", "Ann"},
		},
		"a candidate, timed, a delegate": {
			"organisations: {Firm: {members: [Ann], meet: [Shop]}}", "  Ann:\n    meet: " + timed + "\n",
			[]string{"Night train", "Guide", "Ann"},
		},
		"a delegate written with two spaces": {
			"organisations: {Firm: {members: [Ann  Lee], meet: [Shop]}}", "  Ann Lee:\n    meet: " + timed + "\n",
			[]string{"Night train", "Guide", "Ann Lee"},
		},
	} {
		f, err := Parse(fmt.Appendf(nil, file, c.top, c.more))
		require.NoError(t, err, name)
		require.Equal(t, c.want, f.WithoutAvailability(), name)
	}

	// The note is for an oversight: it comes when those without are fewer
	// than those who gave theirs. A train timed by its steps is neither.
	// Here two are without and one gave theirs, so nothing is told; the two
	// trains counted with those who gave theirs, it would be.
	f, err := Parse([]byte(`
day: 08:00-19:00
recruiters: {Us: {availability: 08:00-18:00}, Bar: , Cafe: , Early: , Late: }
candidates:
  Step:
    together: true
    meet: {Us: {}, Early: {choice: train, availability: 09:00-09:10}, Late: {choice: train, availability: 10:00-10:10}, Bar: {optional: true}, Cafe: {optional: true}}
`))
	require.NoError(t, err)
	require.Nil(t, f.WithoutAvailability())
}

// A panel met by its name is told to the search by that name, one member
// or several, for a doubt to name it as the file does (see
// planning.Request.PanelName); the members of a panel written as a list,
// and anybody else, have none.
func TestAPanelMetByItsNameKeepsIt(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
day: 08:00-18:00
panels:
  Morning sitting: {members: [Ana], availability: 09:00-12:00}
  Jury: {members: [Bea, Cal], availability: 14:00-17:00}
recruiters: {Ana: , Bea: , Cal: , Dan: }
candidates:
  Zoe:
    meet: [Morning sitting, Jury, Dan]
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	names := map[string]string{}
	for _, r := range p.Requests {
		names[p.Recruiters[r.Recruiter].Name] = r.PanelName
	}

	require.Equal(t, map[string]string{"Ana": "Morning sitting", "Bea": "Jury", "Dan": ""}, names)

	// Told by -check as the file names it.
	f, err = Parse([]byte(`
day: 08:00-18:00
duration: 1h
panels:
  Morning sitting: {members: [Ana], availability: 09:00-09:45}
recruiters: {Ana: }
candidates:
  Zoe: {meet: [Morning sitting]}
  Yan: {meet: [Morning sitting]}
`))
	require.NoError(t, err)

	p, o, err = f.Problem("", "")
	require.NoError(t, err)

	var told []string
	for _, d := range p.Doubts(o) {
		told = append(told, d.String())
	}

	require.Contains(t, told, "Morning sitting (Ana): sits at times that cannot hold its meetings with Zoe and Yan: "+
		"45 min in a row at most within the hours of the day, and each lasts 1h — none is ever held")
}

// The members of a panel written as a list are named one by one in meet,
// and each entry may have its times: the one interview of the panel is
// within those of every member's entry. (A panel met by its name sits at
// its own times, and its entry takes none: see
// TestTheTimesOfAMeetingAreChecked.)
func TestTheEntriesOfTheMembersOfAPanelHaveTheirTimes(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
day: 08:00-18:00
duration: 1h
panels: [[Ed, Flo]]
recruiters: {Ed: , Flo: }
candidates:
  Zoe:
    meet: {Ed: {availability: 10:00-12:00}, Flo: {availability: 11:00-13:00}}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 300})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Len(t, s.Interviews, 1, "seed %d", seed)
		require.Equal(t, 11*time.Hour, s.Interviews[0].Start, "seed %d: the one hour both entries give", seed)
		require.ElementsMatch(t, []int{0, 1}, s.Interviews[0].Recruiters, "seed %d", seed)
	}
}

// Who limits the days a candidate has left. A choice does when all its
// alternatives are by date, and not when one of them is there every day; a
// panel met by its name is there on the dates of its sittings and of all
// its members; a team on those of the members it cannot do without, or of
// any one of them when it needs none in particular.
func TestWhoLimitsTheDaysLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
from: 2027-12-13
to: 2027-12-17
day: 08:00-18:00
panels:
  Jury: {members: [Ed, Flo], availability: {2027-12-13: 08:00-12:00, 2027-12-14: 08:00-12:00}}
  Late jury: {members: [Flo], availability: {2027-12-13: 08:00-12:00, 2027-12-14: 08:00-12:00, 2027-12-17: 08:00-12:00}}
teams:
  All: {members: [Ann, Bob]}
  With Ann: {members: [Ann, Bob], required: [Ann]}
  Any: {members: [Ann, Bob], required: []}
  Any or free: {members: [Ann, Desk], required: []}
recruiters:
  Train:
  Bus:
  Desk: {availability: 09:00-10:00}
  Ed: {availability: {2027-12-14: 08:00-18:00, 2027-12-15: 08:00-18:00}}
  Flo:
  Ann: {availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00}}
  Bob: {availability: {2027-12-14: 08:00-18:00, 2027-12-15: 08:00-18:00}}
candidates:
  A train or a bus: {meet: {Train: {choice: ride, availability: {2027-12-13: 09:00-10:00}}, Bus: {choice: ride}}}
  Two trains: {meet: {Train: {choice: ride, availability: {2027-12-13: 09:00-10:00}}, Bus: {choice: ride, availability: {2027-12-16: 09:00-10:00}}}}
  A bus and two dates:
    meet: {Train: {choice: ride, availability: {2027-12-13: 09:00-10:00}}, Bus: {choice: ride}}
    availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00}
  Jury: {meet: [Jury]}
  Late jury: {meet: [Late jury]}
  Whole team: {meet: [All]}
  Team of Ann: {meet: [With Ann]}
  Any member: {meet: [Any]}
  Any member or the desk: {meet: [Any or free]}
  Never: {meet: [Ed], availability: {2027-12-13: 08:00-18:00}}
  Every day: {meet: [Desk]}
`))
	require.NoError(t, err)

	p, _, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	left := map[string]int{}
	for _, c := range p.Candidates {
		left[c.Name] = c.DaysLeft
	}

	require.Equal(t, map[string]int{
		"A train or a bus":       0, // any day, by bus
		"Two trains":             2,
		"A bus and two dates":    2, // their own dates, the bus on both
		"Jury":                   1, // the 14th: it sits then, and Ed is there
		"Late jury":              3, // the 17th too, a date written nowhere else
		"Whole team":             1, // the 14th
		"Team of Ann":            2,
		"Any member":             3,
		"Any member or the desk": 0,
		"Never":                  0,
		"Every day":              0,
	}, left)
}

// A date the file closes, or one without interviews that day of the week,
// is no day left, whoever would be there.
func TestAClosedDateIsNoDayLeft(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`
from: 2027-12-13
to: 2027-12-19
day: 08:00-18:00
closed: [2027-12-14]
weekdays: [mon, tue, wed, thu, fri]
recruiters: {Ann: }
candidates:
  Monday, Tuesday and Sunday: {meet: [Ann], availability: {2027-12-13: 08:00-18:00, 2027-12-14: 08:00-18:00, 2027-12-19: 08:00-18:00}}
`))
	require.NoError(t, err)

	p, _, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.Equal(t, 1, p.Candidates[0].DaysLeft, "the Monday")
}
