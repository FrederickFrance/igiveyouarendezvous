package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// mixedLengths draws a morning of interviews of 20, 30 and 45 minutes, by
// recruiter: three to five recruiters, six to fifteen candidates who each
// meet two or three of them, more than the morning holds for some draws,
// with the maximum gap given.
func mixedLengths(rnd *rand.Rand, gap Gap) (*Problem, Options) {
	lengths := []time.Duration{20 * time.Minute, 30 * time.Minute, 45 * time.Minute}
	p := &Problem{}

	for h := range 3 + rnd.IntN(3) {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: fmt.Sprintf("R%d", h+1), Duration: lengths[rnd.IntN(len(lengths))]})
	}

	p.Recruiters[0].Duration, p.Recruiters[1].Duration = lengths[0], lengths[2] // two lengths at least

	for c := range 6 + rnd.IntN(10) {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprintf("C%d", c+1)})

		for _, h := range rnd.Perm(len(p.Recruiters))[:2+rnd.IntN(2)] {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	return p, Options{Day: []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}, MaxGap: gap}
}

// MixedLengths is mixedLengths, for the tests of the package from outside.
func MixedLengths(rnd *rand.Rand, gap Gap) (*Problem, Options) { return mixedLengths(rnd, gap) }

// starting returns a searcher of the problem, with nothing placed, and its
// long instance when the meetings have two lengths.
func starting(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, seed)
	s.apply(prepare(in, nil))
	s.long = in.long()

	return s
}

// longStarted makes the long start of a searcher of the problem as
// longStart does, and returns the searcher, the candidates who kept the plan
// of the long problem, and the order they were all placed in. The start is
// the one construct makes for the same seed.
func longStarted(t *testing.T, p *Problem, o Options, seed uint64) (*searcher, []int, []int) {
	t.Helper()

	s := starting(t, p, o, seed)
	require.NotNil(t, s.long, "two lengths")

	var kept []int

	order := s.toPlace()
	long := s.longGreedy()

	for _, c := range order {
		if !s.needed[c] && s.placeLong(c, long) {
			kept = append(kept, c)
		} else {
			s.placeFirst(c)
		}
	}

	whole := starting(t, p, o, seed)
	require.Equal(t, order, whole.construct(), "the order of the construction")
	require.Equal(t, s.plans, whole.plans, "the start of the construction")

	return s, kept, order
}

