package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// sitting returns a morning where Koro receives up to three candidates at
// once and Solo one at a time: a, b, c and d come for the same job, e for
// another, and everyone meets Koro; a meets Solo as well.
func sitting(t *testing.T) (*planning.Problem, planning.Options) {
	t.Helper()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 3}, {Name: "Solo"}},
		Candidates: []planning.Candidate{
			{Name: "a", Track: "dev"}, {Name: "b", Track: "dev"}, {Name: "c", Track: "dev"}, {Name: "d", Track: "dev"}, {Name: "e", Track: "ops"},
		},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1})

	o := planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration: 30 * time.Minute,
		Step:     15 * time.Minute,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
	}
	require.NoError(t, p.Validate(o))

	return p, o
}

// with returns the interview of candidate c with Koro from start, half an
// hour long.
func with(c int, start time.Duration) planning.Interview {
	return planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: start, End: start + 30*time.Minute}
}

// TestASittingHoldsSeveralCandidates sits a, b and c with Koro at nine, d
// after them and e, of another track, later: the schedule holds, and Solo
// meets a meanwhile.
func TestASittingHoldsSeveralCandidates(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	s := &planning.Schedule{Interviews: []planning.Interview{
		with(0, clock(9, 0)), with(1, clock(9, 0)), with(2, clock(9, 0)), with(3, clock(9, 30)), with(4, clock(10, 0)),
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{5}, Start: clock(9, 30), End: clock(10, 0)},
	}}

	require.NoError(t, planning.Check(p, o, s))
}

// TestASittingIsNoLargerThanTheCapacity sits four candidates with Koro, who
// has room for three.
func TestASittingIsNoLargerThanTheCapacity(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	s := &planning.Schedule{
		Interviews:  []planning.Interview{with(0, clock(9, 0)), with(1, clock(9, 0)), with(2, clock(9, 0)), with(3, clock(9, 0))},
		Unscheduled: []int{4, 5},
	}

	require.ErrorContains(t, planning.Check(p, o, s), "Koro receives 4 candidates at 09:00, and has room for 3")

	s.Interviews = s.Interviews[1:] // a also meets Solo: without it, they would be partly served
	s.Unscheduled = []int{0, 4, 5}
	require.NoError(t, planning.Check(p, o, s), "three is fine")
}

// TestTheCandidatesOfASittingComeAndLeaveTogether starts b a quarter of an
// hour after a: Koro would hold two sittings at once.
func TestTheCandidatesOfASittingComeAndLeaveTogether(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	s := &planning.Schedule{
		Interviews:  []planning.Interview{with(0, clock(9, 0)), with(1, clock(9, 15))},
		Unscheduled: []int{2, 3, 4, 5},
	}

	require.ErrorContains(t, planning.Check(p, o, s), "Koro has two sittings at once")
}

// TestASittingIsOfOneTrack sits a, who comes for one job, with e, who comes
// for another.
func TestASittingIsOfOneTrack(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	s := &planning.Schedule{
		Interviews:  []planning.Interview{with(0, clock(9, 0)), with(4, clock(9, 0))},
		Unscheduled: []int{1, 2, 3, 5},
	}

	require.ErrorContains(t, planning.Check(p, o, s), "Koro receives a and e together, who are not of the same track")
}

// TestWithoutACapacityARecruiterStillMeetsOneCandidateAtATime gives Solo two
// candidates at once: only Koro has a capacity.
func TestWithoutACapacityARecruiterStillMeetsOneCandidateAtATime(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: 1})
	require.NoError(t, p.Validate(o))

	s := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{1}, Requests: []int{5}, Start: clock(9, 0), End: clock(9, 30)},
			{Candidate: 1, Recruiters: []int{1}, Requests: []int{6}, Start: clock(9, 0), End: clock(9, 30)},
		},
		Unscheduled: []int{0, 1, 2, 3, 4},
	}

	require.ErrorContains(t, planning.Check(p, o, s), "Solo has two interviews at once")
}

