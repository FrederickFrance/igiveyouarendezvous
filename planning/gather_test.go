package planning

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// defences is a morning of thesis defences: two juries of two, each in its
// room for hours hours, and two supervisors with students students each.
// A student is heard for an hour by one of the juries, with their
// supervisor.
func defences(students int, hours time.Duration, objectives ...Objective) (*Problem, Options) {
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ana"}, {Name: "Bea"}, {Name: "Cal"}, {Name: "Dan"}, {Name: "Sup1"}, {Name: "Sup2"}},
		Travel:     Travel{Journeys: []Journey{{From: "A", To: "B", Duration: time.Hour}}},
	}
	sitting := []Interval{{Start: 9 * time.Hour, End: (9 + hours) * time.Hour}}

	for sup := range 2 {
		for range students {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, Candidate{Name: "S" + string(rune('a'+c)), Duration: time.Hour, Together: true})
			p.Requests = append(p.Requests,
				Request{Candidate: c, Recruiter: 4 + sup},
				Request{Candidate: c, Recruiter: 0, With: []int{1}, Choice: 1, Availability: sitting, Place: "A"},
				Request{Candidate: c, Recruiter: 2, With: []int{3}, Choice: 1, Availability: sitting, Place: "B"},
			)
		}
	}

	return p, Options{Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: objectives}
}

func gatherer(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	prep, err := prepare(in, nil)
	require.NoError(t, err)

	s, err := newSearcher(in, seed)
	require.NoError(t, err)

	s.apply(prep)

	return s
}

// standing returns the schedule of the plans of s as they stand. schedule
// gives the best one found, which only run keeps: a test driving the moves
// itself would check an empty schedule again and again.
func standing(s *searcher) *Schedule {
	s.best = s.snapshot()

	return s.schedule()
}

// placesOf returns the places where the students of each supervisor are
// heard in the plans of the searcher.
func placesOf(s *searcher) [2]map[int]bool {
	out := [2]map[int]bool{{}, {}}

	for _, plan := range s.plans {
		for _, pl := range plan {
			opt := &s.in.options[pl.option]
			for sup := range 2 {
				if slices.Contains(opt.recruiters, 4+sup) {
					out[sup][opt.place] = true
				}
			}
		}
	}

	return out
}

// Four students of each supervisor and four places before each jury: the
// construction hears the students of a supervisor before the same jury, so
// that each supervisor goes to one room. Placed one at a time where there
// is room, they would be mixed.
func TestTheStudentsOfASupervisorAreGathered(t *testing.T) {
	t.Parallel()

	p, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterPlaces)

	for seed := range uint64(20) {
		s := gatherer(t, p, o, seed)
		s.greedy()

		placed := 0
		for _, plan := range s.plans {
			placed += len(plan)
		}

		require.Equal(t, 8, placed, "seed %d", seed)

		places := placesOf(s)
		require.Len(t, places[0], 1, "seed %d: one room for the first supervisor", seed)
		require.Len(t, places[1], 1, "seed %d: one room for the second", seed)
		require.NotEqual(t, places[0], places[1], "seed %d", seed)
	}
}

// A jury has only its hours: of six students, two only are sent before the
// jury that sits two hours, the other jury has six hours.
func TestGatheringKeepsToTheHoursOfAJury(t *testing.T) {
	t.Parallel()

	p, o := defences(3, 6, MaxCompleteCandidates, MinRecruiterPlaces)
	// the first jury sits two hours only
	for i := range p.Requests {
		if p.Requests[i].Place == "A" {
			p.Requests[i].Availability = []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
		}
	}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.gather()
		require.NotNil(t, s.prefer)

		at := map[seat]int{}
		for _, st := range s.prefer {
			at[st]++
		}

		for st, n := range at {
			if s.in.trips.places[st.place] == "A" {
				require.LessOrEqual(t, n, 2, "seed %d", seed)
			}
		}

		s.gathered = true
		s.greedy()

		placed := 0
		for _, plan := range s.plans {
			placed += len(plan)
		}

		require.Equal(t, 6, placed, "seed %d: the construction still places everybody", seed)
	}
}

