package planning

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
)

// The best schedule is the best on what was written. Whoever decides knows
// more: that Monday is a bad day, that these two would rather not meet in the
// corridor. A second schedule as good, but alike, is of no help to them; one
// that is really different is a choice (Brill et al., 1982).
//
// Different makes one by asking for it: some of the candidates, drawn, are
// not to be received at the times they were in the schedules before, and the
// search does the best it can of what is left: it may move the others too.
// Half of them are drawn, or fewer when a schedule with half of them
// elsewhere serves less.
//
// Reference:
//   - Brill, E. D., Jr., Chang, S.-Y., & Hopkins, L. D. (1982). Modeling to
//     generate alternatives: The HSJ approach and an illustration using a
//     problem in land use planning. Management Science, 28(3), 221–235.
//     https://doi.org/10.1287/mnsc.28.3.221

// Different is one of several schedules to choose from (see Differents).
type Different struct {
	Schedule *Schedule
	// Elsewhere are the candidates received at none of the times they were
	// in the schedules before it, by index: nobody for the first.
	Elsewhere []int
}

// differentTries are the shares of the candidates to receive elsewhere, one
// try after the other, as divisors: half of them, others when that half
// cannot be, then fewer.
var differentTries = []int{2, 2, 2, 3, 3, 4, 6}

// Differents searches n schedules to choose from, and returns the best first.
// Each of the others serves as well as it, on the objectives that count who
// is served wherever they are listed (MaxPriorities, MaxMeetings…, and how
// many are received when there is none); receives some of the candidates at
// none of the times they had in those before, about half of them or more, and
// fewer when it has to, a sixth at least of those who can be; and is the best
// found that does on all the objectives. Fewer than n come back when no other
// is found in the time given.
//
// Each has an equal share of the time and of the moves. The interviews
// marked Fixed in so.Start are the same in all.
func Differents(ctx context.Context, p *Problem, o Options, so SearchOptions, n int) ([]Different, error) {
	if n < 1 {
		return nil, errors.New("planning: at least one schedule")
	}

	deadline, timed := ctx.Deadline()

	// share gives the time of one part of those left.
	share := func(ctx context.Context, until time.Time, parts int) (context.Context, context.CancelFunc) {
		if !timed {
			return context.WithCancel(ctx)
		}

		return context.WithDeadline(ctx, time.Now().Add(time.Until(until)/time.Duration(parts)))
	}

	if so.Iterations > 0 {
		so.Iterations = max(1, so.Iterations/n)
	}

	ctx1, cancel := share(ctx, deadline, n)
	best, err := Search(ctx1, p, o, so)

	cancel()

	if err != nil {
		return nil, err
	}

	out := []Different{{Schedule: best}}
	rnd := rand.New(rand.NewPCG(so.Seed, uint64(n))) //nolint:gosec // draws, not secrets

	for k := 1; k < n && ctx.Err() == nil; k++ {
		ctx1, cancel := share(ctx, deadline, n-k)
		next, err := differentFrom(ctx1, p, o, so, out, rnd)

		cancel()

		if err != nil {
			return nil, fmt.Errorf("schedule %d: %w", k+1, err)
		}

		if next == nil { // and a fourth would not be found either
			break
		}

		out = append(out, *next)
	}

	return bestFirst(p, o, out), nil
}

// bestFirst puts the schedules in order. Another one may turn out better than
// the first, whose search had its share of the time only: those that do not
// serve as well as it are then no choice any more.
func bestFirst(p *Problem, o Options, list []Different) []Different {
	first := list[0].Schedule
	slices.SortStableFunc(list, func(a, b Different) int { return compareScores(a.Schedule.Scores, b.Schedule.Scores) })

	if list[0].Schedule == first {
		return list
	}

	out := list[:0:0]

	for _, d := range list {
		if len(out) > 0 && !servesAsWell(p, o, out[0].Schedule, d.Schedule) {
			continue
		}

		if d.Elsewhere = received(p, out, d.Schedule); len(out) == 0 {
			d.Elsewhere = nil
		}

		if len(out) == 0 || len(d.Elsewhere) > 0 {
			out = append(out, d)
		}
	}

	return out
}

// differentFrom searches a schedule different from those before; nil for none.
func differentFrom(ctx context.Context, p *Problem, o Options, so SearchOptions, before []Different, rnd *rand.Rand) (*Different, error) {
	first := before[0].Schedule

	movable, err := p.movable(o, before)
	if err != nil {
		return nil, err
	}

	if len(movable) == 0 {
		return nil, nil //nolint:nilnil // no other schedule is an answer
	}

	few := differentTries[len(differentTries)-1]
	least := (len(movable) + few - 1) / few

	so.Start = first
	so.Progress, so.HistoryChanged, so.Moves = nil, nil, nil // of the first alone: the scores of the others would seem to go back

	deadline, timed := ctx.Deadline()
	parts := len(differentTries) + 1
	whole := so.Iterations

	for i, d := range differentTries {
		if over(ctx) {
			break
		}

		rnd.Shuffle(len(movable), func(a, b int) { movable[a], movable[b] = movable[b], movable[a] })

		q, err := p.elsewhere(o, before, movable[:max(1, len(movable)/d)])
		if err != nil {
			return nil, err
		}

		// A short look, to know whether so many can be elsewhere; then the
		// rest of the time for the first way that can.
		look, cancel := ctx, context.CancelFunc(func() {})
		if timed {
			look, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/time.Duration(parts-i)))
		}

		so.Seed++
		so.Start = first
		s := p.asGood(look, q, o, so, first, whole/parts)

		cancel()

		if s == nil {
			continue
		}

		so.Start = s
		if better := p.asGood(ctx, q, o, so, first, whole-(i+1)*(whole/parts)); better != nil {
			s = better
		}

		if away := received(p, before, s); len(away) >= least {
			return &Different{Schedule: s.of(p, o, first), Elsewhere: away}, nil
		}
	}

	return nil, nil //nolint:nilnil // no other schedule is an answer
}

