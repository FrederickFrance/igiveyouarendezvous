package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// lahcHistory is the length of the late acceptance history at most (see
	// historyShare): a move is accepted when it is not worse than the solution of lahcHistory
	// iterations ago, which lets the search leave local optima (Burke &
	// Bykov, 2017).
	//
	// References:
	//
	//   - Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
	//     heuristic. European Journal of Operational Research, 258(1), 70–78.
	//     https://doi.org/10.1016/j.ejor.2016.07.012
	lahcHistory = 1000
	// maxNodes bounds the placements examined when inserting one candidate.
	maxNodes = 20000
	// maxRuin bounds the number of candidates removed by one move.
	maxRuin = 20
	// stallMoves is the number of moves without a new best schedule after
	// which the search shakes the current schedule with kickMoves moves
	// accepted whatever they cost, in the default profile (see
	// Profile.Stall); the best schedule is kept aside.
	stallMoves = 20000
	// kickMoves is the number of moves of a shake (see stallMoves).
	kickMoves = 3
	// noiseRate is the inverse frequency of random insertions: one candidate in
	// noiseRate, on average, is put back at a random place rather than the best
	// one.
	noiseRate = 8

	// waveReach is how many interviews on each side of the meeting taken
	// out a wave pushes at most (see wave), and waveIdle how many candidates
	// with no interview it then tries to let in.
	waveReach = 4
	waveIdle  = 6

	// The search chooses its moves by their yield: the improvements they
	// brought per unit of work, both decayed by yieldDecay at each move so
	// that the recent moves count most (adaptive operator selection; Ropke
	// & Pisinger, 2006). Each kind starts with one improvement for
	// firstWork units of work, and keeps at least leastShare of the draws,
	// so that a kind that did nothing for a while is still tried.
	//
	// References:
	//
	//   - Ropke, S., & Pisinger, D. (2006). An adaptive large neighborhood
	//     search heuristic for the pickup and delivery problem with time
	//     windows. Transportation Science, 40(4), 455–472.
	//     https://doi.org/10.1287/trsc.1050.0135
	yieldDecay = 0.999
	firstWork  = 1000
	leastShare = 0.05
)

// The kinds of moves whose yields the search keeps: at the first level a
// retiming or a rebuild, and a rebuild is a wave, a cut or a ruin.
const (
	moveRetime = iota
	moveRebuild
	moveWave
	moveRuin
	moveCut
	moveKinds
)

// yield is what moves of one kind brought, decayed: the improvements, and
// the work spent to get them.
type yield struct{ gains, work float64 }

// charge is a kind of move drawn for the current move, and the work counter
// when it was drawn: the move's work goes to it, fallback included.
type charge struct {
	kind int
	from int64
}

// SearchOptions tunes Search.
type SearchOptions struct {
	// Seed makes the search reproducible (for a given stopping point).
	Seed uint64
	// Iterations stops the search after that many moves; zero means no limit.
	Iterations int
	// Patience stops the search when it has not improved for that long;
	// zero means no limit.
	Patience time.Duration
	// Workers is the number of searches run in parallel, with seeds Seed,
	// Seed+1, and so on; the best schedule wins. Zero means one.
	Workers int
	// Progress, when set, is called each time a better schedule is found,
	// with scores other than the ones told last (or as good and newly
	// proven): the search's own criteria are finer than the objectives,
	// and a schedule better on them alone is not told along the way. The
	// last schedule told is the one Search returns, with its scores, their
	// proofs and their bounds: when the search ends on another one, another
	// worker's or one with the scores told last, it tells it then, and so
	// it does the same one when it was told without the bounds the search
	// has for it at the end; that last call is the only one that may
	// repeat the scores of the one before. A schedule is never told after
	// a better one, and Search never returns worse than a schedule it
	// told. Calls are serialised, even with several workers, and block
	// the worker that found the schedule: keep them short.
	Progress func(Progress)
	// Moves, when not nil, is called once the search is over with what it
	// did with each kind of move (see MoveCount), in the same order every
	// time, summed over the workers and the phases of the search: a
	// measurement, for a bench or to see which moves a problem calls for. It
	// changes nothing in the search. It is called whenever the search ran,
	// even when Search then refuses its schedule, for a required candidate
	// left out; not when Search refuses the problem or the options. With
	// links (see Problem.Links) it is still called once, with the moves of
	// the searches of all the combinations together.
	Moves func([]MoveCount)
	// HistoryChanged, when set, is called each time a search makes its
	// history again, shorter, for the share of the moves it has (see
	// Profile.HistoryShare and HistoryChange): once at most for each
	// search a worker makes — a coarse grid then a fine one are two, and
	// so are two combinations of links — and never without a share, nor
	// for a search that keeps the history of its profile. A search that
	// is given its moves tells it before its first move, another when it
	// has counted the moves it will make. It changes nothing in the
	// search. Calls are serialised with those of Progress, and block the
	// worker: keep them short.
	HistoryChanged func(HistoryChange)
	// Profile is how the search searches (see Profile); nil is
	// DefaultProfile. Retime, Exact, Kempe and CutFrom, when they are set,
	// go over its settings of the same names.
	Profile *Profile
	// Start, when set, is the schedule the search starts from, usually one
	// returned by an earlier Search: the search resumes where it was, and
	// returns nothing worse on an unchanged problem, given more than a
	// handful of moves: with one or two, it may still end below it.
	//
	// Its fixed plans (a candidate with an interview marked Fixed, with all
	// their interviews) are added first, one by one in the order of Start,
	// and then kept exactly as they are: the search plans around them. A
	// fixed plan that breaks a rule, together with those added before, is
	// left out, and its candidate is planned again from scratch.
	//
	// The other interviews are kept when they still fit (a request removed,
	// a new availability… drop them), and their candidates are planned again
	// otherwise. Clean tells beforehand what is kept, and why the rest is
	// not.
	//
	// With links (see Problem.Links), a schedule that meets two groups of
	// a link is taken as Clean leaves it, with the interviews of one:
	// fixed interviews of two groups cannot all be kept. The group of a
	// fixed interview that Clean keeps is the one the schedule meets, and
	// no other is searched; the interviews that are not fixed leave the
	// choice open.
	Start *Schedule
	// Retime is the share of the moves that try to re-time a whole day, the
	// others being waves and ruins: nought never re-times, one tries it on
	// every move. Nil leaves it to the profile (see Profile.Retime), whose
	// default leaves the choice to the search, which then follows what each
	// kind of move lately brought for the work it took; that is right
	// unless the problem has been measured.
	//
	// The moves do different work — a retiming packs a day tighter than
	// any insertion can, and only a ruin lets in a candidate who had no
	// place — and the best share depends on the problem.
	//
	// It is a setting for whoever measures, and may change before v1.
	//
	// References:
	//
	//   - Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G.
	//     (2000). Record breaking optimization results using the ruin and
	//     recreate principle. Journal of Computational Physics, 159(2),
	//     139–171. https://doi.org/10.1006/jcph.1999.6413
	Retime *float64
	// Exact is the share of the moves that take the day of one recruiter
	// with a break and put its interviews back where they leave the fewest
	// breaks there can be, for the recruiter and for everybody they meet,
	// everything else held. It applies to days of one-slot interviews whose
	// candidates have nothing else planned, as at a business forum, under
	// an objective on breaks and without journeys; elsewhere the move falls
	// back to the others. Nought leaves it to the profile (see
	// Profile.Exact), whose default never tries it and leaves the search as
	// it was: the same seed gives the same schedule.
	//
	// The placement is a dynamic programme over the slots of the day and
	// the subsets of its interviews (Held & Karp, 1962).
	//
	// It is a setting for whoever measures, and may change before v1.
	//
	// References:
	//
	//   - Held, M., & Karp, R. M. (1962). A dynamic programming approach to
	//     sequencing problems. Journal of the Society for Industrial and
	//     Applied Mathematics, 10(1), 196–210.
	//     https://doi.org/10.1137/0110015
	Exact float64
	// Kempe is the share of the moves that exchange two times of the
	// schedule along a chain of interviews: one moves from the first time
	// to the second, whoever it meets has theirs there moved to the first,
	// and so on, until the interviews at the two times that share somebody
	// have all changed sides. Only the ends of the chain change time, which
	// carries a wait from one end to the other, or closes two at once: what
	// no move of one interview can do, when each one moved opens a wait for
	// the wait it closes. It applies to interviews of one length, two times
	// of one day apart; one that cannot come back, by any rule, undoes it.
	// Nil leaves it to the profile (see Profile.Kempe and
	// Profile.KempePairs), whose default is DefaultKempe, and more for the
	// meetings of two recruiters at once; nought never tries it, and leaves the moves of
	// each seed what they were before it existed.
	//
	// The chain is an alternating path of an edge colouring (Gabow & Kariv,
	// 1982), as in the scheduling of a job fair (Bartholdi & McCroan, 1990).
	//
	// It is a setting for whoever measures, and may change before v1.
	//
	// References:
	//
	//   - Bartholdi, J. J., III, & McCroan, K. L. (1990). Scheduling
	//     interviews for a job fair. Operations Research, 38(6), 951–960.
	//     https://doi.org/10.1287/opre.38.6.951
	//   - Gabow, H. N., & Kariv, O. (1982). Algorithms for edge coloring
	//     bipartite graphs and multigraphs. SIAM Journal on Computing, 11(1),
	//     117–129. https://doi.org/10.1137/0211009
	Kempe *float64
	// CutFrom is the interviews a candidate needs for the moves that take a
	// piece of their plan out, one to half of their interviews, and put back
	// the best they find there, the rest kept: its beginning, its end, or the
	// interviews around one that opens or closes the day of a recruiter. Each
	// is a rebuild of a few interviews where a ruin rebuilds them all, which,
	// for a candidate with dozens of interviews back to back, is most of the
	// time of the search. Nil leaves it to the profile (see
	// Profile.CutFrom), whose default is DefaultCutFrom; nought never cuts.
	// A problem
	// where no candidate has that many interviews to hold never tries them,
	// and costs nothing more.
	//
	// It is a setting for whoever measures, and may change before v1.
	//
	// References:
	//
	//   - Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by
	//     string removals for vehicle routing problems. Transportation
	//     Science, 54(2), 417–433. https://doi.org/10.1287/trsc.2019.0914
	CutFrom *int

	// now, when set, is the clock of the elapsed times reported (tests).
	now func() time.Time
	// bests, when set, is told each new best of each worker, whichever came
	// first, with its worker: the turns before the changes of a replanning
	// weigh them on other objectives (see beforeChanges). Progress is then
	// told nothing.
	bests func(Progress)
	// order, when it names every worker, runs them one after another in
	// that order, rather than together: for the tests of what must not
	// depend on their race.
	order []int
	// spent, when set, is told the moves of the search once it is over,
	// those of the worker that made the most, with the phases before: the
	// search of a combination of groups hands them to the progress of the
	// next (see searchLinked).
	spent func(moves int)
	// turns says that the moves given are those of a turn before the
	// changes of a replanning (see beforeChanges, which sets it with
	// bests), not those the search was given: such a search keeps the
	// history of its profile, whatever the share (see
	// Profile.HistoryShare).
	turns bool
}

// Progress describes the best schedule found so far by Search.
type Progress struct {
	Elapsed    time.Duration
	Iterations int
	Scores     []Score
	// Schedule is the best schedule found so far, with its Scores. It is
	// not shared with the search, and can be kept.
	Schedule *Schedule

	// worker is the worker that found the schedule (see beforeChanges).
	worker int
}

// Search plans the period with a local search in pure Go: a greedy
// construction, then moves accepted when the schedule is not worse than the
// current one or than the one of so many moves ago (late acceptance hill
// climbing; Burke & Bykov, 2017). A few times on the way, the search goes
// back to the best schedule it has found (Profile.GoBack). A move re-times
// a whole day, or takes one interview out and puts it back with its
// neighbours pushed apart (a wave), or removes some candidates, at random
// or among related ones, and inserts them back in the best place (ruin and
// recreate; Schrimpf et al., 2000; Shaw, 1998), or exchanges two times of a
// day along a chain of interviews: one move in ten, and four in five on the
// meetings of two recruiters once who is met is settled (see
// SearchOptions.Kempe and Profile.KempePairs).
// The search gives more moves to the kind that lately improved the schedule
// most for the work it took (Ropke & Pisinger, 2006). The objectives are
// compared lexicographically (Ehrgott, 2005): the first one decides, the
// next one only breaks ties, and so on.
//
// The schedule improves with time but its optimality is not proven, except
// for objectives that reach a bound: everybody served, for instance, or the
// time the meetings held take of the recruiters at least. Search stops when ctx is done, after SearchOptions.Iterations
// moves, after SearchOptions.Patience without improvement, or when every
// objective is proven optimal; set at least one of them.
//
// When the pause of the candidates (Options.MinGap) alone makes the time
// grid finer, Search spends the first half of its time, or of its moves, on
// the grid without it, the pause rounded up, then goes on from there on the
// fine grid, where a schedule of the coarse grid holds: five times as many
// starts to try slow the search down.
//
// When MinChanges or MinChangedAgendas comes after other objectives and
// Options.Previous is set, Search first searches on the objectives before
// the first of the two alone, from where it
// starts, by turns of a few hundred moves: it stops at the first turn that
// finds nothing better, when they reach their bounds, or at half of its
// time or of its moves. Then it goes on with all the objectives from the
// best schedule found. Started from the schedule both compare with, where
// every move costs a change, the search would seldom find what the
// objectives before it ask for, when that takes a few interviews moved.
//
// Whatever stops it, Search returns the best schedule found so far: to stop
// it on demand, give it a context created with context.WithCancel and call
// the cancel function; Search returns within a few milliseconds.
//
// References:
//
//   - Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
//     heuristic. European Journal of Operational Research, 258(1), 70–78.
//     https://doi.org/10.1016/j.ejor.2016.07.012
//   - Ehrgott, M. (2005). Multicriteria optimization (2nd ed.). Springer.
//     https://doi.org/10.1007/3-540-27659-9
//   - Ropke, S., & Pisinger, D. (2006). An adaptive large neighborhood
//     search heuristic for the pickup and delivery problem with time
//     windows. Transportation Science, 40(4), 455–472.
//     https://doi.org/10.1287/trsc.1050.0135
//   - Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G. (2000).
//     Record breaking optimization results using the ruin and recreate
//     principle. Journal of Computational Physics, 159(2), 139–171.
//     https://doi.org/10.1006/jcph.1999.6413
//   - Shaw, P. (1998). Using constraint programming and local search methods
//     to solve vehicle routing problems. In M. Maher & J.-F. Puget (Eds.),
//     Principles and practice of constraint programming — CP98 (Lecture Notes
//     in Computer Science, Vol. 1520, pp. 417–431). Springer.
//     https://doi.org/10.1007/3-540-49481-2_30
func Search(ctx context.Context, p *Problem, o Options, so SearchOptions) (*Schedule, error) {
	// A negative patience stopped nothing, and a negative number of moves
	// or of searches meant something nobody wrote.
	if so.Iterations < 0 || so.Patience < 0 || so.Workers < 0 {
		return nil, errNegative
	}

	if ctx.Done() == nil && so.Iterations == 0 && so.Patience == 0 {
		return nil, errNoStop
	}

	ctx = timely(ctx) // a time limit is seen where nothing preempts the search

	if len(p.Links) > 0 {
		return searchLinked(ctx, p, o, so)
	}

	if q, d := p.withDesks(); d != nil {
		return searchDesks(ctx, p, q, d, o, so)
	}

	var before phase

	// When the pause of the candidates alone makes the grid finer, the first
	// half of the budget goes to the coarse grid, where the search finds its
	// way among five times fewer starts, and the second half to the fine one,
	// from where the first stopped: the pauses are then cut down to what
	// they are.
	if cp, co, fine, ok := p.coarse(o); ok && so.Start == nil && so.Iterations != 1 {
		first, cancel := so, context.CancelFunc(func() {})
		ctx1 := ctx

		deadline, timed := ctx.Deadline()
		if timed {
			ctx1, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/2))
		}

		if so.Iterations > 0 {
			first.Iterations = so.Iterations / 2
			so.Iterations -= first.Iterations
		}

		// With nothing but a cancellation to stop it, the first search
		// would take the whole of the time.
		if timed || first.Iterations > 0 || so.Patience > 0 {
			if s, p1, err := search(ctx1, cp, co, first, phase{}, fine); err == nil {
				so.Start, before = s, p1
			}
		}

		cancel()
	}

	so, before = beforeChanges(ctx, p, o, so, before)

	sched, done, err := search(ctx, p, o, so, before, 0)
	if err != nil {
		return nil, err
	}

	if so.Moves != nil {
		so.Moves(done.counts[:])
	}

	if so.spent != nil {
		so.spent(done.most(before))
	}

	if err := requiredHeld(p, sched); err != nil {
		return nil, err
	}

	return sched, nil
}

// phase is what a search on the coarse grid hands to the search on the fine
// one that follows it (see Problem.coarse): its time and the moves of each
// worker, which the progress of the second adds to its own, and the last
// scores it reported, which the second does not report again, with their
// schedule, which the second compares its own with at the end.
type phase struct {
	elapsed time.Duration
	moves   []int
	last    []Score
	told    *Schedule          // the interviews of the schedule told last (see kept), nil for none
	best    *Schedule          // the best schedule of the phases so far, whole and with its scores, told or not
	counts  [moveIDs]MoveCount // what the moves did, since the first phase
}

// most is the number of moves of the worker that made the most, with
// those it made in the phases before.
func (ph phase) most(before phase) int {
	most := 0

	for w, n := range ph.moves {
		if w < len(before.moves) {
			n += before.moves[w]
		}

		most = max(most, n)
	}

	return most
}

// search is Search on one grid, after the phase before when there was one.
// A fine step makes it the first of two searches, on the coarse grid: its
// progress is then written on the fine grid, without the proofs and bounds
// of the coarse one, which do not hold on the fine.
func search(ctx context.Context, p *Problem, o Options, so SearchOptions, before phase, fine time.Duration) (*Schedule, phase, error) {
	pr, err := so.profile()
	if err != nil {
		return nil, phase{}, err
	}

	in, err := newInstance(p, o)
	if err != nil {
		return nil, phase{}, err
	}

	prep := prepare(in, so.Start)

	var long *instance
	if pr.LongStart && len(prep.fixed) == 0 && len(prep.plans) == 0 {
		long = in.long()
	}

	searchers := make([]*searcher, max(1, so.Workers))
	for i := range searchers {
		searchers[i] = newSearcher(in, so.Seed+uint64(i))

		searchers[i].worker = i
		searchers[i].long = long
		searchers[i].grow = prep.grows(pr)

		searchers[i].prof = pr
		searchers[i].retime = pr.Retime
		searchers[i].exact = pr.Exact
		searchers[i].kempe = pr.Kempe

		searchers[i].cutAt(pr.CutFrom)

		searchers[i].apply(prep)
	}

	clock := time.Now
	if so.now != nil {
		clock = so.now
	}

	start := clock()

	var (
		mu       sync.Mutex
		reported []int         // the best score told, or kept back, last
		last     = before.last // the scores told last, by the phase before at first,
		told     = before.told // and the interviews of their schedule (see kept)
		wg       sync.WaitGroup
	)

	// answer returns the best schedule of s with its scores, and whether
	// it is one to tell. A schedule without a required candidate is no
	// answer: told along the way, it would be the one kept by whoever stops
	// the search there, the demo or -best.
	answer := func(s *searcher) (*Schedule, bool) {
		sched := s.schedule()
		s.evaluate(sched, s.best.score)

		if requiredHeld(p, sched) != nil {
			return nil, false
		}

		if fine > 0 {
			sched.Step = fine

			for i := range sched.Scores {
				sched.Scores[i].Proven, sched.Scores[i].Bound = false, 0
			}
		}

		return sched, true
	}

	report := func(s *searcher, sched *Schedule, iterations int) Progress {
		if s.worker < len(before.moves) {
			iterations += before.moves[s.worker]
		}

		return Progress{
			Elapsed:    before.elapsed + clock().Sub(start),
			Iterations: iterations,
			Scores:     slices.Clone(sched.Scores),
			Schedule:   sched,
			worker:     s.worker,
		}
	}

	// tell reports the best of s, when it is better than the one reported
	// last, or when final says so: the end of the search telling its result.
	tell := func(s *searcher, iterations int, final bool) {
		if so.Progress == nil {
			return
		}

		mu.Lock()
		defer mu.Unlock()

		if !final && reported != nil && compare(s.best.score, reported) >= 0 {
			return
		}

		reported = s.best.score

		sched, ok := answer(s)
		if !ok {
			return
		}

		// Told once. The scores told last are not told again along the
		// way, though a schedule the search keeps for its own criteria,
		// finer than the objectives, may have them; nor are the first ones
		// of a phase that starts from where the one before stopped (the
		// fine grid after the coarse one, the search on all the objectives
		// after the turns before the changes). At the end, the schedule the
		// search returns is told all the same, when it is not the one told
		// last (final).
		//
		// Nor is a schedule worse than the one told last, which the phase
		// before told: the search on all the objectives starts from the
		// best of the turns before the changes with the candidates left
		// out placed again, and that start is often worse on the
		// objectives than what the turns told. The reports go one way, in
		// the order of the objectives: a later one may go back for an
		// earlier one to improve.
		if !final && nothingNew(sched.Scores, last) {
			return
		}

		last, told = slices.Clone(sched.Scores), kept(sched)

		so.Progress(report(s, sched, iterations))
	}

	onBest := func(s *searcher, iterations int) { tell(s, iterations, false) }

	tellHistories(searchers, so.HistoryChanged, &mu, func() time.Duration { return before.elapsed + clock().Sub(start) })

	// The turns before the changes are told each new best of each worker,
	// whichever came first: what they make of them must not depend on the
	// race of the workers.
	if so.bests != nil {
		onBest = func(s *searcher, iterations int) {
			mu.Lock()
			defer mu.Unlock()

			if sched, ok := answer(s); ok {
				so.bests(report(s, sched, iterations))
			}
		}
	}

	for _, s := range searchers {
		if len(so.order) != len(searchers) {
			wg.Go(func() { s.run(ctx, so, onBest) })
		}
	}

	wg.Wait()

	if len(so.order) == len(searchers) {
		for _, i := range so.order {
			searchers[i].run(ctx, so, onBest)
		}
	}

	done := phase{elapsed: before.elapsed + clock().Sub(start), counts: before.counts}
	for _, s := range searchers {
		done.moves = append(done.moves, s.moves)
		s.counted(&done.counts)
	}

	s := winner(searchers)
	sched := s.schedule()

	if err := checkRules(p, o, sched); err != nil { // the required are Search's to name
		return nil, phase{}, fmt.Errorf("planning: the search built an invalid schedule: %w", err)
	}

	s.evaluate(sched, s.best.score)

	// The best schedule of the phases, for the one that follows: the
	// schedule of the coarse grid, as it would be told on the fine one,
	// which nothing comes before. The turns before the changes search on
	// some of the objectives only, and beforeChanges keeps theirs.
	own, ok := answer(s)
	done.best = handedOn(before.best, own, ok, fine)

	// A search never returns worse than what the phases before found: with
	// a few moves, the search on all the objectives may end below the
	// schedule it started from, which was told, and the fine grid below
	// the coarse one. It then returns that schedule, with its scores as
	// that phase had them: without the proofs and the bounds, which this
	// search has for its own schedules. Not the turns, nor the coarse
	// grid, whose schedules are only where the next search starts from.
	sched = noWorse(p, o, sched, before.best, fine == 0, so.bests == nil)

	// The schedule the search returns is told at the end when it is not the
	// one told last: another worker's, as good, or one the search kept for
	// its own criteria, with the same scores; or the same one, told by the
	// phase before without the proofs and the bounds this search has for
	// it. Not by the search on the coarse grid: the one on the fine grid
	// starts from its schedule, and tells its own at the end.
	if fine == 0 && so.Progress != nil && another(told, last, sched) {
		last, told = slices.Clone(sched.Scores), kept(sched)

		so.Progress(report(s, sched.clone(), s.moves))
	}

	done.last, done.told = last, told

	return sched, done, nil
}

// nothingNew tells whether the scores are no progress to tell along the
// way: the ones told last (see toldAs), or worse ones.
func nothingNew(scores, last []Score) bool {
	return toldAs(scores, last) || last != nil && compareScores(scores, last) > 0
}

// handedOn is the best schedule a phase hands to the next one: its own, as
// it would be told, when it is the coarse grid, which nothing comes before
// (fine is then the step of the fine one); the one it was handed otherwise.
func handedOn(before, own *Schedule, ok bool, fine time.Duration) *Schedule {
	if ok && fine > 0 {
		return own
	}

	return before
}

// noWorse returns sched, the schedule a search ends on, or a copy of best,
// the best schedule of the phases before it, when sched is worse and best
// keeps the rules of the problem. Only the last search of all returns it,
// on the grid of the problem and on all the objectives.
func noWorse(p *Problem, o Options, sched, best *Schedule, grid, objectives bool) *Schedule {
	if !grid || !objectives || best == nil {
		return sched
	}

	if compareScores(sched.Scores, best.Scores) > 0 && checkRules(p, o, best) == nil {
		return best.clone()
	}

	return sched
}

// another tells whether sched, the schedule a search returns, is to be
// told at the end: something was told, and it was another schedule, or
// this one with other scores, proofs and bounds included.
func another(told *Schedule, last []Score, sched *Schedule) bool {
	return told != nil && (!sameInterviews(told.Interviews, sched.Interviews) || !slices.Equal(last, sched.Scores))
}

// toldAs tells whether the scores are the ones told last, values and
// proofs: nothing new to tell.
func toldAs(scores, last []Score) bool {
	return last != nil && slices.EqualFunc(scores, last, func(a, b Score) bool {
		return a.Value == b.Value && a.Proven == b.Proven
	})
}

// kept returns the interviews of a schedule told, on their own: the
// schedule itself is handed to whoever follows the progress, to keep or to
// change.
func kept(sched *Schedule) *Schedule {
	own := &Schedule{Interviews: slices.Clone(sched.Interviews)}
	for i := range own.Interviews {
		iv := &own.Interviews[i]
		iv.Recruiters, iv.Requests = slices.Clone(iv.Recruiters), slices.Clone(iv.Requests)
	}

	return own
}

// clone returns a copy of the schedule that shares nothing with it.
func (s *Schedule) clone() *Schedule {
	c := *s
	c.Interviews = kept(s).Interviews
	c.Unscheduled, c.Impossible, c.Scores = slices.Clone(s.Unscheduled), slices.Clone(s.Impossible), slices.Clone(s.Scores)
	c.OutOfReach = slices.Clone(s.OutOfReach)
	c.NoRoom = slices.Clone(s.NoRoom)
	c.Absent.Recruiters, c.Absent.Candidates = slices.Clone(s.Absent.Recruiters), slices.Clone(s.Absent.Candidates)

	return &c
}

