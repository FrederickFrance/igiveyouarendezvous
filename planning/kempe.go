package planning

import "slices"

// DefaultKempe is the share of the moves that exchange two times along a
// chain in the default profile (see Profile.Kempe): one move in ten.
const DefaultKempe = 0.1

// kempeExchange exchanges two times of the schedule along a chain, when the
// draw falls to it (SearchOptions.Kempe): it draws an interview and exchanges
// its time with the best other time of its day (see kempeBest). It tells
// whether it changed anything; the changes are in the log, for the caller
// to weigh or undo.
func (s *searcher) kempeExchange() bool {
	if len(s.plans) == 0 {
		return false
	}

	// A few draws find a candidate with an interview, and cost nothing
	// like a pass over them all.
	for range 8 {
		c := s.rnd.IntN(len(s.plans))
		if len(s.plans[c]) == 0 {
			continue
		}

		return s.kempeBest(c, s.plans[c][s.rnd.IntN(len(s.plans[c]))])
	}

	return false
}

// kempeBest exchanges the time of interview pl of candidate c along its
// chain (see kempeAt) with every other time of its day in turn, and keeps
// the one that leaves the best schedule, a draw among the best: a plateau
// has few ways out, and a single time drawn would walk past them. It tells
// whether it changed anything. Each time is tried and undone, so the log
// must hold nothing else: it is the first change of a move.
func (s *searcher) kempeBest(c int, pl placed) bool {
	day := s.in.day[pl.start]
	best, ties := -1, 0

	for b := day * s.perDay; b < (day+1)*s.perDay; b++ {
		if !s.kempeAt(c, pl, b) {
			continue
		}

		score := s.score()
		s.undo()

		switch k := compare(score, s.kempeTop); {
		case best < 0 || k < 0:
			best, ties = b, 1
			s.kempeTop = append(s.kempeTop[:0], score...)
		case k == 0:
			ties++
			if s.rnd.IntN(ties) == 0 {
				best = b
			}
		}
	}

	return best >= 0 && s.kempeAt(c, pl, best)
}

// kempeAt exchanges the time a of interview pl of candidate c with time b,
// along its chain (Gabow & Kariv, 1982; Bartholdi & McCroan, 1990): the
// interviews as long as it, at a or b, that share somebody, recruiter or
// candidate, make a chain from one to the next, starting from pl, and all
// of them change sides at once — a to b, b to a. Somebody busy at both
// times stays busy at both; only the ends of the chain, busy at one of
// them, change time. With a and b side by side, the chain carries a wait
// from one end to the other, or closes two at once, where moving any one
// interview would open a wait for each one it closes. The interviews come
// back with every rule checked (fits), the times their options may start
// at included; if one does not fit, nothing changes.
//
// It applies to two times that do not overlap; elsewhere it changes
// nothing. kempeExchange keeps both in one day, where the waits are.
//
// References:
//
//   - Gabow, H. N., & Kariv, O. (1982). Algorithms for edge coloring
//     bipartite graphs and multigraphs. SIAM Journal on Computing, 11(1),
//     117–129. https://doi.org/10.1137/0211009
//   - Bartholdi, J. J., III, & McCroan, K. L. (1990). Scheduling interviews
//     for a job fair. Operations Research, 38(6), 951–960.
//     https://doi.org/10.1287/opre.38.6.951
func (s *searcher) kempeAt(c int, pl placed, b int) bool {
	a, length := pl.start, s.in.options[pl.option].length
	if b < 0 || b >= len(s.in.day) || a < b+length && b < a+length {
		return false
	}

	// The interviews at a or b of that length, and who they hold: the
	// recruiters by their number, the candidates after them.
	recruiters := len(s.in.p.Recruiters)
	if s.kempeHolding == nil {
		s.kempeHolding = make([][]int, recruiters+len(s.plans))
	}

	for _, who := range s.kempeHeld {
		s.kempeHolding[who] = s.kempeHolding[who][:0]
	}

	s.kempeChain, s.kempeHeld = s.kempeChain[:0], s.kempeHeld[:0]

	hold := func(who, k int) {
		if len(s.kempeHolding[who]) == 0 {
			s.kempeHeld = append(s.kempeHeld, who)
		}

		s.kempeHolding[who] = append(s.kempeHolding[who], k)
	}

	for c, plan := range s.plans {
		for i, pl := range plan {
			if pl.start != a && pl.start != b || s.in.options[pl.option].length != length {
				continue
			}

			k := len(s.kempeChain)
			s.kempeChain = append(s.kempeChain, link{c, i, false})
			hold(recruiters+c, k)

			for _, h := range s.in.options[pl.option].recruiters {
				hold(h, k)
			}
		}
	}

	first := slices.IndexFunc(s.kempeChain, func(l link) bool { return l.candidate == c && s.plans[c][l.index] == pl })
	if first < 0 {
		return false
	}

	// From one to the next, through whoever they share.
	s.kempeChain[first].in = true
	s.kempeTodo = append(s.kempeTodo[:0], first)

	for len(s.kempeTodo) > 0 {
		k := s.kempeTodo[len(s.kempeTodo)-1]
		s.kempeTodo = s.kempeTodo[:len(s.kempeTodo)-1]
		l := s.kempeChain[k]

		reach := func(who int) {
			for _, j := range s.kempeHolding[who] {
				if !s.kempeChain[j].in {
					s.kempeChain[j].in = true
					s.kempeTodo = append(s.kempeTodo, j)
				}
			}
		}

		reach(recruiters + l.candidate)

		for _, h := range s.in.options[s.plans[l.candidate][l.index].option].recruiters {
			reach(h)
		}
	}

	// The new plans, each interview of the chain on the other side, as long
	// as its option may start there.
	moved := map[int][]placed{}

	for _, l := range s.kempeChain {
		if !l.in {
			continue
		}

		plan, ok := moved[l.candidate]
		if !ok {
			plan = slices.Clone(s.plans[l.candidate])
			moved[l.candidate] = plan
		}

		pl := &plan[l.index]
		if pl.start == a {
			pl.start = b
		} else {
			pl.start = a
		}

		if _, open := slices.BinarySearch(s.in.options[pl.option].starts, pl.start); !open {
			return false
		}
	}

	// Everybody out first, so that the two sides never meet on a slot;
	// then back in, in the order of the candidates, each plan in the order
	// of its times again: a candidate busy at both times swaps the order of
	// those two interviews.
	candidates := make([]int, 0, len(moved))
	for c, plan := range moved {
		candidates = append(candidates, c)
		slices.SortFunc(plan, func(x, y placed) int { return x.start - y.start })
	}

	slices.Sort(candidates)

	for _, c := range candidates {
		s.set(c, nil)
	}

	for _, c := range candidates {
		if !s.fit(c, moved[c]) {
			s.undo()

			return false
		}

		s.set(c, moved[c])
	}

	return true
}

// link is an interview of a Kempe chain: plan index of candidate, and
// whether the chain reaches it (see kempeAt).
type link struct {
	candidate, index int
	in               bool
}