// TestASittingTakesOneRoom has one room: three candidates sit with Koro in
// it, but Solo cannot meet anybody meanwhile.
func TestASittingTakesOneRoom(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	o.Rooms = 1

	s := &planning.Schedule{
		Interviews:  []planning.Interview{with(1, clock(9, 0)), with(2, clock(9, 0)), with(3, clock(9, 0))},
		Unscheduled: []int{0, 4, 5},
	}
	require.NoError(t, planning.Check(p, o, s), "one sitting, one room")

	s.Interviews = append(s.Interviews, with(0, clock(9, 30)),
		planning.Interview{Candidate: 0, Recruiters: []int{1}, Requests: []int{5}, Start: clock(9, 0), End: clock(9, 30)})
	s.Unscheduled = []int{4}
	require.ErrorContains(t, planning.Check(p, o, s), "2 interviews at 09:00, with 1 room")
}

// TestTheGapOfARecruiterIsBetweenSittings gives Koro a quarter of an hour
// between interviews: those of one sitting are not apart, the next sitting
// is.
func TestTheGapOfARecruiterIsBetweenSittings(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	p.Recruiters[0].MinGap = 15 * time.Minute

	s := &planning.Schedule{
		Interviews:  []planning.Interview{with(1, clock(9, 0)), with(2, clock(9, 0)), with(3, clock(9, 45))},
		Unscheduled: []int{0, 4, 5},
	}
	require.NoError(t, planning.Check(p, o, s))

	s.Interviews[2] = with(3, clock(9, 30))
	require.Error(t, planning.Check(p, o, s), "the next sitting comes too soon")
}

// TestARecruiterWithACapacitySitsAlone refuses the problems where a
// recruiter who receives several candidates at once would also sit in a
// joint interview, come as a guest, or have a capacity below nought.
func TestARecruiterWithACapacitySitsAlone(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	p.JointGroups = [][]int{{0, 1}}
	require.ErrorContains(t, p.Validate(o), "Koro receives several candidates at once: they cannot be of a joint group or of a panel")

	p, o = sitting(t)
	p.Requests[0].Optional = true
	require.ErrorContains(t, p.Validate(o), "Koro receives several candidates at once: a meeting with them cannot be")

	p, o = sitting(t)
	p.Candidates[1].Together = true
	require.ErrorContains(t, p.Validate(o), "b, who meets everybody together, cannot ask for them")

	p, o = sitting(t)
	p.Recruiters[1].Capacity = -1
	require.ErrorContains(t, p.Validate(o), "recruiter Solo: negative capacity")

	p, o = sitting(t)
	p.Recruiters[0].Capacity = 1
	p.JointGroups = [][]int{{0, 1}}
	require.NoError(t, p.Validate(o), "a capacity of one is no capacity")
}

// sitters returns a morning of slots half hours where Koro alone receives up
// to capacity candidates at once: sizes[k] candidates of track k, who each
// meet Koro once.
func sitters(t *testing.T, capacity, slots int, sizes ...int) (*planning.Problem, planning.Options) {
	t.Helper()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: capacity}}}

	for k, size := range sizes {
		for range size {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("c", c+1), Track: fmt.Sprint("track ", k)})
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		}
	}

	o := planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(9, 0) + time.Duration(slots)*30*time.Minute}},
		Duration: 30 * time.Minute,
		Step:     15 * time.Minute,
	}
	require.NoError(t, p.Validate(o))

	return p, o
}

// searched returns the schedule the search finds, checked.
func searched(t *testing.T, p *planning.Problem, o planning.Options, seed uint64) *planning.Schedule {
	t.Helper()

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 3000, Workers: 1})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	return s
}

// TestTheSearchFillsTheSittings gives Koro an hour, two sittings of three:
// six candidates are heard, where one at a time only two would be. A bound
// on the candidates that counted the hour once would stop the search at two.
func TestTheSearchFillsTheSittings(t *testing.T) {
	t.Parallel()

	for seed := range uint64(5) {
		p, o := sitters(t, 3, 2, 6)

		s := searched(t, p, o, seed)
		require.Len(t, s.Interviews, 6, "seed %d", seed)
		require.Empty(t, s.Unscheduled)

		starts := map[time.Duration]int{}
		for _, iv := range s.Interviews {
			starts[iv.Start]++
		}

		require.Equal(t, map[time.Duration]int{clock(9, 0): 3, clock(9, 30): 3}, starts)

		p.Recruiters[0].Capacity = 0
		require.Len(t, searched(t, p, o, seed).Interviews, 2, "one at a time")
	}
}

