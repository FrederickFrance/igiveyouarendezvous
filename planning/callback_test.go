package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// toldMorning returns a morning of half-hours where Ada receives a, b and c,
// told nine, half past nine and ten.
func toldMorning() (*planning.Problem, planning.Options, *planning.Schedule) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	s := &planning.Schedule{}

	for c := range 3 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		s.Interviews = append(s.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(9, 30*c), End: clock(9, 30*c+30),
		})
	}

	return p, planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 30)}}, Duration: 30 * time.Minute,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	}, s
}

// Somebody new, d, is free at nine only, when a is there; and nothing is
// free but the place b leaves. Nobody called back: d stays out. One: a goes
// to the place of b.
func TestOneCallMakesRoomForSomebody(t *testing.T) {
	t.Parallel()

	p, o, told := toldMorning()
	p.Candidates[1].Name = "d" // b withdraws, and d comes
	p.Candidates[1].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}
	told.Interviews = append(told.Interviews[:1], told.Interviews[2:]...)
	told.Unscheduled = []int{1}

	backs, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Start: told, Iterations: 2000, Workers: 1}, 2)
	require.NoError(t, err)
	require.Len(t, backs, 2, "nobody, then one; a second call brings nothing")

	require.Empty(t, backs[0].Called)
	require.Len(t, backs[0].Schedule.Interviews, 2)

	require.Equal(t, []int{0}, backs[1].Called)
	require.Len(t, backs[1].Schedule.Interviews, 3)
	require.NoError(t, planning.Check(p, o, backs[1].Schedule))

	require.Equal(t, []int{0}, p.Called(told, backs[1].Schedule), "d is told, and was told nothing before")
}

// A fixed interview is never moved, whatever the calls allowed.
func TestTheFixedAreNotCalledBack(t *testing.T) {
	t.Parallel()

	p, o, told := toldMorning()
	p.Candidates[1].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}
	told.Interviews = append(told.Interviews[:1], told.Interviews[2:]...)
	told.Interviews[0].Fixed = true

	backs, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Start: told, Iterations: 2000, Workers: 1}, 2)
	require.NoError(t, err)

	for _, b := range backs {
		require.Len(t, b.Schedule.Interviews, 2, "b has no other time than a's")
		require.NotContains(t, b.Called, 0)
	}
}

// When the interviews of some no longer hold, they are called back in any
// case, and the calls allowed come on top.
func TestThoseWhoNoLongerHoldAreCalledFirst(t *testing.T) {
	t.Parallel()

	p, o, told := toldMorning()
	p.Candidates[2].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}} // c can no longer be there at ten

	backs, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Start: told, Iterations: 2000, Workers: 1}, 1)
	require.NoError(t, err)
	require.Len(t, backs, 2)
	require.Equal(t, []int{2}, backs[0].Called)
	require.Equal(t, 1, backs[0].Most)
	require.Len(t, backs[0].Schedule.Interviews, 2)
	require.Equal(t, []int{0, 2}, backs[1].Called)
	require.Len(t, backs[1].Schedule.Interviews, 3)
}

// What makes no sense is refused.
func TestTheCallBacksRefused(t *testing.T) {
	t.Parallel()

	p, o, told := toldMorning()

	_, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Iterations: 10}, 1)
	require.ErrorContains(t, err, "need the schedule they were told")

	_, err = planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Iterations: 10, Start: told}, -1)
	require.ErrorContains(t, err, "negative number")

	one := 1
	o.MostCalled = &one
	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 10})
	require.ErrorContains(t, err, "Options.Previous")

	one, o.Previous = -1, told
	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 10})
	require.ErrorContains(t, err, "negative number")
}

// Against the exhaustive search: the best schedule under each cap, among
// all those that call back no more, is nearly always found, the cap is
// kept, and nothing is proven wrongly.
func TestTheCallBacksAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried := 0, 0

	for seed := range planning.DeepSeeds(t, 200) {
		rnd := rand.New(rand.NewPCG(seed, 89))
		p, o := tightProblem(rnd)

		told, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)

		if len(told.Interviews) == 0 {
			continue
		}

		// Somebody can no longer come before or after some time.
		c := told.Interviews[rnd.IntN(len(told.Interviews))].Candidate
		p.Candidates[c].Availability = []planning.Interval{{Start: clock(9, 30*rnd.IntN(2)), End: clock(9, 60)}}

		o.Previous = told

		for most := range 3 {
			tried++
			o.MostCalled = &most

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: told})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			require.LessOrEqual(t, len(p.Called(told, s)), max(most, len(p.Called(told, best.sched))), "seed %d, at most %d", seed, most)
			require.Equal(t, -1, wrongProof(s.Scores, best.values), "seed %d, at most %d: %v against %v", seed, most, s.Scores, best.values)

			for i, v := range best.values {
				if s.Scores[i].Value != v {
					missed++

					break
				}
			}
		}
	}

	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
}