// Gathering is for the objective that counts the places: without it, or
// when nobody has a choice of places, it chooses nothing and draws nothing,
// so that a seed gives the schedule it gave.
func TestGatheringLeavesTheOtherProblemsAlone(t *testing.T) {
	t.Parallel()

	without, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterBreaks)
	s, twin := gatherer(t, without, o, 7), gatherer(t, without, o, 7)
	s.gather()
	require.Nil(t, s.prefer, "no objective on the places")
	require.Equal(t, twin.rnd.Uint64(), s.rnd.Uint64(), "nothing drawn")

	one, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterPlaces)
	for i := range one.Requests {
		if one.Requests[i].Place == "B" {
			one.Requests[i].Place = "A" // one room for both juries: no choice of places
		}
	}

	one.Travel = Travel{}
	s, twin = gatherer(t, one, o, 7), gatherer(t, one, o, 7)
	s.gather()
	require.Nil(t, s.prefer, "nobody has a choice of places")
	require.Equal(t, twin.rnd.Uint64(), s.rnd.Uint64(), "nothing drawn")
}

// The gathering weighs nothing: it follows the order of the objectives. A
// supervisor has a student before jury A on the first day; the two others
// may both go before jury B that same day, a second room in the day, or
// before juries C and D on the next days, two more rooms but one a day.
func TestGatheringFollowsTheOrderOfTheObjectives(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	at := func(d int, from, to time.Duration) []Interval {
		return []Interval{{Start: time.Duration(d)*day + from*time.Hour, End: time.Duration(d)*day + to*time.Hour}}
	}

	problem := func(objectives ...Objective) (*Problem, Options) {
		p := &Problem{
			Recruiters: []Recruiter{{Name: "Sup"}, {Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}},
			Candidates: []Candidate{
				{Name: "s1", Duration: time.Hour, Together: true},
				{Name: "s2", Duration: time.Hour, Together: true},
				{Name: "s3", Duration: time.Hour, Together: true},
			},
			Requests: []Request{
				{Candidate: 0, Recruiter: 0},
				{Candidate: 0, Recruiter: 1, Choice: 1, Availability: at(0, 9, 10), Place: "A"},
				{Candidate: 1, Recruiter: 0},
				{Candidate: 1, Recruiter: 2, Choice: 1, Availability: at(0, 9, 14), Place: "B"},
				{Candidate: 1, Recruiter: 3, Choice: 1, Availability: at(1, 9, 10), Place: "C"},
				{Candidate: 2, Recruiter: 0},
				{Candidate: 2, Recruiter: 2, Choice: 1, Availability: at(0, 9, 14), Place: "B"},
				{Candidate: 2, Recruiter: 4, Choice: 1, Availability: at(2, 9, 10), Place: "D"},
			},
			Travel: Travel{Default: new(time.Hour)},
		}

		return p, Options{Days: 3, Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: objectives}
	}

	rooms := func(seed uint64, objectives ...Objective) string {
		p, o := problem(objectives...)
		s := gatherer(t, p, o, seed)
		s.gather()
		require.Len(t, s.prefer, 3)

		return s.in.trips.places[s.prefer[1].place] + s.in.trips.places[s.prefer[2].place]
	}

	for seed := range uint64(10) {
		require.Equal(t, "BB", rooms(seed, MaxCompleteCandidates, MinRecruiterPlaces, MinRecruiterVisits),
			"seed %d: the places first, the fewest rooms", seed)
		require.Equal(t, "BB", rooms(seed, MaxCompleteCandidates, MinRecruiterPlaces),
			"seed %d: the places alone", seed)
		require.Equal(t, "CD", rooms(seed, MaxCompleteCandidates, MinRecruiterVisits, MinRecruiterPlaces),
			"seed %d: the visits first, no second room in a day", seed)
		require.Equal(t, "CD", rooms(seed, MaxCompleteCandidates, MinRecruiterBreaks, MinRecruiterPlaces),
			"seed %d: the breaks stand for the visits", seed)
	}
}