// sameInterviews tells whether two schedules hold the same interviews, in
// the order of sortInterviews.
func sameInterviews(a, b []Interview) bool {
	return slices.EqualFunc(a, b, func(x, y Interview) bool {
		return x.Candidate == y.Candidate && x.Start == y.Start && x.End == y.End && x.Fixed == y.Fixed && x.Desk == y.Desk &&
			slices.Equal(x.Recruiters, y.Recruiters) && slices.Equal(x.Requests, y.Requests)
	})
}

// requiredHeld reports an error naming the candidates marked Required that
// the schedule leaves out. A required candidate is a constraint and not an
// objective: a schedule without them is no answer, and saying so plainly is
// of more use than handing over a day that quietly dropped the train. They
// are held when they are complete: a guest who stayed at home (see
// Request.Optional) does not make the schedule one to refuse.
func requiredHeld(p *Problem, s *Schedule) error {
	held := make([]bool, len(p.Requests))

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	var left []string

	for c, complete := range completeCandidates(p, held) {
		if p.Candidates[c].Required && !complete && slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Candidate == c }) {
			left = append(left, p.Candidates[c].Name)
		}
	}

	if len(left) == 0 {
		return nil
	}

	return fmt.Errorf("planning: required, and left out of the schedule: %s", strings.Join(left, ", "))
}

// placed is one interview of a solution: an option at a start slot.
type placed struct {
	option int
	start  int
}

// solution is a schedule and its score, as plans per candidate. Plans are
// never modified in place, so copying the outer slice is a snapshot.
type solution struct {
	plans [][]placed
	score []int
	rooms map[inRoom]int // the room of each interview, with named rooms (see searcher.housed)
}

type searcher struct {
	// offGrid tells that an interview kept from the schedule to start from
	// is off the grid or out of the days: the slots it takes are rounded
	// out, and the times the search counts on them (see countsSlots) are
	// not those of Evaluate. Their scores are then never said proven.
	offGrid bool

	// fitting holds the interviews of the plan fits checks, again and
	// again, rather than new ones each time (see fits).
	fitting []Interview
	// trial holds the plan a move tries, again and again (see trialWith).
	trial []placed

	in     *instance
	rnd    *rand.Rand
	crit   []criterion
	spanAt int // index of MinRecruiterSpan in crit, or -1
	gapAt  int // index of MinRecruiterBreaks in crit, or -1
	// crumbsAt is the index of MinRecruiterCrumbs in crit, or -1: crumbs[u]
	// is the free time of unit u in runs of fewer slots than usefulSlots,
	// among those of working, which are in no break of the day.
	crumbsAt    int
	crumbs      []int
	working     bitset
	usefulSlots int
	// wishAt is the index of MinUnpreferredHours in crit, or -1: wishR[h][t]
	// and wishC[c][t] are how many slots from t on are all in the hours
	// recruiter h or candidate c prefers, and nil for no preference.
	wishAt       int
	wishR, wishC [][]int32
	// coverAt is the index of MinUncovered in crit, or -1, and cover what the
	// search knows of the stand-ins then.
	coverAt int
	cover   *covering
	// busiestAt is the index of MinBusiestDays in crit, or -1; dayMostR and
	// dayMostC are Recruiter.MaxPerDay and Candidate.MaxPerDay, nil when
	// nobody has one.
	busiestAt          int
	dayMostR, dayMostC []int
	// idleAt and idleSpreadAt are the indexes of MinRecruiterIdle and of
	// MinRecruiterIdleSpread in crit, or -1. Both are counted by score from
	// idle, the free slots inside each recruiter's day, and the spread
	// looks only at the days with two interviews or more, which dayMeets
	// counts.
	idleAt       int
	idleSpreadAt int
	// idleMaxAt is the index of MinRecruiterIdleMax in crit, or -1. The
	// longest free time is read from idleCount, which counts the
	// recruiters' days by their free slots, and idleTop, the most free
	// slots a day has: refresh keeps both, so neither the score nor the
	// guide of a placement walks the days (see idleMaxIncrease).
	idleMaxAt int

	// candEndAt is the index of MinCandidateDayEnds in crit, or -1, and
	// stayAt that of MinCandidateStays.
	candEndAt, stayAt int

	// worker is the index of the searcher among those of Search, and moves
	// the moves it made, which the search on the fine grid adds to its own.
	worker, moves int
	idleCount     []int
	idleTop       int
	returnsAt     int     // index of the guests' returns in crit, or -1
	brokenAt      int     // index of the continuous guests' returns in crit, or -1
	invited       [][]int // [recruiter]: for a guest somewhere, the candidates who meet them
	// fixedVisits[recruiter]: for a guest, the fixed interviews of the
	// candidates who meet them, which no plan holds (see guestReturns). Nil
	// without a fixed interview.
	fixedVisits [][]guestVisit
	// invitesContinuous[c]: candidate c invites a Recruiter.Continuous guest.
	invitesContinuous []bool
	idle              []int // [unit]: free slots between first and last
	dayMeets          []int // [unit]: interviews of the recruiter that day
	usedAt            int   // index of MinRecruiters in crit, or -1
	shortAt           int   // index of MinShortfall in crit, or -1
	// withMeetings[recruiter]: the meetings held with them, as
	// Recruiter.MaxMeetings counts them; nil without MinShortfall and
	// without a maximum.
	withMeetings  []int
	halfAt        int // index of MinRecruiterHalfDays in crit, or -1
	placesAt      int // index of MinRecruiterPlaces in crit, or -1
	panelSpreadAt int // index of MinPanelSpread in crit, or -1
	encountersAt  int // index of MaxEncounters in crit, or -1
	// takes[c] is the seats candidate c takes in a sitting, apart[c] those
	// they never sit with, nil without any; short counts the sittings short
	// of their fewest seats, and joining bars the placements from opening
	// one (see dissolve). leastSeats is the most of the fewest seats of the
	// recruiters, nought when a sitting of one is held everywhere; filling
	// has a sitting filled before another opens, canFill the slots where one
	// may (see fill), and opening bars the sittings held already (see
	// openOne). met counts the sittings of each pair of
	// candidates (see pairOf), nil without MaxEncounters, and pairs those
	// who have one.
	takes      []int
	apart      [][]int32
	short      int
	joining    bool
	leastSeats int
	filling    bool
	opening    bool
	canFill    map[table]bitset
	met        []int16
	pairs      int
	visitsAt   int // index of MinRecruiterVisits in crit, or -1
	endAt      int // index of MinDayEnds in crit, or -1
	wholeAt    int // index of MinSpan in crit, or -1
	// completeFirst: complete candidates rank before meetings.
	completeFirst bool
	completeAt    int // index of the first criterion counting complete candidates, or -1

	fixed  []Interview // kept as they are (see SearchOptions.Start)
	pinned []bool      // [candidate]: has fixed interviews, never planned
	// needed[candidate]: marked Candidate.Required, so the schedule holds no
	// interest without them. They are inserted first and a move that cannot
	// put one of them back is refused.
	needed  []bool
	needing bool // some candidate is needed: nothing to check otherwise

	// The masks hold the parts of a candidate's plan, as bits: a request
	// outside meetings, or a whole meeting (see Request.Meeting).
	optionsOf [][]int   // options of each candidate, largest first
	every     [][]int   // the options of each candidate while optionsOf is frozen (see freeze)
	prefer    []seat    // where gather sends each candidate; nil when it chose nothing
	frozen    [][]int   // the options this leaves each candidate (see freeze)
	thawAfter int       // moves without a better schedule before they have them all back (see thawDue)
	gathered  bool      // gather was called: once for a search
	holding   [][][]int // [candidate][part]: the options holding the part
	longest   [][]int   // [candidate][part]: the longest of them, in slots
	before    []uint64  // [option]: parts of its candidate to hold before it (ranks, identical meetings)
	// lower[option] and higher[option]: the parts of its candidate of a
	// lower rank and of a higher one (see Request.Rank). The ranks order
	// the interviews that take place: what the candidate needs of the
	// lower ranks is in before, and a guest of a lower rank (see
	// Request.Optional) may stay at home, but is never met after an
	// interview of a higher one.
	lower, higher []uint64
	fewest        [][]int8 // [candidate][mask]: fewest interviews holding the parts of mask
	optMask       []uint64 // parts of each option
	fullMask      []uint64 // every part of each candidate
	unitOf        []int    // [request]: the meeting it counts as (see Problem.units)
	spare         []bool   // [request]: its candidate is complete without it (see Problem.spares)
	anyOne        []bool   // [request]: of a member of a team met by any one of them (see Problem.anyOne)
	// needMask[candidate]: the parts the candidate cannot do without, which
	// is every part but those made only of optional requests (see
	// Request.Optional). Complete means holding these, no more.
	needMask []uint64
	possible []uint64 // parts of each candidate that some option holds
	repeats  []bool   // [candidate]: meets a recruiter with a gap in two parts
	bound    []int    // obvious bound of each objective, in score units
	// sessionEnd[t]: the slot after the end of the session holding slot t.
	sessionEnd []int
	spans      []span // the windows of the requests left, kept for reachable
	// anchor holds, while the beginning of a plan is searched again, the
	// interviews kept at its end, in the order of time, and anchorMask what
	// they hold (see bestPlacementBetween); nil and nought otherwise.
	anchor      []placed
	anchorMask  uint64
	anchorPicks uint64 // the recruiters shared by choices that the end kept holds (see picks)
	// picks[option]: the recruiters shared by the choices of its candidate
	// that it holds, one bit each (see Problem.sharedChoices): a plan holds
	// each of them once at most.
	picks []uint64
	// pickFirst[option]: the parts of the twin choices it waits for while a
	// plan is built (see twinChoices).
	pickFirst []uint64
	// prefs sums up the scores (see Request.Score), and prefGain[option] is
	// what it takes off the sum of its candidate's worst scores: nil
	// without MinPreferences and MinRegret.
	prefs    preferences
	prefGain []int
	// halves: the slots of the morning of a day, offsets [0, halves[0]), and
	// of the afternoon, offsets [halves[1], perDay).
	halves       [2]int
	days, perDay int
	breaks       []Interval // over the period

	// The presence of the recruiters is kept by unit: a recruiter on a day,
	// unit h*days + d (see unit).
	busy []bitset // [recruiter]: busy slots
	// sit holds, for each recruiter who receives several candidates at once
	// (see Recruiter.Capacity), the sitting that starts at each slot; nil
	// for the others, and nil altogether when there is no such recruiter.
	sit    [][]sitting
	track  []int32   // [candidate]: their track, as a number (see Candidate.Track)
	owner  [][]int32 // [recruiter][slot]: the place of a busy slot, with journeys or MinRecruiterPlaces only
	places [][]int32 // [unit]: the places of the day, with MinRecruiterPlaces only
	jury   []int     // [request]: its jury (see Problem.juries), with MinPanelSpread only
	juryAt []int     // [jury]: the interviews it holds, with MinPanelSpread only
	// fixedBusy: the busy slots of the fixed interviews, which even eject
	// respects; nil without them.
	fixedBusy []bitset
	first     []int     // [unit]: first busy slot, -1 when free all day
	last      []int     // [unit]: last busy slot
	span      []int     // [unit]: last + 1 - first
	gaps      []int     // [unit]: runs of free time between first and last
	half      [][2]bool // [unit]: busy in the morning, in the afternoon
	// dayEnd[d]: the end of the last interview of day d, as a time of day
	// in minutes; 0 without interviews.
	dayEnd []int
	// wholeLo, wholeHi: the start of the first interview and the end of the
	// last one over the period, in minutes; wholeLo is -1 without any.
	wholeLo, wholeHi int

	// rooms is Options.Rooms, and atSlot[t] how many interviews are held in
	// slot t, over everybody. Both are left out without a cap: the count
	// costs a pass over every slot of every placement, and most problems
	// have no hall to run out of.
	rooms  int
	atSlot []int
	// count counts the interviews against the named rooms, by how many
	// people they hold (see Problem.Rooms); nil without. roomsBefore are the
	// interviews whose rooms are kept when they can be (see roomBefore).
	count       *roomCount
	roomsBefore []Interview
	// houses gives the rooms, and rooming those of the last schedule housed
	// (see housed), kept with the best one.
	houses  *housing
	rooming map[inRoom]int
	// gapMinutes[recruiter] is Recruiter.MinGap, in minutes.
	gapMinutes []int

	// spread is Options.BreakSpread, -1 without one, and meets[h] how many
	// interviews recruiter h has: a recruiter with fewer than two is left
	// out of the comparison.
	spread int
	meets  []int

	// earlier and later hold the precedences, per candidate: the candidates
	// that must be over before this one begins, and those that must not
	// begin before it is over. Both nil without precedences, which is what
	// inOrder tests to cost nothing on a problem that has none.
	earlier, later [][]int
	// fixFirst and fixLast bracket the fixed interviews of each candidate,
	// -1 for none. A fixed candidate is pinned and has no entry in plans,
	// so a precedence against one would be invisible without this: the
	// candidate replanned around them would be free to come after.
	fixFirst, fixLast []int
	// ahead holds, while a day is re-timed, the interviews already put back
	// for each candidate: they are marked busy ahead of the plans (see
	// hold), which have none of that day until the retiming is over. The
	// order between candidates reads the plans, so without this two
	// candidates of the day were placed as if neither had an interview, in
	// whatever order the retiming took them. Nil outside a retiming.
	ahead map[int][]placed

	// retime is the share of the moves that try a retiming, or negative to
	// leave the choice to the yields (see yieldDecay).
	retime float64
	// prof is the profile the search goes by (see Profile).
	prof Profile
	// long is the problem where every meeting lasts the longest length, on
	// the grid of in, for the start of Profile.LongStart; nil without it.
	long *instance
	// grow asks for the start of Profile.GrowStart. While it is made,
	// heldOut are the candidates not yet in play, in the order of the
	// greedy, and heldParts what possible said of each, which is zero
	// meanwhile so that no move places them; inPlay counts the others and
	// toGrow all of them. A stage lasts stageMoves moves, to move stageEnd,
	// or stageTime, to stageUntil, when the search has a time limit and no
	// number of moves (see planStages).
	grow       bool
	heldOut    []int
	heldParts  []uint64
	inPlay     int
	toGrow     int
	stageMoves int
	stageEnd   int
	stageTime  time.Duration
	stageUntil time.Time
	// tried, made, held, better and bests count the moves of each kind of
	// the registry (see registry and MoveCount), what a measurement reads;
	// moved is the kind of the move just made, noMove for none.
	tried, made, held, better, bests [moveIDs]int
	moved                            moveID
	// inserted holds the candidates recreate has placed in this move, in
	// the order it placed them, and mended tells whether mend took some
	// of them back to keep the rules over several candidates.
	inserted []int
	mended   bool
	// cutFrom: the interviews a candidate needs for a cut to take its end
	// (see cutEnd); zero, no cuts (see cutAt).
	cutFrom   int
	startCuts int // the cuts of a beginning kept, among made[cutMove]
	trimmed   int // the trims kept, among made[cutMove]
	// yields holds what each kind of move brought (see yieldDecay), and
	// charges the kinds drawn for the current move, which credit settles.
	yields  [moveKinds]yield
	charges []charge
	// work counts the work done, deterministically: one per test of a
	// placement (free) and one per slot marked or cleared (mark). Time would
	// make a seed give another schedule on another machine.
	work int64
	// shortest is the length of the shortest interview, in slots: the step
	// of a wave, which a fine grid would otherwise make too small to open
	// any room.
	shortest int
	exact    float64 // SearchOptions.Exact
	kempe    float64 // SearchOptions.Kempe
	pairing  bool    // whether kempe is to become Profile.KempePairs (see paceKempe)
	path     []node  // the exploration of the placements of a candidate, a buffer (see bestPlacementFrom)
	served   []int   // the candidates with an interview, a buffer (see ruin)
	// A Kempe exchange (see kempeAt): the interviews of its day as long as
	// the one drawn, for all the times tried; those at its two times; for
	// each recruiter, then each candidate, the links of the chain they
	// hold; the entries of that in use; the links still to follow.
	kempeDay     []link
	kempeChain   []link
	kempeHolding [][]int
	kempeHeld    []int
	kempeTodo    []int
	kempeNew     []change // the plans of the chain once exchanged
	kempeTop     []int    // the best score of the times tried (see kempeBest)
	// A block of interviews (see growBlock): those of its day; for each
	// recruiter, then each candidate, the ones that hold them; the entries
	// of that in use; the interviews still to grow from; and the best score
	// of the times tried (see shiftBest).
	blockPieces  []piece
	blockHolding [][]int
	blockHeld    []int
	blockTodo    []int
	blockTop     []int
	// recomposing tells whether some team interview may change its
	// members (see recompose).
	recomposing bool
	// swapping tells whether candidates may exchange the alternatives of
	// their choices, with their times (see swapChoices); alone[request] is
	// the option that holds the request and nothing else, -1 for none.
	swapping bool
	alone    []int
	swapTop  []int
	// reassigning tells whether the interviews of a few recruiters may be
	// given again the best way at once, with scores to weigh them by (see
	// reassign); regretFirst whether MinRegret comes before MinPreferences.
	reassigning bool
	regretFirst bool
	// robbing tells whether a chain of places may give a candidate a
	// recruiter who is full (see robin).
	robbing bool
	// compounding tells that a candidate meets one recruiter of several,
	// alone with them: what the compound move changes (see compound).
	compounding bool
	wanting     [][2]int   // [candidate, interview]: those a better alternative may take the place of
	holders     [][]holder // [recruiter]: the interviews that hold them by a choice (see robin)
	// ignoreMost lets free leave the most of each recruiter's meetings
	// aside, while a chain looks for its times: the recruiter a relay takes
	// is full until the next relay leaves (see startFor).
	ignoreMost bool
	// The tables of exactDay, kept between moves.
	exactFit             [][]int
	exactCost, exactBack []int32

	// bucket and byStart are scratch for retiming.reorder, and touched for
	// mark, kept here and not where they are used so that a move does not
	// allocate them again.
	bucket  []int
	byStart []unit
	touched []int
	sorted  []placed

	plans   [][]placed
	contrib [][]int // score contribution of each candidate
	// fairLevel[c][k], for MaxFairShare: the criterion candidate c counts
	// on with k of their meetings held, -1 with all of them; empty for a
	// candidate who asks for none, and when it is no objective. Its
	// criteria are fairFrom to fairTo, one after the other.
	fairLevel        [][]int
	fairFrom, fairTo int
	// rfLevel[r][k], for MaxRecruiterFairShare: the criterion recruiter r
	// counts on with k of the meetings asked of them held, -1 with all of
	// them; empty for a recruiter asked for none, and nil when it is no
	// objective. Its criteria are rfFrom to rfTo; rfHeld counts the
	// meetings held with each recruiter, and rfMeeting is the meeting each
	// request is one of, -1 for none (see recruiterMeetings).
	rfLevel      [][]int
	rfFrom, rfTo int
	rfHeld       []int
	rfMeeting    []int
	rfStepped    []int    // the recruiters recruiterSharesOf raised, to bring back
	shareSkips   [][2]int // the ranges of crit vector leaves to others: those of the shares and of the loads, in order
	// The criteria of MinRecruiterLoad are loadFrom to loadTo, one per
	// recruiter, the most loaded first. loadOff[h] is what the fixed
	// interviews of recruiter h count beside the slots they take (see
	// fixLoads), and loads the buffer score sorts them in; both nil without
	// the objective.
	loadFrom, loadTo int
	loadOff          []time.Duration
	loads            []int
	// changesAt is the index of MinChanges in crit, or -1; kept[o] are the
	// starts at which option o holds an interview of Options.Previous as
	// it was, nil without them or without MinChanges and MinChangedAgendas
	// (see indexChanges); previous counts those
	// interviews, keepable[c] those of candidate c some option holds, and
	// fixedKept those the fixed interviews hold (see keepFixed).
	changesAt int
	kept      [][]int
	previous  int
	keepable  []int
	fixedKept int
	// agendasAt is the index of MinChangedAgendas in crit, or -1. Each
	// candidate counts in their own contribution (see agendaValue), from
	// prevOf, their interviews of Options.Previous; each recruiter is
	// counted by score, from prevBy, the interviews of Options.Previous they
	// are in, heldBy those they are in now and keptBy those of them held as
	// they were, the fixed interviews counted apart in fixedHeldBy and
	// fixedKeptBy. fixedAgendas is what the fixed candidates add to the
	// total (see keepFixed). All nil without Options.Previous.
	agendasAt int
	// calledAt is the index of the candidates called back in crit, or -1:
	// told[c] is how many interviews candidate c was told, and sameFixed the
	// fixed candidates whose interviews are those (see Options.MostCalled).
	calledAt                 int
	told                     []int
	sameFixed                int
	prevOf, prevBy           []int
	heldBy, keptBy           []int
	fixedHeldBy, fixedKeptBy []int
	fixedAgendas             int
	// org is the tables of the organisations, nil without any.
	org   *orgTables
	total []int // sum of the contributions
	// lastHeld is, for each candidate, the interviews they held when their
	// plan was last emptied, undone moves included: where eject puts them
	// back first. Each is a buffer of its own, never a plan, so that writing
	// over it leaves the plans and the log alone.
	lastHeld [][]placed
	heldBack int // the candidates eject put back where they last were

	log        []change // changes of the current move, to undo it
	ignoreBusy bool     // placements ignore the other candidates (see eject)
	noisy      bool     // bestPlacement returns a random complete placement (see recreate)
	current    []int    // the score of the schedule the search holds, its plans being those of plans
	best       solution
	history    [][]int

	// For the deviation from the record (see Profile.Deviation): whether the
	// run may accept by it and whether it does yet, the last worsenings the
	// moves brought, how many were noted in all, and the one now allowed;
	// nil allows none.
	mayDeviate bool
	deviates   bool
	worsened   [][]int
	worsenedAt int
	allowed    []int

	// paced and pace, for a history that is a share of the moves of a run
	// with a time limit alone: when the run started, and the time after
	// which it tells how many moves it makes; nought once told, or when
	// there is nothing to tell (see paceHistory).
	paced time.Time
	pace  time.Duration
	// shortened, when set, is told that the history is made shorter, by
	// startHistory for a run given its moves or by paceHistory along the
	// way: whether the moves were given, those made, those expected in
	// all, and the lengths before and after (see
	// SearchOptions.HistoryChanged).
	shortened func(given bool, made, expected, from, to int)
	// wentBack counts the returns to the best schedule (see goBack) of a run,
	// and backFrom and backTime are when it started and the time it had,
	// nought without a time limit.
	wentBack int
	backFrom time.Time
	backTime time.Duration
}

// tellHistories has each searcher tell a history it makes again to told,
// if there is one to tell (see SearchOptions.HistoryChanged): one call at
// a time, under mu as the reports of the progress are, with the time
// elapsed of the whole search, as theirs. The moves are those of the
// search that shortens, which its length was counted from: the phases
// before are not added.
func tellHistories(searchers []*searcher, told func(HistoryChange), mu *sync.Mutex, elapsed func() time.Duration) {
	if told == nil {
		return
	}

	for _, s := range searchers {
		s.shortened = func(given bool, made, expected, from, to int) {
			mu.Lock()
			defer mu.Unlock()

			told(HistoryChange{Elapsed: elapsed(), Worker: s.worker, Made: made, Expected: expected, Given: given, From: from, To: to})
		}
	}
}

type change struct {
	candidate int
	plan      []placed
}

