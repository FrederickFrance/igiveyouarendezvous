package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// stay is two days of a group that visits a museum, half an hour from its
// hotel, and a castle, an hour from it and three quarters from the museum,
// and takes a walk that has no place. Each visit lasts an hour and is open
// all day, from nine to six.
func stay() (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Us"}},
		Candidates: []planning.Candidate{
			{Name: "Museum", Place: "Museum"},
			{Name: "Castle", Place: "Castle"},
			{Name: "Walk"},
		},
		Requests: []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
		Travel: planning.Travel{Journeys: []planning.Journey{
			{From: "Hotel", To: "Museum", Duration: 30 * time.Minute},
			{From: "Hotel", To: "Castle", Duration: time.Hour},
			{From: "Museum", To: "Castle", Duration: 45 * time.Minute},
		}},
	}

	return p, planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(18, 0)}},
		Days:     2,
		Duration: time.Hour,
		Step:     15 * time.Minute,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
	}
}

// dayAt is a time of day on a day of the period.
func dayAt(day, hour, minute int) time.Duration {
	return time.Duration(day)*planning.DayLength + clock(hour, minute)
}

// only pins candidate c of the problem to the hours given, on a day.
func only(p *planning.Problem, c, day int, from, to time.Duration) {
	p.Candidates[c].Availability = []planning.Interval{{
		Start: time.Duration(day)*planning.DayLength + from, End: time.Duration(day)*planning.DayLength + to,
	}}
}

// visit is the interview of candidate c in the schedule, which holds it.
func visit(t *testing.T, s *planning.Schedule, c int) planning.Interview {
	t.Helper()

	for _, iv := range s.Interviews {
		if iv.Candidate == c {
			return iv
		}
	}

	t.Fatalf("candidate %d is not planned", c)

	return planning.Interview{}
}

// A recruiter who starts the day at a place leaves it when their day
// starts: an interview elsewhere begins no sooner than the journey. The
// museum, open from nine to ten only, is visited at nine when nothing says
// where the group wakes up, and cannot be when it wakes up at the hotel,
// half an hour away; open until half past ten, it is visited at half past
// nine. The walk has no place, and may start at nine either way.
func TestARecruiterStartsTheDayWhereTheySay(t *testing.T) {
	t.Parallel()

	p, o := stay()
	only(p, 0, 0, clock(9, 0), clock(10, 0))
	only(p, 1, 1, clock(9, 0), clock(18, 0))
	only(p, 2, 0, clock(9, 0), clock(10, 0))
	p.Recruiters[0].MinGap = 0

	so := planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1}

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.Len(t, s.Interviews, 2, "the museum or the walk at nine, and the castle")

	p.Candidates[2].Availability = nil // the walk, any time
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel"}}

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	for _, iv := range s.Interviews {
		require.NotEqual(t, 0, iv.Candidate, "the museum closes before the group can be there")
	}

	only(p, 0, 0, clock(9, 0), clock(10, 30))

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(0, 9, 30), visit(t, s, 0).Start)

	// The second day has no place to start from: the castle at nine.
	only(p, 1, 1, clock(9, 0), clock(10, 0))

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(1, 9, 0), visit(t, s, 1).Start)

	// With one, an hour away, it is out of reach before it closes.
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel", "Hotel"}}

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	for _, iv := range s.Interviews {
		require.NotEqual(t, 1, iv.Candidate)
	}

	// The walk at nine, on a day that starts from the hotel.
	only(p, 2, 0, clock(9, 0), clock(10, 0))

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(0, 9, 0), visit(t, s, 2).Start)
}