// LongKept returns how many candidates keep the plan of the long problem
// in the start of the search of that seed, for the tests of the package
// from outside; nought when every meeting lasts the same.
func LongKept(t *testing.T, p *Problem, o Options, seed uint64) int {
	t.Helper()

	if q, d := p.withDesks(); d != nil {
		p = q
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	if in.long() == nil {
		return 0
	}

	_, kept, _ := longStarted(t, p, o, seed)

	return len(kept)
}

// TwoLengths tells whether the meetings of the problem have two lengths at
// least, for the tests of the package from outside.
func TwoLengths(p *Problem, o Options) bool {
	_, ok := p.long(o)

	return ok
}

// apart counts the pairs of interviews of the candidates among, of one
// candidate or with a common recruiter, whose starts are less than slots
// apart; every candidate when among is nil.
func apart(s *searcher, slots int, among []int) (pairs, near int) {
	var all []placed

	for c, plan := range s.plans {
		if among == nil || slices.Contains(among, c) {
			all = append(all, plan...)
		}
	}

	for i, a := range all {
		for _, b := range all[i+1:] {
			oa, ob := &s.in.options[a.option], &s.in.options[b.option]
			if oa.candidate != ob.candidate && !shareAny(oa.recruiters, ob.recruiters) {
				continue
			}

			pairs++

			if d := a.start - b.start; d < slots && -d < slots {
				near++
			}
		}
	}

	return pairs, near
}

// requireRules checks the schedule the searcher holds against the rules.
func requireRules(t *testing.T, s *searcher, context string, args ...any) {
	t.Helper()

	s.best = s.snapshot()
	require.NoError(t, checkRules(s.in.p, s.in.o, s.schedule()), append([]any{context}, args...)...)
}

// With no limit on the gaps, the candidates who keep the plan of the long
// problem are placed as if every meeting lasted the longest one: two of
// their interviews, of one candidate or of one recruiter, never start
// closer than that length, where the usual greedy packs the short ones.
// Everybody is placed in the order of the greedy, at the plan of the long
// problem or at the first place found; the schedule holds the rules, and
// each candidate placed has all their meetings.
func TestTheLongStartPlacesAsIfEveryMeetingLastedTheLongest(t *testing.T) {
	t.Parallel()

	packed, first := 0, 0

	for seed := range uint64(30) {
		p, o := mixedLengths(rand.New(rand.NewPCG(seed, 62)), Gap{Duration: NoLimit})

		s, kept, order := longStarted(t, p, o, seed)

		longest := s.long.options[0].length
		require.Equal(t, int(45*time.Minute/s.in.g.step), longest)

		for _, opt := range s.long.options {
			require.Equal(t, longest, opt.length, "seed %d: every meeting of the long problem lasts the longest", seed)
		}

		require.NotEmpty(t, kept, "seed %d", seed)
		require.Len(t, order, len(p.Candidates), "seed %d: everybody has a turn, once", seed)

		pairs, near := apart(s, longest, kept)
		require.Positive(t, pairs, "seed %d", seed)
		require.Zero(t, near, "seed %d: as long meetings, none would overlap", seed)
		requireRules(t, s, "seed %d", seed)

		for c, plan := range s.plans {
			if len(plan) > 0 {
				require.Len(t, plan, len(s.in.requestsOf[c]), "seed %d: candidate %d has all their meetings", seed, c)
			} else {
				require.NotContains(t, kept, c, "seed %d", seed)
			}
		}

		if len(kept) < len(order) {
			first++
		}

		// The same order as the greedy's, which the same seed draws.
		usual := starting(t, p, o, seed)
		usual.long = nil
		require.Equal(t, order, usual.construct(), "seed %d: the order of the greedy", seed)

		if _, near := apart(usual, longest, nil); near > 0 {
			packed++
		}
	}

	require.Positive(t, packed, "the usual greedy places short interviews closer than the longest length")
	require.Positive(t, first, "candidates whose long plan does not hold are placed at the first place found")
}

// When the interviews of a candidate follow each other without a break, or
// nearly, a plan of long meetings has holes once they last what they do:
// each interview is then brought forward to the latest start the gap
// allows, and the candidate keeps that plan. Without that, only the
// candidates whose interviews but the last are the longest could keep
// theirs.
func TestTheLongStartTightensThePlansToTheGaps(t *testing.T) {
	t.Parallel()

	for _, gap := range []time.Duration{0, 10 * time.Minute} {
		tightened := 0

		for seed := range uint64(30) {
			p, o := mixedLengths(rand.New(rand.NewPCG(seed, 63)), Gap{Duration: gap})

			s, kept, _ := longStarted(t, p, o, seed)
			longest := s.long.options[0].length

			requireRules(t, s, "gap %v, seed %d", gap, seed)

			for _, c := range kept {
				for i, pl := range s.plans[c][:len(s.plans[c])-1] {
					length := s.in.options[pl.option].length
					wait := s.plans[c][i+1].start - pl.start - length
					require.LessOrEqual(t, wait, int(gap/s.in.g.step), "gap %v, seed %d", gap, seed)

					if length < longest {
						tightened++
					}
				}
			}
		}

		require.Positive(t, tightened, "gap %v: candidates whose interviews were brought forward", gap)
	}
}

// A candidate who is required keeps their turn, the first: one who has no
// plan in the long problem, being there for half an hour when the longest
// meeting lasts an hour, is placed at once at the first place found, before
// the others take their recruiter at that time. Placed after them, they
// were left out, and a search of a few moves ended on an error.
func TestTheLongStartKeepsTheTurnOfTheRequired(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "R", Duration: 30 * time.Minute}, {Name: "Q", Duration: time.Hour}},
		Candidates: []Candidate{
			{Name: "Train", Required: true, Availability: []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute}}},
			{Name: "D"},
		},
		Requests: []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}},
	}

	for c := 2; c < 22; c++ {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprintf("C%d", c)})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0})
	}

	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}}

	pr := DefaultProfile()
	pr.LongStart = true

	for seed := range uint64(20) {
		s, kept, order := longStarted(t, p, o, seed)
		require.Equal(t, 0, order[0], "seed %d: the required candidate first", seed)
		require.NotContains(t, kept, 0, "seed %d: no plan of an hour in half an hour", seed)
		require.Len(t, s.plans[0], 1, "seed %d: placed all the same", seed)
		require.NotEmpty(t, kept, "seed %d", seed)

		for _, moves := range []int{1, 5} {
			sched, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: moves, Workers: 1, Profile: &pr})
			require.NoError(t, err, "seed %d, %d moves", seed, moves)
			require.NoError(t, Check(p, o, sched))
		}
	}
}