func newSearcher(in *instance, seed uint64) *searcher {
	nC, nR := len(in.p.Candidates), len(in.p.Recruiters)
	nU := nR * in.o.days()
	s := &searcher{
		in:            in,
		rnd:           rand.New(rand.NewPCG(seed, 0x6a09e667f3bcc908)), //nolint:gosec // reproducible search, not cryptography
		crit:          in.crit,
		retime:        -1,
		prof:          DefaultProfile(),
		spanAt:        indexOf(in.crit, MinRecruiterSpan),
		gapAt:         indexOf(in.crit, MinRecruiterBreaks),
		crumbsAt:      indexOf(in.crit, MinRecruiterCrumbs),
		wishAt:        indexOf(in.crit, MinUnpreferredHours),
		coverAt:       indexOf(in.crit, MinUncovered),
		busiestAt:     indexOf(in.crit, MinBusiestDays),
		idleAt:        indexOf(in.crit, MinRecruiterIdle),
		idleSpreadAt:  indexOf(in.crit, MinRecruiterIdleSpread),
		idleMaxAt:     indexOf(in.crit, MinRecruiterIdleMax),
		candEndAt:     indexOf(in.crit, MinCandidateDayEnds),
		stayAt:        indexOf(in.crit, MinCandidateStays),
		changesAt:     indexOf(in.crit, MinChanges),
		agendasAt:     indexOf(in.crit, MinChangedAgendas),
		calledAt:      slices.IndexFunc(in.crit, func(cr criterion) bool { return cr.called }),
		returnsAt:     slices.IndexFunc(in.crit, func(cr criterion) bool { return cr.returns }),
		brokenAt:      slices.IndexFunc(in.crit, func(cr criterion) bool { return cr.broken }),
		invited:       make([][]int, nR),
		spread:        -1,
		meets:         make([]int, nR),
		usedAt:        indexOf(in.crit, MinRecruiters),
		shortAt:       indexOf(in.crit, MinShortfall),
		halfAt:        indexOf(in.crit, MinRecruiterHalfDays),
		placesAt:      indexOf(in.crit, MinRecruiterPlaces),
		panelSpreadAt: indexOf(in.crit, MinPanelSpread),
		encountersAt:  indexOf(in.crit, MaxEncounters),
		visitsAt:      indexOf(in.crit, MinRecruiterVisits),
		endAt:         indexOf(in.crit, MinDayEnds),
		wholeAt:       indexOf(in.crit, MinSpan),
		pinned:        make([]bool, nC),
		needed:        make([]bool, nC),
		optionsOf:     make([][]int, nC),
		holding:       make([][][]int, nC),
		longest:       make([][]int, nC),
		before:        make([]uint64, len(in.options)),
		lower:         make([]uint64, len(in.options)),
		higher:        make([]uint64, len(in.options)),
		optMask:       make([]uint64, len(in.options)),
		picks:         make([]uint64, len(in.options)),
		pickFirst:     make([]uint64, len(in.options)),
		fullMask:      make([]uint64, nC),
		needMask:      make([]uint64, nC),
		possible:      make([]uint64, nC),
		days:          in.o.days(),
		perDay:        in.g.perDay,
		breaks:        in.o.everyDay(in.o.Breaks),
		busy:          make([]bitset, nR),
		first:         make([]int, nU),
		last:          make([]int, nU),
		span:          make([]int, nU),
		gaps:          make([]int, nU),
		dayMeets:      make([]int, nU),
		half:          make([][2]bool, nU),
		dayEnd:        make([]int, in.o.days()),
		wholeLo:       -1,
		plans:         make([][]placed, nC),
		lastHeld:      make([][]placed, nC),
		contrib:       make([][]int, nC),
		total:         make([]int, len(in.crit)),
	}

	s.indexIdle(nU)
	s.indexCrumbs(nU)
	s.indexPreferred()
	s.indexCovers()
	s.indexPerDay()

	s.indexPrecedences()

	part, parts := in.parts()
	s.unitOf, _ = in.p.units()
	s.spare, s.anyOne = in.p.spares(), in.p.anyOne()
	s.recomposing = in.recomposable()

	s.maskParts(part, parts)

	s.indexFairShares()
	s.indexRecruiterShares()
	s.indexLoads()
	s.indexShareSkips()
	s.indexChanges()

	for o := range in.options {
		opt := &in.options[o]

		for _, r := range opt.requests {
			s.optMask[o] |= 1 << part[r]

			rank := in.p.Requests[r].Rank
			if rank == 0 {
				continue
			}

			for _, q := range in.requestsOf[opt.candidate] {
				switch k := in.p.Requests[q].Rank; {
				case k > 0 && k < rank:
					s.lower[o] |= 1 << part[q]
				case k > rank:
					s.higher[o] |= 1 << part[q]
				}
			}
		}

		// The lower ranks come before: those the candidate needs must be
		// held, the others may be missing.
		s.before[o] = s.lower[o] & s.needMask[opt.candidate]
		s.possible[opt.candidate] |= s.optMask[o]
		s.optionsOf[opt.candidate] = append(s.optionsOf[opt.candidate], o)
	}

	s.indexOrganisations(part)
	s.breakSymmetries()
	s.indexPicks(part)
	s.indexPreferences()

	if s.shortAt >= 0 || slices.ContainsFunc(in.p.Recruiters, func(r Recruiter) bool { return r.MaxMeetings > 0 }) {
		s.withMeetings = make([]int, len(in.p.Recruiters))
	}

	s.indexSwaps()
	s.indexRobin()
	s.indexCompound()
	s.repeats = in.repeats()

	for c := range s.optionsOf { // largest groups first, the best scores first: good placements are found early
		slices.SortStableFunc(s.optionsOf[c], func(a, b int) int {
			return cmp.Or(len(in.options[b].requests)-len(in.options[a].requests), s.gainOf(a)-s.gainOf(b))
		})

		s.holding[c] = make([][]int, parts[c])
		s.longest[c] = make([]int, parts[c])

		for _, o := range s.optionsOf[c] {
			for m := s.optMask[o]; m != 0; m &= m - 1 {
				i := bits.TrailingZeros64(m)
				s.holding[c][i] = append(s.holding[c][i], o)
				s.longest[c][i] = max(s.longest[c][i], in.options[o].length)
			}
		}
	}

	for h := range s.busy {
		s.busy[h] = newBitset(in.g.slots)
	}

	s.seatRecruiters()
	s.indexTables()

	s.gapMinutes = make([]int, len(in.p.Recruiters))
	for h := range s.gapMinutes {
		s.gapMinutes[h] = int(in.p.Recruiters[h].MinGap / time.Minute)
	}

	if s.rooms = in.o.Rooms; s.rooms > 0 {
		s.atSlot = make([]int, in.g.slots)
	}

	s.countRooms()

	// The breaks are counted for the objective, for the fairness rule, or
	// for both: either one is reason enough to keep them.
	if in.o.BreakSpread != nil {
		s.spread = *in.o.BreakSpread
	}

	if in.travel || s.placesAt >= 0 {
		s.owner = make([][]int32, nR)
		for h := range s.owner {
			s.owner[h] = make([]int32, in.g.slots)
		}
	}

	for u := range s.first {
		s.first[u] = -1
	}

	s.indexJuries()

	s.halves = [2]int{0, in.g.perDay}
	for t := range in.g.perDay {
		halves := halfDaysOf(in.o, in.g.time(t), in.g.time(t)+in.g.step)
		if halves[0] {
			s.halves[0] = t + 1
		}

		if !halves[1] {
			s.halves[1] = t + 1
		}
	}

	s.bound = s.bounds()
	s.fewest = s.fewestInterviews()

	s.sessionEnd = make([]int, in.g.slots)
	for t := in.g.slots - 1; t >= 0; t-- {
		switch {
		case t == in.g.slots-1 || in.session[t+1] != in.session[t]:
			s.sessionEnd[t] = t + 1
		default:
			s.sessionEnd[t] = s.sessionEnd[t+1]
		}
	}

	s.indexGuests()

	complete := slices.IndexFunc(s.crit, func(cr criterion) bool { return countsCandidates(cr.obj) })
	meetings := indexOf(s.crit, MaxMeetings)
	s.completeFirst = complete >= 0 && (meetings < 0 || complete < meetings)
	s.completeAt = complete

	s.shortest = in.shortest()
	s.resetYields()
	s.cutAt(DefaultCutFrom)

	return s
}

// shortest returns the length of the shortest option, in slots: one when
// there is none.
func (in *instance) shortest() int {
	shortest := 0

	for o := range in.options {
		opt := &in.options[o]
		if opt.length > 0 && (shortest == 0 || opt.length < shortest) {
			shortest = opt.length
		}
	}

	return max(shortest, 1)
}

// resetYields gives every kind of move the same yield to start from.
func (s *searcher) resetYields() {
	for k := range s.yields {
		s.yields[k] = yield{gains: 1, work: firstWork}
	}
}

// value returns the yield: improvements per unit of work.
func (y yield) value() float64 {
	if y.work <= 0 {
		return 0
	}

	return y.gains / y.work
}

// share returns the share of the draws that goes to kind a rather than kind
// b, by their yields, a half when neither has any, and never less than
// leastShare to either.
func (s *searcher) share(a, b int) float64 {
	ya, yb := s.yields[a].value(), s.yields[b].value()
	if ya+yb <= 0 {
		return 0.5
	}

	return min(max(ya/(ya+yb), leastShare), 1-leastShare)
}

// draw chooses between kinds a and b by their share, and opens a charge
// for the one chosen.
func (s *searcher) draw(a, b int) int {
	kind := b
	if s.rnd.Float64() < s.share(a, b) {
		kind = a
	}

	s.open(kind)

	return kind
}

// open charges the rest of the current move to kind.
func (s *searcher) open(kind int) {
	s.charges = append(s.charges, charge{kind, s.work})
}

// giveUp closes the charge of the kind drawn last, whose attempt changed
// nothing: that kind pays for its attempt and gets no improvement, and the
// rest of the move is charged to other, as if other had been drawn. Without
// it, a kind that always fails would be paid for the moves that replace it,
// and drawn ever more often.
func (s *searcher) giveUp(other int) {
	ch := s.charges[len(s.charges)-1]
	s.charges = s.charges[:len(s.charges)-1]
	s.yields[ch.kind].work += float64(s.work - ch.from)
	s.open(other)
}

// credit settles the current move: every yield decays, and each kind still
// charged for the move gets its work and, when the move improved the
// current schedule, one improvement.
func (s *searcher) credit(gain bool) {
	for k := range s.yields {
		y := &s.yields[k]
		// The conversions keep the products from being fused with the
		// sums, which would round differently on another machine.
		y.gains = float64(y.gains * yieldDecay)
		y.work = float64(y.work * yieldDecay)
	}

	for _, ch := range s.charges {
		y := &s.yields[ch.kind]
		y.work += float64(s.work - ch.from)

		if gain {
			y.gains++
		}
	}

	s.charges = s.charges[:0]
}

// indexGuests lists, for each recruiter who is a guest somewhere or
// continuous (Recruiter.Continuous), the
// candidates who meet them, as a guest or not: whose visits count their
// returns. A visit that needs them counts like the others: away from one
// visit, they cannot be back for the next without coming back.
func (s *searcher) indexGuests() {
	guest := make([]bool, len(s.in.p.Recruiters))

	for r := range s.in.p.Requests {
		for _, h := range s.in.p.people(r) {
			guest[h] = guest[h] || s.in.p.guest(r) || s.in.p.Recruiters[h].Continuous
		}
	}

	for r := range s.in.p.Requests {
		req := &s.in.p.Requests[r]
		for _, h := range s.in.p.people(r) {
			if guest[h] && !slices.Contains(s.invited[h], req.Candidate) {
				s.invited[h] = append(s.invited[h], req.Candidate)
			}
		}
	}

	s.invitesContinuous = make([]bool, len(s.in.p.Candidates))

	for g, candidates := range s.invited {
		for _, c := range candidates {
			s.invitesContinuous[c] = s.invitesContinuous[c] || s.in.p.Recruiters[g].Continuous
		}
	}
}

// indexPrecedences lists, for each candidate, who must be over before them
// and who must wait for them, and gets ready to hold the fixed interviews
// of either. Nothing is allocated when nothing is ordered.
func (s *searcher) indexPrecedences() {
	in, nC := s.in, len(s.in.p.Candidates)
	if len(in.p.Precedences) == 0 {
		return
	}

	s.earlier, s.later = make([][]int, nC), make([][]int, nC)
	s.fixFirst, s.fixLast = make([]int, nC), make([]int, nC)

	for c := range nC {
		s.fixFirst[c], s.fixLast[c] = -1, -1
	}

	for _, pr := range in.p.Precedences {
		s.earlier[pr.After] = append(s.earlier[pr.After], pr.Before)
		s.later[pr.Before] = append(s.later[pr.Before], pr.After)
	}
}

// indexFairShares sets fairLevel, for MaxFairShare, and counts every
// candidate who asks for meetings as they all start: with nothing held,
// at the least share (see nothingHeld).
func (s *searcher) indexFairShares() {
	at := map[share]int{}

	for i, cr := range s.crit {
		if cr.obj == MaxFairShare {
			if len(at) == 0 {
				s.fairFrom = i
			}

			at[cr.share] = i
			s.fairTo = i + 1
		}
	}

	if len(at) == 0 {
		return
	}

	s.fairLevel = make([][]int, len(s.contrib))

	for c, n := range s.in.p.meetingsAsked() {
		if n == 0 {
			continue
		}

		s.fairLevel[c] = make([]int, n+1)
		for k := range n {
			s.fairLevel[c][k] = at[shareOf(k, n)]
		}

		s.fairLevel[c][n] = -1

		s.nothingHeld(s.contrib[c], c)
		s.total[s.fairLevel[c][0]]++
	}
}

// nothingHeld sets in dst, cleared, what candidate c counts with nothing
// held: nought on every criterion but the least share, for MaxFairShare,
// where they count one. Inserting nothing is no zero then: a candidate
// left out is the worst served of all.
func (s *searcher) nothingHeld(dst []int, c int) {
	s.fairShare(dst, c, 0)

	if s.prefGain == nil {
		return
	}

	for i, cr := range s.crit {
		switch cr.obj {
		case MinPreferences:
			dst[i] = s.prefs.worst[c]
		case MinRegret:
			dst[i] = s.regretValue(cr, c, 0)
		default:
		}
	}
}

// shareAt returns the criterion of MaxFairShare candidate c counts on with
// held of their meetings held, -1 with all of them or without the
// objective.
func (s *searcher) shareAt(c, held int) int {
	if c >= len(s.fairLevel) || len(s.fairLevel[c]) == 0 {
		return -1
	}

	return s.fairLevel[c][held]
}

// compareOne compares two vectors of one candidate, a and b (see vector),
// which count one on the criterion of MaxFairShare at sa and sb (see
// shareAt) and nought on the others: the one on the lesser share is the
// worse, and is told from where the one is rather than by going through the
// hundreds of shares a forum may have, which took a fifth of the search.
func (s *searcher) compareOne(a, b []int, sa, sb int) int {
	if s.fairFrom == s.fairTo {
		return compare(a, b)
	}

	if before := compare(a[:s.fairFrom], b[:s.fairFrom]); before != 0 {
		return before
	}

	switch {
	case sa == sb:
		return compare(a[s.fairTo:], b[s.fairTo:])
	case sb < 0 || sa >= 0 && sa < sb: // a holds the lesser share
		return 1
	default:
		return -1
	}
}

// fairShare sets in dst what candidate c counts for MaxFairShare with held
// of their meetings held: one on that share, unless it is all they asked
// for, and nought on the others.
func (s *searcher) fairShare(dst []int, c, held int) {
	if c >= len(s.fairLevel) || len(s.fairLevel[c]) == 0 {
		return
	}

	clear(dst[s.fairFrom:s.fairTo])

	if i := s.fairLevel[c][held]; i >= 0 {
		dst[i] = 1
	}
}

// maskParts gives each candidate the bits of the parts they must hold and
// of those they need, 64 at most (see MaxInterviews).
func (s *searcher) maskParts(part, parts []int) {
	in := s.in

	for c := range in.requestsOf {
		s.fullMask[c] = 1<<parts[c] - 1
		s.contrib[c] = make([]int, len(s.crit))

		// A part is optional only when every request in it is: a guest
		// invited to a meeting does not make the meeting itself optional,
		// and a team met by any one of its members is needed all the same.
		var needed, seen uint64

		for _, r := range in.requestsOf[c] {
			bit := uint64(1) << part[r]
			seen |= bit

			if !s.spare[r] {
				needed |= bit
			}
		}

		s.needMask[c] = needed & seen
		s.needed[c] = in.p.Candidates[c].Required
		s.needing = s.needing || s.needed[c]
	}
}

// capacity returns the most candidates the hours of the recruiters can hold:
// every interview takes a recruiter's time, so the candidates, taken by
// increasing length, stop fitting once their lengths add up to more than the
// hours available. It ignores the order of the interviews, which is what
// makes it a bound and not a schedule, and it says something on a day where
// the demand is higher than the hours.
//
// The hours are counted twice, and the tighter count kept: all the
// recruiters' hours put together, then each recruiter's on their own, as a
// knapsack per recruiter (Kellerer et al., 2004). A recruiter everybody
// wants to see bounds the complete candidates by those who do not need
// them, plus as many of those who do as fit into their hours, however free
// the others are.
//
// References:
//
//   - Kellerer, H., Pferschy, U., & Pisinger, D. (2004). Knapsack problems.
//     Springer. https://doi.org/10.1007/978-3-540-24777-7
func (s *searcher) capacity() int {
	minutes := int(s.in.g.step / time.Minute)
	free := make([]int, len(s.in.availR)) // each recruiter's minutes
	total := 0

	for h := range s.in.availR {
		for t, ok := range s.in.availR[h] {
			if ok && s.in.session[t] >= 0 {
				free[h] += minutes
			}
		}

		// A recruiter who receives several candidates at once holds as
		// many in every minute: their time counts that many times.
		free[h] *= max(1, s.in.p.Recruiters[h].Capacity)

		total += free[h]
	}

	// The time of one recruiter per request, which is the least a candidate
	// can take: holding two requests at once takes both recruiters for as
	// long as the longer of them. perRecruiter[h] holds the time each
	// candidate takes of recruiter h, nought for one who does not meet them.
	var costs []int

	perRecruiter := make([][]int, len(free))
	eligible := 0

	for c, need := range s.needMask {
		if need == 0 || s.possible[c]&need != need {
			continue
		}

		eligible++
		cost := 0
		of := make([]int, len(free))
		shortest := map[int]int{} // of each choice (see Request.Choice), by unit

		twice := s.meetsTwice(c)
		if twice {
			cost = s.planTimes(c, minutes, of)
		}

		for _, r := range s.in.requestsOf[c] {
			if twice {
				break // counted on the plans themselves
			}

			req := s.in.p.Requests[r]
			if s.spare[r] {
				continue
			}

			length := int(s.in.p.length([]int{r}, s.in.o) / time.Minute)

			// A choice takes the time of one of its alternatives, the
			// shortest at least, and of none of them in particular; so does
			// a team met by any one of its members.
			if req.Choice > 0 || s.anyOne[r] {
				if k, ok := shortest[s.unitOf[r]]; !ok || length < k {
					shortest[s.unitOf[r]] = length
				}

				continue
			}

			cost += length
			for _, h := range s.in.p.people(r) {
				of[h] += length
			}
		}

		for _, length := range shortest {
			cost += length
		}

		costs = append(costs, cost)

		for h, length := range of {
			if length > 0 {
				perRecruiter[h] = append(perRecruiter[h], length)
			}
		}
	}

	fit := fitting(costs, total)

	for h, lengths := range perRecruiter {
		fit = min(fit, eligible-len(lengths)+fitting(lengths, free[h]))
	}

	return fit
}

// meetsTwice tells whether a recruiter is in two of the meetings candidate
// c needs (see Problem.units): held in one interview, such as a meeting with
// Bea and one with the jury Bea sits in, they sit there once (see
// Problem.gather), and adding the meetings up would count them twice.
func (s *searcher) meetsTwice(c int) bool {
	first := map[int]int{} // [recruiter]: the first meeting they are in

	for _, r := range s.in.requestsOf[c] {
		if s.spare[r] {
			continue
		}

		for _, h := range s.in.p.people(r) {
			if u, ok := first[h]; !ok {
				first[h] = s.unitOf[r]
			} else if u != s.unitOf[r] {
				return true
			}
		}
	}

	return false
}

// planTimes adds to of the least time, in minutes, that the plans of
// candidate c holding all they need take of each recruiter, and returns the
// least time they take of the recruiters all together, each counted once
// per interview however many meetings bring them (see leastTimes). For a
// candidate with too many parts to tabulate, it counts only what holds
// whatever the plan: a meeting brings all its people for at least its own
// length, in one interview or another.
func (s *searcher) planTimes(c, minutes int, of []int) int {
	var people []int

	for _, o := range s.optionsOf[c] {
		for _, h := range s.in.options[o].recruiters {
			if !slices.Contains(people, h) {
				people = append(people, h)
			}
		}
	}

	if least, ok := s.leastTimes(c, false, people, [][]int{people}, false); ok {
		for i, h := range people {
			of[h] += least[i] * minutes
		}

		return least[len(people)] * minutes
	}

	cost := 0

	for _, r := range s.in.requestsOf[c] {
		if s.spare[r] || s.in.p.Requests[r].Choice > 0 || s.anyOne[r] {
			continue
		}

		length := int(s.in.p.length([]int{r}, s.in.o) / time.Minute)
		cost = max(cost, length*len(s.in.p.people(r)))

		for _, h := range s.in.p.people(r) {
			of[h] = max(of[h], length)
		}
	}

	return cost
}

// fitting returns how many of costs fit into room, the smallest first.
func fitting(costs []int, room int) int {
	slices.Sort(costs)

	n, used := 0, 0

	for _, cost := range costs {
		if used+cost > room {
			break
		}

		used += cost
		n++
	}

	return n
}

// indexOf returns the index of the first criterion of objective obj, or -1.
func indexOf(crit []criterion, obj Objective) int {
	return slices.IndexFunc(crit, func(cr criterion) bool { return cr.obj == obj })
}

// allMeetings returns the meetings of a schedule where every candidate
// holds as many as a plan of theirs can (see mostMeetings).
func (s *searcher) allMeetings() int {
	n := s.sharedMeetings()
	for c := range s.needMask {
		n += s.mostMeetings(c)
	}

	return n
}

// bounds returns, for each objective, a value no schedule can beat.
func (s *searcher) bounds() []int {
	meetings := 0
	if indexOf(s.crit, MaxMeetings) >= 0 {
		meetings = s.allMeetings()
	}

	b := make([]int, len(s.crit))

	for i, cr := range s.crit {
		if cr.required { // every required candidate that some interviews can hold
			for c, need := range s.needMask {
				if s.needed[c] && need != 0 && s.possible[c]&need == need {
					b[i]--
				}
			}

			continue
		}

		if cr.called {
			b[i] = s.overCalled(s.fewestCalled())

			continue
		}

		switch cr.obj {
		case MaxCompleteCandidates, MaxPriorities, MaxUrgency:
			for c, need := range s.needMask {
				if need != 0 && s.possible[c]&need == need && cr.counts(s.in.p, c) {
					b[i]--
				}
			}

			// The recruiters only have so many hours: whatever the order of
			// the interviews, no schedule serves more candidates than the
			// shortest of them fit into the hours available.
			// The organisations complete count too, wherever their hours
			// come from.
			orgs := s.possibleOrganisations(cr)
			b[i] -= orgs

			if fit := min(s.capacity(), s.hoursBound(cr)) + orgs; -b[i] > fit {
				b[i] = -fit
			}
		case MaxMeetings:
			b[i] = -min(meetings, s.hoursBound(cr)+s.sharedMeetings())
		case MaxGuestTime:
			b[i] = -s.mostGuestTime()
		case MaxTeamMembers:
			b[i] = -s.mostMembers()
		case MaxEncounters:
			b[i] = -s.mostEncounters()
		case MinChanges:
			b[i] = s.fewestChanges()
		case MinChangedAgendas:
			b[i] = s.fewestAgendas()
		case MinPreferences:
			b[i] = s.preferencesBound()
		default: // no obvious bound: zero is never beaten
		}
	}

	s.loadBounds(b)
	s.shareBounds(b)
	s.useBounds(b)

	return b
}

// mostGuestTime returns as much guest time as a schedule can hold, or more:
// each guest in the longest interview that may hold them.
func (s *searcher) mostGuestTime() int {
	longest := map[int]int{}

	for o := range s.in.options {
		opt := &s.in.options[o]
		if len(opt.starts) == 0 {
			continue
		}

		for _, r := range opt.requests {
			if s.in.p.guest(r) {
				longest[r] = max(longest[r], opt.length)
			}
		}
	}

	total := 0
	for _, length := range longest {
		total += length
	}

	return total * int(s.in.g.step/time.Minute)
}

// mostMembers returns as many members of the teams as a schedule can hold,
// or more: each member that some interview may hold.
func (s *searcher) mostMembers() int {
	held := map[int]bool{}

	for o := range s.in.options {
		opt := &s.in.options[o]
		if len(opt.starts) == 0 {
			continue
		}

		for _, r := range opt.requests {
			if s.in.p.Requests[r].Team > 0 {
				held[r] = true
			}
		}
	}

	return len(held)
}

// mostMeetings returns the most requests one plan of candidate c can hold,
// times aside: the interviews of a plan share no part, and hold all that
// the candidate needs. A guest who is never free when the others are is in
// no interview, and two guests never free together are not both counted,
// which is what lets a schedule holding one of them be proven the best
// there is. Nought for a candidate who cannot hold all they need.
func (s *searcher) mostMeetings(c int) int {
	k := bits.OnesCount64(s.fullMask[c])
	if k > maxFewest { // too many sets of parts to tabulate: whatever some interview holds
		if s.possible[c]&s.needMask[c] != s.needMask[c] {
			return 0
		}

		held := map[int]bool{} // the requests, and each meeting with a team as one, below zero

		for _, o := range s.optionsOf[c] {
			for _, r := range s.in.options[o].requests {
				if req := s.in.p.Requests[r]; req.Shared > 0 {
					continue // the organisation's, counted once (see sharedMeetings)
				} else if req.Team > 0 {
					held[-req.Meeting] = true
				} else {
					held[r] = true
				}
			}
		}

		return len(held)
	}

	// best[m]: the most requests in interviews holding exactly the parts
	// of m, or -1 when no set of interviews does.
	best := make([]int, 1<<k)
	most := 0

	for m := 1; m < len(best); m++ {
		best[m] = -1
		low := m & -m

		for _, o := range s.optionsOf[c] {
			// The options of c only hold its k <= maxFewest parts.
			om := int(s.optMask[o]) //nolint:gosec // at most maxFewest bits
			if om&low != 0 && om&^m == 0 && best[m^om] >= 0 {
				best[m] = max(best[m], best[m^om]+s.ownMeetings(o))
			}
		}

		if need := int(s.needMask[c]); m&need == need { //nolint:gosec // at most maxFewest bits
			most = max(most, best[m])
		}
	}

	return most
}

// proven tells, for each objective, whether score reaches its bound while
// all the previous objectives do.
func (s *searcher) proven(score []int) []bool {
	out := make([]bool, len(score))

	for i := range score {
		out[i] = score[i] == s.bound[i] && (i == 0 || out[i-1]) && (!s.offGrid || !countsSlots(s.crit[i].obj))
	}

	return out
}

// noteFixed counts what an interview kept from the schedule to start from
// changes besides the slots it takes (see apply): the juries count it as
// they count the others (see mark), or a spread left without it is one the
// search would even out and Evaluate would not; and off the grid, or out of
// the days, it takes whole slots, or none, which are not its times (see
// offGrid).
func (s *searcher) noteFixed(iv Interview) {
	if s.juryAt != nil {
		for _, r := range iv.Requests {
			if r >= 0 && r < len(s.jury) && s.jury[r] >= 0 {
				s.juryAt[s.jury[r]]++
			}
		}
	}

	g := s.in.g
	d := dayOf(iv.Start)
	start, end := timesOfDay(Interval{iv.Start, iv.End})

	if d < 0 || d >= s.days || (start-g.start)%g.step != 0 || (end-g.start)%g.step != 0 ||
		start < g.start || end > g.start+time.Duration(s.perDay)*g.step {
		s.offGrid = true
	}
}

// countsSlots tells whether the search counts obj on the slots the
// interviews take, where Evaluate counts their times: the same for an
// interview on the grid, and not for one kept off it, whose slots are
// rounded out (see offGrid). The load is counted to the minute (see
// fixLoads), and the rest counts interviews, people or places.
func countsSlots(obj Objective) bool {
	switch obj {
	case MinRecruiterSpan, MinRecruiterBreaks, MinRecruiterIdle, MinRecruiterIdleSpread, MinRecruiterIdleMax, MinRecruiterCrumbs,
		MinRecruiterVisits, MinRecruiterHalfDays, MinCandidateWait, MinCandidateBreaks, MinCandidateStays,
		MinCandidateDayEnds, MinEndTimes, MinDayEnds, MinSpan, MaxGuestTime:
		return true
	default:
		return false
	}
}

