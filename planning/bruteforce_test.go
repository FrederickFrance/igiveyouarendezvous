package planning_test

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestAgainstBruteForce compares Search with an exhaustive search on small
// random problems: every possible schedule is generated, Check filters the
// valid ones and Evaluate ranks them. This tests the rules, not only the
// search, and checks that the search finds these optima.
func TestAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			rnd := rand.New(rand.NewPCG(seed, 7))
			p, o := randomProblem(rnd)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))

			best := exhaustive(t, seed, p, o)
			requireBest(t, best, s.Scores, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)

			// A bound is a value no schedule beats: not even the best of all.
			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
				}
			}
		})
	}
}

// TestSearchKeepsAnOptimalStart gives the search the optimum found by the
// exhaustive search as its start: it must take it as it is.
func TestSearchKeepsAnOptimalStart(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			rnd := rand.New(rand.NewPCG(seed, 7))
			p, o := randomProblem(rnd)
			best := exhaustive(t, seed, p, o)

			start := best.sched

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed + 100, Iterations: 1, Start: start})
			require.NoError(t, err)

			got := make([]int, len(s.Scores))
			for i, sc := range s.Scores {
				got[i] = sc.Value
			}

			require.Equal(t, best.values, got, "seed %d", seed)
		})
	}
}

// exhaustiveResults keeps the exhaustive search of each seed, which both
// tests above need: it is the longest part of the tests.
var exhaustiveResults sync.Map // seed → *exhaustiveResult

type exhaustiveResult struct {
	once    sync.Once
	best    optimum
	givenUp bool // too large, in a deep run (see planning.DeepLimit)
}

// exhaustive returns bestSchedule for the problem of seed, computed once.
func exhaustive(t *testing.T, seed uint64, p *planning.Problem, o planning.Options) optimum {
	t.Helper()

	return exhaustiveWithin(t, seed, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
}

// exhaustiveWithin is exhaustive with the limit of a deep run given, and
// what giving up does (see bestScheduleWithin). A problem given up skips
// the test that asked first, and leaves no result: the tests that ask after
// it give it up as well, and are not failed for want of one.
func exhaustiveWithin(
	t *testing.T, seed uint64, p *planning.Problem, o planning.Options, limit time.Duration, giveUp func(testing.TB, time.Duration),
) optimum {
	t.Helper()

	v, _ := exhaustiveResults.LoadOrStore(seed, &exhaustiveResult{})
	r := v.(*exhaustiveResult)

	r.once.Do(func() {
		r.givenUp = true // until the search returns: giving up leaves from inside it
		r.best = bestScheduleWithin(t, p, o, limit, giveUp)
		r.givenUp = false
	})

	if r.givenUp {
		giveUp(t, limit) // this test's comparison too: it does not return
	}

	require.NotNil(t, r.best.values, "the exhaustive search of seed %d failed", seed)

	sched := *r.best.sched
	sched.Interviews = slices.Clone(r.best.sched.Interviews)
	best := r.best
	best.sched = &sched

	return best
}

// randomProblem draws 3 candidates and 3 recruiters on a 08:00-11:00 day.
func randomProblem(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{}
	windows := []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}, {Start: clock(8, 0), End: clock(9, 30)}, {Start: clock(9, 30), End: clock(11, 0)}}

	for h := range 3 {
		r := planning.Recruiter{Name: string(rune('P' + h)), Duration: []time.Duration{30 * time.Minute, time.Hour}[rnd.IntN(2)]}
		if rnd.IntN(3) == 0 {
			r.MinGap = 30 * time.Minute // a break after each of their interviews
		}
		if rnd.IntN(3) == 0 {
			r.Availability = []planning.Interval{windows[rnd.IntN(len(windows))]}
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	for c := range 3 {
		cand := planning.Candidate{Name: string(rune('A' + c)), Priority: []int{0, 1, 2}[rnd.IntN(3)], DaysLeft: rnd.IntN(4)}
		if rnd.IntN(4) == 0 {
			cand.Availability = []planning.Interval{windows[rnd.IntN(len(windows))]}
		}

		switch rnd.IntN(6) {
		case 0: // a meeting
			cand.Together = true
		case 1:
			cand.Duration = 30 * time.Minute
		}

		p.Candidates = append(p.Candidates, cand)

		for _, h := range rnd.Perm(3)[:1+rnd.IntN(2)] {
			r := planning.Request{Candidate: c, Recruiter: h}
			if !cand.Together && rnd.IntN(4) == 0 {
				r.Duration = 30 * time.Minute // a meeting of its own length
			}

			p.Requests = append(p.Requests, r)
		}
	}

	switch k := rnd.IntN(5); k {
	case 4: // a panel, so no joint group
		p.Panels = [][]int{{0, 1}}
	default:
		p.JointGroups = [][][]int{nil, {{0, 1, 2}}, {{0, 1}}, {{0, 1}, {1, 2}}}[k]
	}

	// Start with an objective that schedules something, then any order.
	all := withoutLater(withoutTeams(planning.AllObjectives()))
	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	for i, obj := range all {
		if obj == planning.MaxCompleteCandidates || obj == planning.MaxMeetings {
			all[0], all[i] = all[i], all[0]

			break
		}
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, 30 * time.Minute, planning.NoLimit}[rnd.IntN(3)]},
		Objectives: all[:3+rnd.IntN(4)],
	}

	if rnd.IntN(3) == 0 {
		o.Breaks = []planning.Interval{{Start: clock(9, 30), End: clock(10, 0)}}
	}

	if rnd.IntN(3) == 0 { // places, and the recruiters travel between them
		for c := range p.Candidates {
			p.Candidates[c].Place = []string{"", "Lyon", "Paris", "Nice"}[rnd.IntN(4)]
		}

		p.Travel = planning.Travel{Default: new(time.Hour), Journeys: []planning.Journey{{From: "Lyon", To: "Paris", Duration: 30 * time.Minute}}}
	}

	if rnd.IntN(4) == 0 { // A meets a recruiter twice: with another one, then alone
		p.Requests = slices.DeleteFunc(p.Requests, func(r planning.Request) bool { return r.Candidate == 0 })
		p.Candidates[0].Together = false

		pair := rnd.Perm(3)[:2]
		p.Requests = append(p.Requests,
			planning.Request{Candidate: 0, Recruiter: pair[0], Meeting: 1},
			planning.Request{Candidate: 0, Recruiter: pair[1], Meeting: 1},
			planning.Request{Candidate: 0, Recruiter: pair[0], Meeting: 2},
		)

		if len(p.Requests) > 6 { // keeps the exhaustive search short: B, who has two, loses one
			b := slices.IndexFunc(p.Requests, func(r planning.Request) bool { return r.Candidate == 1 })
			p.Requests = slices.Delete(p.Requests, b, b+1)
		}
	}

	return p, o
}