// And ends it where they say: an interview elsewhere is over by the
// journey before the end of their day. The castle, open from four, is
// visited until six when nothing says where the night is spent, until five
// when it is spent at the hotel, an hour away; and the day of the group is
// its own: back at five, the visit ends at four.
func TestARecruiterEndsTheDayWhereTheySay(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Candidates = p.Candidates[:2]
	p.Requests = p.Requests[:2]
	only(p, 0, 1, clock(9, 0), clock(18, 0))
	only(p, 1, 0, clock(16, 0), clock(18, 0))
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinCandidateDayEnds}

	so := planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1}

	p.Candidates[1].Availability[0].Start = dayAt(0, 17, 0)

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(0, 18, 0), visit(t, s, 1).End)

	p.Recruiters[0].Bases = &planning.Bases{EndsAt: []string{"Hotel"}}

	s, err = planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 1, "the castle from five to six leaves no time to be back")

	p.Candidates[1].Availability[0].Start = dayAt(0, 14, 0)
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MaxUrgency}

	late := *p
	late.Candidates = append([]planning.Candidate(nil), p.Candidates...)
	late.Candidates[1].Availability = []planning.Interval{{Start: dayAt(0, 16, 0), End: dayAt(0, 18, 0)}}

	s, err = planning.Search(t.Context(), &late, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(0, 17, 0), visit(t, s, 1).End, "the latest the journey allows")

	late.Recruiters = []planning.Recruiter{{Name: "Us", Bases: &planning.Bases{EndsAt: []string{"Hotel"}}, Availability: []planning.Interval{
		{Start: dayAt(0, 9, 0), End: dayAt(0, 17, 0)}, {Start: dayAt(1, 9, 0), End: dayAt(1, 18, 0)},
	}}}
	late.Candidates[1].Availability = []planning.Interval{{Start: dayAt(0, 15, 0), End: dayAt(0, 18, 0)}}

	s, err = planning.Search(t.Context(), &late, o, so)
	require.NoError(t, err)
	require.Equal(t, dayAt(0, 16, 0), visit(t, s, 1).End, "the day of the group ends at five")
}

// Check refuses a schedule that has the recruiter leave too late or come
// back too late, and says which journey is missing.
func TestCheckRefusesAnInterviewOutOfReachOfTheBase(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel"}, EndsAt: []string{"", "Hotel"}}

	held := func(c, day, hour, minute int) *planning.Schedule {
		s := &planning.Schedule{Interviews: []planning.Interview{{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: dayAt(day, hour, minute), End: dayAt(day, hour+1, minute),
		}}}

		for r := range p.Requests {
			if r != c {
				s.Unscheduled = append(s.Unscheduled, r)
			}
		}

		return s
	}

	require.NoError(t, planning.Check(p, o, held(0, 0, 9, 30)))
	require.EqualError(t, planning.Check(p, o, held(0, 0, 9, 15)),
		"Us starts the day at 09:00, in Hotel, and has an interview at 09:15 in Museum, 15m0s later: less than the journey of 30m0s")
	require.NoError(t, planning.Check(p, o, held(0, 0, 17, 0)), "no place to end the first day at")
	require.NoError(t, planning.Check(p, o, held(2, 0, 9, 0)), "the walk has no place")

	require.NoError(t, planning.Check(p, o, held(1, 1, 9, 0)), "no place to start the second day from")
	require.NoError(t, planning.Check(p, o, held(1, 1, 16, 0)))
	require.EqualError(t, planning.Check(p, o, held(1, 1, 16, 15)),
		"Us ends the day at 18:00, in Hotel, and has an interview until 17:15 in Castle, 45m0s earlier: less than the journey of 1h0m0s")
}

// The place a recruiter starts from is a place like the others: a journey
// has to link it to those of the visits, or the file is refused, as it is
// for two visits nothing links.
func TestAPlaceToStartFromHasToBeLinked(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Camp site"}}

	require.ErrorContains(t, p.Validate(o), "nothing links")
	require.ErrorContains(t, p.Validate(o), "Camp site")

	far := 2 * time.Hour
	p.Travel.Default = &far
	require.NoError(t, p.Validate(o))
}

