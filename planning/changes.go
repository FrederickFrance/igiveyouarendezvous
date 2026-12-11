package planning

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
)

// changes counts the interviews of previous, of the candidates of p, that s
// does not hold as they were (see MinChanges): the same candidate with the
// same recruiters, from the same start to the same end. An interview of s
// keeps one of previous at most.
func changes(p *Problem, previous, s *Schedule) int {
	if previous == nil {
		return 0
	}

	held := map[string]int{}
	for _, iv := range s.Interviews {
		held[asBefore(iv)]++
	}

	n := 0

	for _, iv := range previous.Interviews {
		if iv.Candidate < 0 || iv.Candidate >= len(p.Candidates) {
			continue
		}

		if k := asBefore(iv); held[k] > 0 {
			held[k]--
		} else {
			n++
		}
	}

	return n
}

// asBefore is what MinChanges compares of an interview: its candidate, its
// recruiters in any order, its start and its end.
func asBefore(iv Interview) string {
	return fmt.Sprint(iv.Candidate, slices.Sorted(slices.Values(iv.Recruiters)), iv.Start, iv.End)
}

// previousOf returns the interviews of Options.Previous of each candidate of
// the problem, nil without them.
func (in *instance) previousOf() [][]Interview {
	if in.o.Previous == nil {
		return nil
	}

	out := make([][]Interview, len(in.p.Candidates))

	for _, iv := range in.o.Previous.Interviews {
		if iv.Candidate >= 0 && iv.Candidate < len(out) {
			out[iv.Candidate] = append(out[iv.Candidate], iv)
		}
	}

	return out
}

// indexChanges sets kept, for MinChanges: the starts at which each option
// holds an interview of Options.Previous as it was. Every such interview
// counts as changed in the total from the start, and each one a plan holds
// takes one off (see vectorOf): an empty plan, or none at all, then counts
// all those of its candidate without anything of its own.
func (s *searcher) indexChanges() {
	before := s.in.previousOf()
	if s.changesAt < 0 || before == nil {
		return
	}

	in := s.in
	s.kept = make([][]int, len(in.options))
	held := make([]map[string]bool, len(before)) // the interviews an option holds as they were, by candidate

	for o := range in.options {
		opt := &in.options[o]

		for _, iv := range before[opt.candidate] {
			t, ok := in.g.slot(iv.Start)
			if !ok || in.g.end(t, opt.length) != iv.End || !slices.Equal(slices.Sorted(slices.Values(iv.Recruiters)), opt.recruiters) {
				continue
			}

			if _, open := slices.BinarySearch(opt.starts, t); !open {
				continue
			}

			if !slices.Contains(s.kept[o], t) {
				s.kept[o] = append(s.kept[o], t)
			}

			if held[opt.candidate] == nil {
				held[opt.candidate] = map[string]bool{}
			}

			held[opt.candidate][asBefore(iv)] = true
		}
	}

	s.keepable = make([]int, len(before))

	for c, ivs := range before {
		s.previous += len(ivs)
		s.keepable[c] = len(held[c])
	}

	s.total[s.changesAt] += s.previous
}

// keepFixed takes off the total of MinChanges the interviews of
// Options.Previous that the fixed interviews hold as they were: their
// candidates are never planned, and what they keep is kept in every
// schedule.
func (s *searcher) keepFixed(fixed []Interview) {
	if s.kept == nil {
		return
	}

	kept := 0
	fixedOnes := &Schedule{Interviews: fixed}

	for c, ivs := range s.in.previousOf() {
		if s.pinned[c] {
			kept += len(ivs) - changes(s.in.p, &Schedule{Interviews: ivs}, fixedOnes)
		}
	}

	s.total[s.changesAt] += s.fixedKept - kept
	s.fixedKept = kept
}

// fewestChanges returns how many interviews of Options.Previous no schedule
// holds as they were: those of the fixed candidates their fixed interviews
// do not hold, and those of the others no option holds at an open start.
func (s *searcher) fewestChanges() int {
	n := s.previous - s.fixedKept

	for c, k := range s.keepable {
		if !s.pinned[c] {
			n -= k
		}
	}

	return n
}