// most returns the most candidates Koro can hear in slots sittings of
// capacity candidates of one track each: every way of sharing the sittings
// between the tracks is tried.
func most(capacity, slots int, sizes []int) int {
	if len(sizes) == 0 {
		return 0
	}

	best := 0

	for given := 0; given <= slots; given++ {
		best = max(best, min(sizes[0], given*capacity)+most(capacity, slots-given, sizes[1:]))
	}

	return best
}

// TestTheSittingsHoldAsManyAsCanBe compares the search with the most that
// can be heard, worked out by trying every share of the sittings between
// the tracks, on small crowds drawn at random.
func TestTheSittingsHoldAsManyAsCanBe(t *testing.T) {
	t.Parallel()

	rnd := rand.New(rand.NewPCG(27, 0))
	full := 0

	for i := range 60 {
		capacity, slots := 2+rnd.IntN(3), 1+rnd.IntN(4)
		sizes := make([]int, 1+rnd.IntN(3))

		for k := range sizes {
			sizes[k] = 1 + rnd.IntN(6)
		}

		p, o := sitters(t, capacity, slots, sizes...)
		s := searched(t, p, o, uint64(i))
		want := most(capacity, slots, sizes)

		require.Len(t, s.Interviews, want, "case %d: capacity %d, %d sittings, tracks of %v", i, capacity, slots, sizes)

		if want < len(p.Candidates) {
			full++
		}
	}

	require.Greater(t, full, 10, "cases where not everybody can be heard")
}

// TestASittingAndInterviewsOneByOne has three candidates sit together with
// Koro and meet Solo one by one, in two hours: everybody is heard.
func TestASittingAndInterviewsOneByOne(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 3}, {Name: "Solo"}}}

	for c := range 3 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("c", c+1)})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0}, planning.Request{Candidate: c, Recruiter: 1})
	}

	o := planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
		Duration: 30 * time.Minute,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
		Rooms:    2,
	}
	require.NoError(t, p.Validate(o))

	for seed := range uint64(5) {
		s := searched(t, p, o, seed)
		require.Len(t, s.Interviews, 6, "seed %d", seed)
	}

	// With one room, Solo cannot work while Koro's sitting is on: the
	// sitting and three interviews fill the two hours exactly.
	o.Rooms = 1

	for seed := range uint64(5) {
		s := searched(t, p, o, seed)
		require.Len(t, s.Interviews, 6, "seed %d, one room", seed)
	}
}

// TestTheCandidatesOfASittingStayAsLong gives Koro an hour, a candidate who
// stays the hour and two who stay half of it: the long one cannot sit with
// the others, who leave before, so two candidates are heard and not three.
func TestTheCandidatesOfASittingStayAsLong(t *testing.T) {
	t.Parallel()

	p, o := sitters(t, 3, 2, 3)
	p.Candidates[0].Duration = time.Hour
	require.NoError(t, p.Validate(o))

	for seed := range uint64(5) {
		s := searched(t, p, o, seed)
		require.Len(t, s.Interviews, 2, "seed %d", seed)
	}
}

// comers returns a morning where Koro receives a, b and c in one sitting at
// nine, while Solo meets x at nine and y at ten: one sitting for Koro, and
// two interviews with a break between them for Solo.
func comers(t *testing.T) (*planning.Problem, planning.Options, *planning.Schedule) {
	t.Helper()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 3}, {Name: "Solo"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "x"}, {Name: "y"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0},
			{Candidate: 3, Recruiter: 1}, {Candidate: 4, Recruiter: 1},
		},
	}
	o := planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Duration: 30 * time.Minute,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
	}
	require.NoError(t, p.Validate(o))

	return p, o, &planning.Schedule{Interviews: []planning.Interview{
		with(0, clock(9, 0)), with(1, clock(9, 0)), with(2, clock(9, 0)),
		{Candidate: 3, Recruiters: []int{1}, Requests: []int{3}, Start: clock(9, 0), End: clock(9, 30)},
		{Candidate: 4, Recruiters: []int{1}, Requests: []int{4}, Start: clock(10, 0), End: clock(10, 30)},
	}}
}

