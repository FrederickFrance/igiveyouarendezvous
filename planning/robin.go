package planning

import "slices"

// robinShare is the share of what the other exchanges leave to the chains
// of places (see robin), and robinDepth the longest chain: as many
// candidates who give their place on to the next, after the first.
const (
	robinShare = 0.3
	robinDepth = 6
	robinTries = 512
)

// indexRobin sets robbing, after indexSwaps: a problem with scores, where
// some recruiter holds at most so many meetings. There a candidate may miss
// the recruiter they prefer only because the recruiter is full, held by
// candidates who could do as well elsewhere: no exchange of two, nor any
// insertion, gives the place on, since the count stays at its maximum on
// every way there but one chain. Nothing is drawn otherwise, so that the
// moves of the other problems stay what they were.
func (s *searcher) indexRobin() {
	p := s.in.p
	s.robbing = s.swapping && s.withMeetings != nil &&
		slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Score > 0 }) &&
		slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.MaxMeetings > 0 })
}

// holder is an interview pb of candidate b that holds request q, an
// alternative of a choice: who a chain may ask to give their place on.
type holder struct {
	b  int
	pb placed
	q  int
}

// relay is a step of a chain of places: candidate b holds request rb in
// place of interview pb, at start.
type relay struct {
	b     int
	pb    placed
	rb    int
	start int
}

// robin draws a candidate who holds an alternative of a choice while a
// better one is left to them, and gives it to them: at once when its
// recruiter has room, and otherwise along a chain of places: a candidate
// who holds that recruiter takes instead, at one of their times (see
// startFor), an alternative they score as well or better, of a recruiter
// who has room, or is full too, and so on, up to one with room, or up to
// the recruiter the first candidate leaves — a chain of ejections (Glover,
// 1996) along the places of the recruiters. No recruiter goes beyond the
// most of their meetings, and no candidate on the way holds a worse score
// for that choice; what else the chain changes — a recruiter left under
// their least, a wait, a journey — the objectives weigh. It tells whether
// it changed anything; the changes are in the log, for the caller to weigh
// or undo.
//
//   - Glover, F. (1996). Ejection chains, reference structures and
//     alternating path methods for traveling salesman problems. Discrete
//     Applied Mathematics, 65(1–3), 223–253.
//     https://doi.org/10.1016/0166-218X(94)00037-E
func (s *searcher) robin() bool {
	if len(s.plans) == 0 {
		return false
	}

	s.wanting = s.wanting[:0]
	if s.holders == nil {
		s.holders = make([][]holder, len(s.in.p.Recruiters))
	}

	for h := range s.holders {
		s.holders[h] = s.holders[h][:0]
	}

	for a, plan := range s.plans { // who holds whom by a choice, and who would give an interview up for better
		for k, pl := range plan {
			rw, ok := s.choiceHeld(pl)
			if !ok {
				continue
			}

			h := s.in.p.company(s.in.p.Requests[rw].Recruiter)
			s.holders[h] = append(s.holders[h], holder{a, pl, rw})

			if len(s.betterFull(a, rw)) > 0 {
				s.wanting = append(s.wanting, [2]int{a, k})
			}
		}
	}

	for range min(8, len(s.wanting)) {
		ak := s.wanting[s.rnd.IntN(len(s.wanting))]
		a, pw := ak[0], s.plans[ak[0]][ak[1]]
		rw, _ := s.choiceHeld(pw)
		better := s.betterFull(a, rw)

		rx := better[s.rnd.IntN(len(better))]
		budget := robinTries

		var chain []relay
		if to := s.in.p.company(s.in.p.Requests[rx].Recruiter); s.full(to) {
			if chain = s.robinPath(a, s.in.p.company(s.in.p.Requests[rw].Recruiter), to, make([]relay, 0, robinDepth), &budget); chain == nil {
				continue
			}
		}

		if s.robinAt(a, pw, rx, chain) {
			return true
		}
	}

	return false
}

// betterFull returns the alternatives of the choice of request rw, held by
// candidate a, that a scores better, of a recruiter a does not meet: those
// robin may give them, along a chain when the recruiter is full.
func (s *searcher) betterFull(a, rw int) []int {
	p := s.in.p
	held := &p.Requests[rw]

	var out []int

	for _, r := range s.in.requestsOf[a] {
		req := &p.Requests[r]
		if r == rw || req.Choice != held.Choice || req.Meeting != 0 || len(req.With) != 0 || req.Score >= held.Score || s.alone[r] < 0 {
			continue
		}

		if h := p.company(req.Recruiter); !s.meetsAny(a, h) {
			out = append(out, r)
		}
	}

	return out
}

