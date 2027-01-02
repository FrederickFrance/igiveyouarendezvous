package planning

import (
	"math/bits"
	"slices"
	"sync"
)

// leastWork bounds what leastUse tabulates over all the candidates, plans
// times interviews times people: a fraction of a second. The candidates
// past it are left out, which only loosens the bounds.
const leastWork = 1 << 26

// leastUse is the least that the schedules holding what the criteria before
// one hold at their bounds take of everybody (see heldBefore).
type leastUse struct {
	slots      []int      // [recruiter]: the slots they are busy, the interviews kept as they are included
	groups     []loadTask // the slots that one of several recruiters has to give, on top of those
	own        []int      // [candidate]: the slots they are in interviews
	interviews int        // the interviews the search places
}

// useBounds sets in b, the bounds of the criteria so far, those that count
// the time, the days or the runs of the recruiters, and the interviews: a
// recruiter is there at least as long as the interviews they must hold
// last, on as many days as these take, and through the lunch break when
// they do not fit on one side of it; the hours somebody prefers hold only so
// many of them (see wishBound). What they must hold is what the
// criteria before hold when they are at their bounds, which is all that
// proven asks of a bound: like those of the loads, these prove and are kept
// out of Score.Bound (see evaluate).
func (s *searcher) useBounds(b []int) {
	for i, cr := range s.crit {
		if cr.own() || !countsUse(cr.obj) {
			continue
		}

		most, sure := s.heldBefore(b, i)

		switch cr.obj {
		case MinUnpreferredHours:
			b[i] = s.wishBound(most, sure)
		case MinUncovered:
			b[i] = s.coverBound(most, sure)
		case MinBusiestDays:
			b[i] = s.busiestBound(s.leastUse(most, sure))
		default:
			b[i] = s.useValue(cr.obj, s.leastUse(most, sure))
		}
	}
}

// countsUse tells whether useBounds has a bound for obj.
func countsUse(obj Objective) bool {
	switch obj {
	case MinInterviews, MinRecruiterSpan, MinRecruiters, MinRecruiterHalfDays, MinRecruiterPlaces,
		MinRecruiterVisits, MinRecruiterBreaks, MinDayEnds, MinSpan, MinUnpreferredHours, MinUncovered, MinBusiestDays:
		return true
	default:
		return false
	}
}

// useValue is the value of obj, in the units of the score, that no schedule
// goes under when it takes of everybody what use says at least.
func (s *searcher) useValue(obj Objective, use leastUse) int {
	total := 0

	switch obj {
	case MinInterviews:
		return use.interviews
	case MinRecruiterSpan:
		for _, g := range use.groups {
			total += g.units // whoever of the group gives them is there meanwhile
		}

		for h, n := range use.slots {
			total += s.leastSpan(h, n)
		}
	case MinRecruiters, MinRecruiterPlaces:
		total = s.apartGroups(use)

		for h, n := range use.slots {
			total += piecesFor(n, s.dayPieces(h))
		}
	case MinRecruiterVisits:
		total = s.apartGroups(use)

		for h, n := range use.slots {
			total += piecesFor(n, s.runPieces(h))
		}
	case MinRecruiterBreaks:
		if s.days > 1 {
			return 0 // the runs of two days have no break between them
		}

		for h, n := range use.slots {
			total += max(0, piecesFor(n, s.runPieces(h))-1)
		}
	case MinRecruiterHalfDays:
		for h, n := range use.slots {
			pieces, outside := s.halfPieces(h)
			total += piecesFor(n-outside, pieces)
		}
	case MinDayEnds:
		if s.days > 1 {
			return 0 // the last interviews may leave any day early
		}

		for h, n := range use.slots {
			total = max(total, s.earliestEnd(n, func(t int) bool { return s.mayBeBusy(h, t) }))
		}

		for c, n := range use.own {
			total = max(total, s.earliestEnd(n, func(t int) bool { return s.in.availC[c][t] && s.in.session[t] >= 0 }))
		}
	case MinSpan:
		for h, n := range use.slots {
			total = max(total, s.shortestWindow(n, func(t int) bool { return s.mayBeBusy(h, t) }))
		}

		for c, n := range use.own {
			total = max(total, s.shortestWindow(n, func(t int) bool { return s.in.availC[c][t] && s.in.session[t] >= 0 }))
		}
	default:
	}

	return total
}