// run searches until a stopping criterion; onBest is called with each new
// best solution of this searcher.
func (s *searcher) run(ctx context.Context, so SearchOptions, onBest func(*searcher, int)) {
	ctx = timely(ctx)

	s.refine(ctx, s.construct())
	s.dissolve() // no schedule the search holds has a sitting short of its fewest seats
	s.house()    // nor an interview without a room to go to
	s.planStages(ctx, so)

	s.log = s.log[:0]
	s.best = s.snapshot()
	s.current = s.best.score
	s.startHistory(ctx, so)
	s.startGoingBack(ctx)
	s.startDeviation(so.Iterations)
	s.startKempe()

	improved, settled := time.Now(), 0

	// A schedule of some of the candidates is not one of the problem: it
	// is told when everybody is in play (see Profile.GrowStart), which
	// they are before the search returns, whatever ends it.
	tell := func(it int) {
		if !s.growing() {
			onBest(s, it)
		}
	}

	tell(0)

	it := 1
	defer func() {
		s.moves = it - 1

		if s.growing() {
			s.nextStage(s.moves, true)
			onBest(s, s.moves)
		}
	}()

	for ; so.Iterations == 0 || it <= so.Iterations; it++ {
		// No progress for the time of the patience ends the search, and a
		// stage of the growing start only: the schedule of some of the
		// candidates has given what it could, and the others come in.
		stale := so.Patience > 0 && time.Since(improved) > so.Patience

		if ctx.Err() != nil || stale && !s.growing() {
			return
		}

		if s.provenBest() {
			return
		}

		s.paceHistory(it)
		s.paceDeviation(it, so.Iterations)
		s.paceKempe(it)

		if s.stageOver(it, stale) {
			s.nextStage(it-1, false)
			improved, settled = time.Now(), it-1

			tell(it - 1)
		}

		if s.thawDue(it, settled, so.Iterations) {
			s.thaw() // the seats gather chose have given what they could
		}

		if s.goBackDue(it, so.Iterations) {
			s.goBack()
		}

		if it-settled > s.prof.Stall { // stuck: shake the schedule, whatever it costs
			for range s.prof.Shake {
				if ctx.Err() != nil {
					return
				}

				s.log = s.log[:0]
				s.move()
				s.credit(false)
			}

			if !s.record(s.score()) {
				s.house()
			}

			s.current = s.score()

			for i := range s.history {
				s.history[i] = s.current
			}

			settled = it

			continue
		}

		s.log = s.log[:0]
		s.move()

		score := s.score()
		slot := it % len(s.history)
		better := compare(score, s.current) < 0

		kept := s.accepts(score, slot) && s.record(score)
		if kept {
			s.current = score
		} else {
			s.undo()
		}

		s.credit(better)

		s.history[slot] = s.current

		if kept && s.moved != noMove {
			s.held[s.moved]++

			if better {
				s.better[s.moved]++
			}
		}

		if compare(s.current, s.best.score) < 0 {
			if kept && s.moved != noMove { // not a shake's, kept before it (see Profile.Stall)
				s.bests[s.moved]++
			}

			s.best = s.snapshot()
			improved, settled = time.Now(), it

			tell(it)
		}
	}
}

// provenBest tells whether the best schedule is proven the best there is,
// on every objective: nothing is left to search. Never while the growing
// start holds candidates out, the bounds being those of the problem.
func (s *searcher) provenBest() bool {
	if s.growing() {
		return false
	}

	proven := s.proven(s.best.score)

	return len(proven) > 0 && proven[len(proven)-1]
}

// construct makes the schedule the search starts from, with additions
// only: the greedy, the long start when the profile asks for it, or the
// growing start when it does and twenty candidates or more are to place.
// It returns the candidates the refinement is to go over, in the order of
// the construction, placed or not: all those it was to place, or the
// first half of them for the growing start, the others being held out.
func (s *searcher) construct() []int {
	order := s.toPlace()

	switch {
	case s.grow && len(order) >= growFrom:
		order = s.growStart(order)
	case s.long != nil:
		order = s.longStart(order)
	default:
		return s.placeAll(order)
	}

	s.openTables(order)

	return order
}

// greedy completes the schedule with additions only: the highest
// priorities first and, within a priority, the candidates with the fewest
// requests, the cheapest to complete, each at the first place found (which
// leaves the rest of the day in one piece). Ties are broken at random. It
// returns the candidates it was to place, in its order, placed or not.
func (s *searcher) greedy() []int { return s.placeAll(s.toPlace()) }

// placeAll places the candidates of order, each at the first place found,
// then opens the sittings nobody can open alone (see openTables), and
// returns order.
func (s *searcher) placeAll(order []int) []int {
	for _, c := range order {
		s.placeFirst(c)
	}

	s.openTables(order)

	return order
}

// The growing start (see Profile.GrowStart): the fewest candidates it is
// made for; the part of the budget of the search its stages take, one in
// growShare; and the moves of a stage for each candidate in play when the
// search has no budget to take a part of.
const (
	growFrom  = 20
	growShare = 4
	growMoves = 100
)

// growStart is the greedy of Profile.GrowStart: the first half of the
// candidates of order, the order of the greedy, each at the first place
// found; the others are held out, and no move places them until nextStage
// puts them in play. It returns the candidates it placed or tried to.
func (s *searcher) growStart(order []int) []int {
	first := (len(order) + 1) / 2

	for _, c := range order[:first] {
		s.placeFirst(c)
	}

	for _, c := range order[first:] {
		s.heldOut = append(s.heldOut, c)
		s.heldParts = append(s.heldParts, s.possible[c])
		s.possible[c] = 0
	}

	s.inPlay, s.toGrow = first, len(order)

	return order[:first]
}

// planStages sets how long the stages of the growing start last: together
// the first quarter of the budget of this search, shared equally between
// them — of its moves when it has a number of them, of its time when it
// has a time limit. With neither, a stage lasts growMoves moves for each
// candidate in play. It starts the first stage. This search is the one
// that starts from the empty schedule: the whole of Search, or its first
// phase when it has several (the coarse grid, the first turn of a
// replanning), which has a part of the budget only.
func (s *searcher) planStages(ctx context.Context, so SearchOptions) {
	if !s.growing() {
		return
	}

	stages := 0
	for held := len(s.heldOut); held > 0; stages++ {
		if held*10 < s.toGrow {
			held = 0
		} else {
			held -= (held + 1) / 2
		}
	}

	if deadline, ok := ctx.Deadline(); ok && so.Iterations == 0 {
		s.stageTime = max(time.Until(deadline)/time.Duration(growShare*stages), time.Nanosecond)
	} else if so.Iterations > 0 {
		s.stageMoves = max(so.Iterations/(growShare*stages), 1)
	}

	s.stage(0)
}

// stage starts a stage of the growing start after move it.
func (s *searcher) stage(it int) {
	moves := s.stageMoves
	if moves == 0 {
		moves = growMoves * s.inPlay
	}

	s.stageEnd = it + moves
	s.stageUntil = time.Now().Add(s.stageTime)
}

// stageOver tells whether the stage of the growing start is over at move
// it: by the moves or by the time (see planStages), or sooner when the
// search has made no progress for the time of its patience (stale), or
// when the schedule of those in play is at every bound of the problem,
// which leaves nothing to search for in it.
func (s *searcher) stageOver(it int, stale bool) bool {
	if !s.growing() {
		return false
	}

	if proven := s.proven(s.best.score); stale || len(proven) > 0 && proven[len(proven)-1] {
		return true
	}

	if s.stageTime > 0 {
		return time.Now().After(s.stageUntil)
	}

	return it > s.stageEnd
}

// growing tells whether candidates are still held out by the growing
// start: the schedule is then one of some of the candidates only, which is
// neither told nor proven.
func (s *searcher) growing() bool { return len(s.heldOut) > 0 }

// nextStage puts in play the next candidates of the growing start: half
// of those held out, or all of them once fewer than a tenth of the
// candidates are (and all of them when everybody is asked for, the search
// ending). Each is placed at the first place found, and another stage
// starts after move it (see planStages).
func (s *searcher) nextStage(it int, everybody bool) {
	next := (len(s.heldOut) + 1) / 2
	if everybody || len(s.heldOut)*10 < s.toGrow {
		next = len(s.heldOut)
	}

	for i, c := range s.heldOut[:next] {
		s.possible[c] = s.heldParts[i]
		s.placeFirst(c)
	}

	s.openTables(s.heldOut[:next])

	s.heldOut, s.heldParts = s.heldOut[next:], s.heldParts[next:]
	s.inPlay += next
	s.stage(it)
	s.house()

	// The search goes on from that schedule: the best one so far was of
	// fewer candidates, and the history of the acceptance of theirs.
	s.log = s.log[:0]
	s.best = s.snapshot()
	s.current = s.best.score

	for i := range s.history {
		s.history[i] = s.current
	}
}

// toPlace returns the candidates the construction is to place, in its
// order (see greedy), after sending those who have a choice of places to
// their seats (see gather).
func (s *searcher) toPlace() []int {
	if !s.gathered {
		s.gathered = true
		s.gather()
		s.freeze()
	}

	var order []int

	for _, c := range s.rnd.Perm(len(s.plans)) {
		if len(s.plans[c]) == 0 && s.possible[c] != 0 {
			order = append(order, c)
		}
	}

	slices.SortStableFunc(order, func(a, b int) int {
		return cmp.Or(
			needFirst(s.needed[a], s.needed[b]), // the day is built around them
			s.in.p.rank(a, b),
			bits.OnesCount64(s.fullMask[a])-bits.OnesCount64(s.fullMask[b]),
		)
	})

	return order
}

// placeFirst places candidate c at the first place found, unless it breaks
// a rule over several candidates.
func (s *searcher) placeFirst(c int) {
	if plan := s.firstPlacement(c); plan != nil {
		s.set(c, plan)

		if !s.fair() {
			s.set(c, nil) // the one placement that broke the rule
		}
	}
}

// long returns the instance of the problem of in where every meeting lasts
// the longest length (see Problem.long), on the grid of in, which holds it
// since it holds that length; nil when they all last the same, or should
// that problem be one that cannot be built. A meeting that has no start
// there, its people being never together that long, is only one the long
// problem plans for nobody.
func (in *instance) long() *instance {
	p, ok := in.p.long(in.o)
	if !ok {
		return nil
	}

	o := in.o
	o.Step = in.g.step

	long, err := newInstance(p, o)
	if err != nil {
		return nil
	}

	return long
}

// longStart is the greedy of Profile.LongStart: the candidates in the
// order of the greedy, each at the plan a greedy of the long problem gave
// them when it holds here (see placeLong), and at the first place found
// otherwise, at once, so that nobody loses their turn. The needed are
// placed first, and at the first place found only, as the greedy places
// them: the plan of the long problem of one could take the only place of
// another, whom the search must hold. It returns the candidates it was to
// place, in its order, placed or not.
//
// The candidates who have a choice of places keep the seats the gathering
// sent them to, as in the greedy: the long problem gathers nobody, and a
// plan it gives at another seat is not one they may have.
func (s *searcher) longStart(order []int) []int {
	long := s.longGreedy()

	for _, c := range order {
		if s.needed[c] || !s.placeLong(c, long) {
			s.placeFirst(c)
		}
	}

	return order
}

// longGreedy returns a searcher of the long problem after its greedy: the
// plans the candidates would have if every meeting lasted the longest
// length. Its ties are broken by draws of its own, which each worker seeds.
func (s *searcher) longGreedy() *searcher {
	t := newSearcher(s.long, s.rnd.Uint64())
	t.gathered = true // the seats are those of the real problem (see longStart)
	t.apply(prepare(s.long, nil))
	t.greedy()

	return t
}

// placeLong gives candidate c, who has no interview, the plan they have in
// long, the long problem after its greedy: the same starts, with the real
// lengths, when the plan fits here, as it is or tightened to the gaps of
// the candidates (see tighten), and the rules over several candidates hold.
// It tells whether it placed them.
func (s *searcher) placeLong(c int, long *searcher) bool {
	plan := make([]placed, 0, len(long.plans[c]))

	for _, pl := range long.plans[c] {
		here, reason := s.locate(long.interview(pl), true)
		if reason != "" {
			return false
		}

		plan = append(plan, here)
	}

	if len(plan) == 0 {
		return false
	}

	// Shorter, the interviews are further apart than the long ones were:
	// when the gaps of the candidates refuse it, each interview is brought
	// forward to the latest start the maximum gap allows.
	if !s.fit(c, plan) && (!s.tighten(plan) || !s.fit(c, plan)) {
		return false
	}

	s.set(c, plan)

	if !s.fair() {
		s.set(c, nil)

		return false
	}

	return true
}

// tighten brings each interview of plan (sorted by start, and changed in
// place) that starts later after the one before than the maximum gap of
// the candidates allows forward to the latest start it allows, on the same
// day, and tells whether it moved one to starts they may all have. A
// maximum gap in days, or none, tightens nothing.
func (s *searcher) tighten(plan []placed) bool {
	in := s.in

	g := in.o.MaxGap
	if g.Days > 0 || g.Duration == NoLimit {
		return false
	}

	gap, moved := int(g.Duration/in.g.step), false

	for i := 1; i < len(plan); i++ {
		latest := plan[i-1].start + in.options[plan[i-1].option].length + gap
		if plan[i].start <= latest {
			continue
		}

		if latest/in.g.perDay != plan[i].start/in.g.perDay {
			return false
		}

		if _, ok := slices.BinarySearch(in.options[plan[i].option].starts, latest); !ok {
			return false
		}

		plan[i].start, moved = latest, true
	}

	return moved
}

// refine goes over the schedule the greedy has just made, before the search
// starts from it: the first place found, good for a quick start, is seldom
// the best. Each candidate the greedy placed, in its order, is taken out and
// put back at their best place, the others staying where they are; then
// each candidate it left out is tried again at their best place, which
// tries every order of their interviews where the greedy took the first one
// that fit, and may now find room. A change is kept when the rules over
// several candidates hold and the score is no worse. Only the candidates of
// order move: a schedule given to resume from stays as it is. The pass
// stops when ctx is done, its time being part of the time of the search.
//
// It is not made where a recruiter receives several candidates at once:
// there, one candidate at a time, it led the search away from the best
// schedule of small problems that the search alone finds every time.
func (s *searcher) refine(ctx context.Context, order []int) {
	for h := range s.in.p.Recruiters {
		if s.in.p.sits(h) {
			return
		}
	}

	for _, c := range order {
		if ctx.Err() != nil {
			return
		}

		old := s.plans[c]
		if len(old) == 0 {
			continue
		}

		before := s.score()

		s.set(c, nil)

		plan := s.bestPlacement(c)
		if plan == nil { // no place within the limit of nodes, or none better than none: theirs stands
			s.set(c, old)

			continue
		}

		s.set(c, plan)

		if !s.fair() || compare(s.score(), before) > 0 {
			s.set(c, old)
		}
	}

	for _, c := range order {
		if ctx.Err() != nil {
			return
		}

		if len(s.plans[c]) > 0 {
			continue
		}

		before := s.score()

		plan := s.bestPlacement(c)
		if plan == nil {
			continue
		}

		s.set(c, plan)

		if !s.fair() || compare(s.score(), before) > 0 {
			s.set(c, nil)
		}
	}
}

// wholePlan tells whether plan, holding mask, is a plan candidate c may
// have: every meeting they need (the guests may be there or not), and no
// continuous guest brought back.
func (s *searcher) wholePlan(c int, mask uint64, plan []placed) bool {
	need := s.needMask[c]
	if mask&need != need {
		return false
	}

	return !s.invitesContinuous[c] || s.guestReturns(true, c, plan) == 0
}

// firstPlacement returns the first complete placement of candidate c found
// by the exploration of bestPlacement, or nil.
func (s *searcher) firstPlacement(c int) []placed {
	need := s.needMask[c]
	if need == 0 || s.possible[c]&need != need {
		return nil
	}

	var cur []placed

	nodes := 0

	// grow completes the plan after an interview from slot start to slot end.
	var grow func(mask, picked uint64, start, end int) bool

	grow = func(mask, picked uint64, start, end int) bool {
		if mask&need == need {
			return true
		}

		if !s.reachable(c, mask, start, end) {
			return false
		}

		windows := s.windows(make([]window, 0, 4), start, end)

		for _, o := range s.optionsOf[c] {
			if nodes >= maxNodes {
				return false
			}

			if s.optMask[o]&mask != 0 || s.before[o]&^mask != 0 || s.higher[o]&mask != 0 ||
				s.picked(o, picked, mask, cur) {
				continue
			}

			for _, w := range windows {
				t, ok := s.nextFree(o, w.from, w.to, cur)
				if !ok {
					continue
				}

				if nodes >= maxNodes {
					return false // give up
				}

				nodes++
				cur = append(cur, placed{o, t})

				if grow(mask|s.optMask[o], picked|s.picks[o], t, t+s.in.options[o].length) {
					return true
				}

				cur = cur[:len(cur)-1]
			}
		}

		return false
	}

	for _, o := range s.optionsOf[c] {
		if s.before[o] != 0 || s.pickFirst[o] != 0 {
			continue
		}

		for _, t := range s.in.options[o].starts {
			if nodes >= maxNodes {
				return nil
			}

			if !s.free(o, t) {
				continue
			}

			nodes++
			cur = append(cur[:0], placed{o, t})

			if grow(s.optMask[o], s.picks[o], t, t+s.in.options[o].length) {
				return slices.Clone(cur)
			}
		}
	}

	return nil
}

// window is a range of slots, from and to included.
type window struct{ from, to int }

// windows appends to dst the ranges of slots where the next interview of a
// candidate may start, after one from slot start to slot end (exclusive):
// one range per day, the earliest day first. The gaps of the options decide;
// on the same day, the next interview stays in the same session (never
// across a break).
func (s *searcher) windows(dst []window, start, end int) []window {
	g, o := &s.in.g, &s.in.o
	day := g.day(start)
	finish := g.end(start, end-start)
	lo, hi := day, s.days-1

	if o.MinGap.Days > 0 {
		lo = day + o.MinGap.Days
	}

	switch {
	case o.MaxGap.Days > 0:
		hi = min(hi, day+o.MaxGap.Days)
	case o.MaxGap.Duration != NoLimit:
		hi = min(hi, dayOf(finish+o.MaxGap.Duration))
	}

	for d := lo; d <= hi; d++ {
		from, to := d*s.perDay, (d+1)*s.perDay-1
		if d == day {
			from, to = end, min(to, s.sessionEnd[start]-1)
		}

		if o.MinGap.Days == 0 && o.MinGap.Duration > 0 {
			from = max(from, s.firstAt(d, finish+o.MinGap.Duration))
		}

		if o.MaxGap.Days == 0 && o.MaxGap.Duration != NoLimit {
			to = min(to, s.lastAt(d, finish+o.MaxGap.Duration))
		}

		if from <= to {
			dst = append(dst, window{from, to})
		}
	}

	return dst
}

// firstAt returns the first slot of day d that starts at time t or later,
// or the first slot of the next day when there is none.
func (s *searcher) firstAt(d int, t time.Duration) int {
	g := s.in.g

	offset := t - time.Duration(d)*DayLength - g.start
	if offset <= 0 {
		return d * s.perDay
	}

	return d*s.perDay + min(int((offset+g.step-1)/g.step), s.perDay)
}

// lastAt returns the last slot of day d that starts at time t or earlier,
// or the last slot of the day before when there is none.
func (s *searcher) lastAt(d int, t time.Duration) int {
	g := s.in.g

	offset := t - time.Duration(d)*DayLength - g.start
	if offset < 0 {
		return d*s.perDay - 1
	}

	return d*s.perDay + min(int(offset/g.step), s.perDay-1)
}

// prepared is a start schedule made ready for the searchers: its fixed
// interviews, and the plans kept of the other candidates.
type prepared struct {
	fixed    []Interview
	pinned   []bool
	plans    map[int][]placed
	rejected []Rejected
	dropped  []Dropped
	rooming  map[inRoom]int // the rooms of the plans kept, once housed
	rooms    []Interview    // those of the start schedule that have a room (see Interview.Room)
}

// empty tells whether the search keeps nothing of a start schedule: no
// fixed interview and no plan. The starts of a profile are for those.
func (p prepared) empty() bool { return len(p.fixed) == 0 && len(p.plans) == 0 }

// grows tells whether the search makes the start of Profile.GrowStart.
func (p prepared) grows(pr Profile) bool { return pr.GrowStart && p.empty() }

// prepare cleans a start schedule (see SearchOptions.Start).
func prepare(in *instance, start *Schedule) *prepared {
	p := in.p
	pr := &prepared{pinned: make([]bool, len(p.Candidates)), plans: map[int][]placed{}}

	if start == nil {
		return pr
	}

	// The interviews by candidate, in the order of the schedule.
	var order []int

	byCandidate, fixed := map[int][]Interview{}, map[int]bool{}

	for _, iv := range start.Interviews {
		c := iv.Candidate

		if iv.Room > 0 && iv.Room <= len(p.Rooms) {
			pr.rooms = append(pr.rooms, iv)
		}

		if unknown := c < 0 || c >= len(p.Candidates); unknown && iv.Fixed {
			pr.rejected = append(pr.rejected, Rejected{c, []Interview{iv}, "unknown candidate"})

			continue
		} else if unknown {
			pr.dropped = append(pr.dropped, Dropped{iv, "unknown candidate"})

			continue
		}

		if _, seen := byCandidate[c]; !seen {
			order = append(order, c)
		}

		iv.Recruiters = slices.Sorted(slices.Values(iv.Recruiters))
		iv.Requests = slices.Sorted(slices.Values(iv.Requests))
		byCandidate[c] = append(byCandidate[c], iv)
		fixed[c] = fixed[c] || iv.Fixed
	}

	// The fixed plans first, one by one: a plan that breaks a rule, with the
	// plans added before, is left out. The spread of the breaks
	// (Options.BreakSpread) is a rule of the whole schedule and not of a
	// plan: a part of the plans may break it where all of them keep it, so
	// it is checked on all of them, and plan by plan only when they break it
	// together. Checked plan by plan in any case, it once refused a schedule
	// the search had given, when the search resumed from it.
	others := map[int][]Interview{}

	before := slices.Clone(pr.rejected) // the plans refused for other reasons, before

	accept := func(o Options) {
		pr.fixed, pr.rejected = nil, slices.Clone(before)

		for _, c := range order {
			plan := byCandidate[c]
			if !fixed[c] {
				others[c] = plan

				continue
			}

			for i := range plan {
				plan[i].Fixed = true
			}

			if reason := fixedProblem(p, o, pr.fixed, c, plan); reason != "" {
				pr.rejected = append(pr.rejected, Rejected{c, plan, reason})

				continue
			}

			pr.fixed = append(pr.fixed, plan...)
			pr.pinned[c] = true
		}
	}

	loose := in.o
	loose.BreakSpread = nil
	accept(loose)

	if checkSpread(p, in.o, &Schedule{Interviews: pr.fixed}) != nil {
		clear(pr.pinned)
		accept(in.o)
	}

	s := newSearcher(in, 0)

	s.apply(pr)

	// The candidates with the highest priority, then with the most
	// interviews, keep their place first.
	candidates := make([]int, 0, len(others))
	for c := range others {
		candidates = append(candidates, c)
	}

	slices.SortFunc(candidates, func(a, b int) int {
		return cmp.Or(p.rank(a, b), len(others[b])-len(others[a]), a-b)
	})

	for _, c := range candidates {
		if plan, ok := s.keep(c, others[c], &pr.dropped); ok {
			s.set(c, plan)
			pr.plans[c] = plan
		}
	}

	pr.dropShortSittings(s, candidates)
	pr.dropUnhoused(s, candidates)

	// A last guard: the search must start from a valid schedule.
	s.best = s.snapshot()
	if err := checkRules(p, in.o, s.schedule()); err != nil {
		for c, plan := range pr.plans {
			for _, pl := range plan {
				pr.dropped = append(pr.dropped, Dropped{s.interview(pl), "dropped, the start schedule is invalid: " + err.Error()})
			}

			delete(pr.plans, c)
		}
	}

	return pr
}

// keep returns the plan of candidate c made of their start interviews, or
// false after listing them as dropped.
func (s *searcher) keep(c int, interviews []Interview, dropped *[]Dropped) ([]placed, bool) {
	name := s.in.p.Candidates[c].Name

	var (
		plan   []placed
		failed []Dropped
	)

	for _, iv := range interviews {
		if pl, reason := s.locate(iv, false); reason != "" {
			failed = append(failed, Dropped{iv, reason})
		} else {
			plan = append(plan, pl)
		}
	}

	dropAll := func(reason string) ([]placed, bool) {
		*dropped = append(*dropped, failed...)

		for _, pl := range plan {
			*dropped = append(*dropped, Dropped{s.interview(pl), reason})
		}

		return nil, false
	}

	if len(failed) > 0 {
		return dropAll(fmt.Sprintf("dropped with another interview of %s, all of them being in the period", name))
	}

	if len(plan) == 0 {
		return dropAll("")
	}

	slices.SortFunc(plan, func(a, b placed) int { return a.start - b.start })

	if reason := s.fits(c, plan); reason != "" {
		return dropAll(reason)
	}

	*dropped = append(*dropped, failed...)

	return plan, true
}

// interview returns the interview of a placement.
func (s *searcher) interview(pl placed) Interview {
	opt := &s.in.options[pl.option]

	return Interview{
		Candidate:  opt.candidate,
		Recruiters: slices.Clone(opt.recruiters),
		Requests:   slices.Clone(opt.requests),
		Start:      s.in.g.time(pl.start),
		End:        s.in.g.end(pl.start, opt.length),
	}
}

// apply sets the start of a searcher: the fixed interviews block their
// recruiters, their candidates are never planned, and the kept plans are in
// place.
func (s *searcher) apply(pr *prepared) {
	g := s.in.g
	s.fixed = pr.fixed
	s.keepRooms(pr)
	copy(s.pinned, pr.pinned)

	// A pinned candidate is never planned: what they count is the same in
	// every schedule, and indexFairShares counted them as starting from
	// nothing held, which they never leave here.
	for c, pinned := range s.pinned {
		if pinned {
			for i, v := range s.contrib[c] {
				s.total[i] -= v
			}

			clear(s.contrib[c])
		}
	}

	for _, iv := range pr.fixed {
		for g, candidates := range s.invited {
			if !slices.Contains(candidates, iv.Candidate) {
				continue
			}

			if s.fixedVisits == nil {
				s.fixedVisits = make([][]guestVisit, len(s.invited))
			}

			with := slices.Contains(iv.Recruiters, g)
			s.fixedVisits[g] = append(s.fixedVisits[g], guestVisit{iv.Start, with, !with})
		}
	}

	seen := map[fixedSitting]bool{}

	for _, iv := range pr.fixed {
		if s.org != nil {
			s.holdFixedShared(iv)
		}

		if s.rfLevel != nil {
			s.holdRecruiterShares(iv.Requests, true)
		}

		s.noteFixed(iv)

		// The meetings a recruiter holds count the fixed ones too, or a
		// recruiter at their most would be planned past it.
		if s.withMeetings != nil {
			for _, r := range iv.Requests {
				s.withMeetings[s.in.p.company(s.in.p.Requests[r].Recruiter)]++
			}
		}

		// The slots the interview overlaps, even when it is off the grid.
		d := dayOf(iv.Start)
		if d < 0 || d >= s.days {
			continue
		}

		start, end := timesOfDay(Interval{iv.Start, iv.End})
		from := d*s.perDay + min(max(0, int((start-g.start)/g.step)), s.perDay)
		to := d*s.perDay + min(max(0, int((end-g.start+g.step-1)/g.step)), s.perDay)

		if from >= to {
			continue
		}

		if s.cover != nil {
			s.keepCovers(iv, from, to)
		}

		if s.fixedBusy == nil {
			s.fixedBusy = make([]bitset, len(s.busy))
			for k := range s.fixedBusy {
				s.fixedBusy[k] = newBitset(g.slots)
			}
		}

		shared := false

		for _, h := range iv.Recruiters {
			// The other candidates of a sitting change nothing for the
			// recruiter, fixed like the rest (see mark).
			if s.sits(h) && !s.seatFixed(seen, h, from, to, iv) {
				shared = true

				continue
			}

			s.fixedBusy[h].set(from, to, true)
			s.busy[h].set(from, to, true)
			s.meets[h]++
			s.dayMeets[s.unit(h, from)]++
			s.own(h, from, to, s.in.trips.placeOfInterview(s.in.p, iv))
			s.refresh(s.unit(h, from))
		}

		// One interview takes one room however many recruiters sit in it,
		// which is why this is outside the loop, and so does a sitting,
		// however many candidates sit in it.
		if !shared {
			s.takeRoom(iv, from, to)
		}

		if s.fixFirst != nil {
			c := iv.Candidate
			if s.fixFirst[c] < 0 || from < s.fixFirst[c] {
				s.fixFirst[c] = from
			}

			s.fixLast[c] = max(s.fixLast[c], to)
		}
	}

	for c, pinned := range s.pinned {
		if pinned {
			s.possible[c], s.optionsOf[c] = 0, nil
		}
	}

	s.keepFixed(pr.fixed)
	s.fixLoads(pr.fixed)
	s.bound = s.bounds()

	for c, plan := range pr.plans {
		s.set(c, plan)
	}

	s.log = s.log[:0]
}