// Whatever the moves, the search keeps the rule: on problems drawn at
// random, with places, journeys and recruiters who start and end their
// days somewhere, every schedule it returns passes Check, and so does
// every schedule it tells.
func TestTheSearchKeepsTheBasesOfTheRecruiters(t *testing.T) {
	t.Parallel()

	places := []string{"Hotel", "North", "South", "East", "West"}

	for seed := range uint64(30) {
		rnd := rand.New(rand.NewPCG(seed, 66))
		p := &planning.Problem{}

		for a := range places {
			for b := range a {
				p.Travel.Journeys = append(p.Travel.Journeys, planning.Journey{
					From: places[a], To: places[b], Duration: time.Duration(15*(1+rnd.IntN(4))) * time.Minute,
				})
			}
		}

		for h := range 3 {
			r := planning.Recruiter{Name: string(rune('A' + h)), Bases: &planning.Bases{}}

			for range 3 {
				r.Bases.StartsAt = append(r.Bases.StartsAt, []string{"", "Hotel", places[1+rnd.IntN(4)]}[rnd.IntN(3)])
				r.Bases.EndsAt = append(r.Bases.EndsAt, []string{"", "Hotel", places[1+rnd.IntN(4)]}[rnd.IntN(3)])
			}

			p.Recruiters = append(p.Recruiters, r)
		}

		for c := range 14 {
			cand := planning.Candidate{Name: "c" + string(rune('a'+c))}
			if rnd.IntN(5) > 0 {
				cand.Place = places[1+rnd.IntN(4)]
			}

			p.Candidates = append(p.Candidates, cand)

			for _, h := range rnd.Perm(3)[:1+rnd.IntN(2)] {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
			}
		}

		o := planning.Options{
			Day:      []planning.Interval{{Start: clock(9, 0), End: clock(12, 30)}, {Start: clock(13, 30), End: clock(18, 0)}},
			Days:     3,
			Duration: 45 * time.Minute,
			Step:     15 * time.Minute,
			MaxGap:   planning.Gap{Duration: planning.NoLimit},
		}
		require.NoError(t, p.Validate(o), "seed %d", seed)

		for _, moves := range []int{1, 50, 2000} {
			for _, workers := range []int{1, 2} {
				so := planning.SearchOptions{Seed: seed, Iterations: moves, Workers: workers}
				so.Progress = func(pr planning.Progress) {
					require.NoError(t, planning.Check(p, o, pr.Schedule), "seed %d, %d moves: told", seed, moves)
				}

				s, err := planning.Search(t.Context(), p, o, so)
				require.NoError(t, err, "seed %d", seed)
				require.NoError(t, planning.Check(p, o, s), "seed %d, %d moves, %d workers", seed, moves, workers)
				require.NotEmpty(t, s.Interviews, "seed %d", seed)
			}
		}
	}
}

// Everybody of an interview is held to where they start their day, not
// only the first of them: the museum is visited with a guide who comes
// along and wakes up at the hotel, half an hour away, when the group
// itself starts nowhere in particular. Open from nine to ten, the visit
// cannot be held; and a schedule holding it at nine is refused for the
// guide.
//
// Both were once checked on the first recruiter only, in the search and in
// Check, by a version that no test told apart.
func TestEverybodyOfAnInterviewIsHeldToTheirBase(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Guide", Bases: &planning.Bases{StartsAt: []string{"Hotel"}}})
	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1})
	p.Candidates[0].Together = true
	only(p, 0, 0, clock(9, 0), clock(10, 0))

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 3}, s.Impossible)
	require.Equal(t, []int{0, 3}, s.OutOfReach, "the journey of the guide alone forbids the visit")

	held := &planning.Schedule{
		Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0, 3}, Start: dayAt(0, 9, 0), End: dayAt(0, 10, 0),
		}},
		Unscheduled: []int{1, 2},
	}

	require.EqualError(t, planning.Check(p, o, held),
		"Guide starts the day at 09:00, in Hotel, and has an interview at 09:00 in Museum, 0s later: less than the journey of 30m0s")

	p.Recruiters[1].Bases = nil

	require.NoError(t, planning.Check(p, o, held))
}

