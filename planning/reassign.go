package planning

import (
	"math/rand/v2"
	"slices"
	"time"
)

// reassignShare is the share of what the exchanges of choices leave (see
// drawnApart) that reassigns the interviews of a few recruiters at once
// (see reassign), when some can: about two in five of all the moves.
const reassignShare = 0.5

// reassignRows is the most candidates a reassignment takes, and
// reassignFree the most free times of each recruiter it offers them:
// drawn among more, so that one try stays cheap on a large problem.
const (
	reassignRows = 24
	reassignFree = 32
)

// reassignLimit bounds the costs given to the Hungarian method, far from
// where its sums would overflow.
const reassignLimit = 1 << 52

// holding is an interview a candidate holds by a choice, which reassign
// frees and gives again: the candidate, the interview, and its request.
type holding struct {
	c  int
	pl placed
	r  int
}

// opening is a recruiter at a time, for an interview of a given length: one
// of the places a reassignment offers.
type opening struct {
	h, start, length int
}

// reassign draws two to four recruiters, each with all their desks, and
// gives the interviews that candidates hold with them by their choices back
// to the same candidates,
// the best way at once: the Hungarian method (Kuhn, 1955) on the scores they
// give them. It tells whether it changed anything; the changes are in the
// log, for the caller to weigh or undo.
//
// An exchange (see swapChoices) moves two candidates; a better schedule may
// need three to move round, or ten, each where the next was — a cycle no
// exchange of two makes, since each would leave someone worse off on the
// way. Each candidate takes one of the interviews freed, or one at a time
// its recruiter has free, when the candidate is free then too: a candidate
// busy at the time of the interview they want may still have it. Each
// recruiter keeps as many meetings as before, which stand-ins see to,
// taking the openings nobody takes. The assignment is the best of these
// openings, then checked as a whole: a very large-scale neighbourhood
// searched exactly (Ahuja et al., 2002), within the local search — a
// matheuristic. An assignment as good as the one held may be taken, as the
// late acceptance takes a move that is not worse: the search moves along a
// plateau.
//
//   - Ahuja, R. K., Ergun, Ö., Orlin, J. B., & Punnen, A. P. (2002). A
//     survey of very large-scale neighborhood search techniques. Discrete
//     Applied Mathematics, 123(1–3), 75–102.
//     https://doi.org/10.1016/S0166-218X(01)00338-9
//   - Kuhn, H. W. (1955). The Hungarian method for the assignment problem.
//     Naval Research Logistics Quarterly, 2(1–2), 83–97.
//     https://doi.org/10.1002/nav.3800020109
func (s *searcher) reassign() bool {
	held := s.heldChoices()
	if len(held) < 2 {
		return false
	}

	recruiters := make([]int, 0, len(held))
	for h := range held {
		recruiters = append(recruiters, h)
	}

	slices.Sort(recruiters) // the draw, not the order of a map, decides
	s.rnd.Shuffle(len(recruiters), func(i, j int) { recruiters[i], recruiters[j] = recruiters[j], recruiters[i] })

	var holdings []holding
	for _, h := range recruiters[:min(len(recruiters), 2+s.rnd.IntN(3))] {
		holdings = append(holdings, held[h]...)
	}

	return s.reassignAmong(drawAtMost(s.rnd, s.reassignable(holdings), reassignRows))
}

// drawAtMost returns items, or most of them drawn with rnd when there are
// more, in the order drawn; nothing is drawn otherwise.
func drawAtMost[T any](rnd *rand.Rand, items []T, most int) []T {
	if len(items) <= most {
		return items
	}

	rnd.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })

	return items[:most]
}

// heldChoices returns, for each recruiter, the interviews candidates hold
// with them by a choice: for a recruiter at several desks, those of all
// their desks (see desks), which a reassignment draws together.
func (s *searcher) heldChoices() map[int][]holding {
	held := map[int][]holding{}

	for c, plan := range s.plans {
		for _, pl := range plan {
			if r, ok := s.choiceHeld(pl); ok {
				h := s.in.p.company(s.in.p.Requests[r].Recruiter)
				held[h] = append(held[h], holding{c, pl, r})
			}
		}
	}

	return held
}

