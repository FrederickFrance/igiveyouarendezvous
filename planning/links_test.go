package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// trains is a day with two trains, each with its two steps: the morning
// one, from nine or from ten, and the evening one, from five or from four.
// Each step is a candidate who meets one train of the two (a choice). The
// morning step can only be the nine o'clock one: its candidate is free
// from nine to ten.
func trains() (*planning.Problem, planning.Options) {
	at := func(from, to int) planning.Interval {
		return planning.Interval{Start: clock(from, 0), End: clock(to, 0)}
	}

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Early train", Availability: []planning.Interval{at(9, 10), at(17, 18)}},
			{Name: "Late train", Availability: []planning.Interval{at(10, 11), at(16, 17)}},
		},
		Candidates: []planning.Candidate{
			{Name: "Morning", Availability: []planning.Interval{at(9, 10)}},
			{Name: "Evening", Availability: []planning.Interval{at(16, 18)}},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
		},
	}

	return p, planning.Options{
		Day:        []planning.Interval{at(9, 18)},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	}
}

// trainOf is the recruiter candidate c meets in the schedule.
func trainOf(t *testing.T, s *planning.Schedule, c int) int {
	t.Helper()

	iv := visit(t, s, c)
	require.Len(t, iv.Recruiters, 1)

	return iv.Recruiters[0]
}

// A link is a choice made once for the whole schedule: whoever takes a
// step of a train takes no step of the other. Without it each step
// chooses for itself, and the shortest days of the trains are the early
// one in the morning and the late one in the evening, which leaves an
// hour sooner: a departure and an arrival that are not of the same train.
// With it the evening is the early train's too, the only one whose
// morning step can be held.
func TestALinkIsOneChoiceForTheWholeSchedule(t *testing.T) {
	t.Parallel()

	p, o := trains()

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 1}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "each step for itself: two trains")

	mixed := s

	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	s, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "one train for both steps")
	require.Equal(t, 2, s.Scores[0].Value)
	require.Equal(t, []int{1}, s.Impossible,
		"the morning step never meets the late train, link or not; its evening step is not impossible: it was not taken")
	require.Empty(t, s.Absent.Recruiters)

	// Check holds a schedule to the link, and says who is met of two groups.
	require.EqualError(t, planning.Check(p, o, mixed),
		"Early train and Late train both have interviews: the schedule meets Early train or Late train, and not both")

	// And to the other rules, as without the link.
	require.EqualError(t, planning.Check(p, o, &planning.Schedule{}), "the list of unscheduled requests is wrong")

	// The scores are those of the problem as it is, link or not.
	scores, err := planning.Evaluate(p, o, mixed)
	require.NoError(t, err)
	require.Equal(t, mixed.Scores[0].Value, scores[0].Value)
	require.Equal(t, mixed.Scores[1].Value, scores[1].Value)
}

// What is told of a search with links goes one way across the
// combinations of groups, each schedule told keeps the link, and the last
// one told is the schedule returned: whether the better combination comes
// first, and the other has nothing better to tell, or last.
func TestTheProgressOfLinksGoesOneWay(t *testing.T) {
	t.Parallel()

	for _, groups := range [][][]int{{{1}, {0}}, {{0}, {1}}} {
		p, o := trains()
		p.Links = []planning.Link{{Groups: groups}}

		var told []planning.Progress

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
			Seed: 1, Workers: 1, Iterations: 2000, Progress: func(pr planning.Progress) { told = append(told, pr) },
		})
		require.NoError(t, err)
		require.NotEmpty(t, told)

		for i, pr := range told {
			require.NoError(t, planning.Check(p, o, pr.Schedule), "%v: report %d", groups, i)

			if i == 0 {
				continue
			}

			require.Negative(t, worse(t, pr.Scores, told[i-1].Scores), "%v: report %d is no better than the one before", groups, i)

			// What a report improves on was not proven the best there is: the
			// proofs told are those of the problem, not of a combination.
			for k := range pr.Scores {
				if pr.Scores[k].Value != told[i-1].Scores[k].Value {
					require.False(t, told[i-1].Scores[k].Proven, "%v: report %d was proven, and report %d is better", groups, i-1, i)

					break
				}
			}
		}

		if groups[0][0] == 1 { // the late train first: its one step, then the two of the early one
			require.Greater(t, len(told), 1, "%v: one report: the test tells nothing of the proofs", groups)
		}

		require.Equal(t, s.Interviews, told[len(told)-1].Schedule.Interviews, "%v", groups)
		require.Equal(t, s.Scores, told[len(told)-1].Scores, "%v", groups)
		require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "%v", groups)
	}
}