// The day of a recruiter runs from the first hour they are there to the
// last, whatever the hours off in between: free from nine to ten and from
// two to six, they leave the hotel at nine and are back at six. The museum
// is half an hour away: a visit at half past nine has its journey, one at
// two has had the whole morning for it, and one that ends at half past
// five leaves the half hour to come back.
//
// The start of the day was once taken from the last span and its end from
// the first, by versions that no test told apart.
func TestTheDayOfARecruiterRunsFromTheirFirstHourToTheirLast(t *testing.T) {
	t.Parallel()

	for _, spans := range [][]planning.Interval{
		{{Start: clock(14, 0), End: clock(18, 0)}, {Start: clock(9, 0), End: clock(10, 0)}},
		{{Start: clock(9, 0), End: clock(10, 0)}, {Start: clock(14, 0), End: clock(18, 0)}},
	} {
		theDayRunsFromTheFirstHourToTheLast(t, spans)
	}
}

// theDayRunsFromTheFirstHourToTheLast is the test above for the hours of
// the group written in one order: the order of the spans says nothing.
func theDayRunsFromTheFirstHourToTheLast(t *testing.T, spans []planning.Interval) {
	t.Helper()

	p, o := stay()
	o.Days, o.Step = 1, 5*time.Minute
	p.Recruiters[0].Availability = spans
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel"}, EndsAt: []string{"Hotel"}}
	p.Candidates[0].Duration = 30 * time.Minute

	held := func(hour, minute int) *planning.Schedule {
		return &planning.Schedule{
			Interviews: []planning.Interview{{
				Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(hour, minute), End: clock(hour, minute+30),
			}},
			Unscheduled: []int{1, 2},
		}
	}

	require.NoError(t, planning.Check(p, o, held(9, 30)), "half an hour after the day starts, at nine")
	require.NoError(t, planning.Check(p, o, held(14, 0)), "the morning was there for the journey")
	require.NoError(t, planning.Check(p, o, held(17, 0)), "half an hour before the day ends, at six")

	// To the minute: five minutes short is short.
	require.EqualError(t, planning.Check(p, o, held(9, 25)),
		"Us starts the day at 09:00, in Hotel, and has an interview at 09:25 in Museum, 25m0s later: less than the journey of 30m0s")
	require.EqualError(t, planning.Check(p, o, held(17, 5)),
		"Us ends the day at 18:00, in Hotel, and has an interview until 17:35 in Museum, 25m0s earlier: less than the journey of 30m0s")

	// And the search plans by the same day: the museum, open from nine to
	// ten, is visited at half past nine; open from five, at five.
	for _, c := range []struct {
		from, to, start time.Duration
	}{{clock(9, 0), clock(10, 0), clock(9, 30)}, {clock(17, 0), clock(18, 0), clock(17, 0)}} {
		only(p, 0, 0, c.from, c.to)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, c.start, visit(t, s, 0).Start)
	}
}