// full tells whether recruiter h holds the most of their meetings.
func (s *searcher) full(h int) bool {
	most := s.in.p.Recruiters[h].MaxMeetings

	return most > 0 && s.withMeetings[h] >= most
}

// meetsAny tells whether candidate a holds an interview with recruiter h, at
// any of their desks.
func (s *searcher) meetsAny(a, h int) bool {
	for _, pl := range s.plans[a] {
		if slices.ContainsFunc(s.in.options[pl.option].recruiters, func(r int) bool { return s.in.p.company(r) == h }) {
			return true
		}
	}

	return false
}

// robinPath returns a chain of places out of recruiter from, who is full,
// up to one with room or up to left, the recruiter candidate a leaves:
// each relay a candidate other than a, and than those of the chain so far,
// who holds from and takes in its place, at one of their times (see
// startFor), an alternative of the same choice they score as well or
// better, of a recruiter they do not meet. nil for none within robinDepth
// relays and the budget of tries.
func (s *searcher) robinPath(a, left, from int, chain []relay, budget *int) []relay {
	if len(chain) >= robinDepth {
		return nil
	}

	p := s.in.p
	held := s.holders[from]

	for k, first := 0, s.rnd.IntN(len(held)+1); k < len(held); k++ {
		hd := held[(first+k)%len(held)]
		b, pb, q := hd.b, hd.pb, hd.q

		if b == a || slices.ContainsFunc(chain, func(l relay) bool { return l.b == b }) {
			continue
		}

		for _, rb := range s.in.requestsOf[b] {
			alt := &p.Requests[rb]
			if rb == q || alt.Choice != p.Requests[q].Choice || alt.Meeting != 0 || len(alt.With) != 0 || alt.Score > p.Requests[q].Score {
				continue
			}

			to := p.company(alt.Recruiter)
			if to == from || s.meetsAny(b, to) {
				continue
			}

			*budget--
			if *budget < 0 {
				return nil
			}

			start := s.startFor(b, rb, pb)
			if start < 0 {
				continue
			}

			next := append(chain, relay{b, pb, rb, start}) //nolint:gocritic // one buffer for every depth, the caller's
			if to == left || !s.full(to) {
				return next
			}

			if found := s.robinPath(a, left, to, next, budget); found != nil {
				return found
			}
		}
	}

	return nil
}

// startFor returns a time for request r of candidate b, in place of their
// interview pl: its own time when the option of r alone is free there, and
// otherwise one of the times of that option free for its recruiter and for
// b, the other interviews of b kept; -1 for none. The most of the
// recruiter's meetings is left aside: the chain sees to it, each plan of it
// checked as it is set (see robinAt). A candidate who meets a
// few recruiters in many times has room to give a place on at another time
// than the one they leave, where the recruiter they take is often full.
func (s *searcher) startFor(b, r int, pl placed) int {
	o := s.alone[r]
	if o < 0 {
		return -1
	}

	s.ignoreMost = true
	defer func() { s.ignoreMost = false }()

	opt := &s.in.options[o]
	if slices.Contains(opt.starts, pl.start) && s.free(o, pl.start) {
		return pl.start
	}

	if len(opt.starts) == 0 {
		return -1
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

// robinAt makes the chain: candidate a gives interview pw up, the relays
// from the last to the first each take their new place at their start, and
// a takes request rx at a time of theirs (see startFor), each plan checked
// as it is set. It
// tells whether it made it; when not, nothing changed.
func (s *searcher) robinAt(a int, pw placed, rx int, chain []relay) bool {
	mark := len(s.log)
	rest := slices.DeleteFunc(slices.Clone(s.plans[a]), func(pl placed) bool { return pl == pw })

	s.set(a, rest)

	for _, l := range slices.Backward(chain) {
		plan := exchanged(s.plans[l.b], l.pb, placed{s.alone[l.rb], l.start})

		s.set(l.b, nil)

		if !s.fit(l.b, plan) {
			s.undoTo(mark)

			return false
		}

		s.set(l.b, plan)
	}

	start := s.startFor(a, rx, pw)
	if start < 0 {
		s.undoTo(mark)

		return false
	}

	plan := withPlaced(rest, placed{s.alone[rx], start})

	s.set(a, nil)

	if !s.fit(a, plan) {
		s.undoTo(mark)

		return false
	}

	s.set(a, plan)

	return true
}