// bruteStep is the step of the exhaustive search, half an hour (see
// bestSchedule).
const bruteStep = 30 * time.Minute

// bestSchedule enumerates every schedule, starting on the half-hours of
// o.Day on the days that are not closed, and returns the best valid one and
// its scores, in the lexicographic order of the objectives. In a deep run,
// a problem with too many schedules to go through is given up, and the test
// skipped (see planning.DeepLimit).
func bestSchedule(t *testing.T, p *planning.Problem, o planning.Options) optimum {
	t.Helper()

	return bestScheduleWithin(t, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
}

// bestScheduleWithin is bestSchedule with the limit of a deep run given,
// nought being none, and giveUp, which is called past it and must skip the
// test: planning.DeepTooLarge, which records the problem for the report of
// the deep run.
func bestScheduleWithin(
	t *testing.T, p *planning.Problem, o planning.Options, limit time.Duration, giveUp func(testing.TB, time.Duration),
) optimum {
	t.Helper()

	return bestScheduleKeeping(t, p, o, limit, giveUp, nil)
}

// bestScheduleKeeping is bestScheduleWithin among the schedules that hold
// every interview of kept, its candidate, requests and start: the schedules
// a search that keeps them can reach (see SearchOptions.Start).
func bestScheduleKeeping(
	t *testing.T, p *planning.Problem, o planning.Options, limit time.Duration, giveUp func(testing.TB, time.Duration),
	kept []planning.Interview,
) optimum {
	t.Helper()

	deadline, schedules := time.Now().Add(limit), 0

	var starts []time.Duration

	for d := range max(1, o.Days) {
		if slices.Contains(o.Closed, d) {
			continue
		}

		for _, w := range o.Day {
			for start := w.Start; start < w.End; start += bruteStep {
				starts = append(starts, time.Duration(d)*planning.DayLength+start)
			}
		}
	}

	// The length of a meeting: its own, or the candidate's, or the
	// recruiter's, or that of the options, or the default one; of an
	// interview: its longest meeting.
	length := func(iv planning.Interview) time.Duration {
		d := time.Duration(0)

		for _, r := range iv.Requests {
			switch req := p.Requests[r]; {
			case req.Duration > 0:
				d = max(d, req.Duration)
			case p.Candidates[iv.Candidate].Duration > 0:
				d = max(d, p.Candidates[iv.Candidate].Duration)
			default:
				d = max(d, cmp.Or(p.Recruiters[req.Recruiter].Duration, o.Duration, planning.DefaultDuration))
			}
		}

		return d
	}

	var (
		best       []int
		each       []int
		bestSched  *planning.Schedule
		interviews []planning.Interview
		fewestOver = -1 // the fewest candidates called back past the cap so far
	)

	held := make([]bool, len(p.Requests))

	// join returns the recruiters of an interview once request req is held
	// in it: its recruiter and those it brings along (see Request.With),
	// each once when requests bring people, since somebody the candidate
	// also meets on their own account is then there once.
	brings := slices.ContainsFunc(p.Requests, func(r planning.Request) bool { return len(r.With) > 0 })
	join := func(recruiters []int, req planning.Request) []int {
		out := slices.Clone(recruiters)
		if !brings || !slices.Contains(out, req.Recruiter) {
			out = append(out, req.Recruiter)
		}

		for _, h := range req.With {
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}

		slices.Sort(out)

		return out
	}

	var walk func(r int)

	walk = func(r int) {
		if r == len(p.Requests) {
			// The clock, every few hundred schedules: reading it for each
			// would take longer than going through them.
			schedules++
			if limit > 0 && schedules%256 == 0 && time.Now().After(deadline) {
				giveUp(t, limit) // skips the test: it does not return
			}

			s := &planning.Schedule{Interviews: slices.Clone(interviews)}
			for i := range s.Interviews {
				s.Interviews[i].End = s.Interviews[i].Start + length(s.Interviews[i])
			}

			for i, h := range held {
				if !h {
					s.Unscheduled = append(s.Unscheduled, i)
				}
			}

			// A schedule without a required candidate is no answer: Search
			// refuses to return one, so it is not among those to rank.
			if planning.Check(p, o, s) != nil || !requiredServed(p, held) || !holdsAll(s, kept) {
				return
			}

			// The candidates called back past the cap come before every
			// objective: only the schedules with the fewest are ranked.
			over := pastTheCalls(p, o, s)

			switch {
			case fewestOver >= 0 && over > fewestOver:
				return
			case over < fewestOver:
				best, each = nil, nil
			}

			fewestOver = over

			scores, err := planning.Evaluate(p, o, s)
			require.NoError(t, err)

			if better(scores, best) {
				bestSched = s
				best = make([]int, len(scores))
				for i, sc := range scores {
					best[i] = sc.Value
				}
			}

			each = bestOfEach(each, scores)

			return
		}

		req := p.Requests[r]

		walk(r + 1) // not held

		held[r] = true

		for i := range interviews { // with an interview of the same candidate
			if interviews[i].Candidate != req.Candidate {
				continue
			}

			saved := interviews[i]
			interviews[i].Requests = append(slices.Clone(saved.Requests), r)
			interviews[i].Recruiters = join(saved.Recruiters, req)
			walk(r + 1)
			interviews[i] = saved
		}

		for _, start := range starts { // in an interview of its own
			interviews = append(interviews, planning.Interview{
				Candidate: req.Candidate, Recruiters: join(nil, req), Requests: []int{r}, Start: start,
			})
			walk(r + 1)
			interviews = interviews[:len(interviews)-1]
		}

		held[r] = false
	}

	walk(0)

	return optimum{values: best, each: each, sched: bestSched, problem: p, options: o}
}

// pastTheCalls returns how many candidates more than Options.MostCalled
// schedule s calls back; 0 without a cap.
func pastTheCalls(p *planning.Problem, o planning.Options, s *planning.Schedule) int {
	if o.MostCalled == nil {
		return 0
	}

	return max(0, len(p.Called(o.Previous, s))-*o.MostCalled)
}

// holdsAll tells whether schedule s holds every interview of kept: the same
// candidate, the same requests, from the same start.
func holdsAll(s *planning.Schedule, kept []planning.Interview) bool {
	for _, k := range kept {
		if !slices.ContainsFunc(s.Interviews, func(iv planning.Interview) bool {
			return iv.Candidate == k.Candidate && iv.Start == k.Start &&
				slices.Equal(slices.Sorted(slices.Values(iv.Requests)), slices.Sorted(slices.Values(k.Requests)))
		}) {
			return false
		}
	}

	return true
}

// bestOfEach returns each, the best value of every criterion so far,
// with those of scores, a schedule more, taken in where they are better.
func bestOfEach(each []int, scores []planning.Score) []int {
	if each == nil {
		each = make([]int, len(scores))
		for i, sc := range scores {
			each[i] = sc.Value
		}
	}

	for i, sc := range scores {
		a, b := sc.Value, each[i]
		if sc.Objective.Maximised() {
			a, b = -a, -b
		}

		if a < b {
			each[i] = sc.Value
		}
	}

	return each
}

// optimum is what the exhaustive search finds: the values of the best
// schedule there is, objective by objective, that schedule, and, criterion
// by criterion, the best value of any valid schedule, the lexicographic
// order aside. A bound is a value no schedule beats, whatever comes before
// it: each is what it is held to.
type optimum struct {
	values []int
	each   []int
	sched  *planning.Schedule

	// The problem the schedule is the best of, for keptFrom.
	problem *planning.Problem
	options planning.Options
}

// keptFrom returns the values of the schedule the search gives from the
// best schedule there is, in one move, or nil when the optimum has no
// problem to search again. The search keeps a schedule to start from
// unless it finds better: one that gives the best up is a defect of the
// search, whatever a heuristic may miss on its own.
//
// The best schedule is searched again on a grid that holds it (see
// gridOfTheBest): the search drops what is off its grid, as it says it does
// (see planning.Clean), and that is no schedule given up.
func keptFrom(t testing.TB, oracle optimum) []int {
	t.Helper()

	if oracle.problem == nil || oracle.sched == nil {
		return nil
	}

	o, _ := gridOfTheBest(t, oracle)

	s, err := planning.Search(context.Background(), oracle.problem, o,
		planning.SearchOptions{Seed: 1, Iterations: 1, Workers: 1, Start: oracle.sched})
	require.NoError(t, err, "searching again from the best schedule")

	kept := make([]int, len(s.Scores))
	for i, sc := range s.Scores {
		kept[i] = sc.Value
	}

	return kept
}

// gridOfTheBest returns the options under which the search can hold the
// best schedule of oracle, and whether they are not its own: the exhaustive
// search starts the interviews on the half-hours (see bestSchedule), and the
// search on the coarsest grid that divides the lengths and the windows of
// the problem, every hour when all of them are whole hours. The best
// schedule may then start on a half-hour, which a maximum gap of 30 minutes
// makes worth it and does not put in the grid (see Problem.Doubts): out of
// the reach of the search, by its grid and not by its moves. The options
// returned then write the step that holds both grids. A step the problem
// writes itself is left alone: the best schedule is to be on it.
func gridOfTheBest(t testing.TB, oracle optimum) (planning.Options, bool) {
	t.Helper()

	o := oracle.options

	step, off, err := planning.GridOf(oracle.problem, o, oracle.sched)
	require.NoError(t, err, "the grid of the search")

	if !off || o.Step > 0 {
		return o, false
	}

	o.Step = bruteStep
	for step%o.Step != 0 { // the largest step that divides both
		step, o.Step = o.Step, step%o.Step
	}

	return o, true
}

// requiredServed tells whether every required candidate holds all they
// cannot do without, counted here without the help of the library: each
// request that is not optional, and one alternative of each such choice.
func requiredServed(p *planning.Problem, held []bool) bool {
	type choice struct{ candidate, meeting, choice int }

	made := map[choice]bool{}

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Choice > 0 && held[r] {
			made[choice{req.Candidate, req.Meeting, req.Choice}] = true
		}
	}

	for r := range p.Requests {
		req := &p.Requests[r]
		if !p.Candidates[req.Candidate].Required || req.Optional || held[r] {
			continue
		}

		if req.Choice == 0 || !made[choice{req.Candidate, req.Meeting, req.Choice}] {
			return false
		}
	}

	return true
}

