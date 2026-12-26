package planning

import "slices"

// compoundTries is the most interviews a compound move tries to free for
// the candidate it draws: one try stays cheap on a large problem.
const compoundTries = 8

// indexCompound tells whether the problem calls for the compound move: a
// candidate meets one recruiter of several, alone with them, so that an
// interview held by a choice can be held with another of them.
func (s *searcher) indexCompound() {
	s.compounding = slices.ContainsFunc(s.in.p.Requests, func(r Request) bool {
		return r.Choice > 0 && r.Meeting == 0 && len(r.With) == 0
	})
}

// compound is the compound move (see Profile.Compound): a candidate left
// out of the schedule comes in where another gives way. An interview that
// another candidate holds by a choice, with a recruiter the one left out
// needs, is given up: its candidate meets another recruiter of the same
// choice instead, at the same time when both are free then, at another
// otherwise; and the candidate left out is placed, with all they need, at
// the first places found. It tells whether it changed anything; when not,
// nothing changed.
//
// It is made for the candidate no insertion places, the times of a
// recruiter they need being held: neither half is then a move the search
// makes alone, meeting another recruiter of a choice holding no meeting
// more, and the insertion being impossible. Together they are the
// shortest of the ejection chains (Glover, 1996): one candidate gives way,
// by a way out the problem itself offers. The move does not look whether
// an insertion would do: it may make room for a candidate who needed
// none.
func (s *searcher) compound() bool {
	var out []int

	for c, plan := range s.plans {
		if len(plan) == 0 && s.possible[c] != 0 {
			out = append(out, c)
		}
	}

	if len(out) == 0 {
		return false
	}

	a := out[s.rnd.IntN(len(out))]

	s.indexAlone()

	// The interviews held by a choice with a recruiter the candidate
	// needs, by recruiter and in the order of the plans, then shuffled:
	// the same for a seed.
	p := s.in.p
	needs := make([]bool, len(p.Recruiters))

	for r := range p.Requests {
		if req := &p.Requests[r]; req.Candidate == a {
			needs[p.company(req.Recruiter)] = true
		}
	}

	var holdings []holding

	for c, plan := range s.plans {
		for _, pl := range plan {
			if r, ok := s.choiceHeld(pl); ok && needs[p.company(p.Requests[r].Recruiter)] {
				holdings = append(holdings, holding{c, pl, r})
			}
		}
	}

	s.rnd.Shuffle(len(holdings), func(i, j int) { holdings[i], holdings[j] = holdings[j], holdings[i] })

	mark := len(s.log)

	for _, hd := range holdings[:min(len(holdings), compoundTries)] {
		if !s.meetAnother(hd) {
			continue
		}

		if plan := s.firstPlacement(a); plan != nil {
			s.set(a, plan)

			return true
		}

		s.undoTo(mark)
	}

	return false
}

// indexAlone sets, when the exchanges of choices have not (see
// indexSwaps), the meeting of each request held alone: -1 for none.
func (s *searcher) indexAlone() {
	if s.alone != nil {
		return
	}

	s.alone = make([]int, len(s.in.p.Requests))
	for r := range s.alone {
		s.alone[r] = -1
	}

	for o := range s.in.options {
		if opt := &s.in.options[o]; len(opt.requests) == 1 {
			s.alone[opt.requests[0]] = o
		}
	}
}

// meetAnother gives the candidate of a holding another recruiter of the
// same choice in place of the one they meet: at the same time when the
// recruiter is free then, at another time of theirs otherwise, the other
// interviews of the candidate kept. It tells whether it did; when not,
// nothing changed.
func (s *searcher) meetAnother(hd holding) bool {
	p := s.in.p
	held := &p.Requests[hd.r]
	mark := len(s.log)

	var others []int

	for r := range p.Requests {
		if req := &p.Requests[r]; r != hd.r && req.Candidate == hd.c && req.Choice == held.Choice && s.alone[r] >= 0 {
			others = append(others, r)
		}
	}

	s.rnd.Shuffle(len(others), func(i, j int) { others[i], others[j] = others[j], others[i] })

	for _, r := range others {
		start := s.startElsewhere(hd.c, r, hd.pl)
		if start < 0 {
			continue
		}

		plan := exchanged(s.plans[hd.c], hd.pl, placed{s.alone[r], start})

		s.set(hd.c, nil)

		if s.fit(hd.c, plan) {
			s.set(hd.c, plan)

			return true
		}

		s.undoTo(mark)
	}

	return false
}

// startElsewhere returns a time for candidate b to hold request r alone, in
// place of interview pl: the time of pl when the recruiter of r is free
// then, otherwise one of the times they are free at which b has no other
// interview; -1 for none. Whether the plan holds is for fit to say.
func (s *searcher) startElsewhere(b, r int, pl placed) int {
	o := s.alone[r]
	opt := &s.in.options[o]

	if len(opt.starts) == 0 {
		return -1
	}

	if _, ok := slices.BinarySearch(opt.starts, pl.start); ok && s.free(o, pl.start) {
		return pl.start
	}

	for k, first := 0, s.rnd.IntN(len(opt.starts)); k < len(opt.starts); k++ {
		st := opt.starts[(first+k)%len(opt.starts)]
		if s.free(o, st) && !slices.ContainsFunc(s.plans[b], func(other placed) bool {
			return other != pl && st < other.start+s.in.options[other.option].length && other.start < st+opt.length
		}) {
			return st
		}
	}

	return -1
}