// TestARecruiterWithOneSittingComesOnce asks for the same number of breaks
// for everybody. Koro, who holds one sitting, comes once however many
// candidates they receive, and is left out like anybody who comes once;
// with a second sitting right after the first, they wait less than Solo.
func TestARecruiterWithOneSittingComesOnce(t *testing.T) {
	t.Parallel()

	p, o, s := comers(t)
	spread := 0
	o.BreakSpread = &spread

	require.NoError(t, planning.Check(p, o, s), "one sitting is one interview of the recruiter")

	p.Candidates = append(p.Candidates, planning.Candidate{Name: "d"})
	p.Requests = append(p.Requests, planning.Request{Candidate: 5, Recruiter: 0})
	s.Interviews = append(s.Interviews, planning.Interview{
		Candidate: 5, Recruiters: []int{0}, Requests: []int{5}, Start: clock(9, 30), End: clock(10, 0),
	})

	require.ErrorContains(t, planning.Check(p, o, s), "which is 1 apart for a break spread of 0", "two sittings are two")
}

// TestTheSpreadOfTheFreeTimeLeavesOutOneSitting compares the free time of
// the recruiters who come twice in a day: Koro, with one sitting of three,
// is not one of them, and Solo is compared with nobody.
func TestTheSpreadOfTheFreeTimeLeavesOutOneSitting(t *testing.T) {
	t.Parallel()

	p, o, s := comers(t)
	o.Objectives = []planning.Objective{planning.MinRecruiterIdleSpread}

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Zero(t, scores[0].Value)
}

// TestASearchResumesFromItsSittings starts a search again from the schedule
// of another: every interview of the sittings is kept where it was.
func TestASearchResumesFromItsSittings(t *testing.T) {
	t.Parallel()

	p, o := sitters(t, 3, 3, 4, 3)
	first := searched(t, p, o, 1)
	require.Len(t, first.Interviews, 7)

	cleaned, err := planning.Clean(p, o, first)
	require.NoError(t, err)
	require.Empty(t, cleaned.Dropped)
	require.Empty(t, cleaned.Rejected)
	require.ElementsMatch(t, first.Interviews, cleaned.Schedule.Interviews)

	again, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 2, Iterations: 200, Workers: 1, Start: first})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, again))
	require.Len(t, again.Interviews, 7)
}

// TestAFixedSittingMayBeJoined resumes from a sitting announced to b and c,
// in the only half hour of Koro, who has room for three: d joins them,
// which is the only way to hear d. The sitting takes one of the two rooms,
// as before, and f meets Solo in the other meanwhile.
func TestAFixedSittingMayBeJoined(t *testing.T) {
	t.Parallel()

	p, o := sitting(t)
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "f"})
	p.Requests = append(p.Requests, planning.Request{Candidate: 5, Recruiter: 1})
	o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}
	o.Rooms = 2

	fixed := func(iv planning.Interview) planning.Interview {
		iv.Fixed = true

		return iv
	}
	start := &planning.Schedule{Interviews: []planning.Interview{fixed(with(1, clock(9, 0))), fixed(with(2, clock(9, 0)))}}

	for seed := range uint64(5) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: start})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		var who []int
		for _, iv := range s.Interviews {
			who = append(who, iv.Candidate)
			require.Equal(t, clock(9, 0), iv.Start)
		}

		require.ElementsMatch(t, []int{1, 2, 3, 5}, who, "seed %d: b and c as announced, d with them, f with Solo", seed)
	}

	// Announced to e, who comes for another job, the sitting stays theirs:
	// two seats are left, and nobody of the other track takes them.
	start = &planning.Schedule{Interviews: []planning.Interview{fixed(with(4, clock(9, 0)))}}

	for seed := range uint64(5) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: start})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		var who []int
		for _, iv := range s.Interviews {
			who = append(who, iv.Candidate)
		}

		require.ElementsMatch(t, []int{4, 5}, who, "seed %d: e as announced, f with Solo", seed)
	}
}