// The links are validated as they are written.
func TestTheLinksAreValidated(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		links []planning.Link
		desks int
		err   string
	}{
		{links: []planning.Link{{Groups: [][]int{{0}}}}, err: "planning: a choice made once for the whole schedule (one-of) is between two groups of recruiters or more"},
		{links: []planning.Link{{Groups: [][]int{{0}, {}}}}, err: "planning: a choice made once for the whole schedule (one-of) has a group of nobody"},
		{links: []planning.Link{{Groups: [][]int{{0}, {2}}}}, err: "planning: a choice made once for the whole schedule (one-of) names recruiter 2, of 2"},
		{links: []planning.Link{{Groups: [][]int{{0}, {-1}}}}, err: "planning: a choice made once for the whole schedule (one-of) names recruiter -1, of 2"},
		{links: []planning.Link{{Groups: [][]int{{0}, {1, 0}}}}, err: "planning: Early train is named twice in the choices made once for the whole schedule (one-of): a recruiter is in one group, once"},
		{links: []planning.Link{{Groups: [][]int{{0}, {1}}}}, desks: 2, err: "planning: Late train holds interviews at 2 desks: a recruiter of a choice made once for the whole schedule (one-of) has one"},
	} {
		p, o := trains()
		p.Links = c.links
		p.Recruiters[1].Desks = c.desks

		_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10})
		require.EqualError(t, err, c.err)
		require.EqualError(t, planning.Check(p, o, &planning.Schedule{Unscheduled: []int{0, 1, 2, 3}}), c.err)
		require.EqualError(t, p.Validate(o), c.err)

		_, err = planning.Evaluate(p, o, &planning.Schedule{Unscheduled: []int{0, 1, 2, 3}})
		require.EqualError(t, err, c.err)

		_, err = planning.Clean(p, o, &planning.Schedule{Unscheduled: []int{0, 1, 2, 3}})
		require.EqualError(t, err, c.err)
	}

	// Six choices between two recruiters are sixty-four combinations, and
	// a seventh is one too many: a search is made for each.
	p, o := trains()

	for i := range 7 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("a", i)}, planning.Recruiter{Name: fmt.Sprint("b", i)})

		if i == 6 {
			require.NoError(t, p.Validate(o), "sixty-four combinations")
		}

		p.Links = append(p.Links, planning.Link{Groups: [][]int{{2 + 2*i}, {3 + 2*i}}})
	}

	require.EqualError(t, p.Validate(o), "planning: the choices made once for the whole schedule (one-of) make more than 64 combinations: a search is made for each")
}

// away returns the problem without its links where the recruiters named
// are available at no time: one combination of groups, as Search plans it.
func away(p *planning.Problem, recruiters ...int) *planning.Problem {
	q := *p
	q.Links = nil
	q.Recruiters = append([]planning.Recruiter(nil), p.Recruiters...)

	for _, h := range recruiters {
		q.Recruiters[h].Availability = []planning.Interval{}
	}

	return &q
}