// asGood searches problem q, which is p with candidates who are to be
// elsewhere, for so many moves when they are counted, and returns what it
// finds when it serves as well as the first schedule; nil otherwise, or when
// there is no time left, or no schedule at all: a candidate who is required
// may be one who cannot be elsewhere.
func (p *Problem) asGood(ctx context.Context, q *Problem, o Options, so SearchOptions, first *Schedule, iterations int) *Schedule {
	if over(ctx) {
		return nil
	}

	if so.Iterations > 0 {
		so.Iterations = max(1, iterations)
	}

	s, err := Search(ctx, q, o, so)
	if err != nil || !servesAsWell(p, o, first, s) {
		return nil
	}

	return s
}

// movable lists the candidates that the first of the schedules before
// receives, and who may be received at none of the times they were: they and
// one of those they ask for are free together long enough at another.
func (p *Problem) movable(opts Options, before []Different) ([]int, error) {
	o, err := p.withDefaults(opts)
	if err != nil {
		return nil, err
	}

	var out []int

	breaks := o.everyDay(o.Breaks)

	for c := range p.Candidates {
		ivs := interviewsOf(before[0].Schedule, c)
		if len(ivs) == 0 || slices.ContainsFunc(ivs, func(iv Interview) bool { return iv.Fixed }) {
			continue
		}

		free := without(p.freeBut(o, before, c), breaks)

		// With one of those they ask for, whoever they met: they may have a
		// choice.
		if slices.ContainsFunc(p.Requests, func(r Request) bool {
			return r.Candidate == c && slices.ContainsFunc(intersect(free, availability(p.Recruiters[r.Recruiter].Availability, o)), func(f Interval) bool {
				return slices.ContainsFunc(ivs, func(iv Interview) bool { return f.End-f.Start >= iv.End-iv.Start })
			})
		}) {
			out = append(out, c)
		}
	}

	return out, nil
}

// freeBut returns when candidate c is available, but for the times they are
// received at in the schedules before; never nil, which would be the
// default.
func (p *Problem) freeBut(o Options, before []Different, c int) []Interval {
	free := availability(p.Candidates[c].Availability, o)

	for _, d := range before {
		for _, iv := range interviewsOf(d.Schedule, c) {
			free = without(free, []Interval{{iv.Start, iv.End}})
		}
	}

	if free == nil {
		return []Interval{}
	}

	return free
}

// elsewhere returns the problem where the candidates of away are free at none
// of the times they are received at in the schedules before.
func (p *Problem) elsewhere(opts Options, before []Different, away []int) (*Problem, error) {
	o, err := p.withDefaults(opts)
	if err != nil {
		return nil, err
	}

	q := *p
	q.Candidates = slices.Clone(p.Candidates)

	for _, c := range away {
		q.Candidates[c].Availability = p.freeBut(o, before, c)
	}

	return &q, nil
}

// servesAsWell tells whether schedule s is as good as first on the
// objectives that count who is served, or receives as many when none does.
func servesAsWell(p *Problem, o Options, first, s *Schedule) bool {
	scores, err := Evaluate(p, o, s)
	if err != nil {
		return false
	}

	was, now := served(first.Scores), served(scores)
	if len(was) == 0 {
		return len(received(p, nil, s)) >= len(received(p, nil, first))
	}

	return len(was) == len(now) && compareScores(now, was) <= 0
}

// served returns the scores on the objectives that count who is served: all
// those that are maximised, but for the pairs of guests who meet at table.
func served(scores []Score) []Score {
	return slices.DeleteFunc(slices.Clone(scores), func(sc Score) bool {
		return !sc.Objective.Maximised() || sc.Objective == MaxEncounters
	})
}

// received returns the candidates whom s receives at none of the times they
// were in the schedules before.
func received(p *Problem, before []Different, s *Schedule) []int {
	var out []int

	for c := range p.Candidates {
		now := interviewsOf(s, c)
		if len(now) == 0 {
			continue
		}

		if !slices.ContainsFunc(before, func(d Different) bool {
			return slices.ContainsFunc(interviewsOf(d.Schedule, c), func(was Interview) bool {
				return slices.ContainsFunc(now, func(iv Interview) bool { return iv.Start < was.End && was.Start < iv.End })
			})
		}) {
			out = append(out, c)
		}
	}

	return out
}

// of returns s as a schedule of p, whose candidates are free when they are:
// its scores are read again, with the proofs of first as long as it is worth
// the same, and what is impossible is what is for first.
func (s *Schedule) of(p *Problem, o Options, first *Schedule) *Schedule {
	out := *s
	out.OutOfReach, out.NoRoom, out.Absent = first.OutOfReach, first.NoRoom, first.Absent
	out.Impossible = first.Impossible

	scores, err := Evaluate(p, o, s)
	if err != nil { // read already, to know whether it serves as well
		return &out
	}

	for i := range scores {
		if i >= len(first.Scores) || scores[i].Value != first.Scores[i].Value {
			break
		}

		scores[i].Proven, scores[i].Bound = first.Scores[i].Proven, first.Scores[i].Bound
	}

	out.Scores = scores

	return &out
}

// over tells whether the time is over.
func over(ctx context.Context) bool { return ctx.Err() != nil }
