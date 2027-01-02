package planning

import "slices"

// DefaultKempe is the share of the moves that exchange two times along a
// chain in the default profile (see Profile.Kempe): one move in ten.
const DefaultKempe = 0.1

const (
	// kempePairs is that share on the problems made of meetings of two
	// recruiters, once who is met is settled (see paceKempe): four moves in
	// five.
	kempePairs = 0.8
	// pairsEvery is how often the search looks whether it is, in moves.
	pairsEvery = 50
)

// startKempe readies the run for the share of the exchanges along a chain.
func (s *searcher) startKempe() {
	s.kempe = s.prof.Kempe
	s.pairing = s.kempe > 0 && s.prof.KempePairs > 0 && s.ofPairs()
}

// paceKempe turns, before move it, to the share of the exchanges for the
// meetings of two recruiters (see ofPairs), once only the times are left to
// better (see onlyTimes).
//
// An exchange changes the time of the meetings held, and brings in none: as
// long as an objective on who is met can still be better, everybody served
// for instance, four moves in five would not work for it. The best schedule
// never loses such an objective, as it comes first: the change is made once.
func (s *searcher) paceKempe(it int) {
	if s.pairing && it%pairsEvery == 0 && s.onlyTimes() {
		s.kempe, s.pairing = s.prof.KempePairs, false
	}
}

// onlyTimes tells whether the next objective to better is one that the times
// decide: those listed before the first of them, which only look at who is
// met and by whom, are all proven the best there is, and so is what the
// search puts before them (the candidates required, for instance). How many
// they are depends on the list of the user: none, one or several.
func (s *searcher) onlyTimes() bool {
	if s.growing() {
		return false
	}

	for i, proven := range s.proven(s.best.score) {
		if cr := s.crit[i]; cr.returns || timed(cr.obj) {
			return true
		}

		if !proven {
			return false
		}
	}

	return false
}

// timed tells whether the times of the meetings change an objective, on one
// day and with the same people in each: the others only look at who is met.
func timed(obj Objective) bool {
	return countsSlots(obj) || obj == MinUnpreferredHours || obj == MinUncovered || obj == MinBusiestDays || obj == MinChanges || obj == MinChangedAgendas
}

// ofPairs tells whether the problem is one of meetings of two recruiters, as
// at a business forum: each candidate stands for a meeting, held in one way
// only, by two recruiters at once, and all the meetings are of one length,
// on one day.
//
// The meetings are then the edges of a graph whose vertices are the people,
// and the times are the colours of the edges. Two colours only make paths
// and cycles there, and exchanging them along one of these is how a
// colouring is changed without undoing it (Gabow & Kariv, 1982). With one
// recruiter a meeting and one meeting a candidate, the chain is one meeting
// or two, which other moves take elsewhere as well. With three recruiters,
// it soon holds most of the meetings of the two times. An exchange stays in
// one day and among interviews of one length, and never changes who is met:
// with several days, several lengths, a choice or a team, it only sees a
// part of what the other moves see. It is a matter of what may be planned,
// not of what is: the answer is the same all along the search.
func (s *searcher) ofPairs() bool {
	for o := range s.in.options {
		opt, first := &s.in.options[o], &s.in.options[0] // each has a start at least
		day := s.in.day[first.starts[0]]

		if len(s.optionsOf[opt.candidate]) != 1 || s.optMask[o] != s.fullMask[opt.candidate] ||
			len(opt.recruiters) != 2 || opt.comp != 0 || opt.length != first.length ||
			s.in.day[opt.starts[0]] != day || s.in.day[opt.starts[len(opt.starts)-1]] != day {
			return false
		}
	}

	return len(s.in.options) > 0
}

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

	s.kempeLike(pl, day*s.perDay, (day+1)*s.perDay)

	for b := day * s.perDay; b < (day+1)*s.perDay; b++ {
		if !s.kempeWith(c, pl, b) {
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

	return best >= 0 && s.kempeWith(c, pl, best)
}

// kempeLike lists the interviews of the slots [from, to) as long as pl, the
// only ones its chains may hold (see kempeWith): one pass over the plans for
// all the times tried, which leave the schedule as they found it.
func (s *searcher) kempeLike(pl placed, from, to int) {
	s.kempeDay = s.kempeDay[:0]
	length := s.in.options[pl.option].length

	for c, plan := range s.plans {
		for i, pl := range plan {
			if pl.start >= from && pl.start < to && s.in.options[pl.option].length == length {
				s.kempeDay = append(s.kempeDay, link{c, i, false})
			}
		}
	}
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
	s.kempeLike(pl, 0, len(s.in.day))

	return s.kempeWith(c, pl, b)
}

// kempeWith is kempeAt, once the interviews its chain may hold are listed
// (see kempeLike).
func (s *searcher) kempeWith(c int, pl placed, b int) bool {
	a, opt := pl.start, &s.in.options[pl.option]
	if b < 0 || b >= len(s.in.day) || a < b+opt.length && b < a+opt.length {
		return false
	}

	// pl is of its own chain: most of the times fall here, before a chain
	// is followed for nothing.
	if _, open := slices.BinarySearch(opt.starts, b); !open {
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

	for _, l := range s.kempeDay {
		at := s.plans[l.candidate][l.index]
		if at.start != a && at.start != b {
			continue
		}

		k := len(s.kempeChain)
		s.kempeChain = append(s.kempeChain, l)
		hold(recruiters+l.candidate, k)

		for _, h := range s.in.options[at.option].recruiters {
			hold(h, k)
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

	// The interviews of the chain, in the order of the candidates, each to
	// go to the other side, as long as its option may start there.
	s.kempeChain = slices.DeleteFunc(s.kempeChain, func(l link) bool { return !l.in })

	for _, l := range s.kempeChain {
		at := s.plans[l.candidate][l.index]
		if _, open := slices.BinarySearch(s.in.options[at.option].starts, a+b-at.start); !open {
			return false
		}
	}

	// Everybody out first, so that the two sides never meet on a slot, with
	// the new plans, each in the order of its times again: a candidate busy
	// at both times swaps the order of those two interviews.
	s.kempeNew = s.kempeNew[:0]

	for _, l := range s.kempeChain {
		if n := len(s.kempeNew); n == 0 || s.kempeNew[n-1].candidate != l.candidate {
			s.kempeNew = append(s.kempeNew, change{l.candidate, slices.Clone(s.plans[l.candidate])})
			s.set(l.candidate, nil)
		}

		at := &s.kempeNew[len(s.kempeNew)-1].plan[l.index]
		at.start = a + b - at.start
	}

	// Then back in, in the order of the candidates.
	for _, back := range s.kempeNew {
		slices.SortFunc(back.plan, func(x, y placed) int { return x.start - y.start })

		if !s.fit(back.candidate, back.plan) {
			s.undo()

			return false
		}

		s.set(back.candidate, back.plan)
	}

	return true
}

// link is an interview of a Kempe chain: plan index of candidate, and
// whether the chain reaches it (see kempeAt).
type link struct {
	candidate, index int
	in               bool
}
