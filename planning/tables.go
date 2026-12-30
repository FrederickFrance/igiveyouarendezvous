package planning

import (
	"fmt"
	"slices"
)

// This file holds what the sittings of a recruiter who receives several
// candidates at once (see Recruiter.Capacity) are besides their capacity:
// the seats a candidate takes, the fewest a sitting is held with, those who
// never sit together, and the pairs who met (see MaxEncounters).

// seatsTaken returns the seats candidate c takes in a sitting: one, or
// Candidate.Seats.
func (p *Problem) seatsTaken(c int) int { return max(1, p.Candidates[c].Seats) }

// seatedText tells how many are seated: candidates, or seats when some of
// them take several.
func (p *Problem) seatedText(n int) string {
	if slices.ContainsFunc(p.Candidates, func(c Candidate) bool { return c.Seats > 1 }) {
		return fmt.Sprintf("candidates of %d seats", n)
	}

	return fmt.Sprintf("%d candidates", n)
}

// checkTables verifies the fewest seats of the recruiters, the seats of the
// candidates, and the groups kept apart.
func (p *Problem) checkTables() error {
	for h := range p.Recruiters {
		r := &p.Recruiters[h]

		switch {
		case r.MinCapacity < 0:
			return fmt.Errorf("planning: recruiter %s: negative fewest seats", r.Name)
		case r.MinCapacity > max(1, r.Capacity):
			return fmt.Errorf("planning: recruiter %s: a sitting of %d seats at least, and of %d at most", r.Name, r.MinCapacity, max(1, r.Capacity))
		}
	}

	for i := range p.Requests {
		if r := &p.Requests[i]; r.Team > 0 && p.Recruiters[r.Recruiter].MinCapacity > 1 {
			return fmt.Errorf("planning: recruiter %s: a fewest number of seats, and a team: the sittings of a team have none",
				p.Recruiters[r.Recruiter].Name)
		}
	}

	for c := range p.Candidates {
		if p.Candidates[c].Seats < 0 {
			return fmt.Errorf("planning: candidate %s: negative seats", p.Candidates[c].Name)
		}
	}

	for _, group := range p.Apart {
		if len(group) < 2 {
			return fmt.Errorf("planning: candidates apart: two at least, not %d", len(group))
		}

		for i, c := range group {
			switch {
			case c < 0 || c >= len(p.Candidates):
				return fmt.Errorf("planning: candidates apart: unknown candidate %d", c)
			case slices.Contains(group[:i], c):
				return fmt.Errorf("planning: candidates apart: %s is given twice", p.Candidates[c].Name)
			}
		}
	}

	return nil
}

// apartOf returns, for each candidate, those they never sit with (see
// Problem.Apart); nil without any.
func (p *Problem) apartOf() [][]int32 {
	if len(p.Apart) == 0 {
		return nil
	}

	of := make([][]int32, len(p.Candidates))

	for _, group := range p.Apart {
		for _, a := range group {
			for _, b := range group {
				if a != b && !slices.Contains(of[a], int32(b)) { //nolint:gosec // fewer candidates than an int32 holds
					of[a] = append(of[a], int32(b)) //nolint:gosec // as above
				}
			}
		}
	}

	return of
}

// tablesOf returns the sittings of recruiter h in the schedule: the
// interviews that start together, in the order of the first of each.
func tablesOf(p *Problem, h int, ivs []Interview) [][]Interview {
	if !p.sits(h) {
		return nil
	}

	at := map[Interval]int{}

	var out [][]Interview

	for _, iv := range ivs {
		if !slices.Contains(iv.Recruiters, h) {
			continue
		}

		when := Interval{iv.Start, iv.End}

		k, ok := at[when]
		if !ok {
			k = len(out)
			at[when] = k
			out = append(out, nil)
		}

		out[k] = append(out[k], iv)
	}

	return out
}

// checkTablesHeld verifies the sittings of the schedule: held with the
// fewest seats their recruiter asks for, and without two candidates to keep
// apart. A sitting that holds an interview kept as it is (see
// Interview.Fixed) was announced: it is held however few came.
func checkTablesHeld(p *Problem, s *Schedule) error {
	apart := p.apartOf()

	for h := range p.Recruiters {
		for _, table := range tablesOf(p, h, s.Interviews) {
			seated, kept := 0, false

			for i, iv := range table {
				seated += p.seatsTaken(iv.Candidate)
				kept = kept || iv.Fixed

				for _, other := range table[:i] {
					if len(apart) > 0 && slices.Contains(apart[iv.Candidate], int32(other.Candidate)) { //nolint:gosec // fewer candidates than an int32 holds
						return fmt.Errorf("%s receives %s and %s together, who are to be kept apart",
							p.Recruiters[h].Name, p.Candidates[other.Candidate].Name, p.Candidates[iv.Candidate].Name)
					}
				}
			}

			if least := p.Recruiters[h].MinCapacity; seated < least && !kept {
				return fmt.Errorf("%s holds a sitting at %s with %d of the %d seats it takes at least",
					p.Recruiters[h].Name, Clock(table[0].Start), seated, least)
			}
		}
	}

	return nil
}