// The moves of a search with links are shared equally between the
// combinations of groups, and the schedule returned is the best of theirs:
// with two thousand moves and two combinations, it is the better of the two
// schedules that a thousand moves give each.
func TestTheMovesOfLinksAreSharedBetweenTheCombinations(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	so := planning.SearchOptions{Seed: 3, Workers: 1, Iterations: 2000}

	s, err := planning.Search(t.Context(), p, o, so)
	require.NoError(t, err)

	so.Iterations = 1000

	early, err := planning.Search(t.Context(), away(p, 1), o, so)
	require.NoError(t, err)

	late, err := planning.Search(t.Context(), away(p, 0), o, so)
	require.NoError(t, err)

	require.Equal(t, 2, early.Scores[0].Value)
	require.Equal(t, 1, late.Scores[0].Value)
	require.Equal(t, early.Interviews, s.Interviews)

	// One move for two combinations is one move each, and not none: no
	// move asked is no limit, and the search would go on until its time
	// is up.
	so.Iterations = 1

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	began := time.Now()

	s, err = planning.Search(ctx, p, o, so)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Less(t, time.Since(began), 10*time.Second, "one move each, and not a search without an end")

	// On a day too full for a few moves to settle, the schedule of a
	// hundred moves and two combinations is the better of those of fifty
	// moves, and no other: on some seeds, a hundred moves on one
	// combination end elsewhere.
	differ := 0

	for seed := range uint64(8) {
		p, o := fullDay(seed)
		p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

		so := planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 100}

		s, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err)

		so.Iterations = 50

		one, err := planning.Search(t.Context(), away(p, 1), o, so)
		require.NoError(t, err)

		other, err := planning.Search(t.Context(), away(p, 0), o, so)
		require.NoError(t, err)

		best := one
		if worse(t, one.Scores, other.Scores) > 0 {
			best = other
		}

		require.Equal(t, best.Interviews, s.Interviews, "seed %d", seed)

		so.Iterations = 100

		longer, err := planning.Search(t.Context(), away(p, 1), o, so)
		require.NoError(t, err)

		if fmt.Sprint(longer.Interviews) != fmt.Sprint(one.Interviews) {
			differ++
		}
	}

	require.Positive(t, differ, "fifty moves and a hundred give the same schedules: the test tests nothing")
}

// fullDay is a day of thirty candidates who each meet one of two
// recruiters, and a third, with hours drawn at random: more interviews
// than the day holds, and more than a few moves to settle which.
func fullDay(seed uint64) (*planning.Problem, planning.Options) {
	rnd := rand.New(rand.NewPCG(seed, 67))
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "P"}, {Name: "Q"}, {Name: "R"}}}

	for c := range 30 {
		from := 8 + rnd.IntN(7)

		p.Candidates = append(p.Candidates, planning.Candidate{
			Name:         fmt.Sprint("c", c),
			Priority:     rnd.IntN(3),
			Availability: []planning.Interval{{Start: clock(from, 0), End: clock(from+2+rnd.IntN(2), 0)}},
		})

		// P or Q, and R: a candidate is held with all their meetings.
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Choice: 1},
			planning.Request{Candidate: c, Recruiter: 1, Choice: 1},
			planning.Request{Candidate: c, Recruiter: 2},
		)
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(18, 0)}},
		Duration:   30 * time.Minute,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinCandidateWait, planning.MinRecruiterSpan},
	}
}

// A combination of groups in which a required candidate cannot be held is
// no answer, and the others are: the morning step is required, and only
// the early train can hold it. When no combination holds it, the search
// says so, as it does without links.
func TestACombinationWithoutARequiredCandidateIsLeftOut(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{1}, {0}}}}
	p.Candidates[0].Required = true

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)})

	p.Candidates[0].Availability = []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}

	// The moves are told all the same, once: the searches ran.
	told := 0

	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{
		Seed: 1, Workers: 1, Iterations: 500, Moves: func([]planning.MoveCount) { told++ },
	})
	require.EqualError(t, err, "planning: required, and left out of the schedule: Morning")
	require.Equal(t, 1, told)
}