// What a journey alone forbids is told apart from what the hours forbid
// (Schedule.OutOfReach): the museum is half an hour from the hotel the
// group wakes up at, and each case below is one visit of an hour.
//
// The program once told them apart by looking at the file, a place and a
// recruiter who starts somewhere, and was wrong both ways: hours that
// never meet were blamed on the journey, and a journey on the hours.
func TestTheScheduleTellsWhatAJourneyAloneForbids(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name       string
		change     func(p *planning.Problem)
		impossible []int
		outOfReach []int
	}{
		{name: "open from nine to ten: the journey", change: func(p *planning.Problem) {
			only(p, 0, 0, clock(9, 0), clock(10, 0))
		}, impossible: []int{0}, outOfReach: []int{0}},
		{name: "open until half past ten: possible", change: func(p *planning.Problem) {
			only(p, 0, 0, clock(9, 0), clock(10, 30))
		}},
		{name: "the group is there in the afternoon only: the hours", change: func(p *planning.Problem) {
			only(p, 0, 0, clock(9, 0), clock(10, 0))
			p.Recruiters[0].Availability = []planning.Interval{{Start: clock(14, 0), End: clock(18, 0)}}
		}, impossible: []int{0}},
		{name: "a visit at the hotel itself, in hours that never meet: the hours", change: func(p *planning.Problem) {
			p.Candidates[0].Place = "Hotel"
			only(p, 0, 0, clock(9, 0), clock(10, 0))
			p.Recruiters[0].Availability = []planning.Interval{{Start: clock(14, 0), End: clock(18, 0)}}
		}, impossible: []int{0}},
		{name: "the hotel on a day the museum is closed: the hours", change: func(p *planning.Problem) {
			only(p, 0, 1, clock(9, 0), clock(10, 0))
			p.Recruiters[0].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(18, 0)}}
		}, impossible: []int{0}},
		{name: "the group has two desks: the journey all the same", change: func(p *planning.Problem) {
			only(p, 0, 0, clock(9, 0), clock(10, 0))
			p.Recruiters[0].Desks = 2
		}, impossible: []int{0}, outOfReach: []int{0}},
		{name: "one visit for the journey, one for the hours", change: func(p *planning.Problem) {
			only(p, 0, 0, clock(9, 0), clock(10, 0))
			p.Recruiters = append(p.Recruiters, planning.Recruiter{
				Name: "Guide", Availability: []planning.Interval{{Start: clock(14, 0), End: clock(18, 0)}},
			})
			p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1})
		}, impossible: []int{0, 3}, outOfReach: []int{0}},
	} {
		p, o := stay()
		p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel", "Hotel"}}
		c.change(p)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500})
		require.NoError(t, err, c.name)
		require.NoError(t, planning.Check(p, o, s), c.name)
		require.Equal(t, c.impossible, s.Impossible, c.name)
		require.Equal(t, c.outOfReach, s.OutOfReach, c.name)
	}
}

// An interview of a schedule to start from that the journey from the hotel
// forbids is dropped, and the reason given is the journey, as Check words
// it: the visit of the museum at nine, when the group wakes up half an
// hour away. So is one that no hour can hold any more for the journey.
//
// The reason was once "not possible 09:00-10:00 any more", and for the
// second "never available together long enough any more", which sent the
// reader to hours that do meet.
func TestAStartOutOfReachOfABaseIsDroppedForTheJourney(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel"}}

	start := &planning.Schedule{
		Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: dayAt(0, 9, 0), End: dayAt(0, 10, 0),
		}},
		Unscheduled: []int{1, 2},
	}

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Equal(t, []planning.Dropped{{
		Interview: start.Interviews[0],
		Reason:    "Us starts the day at 09:00, in Hotel, and has an interview at 09:00 in Museum, 0s later: less than the journey of 30m0s",
	}}, cleaned.Dropped)

	only(p, 0, 0, clock(9, 0), clock(10, 0))

	cleaned, err = planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Len(t, cleaned.Dropped, 1)
	require.Equal(t, "Museum and Us are never available together long enough any more, "+
		"once the journey from where the day starts, or to where it ends, is counted", cleaned.Dropped[0].Reason)
}

// withBases gives the candidates of a small random problem places, half an
// hour or an hour apart, and its recruiters a place to start their day
// from and one to end it at, drawn among those and a hotel, or none.
func withBases(rnd *rand.Rand, p *planning.Problem) {
	places := []string{"Lyon", "Paris", "Nice"}

	for c := range p.Candidates {
		if rnd.IntN(4) > 0 {
			p.Candidates[c].Place = places[rnd.IntN(len(places))]
		}
	}

	p.Travel = planning.Travel{Default: new(30 * time.Minute), Journeys: []planning.Journey{{From: "Lyon", To: "Paris", Duration: time.Hour}}}
	bases := []string{"", "", "Hotel", "Lyon", "Paris", "Nice"}

	for h := range p.Recruiters {
		if rnd.IntN(3) > 0 {
			p.Recruiters[h].Bases = &planning.Bases{
				StartsAt: []string{bases[rnd.IntN(len(bases))]}, EndsAt: []string{bases[rnd.IntN(len(bases))]},
			}
		}
	}
}