// A recruiter is never asked for more than their day: a supervisor who
// sits in jury A all morning does not have a student before jury B, which
// sits at the same time, however many places that would save.
func TestGatheringAsksNobodyForMoreThanTheirDay(t *testing.T) {
	t.Parallel()

	morning := []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Member"}, {Name: "A"}, {Name: "B"}, {Name: "C"}},
		Travel:     Travel{Journeys: []Journey{{From: "A", To: "B", Duration: time.Hour}}},
	}

	for range 3 { // three students fill the morning of jury A, where Member sits
		c := len(p.Candidates)
		p.Candidates = append(p.Candidates, Candidate{Name: "a" + string(rune('1'+c)), Duration: time.Hour, Together: true})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 1, With: []int{0}, Choice: 1, Availability: morning, Place: "A"})
	}

	// Member's own student: before jury B the same morning, with B's other
	// students, or before jury C in the afternoon, alone there.
	own := len(p.Candidates)
	p.Candidates = append(p.Candidates, Candidate{Name: "own", Duration: time.Hour, Together: true})
	p.Requests = append(p.Requests,
		Request{Candidate: own, Recruiter: 0},
		Request{Candidate: own, Recruiter: 2, Choice: 1, Availability: morning, Place: "B"},
		Request{Candidate: own, Recruiter: 3, Choice: 1, Availability: []Interval{{Start: 14 * time.Hour, End: 15 * time.Hour}}, Place: "A"},
	)

	other := len(p.Candidates)
	p.Candidates = append(p.Candidates, Candidate{Name: "other", Duration: time.Hour, Together: true})
	p.Requests = append(p.Requests, Request{Candidate: other, Recruiter: 2, Choice: 1, Availability: morning, Place: "B"})

	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: []Objective{MaxCompleteCandidates, MinRecruiterPlaces}}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.gather()
		require.Equal(t, "A", s.in.trips.places[s.prefer[own].place], "seed %d", seed)
	}
}

// The seats gather chose are all a candidate has until the search stalls:
// the students of a supervisor stay before one jury while the days are put
// in order, and the other jury is given back afterwards.
func TestTheSeatsAreKeptUntilTheSearchStalls(t *testing.T) {
	t.Parallel()

	p, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterPlaces)
	s := gatherer(t, p, o, 3)
	all := len(s.optionsOf[0])

	s.greedy()
	require.NotNil(t, s.every, "frozen")

	for c := range s.optionsOf {
		require.Less(t, len(s.optionsOf[c]), all, "candidate %d has the options of one seat only", c)

		for _, o := range s.optionsOf[c] {
			require.Equal(t, s.prefer[c].place, s.in.options[o].place)
		}
	}

	s.thaw()
	require.Nil(t, s.every)

	for c := range s.optionsOf {
		require.Len(t, s.optionsOf[c], all, "candidate %d has every option back", c)
	}

	s.thaw() // twice is once
	require.Len(t, s.optionsOf[0], all)
}

// The search gives the seats back when it has stopped improving with them
// for long enough, which grows with the candidates kept at a seat up to a
// stall; and at half of its moves, when it is given a number of them.
func TestTheSearchGivesTheSeatsBack(t *testing.T) {
	t.Parallel()

	p, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterPlaces)

	s := gatherer(t, p, o, 3)
	require.False(t, s.thawDue(1000000, 0, 0), "nothing is frozen yet")

	s.greedy()
	require.Equal(t, 8*thawPatience, s.thawAfter, "eight candidates are kept at a seat")

	require.False(t, s.thawDue(8*thawPatience, 0, 0), "not yet")
	require.True(t, s.thawDue(8*thawPatience+1, 0, 0), "no better schedule for long enough")
	require.False(t, s.thawDue(5000, 5000-8*thawPatience, 0), "a better schedule starts the count again")
	require.False(t, s.thawDue(100, 0, 200), "the first half of the moves")
	require.True(t, s.thawDue(101, 0, 200), "the second half")

	s.thawAfter = 10 * stallMoves
	s.freeze()
	require.Equal(t, 10*stallMoves, s.thawAfter, "freezing twice is freezing once")

	// In a search: frozen when it starts, thawed when half of its moves are
	// made, and everybody is placed.
	s = gatherer(t, p, o, 3)
	frozen := false

	s.run(t.Context(), SearchOptions{Iterations: 100}, func(s *searcher, it int) {
		if it == 0 {
			frozen = s.every != nil
		}
	})

	require.True(t, frozen, "the search starts with the seats kept")
	require.Nil(t, s.every, "and gives them back")

	placed := 0
	for _, plan := range s.best.plans {
		placed += len(plan)
	}

	require.Equal(t, 8, placed)
}