// Of a schedule to start from that meets two groups of a link, with
// nothing fixed, Clean keeps the group with the most interviews, the
// first when they have as many, and drops the interviews of the other,
// the link being the reason; the search starts from what is kept.
func TestAStartThatMeetsTwoGroupsKeepsOne(t *testing.T) {
	t.Parallel()

	p, o := trains()

	mixed, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.Equal(t, []int{0, 1}, []int{trainOf(t, mixed, 0), trainOf(t, mixed, 1)})

	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	cleaned, err := planning.Clean(p, o, mixed)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Len(t, cleaned.Dropped, 1)
	require.Equal(t, 1, cleaned.Dropped[0].Interview.Candidate, "the evening step, with the late train")
	require.Equal(t, "held with Late train: the schedule meets Early train or Late train, and not both, and it starts from Early train",
		cleaned.Dropped[0].Reason, "nothing is fixed: the search may leave the group it starts from")
	require.NoError(t, planning.Check(p, o, cleaned.Schedule))

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500, Start: mixed})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)})

	// The group with the most interviews is the one kept, first or not:
	// with a step at noon that only the late train has, the late train
	// has two, and the morning step of the early one is dropped.
	q, _ := trains()
	q.Recruiters[1].Availability = append(q.Recruiters[1].Availability, planning.Interval{Start: clock(12, 0), End: clock(13, 0)})
	q.Candidates = append(q.Candidates, planning.Candidate{Name: "Noon", Availability: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}})
	q.Requests = append(q.Requests, planning.Request{Candidate: 2, Recruiter: 1})

	three, err := planning.Search(t.Context(), q, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.Equal(t, []int{0, 1, 1}, []int{trainOf(t, three, 0), trainOf(t, three, 1), trainOf(t, three, 2)})

	q.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	cleaned, err = planning.Clean(q, o, three)
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 1)
	require.Equal(t, 0, cleaned.Dropped[0].Interview.Candidate, "the morning step, with the early train")
	require.NoError(t, planning.Check(q, o, cleaned.Schedule))

	// A start that keeps the link is kept whole.
	cleaned, err = planning.Clean(p, o, s)
	require.NoError(t, err)
	require.Empty(t, cleaned.Dropped)
	require.Equal(t, s.Interviews, cleaned.Schedule.Interviews)
}

// The links, against the exhaustive search: every schedule is generated,
// Check filters the valid ones, those that meet one group at most, and
// Evaluate ranks them (see TestAgainstBruteForce). The search finds these
// optima, no bound it gives is beaten, and the link changes the optimum of
// some of the problems.
func TestTheLinksAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	changed := 0

	for seed := range planning.DeepSeeds(t, 40) {
		rnd := rand.New(rand.NewPCG(seed, 7))
		p, o := randomProblem(rnd)

		without := exhaustive(t, seed, p, o)

		p.Links = []planning.Link{{Groups: [][]int{{int(seed % 3)}, {int((seed + 1) % 3)}}}}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		s, err := search(ctx, p, o)

		cancel()

		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		best := bestSchedule(t, p, o) // not exhaustive, which keeps one result by seed: that of the problem without links
		requireBest(t, best, s.Scores, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)

		// The bounds are those of the problem without its links, which
		// hold with them: a link only forbids schedules.
		for i, sc := range s.Scores {
			if sc.Bound != 0 {
				require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
			}
		}

		if fmt.Sprint(best.values) != fmt.Sprint(without.values) {
			changed++
		}
	}

	require.Positive(t, changed, "the links change no optimum: the test tests nothing")
}

// A group of a link that no candidate meets is a doubt: taking it is
// taking nothing. A group somebody meets is none.
func TestAGroupOfALinkThatNobodyMeetsIsADoubt(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Bus"}, planning.Recruiter{Name: "Driver"})
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}, {2, 3}}}}

	require.Contains(t, p.Doubts(o), planning.Doubt{
		About: "Bus + Driver",
		Text: "one of the groups of a choice made once for the whole schedule (one-of), and no candidate " +
			"meets them: taking this group is taking nothing — give them their meetings, or take the group out",
	})

	p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: 3, Choice: 1})

	for _, d := range p.Doubts(o) {
		require.NotContains(t, d.Text, "choice made once for the whole schedule", d.About)
	}
}