// TestSittingsAgainstBruteForce compares the search with every schedule
// there is, on small mornings with sittings and whichever objectives are
// drawn: the candidates heard, as TestTheSittingsHoldAsManyAsCanBe, and
// everything the objectives rank after them, which a sitting counts in its
// own way — one interview of the recruiter, one room, one wait.
func TestSittingsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomSitting(rand.New(rand.NewPCG(seed, 43)))
			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			// A bound is a value no schedule beats: not even the best of all.
			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
				}
			}
		})
	}
}

// randomSitting draws a morning of half hours where Koro receives two or
// three candidates at once and Solo one at a time: three or four candidates
// of two tracks, who all meet Koro and, one time in two, Solo as well, in
// one, two or as many rooms as it takes. The meetings come first among the
// objectives, then any order.
func randomSitting(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Koro", Duration: 30 * time.Minute, Capacity: 2 + rnd.IntN(2)},
			{Name: "Solo", Duration: 30 * time.Minute},
		},
	}

	for c := range 3 + rnd.IntN(2) {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Track: []string{"", "other"}[rnd.IntN(2)]})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})

		if rnd.IntN(2) == 0 && len(p.Requests) < 6 { // six requests keep the exhaustive search short
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1})
		}
	}

	all := withoutLater(withoutTeams(planning.AllObjectives()))
	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	for i, obj := range all {
		if obj == planning.MaxMeetings {
			all[0], all[i] = all[i], all[0]

			break
		}
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(10+rnd.IntN(2), 30)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, 30 * time.Minute, planning.NoLimit}[rnd.IntN(3)]},
		Rooms:      rnd.IntN(3),
		Objectives: all[:2+rnd.IntN(5)],
	}
}

// Koro receives two candidates at once, Solo one; Anne and Bruno, of the
// same track, ask for Koro, and Xavier for Solo, at a forum of one room
// open half an hour. Anne and Bruno sit with Koro together, in the room,
// and Xavier is left out: one candidate with nothing, and no fewer. A
// sitting takes one room however many sit in it, so the rooms leave room
// for two meetings, not one: a schedule that holds Xavier alone, from
// which the search starts, is no proof of two left out.
func TestTheShareOfASittingInOneRoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 2}, {Name: "Solo"}},
		Candidates: []planning.Candidate{{Name: "Anne", Track: "dev"}, {Name: "Bruno", Track: "dev"}, {Name: "Xavier", Track: "ops"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 1},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}},
		Duration:   30 * time.Minute,
		Rooms:      1,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxFairShare},
	}
	require.NoError(t, p.Validate(o))

	start := &planning.Schedule{
		Interviews:  []planning.Interview{{Candidate: 2, Recruiters: []int{1}, Requests: []int{2}, Start: clock(9, 0), End: clock(9, 30)}},
		Unscheduled: []int{0, 1},
	}

	for seed := range uint64(6) {
		for _, from := range []*planning.Schedule{nil, start} {
			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: from})
			require.NoError(t, err)

			for _, sc := range s.Scores {
				require.False(t, sc.Proven && sc.Value != 1, "seed %d, from %v: %d/%d proven at %d", seed, from != nil, sc.Held, sc.Asked, sc.Value)
			}
		}
	}
}

// The same between the recruiters: Anne and Bruno ask for Koro, Xavier and
// Yann for Solo, one room, half an hour. Koro holding both of his, in one
// sitting, and Solo none leaves nobody at a half: no schedule is proven to
// leave somebody there.
func TestTheRecruiterShareOfASittingInOneRoom(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 2}, {Name: "Solo"}},
		Candidates: []planning.Candidate{
			{Name: "Anne", Track: "dev"}, {Name: "Bruno", Track: "dev"}, {Name: "Xavier", Track: "ops"}, {Name: "Yann", Track: "ops"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 1},
			{Candidate: 3, Recruiter: 1},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}},
		Duration:   30 * time.Minute,
		Rooms:      1,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxRecruiterFairShare},
	}
	require.NoError(t, p.Validate(o))

	start := &planning.Schedule{
		Interviews:  []planning.Interview{{Candidate: 2, Recruiters: []int{1}, Requests: []int{2}, Start: clock(9, 0), End: clock(9, 30)}},
		Unscheduled: []int{0, 1, 3},
	}

	for seed := range uint64(6) {
		for _, from := range []*planning.Schedule{nil, start} {
			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: from})
			require.NoError(t, err)

			for _, sc := range s.Scores {
				if sc.Held == 1 && sc.Asked == 2 {
					require.False(t, sc.Proven && sc.Value > 0, "seed %d, from %v: a recruiter proven at a half", seed, from != nil)
				}
			}
		}
	}
}