// requireBest requires the search to have found the best schedule, which
// the exhaustive search gave (see optimum). A schedule better than the best
// is a defect, of the search or of the exhaustive search, wherever the
// problem comes from; so is a score said proven at another value than the
// best, and a bound that a valid schedule beats. A worse schedule fails the
// tests on the problems they always draw, where the search is known to find
// the best; in a deep run, on thousands of other problems, it is a miss of
// the heuristic, recorded and counted (see planning.DeepMissed), not a
// failure.
func requireBest(t testing.TB, oracle optimum, scores []planning.Score, format string, args ...any) {
	t.Helper()

	best := oracle.values

	// A bound holds against every schedule, the best of each criterion on
	// its own included: what comes before it does not matter to it.
	if i := wrongBound(scores, oracle.each); i >= 0 {
		t.Fatalf("the bound %d of objective %d is beaten by a valid schedule, which has %d; "+format,
			append([]any{scores[i].Bound, i + 1, oracle.each[i]}, args...)...)
	}

	got := make([]int, len(scores))
	for i, sc := range scores {
		got[i] = sc.Value
	}

	// What the search says is proven is the best there is: a proof that is
	// wrong is a defect wherever the problem comes from, and no miss of the
	// heuristic.
	if i := wrongProof(scores, best); i >= 0 {
		t.Fatalf("objective %d is said proven at %d, and the best schedule has %d: %v against %v; "+format,
			append([]any{i + 1, got[i], best[i], got, best}, args...)...)
	}

	if slices.Equal(best, got) {
		return
	}

	if better(scores, best) {
		t.Fatalf("the search beat the exhaustive search: %v against %v; "+format, append([]any{got, best}, args...)...)
	}

	if planning.UsualSeeds() {
		require.Equal(t, best, got, append([]any{format}, args...)...)

		return
	}

	// A miss is the heuristic's only when the search, given the best, keeps
	// it: otherwise the search cannot hold or does not see the best, and no
	// number of moves would have found it.
	if kept := keptFrom(t, oracle); kept != nil && !slices.Equal(kept, best) {
		t.Fatalf("the search gives the best schedule up: %v from it, against %v; "+format, append([]any{kept, best}, args...)...)
	}

	// The best schedule may be off the grid of the search: the miss is then
	// noted so, the grid alone being perhaps what the search missed it by.
	// The note does not tell whether it found the best its grid holds.
	if oracle.problem != nil && oracle.sched != nil {
		if _, off := gridOfTheBest(t, oracle); off {
			planning.DeepMissed(t, "%v instead of %v, which is off the grid of the search; "+format, append([]any{got, best}, args...)...)

			return
		}
	}

	planning.DeepMissed(t, "%v instead of %v; "+format, append([]any{got, best}, args...)...)
}