// A fixed interview is kept, link or not. The evening step is announced
// with the late train, at four; the early train would hold both steps, and
// score better. The search leaves the morning step out, which only the
// early train can hold, and does not touch what is announced: the
// combination that would leave the late train out is not searched.
//
// It was searched, once: it took the announced interview for one that no
// longer held, planned both steps with the early train, scored better and
// was returned, when Clean had said the interview was kept.
func TestAFixedInterviewOfAGroupIsKept(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	start := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 1, Recruiters: []int{1}, Requests: []int{3}, Start: clock(16, 0), End: clock(17, 0), Fixed: true},
		},
		Unscheduled: []int{0, 1, 2},
	}

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Empty(t, cleaned.Dropped)
	require.Len(t, cleaned.Schedule.Interviews, 1)

	for _, workers := range []int{1, 2} {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: workers, Iterations: 500, Start: start})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		iv := visit(t, s, 1)
		require.True(t, iv.Fixed, "workers %d", workers)
		require.Equal(t, clock(16, 0), iv.Start, "workers %d", workers)
		require.Equal(t, []int{1}, iv.Recruiters, "workers %d", workers)
		require.Len(t, s.Interviews, 1, "workers %d: the morning step has no train left", workers)
	}
}

// A start that is not fixed leaves the choice open. With a morning step
// either train can hold, the late train makes the shorter day: the search
// leaves the early one of the schedule it starts from, which nothing has
// announced, and keeps it once it is.
func TestAStartThatIsNotFixedLeavesTheChoiceOpen(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Candidates[0].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	early := func(fixed bool) *planning.Schedule {
		return &planning.Schedule{
			Interviews: []planning.Interview{
				{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: fixed},
				{Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: clock(17, 0), End: clock(18, 0), Fixed: fixed},
			},
			Unscheduled: []int{1, 3},
		}
	}

	require.NoError(t, planning.Check(p, o, early(false)))

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500, Start: early(false)})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{1, 1}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "the late train, an hour less at each end")

	s, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500, Start: early(true)})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "announced, the early train stays")
}

// Of a schedule to start from whose announced interviews meet two groups,
// Clean keeps one group, says of the plan it leaves out that the link is
// why, and describes what it keeps for the problem as it is, where nobody
// is away; and the search keeps the fixed interviews Clean keeps.
//
// Clean once described the schedule for the combination it had kept, with
// the recruiters of the other group away and values proven that the search
// then beat; its reason was the hours of a recruiter who was there; and
// the search started every combination from the whole schedule, so that
// what was said kept was what changed.
func TestAStartOfTwoGroupsIsCleanedAsTheSearchKeepsIt(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	start := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true},
			{Candidate: 1, Recruiters: []int{1}, Requests: []int{3}, Start: clock(16, 0), End: clock(17, 0), Fixed: true},
		},
		Unscheduled: []int{1, 2},
	}

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, cleaned.Rejected, 1)
	require.Equal(t, 1, cleaned.Rejected[0].Candidate, "as many of each: the first group is kept")
	require.Equal(t, "held with Late train: the schedule meets Early train or Late train, and not both, and it keeps Early train",
		cleaned.Rejected[0].Reason)
	require.Len(t, cleaned.Schedule.Interviews, 1)
	require.Empty(t, cleaned.Schedule.Absent.Recruiters, "nobody is away in the problem as it is")
	require.NoError(t, planning.Check(p, o, cleaned.Schedule))

	whole, err := planning.Clean(away(p), o, cleaned.Schedule)
	require.NoError(t, err)
	require.Equal(t, whole.Schedule.Scores, cleaned.Schedule.Scores, "the scores and the bounds of the problem as it is")
	require.Equal(t, whole.Schedule.Impossible, cleaned.Schedule.Impossible)

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500, Start: start})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	iv := visit(t, s, 0)
	require.True(t, iv.Fixed)
	require.Equal(t, clock(9, 0), iv.Start)
	require.Equal(t, []int{0, 0}, []int{trainOf(t, s, 0), trainOf(t, s, 1)}, "the evening is planned again, with the train kept")

	// The more announced interviews a group has, the more it is the one
	// kept, first or not: two with the late train, one with the early.
	q, _ := trains()
	q.Recruiters[1].Availability = append(q.Recruiters[1].Availability, planning.Interval{Start: clock(12, 0), End: clock(13, 0)})
	q.Candidates = append(q.Candidates, planning.Candidate{Name: "Noon", Availability: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}})
	q.Requests = append(q.Requests, planning.Request{Candidate: 2, Recruiter: 1})
	q.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	three := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
			{Candidate: 2, Recruiters: []int{1}, Requests: []int{4}, Start: clock(12, 0), End: clock(13, 0), Fixed: true},
			{Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: clock(17, 0), End: clock(18, 0)},
		},
		Unscheduled: []int{1, 3},
	}

	cleaned, err = planning.Clean(q, o, three)
	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected, "the announced one is kept, though the early train has two interviews")
	require.Len(t, cleaned.Dropped, 2)
	require.Contains(t, cleaned.Dropped[0].Reason, "the schedule meets Late train or Early train, and not both, and it keeps Late train")
	require.Len(t, cleaned.Schedule.Interviews, 1)
}