// The places the recruiters start and end their days at, against the
// exhaustive search: every schedule is generated, Check filters the valid
// ones and Evaluate ranks them (see TestAgainstBruteForce). The search
// finds these optima, with what it filters before it starts, and no bound
// it gives is beaten.
//
// The small random problems of the exhaustive search never had such a
// place: the rule was compared with Check alone, on schedules the search
// had made.
func TestTheBasesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	changed := 0

	for seed := range planning.DeepSeeds(t, 40) {
		rnd := rand.New(rand.NewPCG(seed, 7))
		p, o := randomProblem(rnd)

		without := exhaustive(t, seed, p, o)

		withBases(rand.New(rand.NewPCG(seed, 66)), p)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
		s, err := search(ctx, p, o)

		cancel()

		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		best := bestSchedule(t, p, o) // not exhaustive, which keeps one result by seed: that of the problem without places
		requireBest(t, best, s.Scores, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)

		for i, sc := range s.Scores {
			if sc.Bound != 0 {
				require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
			}
		}

		if fmt.Sprint(best.values) != fmt.Sprint(without.values) {
			changed++
		}
	}

	require.Positive(t, changed, "the places change no optimum: the test tests nothing")
}

// A schedule told along the way says what a journey alone forbids as the
// schedule returned does, when it is a copy of the search's too: those of
// a replanning are, the turns going on from theirs.
func TestTheSchedulesToldSayWhatAJourneyAloneForbids(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel", "Hotel"}}
	only(p, 0, 0, clock(9, 0), clock(10, 0))

	before, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 200})
	require.NoError(t, err)
	require.Equal(t, []int{0}, before.OutOfReach)

	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinChanges, planning.MinRecruiterSpan}
	o.Previous = before

	told := 0

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
		Seed: 2, Workers: 1, Iterations: 200, Start: before,
		Progress: func(pr planning.Progress) {
			told++

			assert.Equal(t, []int{0}, pr.Schedule.OutOfReach)
		},
	})
	require.NoError(t, err)
	require.Positive(t, told, "nothing was told: the test tests nothing")
	require.Equal(t, []int{0}, s.OutOfReach)
}

// The journey is the reason given for an interview dropped only when it
// is all that forbids every request the interview holds. The museum is
// out of reach of the group, which wakes up half an hour away; the guide
// comes in the afternoon alone. A visit with both, at nine, is dropped for
// the hours: no journey counted or not would bring the guide.
func TestAnInterviewDroppedForTheHoursOfOneIsNotBlamedOnTheJourney(t *testing.T) {
	t.Parallel()

	p, o := stay()
	p.Recruiters[0].Bases = &planning.Bases{StartsAt: []string{"Hotel"}}
	p.Recruiters = append(p.Recruiters, planning.Recruiter{
		Name: "Guide", Availability: []planning.Interval{{Start: clock(14, 0), End: clock(18, 0)}},
	})
	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1})
	p.JointGroups = [][]int{{0, 1}}
	only(p, 0, 0, clock(9, 0), clock(10, 0))

	start := &planning.Schedule{
		Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0, 3}, Start: dayAt(0, 9, 0), End: dayAt(0, 10, 0),
		}},
		Unscheduled: []int{1, 2},
	}

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 1)
	require.Equal(t, "Museum and Us and Guide are never available together long enough any more", cleaned.Dropped[0].Reason)
	require.Equal(t, []int{0}, cleaned.Schedule.OutOfReach, "the visit with the group alone is out of reach, for its journey")
}