// turnMoves is the moves of each turn of the first search of a replanning
// (see beforeChanges): it stops at the first turn that finds nothing
// better.
const turnMoves = 500

// beforeChanges searches on the objectives that come before MinChanges,
// alone, when other objectives come before it and there is a schedule to
// compare with, and returns what the search on all of them starts from: the
// best schedule found, the budget left, and the phase for its progress.
//
// The schedule the search starts from is usually the one MinChanges
// compares with, and every move from it then costs a change: listed after
// the meetings, MinChanges held the search there, and it seldom found the
// meeting that needed a few interviews moved, though any number of changes
// are worth less than a meeting. Without it, the search moves freely. It
// goes by turns of turnMoves moves, each from the best schedule of the one
// before, and stops at the first turn that finds nothing better on those
// objectives, when they reach their bounds, or at half of the budget: the
// further it wanders from where it started, the more the search on all the
// objectives has to take back, with what is left of the budget.
func beforeChanges(ctx context.Context, p *Problem, o Options, so SearchOptions, before phase) (SearchOptions, phase) {
	k := slices.Index(o.Objectives, MinChanges)
	if k <= 0 || o.Previous == nil || so.Iterations == 1 {
		return so, before
	}

	ctx1, cancel := ctx, context.CancelFunc(func() {})

	deadline, timed := ctx.Deadline()
	if timed {
		ctx1, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/2))
	}

	defer cancel()

	budget := so.Iterations / 2 // nought: as many turns as the time allows

	// With nothing but a cancellation to stop it, the first search would
	// take the whole of the time.
	if !timed && budget == 0 && so.Patience == 0 {
		return so, before
	}

	// Of the schedules it finds, each better than the one before on the
	// objectives before the changes, the one to go on from is the best on
	// all of them: as good on those, one may have fewer changes than the
	// last. Its progress is told on all the objectives too, as the search on
	// all of them goes on to tell it, and only when it is better on them.
	var (
		last []Score
		from *Schedule
	)

	turn := so
	turn.Progress = func(pr Progress) {
		scores, err := Evaluate(p, o, pr.Schedule)
		if err != nil || last != nil && compareScores(scores, last) >= 0 {
			return
		}

		for i := range scores {
			scores[i].Proven, scores[i].Bound = false, 0
		}

		last, from = slices.Clone(scores), pr.Schedule

		if so.Progress != nil {
			pr.Scores, pr.Schedule.Scores = scores, slices.Clone(scores)
			so.Progress(pr)
		}
	}

	ahead := o
	ahead.Objectives = slices.Clone(o.Objectives[:k])
	done, used := before, 0

	for budget == 0 || used < budget {
		turn.Iterations = turnMoves
		if budget > 0 {
			turn.Iterations = min(turnMoves, budget-used)
		}

		was := from
		if from != nil {
			turn.Start = from
		}

		_, d, err := search(ctx1, p, ahead, turn, done, 0)
		if err != nil {
			break
		}

		// The moves of each worker, counted from the start of the first
		// turn, as its progress counts them.
		for i := range d.moves {
			if i < len(done.moves) {
				d.moves[i] += done.moves[i]
			}
		}

		used += slices.Max(append(d.moves, 0)) - slices.Max(append(done.moves, 0))
		done = d

		if ctx1.Err() != nil || from == was {
			break
		}
	}

	if from == nil {
		return so, before
	}

	if so.Iterations > 0 {
		so.Iterations = max(1, so.Iterations-used)
	}

	so.Start = from
	done.last = last

	return so, done
}

// compareScores compares two lists of scores on the same objectives: below
// nought when a is the better one.
func compareScores(a, b []Score) int {
	for i := range min(len(a), len(b)) {
		va, vb := a[i].Value, b[i].Value
		if a[i].Objective.Maximised() {
			va, vb = -va, -vb
		}

		if c := cmp.Compare(va, vb); c != 0 {
			return c
		}
	}

	return 0
}