// What is left to plan of a problem with links keeps them: the choice made
// once is still to be made once.
func TestWhatRemainsKeepsTheLinks(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 500})
	require.NoError(t, err)
	require.Equal(t, p.Links, s.Remaining(p).Links)
}

// The moves of a search with links are told once, those of all its
// combinations together; and the time and the moves of its progress go on
// from one combination to the next, where they started again from nought.
// P leaves at one: a schedule that meets Q, there all day, is one of the
// second combination, better than those of the first, and searched after
// its fifty moves and after the time its reports took; on a fine grid,
// those fifty moves are those of two phases.
func TestTheMovesAndTheClockOfLinksAreThoseOfTheWholeSearch(t *testing.T) {
	t.Parallel()

	const nap = 20 * time.Millisecond // what a report takes: the time of a combination is not nought

	moves := func(p *planning.Problem, o planning.Options, so planning.SearchOptions) (counts []planning.MoveCount, calls int) {
		so.Moves = func(c []planning.MoveCount) {
			calls++
			counts = slices.Clone(c)
		}

		_, err := planning.Search(t.Context(), p, o, so)
		require.NoError(t, err)

		return counts, calls
	}

	second := 0

	for seed := range uint64(10) {
		p, o := fullDay(seed)
		p.Recruiters[0].Availability = []planning.Interval{{Start: clock(8, 0), End: clock(13, 0)}}

		if seed%2 == 1 {
			o.MinGap = planning.Gap{Duration: 5 * time.Minute} // the pause alone makes the grid finer: two phases
		}

		// Each combination alone, with its share of the moves.
		want, _ := moves(away(p, 1), o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 50})
		other, _ := moves(away(p, 0), o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 50})

		for i := range want {
			want[i].Tried += other[i].Tried
			want[i].Made += other[i].Made
			want[i].Kept += other[i].Kept
			want[i].Better += other[i].Better
			want[i].Best += other[i].Best
		}

		p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

		var (
			before planning.Progress
			first  time.Duration // what the reports of the first combination took
		)

		got, calls := moves(p, o, planning.SearchOptions{
			Seed: seed, Workers: 1, Iterations: 100,
			Progress: func(pr planning.Progress) {
				assert.GreaterOrEqual(t, pr.Iterations, before.Iterations, "seed %d: the moves go back", seed)
				assert.GreaterOrEqual(t, pr.Elapsed, before.Elapsed, "seed %d: the time goes back", seed)

				before = pr

				if !slices.ContainsFunc(pr.Schedule.Interviews, func(iv planning.Interview) bool { return slices.Contains(iv.Recruiters, 1) }) {
					first += nap

					time.Sleep(nap)

					return
				}

				second++

				assert.GreaterOrEqual(t, pr.Iterations, 50, "seed %d: without the moves of the first combination", seed)
				assert.GreaterOrEqual(t, pr.Elapsed, first, "seed %d: without the time of the first combination", seed)
			},
		})
		require.Equal(t, 1, calls, "seed %d: the moves are told once", seed)
		require.Equal(t, want, got, "seed %d: the moves of both combinations", seed)
	}

	require.Positive(t, second, "no report of a second combination: the test tests nothing of the clock")
}