// encounters counts the pairs of candidates who are in one sitting at least
// together (see MaxEncounters).
func encounters(p *Problem, s *Schedule) int {
	met := map[[2]int]bool{}

	for h := range p.Recruiters {
		for _, table := range tablesOf(p, h, s.Interviews) {
			for i, a := range table {
				for _, b := range table[:i] {
					met[[2]int{min(a.Candidate, b.Candidate), max(a.Candidate, b.Candidate)}] = true
				}
			}
		}
	}

	return len(met)
}

// indexTables sets what the sittings count: the seats each candidate takes,
// those kept apart, and the pairs who met when they are an objective.
func (s *searcher) indexTables() {
	p := s.in.p

	s.takes = make([]int, len(p.Candidates))
	for c := range s.takes {
		s.takes[c] = p.seatsTaken(c)
	}

	s.apart = p.apartOf()

	for h := range p.Recruiters {
		if n := p.Recruiters[h].MinCapacity; n > 1 {
			s.leastSeats = max(s.leastSeats, n)
		}
	}

	if s.encountersAt >= 0 {
		n := len(p.Candidates)
		s.met = make([]int16, n*(n-1)/2)
	}
}

// pairOf is the index of a pair of candidates in met.
func pairOf(a, b int) int {
	if a < b {
		a, b = b, a
	}

	return a*(a-1)/2 + b
}

// join takes candidate c into a sitting with who is there, or out of it:
// the seats, the pairs who met, and whether the sitting is short of its
// fewest seats (see Recruiter.MinCapacity).
func (s *searcher) join(h int, st *sitting, c int, in bool) {
	least := s.in.p.Recruiters[h].MinCapacity
	short := func() bool { return !st.kept && st.seats > 0 && st.seats < least }

	if short() {
		s.short--
	}

	if in {
		st.seats += s.takes[c]
	} else {
		st.seats -= s.takes[c]
		st.who = slices.DeleteFunc(st.who, func(b int32) bool { return int(b) == c })
	}

	if s.met != nil {
		for _, b := range st.who {
			k := pairOf(c, int(b))

			switch {
			case in:
				if s.met[k] == 0 {
					s.pairs++
				}

				s.met[k]++
			default:
				s.met[k]--

				if s.met[k] == 0 {
					s.pairs--
				}
			}
		}
	}

	if in {
		st.who = append(st.who, int32(c)) //nolint:gosec // fewer candidates than an int32 holds
	}

	if short() {
		s.short++
	}
}

// barredFrom tells whether candidate c cannot sit with those of a sitting:
// too many seats with theirs, of seats in all, or somebody they are kept
// apart from.
func (s *searcher) barredFrom(st *sitting, c, seats int) bool {
	if st.seats+s.takes[c] > seats {
		return true
	}

	return slices.ContainsFunc(st.who, func(b int32) bool { return s.keptApart(c, int(b)) })
}

// keptApart tells whether two candidates never sit together (see
// Problem.Apart).
func (s *searcher) keptApart(a, b int) bool {
	return len(s.apart) > 0 && slices.Contains(s.apart[a], int32(b)) //nolint:gosec // fewer candidates than an int32 holds
}

// newFaces counts those of the sitting of option o at slot t whom its
// candidate has not met yet.
func (s *searcher) newFaces(o, t int) int {
	opt := &s.in.options[o]

	for _, h := range opt.recruiters {
		if !s.sits(h) {
			continue
		}

		n := 0

		for _, b := range s.sit[h][t].who {
			if int(b) != opt.candidate && s.met[pairOf(opt.candidate, int(b))] == 0 {
				n++
			}
		}

		return n // the members of a team sit with the same candidates
	}

	return 0
}

// dissolve takes the candidates of the sittings short of their fewest
// seats out of the schedule, whole plans, until no sitting is, and then
// tries each of them again where no new sitting opens: at a table that is
// held already, or with somebody else. It tells whether it changed
// anything.
func (s *searcher) dissolve() bool {
	if s.short == 0 {
		return false
	}

	var out []int

	for s.short > 0 {
		before := len(out)

		for c, plan := range s.plans {
			if len(plan) > 0 && s.inShortSitting(plan) {
				s.set(c, nil)

				out = append(out, c)
			}
		}

		if len(out) == before {
			return before > 0 // nobody the search may move: not met with
		}
	}

	s.joining = true

	for _, c := range out {
		if plan := s.bestPlacement(c); plan != nil {
			s.set(c, plan)
		}
	}

	s.joining = false

	return true
}