// locate finds the option and start slot of an interview of the problem,
// or tells why it no longer fits. With anyLength, the interview may last
// something else than the option does, which then takes its start alone
// (see longStart).
func (s *searcher) locate(iv Interview, anyLength bool) (placed, string) {
	in := s.in
	c := iv.Candidate
	name := in.p.Candidates[c].Name
	recruiters := slices.Sorted(slices.Values(iv.Recruiters))

	if len(recruiters) == 0 {
		return placed{}, "interview without recruiter"
	}

	for _, h := range recruiters {
		if h < 0 || h >= len(in.p.Recruiters) {
			return placed{}, "unknown recruiter"
		}

		if !slices.ContainsFunc(in.requestsOf[c], func(r int) bool { return slices.Contains(in.p.people(r), h) }) {
			return placed{}, fmt.Sprintf("%s no longer needs to meet %s", name, in.p.Recruiters[h].Name)
		}
	}

	// A meeting is found by its requests: identical ones have the same
	// recruiters.
	requests := slices.Sorted(slices.Values(iv.Requests))
	for _, r := range requests {
		if r < 0 || r >= len(in.p.Requests) || in.p.Requests[r].Candidate != c {
			return placed{}, "holds a request of somebody else"
		}
	}

	meeting := len(requests) > 0 && in.p.Requests[requests[0]].Meeting > 0
	if !meeting {
		heads := in.p.heads(requests) // who comes along with a request comes with it
		if err := in.p.panel(c, heads); err != nil {
			return placed{}, err.Error()
		}

		if in.p.joint(c, heads, in.o) != nil {
			return placed{}, s.names(recruiters) + " may no longer interview together"
		}
	}

	idx := slices.IndexFunc(s.optionsOf[c], func(o int) bool {
		if meeting {
			return slices.Equal(in.options[o].requests, requests)
		}

		return slices.Equal(in.options[o].recruiters, recruiters) && !in.isMeeting(o)
	})

	// Two alternatives may bring the same people, two juries of the same
	// members in two rooms: the requests held tell them apart.
	if k := slices.IndexFunc(s.optionsOf[c], func(o int) bool {
		return !meeting && slices.Equal(in.options[o].recruiters, recruiters) && !in.isMeeting(o) &&
			slices.Equal(in.options[o].requests, requests)
	}); k >= 0 {
		idx = k
	}
	if idx < 0 {
		why := ""
		if len(requests) > 0 && !slices.ContainsFunc(requests, func(r int) bool { return !in.outOfReach(r) }) {
			why = ", once the journey from where the day starts, or to where it ends, is counted"
		}

		return placed{}, fmt.Sprintf("%s and %s are never available together long enough any more%s",
			name, s.names(recruiters), why)
	}

	o := s.optionsOf[c][idx]
	opt := &in.options[o]

	if length := time.Duration(opt.length) * in.g.step; !anyLength && iv.End-iv.Start != length {
		return placed{}, fmt.Sprintf("lasts %s, the interview now lasts %s", Length(iv.End-iv.Start), Length(length))
	}

	t, ok := in.g.slot(iv.Start)
	if !ok || t%in.g.perDay+opt.length > in.g.perDay {
		return placed{}, fmt.Sprintf("no longer on the time grid (every %s within the day)", Length(in.g.step))
	}

	if _, ok := slices.BinarySearch(opt.starts, t); !ok {
		return placed{}, s.unavailable(c, opt, t)
	}

	return placed{o, t}, ""
}

// unavailable tells who is not available for the meeting opt of candidate
// c from slot t, or which journey from where a day starts, or to where it
// ends, does not fit.
func (s *searcher) unavailable(c int, opt *option, t int) string {
	in := s.in
	recruiters, length := opt.recruiters, opt.length
	when := Interval{in.g.time(t), in.g.end(t, length)}

	if !in.o.open(when.Day()) {
		return "the day is closed"
	}

	if when.Day() < in.o.NotBefore {
		return "before the first day of new interviews"
	}

	for u := t; u < t+length; u++ {
		if in.session[u] < 0 {
			return when.String() + " falls in a break"
		}
	}

	for u := t; u < t+length; u++ {
		if !in.availC[c][u] {
			return fmt.Sprintf("%s is no longer available %s", in.p.Candidates[c].Name, when)
		}
	}

	for _, h := range recruiters {
		for u := t; u < t+length; u++ {
			if !in.availR[h][u] {
				return fmt.Sprintf("%s is no longer available %s", in.p.Recruiters[h].Name, when)
			}
		}
	}

	for _, h := range recruiters {
		r := &in.p.Recruiters[h]
		if !r.Bases.Named() {
			continue
		}

		if err := in.trips.baseError(r, availability(r.Availability, in.o), Interview{Start: when.Start, End: when.End}, opt.place); err != nil {
			return err.Error()
		}
	}

	return "not possible " + when.String() + " any more"
}

// fits tells why candidate c, who has no interview, cannot take this plan
// (sorted by start) given the others: "" when they can.
func (s *searcher) fits(c int, plan []placed) string {
	return s.fitting1(c, plan, true)
}

// fit tells whether candidate c, who has no interview, can take this plan
// (sorted by start) given the others: fits, without saying why not, which
// costs nothing when it fails, as it most often does.
func (s *searcher) fit(c int, plan []placed) bool {
	return s.fitting1(c, plan, false) == ""
}

// notFit is what fitting1 says of a plan that does not fit, when asked
// for no reason.
const notFit = "does not fit"

// fitting1 is fits, saying why not when explain is set, and notFit
// otherwise. The interviews it checks are views of the options, in a buffer
// of the searcher: the checks only read them.
func (s *searcher) fitting1(c int, plan []placed, explain bool) string {
	why := func(reason func() string) string {
		if explain {
			return reason()
		}

		return notFit
	}

	var mask uint64

	end := 0
	interviews := s.fitting[:0]

	for i, pl := range plan {
		opt := &s.in.options[pl.option]

		switch {
		case s.optMask[pl.option]&mask != 0:
			return why(func() string { return s.in.p.Candidates[c].Name + " would have the same meeting twice" })
		case i > 0 && pl.start < end:
			return why(func() string { return "two interviews of " + s.in.p.Candidates[c].Name + " at once" })
		case s.withMeetings != nil && s.overMost(pl.option, plan[:i]): // before free, which says it otherwise
			return why(func() string { return "more meetings with " + s.names(opt.recruiters) + " than they hold" })
		case !s.free(pl.option, pl.start):
			return why(func() string { return s.takenBy(pl) })
		case (s.dayMostC != nil || s.dayMostR != nil) && !s.dayLeft(opt, pl.start, plan[:i]):
			return why(func() string { return s.dayFull(opt, pl.start, plan[:i]) })
		case !s.clearOfChain(pl.option, pl.start, plan[:i]):
			return why(func() string {
				return "too close to another interview of " + s.names(opt.recruiters) + " with " + s.in.p.Candidates[c].Name + ", for their gap"
			})
		}

		mask |= s.optMask[pl.option]
		end = pl.start + opt.length
		interviews = append(interviews, Interview{
			Candidate: opt.candidate, Recruiters: opt.recruiters, Requests: opt.requests,
			Start: s.in.g.time(pl.start), End: s.in.g.end(pl.start, opt.length),
		})
	}

	s.fitting = interviews

	if mask&s.needMask[c] != s.needMask[c] {
		return why(func() string {
			return "not all the meetings of " + s.in.p.Candidates[c].Name + " would be kept, and they all take place in the period"
		})
	}

	if err := checkPlan(s.in.p, s.in.o, interviews, s.breaks, explain); err != nil {
		return why(err.Error)
	}

	if s.invitesContinuous[c] && s.guestReturns(true, c, plan) > 0 {
		return why(func() string {
			return "a continuous guest of " + s.in.p.Candidates[c].Name + " would leave the visits of a day and come back"
		})
	}

	return ""
}

// takenBy tells who already holds the recruiters of pl.
func (s *searcher) takenBy(pl placed) string {
	opt := &s.in.options[pl.option]
	from, to := s.in.g.time(pl.start), s.in.g.end(pl.start, opt.length)

	for _, iv := range s.fixed {
		if iv.Start < to && from < iv.End && shareAny(iv.Recruiters, opt.recruiters) {
			return fmt.Sprintf("overlaps the fixed interview of %s %s", s.in.p.Candidates[iv.Candidate].Name, Interval{iv.Start, iv.End})
		}
	}

	for c, plan := range s.plans {
		for _, other := range plan {
			o := &s.in.options[other.option]
			if other.start < pl.start+opt.length && pl.start < other.start+o.length && shareAny(o.recruiters, opt.recruiters) {
				return fmt.Sprintf("overlaps the interview of %s %s, kept first", s.in.p.Candidates[c].Name,
					Interval{s.in.g.time(other.start), s.in.g.end(other.start, o.length)})
			}
		}
	}

	if s.dayMostR != nil && !s.dayLeft(opt, pl.start, nil) {
		return s.dayFull(opt, pl.start, nil)
	}

	return "too close to another interview of " + s.names(opt.recruiters) + ", for their gap or a journey"
}

// names joins the names of recruiters.
func (s *searcher) names(recruiters []int) string {
	names := make([]string, len(recruiters))
	for i, h := range recruiters {
		names[i] = s.in.p.Recruiters[h].Name
	}

	return strings.Join(names, " and ")
}

// retiming draws whether this move tries to re-time a day: by the yields
// when the search chooses, against the share asked for otherwise.
func (s *searcher) retiming() bool {
	if s.retime < 0 {
		return s.draw(moveRetime, moveRebuild) == moveRetime
	}

	return s.rnd.Float64() < s.retime
}

// move changes the schedule by one move: a retiming of a day, a wave around
// one meeting, or a ruin and recreate of a few candidates.
func (s *searcher) move() {
	s.charges = s.charges[:0]
	s.mended = false
	s.moved = noMove

	if s.drawnApart() {
		return
	}

	// Re-timing a whole day packs it tighter than any insertion can; when
	// it changes nothing, or when the draw goes to a rebuild, a wave or a
	// ruin and recreate takes over. The yields choose between them.
	if s.retiming() {
		s.tried[retimeMove]++

		if s.resequence() {
			s.made[retimeMove]++
			s.moved = retimeMove

			if !s.fair() {
				s.undo()
				s.moved = noMove
			}

			return
		}

		if s.retime < 0 { // drawn by the yields, so it answers for itself
			s.giveUp(moveRebuild)
		}
	}

	if s.waving() {
		s.tried[waveMove]++

		if s.wave() {
			s.made[waveMove]++
			s.moved = waveMove

			return
		}

		if s.prof.Wave < 0 { // drawn by the yields, so it answers for itself
			s.giveUp(moveRuin)
		}
	}

	// Nothing is drawn unless some candidate has enough interviews for a
	// cut, so that the moves of the other problems stay what they were.
	if registry[cutMove].suits(s) && s.draw(moveCut, moveRuin) == moveCut {
		s.tried[cutMove]++

		if s.cutEither() {
			s.made[cutMove]++
			s.moved = cutMove

			return
		}

		s.giveUp(moveRuin)
	}

	s.tried[ruinMove]++
	s.made[ruinMove]++
	s.moved = ruinMove

	// How many of the needed ones are in before the move: the guard below
	// compares, rather than demanding them all, so that a schedule holding
	// none of them can still be built up one move at a time.
	before := s.neededHeld()

	pool := s.ruin()

	var idle []int

	for c, plan := range s.plans {
		if len(plan) == 0 && s.possible[c] != 0 && !slices.Contains(pool, c) {
			idle = append(idle, c)
		}
	}

	s.rnd.Shuffle(len(idle), func(i, j int) { idle[i], idle[j] = idle[j], idle[i] })

	filling, opening := s.leastSeats > 1 && len(idle) > 0 && s.rnd.IntN(2) == 0, false
	if filling { // enough of them for a sitting nobody can open alone
		pool = append(pool, s.party(idle)...)

		if opening = s.rnd.IntN(2) == 0; opening {
			pool = s.borrow(pool, idle[0])
		}
	} else {
		pool = append(pool, idle[:min(len(idle), len(pool)+5)]...)
	}

	s.rnd.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })

	// Whatever the order, a candidate the schedule cannot do without goes
	// back first: the move is thrown away if one of them finds no place, so
	// they must not be left the leftovers.
	if s.needing {
		slices.SortStableFunc(pool, func(a, b int) int { return needFirst(s.needed[a], s.needed[b]) })
	}

	switch s.rnd.IntN(3) {
	case 1: // highest priority, most urgent, then fewest requests first
		slices.SortStableFunc(pool, func(a, b int) int {
			return cmp.Or(needFirst(s.needed[a], s.needed[b]), s.in.p.rank(a, b),
				bits.OnesCount64(s.fullMask[a])-bits.OnesCount64(s.fullMask[b]))
		})
	case 2: // highest priority, most urgent, then most requests first
		slices.SortStableFunc(pool, func(a, b int) int {
			return cmp.Or(needFirst(s.needed[a], s.needed[b]), s.in.p.rank(a, b),
				bits.OnesCount64(s.fullMask[b])-bits.OnesCount64(s.fullMask[a]))
		})
	}

	if filling {
		s.fill(pool)

		if opening {
			pool = s.openOne(pool)
		}
	}

	s.recreate(pool, true)

	s.filling = false

	// A move that drops what the day is built around is no move: it goes
	// back rather than being weighed against the objectives. It is a
	// comparison and not a requirement, because no single move can place
	// every needed candidate at once: demanding them all would undo every
	// move from a schedule that holds none, and the search could never
	// build them up — it would depend on the opening greedy having placed
	// them, with no way to recover if it had not.
	// The fairness rule holds by the same means: the empty schedule obeys
	// it, and a move that still breaks it once recreate has mended what it
	// could (see mend) is taken back, so every schedule the search ever
	// holds obeys it too.
	if s.needing && s.neededHeld() < before || !s.fair() {
		s.undo()
		s.moved = noMove
	}
}

// fair tells whether the recruiters' breaks sit within Options.BreakSpread,
// and whether every Recruiter.Continuous guest, once away, stays away for
// the day: the rules over several candidates, which a move is taken back
// for breaking.
// Recruiters with fewer than two interviews are left out: they have no
// waiting to speak of, and counting their nought would pull the fewest down
// and turn a rule about the spread into a cap on the most.
func (s *searcher) fair() bool {
	return s.short == 0 && s.fairButTables() // none short of its fewest seats
}

// fairButTables is fair, whatever the sittings short of their fewest seats.
func (s *searcher) fairButTables() bool {
	if s.brokenAt >= 0 && s.guestReturns(true, -1, nil) > 0 { // a continuous guest comes back
		return false
	}

	if s.spread < 0 {
		return true
	}

	lo, hi := -1, 0

	for h := range s.meets {
		if s.meets[h] < 2 {
			continue
		}

		n := 0
		for d := range s.days {
			n += s.gaps[h*s.days+d]
		}

		if lo < 0 || n < lo {
			lo = n
		}

		hi = max(hi, n)
	}

	return lo < 0 || hi-lo <= s.spread
}

// neededHeld counts the candidates the schedule cannot do without that are
// in it, each with all their mandatory meetings.
func (s *searcher) neededHeld() int {
	n := 0

	for c, needed := range s.needed {
		if !needed {
			continue
		}

		var mask uint64
		for _, pl := range s.plans[c] {
			mask |= s.optMask[pl.option]
		}

		if mask&s.needMask[c] == s.needMask[c] {
			n++
		}
	}

	return n
}

// needFirst orders a candidate the schedule cannot do without before one it
// can, for slices.SortStableFunc.
func needFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

// recreate inserts the candidates of pool, in this order. When complete
// candidates matter more than meetings (and at random when they matter
// less), it makes two passes: the candidates who failed the first one try
// again once the others are in place.
//
// With noise, a candidate now and then takes a random placement instead of
// the best one: the others then fit around it, which reaches schedules that
// inserting everybody at their best place never builds.
//
// Then it mends what it broke of the rules over several candidates.
func (s *searcher) recreate(pool []int, noise bool) {
	defer func() { s.noisy = false }()

	s.inserted = s.inserted[:0]

	if s.completeFirst || s.completeAt >= 0 && s.rnd.IntN(2) == 0 {
		for _, c := range pool {
			s.noisy = noise && s.noise()
			if plan := s.bestPlacement(c); plan != nil {
				s.set(c, plan)
				s.inserted = append(s.inserted, c)
			}
		}
	}

	for _, c := range pool {
		if len(s.plans[c]) > 0 {
			continue
		}

		s.noisy = noise && s.noise()
		if plan := s.bestPlacement(c); plan != nil {
			s.set(c, plan)
			s.inserted = append(s.inserted, c)
		}
	}

	s.mend()
}

// mend takes back the insertions of recreate, the last one first, until the
// rules over several candidates hold again (see fair): the spread of the
// breaks, and the continuous guests who stay away once away. It changes
// nothing when they hold, and when taking back every insertion is not
// enough, the move breaks them anyway and is taken back whole by its caller.
//
// Each candidate is placed on their own and fair weighs the whole schedule,
// so one of them may break the rule that every other placement kept.
// Taking the whole move back for that one, as the search did before,
// throws the others away with them; on a full day, where some idle
// candidate always fits in somewhere and breaks the spread, nearly every
// move went back and the search stood still where the construction had
// left it. A schedule mended this way holds fewer candidates than the
// rebuild meant to, so the search keeps it only when it is no worse than
// the current one (see accepts).
func (s *searcher) mend() {
	if s.fair() {
		return
	}

	// The sittings too few came to are not held: those who came are tried
	// elsewhere, and the insertions of the others stay.
	if s.dissolve() && s.fair() {
		s.mended = true

		return
	}

	for _, c := range slices.Backward(s.inserted) {
		s.set(c, nil)

		if s.fair() {
			s.mended = true

			return
		}
	}
}

// accepts tells whether the search keeps the move it has just made, whose
// schedule scores score, at the step whose late acceptance slot is slot:
// when it is no worse than the current schedule, or than the one of
// Profile.History moves ago (late acceptance). A mended move (see mend) is kept
// on the first ground only: the history lets the search through worse
// schedules on purpose, and the schedules a mend leaves, short of the
// candidates it took back, are worse ones it would take step after step and
// drift down with.
func (s *searcher) accepts(score []int, slot int) bool {
	switch c := compare(score, s.current); {
	case c <= 0:
		return true
	case s.mended:
		return false
	case s.deviates:
		return s.deviated(score)
	default:
		return compare(score, s.history[slot]) <= 0
	}
}

// ruin removes the interviews of some candidates and returns them: the ruin
// of ruin and recreate (Schrimpf et al., 2000), the candidates chosen at
// random or among related ones (Shaw, 1998).
//
// References:
//
//   - Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G. (2000).
//     Record breaking optimization results using the ruin and recreate
//     principle. Journal of Computational Physics, 159(2), 139–171.
//     https://doi.org/10.1006/jcph.1999.6413
//   - Shaw, P. (1998). Using constraint programming and local search methods
//     to solve vehicle routing problems. In M. Maher & J.-F. Puget (Eds.),
//     Principles and practice of constraint programming — CP98 (Lecture Notes
//     in Computer Science, Vol. 1520, pp. 417–431). Springer.
//     https://doi.org/10.1007/3-540-49481-2_30
func (s *searcher) ruin() []int {
	served := s.served[:0]

	for c, plan := range s.plans {
		if len(plan) > 0 {
			served = append(served, c)
		}
	}

	s.served = served

	if len(served) == 0 {
		return nil
	}

	if s.rnd.IntN(4) == 0 {
		if victims := s.eject(served); victims != nil {
			return victims
		}
	}

	k := 1 + s.rnd.IntN(s.ruinBound(len(served)))

	var victims []int

	// A recruiter kept waiting in the middle of their day is what the
	// breaks objectives are about, and the whole day is what has to come
	// apart to mend it: closing a gap means pulling what comes after it
	// earlier, which moves those interviews for their candidates too, and
	// then for the other recruiters of those candidates. The cases below
	// pick a recruiter and a window at random and so land on such a day
	// only by chance. The gaps are already counted for the objective, so
	// aiming costs one pass.
	if s.gapAt >= 0 || s.spread >= 0 || s.visitsAt >= 0 {
		if s.rnd.IntN(3) == 0 {
			victims = s.gappyDay(served)
		}
	}

	if len(victims) > 0 {
		return s.strike(victims)
	}

	moves := 3
	if s.completeAt >= 0 {
		moves = 5
	}

	switch move := s.rnd.IntN(moves); move {
	case 0: // at random
		s.rnd.Shuffle(len(served), func(i, j int) { served[i], served[j] = served[j], served[i] })
		victims = served[:k]
	case 3: // fewer at random (once, the partly served candidates came along)
		s.rnd.Shuffle(len(served), func(i, j int) { served[i], served[j] = served[j], served[i] })
		victims = served[:k/2]
	case 1, 4: // candidates sharing a recruiter with a random one, or with one who could do better
		seed := served[s.rnd.IntN(len(served))]

		if move == 4 {
			var improvable []int

			for _, c := range served {
				if len(s.plans[c]) > s.minInterviews(c, s.planMask(c)) {
					improvable = append(improvable, c)
				}
			}

			if len(improvable) > 0 {
				seed = improvable[s.rnd.IntN(len(improvable))]
			}
		}

		victims = []int{seed}
		recruiters := s.recruitersOf(seed)

		s.rnd.Shuffle(len(served), func(i, j int) { served[i], served[j] = served[j], served[i] })

		for _, c := range served {
			if len(victims) >= k {
				break
			}

			if c != seed && shareAny(recruiters, s.recruitersOf(c)) {
				victims = append(victims, c)
			}
		}
	default: // everybody a recruiter meets during a time window of a day
		pl := s.plans[served[s.rnd.IntN(len(served))]][0]
		h := s.in.options[pl.option].recruiters[0]
		u := s.unit(h, pl.start)
		width := 1 + s.rnd.IntN(max(1, s.perDay/2))
		from := s.first[u] + s.rnd.IntN(max(1, s.span[u]))

		for _, c := range served {
			for _, pl := range s.plans[c] {
				opt := &s.in.options[pl.option]
				if slices.Contains(opt.recruiters, h) && pl.start < from+width && from < pl.start+opt.length {
					victims = append(victims, c)

					break
				}
			}
		}
	}

	return s.strike(victims)
}

// ruinBound returns the most candidates a ruin drawn at random takes out of
// served ones: a third of them, up to the profile's Ruin, and up to 3 even
// when few are served, unless the profile says fewer.
func (s *searcher) ruinBound(served int) int {
	return min(served, max(min(3, s.prof.Ruin), min(s.prof.Ruin, served/3)))
}

// strike removes the plans of the victims of a ruin and returns them, for
// recreate to put back.
func (s *searcher) strike(victims []int) []int {
	victims = slices.Clone(victims)
	for _, c := range victims {
		s.set(c, nil)
	}

	return victims
}

// gappyDay picks a recruiter and a day where that recruiter is left waiting
// between two interviews, and returns every candidate they meet that day:
// the day comes apart whole, so that recreate may rebuild it without the
// gap rather than shuffle one interview inside it.
//
// The pick is uniform over the days that have a gap, in one pass and
// without allocating: taking the first would always ruin the same day, and
// the search would stop seeing the others.
func (s *searcher) gappyDay(served []int) []int {
	chosen, seen := -1, 0

	for u, gaps := range s.gaps {
		if gaps == 0 {
			continue
		}

		seen++
		if s.rnd.IntN(seen) == 0 {
			chosen = u
		}
	}

	if chosen < 0 {
		return nil
	}

	h, day := chosen/s.days, chosen%s.days
	from, to := day*s.perDay, (day+1)*s.perDay

	var victims []int

	for _, c := range served {
		for _, pl := range s.plans[c] {
			if pl.start < from || pl.start >= to {
				continue
			}

			if slices.Contains(s.in.options[pl.option].recruiters, h) {
				victims = append(victims, c)

				break
			}
		}
	}

	return victims
}

// maxFewest bounds the requests of a candidate for which fewestInterviews
// tabulates every subset.
const maxFewest = 12

// fewestInterviews tabulates, for each candidate and each set of their
// requests, the fewest interviews that can hold them (times aside).
func (s *searcher) fewestInterviews() [][]int8 {
	out := make([][]int8, len(s.fullMask))

	for c, full := range s.fullMask {
		k := bits.OnesCount64(full)
		if k == 0 || k > maxFewest {
			continue
		}

		best := make([]int8, 1<<k)
		for m := 1; m < len(best); m++ {
			best[m] = math.MaxInt8
			low := m & -m

			for _, o := range s.optionsOf[c] {
				// The options of c only hold its k <= maxFewest requests.
				om := int(s.optMask[o]) //nolint:gosec // at most maxFewest bits
				if om&low != 0 && om&^m == 0 && best[m^om] < math.MaxInt8 {
					best[m] = min(best[m], best[m^om]+1)
				}
			}
		}

		out[c] = best
	}

	return out
}

// minInterviews returns the fewest interviews holding the requests in mask
// (zero when unknown).
func (s *searcher) minInterviews(c int, mask uint64) int {
	if s.fewest[c] == nil {
		return 0
	}

	return int(s.fewest[c][mask])
}

