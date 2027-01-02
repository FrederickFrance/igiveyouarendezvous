package planning_test

import (
	"context"
	"fmt"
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
// hold against best, the interviews kept from a schedule to start from
// counted in both. It returns how many searches proved the last objective.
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

			if sc.Bound != 0 && sc.Objective.Maximised() {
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

// Alice is free on the first day only, and new interviews start on the
// second (Options.NotBefore): nothing the search can place is possible. Her
// interview kept on the first day holds her request all the same, and a
// request held is not among the impossible ones, which are of the requests
// left unscheduled.
func TestARequestHeldByAnInterviewKeptIsNotImpossible(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Mia"}},
		Candidates: []planning.Candidate{{Name: "Alice", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{Days: 2, NotBefore: 1, Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10})
	require.NoError(t, err)
	require.Equal(t, []int{0}, s.Impossible, "without it, nothing holds her")

	start := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(10, 0), End: clock(11, 0), Fixed: true,
	}}}

	s, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10, Start: start})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 1, "kept")
	require.Empty(t, s.Unscheduled)
	require.Empty(t, s.Impossible)
}

// R08: Acme's one shared meeting invites Sam as a guest, through Ana or
// through Bea. Nobody holds it in a schedule where Sam meets neither: no
// delegate is its holder then, and the empty schedule breaks no rule of the
// organisation, which "held by both" said it did.
func TestASharedMeetingOfGuestsAloneIsHeldByNobodyWhenNobodyCame(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates:    []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 1},
			{Candidate: 0, Recruiter: 0, Shared: 1, Optional: true}, {Candidate: 1, Recruiter: 0, Shared: 1, Optional: true},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}
	require.NoError(t, p.Validate(o))

	empty := &planning.Schedule{Unscheduled: []int{0, 1, 2}}
	require.NoError(t, planning.Check(p, o, empty))

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
}

// Sam meets Ana only from six to seven in the evening, when the day of the
// period has ended: the request can never be held. The search leaves it
// out, as Check would have it, where it read no time at all as any time;
// and Ana, who cannot meet everybody, meets nobody.
func TestARequestWhoseTimesAreAllOutsideTheDayIsNeverHeld(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Ana"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Availability: []planning.Interval{{Start: clock(18, 0), End: clock(19, 0)}}},
			{Candidate: 0, Recruiter: 1},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings},
	}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 100})
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, []int{0, 1}, s.Unscheduled, "seed %d: Sam is never there for her, and nobody is partly served", seed)
		require.Equal(t, []int{0}, s.Impossible, "seed %d: Sam's", seed)
	}
}

// An organisation is checked as a candidate is: a name, its own, and no
// negative priority or days left.
func TestAnOrganisationIsCheckedAsACandidateIs(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}
	problem := func(orgs ...planning.Organisation) *planning.Problem {
		return &planning.Problem{
			Recruiters:    []planning.Recruiter{{Name: "Sam"}},
			Candidates:    []planning.Candidate{{Name: "Ana"}, {Name: "Bea"}},
			Organisations: orgs,
			Requests:      []planning.Request{{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 0, Shared: 2}},
		}
	}

	require.NoError(t, problem(planning.Organisation{Name: "Acme", Members: []int{0}}, planning.Organisation{Name: "Bolt", Members: []int{1}}).Validate(o))

	for want, orgs := range map[string][]planning.Organisation{
		"organisation 0 has no name":            {{Members: []int{0}}, {Name: "Bolt", Members: []int{1}}},
		`two organisations are named "Acme"`:    {{Name: "Acme", Members: []int{0}}, {Name: "Acme", Members: []int{1}}},
		"organisation Acme: negative priority":  {{Name: "Acme", Members: []int{0}, Priority: -1}, {Name: "Bolt", Members: []int{1}}},
		"organisation Acme: negative days left": {{Name: "Acme", Members: []int{0}, DaysLeft: -2}, {Name: "Bolt", Members: []int{1}}},
	} {
		require.ErrorContains(t, problem(orgs...).Validate(o), want)
	}
}

// Every meeting lasts 45 minutes, and the step of 45 minutes holds them:
// the default length of an hour, which nobody takes, is no reason to
// refuse it. A recruiter's own default, taken by nobody either, neither.
func TestAStepNeedsToHoldTheLengthsInUseOnly(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam", Duration: 20 * time.Minute}},
		Candidates: []planning.Candidate{{Name: "Ana", Duration: 45 * time.Minute}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Step: 45 * time.Minute}
	require.NoError(t, p.Validate(o))

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 1)
	require.Equal(t, 45*time.Minute, s.Interviews[0].End-s.Interviews[0].Start)

	// Taken, it must be held.
	p.Candidates[0].Duration = 0
	require.EqualError(t, p.Validate(o), "planning: 20m0s is not a multiple of the step 45m0s (the length of the interviews of Sam)")
}