// table is the sittings of a recruiter with the candidates of a track.
type table struct {
	recruiter int
	track     int32
}

// fill has the candidates of pool, placed next one after the other, fill a
// sitting before they open another: while one is short of its fewest seats
// no other opens, and one only opens where enough of them could come. A
// sitting nobody can open alone is so opened by a party of them; those who
// fit nowhere meanwhile are left for the next time. It holds until filling
// is false again.
func (s *searcher) fill(pool []int) {
	s.filling = true

	if s.canFill == nil {
		s.canFill = map[table]bitset{}
	}

	clear(s.canFill)

	seats := map[table][]int{} // [slot]: those the candidates who may come there would take

	for _, c := range pool {
		if len(s.plans[c]) > 0 || s.possible[c] == 0 {
			continue
		}

		for _, o := range s.optionsOf[c] {
			for _, h := range s.in.options[o].recruiters {
				if s.in.p.Recruiters[h].MinCapacity <= 1 {
					continue
				}

				k := table{h, s.track[c]}
				if seats[k] == nil {
					seats[k] = make([]int, s.in.g.slots)
				}

				for _, t := range s.in.options[o].starts {
					seats[k][t] += s.takes[c]
				}
			}
		}
	}

	for k, n := range seats {
		at := newBitset(s.in.g.slots)

		for t := range n {
			if n[t] >= s.in.p.Recruiters[k.recruiter].MinCapacity {
				at.set(t, t+1, true)
			}
		}

		s.canFill[k] = at
	}
}

// mayOpen tells whether candidate c may open a sitting of recruiter h at
// slot t that they do not fill alone: never while joining, and while
// filling, when no other waits for its guests and enough of them could
// come to this one.
func (s *searcher) mayOpen(h, t, c int) bool {
	if s.joining || s.short > 0 {
		return false
	}

	at := s.canFill[table{h, s.track[c]}]

	return at != nil && at.has(t)
}

// openOne places the candidates of pool in a sitting that is not held yet,
// or in one of each when they go to several, until it is held: those the
// move has taken out of their sittings would otherwise go back to them, and
// two sittings filled to the last seat would leave the few candidates
// besides without one, where three hold everybody.
//
// It returns those of pool who have no place yet.
func (s *searcher) openOne(pool []int) []int {
	s.opening = true

	for _, c := range pool {
		if len(s.plans[c]) > 0 {
			continue
		}

		if plan := s.bestPlacement(c); plan != nil {
			s.set(c, plan)

			if s.short == 0 {
				break
			}
		}
	}

	s.opening = false

	return slices.DeleteFunc(pool, func(c int) bool { return len(s.plans[c]) > 0 })
}

// borrow takes out of the sittings that are held without them candidates of
// the track of c, drawn at random, until those of pool and they could hold
// one more, and returns pool with them.
func (s *searcher) borrow(pool []int, c int) []int {
	seats := 0

	for _, b := range pool {
		if s.track[b] == s.track[c] {
			seats += s.takes[b]
		}
	}

	for _, b := range s.rnd.Perm(len(s.plans)) {
		if seats >= s.leastSeats {
			break
		}

		if len(s.plans[b]) > 0 && s.track[b] == s.track[c] && s.canLeave(b) {
			s.set(b, nil)

			pool = append(pool, b)
			seats += s.takes[b]
		}
	}

	return pool
}

// canLeave tells whether the sittings of candidate c, one at least, are all
// held without them, or left by everybody: one that nobody is in any more is
// no sitting short of its fewest seats.
func (s *searcher) canLeave(c int) bool {
	sat := false

	for _, pl := range s.plans[c] {
		for _, h := range s.in.options[pl.option].recruiters {
			if !s.sits(h) {
				continue
			}

			sat = true

			st := &s.sit[h][pl.start]
			if left := st.seats - s.takes[c]; !st.kept && left > 0 && left < s.in.p.Recruiters[h].MinCapacity {
				return false
			}
		}
	}

	return sat
}

// party returns some of the idle candidates, enough to fill sittings: those
// of the track of the first of them, who sit together, then the others, as
// many as two of the largest sittings seat at least.
func (s *searcher) party(idle []int) []int {
	if len(idle) == 0 {
		return nil
	}

	track := s.track[idle[0]]

	slices.SortStableFunc(idle, func(a, b int) int {
		switch together := s.track[a] == track; {
		case together == (s.track[b] == track):
			return 0
		case together:
			return -1
		default:
			return 1
		}
	})

	return idle[:min(len(idle), 2*s.leastSeats+5)]
}