// eject forces a candidate without interviews into the schedule, where they
// last were when they have been somewhere, else at the best place as if the
// recruiters were free, and removes the candidates in the way. It returns
// them, to be inserted back elsewhere, as customers wait in a pool to be
// inserted again:
//
//   - Lim, A., & Zhang, X. (2007). A two-stage heuristic with ejection pools
//     and generalized ejection chains for the vehicle routing problem with
//     time windows. INFORMS Journal on Computing, 19(3), 443–457.
//     https://doi.org/10.1287/ijoc.1060.0186
func (s *searcher) eject(served []int) []int {
	var idle []int

	for c, plan := range s.plans {
		if len(plan) == 0 && s.needMask[c] != 0 && s.possible[c]&s.needMask[c] == s.needMask[c] {
			idle = append(idle, c)
		}
	}

	if len(idle) == 0 {
		return nil
	}

	x := idle[s.rnd.IntN(len(idle))]

	plan := s.heldPlace(x)
	if plan != nil {
		s.heldBack++
	} else {
		s.ignoreBusy, s.noisy = true, s.rnd.IntN(2) == 0 // half the time, anywhere
		plan = s.bestPlacement(x)
		s.ignoreBusy, s.noisy = false, false
	}

	if plan == nil {
		return nil
	}

	var victims []int

	for _, c := range served {
		if s.conflict(plan, s.plans[c]) {
			victims = append(victims, c)
		}
	}

	victims, ok := s.makeRoom(plan, served, victims)
	if !ok {
		return nil
	}

	victims = s.makeDayRoom(plan, served, victims)

	for _, c := range victims {
		s.set(c, nil)
	}

	if s.dayMostR != nil && !s.fit(x, plan) { // no room that day after all
		s.undo()

		return nil
	}

	s.set(x, plan)

	return victims
}

// makeRoom adds to victims, the candidates of served who are in the way of
// plan, some of the others who meet a recruiter whom plan would bring past
// their most meetings (Recruiter.MaxMeetings), at random, until it no
// longer would. It tells whether that was enough.
func (s *searcher) makeRoom(plan []placed, served, victims []int) ([]int, bool) {
	if s.withMeetings == nil {
		return victims, true
	}

	p := s.in.p
	over := map[int]int{} // [recruiter]: the meetings to free

	count := func(plan []placed, k int) {
		for _, pl := range plan {
			for _, r := range s.in.options[pl.option].requests {
				if h := p.company(p.Requests[r].Recruiter); p.Recruiters[h].MaxMeetings > 0 {
					over[h] += k
				}
			}
		}
	}

	count(plan, 1)

	for h := range over {
		over[h] += s.withMeetings[h] - p.Recruiters[h].MaxMeetings
	}

	for _, c := range victims {
		count(s.plans[c], -1)
	}

	if !slices.ContainsFunc(slices.Collect(maps.Values(over)), func(n int) bool { return n > 0 }) {
		return victims, true // room enough already: nothing drawn
	}

	frees := func(c int) bool {
		return slices.ContainsFunc(s.plans[c], func(pl placed) bool {
			return slices.ContainsFunc(s.in.options[pl.option].requests, func(r int) bool { return over[p.company(p.Requests[r].Recruiter)] > 0 })
		})
	}

	for _, i := range s.rnd.Perm(len(served)) {
		if c := served[i]; !slices.Contains(victims, c) && frees(c) {
			victims = append(victims, c)
			count(s.plans[c], -1)
		}
	}

	for _, n := range over {
		if n > 0 {
			return victims, false
		}
	}

	return victims, true
}

// heldPlace returns a copy of the interviews candidate c held when their plan
// was last emptied, or nil when they never held any or when those no longer
// fit among the others (see amongOthers), or hold a meeting of an
// organisation another delegate holds since (see sharedFree): eject removes
// the candidates in the way of the recruiters, and a delegate is in nobody's
// way, so the meeting would be held twice. Everything else about them, their
// recruiters' hours and the fixed interviews included, is as it was then. A
// copy, since the plan joins the log and lastHeld[c] is written over.
func (s *searcher) heldPlace(c int) []placed {
	held := s.lastHeld[c]
	if len(held) == 0 {
		return nil
	}

	for _, pl := range held {
		if !s.amongOthers(pl.option, pl.start) || s.org != nil && !s.sharedFree(pl.option) {
			return nil
		}
	}

	return slices.Clone(held)
}

// conflict tells whether plans a and b need the same recruiter at the same time, or closer than the recruiter's
// gap and the journey between the places of their interviews.
func (s *searcher) conflict(a, b []placed) bool {
	for _, pa := range a {
		oa := &s.in.options[pa.option]

		for _, pb := range b {
			ob := &s.in.options[pb.option]
			if !shareAny(oa.recruiters, ob.recruiters) || s.sameSitting(pa, oa, pb, ob) {
				continue
			}

			if pa.start < pb.start+ob.length && pb.start < pa.start+oa.length {
				return true
			}

			if need := s.sharedGap(oa.recruiters, ob.recruiters) + s.journey(oa.place, ob.place); need > 0 {
				startA, endA := s.in.minute[pa.start], s.endMinutes(pa.start, oa.length)
				startB, endB := s.in.minute[pb.start], s.endMinutes(pb.start, ob.length)

				if startA < endB+need && startB < endA+need {
					return true
				}
			}
		}
	}

	return false
}

// breakSymmetries orders the identical meetings of each candidate, with the
// same recruiters, for as long, at the same times, at the same rank: their
// order changes nothing, so each is held after the previous one, which
// spares exploring every order. The same parts before them is not the same
// rank: a meeting of rank 2 with nothing of rank 1 has nothing before it,
// as a meeting of any time has, and must come before those of rank 3, which
// the other need not: held after it, it could come too late. It needs the
// options of each candidate in their order.
func (s *searcher) breakSymmetries() {
	ranks := slices.Clone(s.before)
	rank := func(o int) int { return s.in.p.Requests[s.in.options[o].requests[0]].Rank }

	for _, opts := range s.optionsOf {
		for i, o := range opts {
			a := &s.in.options[o]
			if !s.in.isMeeting(o) {
				continue
			}

			for _, q := range slices.Backward(opts[:i]) {
				b := &s.in.options[q]
				if s.in.isMeeting(q) && ranks[q] == ranks[o] && rank(q) == rank(o) && a.length == b.length &&
					slices.Equal(a.recruiters, b.recruiters) && slices.Equal(a.starts, b.starts) {
					s.before[o] |= s.optMask[q] // the latest twin, which needs the earlier ones

					break
				}
			}
		}
	}
}

// clearOfChain tells whether option o, from slot t, keeps the gaps of the
// recruiters it shares with plan, the interviews of the same candidate placed
// so far, and the journeys when they are at two places (Request.Place):
// busy only holds those of the other candidates.
func (s *searcher) clearOfChain(o, t int, plan []placed) bool {
	opt := &s.in.options[o]
	if (s.dayMostC != nil || s.dayMostR != nil) && !s.dayLeft(opt, t, plan) {
		return false
	}

	if !s.repeats[opt.candidate] {
		return true
	}

	start, end := s.in.minute[t], s.endMinutes(t, opt.length)

	for _, pl := range plan {
		other := &s.in.options[pl.option]
		if !shareAny(opt.recruiters, other.recruiters) {
			continue
		}

		if gap := s.sharedGap(opt.recruiters, other.recruiters) + s.journey(opt.place, other.place); gap > 0 {
			from, to := s.in.minute[pl.start], s.endMinutes(pl.start, other.length)
			if start < to+gap && from < end+gap {
				return false
			}
		}
	}

	return true
}

// nextFree returns the earliest start of option o in [from, latest] where
// its recruiters are free and keep their gaps with plan, the interviews of
// the same candidate placed so far.
func (s *searcher) nextFree(o, from, latest int, plan []placed) (int, bool) {
	for {
		t, ok := s.earliestFree(o, from, latest)
		if !ok || s.clearOfChain(o, t, plan) {
			return t, ok
		}

		from = t + 1
	}
}

// sharedGap returns the longest gap, in minutes, of the recruiters in both
// lists.
func (s *searcher) sharedGap(a, b []int) int {
	gap := 0

	for _, h := range a {
		if slices.Contains(b, h) {
			gap = max(gap, int(s.in.p.Recruiters[h].MinGap/time.Minute))
		}
	}

	return gap
}

// planMask returns the requests held by candidate c's plan.
func (s *searcher) planMask(c int) uint64 {
	var mask uint64
	for _, pl := range s.plans[c] {
		mask |= s.optMask[pl.option]
	}

	return mask
}

func (s *searcher) recruitersOf(c int) []int {
	var out []int
	for _, pl := range s.plans[c] {
		out = append(out, s.in.options[pl.option].recruiters...)
	}

	return out
}

// shareAny tells whether a and b have an element in common.
func shareAny(a, b []int) bool {
	for _, x := range a {
		if slices.Contains(b, x) {
			return true
		}
	}

	return false
}

// node is a partial placement of a candidate: some interviews, in the order
// of time.
type node struct {
	mask       uint64 // parts held
	picked     uint64 // recruiters shared by choices held (see searcher.picks)
	pref       int    // what the choices held take off the worst scores (see searcher.prefGain)
	shortDelta int    // what the requests held take off the shortfall (see MinShortfall)
	blocks     int
	requests   int // requests held: what MaxMeetings counts, a team counting one
	members    int // members of the teams held: what MaxTeamMembers counts
	faces      int // candidates met for the first time in the sittings: what MaxEncounters counts
	guestTime  int // minutes the guests spend in the interviews: what MaxGuestTime counts
	start      int // start of the last interview
	end        int // end of the last interview (exclusive)
	wait       int // slots between the interviews of a same day
	breaks     int // runs of free time between them, each counting one
	endSum     int // sum of the end times, in minutes
	wishes     int // people who prefer other hours than those of their interview
	busier     int // interviews more on the busiest days of the recruiters (see MinBusiestDays)
	bare       int // places that nobody could take, more than before (see uncoverIncrease)
	spanDelta  int // increase of the recruiters' presence
	gapDelta   int // increase of the runs of free time in their days
	crumbDelta int // increase of the free time too short to be of use
	heldDelta  int // slots the recruiters spend in the interviews placed
	rangeDelta int // increase of the spread of the free time inside the days
	topDelta   int // increase of the longest free time inside a day
	endDelta   int // increase of the ends of the days, in minutes
	wholeDelta int // increase of the span of the whole period, in minutes
	usedDelta  int // recruiters' days that had no interview
	placeDelta int // places new to a recruiter's day
	halfDelta  int // recruiters' half-days that had no interview
	lastEnds   int // ends of the candidate's days so far, as times of day in minutes
	stays      int // the candidate's stays so far, from arrival to the last end, in minutes
	kept       int // interviews of Options.Previous held as they were: what MinChanges takes off
	// agendaDelta is the recruiters whose agenda the interviews placed
	// change, less those they put back as it was (see agendaIncrease).
	agendaDelta int
	// loadTop is the highest load, in minutes, that the interviews placed
	// bring a recruiter to, each counted on what the recruiter has now (see
	// loadAfter): what steers MinRecruiterLoad, whose score has the loads
	// themselves, with heldDelta after it when two placements bring
	// somebody as high (see vector).
	loadTop int
}

// indexJuries sets the tables of MinRecruiterPlaces and MinPanelSpread,
// when they are objectives.
func (s *searcher) indexJuries() {
	if s.placesAt >= 0 {
		s.places = make([][]int32, len(s.first))
	}

	if s.panelSpreadAt >= 0 {
		var n int
		s.jury, n = s.in.p.juries()
		s.juryAt = make([]int, n)
	}
}

// recruiterDeltas adds to node n what placing option opt at slot t changes
// for recruiter h, whose day starts offset slots before t.
func (s *searcher) recruiterDeltas(n *node, opt *option, h, t, offset int) {
	u := s.unit(h, t)
	n.spanDelta += s.spanIncrease(u, t, t+opt.length)
	n.gapDelta += s.gapIncrease(h, u, t, t+opt.length)
	n.crumbDelta += s.crumbIncrease(h, u, t, t+opt.length)
	n.heldDelta += opt.length

	if s.busiestAt >= 0 && s.dayMeets[u] == s.busiest(h) {
		n.busier++
	}

	if s.loadFrom < s.loadTo {
		n.loadTop = max(n.loadTop, s.loadAfter(h, opt.length))
	}

	if s.first[u] < 0 {
		n.usedDelta++
	}

	if len(s.places) > 0 && !slices.Contains(s.places[u], int32(opt.place)) { //nolint:gosec // fewer places than an int32 holds
		n.placeDelta++
	}

	if offset < s.halves[0] && !s.half[u][0] {
		n.halfDelta++
	}

	if offset+opt.length > s.halves[1] && !s.half[u][1] {
		n.halfDelta++
	}
}

// unit returns the unit of recruiter h on the day of slot t.
func (s *searcher) unit(h, t int) int {
	return h*s.days + s.in.day[t]
}

// endMinutes returns the end of length slots from slot t, in minutes.
func (s *searcher) endMinutes(t, length int) int {
	return s.in.minute[t] + length*s.in.stepMinutes
}

// clockEnd returns the end of length slots from slot t, as a time of day in
// minutes.
func (s *searcher) clockEnd(t, length int) int {
	return s.endMinutes(t, length) - s.in.day[t]*int(DayLength/time.Minute)
}

// then returns n followed by option o at slot t.
func (s *searcher) then(n node, o, t int) node {
	s.follow(&n, o, t)

	return n
}

// follow is then, in place (see add).
func (s *searcher) follow(n *node, o, t int) {
	opt := &s.in.options[o]
	end := t + opt.length

	if n.blocks > 0 && s.in.day[t] == s.in.day[n.start] {
		n.wait += t - n.end

		if t > n.end {
			n.breaks++ // one break, whatever its length
		}
	}

	// The candidate leaves when the last interview of their day ends: this
	// one, which takes the place of the one before when both are of the
	// same day. The interviews of a node come in the order of time, as the
	// wait above takes for granted. Counted when asked for only: every
	// placement the search weighs comes through here.
	if s.candEndAt >= 0 {
		if n.blocks > 0 && s.in.day[t] == s.in.day[n.start] {
			n.lastEnds -= s.clockEnd(n.start, n.end-n.start)
		}

		n.lastEnds += s.clockEnd(t, opt.length)
	}

	// The stay runs from the arrival before the first interview of the day
	// to the end of this one, which takes the place of the end before.
	if s.stayAt >= 0 {
		if n.blocks > 0 && s.in.day[t] == s.in.day[n.start] {
			n.stays -= s.clockEnd(n.start, n.end-n.start)
		} else {
			n.stays -= s.in.minute[s.in.arrival(opt.candidate, t)] - s.in.day[t]*int(DayLength/time.Minute)
		}

		n.stays += s.clockEnd(t, opt.length)
	}

	if len(s.kept) > 0 && slices.Contains(s.kept[o], t) {
		n.kept++
	}

	n.mask |= s.optMask[o]
	n.picked |= s.picks[o]

	if s.shortAt >= 0 {
		for _, r := range opt.requests {
			if h := s.in.p.company(s.in.p.Requests[r].Recruiter); s.withMeetings[h] < s.in.p.Recruiters[h].MinMeetings {
				n.shortDelta-- // nearer the minimum, as far as one placement goes
			}
		}
	}

	if s.prefGain != nil {
		n.pref += s.prefGain[o]
	}

	n.blocks++
	n.requests += opt.meetings()
	n.members += opt.members
	n.start, n.end = t, end

	if s.encountersAt >= 0 {
		n.faces += s.newFaces(o, t)
	}

	if opt.guests > 0 {
		n.guestTime += opt.guests * opt.length * s.in.stepMinutes
	}
	n.endSum += s.endMinutes(t, opt.length)
	if s.wishAt >= 0 {
		n.wishes += s.against(opt, t)
	}
}

// bestPlacement returns the best way to insert candidate c, who has no
// interview, given the other candidates; nil when inserting nothing is best.
//
// The first interview may start at any free slot; each next one starts at
// the earliest free slot after the previous one on each day the gaps allow,
// which minimises the wait and the end of the day for this order of
// interviews. Every order and grouping of the requests is tried, within
// maxNodes placements.
func (s *searcher) bestPlacement(c int) []placed {
	return s.bestPlacementFrom(c, nil)
}

// bestPlacementBetween is bestPlacement for the plans that begin with the
// interviews of from and end with those of to, both in the order of time and
// kept where they are (see hole): the exploration places the others after
// the first ones and before the last ones, ending before the first of
// those, and joins each placement that holds what the candidate needs to
// them. Nil when none joins them.
func (s *searcher) bestPlacementBetween(c int, from, to []placed) []placed {
	if len(to) == 0 {
		return s.bestPlacementFrom(c, from)
	}

	s.anchor, s.anchorMask, s.anchorPicks = to, 0, 0
	for _, pl := range to {
		s.anchorMask |= s.optMask[pl.option]
		s.anchorPicks |= s.picks[pl.option]
	}

	defer func() { s.anchor, s.anchorMask, s.anchorPicks = nil, 0, 0 }()

	return s.bestPlacementFrom(c, from)
}

// bestPlacementFrom is bestPlacement for the plans that begin with the
// interviews of from, in the order of time: the exploration starts after
// them rather than from nothing (see cutEnd).
func (s *searcher) bestPlacementFrom(c int, from []placed) []placed {
	// A candidate who needs nothing (their requests are all optional) is
	// inserted like any other, for the meetings it holds: every placement
	// of theirs is a plan, and it is kept when it beats inserting nothing.
	need := s.needMask[c]
	if s.possible[c] == 0 || s.possible[c]&need != need {
		return nil
	}

	best := make([]int, len(s.crit)) // what inserting nothing scores
	s.nothingHeld(best, c)

	vec := make([]int, len(s.crit))
	cur := make([]placed, 0, 8)
	nodes, ties := 0, 0
	bestShare := s.shareAt(c, 0) // where the one of MaxFairShare is in best

	var bestPlan, randomPlan []placed

	complete := 0

	consider := func(n *node) {
		if !s.wholePlan(c, n.mask, cur) {
			return
		}

		if s.noisy {
			complete++
			if s.rnd.IntN(complete) == 0 {
				randomPlan = slices.Clone(cur)
			}
		}

		s.vector(vec, c, n)
		s.recruiterSharesOf(vec, cur)
		s.freeToMove(vec)

		share := s.shareAt(c, n.requests)

		switch cmp := s.compareOne(vec, best, share, bestShare); {
		case cmp < 0:
			copy(best, vec)

			bestPlan, ties, bestShare = slices.Clone(cur), 1, share
		case cmp == 0 && bestPlan != nil: // break ties at random, for diversity
			ties++
			if s.rnd.IntN(ties) == 0 {
				bestPlan = slices.Clone(cur)
			}
		}
	}

	// With an end kept (see bestPlacementBetween), the exploration holds only
	// what the end does not, and every interview ends before the first one
	// kept (see lastStart).
	held, full := s.anchorMask, s.fullMask[c]&^s.anchorMask

	// land considers the plan of n, joined to the end kept when there is
	// one (see joins).
	land := func(n *node) {
		if s.anchor == nil {
			consider(n)

			return
		}

		if !s.joins(c, *n, cur) {
			return
		}

		k := len(cur)
		joined, all := s.withAnchor(*n, cur)
		cur = all

		consider(&joined)

		cur = cur[:k]
	}

	// The nodes from the first interview to the last one placed, one per
	// interview: each is written over by the next placement tried there. No
	// plan holds more interviews than the candidate has requests.
	path := s.path
	if most := bits.OnesCount64(s.fullMask[c]) + len(from) + 2; len(path) < most {
		path = make([]node, most)
		s.path = path
	}

	var grow func(at int)

	grow = func(at int) {
		n := &path[at]
		land(n)

		// A complete plan keeps growing while an optional request is left to
		// hold: that is how a guest gets invited along.
		if n.mask == full || !s.reachable(c, n.mask, n.start, n.end) {
			return
		}

		windows := s.windows(make([]window, 0, 4), n.start, n.end)

		for _, o := range s.optionsOf[c] {
			// Each interview comes after those already placed: one of a
			// lower rank than what is held would come too late.
			if s.optMask[o]&(n.mask|held) != 0 || s.before[o]&^n.mask != 0 || s.higher[o]&n.mask != 0 ||
				s.picked(o, n.picked|s.anchorPicks, n.mask|held, cur) {
				continue
			}

			for _, w := range windows {
				if nodes >= maxNodes {
					return
				}

				t, ok := s.nextFree(o, w.from, s.lastStart(o, w.to), cur)
				if !ok {
					continue
				}

				nodes++
				cur = append(cur, placed{o, t})
				path[at+1] = *n
				s.add(&path[at+1], o, t)
				grow(at + 1)
				cur = cur[:len(cur)-1]
			}
		}
	}

	if len(from) > 0 {
		path[0] = node{}

		for _, pl := range from {
			cur = append(cur, pl)
			s.add(&path[0], pl.option, pl.start)
		}

		grow(0)

		return pick(randomPlan, bestPlan)
	}

	if s.anchor != nil {
		land(&node{}) // the end alone, when what was cut was only optional
	}

	for _, o := range s.optionsOf[c] {
		if !s.opens(o) {
			continue
		}

		last := s.lastStart(o, len(s.in.day)-1)

		for t, ok := s.earliestFree(o, 0, last); ok; t, ok = s.earliestFree(o, t+1, last) {
			nodes++
			cur = append(cur[:0], placed{o, t})
			path[0] = node{}
			s.add(&path[0], o, t)
			grow(0)

			if nodes >= maxNodes {
				return pick(randomPlan, bestPlan)
			}
		}
	}

	return pick(randomPlan, bestPlan)
}

// extend returns n followed by option o at slot t, with what it adds to the
// objectives.
func (s *searcher) extend(n node, o, t int) node {
	s.add(&n, o, t)

	return n
}

// add is extend, in place: the exploration weighs placements by the
// thousand, and a node is large to copy.
func (s *searcher) add(n *node, o, t int) {
	opt := &s.in.options[o]
	offset := t - s.in.day[t]*s.perDay

	n.endDelta += s.endIncrease(n, t, opt.length)
	n.wholeDelta += s.wholeIncrease(t, opt.length)

	// Joining a sitting adds an interview to the recruiter's agenda all the
	// same: each candidate of a sitting has one.
	if s.prevBy != nil {
		k := slices.Contains(s.kept[o], t)
		for _, h := range opt.recruiters {
			n.agendaDelta += s.agendaIncrease(s.in.p.company(h), k) // the desks of a recruiter are one agenda
		}
	}

	// Joining a sitting costs its recruiter nothing: their time, their days
	// and their places are those of the sitting, which is there already.
	// Counted like an interview of its own, it would look like free time
	// taken back, and the more so the fuller the sitting.
	if joined, _ := s.seatAt(opt, t); joined {
		s.follow(n, o, t)

		return
	}

	if s.coverAt >= 0 {
		n.bare += s.uncoverIncrease(o, t)
	}

	n.rangeDelta += s.spreadIncrease(opt, t)
	n.topDelta += s.idleMaxIncrease(opt, t)

	for _, h := range opt.recruiters {
		s.recruiterDeltas(n, opt, h, t, offset)
	}

	s.follow(n, o, t)
}

// withAnchor returns n and cur followed by the end kept (see
// bestPlacementBetween).
func (s *searcher) withAnchor(n node, cur []placed) (node, []placed) {
	for _, pl := range s.anchor {
		n = s.extend(n, pl.option, pl.start)
		cur = append(cur, pl)
	}

	return n, cur
}

// opens tells whether option o may be the first interview of a plan: it
// needs nothing held before it, and holds nothing of the end kept (see
// bestPlacementBetween).
func (s *searcher) opens(o int) bool {
	return s.before[o] == 0 && s.optMask[o]&s.anchorMask == 0 &&
		s.picks[o]&s.anchorPicks == 0 && s.pickFirst[o]&^s.anchorMask == 0
}

// lastStart returns the last start of option o within to that ends before
// the end kept (see bestPlacementBetween): to itself without one.
func (s *searcher) lastStart(o, to int) int {
	if s.anchor == nil {
		return to
	}

	return min(to, s.anchor[0].start-s.in.options[o].length)
}

// joins tells whether the interviews of candidate c placed so far, cur,
// summed up by n, may be followed by the end kept (see bestPlacementBetween):
// they hold what the candidate needs and the end does not, the first
// interview kept is one the gaps allow after the last one placed, and the
// interviews kept come in the order of the ranks and keep the gaps of
// their recruiters with those placed.
func (s *searcher) joins(c int, n node, cur []placed) bool {
	need := s.needMask[c] &^ s.anchorMask
	if n.mask&need != need {
		return false
	}

	first := s.anchor[0].start
	if n.blocks > 0 && !slices.ContainsFunc(s.windows(make([]window, 0, 4), n.start, n.end), func(w window) bool {
		return w.from <= first && first <= w.to
	}) {
		return false
	}

	mask := n.mask

	for _, pl := range s.anchor {
		if s.before[pl.option]&^mask != 0 || s.higher[pl.option]&mask != 0 || !s.clearOfChain(pl.option, pl.start, cur) {
			return false
		}

		mask |= s.optMask[pl.option]
	}

	return true
}

// reachable tells whether the interviews of candidate c placed so far (the
// requests of mask, the last one from slot start to slot end) may still lead
// to a complete placement: every request left needs an option that can
// start after the earliest next start and end before the latest end the
// gaps allow, and the requests left must fit in that time all together, one
// after the other (see fitsInTime). It ignores the other candidates, so as
// to stay cheap: it only cuts the dead ends due to the availabilities, such
// as an order that passes the only free time of a recruiter, which would
// otherwise use up the budget of the exploration (maxNodes).
//
// Each request alone is not enough: a candidate with sixteen short
// meetings, eight with recruiters there in the morning and eight in the
// afternoon, finds a start where each of them, alone, could still be held
// in time and all of them together cannot; the exploration then tries
// their orders one by one and spends its budget there, and the candidate
// is never placed.
func (s *searcher) reachable(c int, mask uint64, start, end int) bool {
	g, o := &s.in.g, &s.in.o
	rest := s.needMask[c] &^ (mask | s.anchorMask) // only what the candidate cannot do without
	day, left := g.day(start), bits.OnesCount64(rest)

	// An end kept (see bestPlacementBetween) is one more interview to reach, at
	// its own place.
	if s.anchor != nil {
		left++
	}

	from := end
	if o.MinGap.Days > 0 {
		from = max(from, (day+o.MinGap.Days)*s.perDay)
	}

	var limit time.Duration // the latest end of the last interview

	switch {
	case o.MaxGap.Days > 0:
		limit = time.Duration(day+left*o.MaxGap.Days+1) * DayLength
	case o.MaxGap.Duration == NoLimit:
		limit = time.Duration(s.days) * DayLength
	default: // the interviews left, and at most MaxGap before each
		limit = g.end(start, end-start) + time.Duration(left)*o.MaxGap.Duration
		for m := rest; m != 0; m &= m - 1 {
			limit += time.Duration(s.longest[c][bits.TrailingZeros64(m)]) * g.step
		}

		if s.anchor != nil {
			limit += time.Duration(s.in.options[s.anchor[0].option].length) * g.step
		}

		if dayOf(limit-1) == day { // all on this day, so in this session
			limit = min(limit, g.end(s.sessionEnd[start]-1, 1))
		}
	}

	latest := int(limit / time.Minute)
	perSlot := int64(s.in.stepMinutes)
	spans := s.spans[:0]

	// The end kept must still be reached, and what is left must be held
	// before it begins.
	if s.anchor != nil {
		a := s.anchor[0]
		if a.start < from || s.endMinutes(a.start, s.in.options[a.option].length) > latest {
			return false
		}

		latest = min(latest, s.in.minute[a.start])
	}

	for m := rest; m != 0; m &= m - 1 {
		var sp span

		found := false

		for _, op := range s.holding[c][bits.TrailingZeros64(m)] {
			opt := &s.in.options[op]
			if s.optMask[op]&mask != 0 {
				continue
			}

			// The last slot an interview that long may start in and still
			// end in time.
			lasting := opt.length * s.in.stepMinutes
			until := s.in.firstSlot(latest - lasting + 1)

			k := opt.open.next(from, until)
			if k < 0 {
				continue
			}

			// The first start, and the last one that still ends in time.
			first, last := s.in.minute[k], s.in.minute[opt.open.prev(from, until)]+lasting
			share := int64(opt.length) * perSlot * shareScale / int64(bits.OnesCount64(s.optMask[op]))

			if !found {
				sp, found = span{first, last, share}, true

				continue
			}

			sp = span{min(sp.first, first), max(sp.last, last), min(sp.share, share)}
		}

		if !found {
			return false
		}

		spans = append(spans, sp)
	}

	s.spans = spans

	return fitsInTime(spans)
}

