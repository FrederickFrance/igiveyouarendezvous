package planning_test

import (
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

			best, _ := exhaustive(t, seed, p, o)
			requireBest(t, best, s.Scores, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)

			// A bound is a value no schedule beats: not even the best of all.
			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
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
			best, start := exhaustive(t, seed, p, o)

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed + 100, Iterations: 1, Start: start})
			require.NoError(t, err)

			got := make([]int, len(s.Scores))
			for i, sc := range s.Scores {
				got[i] = sc.Value
			}

			require.Equal(t, best, got, "seed %d", seed)
		})
	}
}

// exhaustiveResults keeps the exhaustive search of each seed, which both
// tests above need: it is the longest part of the tests.
var exhaustiveResults sync.Map // seed → *exhaustiveResult

type exhaustiveResult struct {
	once    sync.Once
	best    []int
	sched   *planning.Schedule
	givenUp bool // too large, in a deep run (see planning.DeepLimit)
}

// exhaustive returns bestSchedule for the problem of seed, computed once.
func exhaustive(t *testing.T, seed uint64, p *planning.Problem, o planning.Options) ([]int, *planning.Schedule) {
	t.Helper()

	return exhaustiveWithin(t, seed, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
}

// exhaustiveWithin is exhaustive with the limit of a deep run given, and
// what giving up does (see bestScheduleWithin). A problem given up skips
// the test that asked first, and leaves no result: the tests that ask after
// it give it up as well, and are not failed for want of one.
func exhaustiveWithin(
	t *testing.T, seed uint64, p *planning.Problem, o planning.Options, limit time.Duration, giveUp func(testing.TB, time.Duration),
) ([]int, *planning.Schedule) {
	t.Helper()

	v, _ := exhaustiveResults.LoadOrStore(seed, &exhaustiveResult{})
	r := v.(*exhaustiveResult)

	r.once.Do(func() {
		r.givenUp = true // until the search returns: giving up leaves from inside it
		r.best, r.sched = bestScheduleWithin(t, p, o, limit, giveUp)
		r.givenUp = false
	})

	if r.givenUp {
		giveUp(t, limit) // this test's comparison too: it does not return
	}

	require.NotNil(t, r.best, "the exhaustive search of seed %d failed", seed)

	sched := *r.sched
	sched.Interviews = slices.Clone(r.sched.Interviews)

	return r.best, &sched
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

// bestSchedule enumerates every schedule, starting on the half-hours of
// o.Day on the days that are not closed, and returns the best valid one and
// its scores, in the lexicographic order of the objectives. In a deep run,
// a problem with too many schedules to go through is given up, and the test
// skipped (see planning.DeepLimit).
func bestSchedule(t *testing.T, p *planning.Problem, o planning.Options) ([]int, *planning.Schedule) {
	t.Helper()

	return bestScheduleWithin(t, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
}

// bestScheduleWithin is bestSchedule with the limit of a deep run given,
// nought being none, and giveUp, which is called past it and must skip the
// test: planning.DeepTooLarge, which records the problem for the report of
// the deep run.
func bestScheduleWithin(
	t *testing.T, p *planning.Problem, o planning.Options, limit time.Duration, giveUp func(testing.TB, time.Duration),
) ([]int, *planning.Schedule) {
	t.Helper()

	deadline, schedules := time.Now().Add(limit), 0

	var starts []time.Duration

	for d := range max(1, o.Days) {
		if slices.Contains(o.Closed, d) {
			continue
		}

		for _, w := range o.Day {
			for start := w.Start; start < w.End; start += 30 * time.Minute {
				starts = append(starts, time.Duration(d)*planning.DayLength+start)
			}
		}
	}

	// The length of a meeting: its own, or the candidate's, or the
	// recruiter's; of an interview: its longest meeting.
	length := func(iv planning.Interview) time.Duration {
		d := time.Duration(0)

		for _, r := range iv.Requests {
			switch req := p.Requests[r]; {
			case req.Duration > 0:
				d = max(d, req.Duration)
			case p.Candidates[iv.Candidate].Duration > 0:
				d = max(d, p.Candidates[iv.Candidate].Duration)
			default:
				d = max(d, p.Recruiters[req.Recruiter].Duration)
			}
		}

		return d
	}

	var (
		best       []int
		bestSched  *planning.Schedule
		interviews []planning.Interview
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
			if planning.Check(p, o, s) != nil || !requiredServed(p, held) {
				return
			}

			scores, err := planning.Evaluate(p, o, s)
			require.NoError(t, err)

			if better(scores, best) {
				bestSched = s
				best = make([]int, len(scores))
				for i, sc := range scores {
					best[i] = sc.Value
				}
			}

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

	return best, bestSched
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

// requireBest requires the search to have found the best schedule, best,
// which an exhaustive search gave. A schedule better than the best is a
// defect, of the search or of the exhaustive search, wherever the problem
// comes from. A worse one fails the tests on the problems they always draw,
// where the search is known to find the best; in a deep run, on thousands of
// other problems, it is a miss of the heuristic, recorded and counted (see
// planning.DeepMissed), not a failure.
func requireBest(t *testing.T, best []int, scores []planning.Score, format string, args ...any) {
	t.Helper()

	got := make([]int, len(scores))
	for i, sc := range scores {
		got[i] = sc.Value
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

	planning.DeepMissed(t, "%v instead of %v; "+format, append([]any{got, best}, args...)...)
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