// mayBeBusy tells whether recruiter h may be in an interview in slot t: one
// the search places, within their times and the hours of the day, or one
// kept as it is, wherever it is.
func (s *searcher) mayBeBusy(h, t int) bool {
	if s.in.availR[h][t] && s.in.session[t] >= 0 {
		return true
	}

	return len(s.fixedBusy) > 0 && s.fixedBusy[h].has(t)
}

// apartGroups counts the groups of recruiters of whom one at least must
// come and none does otherwise, no two of them having somebody in common:
// as many recruiters more.
func (s *searcher) apartGroups(use leastUse) int {
	n := 0
	taken := make([]bool, len(use.slots))

	for _, g := range use.groups {
		if g.units == 0 || slices.ContainsFunc(g.on, func(h int) bool { return use.slots[h] > 0 || taken[h] }) {
			continue
		}

		for _, h := range g.on {
			taken[h] = true
		}

		n++
	}

	return n
}

// piecesFor returns the fewest pieces of time, of those many slots each,
// that hold n slots: the longest first. All of them when they do not.
func piecesFor(n int, pieces []int) int {
	pieces = slices.Clone(pieces)
	slices.SortFunc(pieces, func(a, b int) int { return b - a })

	k := 0
	for ; n > 0 && k < len(pieces) && pieces[k] > 0; k++ {
		n -= pieces[k]
	}

	return k
}

// dayPieces returns the slots recruiter h may be busy on each day.
func (s *searcher) dayPieces(h int) []int {
	pieces := make([]int, s.days)

	for t := range s.in.day {
		if s.mayBeBusy(h, t) {
			pieces[s.in.day[t]]++
		}
	}

	return pieces
}

// runPieces returns the lengths of the runs of slots, day by day, that
// recruiter h may be busy without a break: the lunch break ends one, and so
// does a time they are away.
func (s *searcher) runPieces(h int) []int {
	var pieces []int

	open := false

	for t := range s.in.day {
		switch may := s.mayBeBusy(h, t); {
		case !may:
			open = false
		case open && s.in.day[t] == s.in.day[t-1]:
			pieces[len(pieces)-1]++
		default:
			pieces = append(pieces, 1)
			open = true
		}
	}

	return pieces
}

// halfPieces returns the slots recruiter h may be busy in each half-day, a
// slot of both counted in both, and those of neither, which count for no
// half-day (see refresh).
func (s *searcher) halfPieces(h int) (pieces []int, outside int) {
	pieces = make([]int, 2*s.days)

	for t := range s.in.day {
		if !s.mayBeBusy(h, t) {
			continue
		}

		at, d := t%s.perDay, s.in.day[t]
		morning, afternoon := at < s.halves[0], at >= s.halves[1]

		if morning {
			pieces[2*d]++
		}

		if afternoon {
			pieces[2*d+1]++
		}

		if !morning && !afternoon {
			outside++
		}
	}

	return pieces, outside
}

// leastSpan returns the fewest slots recruiter h spends from their first
// interview to the end of the last, day by day, when they are busy n slots:
// what they are busy and, on a day whose interviews do not fit on one side
// of a break, the break.
func (s *searcher) leastSpan(h, n int) int {
	if n == 0 {
		return 0
	}

	// span[d][k]: the shortest stretch of day d with k slots they may be
	// busy, for k from 0.
	var span [][]int

	work := 0

	for d := range s.days {
		var at []int

		for t := d * s.perDay; t < (d+1)*s.perDay; t++ {
			if s.mayBeBusy(h, t) {
				at = append(at, t)
			}
		}

		shortest := make([]int, min(n, len(at))+1)
		for k := 1; k < len(shortest); k++ {
			shortest[k] = s.perDay

			for i := 0; i+k <= len(at); i++ {
				shortest[k] = min(shortest[k], at[i+k-1]-at[i]+1)
			}
		}

		work += len(shortest) * n
		span = append(span, shortest)
	}

	if work > leastWork>>6 {
		return n
	}

	// least[k]: the least time of the days so far, k slots busy in all.
	const none = 1 << 30

	least := make([]int, n+1)
	for k := 1; k <= n; k++ {
		least[k] = none
	}

	for _, day := range span {
		for k := n; k > 0; k-- {
			for x := 1; x < len(day) && x <= k; x++ {
				least[k] = min(least[k], least[k-x]+day[x])
			}
		}
	}

	if least[n] >= none {
		return n // they cannot be busy that long: no schedule is there to bound
	}

	return least[n]
}