// The grid's errors say whose time it is: a length of a minute and a half,
// of Ana's interviews, is no whole number of minutes.
func TestTheErrorsOfTheGridSayWhoseTimeItIs(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Ana", Duration: 90 * time.Second}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}}
	require.EqualError(t, p.Validate(o), "planning: 1m30s is not a whole number of minutes (the length of the interviews of Ana)")
}

// Two meetings of Host and Camera, the first of any time, the second of
// rank 2, then Guest at rank 3, free at ten only: rank 2 at nine, Guest at
// ten, the other meeting at eleven is the one schedule. The two meetings
// are no twins to hold in their order, though nothing comes before either:
// held after the first, the one of rank 2 came after Guest.
func TestTwoMeetingsAtTwoRanksAreNoTwins(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Host"}, {Name: "Camera"}, {Name: "Guest", Availability: []planning.Interval{{Start: clock(10, 0), End: clock(11, 0)}}},
		},
		Candidates: []planning.Candidate{{Name: "Episode"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1},
			{Candidate: 0, Recruiter: 0, Meeting: 2, Rank: 2}, {Candidate: 0, Recruiter: 1, Meeting: 2, Rank: 2},
			{Candidate: 0, Recruiter: 2, Rank: 3},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		MaxGap: planning.Gap{Duration: planning.NoLimit},
	}

	for seed := range uint64(6) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
		require.NoError(t, err, "seed %d", seed)
		require.NoError(t, planning.Check(p, o, s))
		require.Empty(t, s.Unscheduled, "seed %d: the episode is planned", seed)
	}
}

// R12: four workers end on the same score with schedules of their own; the
// result is the first of them, whichever finished first, so the same
// seeds and moves give the same schedule run after run, and the last
// schedule told along the way is the result.
func TestTheWinnerOfATieIsTheFirstWorker(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}}}
	for c := range 6 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("C", c)})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c % 2})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings},
	}

	var first []planning.Interview

	for run := range 6 {
		var last *planning.Schedule

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
			Seed: 3, Iterations: 400, Workers: 4,
			Progress: func(pr planning.Progress) { last = pr.Schedule },
		})
		require.NoError(t, err)
		require.NotNil(t, last)
		require.Equal(t, s.Interviews, last.Interviews, "run %d: the last told is the result", run)

		if first == nil {
			first = s.Interviews
		}

		require.Equal(t, first, s.Interviews, "run %d: the same schedule", run)
	}
}

// Acme needs Sam and invites Tom, who never comes: Acme is complete with
// Sam, as a candidate is without their guest, in the scores of the search
// and in Evaluate. An organisation that only invites needs nothing, and is
// never complete, as a candidate who needs nothing is not.
func TestAnOrganisationIsCompleteWithoutItsGuest(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Sam"}, {Name: "Tom", Availability: []planning.Interval{}}},
		Candidates:    []planning.Candidate{{Name: "Ana"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 0, Recruiter: 1, Shared: 2, Optional: true},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings},
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.Equal(t, 1, s.Scores[0].Value, "Acme, without Tom")

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 1, scores[0].Value)

	// The search itself counts Acme complete without Tom: with nothing else
	// to gain, it holds Sam for Acme, and proves it.
	alone := o
	alone.Objectives = []planning.Objective{planning.MaxCompleteCandidates}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, alone, planning.SearchOptions{Seed: seed, Iterations: 200})
		require.NoError(t, err)
		require.Equal(t, 1, s.Scores[0].Value, "seed %d", seed)
		require.True(t, s.Scores[0].Proven, "seed %d", seed)
	}

	// Inviting alone, Acme needs nothing.
	p.Requests = p.Requests[1:]
	s, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200})
	require.NoError(t, err)
	require.Zero(t, s.Scores[0].Value)
}