// reassignAmong frees holdings and gives them back to their candidates, the
// best way, as reassign does: each takes one of the interviews freed or
// one at a time its recruiter has free, each recruiter keeping as many
// meetings as before. Only one interview of each candidate, and only those
// as long as the first, take part: the others stay as they were. It tells
// whether it changed anything; when not, nothing changed.
func (s *searcher) reassignAmong(holdings []holding) bool {
	holdings = s.reassignable(holdings)
	if len(holdings) < 3 { // two: an exchange (see swapChoices)
		return false
	}

	defer s.keepLastHeld(holdings)()

	mark := len(s.log)
	rest := make([][]placed, len(holdings)) // the other interviews of each candidate, which stay

	for i, hd := range holdings {
		rest[i] = slices.DeleteFunc(slices.Clone(s.plans[hd.c]), func(pl placed) bool { return pl == hd.pl })
		s.set(hd.c, rest[i])
	}

	openings, recruiters, quotas := s.reassignOpenings(holdings)
	options := make([][]int, len(holdings)) // [candidate][opening]: the option they would hold it with

	for i, hd := range holdings {
		options[i] = make([]int, len(openings))
		s.replace(hd.c, nil) // fits weighs a plan against the others'; and nothing to undo, it is put back below

		for j, st := range openings {
			options[i][j] = -1

			if o := s.optionAt(hd, st); o >= 0 && s.fit(hd.c, s.trialWith(rest[i], placed{o, st.start})) {
				options[i][j] = o
			}
		}

		s.replace(hd.c, rest[i])
	}

	cost, never := s.reassignCosts(holdings, options)

	columns, ok := reassignColumns(cost, never, openings, recruiters, quotas)
	if !ok {
		s.undoTo(mark)

		return false
	}

	changed := false

	for i, j := range columns {
		changed = changed || openings[j].start != holdings[i].pl.start || openings[j].h != s.in.p.Requests[holdings[i].r].Recruiter
	}

	if !changed {
		s.undoTo(mark)

		return false
	}

	for _, hd := range holdings {
		s.set(hd.c, nil)
	}

	for i, j := range columns { // each against those given theirs before
		plan := withPlaced(rest[i], placed{options[i][j], openings[j].start})
		if !s.fit(holdings[i].c, plan) {
			s.undoTo(mark)

			return false
		}

		s.set(holdings[i].c, plan)
	}

	return true
}

// keepLastHeld saves the last plans held of the candidates of holdings, and
// returns what puts them back: a reassignment empties their plans on the
// way, and would leave there a plan without the interview it frees, for
// eject or heldPlace to put back later. Its tries of each candidate are
// not in the log either: a reassignment undone later leaves the whole plan
// it undoes, as an exchange does.
func (s *searcher) keepLastHeld(holdings []holding) func() {
	kept := make([][]placed, len(holdings))
	for i, hd := range holdings {
		kept[i] = slices.Clone(s.lastHeld[hd.c])
	}

	return func() {
		for i, hd := range holdings {
			s.lastHeld[hd.c] = kept[i]
		}
	}
}

// reassignColumns gives the opening of each candidate of cost, the costs of
// each candidate in each opening (never for none), its rows the candidates:
// the best assignment in which stand-ins take, for each of recruiters, the
// quotas of its openings nobody is to take, so that it keeps its count of
// meetings. It tells whether there is one that gives nobody, stand-in or
// candidate, an opening they may not have.
func reassignColumns(cost [][]int, never int, openings []opening, recruiters, quotas []int) ([]int, bool) {
	rows := len(cost)

	for k, h := range recruiters { // in their order, not a map's: ties broken the same way for a seed
		for range quotas[k] {
			row := make([]int, len(openings))
			for j, st := range openings {
				if st.h != h {
					row[j] = never
				}
			}

			cost = append(cost, row)
		}
	}

	total, columns := assignmentOf(cost)
	if total >= never { // what costs never may not be: someone, a stand-in maybe, has an opening they may not have
		return nil, false
	}

	return columns[:rows], true
}