// wrongBound returns the first objective whose bound in scores is beaten
// by each, the best value of a valid schedule criterion by criterion, or
// -1. A bound of nought is no bound.
func wrongBound(scores []planning.Score, each []int) int {
	for i, sc := range scores {
		if sc.Bound != 0 && i < len(each) && better([]planning.Score{{Objective: sc.Objective, Value: each[i]}}, []int{sc.Bound}) {
			return i
		}
	}

	return -1
}

// wrongProof returns the first objective that scores say is proven at a
// value that is not the one of best, the best schedule there is, or -1. A
// proof holds given the objectives before it, so the first one that is not
// said proven ends what there is to check.
func wrongProof(scores []planning.Score, best []int) int {
	for i, sc := range scores {
		if !sc.Proven {
			break
		}

		if sc.Value != best[i] {
			return i
		}
	}

	return -1
}

// The exhaustive comparisons tell a proof that is wrong from a schedule
// that is merely not the best: the first objective said proven at another
// value than the best there is, and nothing past the first objective that
// is not said proven.
func TestAProofThatIsWrongIsTold(t *testing.T) {
	t.Parallel()

	scores := func(values []int, proven ...bool) []planning.Score {
		out := make([]planning.Score, len(values))
		for i, v := range values {
			out[i] = planning.Score{Objective: planning.MinInterviews, Value: v, Proven: i < len(proven) && proven[i]}
		}

		return out
	}

	best := []int{3, 60, 5}

	require.Equal(t, -1, wrongProof(scores([]int{3, 60, 5}, true, true, true), best))
	require.Equal(t, -1, wrongProof(scores([]int{3, 90, 7}), best), "worse, and not said proven")
	require.Equal(t, -1, wrongProof(scores([]int{3, 90, 7}, true), best), "the first is the best there is")
	require.Equal(t, 1, wrongProof(scores([]int{3, 90, 5}, true, true, true), best))
	require.Equal(t, 0, wrongProof(scores([]int{2, 60, 5}, true), best))
	require.Equal(t, 2, wrongProof(scores([]int{3, 60, 4}, true, true, true), best), "better than the best there is")
	require.Equal(t, -1, wrongProof(scores([]int{3, 90, 7}, true, false, true), best), "what follows an objective not proven is not proven")

	// And the comparison fails for good on it, naming the objective and
	// the problem, where the best schedule passes.
	told := &failedForGood{TB: t}
	require.Panics(t, func() {
		requireBest(told, optimum{values: best, each: best}, scores([]int{3, 90, 5}, true, true, true), "seed %d", 7)
	})
	require.Contains(t, told.message, "objective 2 is said proven at 90, and the best schedule has 60")
	require.Contains(t, told.message, "seed 7")

	told = &failedForGood{TB: t}
	require.NotPanics(t, func() {
		requireBest(told, optimum{values: best, each: best}, scores([]int{3, 60, 5}, true, true, true), "seed %d", 7)
	})
	require.Empty(t, told.message)
}