// The reviews of 0.85: Ada's interviews are announced at half past nine and
// at half past twelve, off a grid of hours. The two hours between them hold
// two meetings from half past ten, which that grid does not have, and five
// of the seven candidates are met then: the four the search can hold are
// not said proven, nor is what they leave out.
func TestTheHoursBetweenInterviewsKeptOffTheGridAreNotLost(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	for c := range 7 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c})
	}

	keep := func(c, h, m int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(h, m), End: clock(h+1, m), Fixed: true}
	}
	so := planning.SearchOptions{Start: &planning.Schedule{Interviews: []planning.Interview{keep(0, 9, 30), keep(1, 12, 30)}}}

	for _, objective := range []planning.Objective{planning.MaxMeetings, planning.MaxCompleteCandidates} {
		o := planning.Options{
			Day: []planning.Interval{{Start: clock(8, 0), End: clock(14, 0)}}, Duration: time.Hour, Step: time.Hour,
			Objectives: []planning.Objective{objective},
		}
		require.Zero(t, provenRight(t, p, o, so, 3, 5), "%v", objective)

		o.Step = 30 * time.Minute
		require.Positive(t, provenRight(t, p, o, so, 3, 5), "%v, on a grid that has half past ten", objective)
	}

	// The shares count the candidates left with nothing: two of them, and
	// three on the grid of hours.
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(14, 0)}}, Duration: time.Hour, Step: time.Hour,
		Objectives: []planning.Objective{planning.MaxFairShare},
	}
	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Start: so.Start, Iterations: 300, Workers: 1})
	require.NoError(t, err)
	require.False(t, s.Scores[0].Proven)
}

// Bob alone and the jury Bob heads are two meetings, and two interviews: an
// interview that holds both is refused, whoever is named first in the jury,
// as the search has none. In a joint group, they may be joined.
func TestTwoMeetingsWithOneRecruiterAreTwoInterviews(t *testing.T) {
	t.Parallel()

	for _, jury := range [][2]int{{0, 1}, {1, 0}} {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Bob"}, {Name: "Ada"}}, Candidates: []planning.Candidate{{Name: "Xavier"}},
			Requests: []planning.Request{{Recruiter: jury[0], With: []int{jury[1]}}, {Recruiter: 0}},
		}
		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}, Duration: time.Hour, Step: time.Hour,
			Objectives: []planning.Objective{planning.MaxMeetings},
		}
		both := &planning.Schedule{Interviews: []planning.Interview{{
			Recruiters: []int{0, 1}, Requests: []int{0, 1}, Start: clock(9, 0), End: clock(10, 0),
		}}}
		require.Error(t, planning.Check(p, o, both), "the jury of %v", jury)
		require.Positive(t, provenRight(t, p, o, planning.SearchOptions{}, 3, 0), "no hour for two interviews")

		p.JointGroups = [][]int{{0, 1}}
		require.NoError(t, planning.Check(p, o, both), "the jury of %v", jury)
		require.Positive(t, provenRight(t, p, o, planning.SearchOptions{}, 3, 2))

		o.MaxJointSize = 1
		require.Error(t, planning.Check(p, o, both), "the jury of %v, one meeting at a time", jury)
		require.Positive(t, provenRight(t, p, o, planning.SearchOptions{}, 3, 0))

		o.MaxJointSize = 2
		require.NoError(t, planning.Check(p, o, both), "the jury of %v", jury)
	}
}

// The second review of 0.85: Ada's interviews with x and y are kept at half
// past eight and half past ten, off a grid of hours, and fill her first
// morning there. The hour between them holds z, and she comes one day: two,
// which is all that grid has, are not said proven.
func TestTheDaysOfInterviewsKeptOffTheGridAreNotProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}}, Candidates: []planning.Candidate{{Name: "x"}, {Name: "y"}, {Name: "z"}},
		Requests: []planning.Request{{Candidate: 0}, {Candidate: 1}, {Candidate: 2}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Days: 2, Duration: time.Hour, Step: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiters},
	}

	var kept []planning.Interview
	for c, h := range []int{8, 10} {
		kept = append(kept, planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(h, 30), End: clock(h+1, 30), Fixed: true})
	}

	so := planning.SearchOptions{Start: &planning.Schedule{Interviews: kept}}
	require.Zero(t, provenRight(t, p, o, so, 3, 3, 1))

	o.Step = 30 * time.Minute
	require.Positive(t, provenRight(t, p, o, so, 3, 3, 1))
}

// Ada receives two at once, and one of them is announced: her half-hour is
// not lost for the other, who joins the sitting. Bea has one of her own.
func TestTheSeatLeftInASittingKeptIsNotLost(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Capacity: 2}, {Name: "Bea"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}, {Candidate: 3, Recruiter: 1}},
	}

	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(9, 30), Fixed: true},
	}}

	for _, objectives := range [][]planning.Objective{
		{planning.MaxMeetings}, {planning.MaxCompleteCandidates, planning.MaxMeetings}, {planning.MaxFairShare, planning.MaxMeetings},
	} {
		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(9, 30)}}, Duration: 30 * time.Minute, Objectives: objectives,
		}

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 200, Workers: 1, Start: start})
		require.NoError(t, err)
		require.Len(t, s.Interviews, 3, "%v", objectives)

		for _, sc := range s.Scores {
			if sc.Bound != 0 && sc.Objective == planning.MaxMeetings {
				require.GreaterOrEqual(t, sc.Bound, 3, "%v: no bound under what is held", objectives)
			}
		}
	}
}