// reassignOpenings returns the openings a reassignment of holdings offers:
// those of the interviews freed, and times their recruiters have free, at which
// some of the candidates might meet them, apart from each other and from
// the interviews freed, and reassignFree of them at most, drawn; and, for
// each of the recruiters, in turn, how many of its openings nobody is to take.
func (s *searcher) reassignOpenings(holdings []holding) (openings []opening, recruiters, quotas []int) {
	length := s.in.options[holdings[0].pl.option].length
	held := map[int][]int{} // [recruiter]: the times of its interviews freed

	for _, hd := range holdings {
		h := s.in.p.Requests[hd.r].Recruiter
		if _, ok := held[h]; !ok {
			recruiters = append(recruiters, h)
		}

		held[h] = append(held[h], hd.pl.start)
	}

	quotas = make([]int, len(recruiters))

	for k, h := range recruiters {
		for _, t := range held[h] {
			openings = append(openings, opening{h, t, length})
		}

		free := drawAtMost(s.rnd, s.freeTimes(holdings, h, held[h], length), reassignFree)
		slices.Sort(free)

		for _, t := range free {
			openings = append(openings, opening{h, t, length})
		}

		quotas[k] = len(free)
	}

	return openings, recruiters, quotas
}

// freeTimes returns the times recruiter h has free for an interview of
// length, at which one of the candidates of holdings might meet them, in
// order, each apart from the others and from the times taken, those of its
// interviews freed, by the length, the recruiter's gap and the longest
// journey of these candidates: two candidates given two of them never meet
// h at once, nor too close for the gap or a journey. The times are taken in
// an order drawn, so that on a grid finer than the length all of them have
// their chance.
func (s *searcher) freeTimes(holdings []holding, h int, taken []int, length int) []int {
	var starts []int

	reach := int(s.in.p.Recruiters[h].MinGap / time.Minute)
	journey := 0

	for _, hd := range holdings {
		if s.in.travel {
			journey = max(journey, int(s.in.trips.longest[hd.c]/time.Minute))
		}

		r := s.alternativeOf(hd.c, hd.r, h)
		if r < 0 || s.alone[r] < 0 || s.in.options[s.alone[r]].length != length {
			continue
		}

		for _, t := range s.in.options[s.alone[r]].starts {
			if s.free(s.alone[r], t) {
				starts = append(starts, t)
			}
		}
	}

	reach += journey

	slices.Sort(starts)
	starts = slices.Compact(starts)
	s.rnd.Shuffle(len(starts), func(i, j int) { starts[i], starts[j] = starts[j], starts[i] })

	minute := s.in.minute
	apart := func(t int, times []int) bool {
		return !slices.ContainsFunc(times, func(u int) bool {
			return s.endMinutes(u, length)+reach > minute[t] && s.endMinutes(t, length)+reach > minute[u]
		})
	}

	var free []int

	for _, t := range starts {
		if apart(t, taken) && apart(t, free) {
			free = append(free, t)
		}
	}

	slices.Sort(free)

	return free
}

// optionAt returns the option with which the candidate of hd would hold
// opening st: the alternative of the same choice with its recruiter, alone,
// as long, at that time; -1 for none.
func (s *searcher) optionAt(hd holding, st opening) int {
	r := s.alternativeOf(hd.c, hd.r, st.h)
	if r < 0 || s.alone[r] < 0 {
		return -1
	}

	o := s.alone[r]
	if opt := &s.in.options[o]; opt.length != st.length || !slices.Contains(opt.starts, st.start) {
		return -1
	}

	return o
}

// reassignable keeps of holdings one for each candidate, and those as long
// as the first: an interview given to another takes the time it had.
func (s *searcher) reassignable(holdings []holding) []holding {
	if len(holdings) == 0 {
		return nil
	}

	length := s.in.options[holdings[0].pl.option].length
	seen := map[int]bool{}
	out := make([]holding, 0, len(holdings))

	for _, hd := range holdings {
		if !seen[hd.c] && s.in.options[hd.pl.option].length == length {
			seen[hd.c] = true
			out = append(out, hd)
		}
	}

	return out
}