// earliestEnd returns the earliest time, in minutes of the day, by which n
// of the slots that may tells have passed: nought for none.
func (s *searcher) earliestEnd(n int, may func(t int) bool) int {
	for t := 0; n > 0 && t < len(s.in.day); t++ {
		if !may(t) {
			continue
		}

		n--

		if n == 0 {
			return s.clockEnd(t, 1)
		}
	}

	return 0
}

// shortestWindow returns the shortest time, in minutes, from the start of a
// slot that may tells to the end of one, with n of them between the two:
// nought for none.
func (s *searcher) shortestWindow(n int, may func(t int) bool) int {
	if n == 0 {
		return 0
	}

	var at []int

	for t := range s.in.day {
		if may(t) {
			at = append(at, t)
		}
	}

	best := 0

	for i := 0; i+n <= len(at); i++ {
		if w := s.endMinutes(at[i+n-1], 1) - s.in.minute[at[i]]; best == 0 || w < best {
			best = w
		}
	}

	return best
}

// useCache keeps what leastUse works out for the searchers of an instance,
// which all ask the same.
type useCache struct {
	mu   sync.Mutex
	uses map[useKey]leastUse
}

// useKey names one of them: whether every candidate has the most meetings
// they can, how many candidates are held for sure — each criterion adds to
// those of the one before — and whether interviews are kept as they are,
// which apply tells after newSearcher has asked once.
type useKey struct {
	most, applied bool
	sure          int
}

// leastUse returns what the schedules take at least of everybody when they
// hold the candidates sure and, with most, every candidate as many meetings
// as a plan of theirs can hold (see heldBefore).
func (s *searcher) leastUse(most bool, sure []bool) leastUse {
	key := useKey{most: most, sure: count(sure), applied: len(s.fixed) > 0}

	c := &s.in.uses

	c.mu.Lock()
	defer c.mu.Unlock()

	if use, ok := c.uses[key]; ok {
		return use
	}

	use := s.workOutUse(most, sure)

	if c.uses == nil {
		c.uses = map[useKey]leastUse{}
	}

	c.uses[key] = use

	return use
}

func (s *searcher) workOutUse(most bool, sure []bool) leastUse {
	use := leastUse{slots: make([]int, len(s.busy)), own: make([]int, len(s.needMask))}
	seated := make([]int, len(s.busy)) // [recruiter]: the slots of the candidates they receive several at once

	// What the interviews kept take, but off the grid: half an hour there
	// takes two slots of an hour, which are no least (see lost).
	if s.fixedBusy != nil && !s.offGrid {
		for h := range use.slots {
			use.slots[h] = s.fixedBusy[h].count()
		}
	}

	work := 0

	for c, need := range s.needMask {
		if s.possible[c]&need != need || !most && !sure[c] {
			continue // nothing says the candidate is met
		}

		people, groups := s.sharers(c)

		k := bits.OnesCount64(s.fullMask[c])
		if work += (1 << min(k, maxFewest)) * len(s.optionsOf[c]) * (len(people) + len(groups) + 2); work > leastWork {
			break
		}

		// Beside the recruiters and the groups, the candidate's own time
		// and their interviews (see leastTimes).
		least, ok := s.leastTimes(c, most, people, groups, true)
		if !ok {
			continue
		}

		use.own[c] = least[len(least)-2]
		use.interviews += least[len(least)-1]

		own := map[int]int{}

		for i, h := range people {
			own[h] = least[i]

			if s.in.p.sits(h) {
				seated[h] += least[i]
			} else {
				use.slots[h] += least[i]
			}
		}

		for i, group := range groups {
			units := least[len(people)+i]
			for _, h := range group {
				units -= own[h]
			}

			if units > 0 {
				use.groups = append(use.groups, loadTask{units: units, on: group})
			}
		}
	}

	for h, slots := range seated {
		if seats := s.in.p.Recruiters[h].Capacity; slots > 0 && seats > 0 {
			use.slots[h] = max(use.slots[h], (slots+seats-1)/seats)
		}
	}

	return use
}