// tighten moves an interview to the latest start the maximum gap allows
// after the one before, and tells when it has nothing to move, when the
// gap is in days or without limit, or when that start is not one the
// meeting may have.
func TestTightenBringsAnInterviewForwardToTheGap(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Short", Duration: 20 * time.Minute}, {Name: "Long", Duration: 45 * time.Minute}},
		Candidates: []Candidate{{Name: "Ada"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, MaxGap: Gap{Duration: 10 * time.Minute}}

	planOf := func(s *searcher, short, long time.Duration) []placed {
		t.Helper()

		var plan []placed

		for _, m := range []struct {
			h  int
			at time.Duration
		}{{0, short}, {1, long}} {
			o := s.optionsOf[0][slices.IndexFunc(s.optionsOf[0], func(o int) bool { return slices.Equal(s.in.options[o].recruiters, []int{m.h}) })]
			start, ok := s.in.g.slot(m.at)
			require.True(t, ok)

			plan = append(plan, placed{option: o, start: start})
		}

		return plan
	}

	s := starting(t, p, o, 1)
	require.Equal(t, 5*time.Minute, s.in.g.step)

	at := func(pl placed) time.Duration { return s.in.g.time(pl.start) }

	plan := planOf(s, 9*time.Hour, 9*time.Hour+45*time.Minute) // as two meetings of 45 minutes
	require.False(t, s.fit(0, plan), "25 minutes between them")
	require.True(t, s.tighten(plan))
	require.Equal(t, 9*time.Hour+30*time.Minute, at(plan[1]), "ten minutes after the first ends")
	require.Equal(t, 9*time.Hour, at(plan[0]))
	require.True(t, s.fit(0, plan))

	require.False(t, s.tighten(plan), "nothing to move")

	for _, g := range []Gap{{Duration: NoLimit}, {Days: 1}} {
		o := o
		o.MaxGap = g
		s := starting(t, p, o, 1)
		plan := planOf(s, 9*time.Hour, 11*time.Hour)
		require.False(t, s.tighten(plan), "%v", g)
		require.Equal(t, 11*time.Hour, s.in.g.time(plan[1].start))
	}

	// The long meeting may not start before ten: 09:30 is no start of its.
	late := *p
	late.Recruiters = slices.Clone(p.Recruiters)
	late.Recruiters[1].Availability = []Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}

	s = starting(t, &late, o, 1)
	plan = planOf(s, 9*time.Hour, 10*time.Hour)
	require.False(t, s.tighten(plan))
	require.Equal(t, 10*time.Hour, s.in.g.time(plan[1].start), "left where it was")

	// Over two days, the day after is no start of the same day.
	two := o
	two.Days = 2
	s = starting(t, p, two, 1)
	plan = planOf(s, 9*time.Hour, DayLength+9*time.Hour)
	require.False(t, s.tighten(plan))
}

// The long problem gives every meeting the longest length where the
// lengths are written, of a recruiter, of a candidate or of a request, and
// leaves the problem as it was; there is none when they all last the same.
func TestTheLongProblemLastsTheLongestEverywhere(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "P"}, {Name: "Q", Duration: 40 * time.Minute}},
		Candidates: []Candidate{{Name: "A"}, {Name: "B", Duration: 10 * time.Minute}, {Name: "C"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1},
			{Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 1, Duration: 50 * time.Minute},
			{Candidate: 2, Recruiter: 0, Duration: 15 * time.Minute},
		},
	}
	o := Options{Duration: 20 * time.Minute}

	q, ok := p.long(o)
	require.True(t, ok)

	for r := range q.Requests {
		require.Equal(t, 50*time.Minute, q.requestDuration(r, o), "request %d", r)
		require.Equal(t, 50*time.Minute, q.requestDuration(r, Options{Duration: time.Minute}), "request %d, whatever the default length", r)
	}

	require.Equal(t, []time.Duration{20 * time.Minute, 40 * time.Minute, 10 * time.Minute, 50 * time.Minute, 15 * time.Minute},
		[]time.Duration{p.requestDuration(0, o), p.requestDuration(1, o), p.requestDuration(2, o), p.requestDuration(3, o), p.requestDuration(4, o)},
		"the problem is as it was")
	require.Zero(t, q.Candidates[0].Duration, "a length that is not written stays so")
	require.Zero(t, q.Requests[0].Duration)

	same := &Problem{
		Recruiters: []Recruiter{{Name: "P"}, {Name: "Q", Duration: time.Hour}},
		Candidates: []Candidate{{Name: "A"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}

	_, ok = same.long(Options{}) // the default length is an hour too
	require.False(t, ok)

	in, err := newInstance(same, Options{})
	require.NoError(t, err)
	require.Nil(t, in.long())

	// A recruiter who is never there as long as the longest meeting: the
	// long problem is still one the search can build, on the same grid, or
	// there is none; the search starts either way.
	short := &Problem{
		Recruiters: []Recruiter{
			{Name: "P", Duration: 30 * time.Minute, Availability: []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute}}},
			{Name: "Q", Duration: time.Hour},
		},
		Candidates: []Candidate{{Name: "A"}, {Name: "B"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}},
	}
	so := Options{Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}}

	in, err = newInstance(short, so)
	require.NoError(t, err)

	if long := in.long(); long != nil {
		require.Equal(t, in.g.step, long.g.step)
		require.Equal(t, in.g.slots, long.g.slots)
	}

	pr := DefaultProfile()
	pr.LongStart = true

	sched, err := Search(t.Context(), short, so, SearchOptions{Seed: 1, Iterations: 50, Workers: 1, Profile: &pr})
	require.NoError(t, err)
	require.NoError(t, Check(short, so, sched))
	require.Len(t, sched.Interviews, 2, "P's candidate is planned by the usual greedy")
}