// The shares against every schedule there is, with sittings in one room
// open an hour or half an hour, which the rooms rather than anyone's time
// fill: a share comes first, so that what is proven of it is checked (see
// TestSittingsAgainstBruteForce, where the meetings come first and are
// rarely proven, and the rooms seldom full).
func TestSharesOfSittingsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomSitting(rand.New(rand.NewPCG(seed, 43)))
			share := []planning.Objective{planning.MaxFairShare, planning.MaxRecruiterFairShare}[seed%2]
			o.Objectives = append([]planning.Objective{share}, slices.DeleteFunc(slices.Clone(o.Objectives), func(obj planning.Objective) bool {
				return obj == share
			})...)
			o.Rooms = 1
			o.Day = []planning.Interval{{Start: clock(9, 0), End: []time.Duration{clock(9, 30), clock(10, 0)}[seed/2%2]}}
			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d", seed)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
			requireShareBounds(t, p, o, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}

// randomMixedSitting is a small problem of sittings of every kind: Koro and
// Bruno receive several candidates at once, together as a team at times,
// Solo one at a time; interviews of half an hour or an hour, one day or
// two, a day cut by a break, one room or two; a share first, or both. Six
// requests at most keep the exhaustive search short.
func randomMixedSitting(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Koro", Duration: []time.Duration{30, 60}[rnd.IntN(2)] * time.Minute, Capacity: 2 + rnd.IntN(2)},
			{Name: "Bruno", Duration: 30 * time.Minute, Capacity: 1 + rnd.IntN(3)},
			{Name: "Solo", Duration: []time.Duration{30, 60}[rnd.IntN(2)] * time.Minute},
		},
	}

	team := rnd.IntN(2) == 0
	if team {
		p.Teams = [][]int{{0, 1}}
	}

	for c := range 3 + rnd.IntN(2) {
		if len(p.Requests) >= 6 {
			break
		}

		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Track: []string{"", "x"}[rnd.IntN(2)]})

		switch k := rnd.IntN(4); {
		case team && k == 0:
			p.Requests = append(p.Requests,
				planning.Request{Candidate: c, Recruiter: 0, Meeting: 1, Team: 1},
				planning.Request{Candidate: c, Recruiter: 1, Meeting: 1, Team: 1, Optional: rnd.IntN(2) == 0})
		case k == 1:
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1})
		default:
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		}

		if rnd.IntN(2) == 0 && len(p.Requests) < 6 {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 2})
		}
	}

	o := planning.Options{
		Days:   1 + rnd.IntN(2),
		Day:    []planning.Interval{{Start: clock(9, 0), End: clock(9, 30+30*rnd.IntN(2))}},
		MaxGap: planning.Gap{Duration: planning.NoLimit},
		Rooms:  1 + rnd.IntN(2),
	}

	if rnd.IntN(3) == 0 {
		o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}, {Start: clock(10, 0), End: clock(10, 30)}}
	}

	share := []planning.Objective{planning.MaxFairShare, planning.MaxRecruiterFairShare}[rnd.IntN(2)]
	o.Objectives = []planning.Objective{share, planning.MaxMeetings}

	if rnd.IntN(2) == 0 {
		o.Objectives = []planning.Objective{planning.MaxFairShare, planning.MaxRecruiterFairShare}
	}

	return p, o
}

// The shares against every schedule there is, with sittings of every kind
// in rooms that run short (see randomMixedSitting): a recruiter or a team
// seats several candidates in one room, which the bounds of the shares
// count as one sitting, however long, whatever the day.
func TestSharesOfMixedSittingsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomMixedSitting(rand.New(rand.NewPCG(seed, 99)))
			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d", seed)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
			requireShareBounds(t, p, o, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}
