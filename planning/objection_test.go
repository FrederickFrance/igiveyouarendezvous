package planning_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The proofs that an external review of 0.48 objected to, and the ones of
// the same kinds that the reviews of the code found next to them: each
// problem is searched from several seeds, and whatever is said proven has
// to be the best there is, which each test knows.

// provenRight searches p from seeds 1 to n and requires every score said
// proven to be the one of best, objective by objective, and every bound to
// hold against best. It returns how many searches proved the last
// objective. The bounds are checked without a schedule to start from only:
// with one, the bound published is still that of what is left to plan,
// where the value counts the interviews kept as well, a defect of its own.
func provenRight(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions, n int, best ...int) int {
	t.Helper()

	proved := 0

	for seed := range uint64(n) {
		so.Seed, so.Workers = seed+1, 1
		if so.Iterations == 0 {
			so.Iterations = 300
		}

		s, err := planning.Search(context.Background(), p, o, so)
		require.NoError(t, err, "seed %d", so.Seed)
		require.Len(t, s.Scores, len(best))

		for i, sc := range s.Scores {
			if sc.Proven {
				require.Equal(t, best[i], sc.Value, "seed %d: %v said proven", so.Seed, sc.Objective)
			}

			if sc.Bound != 0 && sc.Objective.Maximised() && so.Start == nil {
				require.GreaterOrEqual(t, sc.Bound, best[i], "seed %d: the bound of %v", so.Seed, sc.Objective)
			}
		}

		if s.Scores[len(s.Scores)-1].Proven {
			proved++
		}
	}

	return proved
}

// R01: Bea is met on her own and in the jury she sits in, both in one
// interview (Together): an hour of her time, and not two. The hours of the
// recruiters hold both candidates, which is proven.
func TestARecruiterMetTwiceInOneInterviewIsCountedOnce(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana"}, {Name: "Bea"}},
		Candidates: []planning.Candidate{
			{Name: "Alice", Together: true},
			{Name: "Bob", Together: true, Availability: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}},
		},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 1},
			planning.Request{Candidate: c, Recruiter: 0, With: []int{1}})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates},
	}

	require.Equal(t, 10, provenRight(t, p, o, planning.SearchOptions{Iterations: 500}, 10, 2))

	// Apart, in a meeting each, the same: Bea sits once in each interview,
	// whichever holds her, and two hours hold the two candidates.
	for c := range p.Candidates {
		p.Candidates[c].Together = false
	}

	p.Requests = nil
	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 1, Meeting: 1},
			planning.Request{Candidate: c, Recruiter: 0, With: []int{1}, Meeting: 1})
	}

	require.Positive(t, provenRight(t, p, o, planning.SearchOptions{Iterations: 500}, 10, 2))
}

// R04: a step that is not a whole number of minutes is refused: the times
// are counted in minutes, and a step of 90 seconds counted as one minute
// made the hours of a recruiter hold one candidate where they hold two.
func TestAStepIsAWholeNumberOfMinutes(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Mia"}},
		Candidates: []planning.Candidate{{Name: "Alice"}, {Name: "Bob"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}

	for _, step := range []time.Duration{90 * time.Second, 30 * time.Second, time.Minute + time.Nanosecond} {
		o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour, Step: step}
		require.EqualError(t, p.Validate(o), "planning: step "+step.String()+" is not a whole number of minutes")

		_, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Iterations: 10})
		require.Error(t, err)
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour, Step: 2 * time.Minute,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates},
	}
	require.Equal(t, 5, provenRight(t, p, o, planning.SearchOptions{}, 5, 2))
}

// R02: two defences are kept before the first jury, two others are planned
// before the second and may change juries. The juries count the defences
// kept: two each is the best, and nobody is moved to say otherwise.
func TestTheJuriesCountTheDefencesKept(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana"}, {Name: "Bea"}, {Name: "Cid"}, {Name: "Dan"}},
		Candidates: []planning.Candidate{{Name: "Eve"}, {Name: "Fay"}, {Name: "Gus"}, {Name: "Hal"}},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, With: []int{1}, Meeting: 1, Choice: 1},
			planning.Request{Candidate: c, Recruiter: 2, With: []int{3}, Meeting: 1, Choice: 1})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MinPanelSpread},
	}

	defence := func(c, jury, at int, fixed bool) planning.Interview {
		return planning.Interview{
			Candidate: c, Recruiters: []int{2 * jury, 2*jury + 1}, Requests: []int{2*c + jury},
			Start: clock(at, 0), End: clock(at+1, 0), Fixed: fixed,
		}
	}

	start := &planning.Schedule{Interviews: []planning.Interview{
		defence(0, 0, 9, true), defence(1, 0, 10, true), defence(2, 1, 9, false), defence(3, 1, 10, false),
	}}

	require.Positive(t, provenRight(t, p, o, planning.SearchOptions{Start: start, Iterations: 500}, 5, 4, 0))
}

