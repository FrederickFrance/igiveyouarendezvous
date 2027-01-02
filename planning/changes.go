package planning

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
)

// changedSince is the value of MinChanges or of MinChangedAgendas.
func changedSince(p *Problem, previous, s *Schedule, obj Objective) int {
	if obj == MinChanges {
		return changes(p, previous, s)
	}

	return changedAgendas(p, previous, s)
}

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
		held[asBefore(p, iv)]++
	}

	n := 0

	for _, iv := range previous.Interviews {
		if iv.Candidate < 0 || iv.Candidate >= len(p.Candidates) {
			continue
		}

		if k := asBefore(p, iv); held[k] > 0 {
			held[k]--
		} else {
			n++
		}
	}

	return n
}

// changedAgendas counts the people of p, candidates and recruiters, whose
// interviews in s are not those of previous (see MinChangedAgendas): one
// moved, cancelled or added.
func changedAgendas(p *Problem, previous, s *Schedule) int {
	if previous == nil {
		return 0
	}

	// For each person, the interviews before less those now: an agenda
	// changes when anything is left over, one way or the other.
	nC := len(p.Candidates)
	diff := make([]map[string]int, nC+len(p.Recruiters))

	tally := func(sched *Schedule, by int) {
		for _, iv := range sched.Interviews {
			if iv.Candidate < 0 || iv.Candidate >= nC {
				continue
			}

			k := asBefore(p, iv)
			people := []int{iv.Candidate}

			for _, h := range iv.Recruiters {
				if h >= 0 && h < len(p.Recruiters) {
					people = append(people, nC+p.company(h)) // the desks of a recruiter are one agenda
				}
			}

			for _, x := range people {
				if diff[x] == nil {
					diff[x] = map[string]int{}
				}

				diff[x][k] += by
			}
		}
	}

	tally(previous, 1)
	tally(s, -1)

	n := 0

	for _, d := range diff {
		for _, v := range d {
			if v != 0 {
				n++

				break
			}
		}
	}

	return n
}

// asBefore is what MinChanges compares of an interview: its candidate, its
// recruiters in any order, its start and its end; a recruiter, whatever
// their desk (see Recruiter.Desks).
func asBefore(p *Problem, iv Interview) string {
	return fmt.Sprint(iv.Candidate, companies(p, iv.Recruiters), iv.Start, iv.End)
}