// reassignCosts is what each candidate of holdings holding each opening would
// cost, options[i][j] the option candidate i would hold opening j with, -1 for
// none: the score they give it; or, when the regret comes before the sum of
// the scores, their regret first, weighed so that one candidate more at a
// regret outweighs any number fewer at all the regrets below it — the
// lexicographic minimax of MinRegret, exactly, as long as the weights stay
// below reassignLimit, the square of the regret past it — then the score.
// A candidate and an opening that may not go together cost never, more than
// any one cost of each candidate together.
func (s *searcher) reassignCosts(holdings []holding, options [][]int) (cost [][]int, never int) {
	n := len(holdings)
	score := make([][]int, n)
	regret := make([][]int, n)
	levels := map[int]bool{}

	for i, hd := range holdings {
		score[i], regret[i] = make([]int, len(options[i])), make([]int, len(options[i]))

		for j, o := range options[i] {
			if o < 0 {
				continue
			}

			for _, r := range s.in.options[o].requests {
				score[i][j] += s.in.p.Requests[r].Score
			}

			if s.regretFirst {
				regret[i][j] = s.regretHolding(hd.c, o)
				levels[regret[i][j]] = true
			}
		}
	}

	weight := s.regretWeights(levels, n)
	scores := MaxScore*n + 1 // above any sum of the scores of the candidates

	cost = make([][]int, n)
	most := 0

	for i := range cost {
		cost[i] = make([]int, len(options[i]))

		for j, o := range options[i] {
			if o >= 0 {
				cost[i][j] = weight[regret[i][j]]*scores + score[i][j]
				most = max(most, cost[i][j])
			}
		}
	}

	never = most*n + 1

	for i := range cost {
		for j, o := range options[i] {
			if o < 0 {
				cost[i][j] = never
			}
		}
	}

	return cost, never
}

// regretWeights weighs the regrets of levels for the n candidates of a
// reassignment: nought for the least, then each n+1 times the one below,
// so that one candidate outweighs n at any lower level; the square when
// that would reach reassignLimit.
func (s *searcher) regretWeights(levels map[int]bool, n int) map[int]int {
	sorted := make([]int, 0, len(levels))
	for r := range levels {
		sorted = append(sorted, r)
	}

	slices.Sort(sorted)

	weight := make(map[int]int, len(sorted))
	scores := MaxScore*n + 1
	w := 0

	for _, r := range sorted {
		weight[r] = w

		switch {
		case w == 0:
			w = 1
		case w > reassignLimit/(n+1)/scores/(n+1):
			for _, r := range sorted {
				weight[r] = r * r
			}

			return weight
		default:
			w *= n + 1
		}
	}

	return weight
}

// regretHolding is the regret candidate c would have holding option o, the
// rest of their plan as it is.
func (s *searcher) regretHolding(c, o int) int {
	gain := s.prefGain[o]
	for _, pl := range s.plans[c] {
		gain += s.prefGain[pl.option]
	}

	return s.prefs.worst[c] + gain - s.prefs.best[c]
}

// trialWith is withPlaced in a buffer of the searcher, for a plan that is
// only tried (see fit), never kept: the buffer is the next one's.
func (s *searcher) trialWith(plan []placed, pl placed) []placed {
	i := 0
	for i < len(plan) && plan[i].start <= pl.start {
		i++
	}

	s.trial = append(s.trial[:0], plan[:i]...)
	s.trial = append(s.trial, pl)
	s.trial = append(s.trial, plan[i:]...)

	return s.trial
}

// withPlaced returns plan with pl, in the order of time.
func withPlaced(plan []placed, pl placed) []placed {
	out := append(slices.Clone(plan), pl)
	slices.SortFunc(out, func(x, y placed) int { return x.start - y.start })

	return out
}