// openTables places the candidates of order who have no interview where
// they could not be alone, in sittings that take several to be held (see
// fill): placing them one after the other opens none of these, each being
// short of its fewest seats with the first who comes. It goes over them
// again as long as it places somebody, and a few times more, another one
// opening the first sitting.
func (s *searcher) openTables(order []int) {
	if s.leastSeats <= 1 || !s.fair() {
		return
	}

	var idle []int

	for try := 0; try < 4; try++ {
		idle = idle[:0]

		for _, c := range order {
			if len(s.plans[c]) == 0 && s.possible[c] != 0 {
				idle = append(idle, c)
			}
		}

		if len(idle) == 0 {
			return
		}

		first := try * len(idle) / 4
		idle = slices.Concat(idle[first:], idle[:first])

		if s.seatParty(idle) {
			try = -1
		}
	}
}

// seatParty places the candidates of idle, a sitting filled before another
// opens, and tells whether it placed one of them.
func (s *searcher) seatParty(idle []int) bool {
	s.fill(idle)

	for _, c := range idle {
		if plan := s.firstPlacement(c); plan != nil {
			s.set(c, plan)

			if !s.fairButTables() {
				s.set(c, nil)
			}
		}
	}

	s.filling = false
	s.dissolve()

	// Those who came to a sitting that was not held were tried elsewhere,
	// where they may break another rule.
	for _, c := range slices.Backward(idle) {
		if s.fair() {
			break
		}

		s.set(c, nil)
	}

	return slices.ContainsFunc(idle, func(c int) bool { return len(s.plans[c]) > 0 })
}

// dropShortSittings takes out of the plans kept from a start schedule those
// of the sittings that are short of their fewest seats now, a guest having
// left, say, and tells why; the other sittings stay as they are.
func (p *prepared) dropShortSittings(s *searcher, candidates []int) {
	for s.short > 0 {
		var out []int

		for _, c := range candidates {
			if len(s.plans[c]) > 0 && s.inShortSitting(s.plans[c]) {
				out = append(out, c)
			}
		}

		if len(out) == 0 {
			return
		}

		for _, c := range out {
			for _, pl := range s.plans[c] {
				p.dropped = append(p.dropped, Dropped{s.interview(pl), "dropped, a sitting of " + s.in.p.Candidates[c].Name + " being short of the fewest seats it is held with"})
			}
		}

		for _, c := range out {
			s.set(c, nil)
			delete(p.plans, c)
		}
	}
}

// inShortSitting tells whether one of the interviews of plan is in a
// sitting short of its fewest seats.
func (s *searcher) inShortSitting(plan []placed) bool {
	return slices.ContainsFunc(plan, func(pl placed) bool {
		return slices.ContainsFunc(s.in.options[pl.option].recruiters, func(h int) bool {
			if !s.sits(h) {
				return false
			}

			st := &s.sit[h][pl.start]

			return !st.kept && st.seats < s.in.p.Recruiters[h].MinCapacity
		})
	})
}

// mostEncounters returns as many pairs as a schedule can bring together, or
// more: of each candidate, no more than those who ask for one of the same
// recruiters and may sit with them, nor than the seats left beside them in
// all the sittings they go to.
//
// It is the same for every searcher of the instance, and worked out once.
func (s *searcher) mostEncounters() int {
	s.in.pairs.Do(func() { s.in.mostPairs = s.countEncounters() })

	return s.in.mostPairs
}

// countEncounters is mostEncounters, worked out.
func (s *searcher) countEncounters() int {
	p := s.in.p
	total := 0

	type part struct{ meeting, choice, request int }

	with := make([]map[int]bool, len(p.Candidates)) // the recruiters who receive several at once that each may go to

	for o := range s.in.options {
		opt := &s.in.options[o]

		for _, h := range opt.recruiters {
			if p.sits(h) {
				if with[opt.candidate] == nil {
					with[opt.candidate] = map[int]bool{}
				}

				with[opt.candidate][h] = true
			}
		}
	}

	for c := range p.Candidates {
		beside := map[part]int{}

		for _, r := range s.in.requestsOf[c] {
			req := &p.Requests[r]

			pt := part{0, 0, r + 1}
			if req.Meeting > 0 || req.Choice > 0 {
				pt = part{req.Meeting, req.Choice, 0}
			}

			if with[c][req.Recruiter] {
				beside[pt] = max(beside[pt], p.Recruiters[req.Recruiter].Capacity-p.seatsTaken(c))
			}
		}

		seats := 0
		for _, n := range beside {
			seats += n
		}

		others := 0

		for b := range p.Candidates {
			if b == c || p.Candidates[b].Track != p.Candidates[c].Track || s.keptApart(c, b) {
				continue
			}

			for h := range with[c] {
				if with[b][h] {
					others++

					break
				}
			}
		}

		total += min(seats, others)
	}

	return total / 2
}