// The ties of the long start are broken by the seed of each worker: two
// seeds make two starts, on some problems at least, and every worker of a
// search makes the long start, not only the first.
func TestEveryWorkerMakesALongStartOfItsOwn(t *testing.T) {
	t.Parallel()

	const workers = 3

	var differs, another [workers]int

	for seed := range uint64(12) {
		p, o := mixedLengths(rand.New(rand.NewPCG(seed, 67)), Gap{Duration: NoLimit})

		// The start of each worker: the first best it tells.
		starts := func(pr *Profile) [workers]*Schedule {
			var first [workers]*Schedule

			so := SearchOptions{Seed: seed, Iterations: 1, Workers: workers, Profile: pr, order: []int{0, 1, 2}}
			so.bests = func(pr Progress) {
				if first[pr.worker] == nil {
					first[pr.worker] = pr.Schedule
				}
			}

			_, err := Search(t.Context(), p, o, so)
			require.NoError(t, err)

			return first
		}

		pr := DefaultProfile()
		pr.LongStart = true

		usual, long := starts(nil), starts(&pr)

		for w := range workers {
			require.NotNil(t, long[w], "seed %d, worker %d", seed, w)

			if !sameInterviews(usual[w].Interviews, long[w].Interviews) {
				differs[w]++
			}

			if !sameInterviews(long[0].Interviews, long[w].Interviews) {
				another[w]++
			}
		}
	}

	// The greedy of the long problem alone: two seeds, two sets of plans.
	seeded := 0

	for seed := range uint64(12) {
		p, o := mixedLengths(rand.New(rand.NewPCG(seed, 67)), Gap{Duration: NoLimit})
		a, b := starting(t, p, o, 1), starting(t, p, o, 2)
		a.toPlace()
		b.toPlace()

		if !slices.EqualFunc(a.longGreedy().plans, b.longGreedy().plans, slices.Equal[[]placed]) {
			seeded++
		}
	}

	require.Positive(t, seeded, "the seed breaks the ties of the greedy of the long problem")

	for w := range workers {
		require.Positive(t, differs[w], "worker %d starts another way with the long start", w)

		if w > 0 {
			require.Positive(t, another[w], "worker %d has a long start of its own", w)
		}
	}
}

// The long start keeps the rules that hold over several candidates: with
// a spread of the breaks of nought, the recruiters have as many breaks as
// one another after it, a plan of the long problem that breaks the rule
// being left for the first place found.
func TestTheLongStartKeepsTheRulesOverSeveralCandidates(t *testing.T) {
	t.Parallel()

	none, keptSome := 0, 0

	for seed := range uint64(40) {
		p, o := mixedLengths(rand.New(rand.NewPCG(seed, 68)), Gap{Duration: NoLimit})
		o.BreakSpread = &none

		s, kept, _ := longStarted(t, p, o, seed)
		keptSome += len(kept)

		require.True(t, s.fair(), "seed %d", seed)
		requireRules(t, s, "seed %d", seed)
	}

	require.Positive(t, keptSome)
}