// Many candidates are kept at their seats for a stall at most.
func TestTheSeatsAreKeptForAStallAtMost(t *testing.T) {
	t.Parallel()

	// A hundred and twenty students for two juries: far too many for the
	// day, which is not the point here.
	p, o := defences(60, 9, MaxCompleteCandidates, MinRecruiterPlaces)

	s := gatherer(t, p, o, 1)
	s.gather()
	s.freeze()
	require.Equal(t, stallMoves, s.thawAfter)
}

// Who is placed already stays where they are for the gathering: it counts
// them there and chooses for the others only.
func TestGatheringKeepsThePlacedWhereTheyAre(t *testing.T) {
	t.Parallel()

	p, o := defences(2, 4, MaxCompleteCandidates, MinRecruiterPlaces)

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)

		// the first student of the first supervisor is before jury B at nine
		var held placed

		for _, o := range s.optionsOf[0] {
			if opt := &s.in.options[o]; s.in.trips.places[opt.place] == "B" {
				held = placed{o, opt.starts[0]}
			}
		}

		s.set(0, []placed{held})
		s.gather()

		require.Equal(t, "B", s.in.trips.places[s.prefer[0].place], "seed %d: kept", seed)
		require.Equal(t, "B", s.in.trips.places[s.prefer[1].place], "seed %d: the other student of the supervisor joins them", seed)
	}
}

// heldBy counts the interviews the plans of the searcher hold for candidate c.
func heldBy(s *searcher, c int) int {
	return len(s.plans[c])
}

// A candidate who meets one recruiter here and another there has no choice
// of places: both interviews take place whatever happens. They are sent
// nowhere and keep every option, while the others, who do choose their
// jury, are gathered around them.
func TestAnInterviewElsewhereIsNotAChoice(t *testing.T) {
	t.Parallel()

	p, o := defences(2, 4, MaxCompleteCandidates, MinRecruiterPlaces)
	o.MaxGap = Gap{Duration: NoLimit} // the time to go from one to the other
	p.Travel = Travel{Default: new(time.Hour)}
	p.Recruiters = append(p.Recruiters, Recruiter{Name: "Here"}, Recruiter{Name: "There"})

	// One candidate more, at the office: they meet Here there, and There at
	// the annex, the only alternative of that choice.
	c := len(p.Candidates)
	p.Candidates = append(p.Candidates, Candidate{Name: "visitor", Duration: time.Hour, Place: "office"})
	p.Requests = append(p.Requests,
		Request{Candidate: c, Recruiter: 6},
		Request{Candidate: c, Recruiter: 7, Choice: 1, Place: "annex"},
	)

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		all := len(s.optionsOf[c])

		s.greedy()
		require.NotNil(t, s.every, "seed %d: the students are sent to their juries", seed)
		require.Negative(t, s.prefer[c].place, "seed %d: the visitor is sent nowhere", seed)
		require.Len(t, s.optionsOf[c], all, "seed %d: and keeps every option", seed)
		require.Equal(t, 2, heldBy(s, c), "seed %d: both interviews take place", seed)
	}
}

