package planning

import "slices"

// swapShare is the share of the moves that exchange the alternatives of
// two candidates (see swapChoices), when some can.
const swapShare = 0.2

// indexSwaps sets swapping, and alone, when the problem has scores or
// counts of meetings: it is there that an exchange does what no insertion
// does; and reassigning, with regretFirst, when it has scores and an
// objective that weighs them (see reassign). Nothing is drawn otherwise, so
// that the moves of the other problems stay what they were.
func (s *searcher) indexSwaps() {
	p := s.in.p
	s.swapping = slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Score > 0 }) ||
		slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.MaxMeetings > 0 || r.MinMeetings > 0 }) ||
		s.encountersAt >= 0 && slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Choice > 0 && p.sits(r.Recruiter) })

	if !s.swapping {
		return
	}

	s.reassigning = s.prefGain != nil && slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Score > 0 }) // the scores to weigh a reassignment by
	regret, sum := indexOf(s.crit, MinRegret), indexOf(s.crit, MinPreferences)
	s.regretFirst = regret >= 0 && (sum < 0 || regret < sum)

	s.alone = make([]int, len(p.Requests))
	for r := range s.alone {
		s.alone[r] = -1
	}

	for o := range s.in.options {
		if opt := &s.in.options[o]; len(opt.requests) == 1 {
			s.alone[opt.requests[0]] = o
		}
	}
}

// swapChoices draws an interview that holds an alternative of a choice,
// alone, and exchanges it with the best interview of another candidate that
// holds another alternative of it (see swapBest). It tells whether it
// changed anything; the changes are in the log, for the caller to weigh or
// undo.
//
// Taking a student away from a company that is at its minimum, and putting
// them back, sends them to that company again: it is the one that misses
// them. Two students who exchange their companies, and their times, leave
// every count and every recruiter's day as they were; only the two plans
// change — the exchange neighbourhood of assignment problems.
func (s *searcher) swapChoices() bool {
	if len(s.plans) == 0 {
		return false
	}

	for range 8 {
		a := s.rnd.IntN(len(s.plans))
		if len(s.plans[a]) == 0 {
			continue
		}

		pl := s.plans[a][s.rnd.IntN(len(s.plans[a]))]
		if r, ok := s.choiceHeld(pl); ok {
			return s.swapBest(a, pl, r)
		}
	}

	return false
}

// choiceHeld returns the request of interview pl when it holds an
// alternative of a choice outside meetings, and nothing else.
func (s *searcher) choiceHeld(pl placed) (int, bool) {
	opt := &s.in.options[pl.option]
	if len(opt.requests) != 1 {
		return 0, false
	}

	r := opt.requests[0]
	req := &s.in.p.Requests[r]

	return r, req.Choice > 0 && req.Meeting == 0 && len(req.With) == 0
}

// swap is an exchange: candidate a holds request ra in place of interview
// pa, at the time of pb, and candidate b holds rb in place of pb, at the
// time of pa.
type swap struct {
	a, b   int
	pa, pb placed
	ra, rb int
}

// swapBest tries every exchange of interview pa of candidate a, which holds
// request r, and keeps the one that leaves the best schedule, a draw among
// the best. It tells whether it changed anything. Each exchange is tried and
// undone, so the log must hold nothing else: it is the first change of a
// move.
func (s *searcher) swapBest(a int, pa placed, r int) bool {
	p := s.in.p
	req := &p.Requests[r]

	var (
		best  swap
		found bool
		ties  int
	)

	for _, ra := range s.in.requestsOf[a] { // the other alternatives of the choice: what a may hold instead
		alt := &p.Requests[ra]
		if ra == r || alt.Choice != req.Choice || alt.Meeting != 0 {
			continue
		}

		for b, plan := range s.plans {
			if b == a {
				continue
			}

			for _, pb := range plan {
				q, ok := s.choiceHeld(pb)
				if !ok || p.Requests[q].Recruiter != alt.Recruiter {
					continue
				}

				rb := s.alternativeOf(b, q, req.Recruiter)
				if rb < 0 {
					continue
				}

				sw := swap{a, b, pa, pb, ra, rb}
				if !s.swapAt(sw) {
					continue
				}

				score := s.score()
				s.undo()

				switch k := compare(score, s.swapTop); {
				case !found || k < 0:
					best, found, ties = sw, true, 1
					s.swapTop = append(s.swapTop[:0], score...)
				case k == 0:
					ties++
					if s.rnd.IntN(ties) == 0 {
						best = sw
					}
				}
			}
		}
	}

	return found && s.swapAt(best)
}

// alternativeOf returns the request of candidate b, of the choice of
// request q, that recruiter h holds; -1 for none.
func (s *searcher) alternativeOf(b, q, h int) int {
	p := s.in.p

	for _, r := range s.in.requestsOf[b] {
		if req := &p.Requests[r]; req.Choice == p.Requests[q].Choice && req.Meeting == 0 && req.Recruiter == h && len(req.With) == 0 {
			return r
		}
	}

	return -1
}

// swapAt makes exchange sw, when both new interviews have an option of
// their own as long as the ones they replace, at the times they take, and
// the two plans hold: then each recruiter's day stays as it was. It tells
// whether it made it; when not, nothing changed.
func (s *searcher) swapAt(sw swap) bool {
	oa, ob := s.alone[sw.ra], s.alone[sw.rb]
	if oa < 0 || ob < 0 {
		return false
	}

	opts := s.in.options
	length := opts[sw.pa.option].length

	switch {
	case opts[oa].length != length, opts[ob].length != length, opts[sw.pb.option].length != length:
		return false
	case !slices.Contains(opts[oa].starts, sw.pb.start), !slices.Contains(opts[ob].starts, sw.pa.start):
		return false
	}

	planA := exchanged(s.plans[sw.a], sw.pa, placed{oa, sw.pb.start})
	planB := exchanged(s.plans[sw.b], sw.pb, placed{ob, sw.pa.start})

	mark := len(s.log)

	s.set(sw.a, nil)
	s.set(sw.b, nil)

	if !s.fit(sw.a, planA) {
		s.undoTo(mark)

		return false
	}

	s.set(sw.a, planA)

	if !s.fit(sw.b, planB) {
		s.undoTo(mark)

		return false
	}

	s.set(sw.b, planB)

	return true
}

// exchanged returns plan with old in place of now, in the order of time.
func exchanged(plan []placed, old, now placed) []placed {
	out := make([]placed, 0, len(plan))

	for _, pl := range plan {
		if pl == old {
			out = append(out, now)
		} else {
			out = append(out, pl)
		}
	}

	slices.SortFunc(out, func(x, y placed) int { return x.start - y.start })

	return out
}

// undoTo reverts the changes of the log from mark on, and keeps those
// before it.
func (s *searcher) undoTo(mark int) {
	for _, ch := range slices.Backward(s.log[mark:]) {
		s.replace(ch.candidate, ch.plan)
	}

	s.log = s.log[:mark]
}