// The candidates who have a choice of places are gathered before the long
// start as before the greedy, and keep their seats: the students of a
// supervisor are heard before the same jury, when two of them are heard
// for half an hour and the long start plans them all for an hour, and the
// seats stay theirs until the search stalls. A plan of the long problem at
// the other jury is not kept.
func TestTheLongStartKeepsTheSeatsOfTheGathering(t *testing.T) {
	t.Parallel()

	p, o := defences(4, 4, MaxCompleteCandidates, MinRecruiterPlaces)
	p.Candidates[0].Duration, p.Candidates[4].Duration = 30*time.Minute, 30*time.Minute

	keptSome := 0

	for seed := range uint64(20) {
		s, kept, _ := longStarted(t, p, o, seed)
		keptSome += len(kept)

		require.NotNil(t, s.every, "seed %d: frozen", seed)

		other := starting(t, p, o, seed)
		other.toPlace()
		require.Nil(t, other.longGreedy().every, "seed %d: the long problem gathers nobody", seed)

		placedAll := 0
		for _, plan := range s.plans {
			placedAll += len(plan)
		}

		require.Equal(t, 8, placedAll, "seed %d", seed)

		places := placesOf(s)
		require.Len(t, places[0], 1, "seed %d: one room for the first supervisor", seed)
		require.Len(t, places[1], 1, "seed %d: one room for the second", seed)
		require.NotEqual(t, places[0], places[1], "seed %d", seed)
		requireRules(t, s, "seed %d", seed)
	}

	require.Positive(t, keptSome, "plans of the long problem at the seats of the gathering")
}

// The required candidates are placed as the greedy places them, at the
// first place found, whatever plan the long problem gave them: such a plan
// could take the only place of another required candidate. A, required and
// of a higher priority, has no place at 08:00 when the meetings last an
// hour, and would take 09:00 there, the only half-hour of the train, which
// is required too; placed first at 08:00, A leaves it. The start of the
// required is then the usual one, and a search of one move ends on no
// error where the usual one ends on none.
func TestTheLongStartPlacesTheRequiredAsTheGreedyDoes(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{
			{Name: "R", Duration: 30 * time.Minute, Availability: []Interval{
				{Start: 8 * time.Hour, End: 8*time.Hour + 30*time.Minute}, {Start: 9 * time.Hour, End: 17 * time.Hour},
			}},
			{Name: "Q", Duration: time.Hour},
		},
		Candidates: []Candidate{
			{Name: "A", Required: true, Priority: 2},
			{Name: "Train", Required: true, Availability: []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute}}},
			{Name: "D"},
		},
		Requests: []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 1}},
	}

	for c := 3; c < 17; c++ {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprintf("C%d", c)})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0})
	}

	o := Options{Day: []Interval{{Start: 8 * time.Hour, End: 17 * time.Hour}}}

	pr := DefaultProfile()
	pr.LongStart = true

	for seed := range uint64(20) {
		s, kept, order := longStarted(t, p, o, seed)
		require.Equal(t, []int{0, 1}, order[:2], "seed %d: the required first, the higher priority before", seed)
		require.NotContains(t, kept, 0, "seed %d", seed)
		require.NotContains(t, kept, 1, "seed %d", seed)
		require.NotEmpty(t, kept, "seed %d: the others do start from the long problem", seed)

		usual := starting(t, p, o, seed)
		usual.long = nil
		usual.construct()

		for _, c := range []int{0, 1} {
			require.Len(t, s.plans[c], 1, "seed %d: %s is placed", seed, p.Candidates[c].Name)
			require.Equal(t, usual.plans[c], s.plans[c], "seed %d: %s, where the greedy places them", seed, p.Candidates[c].Name)
		}

		for _, workers := range []int{1, 2} {
			for _, moves := range []int{1, 2, 5} {
				so := SearchOptions{Seed: seed, Iterations: moves, Workers: workers}
				_, err := Search(t.Context(), p, o, so)
				require.NoError(t, err, "seed %d, %d workers, %d moves: the usual start", seed, workers, moves)

				so.Profile = &pr
				sched, err := Search(t.Context(), p, o, so)
				require.NoError(t, err, "seed %d, %d workers, %d moves: the long start", seed, workers, moves)
				require.NoError(t, Check(p, o, sched))
			}
		}
	}
}

// A candidate the long problem plans nothing for keeps no plan of it: when
// every meeting is optional, the greedy places nobody, the long one no more
// than the usual one, and nobody is said to start from a plan of the long
// problem.
func TestTheLongStartKeepsNoEmptyPlan(t *testing.T) {
	t.Parallel()

	for seed := range uint64(10) {
		p, o := mixedLengths(rand.New(rand.NewPCG(seed, 69)), Gap{Duration: NoLimit})
		for r := range p.Requests {
			p.Requests[r].Optional = true
		}

		s, kept, order := longStarted(t, p, o, seed)
		require.Empty(t, kept, "seed %d", seed)
		require.Len(t, order, len(p.Candidates), "seed %d", seed)

		for c := range s.plans {
			require.Empty(t, s.plans[c], "seed %d", seed)
		}
	}
}