// Nor is meeting one recruiter on Monday and another on Tuesday a choice of
// days, in the same room.
func TestAnInterviewAnotherDayIsNotAChoice(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	p, o := defences(2, 4, MaxCompleteCandidates, MinRecruiterPlaces)
	o.Days = 2
	o.MaxGap = Gap{Duration: NoLimit} // a night between the two
	p.Travel = Travel{Default: new(time.Hour)}
	p.Recruiters = append(p.Recruiters,
		Recruiter{Name: "Monday", Availability: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}},
		Recruiter{Name: "Tuesday", Availability: []Interval{{Start: day + 9*time.Hour, End: day + 18*time.Hour}}},
	)

	c := len(p.Candidates)
	p.Candidates = append(p.Candidates, Candidate{Name: "visitor", Duration: time.Hour, Place: "office"})
	p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 6}, Request{Candidate: c, Recruiter: 7})

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		all := len(s.optionsOf[c])

		s.greedy()
		require.NotNil(t, s.every, "seed %d", seed)
		require.Negative(t, s.prefer[c].place, "seed %d: the visitor is sent nowhere", seed)
		require.Len(t, s.optionsOf[c], all, "seed %d", seed)
		require.Equal(t, 2, heldBy(s, c), "seed %d: both interviews take place", seed)
	}
}

// A candidate who meets their supervisor at the office and one of two
// juries, each in its room, chooses a jury: being sent to one decides for
// that part only, and the interview at the office keeps its options.
func TestAChoiceOfJuryLeavesTheOtherInterviewsAlone(t *testing.T) {
	t.Parallel()

	sitting := []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ana"}, {Name: "Bea"}, {Name: "Sup1"}, {Name: "Sup2"}},
		Travel:     Travel{Default: new(time.Hour)},
	}

	for sup := range 2 {
		for range 2 {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, Candidate{Name: "S" + string(rune('a'+c)), Duration: time.Hour, Place: "office"})
			p.Requests = append(p.Requests,
				Request{Candidate: c, Recruiter: 2 + sup},
				Request{Candidate: c, Recruiter: 0, Choice: 1, Availability: sitting, Place: "A"},
				Request{Candidate: c, Recruiter: 1, Choice: 1, Availability: sitting, Place: "B"},
			)
		}
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit}, // the time to go from the office to the jury
		Objectives: []Objective{MaxCompleteCandidates, MinRecruiterPlaces},
	}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.greedy()
		require.NotNil(t, s.every, "seed %d", seed)

		for c := range p.Candidates {
			sent := s.in.trips.places[s.prefer[c].place]
			require.Contains(t, []string{"A", "B"}, sent, "seed %d: sent to a jury, not to the office", seed)

			office, jury := 0, 0

			for _, o := range s.optionsOf[c] {
				switch s.in.trips.places[s.in.options[o].place] {
				case "office":
					office++
				case sent:
					jury++
				default:
					require.Fail(t, "an option at the other jury is left", "seed %d, candidate %d", seed, c)
				}
			}

			require.Positive(t, office, "seed %d: the supervisor is still met at the office", seed)
			require.Positive(t, jury, "seed %d", seed)
			require.Equal(t, 2, heldBy(s, c), "seed %d, candidate %d: both interviews take place", seed, c)
		}
	}
}

// A place is not a room: two recruiters hear two candidates there at the
// same time. Four candidates are sent to the office, where each of two
// recruiters has two hours, though the office is open for two hours in all;
// at the annex each of them would meet somebody else, one place more each.
func TestAPlaceIsNotARoom(t *testing.T) {
	t.Parallel()

	morning := []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "X"}, {Name: "Y"}, {Name: "Z1"}, {Name: "Z2"}, {Name: "Z3"}, {Name: "Z4"}},
		Travel:     Travel{Default: new(time.Hour)},
	}

	for c := range 4 {
		p.Candidates = append(p.Candidates, Candidate{Name: "c" + string(rune('1'+c)), Duration: time.Hour})
		p.Requests = append(p.Requests,
			Request{Candidate: c, Recruiter: c / 2, Choice: 1, Availability: morning, Place: "office"},
			Request{Candidate: c, Recruiter: 2 + c, Choice: 1, Availability: morning, Place: "annex"},
		)
	}

	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: []Objective{MaxCompleteCandidates, MinRecruiterPlaces}}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.gather()
		require.Len(t, s.prefer, 4)

		for c := range 4 {
			require.Equal(t, "office", s.in.trips.places[s.prefer[c].place], "seed %d, candidate %d", seed, c)
		}
	}
}