// A choice made once for the whole schedule: x was told Ada, who is there at
// eight alone; with Bob, both x and y are met. Nobody called back, the
// schedule keeps to Ada: the cap comes before the objectives between the
// groups too.
func TestTheCallBacksOfAChoiceMadeOnce(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(9, 0)}}}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "x"}, {Name: "y"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
		},
		Links: []planning.Link{{Groups: [][]int{{0}, {1}}}},
	}
	told := &planning.Schedule{Interviews: []planning.Interview{{Recruiters: []int{0}, Requests: []int{0}, Start: clock(8, 0), End: clock(9, 0)}}, Unscheduled: []int{2, 3}}
	o := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}}, Duration: time.Hour, Objectives: []planning.Objective{planning.MaxMeetings}}

	backs, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 1000, Start: told}, 1)
	require.NoError(t, err)
	require.Len(t, backs, 2)
	require.Empty(t, backs[0].Called)
	require.Len(t, backs[0].Schedule.Interviews, 1)
	require.Equal(t, []int{0}, backs[1].Called)
	require.Len(t, backs[1].Schedule.Interviews, 2)
}

// One room is left for three: moving a alone makes them all fit, though a
// is the first to serve. The calls start from the fewest there are, and not
// from who is kept first.
func TestTheFewestCallsAreFound(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Duration: 2 * time.Hour}, {Name: "Bob"}, {Name: "Cid"}},
		Candidates: []planning.Candidate{{Name: "a", Priority: 3}, {Name: "b", Priority: 2}, {Name: "c", Priority: 2}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}, {Candidate: 2, Recruiter: 2}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Duration: time.Hour, Rooms: 1, Objectives: []planning.Objective{planning.MaxMeetings},
	}
	told := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(8, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{1}, Start: clock(8, 0), End: clock(9, 0)},
		{Candidate: 2, Recruiters: []int{2}, Requests: []int{2}, Start: clock(9, 0), End: clock(10, 0)},
	}}

	back, err := planning.CallBackAtMost(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000, Start: told}, 0)
	require.NoError(t, err)
	require.Equal(t, []int{0}, back.Called)
	require.Equal(t, 1, back.Most)
	require.Len(t, back.Schedule.Interviews, 3)
}

// A fixed interview left as it was is no call: it takes nothing from the
// cap. And a schedule that nothing disturbs is proven the best there is,
// with nobody called back.
func TestTheFixedTakeNothingFromTheCap(t *testing.T) {
	t.Parallel()

	p, o, told := toldMorning()
	o.Day[0].End = clock(11, 0)
	p.Candidates[1].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}} // b, new, where a is
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "e"})
	p.Requests = append(p.Requests, planning.Request{Candidate: 3, Recruiter: 0})
	told.Interviews = []planning.Interview{told.Interviews[0], told.Interviews[2], {
		Candidate: 3, Recruiters: []int{0}, Requests: []int{3}, Start: clock(10, 30), End: clock(11, 0), Fixed: true,
	}}

	o.Objectives = []planning.Objective{planning.MaxMeetings}

	backs, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Start: told, Iterations: 2000, Workers: 1}, 1)
	require.NoError(t, err)
	require.Len(t, backs, 2)
	require.Equal(t, []int{0}, backs[1].Called)
	require.Len(t, backs[1].Schedule.Interviews, 4)

	again, err := planning.CallBacks(t.Context(), p, o, planning.SearchOptions{Start: backs[1].Schedule, Iterations: 2000, Workers: 1}, 1)
	require.NoError(t, err)
	require.Len(t, again, 1)
	require.Empty(t, again[0].Called)
	require.True(t, again[0].Schedule.Scores[0].Proven)
}