// span is the window of a request left to place (see reachable): the
// earliest start and the latest end of the options that may hold it, in
// minutes, and the least time it takes, in minutes times shareScale. An
// option that holds several requests at once shares its length among them,
// so that the least times of the requests never add up to more than the
// time their interviews take, whichever options hold them.
type span struct {
	first, last int
	share       int64
}

// shareScale keeps the shares of the options whole numbers: a share is
// rounded down, so that it never counts more time than an option takes.
const shareScale = 1 << 16

// fitsInTime tells whether one person may take the requests of spans one
// after the other, each within its window, as far as two conditions that any
// order must meet can tell: the requests that must end by a time take no
// more time than there is from the earliest start up to then, and those that
// may start no earlier than a time take no more than there is from then to
// the latest end. When either fails, no order fits; when both hold, one may
// still not. It reorders spans.
//
// These are the bounds of one machine with release dates and deadlines
// (the jobs that must run between two times fit in between), on two
// families of intervals only, so as to stay cheap: n log n.
func fitsInTime(spans []span) bool {
	if len(spans) < 2 {
		return true // an option of the one request left fits in its window
	}

	lo, hi := spans[0].first, spans[0].last
	for _, sp := range spans[1:] {
		lo, hi = min(lo, sp.first), max(hi, sp.last)
	}

	// Sorted by hand, by insertion: a few spans, several times a placement.
	for i := 1; i < len(spans); i++ {
		for k := i; k > 0 && spans[k].last < spans[k-1].last; k-- {
			spans[k], spans[k-1] = spans[k-1], spans[k]
		}
	}

	sum := int64(0)
	for _, sp := range spans {
		sum += sp.share
		if sum > int64(sp.last-lo)*shareScale {
			return false
		}
	}

	for i := 1; i < len(spans); i++ {
		for k := i; k > 0 && spans[k].first > spans[k-1].first; k-- {
			spans[k], spans[k-1] = spans[k-1], spans[k]
		}
	}

	sum = 0
	for _, sp := range spans {
		sum += sp.share
		if sum > int64(hi-sp.first)*shareScale {
			return false
		}
	}

	return true
}

// pick returns the random placement when there is one, the best otherwise.
func pick(random, best []placed) []placed {
	if random != nil {
		return random
	}

	return best
}

// vector writes the score contribution of a placement.
func (s *searcher) vector(dst []int, c int, n *node) {
	// The criteria of MaxFairShare, which may be hundreds in a forum and
	// count one share each, are left to fairShare: going through them one
	// by one here, for every placement tried, took half the time of the
	// search. Those of MaxRecruiterFairShare are counted by score, and are
	// nought here; so are those of MinRecruiterLoad, one per recruiter, but
	// the first two, which hold what steers the placement: the highest load
	// it brings a recruiter to (see node.loadTop), then the time it takes
	// of the recruiters in all, which tells apart two placements that
	// bring somebody as high — an interview with a guest who comes, or
	// with two members of a team, from the same with one. Nothing else is
	// ever written on the others, which stay nought.
	from := 0

	for _, skip := range s.shareSkips {
		s.vectorOf(dst, c, n, from, skip[0])
		from = skip[1]
	}

	s.vectorOf(dst, c, n, from, len(s.crit))
	clear(dst[s.rfFrom:s.rfTo])
	s.fairShare(dst, c, n.requests)

	if s.loadFrom < s.loadTo {
		dst[s.loadFrom] = n.loadTop
	}

	if s.loadFrom+1 < s.loadTo {
		dst[s.loadFrom+1] = n.heldDelta
	}
}

// indexShareSkips sets the ranges of the criteria of MaxFairShare,
// MaxRecruiterFairShare and MinRecruiterLoad, which vector leaves to others,
// in the order of crit.
func (s *searcher) indexShareSkips() {
	for _, skip := range [][2]int{{s.fairFrom, s.fairTo}, {s.rfFrom, s.rfTo}, {s.loadFrom, s.loadTo}} {
		if skip[0] < skip[1] {
			s.shareSkips = append(s.shareSkips, skip)
		}
	}

	slices.SortFunc(s.shareSkips, func(a, b [2]int) int { return a[0] - b[0] })
}

// vectorOf is vector on the criteria from to to.
func (s *searcher) vectorOf(dst []int, c int, n *node, from, to int) {
	// Complete is holding what the candidate cannot do without: a guest who
	// stays at home (Request.Optional) takes nothing away from it. Counting
	// only the plans that hold every guest, as this once did, made a visit
	// whose guest could not come worth nothing, and the search dropped it
	// whenever no later objective paid for it. A candidate who needs nothing
	// is never complete: their interviews are meetings held, no more.
	need := s.needMask[c]

	for i := from; i < to; i++ {
		cr := &s.crit[i]
		if cr.own() {
			dst[i] = s.ownValue(*cr, c, n)

			continue
		}

		switch cr.obj {
		case MaxCompleteCandidates, MaxPriorities, MaxUrgency:
			dst[i] = s.completeValue(*cr, c, need, n) + s.orgValue(*cr, c, n.mask)
		case MaxMeetings:
			dst[i] = -n.requests
		case MaxGuestTime:
			dst[i] = -n.guestTime
		case MaxTeamMembers:
			dst[i] = -n.members
		case MinInterviews:
			dst[i] = n.blocks
		case MinRecruiterSpan:
			dst[i] = n.spanDelta
		case MinDayEnds:
			dst[i] = n.endDelta
		case MinCandidateDayEnds:
			dst[i] = n.lastEnds
		case MinCandidateStays:
			dst[i] = n.stays
		case MinChanges:
			dst[i] = -n.kept // off the interviews of Options.Previous, counted once for all (see indexChanges)
		case MinChangedAgendas:
			dst[i] = s.agendaValue(c, *n) + n.agendaDelta
		case MinSpan:
			dst[i] = n.wholeDelta
		case MinCandidateWait:
			dst[i] = n.wait
		case MinCandidateBreaks:
			dst[i] = n.breaks
		case MinRecruiterBreaks:
			dst[i] = n.gapDelta
		case MinRecruiterCrumbs:
			dst[i] = n.crumbDelta
		case MinRecruiterIdle:
			// What a placement adds to the free time inside the days: how
			// much longer they get, less what the interviews fill.
			dst[i] = n.spanDelta - n.heldDelta
		case MinRecruiterIdleSpread:
			dst[i] = n.rangeDelta
		case MinRecruiterIdleMax:
			dst[i] = n.topDelta
		case MinEndTimes:
			dst[i] = n.endSum
		case MinUnpreferredHours, MinUncovered, MinBusiestDays:
			dst[i] = n.ungranted(cr.obj)
		case MinRecruiters:
			dst[i] = n.usedDelta
		case MinRecruiterHalfDays:
			dst[i] = n.halfDelta
		case MinRecruiterPlaces:
			dst[i] = n.placeDelta
		case MinShortfall, MinPreferences, MinRegret, MaxEncounters:
			dst[i] = s.choiceValue(*cr, c, n)
		case MinPanelSpread, MaxFairShare, MaxRecruiterFairShare, MinRecruiterLoad: // the shares and the loads: never here (see vector)
			dst[i] = 0 // a share of the whole, counted by score
		case MinRecruiterVisits:
			dst[i] = n.usedDelta + n.gapDelta
		}
	}
}

// completeValue is what a placement counts on a criterion of the complete
// candidates: -1 when it holds all that candidate c needs, need, and the
// criterion counts them.
func (s *searcher) completeValue(cr criterion, c int, need uint64, n *node) int {
	if need != 0 && n.mask&need == need && cr.counts(s.in.p, c) {
		return -1
	}

	return 0
}

// ownValue is what a placement counts on a criterion the search keeps for
// itself: a required candidate with all they need, or nought for what is
// counted over the guests' days, by score.
func (s *searcher) ownValue(cr criterion, c int, n *node) int {
	if cr.called && s.asTold(c, n) {
		return -1
	}

	if need := s.needMask[c]; cr.required && s.needed[c] && need != 0 && n.mask&need == need {
		return -1
	}

	return 0
}

// endIncrease is the growth of the ends of the days, in minutes, if node n
// is followed by an interview of length slots at slot t.
func (s *searcher) endIncrease(n *node, t, length int) int {
	if s.endAt < 0 {
		return 0
	}

	// The day ends later only if this interview ends after it, and after the
	// previous one of the node on the same day, already counted.
	dayEnd, increase := s.dayEnd[s.in.day[t]], 0
	if n.blocks > 0 && s.in.day[n.start] == s.in.day[t] {
		increase -= max(0, s.clockEnd(n.start, n.end-n.start)-dayEnd)
	}

	return increase + max(0, s.clockEnd(t, length)-dayEnd)
}

// wholeIncrease is the growth of the span of the whole period, in minutes,
// if an interview of length slots is held at slot t. It compares with the
// schedule as it stands, so the interviews of the node being built count one
// by one: enough to steer the insertion, while score has the exact value.
func (s *searcher) wholeIncrease(t, length int) int {
	if s.wholeAt < 0 {
		return 0
	}

	from, to := s.in.minute[t], s.endMinutes(t, length)
	if s.wholeLo < 0 {
		return to - from
	}

	return max(s.wholeHi, to) - min(s.wholeLo, from) - (s.wholeHi - s.wholeLo)
}

// countGaps returns the runs of free time between the first and the last
// busy slot, which is what MinRecruiterBreaks counts: one per run, however
// long the run is. It returns 0 for a day with nothing in it.
//
// The slots [from, to) count as busy on top of the bitset, which is how a
// placement is weighed without touching it: the bitset is shared by the
// whole search, and lending it a slot for the length of a count would be a
// fine way to lose one.
func countGaps(busy bitset, first, last, from, to int) int {
	if first < 0 {
		return 0
	}

	// A run starts at a free slot after a busy one, or at first: 64 slots at
	// a time, before being the last slot of the word before, free or not.
	gaps, before := 0, uint64(0)

	for i := first >> 6; i <= last>>6; i++ {
		window := wordMask(i, first, last+1)
		free := window &^ (busy[i] | wordMask(i, from, to))
		gaps += bits.OnesCount64(free &^ (free<<1 | before))
		before = free >> 63
	}

	return gaps
}

// wordMask returns the slots of [from, to) that word i of a bitset holds.
func wordMask(i, from, to int) uint64 {
	from, to = max(from-i*64, 0), min(to-i*64, 64)
	if from >= to {
		return 0
	}

	return ^uint64(0) << from & (^uint64(0) >> (64 - to))
}

// gapIncrease is the growth of the runs of free time of unit u if recruiter
// h is busy in [t, end).
//
// It is only a guide: the placement uses it to choose between insertions,
// while the score of a schedule comes from s.gaps, which refresh keeps from
// the busy slots themselves. So it may be paid for exactly, by counting the
// day twice, without the exactness of the total resting on it.
func (s *searcher) gapIncrease(h, u, t, end int) int {
	if s.gapAt < 0 && s.visitsAt < 0 {
		return 0
	}

	first, last := s.first[u], s.last[u]
	if first < 0 {
		first, last = t, end-1
	} else {
		first, last = min(first, t), max(last, end-1)
	}

	return countGaps(s.busy[h], first, last, t, end) - s.gaps[u]
}

// indexIdle sets the tables of the free time inside the recruiters' days,
// units of them, when an objective reads them: the free slots of each day
// and, for the longest wait, the count of the days by their free slots.
func (s *searcher) indexIdle(units int) {
	if s.idleAt >= 0 || s.idleSpreadAt >= 0 || s.idleMaxAt >= 0 {
		s.idle = make([]int, units)
	}

	if s.idleMaxAt >= 0 {
		s.idleCount = make([]int, s.perDay+1) // a day has no more free slots than slots
		s.idleCount[0] = units
	}
}

// recount moves one recruiter's day from was free slots to now in
// idleCount, and idleTop with it: up at once, and down past the counts the
// move has emptied. Days seldom change by more than an interview, so the
// way down is short.
func (s *searcher) recount(was, now int) {
	if was == now {
		return
	}

	s.idleCount[was]--
	s.idleCount[now]++
	s.idleTop = max(s.idleTop, now)

	for s.idleTop > 0 && s.idleCount[s.idleTop] == 0 {
		s.idleTop--
	}
}

// idleMaxIncrease returns how much the longest free time inside a
// recruiter's day grows if an interview of opt is held from slot t: the
// longest after, less the longest before. It is negative when the interview
// fills the longest wait there is and no other day waits as long.
//
// The days the interview touches are those of its recruiters; every other
// day stays as it is, and idleCount tells the longest among them without
// walking them: the top, unless the days touched are all that hold it, and
// then the first count below that some other day holds.
func (s *searcher) idleMaxIncrease(opt *option, t int) int {
	if s.idleMaxAt < 0 {
		return 0
	}

	after := 0 // the longest among the days touched, once the interview is held

	for _, h := range opt.recruiters {
		u := s.unit(h, t)
		after = max(after, s.idle[u]+s.spanIncrease(u, t, t+opt.length)-opt.length)
	}

	rest := s.idleTop // the longest among the days it does not touch

	for ; rest > 0; rest-- {
		others := s.idleCount[rest]

		for _, h := range opt.recruiters {
			if s.idle[s.unit(h, t)] == rest {
				others--
			}
		}

		if others > 0 {
			break
		}
	}

	return max(after, rest) - s.idleTop
}

// spanIncrease is the growth of the presence of unit u if busy in [t, end).
func (s *searcher) spanIncrease(u, t, end int) int {
	if s.first[u] < 0 {
		return end - t
	}

	return max(s.last[u]+1, end) - min(s.first[u], t) - s.span[u]
}

// spreadIncrease returns how much the spread of the free time inside the
// recruiters' days grows if an interview of opt is held from slot t: the
// range among the days with two interviews or more, after less before. It
// is negative when the interview evens the days out.
//
// The increase of the free time itself will not do as a guide here, and
// was tried: it always prefers the tightest day, while the best spread
// sometimes wants a recruiter to wait on purpose, as long as another who
// cannot help it. A search guided by tightness never proposes that day and
// so never finds it — the exhaustive test caught exactly that, on a problem
// of five meetings.
//
// It walks the days once, which is why it only runs when the objective is
// asked for.
func (s *searcher) spreadIncrease(opt *option, t int) int {
	if s.idleSpreadAt < 0 {
		return 0
	}

	was, will := newRange(), newRange()

	for u, meets := range s.dayMeets {
		idle := s.idle[u]

		if meets >= 2 {
			was.add(idle)
		}

		for _, h := range opt.recruiters {
			if s.unit(h, t) == u {
				idle += s.spanIncrease(u, t, t+opt.length) - opt.length
				meets++

				break
			}
		}

		if meets >= 2 {
			will.add(idle)
		}
	}

	return will.width() - was.width()
}

// span of values seen: the least and the most, and nothing when none.
type valueRange struct{ lo, hi int }

func newRange() valueRange { return valueRange{lo: -1} }

func (r *valueRange) add(v int) {
	if r.lo < 0 || v < r.lo {
		r.lo = v
	}

	r.hi = max(r.hi, v)
}

func (r valueRange) width() int {
	if r.lo < 0 {
		return 0
	}

	return r.hi - r.lo
}

// amongOthers tells whether option o fits at slot t within the rooms and
// the precedences, the rules that bind candidates who share no recruiter.
// Eject looks for a place as if the others had moved, then drops only the
// candidates wanting the same recruiter, so these must hold whatever the
// recruiters. A room runs out between candidates who share nobody: a cap
// ignored there comes back as a schedule holding more interviews at once
// than there are rooms. Honouring both is conservative and never wrong,
// since dropping a candidate only ever frees a room or a precedence.
func (s *searcher) amongOthers(o, t int) bool {
	opt := &s.in.options[o]

	// A sitting that the candidate cannot join stays in the way whoever is
	// dropped, and one they join has its room already.
	joined, barred := s.seatAt(opt, t)
	if barred {
		return false
	}

	if s.atSlot != nil && !joined {
		for u := t; u < t+opt.length; u++ {
			if s.atSlot[u] >= s.rooms {
				return false
			}
		}
	}

	if s.count != nil && !joined && !s.count.fits(o, t, t+opt.length) {
		return false
	}

	return s.inOrder(opt.candidate, t, opt.length)
}

// free tells whether the recruiters of option o are free from slot t; with
// ignoreBusy, free of the fixed interviews only.
func (s *searcher) free(o, t int) bool {
	opt := &s.in.options[o]
	s.work++

	// The rooms and the precedences come first, and they hold even under
	// ignoreBusy, which skips everything below (see amongOthers).
	if !s.amongOthers(o, t) {
		return false
	}

	if s.org != nil && !s.sharedFree(o) {
		return false
	}

	if s.withMeetings != nil && !s.ignoreBusy && !s.ignoreMost && s.overMost(o, nil) {
		return false
	}

	// A sitting to join is there already, gaps and journeys included.
	if joined, _ := s.seatAt(opt, t); joined {
		return true
	}

	if s.dayMostR != nil && !s.ignoreBusy && !s.dayLeft(opt, t, nil) {
		return false
	}

	busy := s.busy

	if s.ignoreBusy {
		if s.fixedBusy == nil {
			return true
		}

		busy = s.fixedBusy
	}

	for _, h := range opt.recruiters {
		if !s.roomFor(busy[h], h, opt.candidate, opt.place, t, opt.length) {
			return false
		}
	}

	return true
}

// roomFor tells whether recruiter h, busy in the slots of busy, can meet
// candidate c at place from slot t for length slots: free then, and far
// enough from their other interviews for their gap and the journeys, nights
// included.
func (s *searcher) roomFor(busy bitset, h, c, place, t, length int) bool {
	gap := s.gapMinutes[h]

	reach := gap
	if s.in.travel {
		reach += int(s.in.trips.longest[c] / time.Minute)
	}

	if reach == 0 {
		return busy.free(t, t+length)
	}

	from, to := s.gapSlots(t, length, reach)
	if !s.in.travel { // every busy slot of the window is too close
		return busy.free(from, to)
	}

	if !busy.free(t, t+length) {
		return false
	}

	minute, step := s.in.minute, s.in.stepMinutes
	start, end := minute[t], s.endMinutes(t, length)

	for u := busy.next(from, t); u >= 0; u = busy.next(u+1, t) {
		if minute[u]+step+gap+s.journey(int(s.owner[h][u]), place) > start {
			return false
		}
	}

	for u := busy.next(t+length, to); u >= 0; u = busy.next(u+1, to) {
		if end+gap+s.journey(place, int(s.owner[h][u])) > minute[u] {
			return false
		}
	}

	return true
}

// journey returns the journey between places a and b, in minutes (zero
// when one of them is -1).
func (s *searcher) journey(a, b int) int {
	return int(s.in.trips.apart(a, b) / time.Minute)
}

// gapSlots returns the slots [from, to) that a recruiter with a gap of gap
// minutes must have free to hold an interview of length slots at slot t:
// those that end less than gap minutes before its start, or start less
// than gap minutes after its end, nights included.
func (s *searcher) gapSlots(t, length, gap int) (from, to int) {
	minute, step := s.in.minute, s.in.stepMinutes
	start, end := minute[t], s.endMinutes(t, length)

	return min(t, s.in.firstSlot(start-gap-step+1)), max(t+length, s.in.firstSlot(end+gap))
}

// firstSlot returns the first slot that starts at minute m or later, the
// number of slots when none does: a sort.Search over the starts of the
// slots, looked up.
func (in *instance) firstSlot(m int) int {
	switch {
	case m <= 0:
		return 0
	case m >= len(in.slotFrom):
		return len(in.minute)
	}

	return int(in.slotFrom[m])
}

// earliestFree returns the first possible start of option o in [from, latest].
func (s *searcher) earliestFree(o, from, latest int) (int, bool) {
	opt := &s.in.options[o]
	past := latest + 1

	for t := opt.open.next(from, past); t >= 0; {
		// Every start up to the last busy slot of the interview would hold
		// that slot too: none of them is free. Each still counts as one
		// test of a placement (see searcher.work): the yields, and with
		// them the schedules of a seed, are those of a search that tries
		// them one by one.
		if until := s.takenUntil(opt, t); until > t {
			s.work += int64(opt.open.countIn(t, min(until, past)))
			t = opt.open.next(until, past)

			continue
		}

		if s.free(o, t) {
			return t, true
		}

		t = opt.open.next(t+1, past)
	}

	return 0, false
}

// takenUntil returns the slot after the last one that the recruiters of
// opt are busy in during an interview from slot t, which is then not free
// (see free): t itself when they are busy in none, or when somebody else's
// interview may be one to join (see seatAt).
func (s *searcher) takenUntil(opt *option, t int) int {
	busy := s.busy

	switch {
	case s.sit != nil:
		return t
	case s.ignoreBusy && s.fixedBusy == nil:
		return t
	case s.ignoreBusy:
		busy = s.fixedBusy
	}

	until := t

	for _, h := range opt.recruiters {
		if u := busy[h].prev(until, t+opt.length); u >= 0 {
			until = u + 1
		}
	}

	return until
}

// set replaces the plan of candidate c, logging the change.
func (s *searcher) set(c int, plan []placed) {
	s.log = append(s.log, change{c, s.plans[c]})
	s.replace(c, plan)
}

// undo reverts the changes of the current move.
func (s *searcher) undo() {
	for _, ch := range slices.Backward(s.log) {
		s.replace(ch.candidate, ch.plan)
	}

	s.log = s.log[:0]
}

func (s *searcher) replace(c int, plan []placed) {
	if len(plan) == 0 && len(s.plans[c]) > 0 {
		s.lastHeld[c] = append(s.lastHeld[c][:0], s.plans[c]...)
	}

	// The one buffer is reused: mark used to return a slice of its own, and
	// at two calls a replace it was the largest single source of garbage in
	// the search. Nothing holds on to it past this function.
	touched := s.mark(s.touched[:0], c, s.plans[c], false)
	touched = s.mark(touched, c, plan, true)
	s.touched = touched
	s.plans[c] = plan

	for _, u := range touched {
		s.refresh(u)
	}

	for i, v := range s.contrib[c] {
		s.total[i] -= v
	}

	s.contribution(s.contrib[c], c, plan)

	for i, v := range s.contrib[c] {
		s.total[i] += v
	}
}

// refresh recomputes the presence of unit u from the busy slots.
func (s *searcher) refresh(u int) {
	h, day := u/s.days, (u%s.days)*s.perDay
	s.first[u], s.last[u] = s.busy[h].boundsIn(day, day+s.perDay)
	s.span[u] = 0

	if s.first[u] >= 0 {
		s.span[u] = s.last[u] + 1 - s.first[u]
	}

	if s.gapAt >= 0 || s.spread >= 0 || s.visitsAt >= 0 {
		s.gaps[u] = countGaps(s.busy[h], s.first[u], s.last[u], 0, 0)
	}

	if s.crumbs != nil {
		s.crumbs[u] = s.countCrumbs(s.busy[h], s.first[u], s.last[u], 0, 0)
	}

	if s.idle != nil {
		was := s.idle[u]
		s.idle[u] = 0

		if s.first[u] >= 0 {
			s.idle[u] = s.span[u] - s.busy[h].countIn(s.first[u], s.last[u]+1)
		}

		if s.idleCount != nil {
			s.recount(was, s.idle[u])
		}
	}

	s.half[u] = [2]bool{
		!s.busy[h].free(day, day+s.halves[0]),
		!s.busy[h].free(day+s.halves[1], day+s.perDay),
	}

	if s.places != nil {
		s.places[u] = s.places[u][:0]

		for t := s.first[u]; s.first[u] >= 0 && t <= s.last[u]; t++ {
			if s.busy[h].has(t) && !slices.Contains(s.places[u], s.owner[h][t]) {
				s.places[u] = append(s.places[u], s.owner[h][t])
			}
		}
	}

	if s.endAt >= 0 { // the end of the day, over all the recruiters
		d, end := u%s.days, 0
		for k := range s.busy {
			if v := k*s.days + d; s.first[v] >= 0 {
				end = max(end, s.clockEnd(s.last[v], 1))
			}
		}

		s.dayEnd[d] = end
	}

	if s.wholeAt >= 0 {
		s.rebound()
	}
}

// rebound recomputes the start of the first interview and the end of the
// last one over the whole period, for MinSpan.
func (s *searcher) rebound() {
	s.wholeLo, s.wholeHi = -1, -1

	for u, first := range s.first {
		if first < 0 {
			continue
		}

		if s.wholeLo < 0 || s.in.minute[first] < s.wholeLo {
			s.wholeLo = s.in.minute[first]
		}

		s.wholeHi = max(s.wholeHi, s.endMinutes(s.last[u], 1))
	}
}