// The search given the best schedule there is keeps it, in one move: what
// tells a miss of the heuristic from a defect in a deep run. Without a
// problem, there is nothing to search again.
func TestKeptFromTheBestIsTheBest(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range uint64(5) {
		p, o := randomJuries(rand.New(rand.NewPCG(seed, 61)))
		best := bestSchedule(t, p, o)

		require.Equal(t, best.values, keptFrom(t, best), "seed %d", seed)
	}

	require.Nil(t, keptFrom(t, optimum{values: []int{1}}))
}

// failedForGood is a test that keeps what it is failed for good with, and
// leaves the comparison there, by a panic where a test leaves for good.
type failedForGood struct {
	testing.TB

	message string
}

func (f *failedForGood) Fatalf(format string, args ...any) {
	f.message = fmt.Sprintf(format, args...)

	panic(f)
}

// better compares lexicographically; the first two objectives are maximised.
func better(scores []planning.Score, best []int) bool {
	if best == nil {
		return true
	}

	for i, sc := range scores {
		a, b := sc.Value, best[i]
		if sc.Objective.Maximised() {
			a, b = -a, -b
		}

		if a != b {
			return a < b
		}
	}

	return false
}

// The exhaustive search gives a meeting the length of the options when
// nobody gives it one: otherwise its meetings last no time, no schedule
// that holds one is valid, and the best it finds is the empty one.
func TestTheExhaustiveSearchTakesTheLengthOfTheOptions(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}},
		Candidates: []planning.Candidate{{Name: "Bob"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0, Optional: true}},
	}

	for _, d := range []time.Duration{0, 90 * time.Minute} {
		o := planning.Options{
			Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
			Duration:   d,
			Objectives: []planning.Objective{planning.MaxMeetings},
		}

		oracle := bestScheduleWithin(t, p, o, 0, planning.DeepTooLarge)

		require.Equal(t, []int{1}, oracle.values, "length %v", d)
		require.Len(t, oracle.sched.Interviews, 1, "length %v", d)

		iv := oracle.sched.Interviews[0]
		require.Equal(t, cmp.Or(d, planning.DefaultDuration), iv.End-iv.Start, "length %v", d)
	}
}

// requireShareBounds requires the bounds of the shares the search starts
// from, which stay out of Score.Bound, to be beaten by no schedule: on each
// share objective of scores, the counts of the bound, the least share
// first, are lexicographically no greater than those of the best schedule
// there is (the oracle), whatever comes before. A bound that is is wrong,
// and may prove a worse schedule the best (see planning.InternalBounds).
func requireShareBounds(t testing.TB, p *planning.Problem, o planning.Options, oracle optimum, scores []planning.Score, format string, args ...any) {
	t.Helper()

	bounds, err := planning.InternalBounds(p, o)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(bounds), len(scores))

	for _, obj := range []planning.Objective{planning.MaxFairShare, planning.MaxRecruiterFairShare} {
		for i, sc := range scores {
			if sc.Objective != obj {
				continue
			}

			if bounds[i] != oracle.values[i] {
				require.Less(t, bounds[i], oracle.values[i], append([]any{"%v at %d/%d: the bound %d beats the best schedule, %d; " + format,
					obj, sc.Held, sc.Asked, bounds[i], oracle.values[i]}, args...)...)

				break
			}
		}
	}
}