// A candidate who needs recruiters of two groups of a link, by no choice
// of theirs, can never be held, and -check says so; one who chooses
// between the two is what the link is for.
func TestACandidateWhoNeedsTwoGroupsIsADoubt(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	for _, d := range p.Doubts(o) {
		require.NotContains(t, d.Text, "of two groups", d.About)
	}

	// Whoever would only like to meet the second is held without it.
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Ticket check"})
	p.Requests = append(p.Requests,
		planning.Request{Candidate: 2, Recruiter: 0}, planning.Request{Candidate: 2, Recruiter: 1, Optional: true})

	for _, d := range p.Doubts(o) {
		require.NotContains(t, d.Text, "of two groups", d.About)
	}

	p.Requests[5].Optional = false

	require.Contains(t, p.Doubts(o), planning.Doubt{
		About: "Ticket check",
		Text: "meets Early train and Late train, of two groups of a choice made once for the whole schedule (one-of): " +
			"the schedule meets one group at most, and they can never be held — give them a choice between the two, " +
			"or take one of the two out of its group",
	})
}

// With three groups, the moves and the time of the progress are those of
// all the combinations before: a schedule that meets the third recruiter
// is one of the third combination, told after the moves of the first two.
// Each recruiter is there longer than the one before, so that each
// combination is better than the last.
func TestTheMovesOfTheProgressAddUpOverThreeCombinations(t *testing.T) {
	t.Parallel()

	third := 0

	for seed := range uint64(6) {
		rnd := rand.New(rand.NewPCG(seed, 673))
		p := &planning.Problem{Recruiters: []planning.Recruiter{
			{Name: "P", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}}},
			{Name: "Q", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(13, 0)}}},
			{Name: "S"},
		}}

		for c := range 30 {
			from := 8 + rnd.IntN(8)

			p.Candidates = append(p.Candidates, planning.Candidate{
				Name:         fmt.Sprint("c", c),
				Availability: []planning.Interval{{Start: clock(from, 0), End: clock(from+2, 0)}},
			})
			p.Requests = append(p.Requests,
				planning.Request{Candidate: c, Recruiter: 0, Choice: 1},
				planning.Request{Candidate: c, Recruiter: 1, Choice: 1},
				planning.Request{Candidate: c, Recruiter: 2, Choice: 1},
			)
		}

		p.Links = []planning.Link{{Groups: [][]int{{0}, {1}, {2}}}}
		o := planning.Options{
			Day:        []planning.Interval{{Start: clock(8, 0), End: clock(18, 0)}},
			Duration:   30 * time.Minute,
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
		}

		_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
			Seed: seed, Workers: 1, Iterations: 150,
			Progress: func(pr planning.Progress) {
				for h, least := range []int{0, 50, 100} {
					if slices.ContainsFunc(pr.Schedule.Interviews, func(iv planning.Interview) bool { return slices.Contains(iv.Recruiters, h) }) {
						assert.GreaterOrEqual(t, pr.Iterations, least, "seed %d: a schedule of combination %d", seed, h+1)

						if h == 2 {
							third++
						}
					}
				}
			},
		})
		require.NoError(t, err)
	}

	require.Positive(t, third, "no report of a third combination: the test tests nothing")
}