// companies returns recruiters hs of p, sorted, each as their first desk
// (see Problem.company).
func companies(p *Problem, hs []int) []int {
	out := make([]int, len(hs))
	for i, h := range hs {
		out[i] = p.company(h)
	}

	slices.Sort(out)

	return out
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
	if s.changesAt < 0 && s.agendasAt < 0 && s.calledAt < 0 || before == nil {
		return
	}

	in := s.in
	s.kept = make([][]int, len(in.options))
	held := make([]map[string]bool, len(before)) // the interviews an option holds as they were, by candidate

	for o := range in.options {
		opt := &in.options[o]

		for _, iv := range before[opt.candidate] {
			t, ok := in.g.slot(iv.Start)
			if !ok || in.g.end(t, opt.length) != iv.End || !slices.Equal(companies(in.p, iv.Recruiters), companies(in.p, opt.recruiters)) {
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

			held[opt.candidate][asBefore(in.p, iv)] = true
		}
	}

	s.keepable = make([]int, len(before))

	for c, ivs := range before {
		s.previous += len(ivs)
		s.keepable[c] = len(held[c])
	}

	if s.changesAt >= 0 {
		s.total[s.changesAt] += s.previous
	}

	if s.agendasAt >= 0 {
		s.indexAgendas(before)
	}

	s.indexCalled(before)
}

// indexAgendas sets the tables of MinChangedAgendas from the interviews of
// Options.Previous of each candidate, before. Every candidate who had some
// counts as changed in the total from the start, and their contribution
// takes it back when their plan is what it was (see agendaValue): an empty
// plan then counts them without anything of its own.
func (s *searcher) indexAgendas(before [][]Interview) {
	nR := len(s.in.p.Recruiters)
	s.prevOf = make([]int, len(before))
	s.prevBy, s.heldBy, s.keptBy = make([]int, nR), make([]int, nR), make([]int, nR)
	s.fixedHeldBy, s.fixedKeptBy = make([]int, nR), make([]int, nR)

	for c, ivs := range before {
		s.prevOf[c] = len(ivs)

		if len(ivs) > 0 {
			s.total[s.agendasAt]++
		}

		for _, iv := range ivs {
			for _, h := range iv.Recruiters { // as given: a recruiter, whatever their desk
				if h >= 0 && h < nR {
					s.prevBy[h]++
				}
			}
		}
	}
}

// agendaValue is what candidate c counts on MinChangedAgendas with the plan
// of node n, as a change to the total (see indexAgendas): -1 when it holds
// all their interviews of Options.Previous as they were and nothing else, 1
// when it holds some for a candidate who had none, nought otherwise.
func (s *searcher) agendaValue(c int, n node) int {
	if s.prevOf == nil {
		return 0
	}

	prev := s.prevOf[c]
	changed := n.kept != prev || n.blocks != prev

	switch {
	case prev > 0 && !changed:
		return -1
	case prev == 0 && changed:
		return 1
	default:
		return 0
	}
}

// agendaChanged tells whether a recruiter whose agenda had prev interviews
// of Options.Previous, and now holds held, kept of them as they were, has a
// changed agenda: anything moved, cancelled or added.
func agendaChanged(prev, held, kept int) bool {
	return held != prev || kept != prev
}

// agendaIncrease is how many recruiters' agendas an interview of h adds,
// kept as it was or not, changes, from -1 to 1: it is the recruiter's last
// one put back as it was, or the first change to their agenda. Placements
// are counted one at a time, against the agendas without the candidate
// placed: two of the plan with the same recruiter are guessed apart, and the
// score counts them right.
func (s *searcher) agendaIncrease(h int, kept bool) int {
	prev, held, k := s.prevBy[h], s.heldBy[h]+s.fixedHeldBy[h], s.keptBy[h]+s.fixedKeptBy[h]
	was := agendaChanged(prev, held, k)

	if kept {
		k++
	}

	now := agendaChanged(prev, held+1, k)

	switch {
	case now && !was:
		return 1
	case was && !now:
		return -1
	default:
		return 0
	}
}

// markAgendas adds to the agendas of the recruiters of option opt, or takes
// off them when busy is false, its interview at pl.
func (s *searcher) markAgendas(opt *option, pl placed, busy bool) {
	d := 1
	if !busy {
		d = -1
	}

	kept := slices.Contains(s.kept[pl.option], pl.start)

	for _, h := range opt.recruiters {
		h = s.in.p.company(h) // the desks of a recruiter are one agenda

		s.heldBy[h] += d

		if kept {
			s.keptBy[h] += d
		}
	}
}

// changedRecruiters counts the recruiters whose agenda has changed.
func (s *searcher) changedRecruiters() int {
	n := 0

	for h, prev := range s.prevBy {
		if agendaChanged(prev, s.heldBy[h]+s.fixedHeldBy[h], s.keptBy[h]+s.fixedKeptBy[h]) {
			n++
		}
	}

	return n
}

// fewestAgendas returns as few changed agendas as a schedule can have, or
// fewer: the fixed candidates as they are, and the others who had
// interviews of Options.Previous unless options hold them all.
func (s *searcher) fewestAgendas() int {
	n := s.fixedAgendas

	for c, prev := range s.prevOf {
		if prev > 0 && (s.pinned[c] || s.keepable[c] < prev) {
			n++
		}
	}

	return n
}

// fixedAgendasOf sets what the fixed interviews hold of the agendas, for
// MinChangedAgendas: they are the same in every schedule.
func (s *searcher) fixedAgendasOf(fixed []Interview) {
	if s.prevOf == nil {
		return
	}

	clear(s.fixedHeldBy)
	clear(s.fixedKeptBy)

	before := s.in.previousOf()
	left := make([]map[string]int, len(before)) // what a fixed candidate had and no fixed interview holds yet
	extra := make([]bool, len(before))          // a fixed interview that holds nothing they had

	for _, iv := range fixed {
		c := iv.Candidate
		if c < 0 || c >= len(before) {
			continue
		}

		if left[c] == nil {
			left[c] = map[string]int{}
			for _, was := range before[c] {
				left[c][asBefore(s.in.p, was)]++
			}
		}

		k := asBefore(s.in.p, iv)
		kept := left[c][k] > 0

		if kept {
			left[c][k]--
		} else {
			extra[c] = true
		}

		for _, h := range iv.Recruiters {
			if h < 0 || h >= len(s.fixedHeldBy) {
				continue
			}

			h = s.in.p.company(h)
			s.fixedHeldBy[h]++

			if kept {
				s.fixedKeptBy[h]++
			}
		}
	}

	// A fixed candidate is counted from the start as changed when they had
	// interviews (see indexAgendas), and never planned: what they count is
	// set here, once for all.
	adjust := 0

	for c, pinned := range s.pinned {
		if !pinned {
			continue
		}

		changed := extra[c]
		for _, v := range left[c] {
			changed = changed || v > 0
		}

		if left[c] == nil {
			changed = len(before[c]) > 0
		}

		switch {
		case s.prevOf[c] > 0 && !changed:
			adjust--
		case s.prevOf[c] == 0 && changed:
			adjust++
		}
	}

	s.total[s.agendasAt] += adjust - s.fixedAgendas
	s.fixedAgendas = adjust
}

// keepFixed takes off the total of MinChanges the interviews of
// Options.Previous that the fixed interviews hold as they were: their
// candidates are never planned, and what they keep is kept in every
// schedule.
func (s *searcher) keepFixed(fixed []Interview) {
	s.fixedAgendasOf(fixed)
	s.callFixed(fixed)

	if s.kept == nil || s.changesAt < 0 {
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

// beforeChanges searches on the objectives that come before MinChanges or
// MinChangedAgendas, whichever comes first, alone, when other objectives
// come before it and there is a schedule to
// compare with, and returns what the search on all of them starts from: the
// best schedule found, the budget left, and the phase for its progress.
//
// The schedule the search starts from is usually the one MinChanges
// compares with, and every move from it then costs a change: listed after
// the meetings, MinChanges held the search there, and it seldom found the
// meeting that needed a few interviews moved, though any number of changes
// are worth less than a meeting. Without it, the search moves freely. It
// goes by turns of turnMoves moves, each from the best schedule of the one
// before, and stops at the first turn that finds nothing better on all the
// objectives (as good on those before the changes, a schedule with fewer
// changes is better), when they reach their bounds, or at half of the
// budget: the
// further it wanders from where it started, the more the search on all the
// objectives has to take back, with what is left of the budget.
func beforeChanges(ctx context.Context, p *Problem, o Options, so SearchOptions, before phase) (SearchOptions, phase) {
	k := slices.IndexFunc(o.Objectives, func(obj Objective) bool { return obj == MinChanges || obj == MinChangedAgendas })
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

	// Of the schedules the workers find, each better than the one before
	// on the objectives before the changes, the one to go on from is the
	// best on all of them: as good on those, one may have fewer changes
	// than the last. Its progress is told on all the objectives too, as
	// the search on all of them goes on to tell it, and only when it is
	// better on them.
	var (
		last   = before.last // the scores told last, on all the objectives, by the coarse grid at first,
		told   = before.told // and the interviews of their schedule
		pick   chosen        // the schedule to go on from
		better bool          // whether the turn that runs found a better one
	)

	turn := so
	turn.turns = true
	turn.Progress = nil
	turn.bests = func(pr Progress) {
		scores, err := Evaluate(p, o, pr.Schedule)
		if err != nil {
			return
		}

		for i := range scores {
			scores[i].Proven, scores[i].Bound = false, 0
		}

		if pick.offer(pr.Schedule, scores, pr.worker) {
			better = true
		}

		if last != nil && compareScores(scores, last) >= 0 {
			return
		}

		last, told = slices.Clone(scores), kept(pr.Schedule)

		// The schedule told is the listener's, to keep or to change: a copy,
		// since the turns may go on from this one.
		if so.Progress != nil {
			pr.Scores, pr.Schedule = scores, pr.Schedule.clone()
			pr.Schedule.Scores = slices.Clone(scores)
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

		if pick.sched != nil {
			turn.Start = pick.sched
		}

		better = false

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

		moved := slices.Max(append(d.moves, 0)) - slices.Max(append(done.moves, 0))
		used += moved
		done = d

		// A turn that finds nothing better is the last, and so is one that
		// made no move, its objectives at their bounds: the next one would
		// make none either.
		if ctx1.Err() != nil || !better || moved == 0 {
			break
		}
	}

	// The moves of the turns are the search's, whether one of them gave a
	// schedule to go on from or not.
	if so.Iterations > 0 {
		so.Iterations = max(1, so.Iterations-used)
	}

	// The schedule to go on from is usually the one told last, or another
	// one with its scores, when a worker found one as good first; after a
	// coarse grid that told better than the turns find, it is their best
	// all the same. The search on all the objectives tells its own at the
	// end.
	done.last, done.told = last, told

	// The best schedule so far, which the search on all the objectives
	// never returns worse than: the one to go on from, with its scores on
	// all of them, unless the coarse grid had a better one.
	done.best = before.best

	if pick.sched != nil {
		so.Start = pick.sched

		if before.best == nil || compareScores(pick.scores, before.best.Scores) < 0 {
			done.best = pick.sched.clone()
			done.best.Scores = slices.Clone(pick.scores)
		}
	}

	return so, done
}

// chosen is the schedule the search on all the objectives goes on from, of
// those the turns before the changes find: the best on all the objectives
// and, of two as good, the one of the first worker, then the first that
// worker found. So the choice does not depend on the race of the workers,
// which only decides the order they are offered in: the same seeds and
// moves give the same schedule.
type chosen struct {
	sched  *Schedule
	scores []Score
	worker int
}

// offer takes the schedule when it is the one to go on from, of those
// offered so far, and tells whether it is better than all of them: the
// first one, or one with better scores. A worker offers its schedules in
// the order it finds them.
func (a *chosen) offer(sched *Schedule, scores []Score, worker int) bool {
	c := -1
	if a.sched != nil {
		c = compareScores(scores, a.scores)
	}

	if c > 0 || c == 0 && worker >= a.worker {
		return false
	}

	a.sched, a.scores, a.worker = sched, slices.Clone(scores), worker

	return c < 0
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