// mark sets or clears the busy slots of plan, of candidate c, and appends
// the units it touched to touched, which it returns grown. The caller
// brings the buffer so that marking a plan allocates nothing: it is done
// twice on every replace, which is the hot path of the whole search.
func (s *searcher) mark(touched []int, _ int, plan []placed, busy bool) []int {
	for _, pl := range plan {
		opt := &s.in.options[pl.option]
		s.work += int64(opt.length)

		if s.prevBy != nil {
			s.markAgendas(opt, pl, busy)
		}

		if s.org != nil {
			s.holdShared(pl.option, busy)
		}

		if s.cover != nil {
			s.noteCovers(pl.option, pl.start, busy)
		}

		shared := false

		for _, h := range opt.recruiters {
			// In a sitting that others hold too, nothing changes for the
			// recruiter: their time, their interviews and the room are
			// those of the sitting.
			if s.sits(h) && !s.seat(h, pl.start, opt, busy) {
				shared = true

				continue
			}

			s.busy[h].set(pl.start, pl.start+opt.length, busy)
			touched = append(touched, s.unit(h, pl.start))

			if busy {
				s.meets[h]++
				s.dayMeets[s.unit(h, pl.start)]++

				s.own(h, pl.start, pl.start+opt.length, opt.place)
			} else {
				s.meets[h]--
				s.dayMeets[s.unit(h, pl.start)]--
			}
		}

		if s.juryAt != nil {
			for _, r := range opt.requests {
				if k := s.jury[r]; k >= 0 && busy {
					s.juryAt[k]++
				} else if k >= 0 {
					s.juryAt[k]--
				}
			}
		}

		if s.rfLevel != nil {
			s.holdRecruiterShares(opt.requests, busy)
		}

		if s.withMeetings != nil {
			for _, r := range opt.requests {
				if h := s.in.p.company(s.in.p.Requests[r].Recruiter); busy {
					s.withMeetings[h]++
				} else {
					s.withMeetings[h]--
				}
			}
		}

		// One interview takes one room however many recruiters sit in it,
		// which is why this is counted here and not in the loop above.
		if s.atSlot != nil && !shared {
			s.occupy(pl.start, pl.start+opt.length, busy)
		}

		if s.count != nil && !shared {
			s.count.count(s.count.kind[pl.option], pl.start, pl.start+opt.length, busy)
		}
	}

	return touched
}

// sitting is the interviews that a recruiter who receives several
// candidates at once holds from one slot: how many candidates, for how many
// slots, of which track, where, and with which members of a team (see
// instance.compOf; 0 outside the teams).
type sitting struct {
	n, length          int
	track, place, comp int32
	// seats are those taken, who the candidates who take them, and kept
	// tells that one of them is in an interview kept as it is: announced,
	// the sitting is held however few come (see Recruiter.MinCapacity).
	seats int
	who   []int32
	kept  bool
}

// seatRecruiters prepares the sittings of the recruiters who receive several
// candidates at once, when there are some.
func (s *searcher) seatRecruiters() {
	p := s.in.p

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if r.Capacity <= 1 {
			continue
		}

		if s.sit == nil {
			s.sit = make([][]sitting, len(p.Recruiters))
		}

		s.sit[h] = make([]sitting, s.in.g.slots)
	}

	if s.sit == nil {
		return
	}

	numbers := map[string]int32{}
	s.track = make([]int32, len(p.Candidates))

	for c := range p.Candidates {
		cand := &p.Candidates[c]
		if _, ok := numbers[cand.Track]; !ok {
			numbers[cand.Track] = int32(len(numbers)) //nolint:gosec // as many tracks as candidates at most
		}

		s.track[c] = numbers[cand.Track]
	}
}

// sits tells whether recruiter h receives several candidates at once.
func (s *searcher) sits(h int) bool {
	return len(s.sit) > 0 && s.sit[h] != nil
}

// seat takes the candidate of opt into the sitting of recruiter h that
// starts at slot t, or out of it, and tells whether the recruiter's time
// changes: with the first candidate in, and the last one out.
func (s *searcher) seat(h, t int, opt *option, in bool) bool {
	st := &s.sit[h][t]
	s.join(h, st, opt.candidate, in)

	if !in {
		st.n--

		return st.n == 0
	}

	st.n++
	if st.n > 1 {
		return false
	}

	st.length, st.track, st.place = opt.length, s.track[opt.candidate], int32(opt.place) //nolint:gosec // an index of place
	st.comp = opt.comp

	return true
}

// seats returns how many candidates an interview of option opt may hold
// with recruiter h at once: the capacity of the recruiter, or for a team,
// the least of those of its members present (see Problem.Teams).
func (s *searcher) seats(opt *option, h int) int {
	if opt.comp > 0 {
		return s.in.compCap[opt.comp]
	}

	return s.in.p.Recruiters[h].Capacity
}

// fixedSitting is a sitting of the fixed interviews: a recruiter, from a
// time to another.
type fixedSitting struct {
	recruiter  int
	start, end time.Duration
}

// seatFixed counts the candidate of the fixed interview iv, which covers the
// slots [from, to), in the sitting of recruiter h they are in, and tells
// whether they are the first there: the others change nothing for the
// recruiter. seen holds the sittings met so far.
//
// A fixed sitting on the grid is one the candidates still to plan may join,
// as they would any other: that it was announced to some is no reason to
// leave its other seats empty. Off the grid, nobody starts when it does.
func (s *searcher) seatFixed(seen map[fixedSitting]bool, h, from, to int, iv Interview) bool {
	if g := s.in.g; g.time(from) == iv.Start && g.end(from, to-from) == iv.End {
		st := &s.sit[h][from]
		st.kept = true
		s.join(h, st, iv.Candidate, true)

		st.n++
		st.length, st.track = to-from, s.track[iv.Candidate]
		st.place = int32(s.in.trips.placeOfInterview(s.in.p, iv)) //nolint:gosec // an index of place

		if len(iv.Requests) > 0 {
			st.comp = s.in.compOf(s.in.p.Requests[iv.Requests[0]].Team, iv.Recruiters)
		}
	}

	key := fixedSitting{h, iv.Start, iv.End}
	first := !seen[key]
	seen[key] = true

	return first
}

// seatAt tells how the recruiters of opt who receive several candidates at
// once would take its candidate from slot t: joined, in a sitting that
// starts there, as long, of their track, at their place and with room
// left; barred, when a sitting starts there that they cannot join. Neither
// when no sitting starts there: the recruiter is then free or not as any
// other (see roomFor).
func (s *searcher) seatAt(opt *option, t int) (bool, bool) {
	if s.sit == nil {
		return false, false
	}

	joined := false

	for _, h := range opt.recruiters {
		if s.sit[h] == nil {
			continue
		}

		st := &s.sit[h][t]

		switch {
		case s.barredFrom(st, opt.candidate, s.seats(opt, h)):
			return false, true
		case st.n == 0 && (s.joining || s.filling) && s.in.p.Recruiters[h].MinCapacity > s.takes[opt.candidate] &&
			!s.mayOpen(h, t, opt.candidate):
			return false, true // a sitting more would be short of its fewest seats (see dissolve and fill)
		case st.n == 0:
		case s.opening && !st.kept && st.seats >= max(2, s.in.p.Recruiters[h].MinCapacity):
			return false, true // held without them (see openOne)
		case st.length != opt.length, st.track != s.track[opt.candidate], int(st.place) != opt.place,
			st.comp != opt.comp:
			return false, true
		default:
			joined = true
		}
	}

	return joined, false
}

// sameSitting tells whether interviews pa and pb, of options oa and ob,
// may be one sitting of a recruiter who receives several candidates at
// once: they are then not in each other's way.
func (s *searcher) sameSitting(pa placed, oa *option, pb placed, ob *option) bool {
	if s.sit == nil || pa.start != pb.start || oa.length != ob.length || oa.place != ob.place || oa.comp != ob.comp ||
		s.track[oa.candidate] != s.track[ob.candidate] || s.keptApart(oa.candidate, ob.candidate) {
		return false
	}

	taken := s.takes[oa.candidate] + s.takes[ob.candidate]

	// The same members of the same team, who can all seat two at least.
	if oa.comp > 0 {
		return taken <= s.in.compCap[oa.comp]
	}

	return len(oa.recruiters) == 1 && len(ob.recruiters) == 1 && oa.recruiters[0] == ob.recruiters[0] &&
		s.sit[oa.recruiters[0]] != nil && taken <= s.in.p.Recruiters[oa.recruiters[0]].Capacity
}

// occupy counts an interview in, or out of, the slots [from, to).
func (s *searcher) occupy(from, to int, taken bool) {
	d := 1
	if !taken {
		d = -1
	}

	for t := from; t < to; t++ {
		s.atSlot[t] += d
	}
}

// own records place as where recruiter h is in the slots [from, to), when
// journeys matter.
func (s *searcher) own(h, from, to, place int) {
	if s.owner == nil {
		return
	}

	for t := from; t < to; t++ {
		s.owner[h][t] = int32(place) //nolint:gosec // fewer places than an int32 holds
	}
}

// contribution writes the score contribution of candidate c's plan.
func (s *searcher) contribution(dst []int, c int, plan []placed) {
	clear(dst)

	if len(plan) == 0 {
		s.nothingHeld(dst, c)

		return
	}

	if !slices.IsSortedFunc(plan, func(a, b placed) int { return a.start - b.start }) {
		plan = slices.SortedFunc(slices.Values(plan), func(a, b placed) int { return a.start - b.start })
	}

	var n node
	for _, pl := range plan {
		n = s.then(n, pl.option, pl.start)
	}

	s.vector(dst, c, &n)

	// The organisations complete are counted by score, once.
	if s.org != nil {
		for i, cr := range s.crit {
			if countsCandidates(cr.obj) && !cr.own() {
				dst[i] -= s.orgValue(cr, c, n.mask)
			}
		}
	}

	for _, i := range []int{s.spanAt, s.gapAt, s.crumbsAt, s.coverAt, s.busiestAt, s.idleAt, s.idleSpreadAt, s.idleMaxAt, s.usedAt, s.halfAt, s.placesAt, s.panelSpreadAt, s.encountersAt, s.visitsAt, s.endAt, s.wholeAt, s.shortAt} {
		if i >= 0 {
			dst[i] = 0 // counted per recruiter or per day, by score
		}
	}
}

// score returns the score of the current plans, lower is better.
func (s *searcher) score() []int {
	score := slices.Clone(s.total)

	for u := range s.span {
		if s.spanAt >= 0 {
			score[s.spanAt] += s.span[u]
		}

		if s.gapAt >= 0 {
			score[s.gapAt] += s.gaps[u]
		}

		if s.idleAt >= 0 {
			score[s.idleAt] += s.idle[u]
		}

		if s.usedAt >= 0 && s.first[u] >= 0 {
			score[s.usedAt]++
		}

		if s.halfAt >= 0 {
			score[s.halfAt] += count(s.half[u][:])
		}

		if s.placesAt >= 0 {
			score[s.placesAt] += len(s.places[u])
		}

		if s.visitsAt >= 0 && s.first[u] >= 0 {
			score[s.visitsAt] += 1 + s.gaps[u]
		}
	}

	if s.prevBy != nil {
		score[s.agendasAt] += s.changedRecruiters()
	}

	if s.shortAt >= 0 {
		score[s.shortAt] += s.shortfall()
	}

	if s.org != nil {
		s.completeOrganisations(score)
	}

	if s.endAt >= 0 {
		for _, end := range s.dayEnd {
			score[s.endAt] += end
		}
	}

	if s.idleSpreadAt >= 0 {
		// The most free time less the least, among the days with two
		// interviews or more: whoever comes once has no waiting to share.
		lo, hi := -1, 0

		for u, meets := range s.dayMeets {
			if meets < 2 {
				continue
			}

			if lo < 0 || s.idle[u] < lo {
				lo = s.idle[u]
			}

			hi = max(hi, s.idle[u])
		}

		if lo >= 0 {
			score[s.idleSpreadAt] += hi - lo
		}
	}

	if s.idleMaxAt >= 0 {
		score[s.idleMaxAt] += s.idleTop
	}

	s.spreadAndPairs(score)

	if s.rfLevel != nil {
		s.recruiterFairShare(score)
	}

	if s.loadFrom < s.loadTo {
		s.recruiterLoad(score)
	}

	if s.wholeAt >= 0 && s.wholeLo >= 0 {
		score[s.wholeAt] += s.wholeHi - s.wholeLo
	}

	if s.returnsAt >= 0 {
		score[s.returnsAt] = s.guestReturns(false, -1, nil)
	}

	if s.brokenAt >= 0 {
		score[s.brokenAt] = s.guestReturns(true, -1, nil)
	}

	s.callsAndCrumbs(score)

	return score
}

// spreadAndPairs sets in score what the juries and the pairs of candidates
// count: MinPanelSpread and MaxEncounters.
func (s *searcher) spreadAndPairs(score []int) {
	if s.panelSpreadAt >= 0 {
		score[s.panelSpreadAt] += spreadOf(s.juryAt)
	}

	if s.encountersAt >= 0 {
		score[s.encountersAt] = -s.pairs
	}
}

// guestReturns counts, for each guest and day, the times the guest is away
// from a visit they are invited to and then back at a later one that day:
// the visits held that invite them, in the order of time, form runs with
// them and without them, and every run with them after the first is one
// return. With continuous, only the Recruiter.Continuous guests count; with
// cand >= 0, candidate cand holds plan instead of their own.
func (s *searcher) guestReturns(continuous bool, cand int, plan []placed) int {
	returns := 0

	var visits []guestVisit

	for g, candidates := range s.invited {
		if continuous && !s.in.p.Recruiters[g].Continuous {
			continue
		}

		// The fixed interviews are visits like the others: a candidate
		// resumed from is pinned and has no plan, and a guest counted over
		// the plans alone was free to come back after a fixed visit they
		// were away from.
		visits = visits[:0]
		if s.fixedVisits != nil {
			visits = append(visits, s.fixedVisits[g]...)
		}

		for _, c := range candidates {
			held := s.plans[c]
			if c == cand {
				held = plan
			}

			for _, pl := range held {
				opt := &s.in.options[pl.option]
				with := slices.Contains(opt.recruiters, g)
				visits = append(visits, guestVisit{s.in.g.time(pl.start), with, !with})
			}
		}

		slices.SortFunc(visits, func(a, b guestVisit) int { return cmp.Compare(a.start, b.start) })

		// The visits that start together are read together, and do not
		// hide one another (see comesBack).
		moments := visits[:0]
		for _, v := range visits {
			if n := len(moments); n > 0 && moments[n-1].start == v.start {
				moments[n-1].with = moments[n-1].with || v.with
				moments[n-1].without = moments[n-1].without || v.without

				continue
			}

			moments = append(moments, v)
		}

		seen, away, day := false, false, -1

		for _, m := range moments {
			if d := dayOf(m.start); d != day {
				seen, away, day = false, false, d
			}

			if m.with && away {
				returns++
			}

			seen = seen || m.with
			away = seen && m.without
		}
	}

	return returns
}

// guestVisit is a visit that invites a guest: when it starts, and whether
// the guest is in it.
type guestVisit struct {
	start         time.Duration
	with, without bool
}

// winner returns the worker whose best schedule is the result of the
// workers, the best: several workers often end on the same score with
// different schedules, and the first of them wins, whichever finished
// first, so that the same seeds and moves give the same schedule. When the
// schedule told last is another one, the result is told at the end (see
// SearchOptions.Progress).
func winner(searchers []*searcher) *searcher {
	s := searchers[0]
	for _, other := range searchers[1:] {
		if compare(other.best.score, s.best.score) < 0 {
			s = other
		}
	}

	return s
}

func (s *searcher) snapshot() solution {
	return solution{plans: slices.Clone(s.plans), score: s.score(), rooms: s.rooming}
}

// evaluate sets the scores of sched, a schedule of s whose internal score is
// score: the values come from Evaluate, which counts the fixed interviews
// too, and the proofs from the bounds.
func (s *searcher) evaluate(sched *Schedule, score []int) {
	// The problem and the options are those of the instance, checked and
	// completed once: Evaluate would check them again at every schedule
	// told, the progress waiting on it.
	scores := scoresOf(s.in.p, s.in.o, sched)

	// The search's own criteria, when it has them, come before those of
	// the objectives (the continuous guests' returns, the required
	// candidates) and after them (the guests' returns), and have no score.
	own := 0
	for own < len(s.crit) && s.crit[own].own() {
		own++
	}

	for i, proven := range s.proven(score)[own : own+len(scores)] {
		scores[i].Proven = proven

		// The bound of a load, of a share, or of the time and the days of
		// the recruiters, holds while the objectives before it are at their
		// best, and is no bound otherwise: it proves, and is kept in.
		if bound, cr := s.bound[own+i], s.crit[own+i]; bound != 0 && cr.obj != MinRecruiterLoad && cr.obj != MaxFairShare &&
			cr.obj != MaxRecruiterFairShare && !countsUse(cr.obj) {
			// The bound is of what the search places, and the value
			// counts the interviews kept as well (see SearchOptions.Start):
			// what they add, the value less the search's own count, is
			// added to the bound, or a schedule that keeps them would beat
			// it.
			kept := 0
			if len(s.fixed) > 0 {
				kept = scores[i].Value
				if cr.obj.Maximised() {
					kept += score[own+i] // the maxima are counted downwards inside
				} else {
					kept -= score[own+i]
				}
			}

			scores[i].Bound = bound + kept
			if cr.obj.Maximised() {
				scores[i].Bound = -bound + kept
			}
		}
	}

	sched.Scores = scores
}

// schedule decodes the best solution, with the fixed interviews.
func (s *searcher) schedule() *Schedule {
	in := s.in
	sched := &Schedule{Step: in.g.step}
	held := make([]bool, len(in.p.Requests))
	possible := make([]bool, len(in.p.Requests))

	for o := range in.options {
		opt := &in.options[o]

		for _, r := range opt.requests {
			possible[r] = true
		}
	}

	for _, iv := range s.fixed {
		iv.Recruiters, iv.Requests = slices.Clone(iv.Recruiters), slices.Clone(iv.Requests)
		sched.Interviews = append(sched.Interviews, iv)

		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	for _, plan := range s.best.plans {
		for _, pl := range plan {
			sched.Interviews = append(sched.Interviews, s.interview(pl))

			for _, r := range in.options[pl.option].requests {
				held[r] = true
			}
		}
	}

	sortInterviews(sched.Interviews)
	s.showRooms(sched)

	for r := range held {
		if !held[r] {
			sched.Unscheduled = append(sched.Unscheduled, r)
		}

		if !held[r] && !possible[r] { // a fixed interview may hold what no option of the grid can
			sched.Impossible = append(sched.Impossible, r)

			if in.outOfReach(r) {
				sched.OutOfReach = append(sched.OutOfReach, r)
			} else if in.unhoused[r] {
				sched.NoRoom = append(sched.NoRoom, r)
			}
		}
	}

	s.absent(sched)

	return sched
}

// absent sets sched.Absent: the people with requests who are available at
// no time of the period.
func (s *searcher) absent(sched *Schedule) {
	in := s.in
	recruiters, candidates := map[int]bool{}, map[int]bool{}

	for r := range in.p.Requests {
		req := &in.p.Requests[r]
		for _, h := range in.p.people(r) {
			if !slices.Contains(in.availR[h], true) {
				recruiters[h] = true
			}
		}

		if !slices.Contains(in.availC[req.Candidate], true) && !s.pinned[req.Candidate] {
			candidates[req.Candidate] = true
		}
	}

	sched.Absent.Recruiters = slices.Sorted(maps.Keys(recruiters))
	sched.Absent.Candidates = slices.Sorted(maps.Keys(candidates))
}

// compare orders scores lexicographically (Ehrgott, 2005).
//
// References:
//
//   - Ehrgott, M. (2005). Multicriteria optimization (2nd ed.). Springer.
//     https://doi.org/10.1007/3-540-27659-9
func compare(a, b []int) int {
	return slices.Compare(a, b)
}

// bitset is a set of slots.
type bitset []uint64

func newBitset(n int) bitset {
	return make(bitset, (n+63)/64)
}

// free tells whether no slot of [from, to) is in the set. Word masks were
// tried: no faster, since interviews span few slots.
func (b bitset) free(from, to int) bool {
	for t := from; t < to; t++ {
		if b[t>>6]&(1<<(t&63)) != 0 {
			return false
		}
	}

	return true
}

// has tells whether slot t is in the set.
func (b bitset) has(t int) bool {
	return b[t>>6]&(1<<(t&63)) != 0
}

func (b bitset) set(from, to int, on bool) {
	for t := from; t < to; t++ {
		if on {
			b[t>>6] |= 1 << (t & 63)
		} else {
			b[t>>6] &^= 1 << (t & 63)
		}
	}
}

// next returns the first slot of the set in [from, to), or -1: the slots
// of a window visited word by word rather than one at a time.
func (b bitset) next(from, to int) int {
	for i := from >> 6; from < to && i <= (to-1)>>6; i++ {
		w := b[i]
		if i == from>>6 {
			w &= ^uint64(0) << (from & 63)
		}

		if w == 0 {
			continue
		}

		if u := i*64 + bits.TrailingZeros64(w); u < to {
			return u
		}

		return -1
	}

	return -1
}

// prev returns the last slot of the set in [from, to), or -1: next, from
// the other end.
func (b bitset) prev(from, to int) int {
	for i := (to - 1) >> 6; from < to && i >= from>>6; i-- {
		w := b[i]
		if i == (to-1)>>6 {
			w &= ^uint64(0) >> (63 - (to-1)&63)
		}

		if w == 0 {
			continue
		}

		if u := i*64 + 63 - bits.LeadingZeros64(w); u >= from {
			return u
		}

		return -1
	}

	return -1
}

// countIn returns the number of slots of the set in [from, to).
func (b bitset) countIn(from, to int) int {
	n := 0

	for i := from >> 6; from < to && i <= (to-1)>>6; i++ {
		w := b[i]
		if i == from>>6 {
			w &= ^uint64(0) << (from & 63)
		}

		if i == (to-1)>>6 {
			w &= ^uint64(0) >> (63 - (to-1)&63)
		}

		n += bits.OnesCount64(w)
	}

	return n
}

// boundsIn returns the first and last slots of the set in [from, to), or
// -1, -1.
func (b bitset) boundsIn(from, to int) (int, int) {
	first, last := -1, -1

	for i := from >> 6; from < to && i <= (to-1)>>6; i++ {
		w := b[i]
		if i == from>>6 {
			w &= ^uint64(0) << (from & 63)
		}

		if i == (to-1)>>6 {
			w &= ^uint64(0) >> (63 - (to-1)&63)
		}

		if w == 0 {
			continue
		}

		if first < 0 {
			first = i*64 + bits.TrailingZeros64(w)
		}

		last = i*64 + 63 - bits.LeadingZeros64(w)
	}

	return first, last
}

// errRetime is returned for a share of retimings that is not a share.
var errRetime = errors.New("planning: the share of the moves that re-time a day is between 0 and 1")

// errExact is returned for a share of exact re-timings that is not a share.
var errExact = errors.New("planning: the share of the moves that re-time a recruiter's day exactly is between 0 and 1")

// errKempe is returned for a share of Kempe exchanges that is not a share.
var errKempe = errors.New("planning: the share of the moves that exchange two times along a chain is between 0 and 1")

// errCutFrom is returned for a number of interviews to cut from that is
// neither nought nor two or more: a cut keeps one interview at least.
var errCutFrom = errors.New("planning: the interviews a candidate needs for a cut are 0, for no cuts, or at least 2")

// errNegative is returned for a negative number of moves, patience or
// number of searches.
var errNegative = errors.New("planning: the iterations, the patience and the workers cannot be negative")

// errNoStop is returned when nothing would stop the search.
var errNoStop = errors.New("planning: the search needs a deadline, a number of iterations or a patience")

// inOrder reports whether an interview of candidate c at slot t, lasting
// length slots, keeps the precedences against the candidates already
// planned. A candidate with no interviews constrains nobody: the order
// holds between the interviews that take place, so a precedence whose
// earlier candidate goes unplanned leaves the later one free. Which of the
// two was planned first does not matter, since each is checked against
// what is already there.
func (s *searcher) inOrder(c, t, length int) bool {
	if s.earlier == nil {
		return true
	}

	for _, b := range s.earlier[c] {
		if end := s.lastEnd(b); end >= 0 && end > t {
			return false
		}
	}

	for _, a := range s.later[c] {
		if start := s.firstStart(a); start >= 0 && start < t+length {
			return false
		}
	}

	return true
}

// firstStart returns the slot of the first interview of candidate c, fixed
// ones included, and those a retiming has put back ahead of the plans, or
// -1 when they have none. Only inOrder calls it, which returns before that
// when there are no precedences, so fixFirst is never nil here.
func (s *searcher) firstStart(c int) int {
	out := s.fixFirst[c]

	for _, plan := range [2][]placed{s.plans[c], s.ahead[c]} {
		for _, pl := range plan {
			if out < 0 || pl.start < out {
				out = pl.start
			}
		}
	}

	return out
}

// lastEnd returns the slot after the last interview of candidate c, fixed
// ones included, and those a retiming has put back ahead of the plans, or
// -1 when they have none.
func (s *searcher) lastEnd(c int) int {
	out := s.fixLast[c]

	for _, plan := range [2][]placed{s.plans[c], s.ahead[c]} {
		for _, pl := range plan {
			if end := pl.start + s.in.options[pl.option].length; end > out {
				out = end
			}
		}
	}

	return out
}

// overMost tells whether option o, held along with plan, the interviews of
// the same candidate placed so far, and the end kept (see
// bestPlacementBetween), would bring a recruiter past their most meetings
// (Recruiter.MaxMeetings), the others' included.
func (s *searcher) overMost(o int, plan []placed) bool {
	p := s.in.p

	for i, r := range s.in.options[o].requests {
		h := p.company(p.Requests[r].Recruiter) // the desks of a recruiter share their most (see desks)
		most := p.Recruiters[h].MaxMeetings

		if most == 0 {
			continue
		}

		n := s.withMeetings[h] + 1

		for _, q := range s.in.options[o].requests[:i] {
			if p.company(p.Requests[q].Recruiter) == h {
				n++
			}
		}

		for _, held := range [2][]placed{plan, s.anchor} {
			for _, pl := range held {
				for _, q := range s.in.options[pl.option].requests {
					if p.company(p.Requests[q].Recruiter) == h {
						n++
					}
				}
			}
		}

		if n > most {
			return true
		}
	}

	return false
}

// picked tells whether option o may not follow, while a plan is built, the
// interviews of cur, which hold the recruiters shared by choices of picked
// and the parts of mask (see picks): a recruiter for two choices, a twin
// choice before the twins it waits for (see pickFirst), or a recruiter past
// their most meetings (see overMost).
func (s *searcher) picked(o int, picked, mask uint64, cur []placed) bool {
	return s.picks[o]&picked != 0 || s.pickFirst[o]&^mask != 0 ||
		s.withMeetings != nil && !s.ignoreBusy && s.overMost(o, cur)
}

// choiceValue is what a placement of candidate c, summed up by n, counts
// on a criterion of the choices with scores or of the counts of meetings:
// MinShortfall, MinPreferences and MinRegret, and MaxEncounters.
func (s *searcher) choiceValue(cr criterion, c int, n *node) int {
	switch cr.obj {
	case MaxEncounters:
		return -n.faces
	case MinShortfall:
		return n.shortDelta
	case MinPreferences:
		return s.prefs.worst[c] + n.pref
	default:
		return s.regretValue(cr, c, n.pref)
	}
}

// shortfall returns the meetings missing to bring each recruiter to their
// minimum (see MinShortfall).
func (s *searcher) shortfall() int {
	short := 0

	for h, n := range s.withMeetings {
		short += max(0, s.in.p.Recruiters[h].MinMeetings-n)
	}

	return short
}