// An interview of a schedule to start from that no longer fits for its
// own hours keeps that reason, whatever group its recruiter is of: the
// link is the reason of what the link alone leaves out. The evening step
// is written at three with the late train, which is not there then.
func TestTheLinkIsTheReasonOfWhatItAloneLeavesOut(t *testing.T) {
	t.Parallel()

	p, o := trains()
	p.Recruiters[1].Availability = append(p.Recruiters[1].Availability, planning.Interval{Start: clock(12, 0), End: clock(13, 0)})
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Noon", Availability: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}})
	p.Requests = append(p.Requests, planning.Request{Candidate: 2, Recruiter: 1})
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}}}}

	start := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
			{Candidate: 2, Recruiters: []int{1}, Requests: []int{4}, Start: clock(12, 0), End: clock(13, 0)},
			{Candidate: 1, Recruiters: []int{1}, Requests: []int{3}, Start: clock(15, 0), End: clock(16, 0)},
		},
		Unscheduled: []int{1, 2},
	}

	free, err := planning.Clean(away(p), o, start)
	require.NoError(t, err)
	require.Len(t, free.Dropped, 1, "without the link, the evening step alone is dropped, for its hours")
	require.NotContains(t, free.Dropped[0].Reason, "the schedule meets")

	cleaned, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 2)

	for _, d := range cleaned.Dropped {
		if d.Interview.Candidate == 1 {
			require.Equal(t, free.Dropped[0].Reason, d.Reason, "the evening step: its hours")
		} else {
			require.Equal(t, "held with Late train: the schedule meets Early train or Late train, and not both, and it starts from Early train",
				d.Reason, "the step of noon: the link")
		}
	}

	// Announced, the evening step is a fixed plan that no longer holds,
	// for its hours still.
	start.Interviews[2].Fixed = true

	free, err = planning.Clean(away(p), o, start)
	require.NoError(t, err)
	require.Len(t, free.Rejected, 1)
	require.NotContains(t, free.Rejected[0].Reason, "the schedule meets")

	cleaned, err = planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, cleaned.Rejected, 1)
	require.Equal(t, free.Rejected[0].Reason, cleaned.Rejected[0].Reason)
	require.Len(t, cleaned.Dropped, 1, "the step of noon, for the link")
}

// A candidate needs a group by their choices too: one whose every
// alternative is of the group. Two such choices, of two groups, and no
// schedule holds the candidate; a choice between the two groups, or one a
// guest may fill, is no need.
func TestACandidateWhoNeedsTwoGroupsByTheirChoicesIsADoubt(t *testing.T) {
	t.Parallel()

	doubt := func(requests ...planning.Request) bool {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Early train"}, {Name: "Early bus"}, {Name: "Late train"}, {Name: "Late bus"}},
			Candidates: []planning.Candidate{{Name: "Ride"}, {Name: "Ticket check"}},
			Requests: append([]planning.Request{
				{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 2, Choice: 1},
			}, requests...),
			Links: []planning.Link{{Groups: [][]int{{0, 1}, {2, 3}}}},
		}
		o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}
		require.NoError(t, p.Validate(o))

		return slices.ContainsFunc(p.Doubts(o), func(d planning.Doubt) bool {
			return d.About == "Ticket check" && strings.Contains(d.Text, "of two groups")
		})
	}

	out := []planning.Request{{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1}}
	back := []planning.Request{{Candidate: 1, Recruiter: 2, Choice: 2}, {Candidate: 1, Recruiter: 3, Choice: 2}}

	require.True(t, doubt(append(slices.Clone(out), back...)...), "out with the early ones, back with the late ones")
	require.False(t, doubt(out...), "one group")
	require.False(t, doubt(
		planning.Request{Candidate: 1, Recruiter: 0, Choice: 1}, planning.Request{Candidate: 1, Recruiter: 2, Choice: 1},
		planning.Request{Candidate: 1, Recruiter: 1, Choice: 2}, planning.Request{Candidate: 1, Recruiter: 3, Choice: 2},
	), "each choice is between the two groups")

	guest := slices.Clone(back)
	guest[0].Optional, guest[1].Optional = true, true
	require.False(t, doubt(append(slices.Clone(out), guest...)...), "the way back is a guest's")

	require.True(t, doubt(append(slices.Clone(out), planning.Request{Candidate: 1, Recruiter: 3})...), "a choice of one group, a request of the other")
	require.True(t, doubt(planning.Request{Candidate: 1, Recruiter: 0, With: []int{3}}), "a recruiter of one group who comes with one of the other")
	require.False(t, doubt(append(slices.Clone(out), planning.Request{Candidate: 1, Recruiter: 3, Optional: true})...))
}