// R03: Alice's interview with Mia is kept from half past nine, off a grid
// of hours: the slots it takes are rounded out to eleven, where it ends at
// half past ten. Bob, at eleven, with Mia leaves her a break the slots do
// not show, with Noah none: the breaks are never said proven then, and
// Noah is the one.
func TestABreakAfterAnInterviewKeptOffTheGridIsNotProvenAway(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Mia"}, {Name: "Noah"}},
		Candidates: []planning.Candidate{
			{Name: "Alice"}, {Name: "Bob", Availability: []planning.Interval{{Start: clock(11, 0), End: clock(12, 0)}}},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 1, Recruiter: 0, Meeting: 1, Choice: 1}, {Candidate: 1, Recruiter: 1, Meeting: 1, Choice: 1},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour, Step: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MinRecruiterBreaks},
	}
	start := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 30), End: clock(10, 30), Fixed: true,
	}}}

	require.Zero(t, provenRight(t, p, o, planning.SearchOptions{Start: start}, 6, 2, 0))

	// On the grid, from nine, the slots are the times, and Noah without a
	// break is proven.
	start.Interviews[0].Start, start.Interviews[0].End = clock(9, 0), clock(10, 0)
	require.Positive(t, provenRight(t, p, o, planning.SearchOptions{Start: start}, 6, 2, 0))
}

// An organisation whose only meeting is held by an interview kept from the
// schedule to start from is complete: the candidates served count it, and
// so does their bound, or a schedule a candidate short of the best would
// be the best there is.
func TestAnOrganisationCompletedByAnInterviewKeptIsCounted(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ron"}, {Name: "Rae"}},
		Candidates: []planning.Candidate{
			{Name: "Dee"}, {Name: "Ann"}, {Name: "Ben", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}},
		},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 1}, {Candidate: 2, Recruiter: 1},
		},
	}

	for _, obj := range []planning.Objective{planning.MaxCompleteCandidates, planning.MaxPriorities, planning.MaxUrgency} {
		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
			Objectives: []planning.Objective{obj},
		}
		start := &planning.Schedule{Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true,
		}}}

		q := *p
		q.Organisations, q.Candidates = slices.Clone(p.Organisations), slices.Clone(p.Candidates)

		if obj == planning.MaxUrgency { // only those on their last day count
			q.Organisations[0].DaysLeft, q.Candidates[1].DaysLeft, q.Candidates[2].DaysLeft = 1, 1, 1
		}

		// Three, and every search says so: Ann and Ben share Rae's two
		// hours, and Acme is complete already.
		require.Equal(t, 20, provenRight(t, &q, o, planning.SearchOptions{Start: start, Iterations: 2000}, 20, 3), obj)
	}
}

// The copies of a meeting of an organisation may differ between its
// delegates — a guest in one of them — and the meetings are bound by the
// copy that holds the most: Bea's, with Tom.
func TestTheMeetingsOfAnOrganisationAreBoundByItsFullestCopy(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates:    []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1, Meeting: 1},
			{Candidate: 1, Recruiter: 0, Shared: 1, Meeting: 1}, {Candidate: 1, Recruiter: 1, Shared: 1, Meeting: 1, Optional: true},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings},
	}
	require.NoError(t, p.Validate(o))

	require.Equal(t, 10, provenRight(t, p, o, planning.SearchOptions{}, 10, 2))
}

// A negative number of moves, patience or searches is refused: a negative
// patience stopped nothing, and the search ran on for ever.
func TestNegativeSearchSettingsAreRefused(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Ana"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}

	// The patience last: refused no more, it would never end.
	for _, so := range []planning.SearchOptions{{Iterations: -1}, {Iterations: 5, Workers: -2}, {Patience: -time.Second}} {
		_, err := planning.Search(context.Background(), p, planning.Options{}, so)
		require.EqualError(t, err, "planning: the iterations, the patience and the workers cannot be negative", "%+v", so)
	}
}

// Bea comes along to Ana's interview with Xavier and meets him on her own
// as well: two interviews of his, and Bea wants half an hour between hers.
// The search kept the gap between the interviews of other candidates only,
// and built a schedule its own check refused.
func TestARecruiterBroughtAlongKeepsTheirGapWithTheSameCandidate(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana"}, {Name: "Bea", MinGap: 30 * time.Minute}},
		Candidates: []planning.Candidate{{Name: "Xavier"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0, With: []int{1}}, {Candidate: 0, Recruiter: 1}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(10, 0), End: clock(12, 30)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit}, Objectives: []planning.Objective{planning.MaxMeetings, planning.MinSpan},
	}

	for seed := range uint64(10) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 2, s.Scores[0].Value, "seed %d", seed)
	}
}