// A jury that sits an hour on Monday and an hour on Tuesday has two hours:
// its seat is on no day in particular, and its time is counted all the
// same. One student is heard there whatever happens, with the supervisor;
// of the four others, who may also go before the jury that sits all Monday,
// one at most joins them, though the supervisor would go to one room only
// if all four did.
func TestASeatOverSeveralDaysHasItsHours(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	twice := []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}, {Start: day + 9*time.Hour, End: day + 10*time.Hour}}
	monday := []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sup"}, {Name: "Ana"}, {Name: "Bea"}},
		Candidates: []Candidate{{Name: "first", Duration: time.Hour, Together: true}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Choice: 1, Availability: twice, Place: "A"},
		},
		Travel: Travel{Default: new(time.Hour)},
	}

	for c := 1; c <= 4; c++ {
		p.Candidates = append(p.Candidates, Candidate{Name: "s" + string(rune('0'+c)), Duration: time.Hour, Together: true})
		p.Requests = append(p.Requests,
			Request{Candidate: c, Recruiter: 0},
			Request{Candidate: c, Recruiter: 1, Choice: 1, Availability: twice, Place: "A"},
			Request{Candidate: c, Recruiter: 2, Choice: 1, Availability: monday, Place: "B"},
		)
	}

	o := Options{Days: 2, Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: []Objective{MaxCompleteCandidates, MinRecruiterPlaces}}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.gather()
		require.Len(t, s.prefer, 5)
		require.Equal(t, seat{s.prefer[0].place, -1}, s.prefer[0], "seed %d: the seat of the first jury is on no day", seed)

		withThem := 0

		for c := 1; c <= 4; c++ {
			if s.prefer[c] == s.prefer[0] {
				withThem++
			}
		}

		require.LessOrEqual(t, withThem, 1, "seed %d: the second hour of the jury, and no more", seed)
	}
}

// Two candidates exchange their seats when it costs nothing. Ana has two
// hours in room A over two days and two candidates who can only be heard
// there; a third would be cheaper there than with Dan, whom nobody else
// needs, and may go there only if Ana is not asked for a third hour.
func TestAnExchangeAsksNobodyForMoreThanTheirHours(t *testing.T) {
	t.Parallel()

	const day = 24 * time.Hour

	twice := []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}, {Start: day + 9*time.Hour, End: day + 10*time.Hour}}
	monday := []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ana"}, {Name: "Bea"}, {Name: "Cid"}, {Name: "Dan"}},
		Candidates: []Candidate{
			{Name: "first", Duration: time.Hour}, {Name: "second", Duration: time.Hour}, {Name: "third", Duration: time.Hour},
			{Name: "fourth", Duration: time.Hour}, {Name: "fifth", Duration: time.Hour},
		},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Availability: twice, Place: "A"},
			{Candidate: 1, Recruiter: 0, Choice: 1, Availability: twice, Place: "A"},
			{Candidate: 2, Recruiter: 2, Choice: 1, Availability: twice, Place: "A"},
			{Candidate: 3, Recruiter: 0, Choice: 1, Availability: twice, Place: "A"},
			{Candidate: 3, Recruiter: 3, Choice: 1, Availability: monday, Place: "B"},
			{Candidate: 4, Recruiter: 2, Choice: 1, Availability: twice, Place: "A"},
			{Candidate: 4, Recruiter: 1, Choice: 1, Availability: monday, Place: "B"},
		},
		Travel: Travel{Default: new(time.Hour)},
	}

	o := Options{Days: 2, Day: []Interval{{Start: 9 * time.Hour, End: 18 * time.Hour}}, Objectives: []Objective{MaxCompleteCandidates, MinRecruiterPlaces}}

	for seed := range uint64(10) {
		s := gatherer(t, p, o, seed)
		s.gather()
		require.Len(t, s.prefer, 5)
		require.Equal(t, seat{s.prefer[0].place, -1}, s.prefer[0], "seed %d: the seat of Ana is on no day", seed)
		require.NotEqual(t, s.prefer[0], s.prefer[3], "seed %d: Ana has no third hour", seed)
		require.Equal(t, s.prefer[2], s.prefer[4], "seed %d: Cid has a second hour", seed)
	}
}
