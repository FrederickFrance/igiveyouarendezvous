package planning

import (
	"slices"
	"sync"
)

// shareBounds sets in b the bounds of the criteria of MaxFairShare and of
// MaxRecruiterFairShare (see recruiterShareBounds), one criterion per share,
// counting those left with that share, the fewer the better. A bound is a
// sharing at least as even as that of any schedule, counted the same way:
// no schedule leaves fewer at the least share, nor, as many there, fewer at
// the next, and so on. Two sharings are such:
//
//   - the share each would get alone, everybody else aside (see
//     mostMeetings): the ideal point;
//   - where the times of the candidates and of the recruiters, or the
//     rooms, keep everybody from getting that much at once, the evenest
//     sharing of a network of capacities that leaves the times aside (see
//     candidateShareNet, recruiterShareNet and fairest), which is the ideal
//     point or worse.
//
// A count of such a sharing bounds its criterion only while the criteria
// before it are at their bounds: it proves, and is kept out of Score.Bound.
func (s *searcher) shareBounds(b []int) {
	s.recruiterShareBounds(b)

	if s.fairFrom == s.fairTo {
		return
	}

	// The evenest sharing of the network, where there is one: each candidate
	// holds no more there than alone, so it is the ideal point or worse.
	most, _ := s.fairShares()

	for c := range s.fairLevel {
		// A pinned candidate, whose plan is kept as it is, counts the same
		// in every schedule, and nothing in what the search counts (see
		// apply): nothing in the bound either.
		if len(s.fairLevel[c]) == 0 || c < len(s.pinned) && s.pinned[c] {
			continue
		}

		held := s.mostMeetings(c)
		if most != nil {
			held = most[c]
		}

		if i := s.shareAt(c, min(held, len(s.fairLevel[c])-1)); i >= 0 {
			b[i]++
		}
	}
}

// recruiterShareBounds sets in b the bounds of the criteria of
// MaxRecruiterFairShare, as shareBounds does for the candidates: on the
// criterion of a share, the recruiters who get that share at best, every
// meeting asked of them that some interview can hold held — a meeting of an
// organisation once, whichever delegate holds it.
func (s *searcher) recruiterShareBounds(b []int) {
	if s.rfLevel == nil {
		return
	}

	possible := make([]bool, len(s.in.p.Requests))

	for o := range s.in.options {
		opt := &s.in.options[o]

		for _, r := range opt.requests {
			possible[r] = true
		}
	}

	for _, iv := range s.fixed {
		for _, r := range iv.Requests {
			if r >= 0 && r < len(possible) {
				possible[r] = true
			}
		}
	}

	most := make([]map[int]bool, len(s.rfLevel)) // the meetings each recruiter may hold

	for r, m := range s.rfMeeting {
		if m < 0 || !possible[r] {
			continue
		}

		h := s.in.p.Requests[r].Recruiter
		if most[h] == nil {
			most[h] = map[int]bool{}
		}

		most[h][m] = true
	}

	_, fair := s.fairShares()

	for h, levels := range s.rfLevel {
		if len(levels) == 0 {
			continue
		}

		// The network holds of a recruiter no more than the meetings asked
		// of them that some interview can hold, each a unit with a
		// candidate to hold it: its sharing is the ideal point or worse,
		// and lexicographically at least as even as that of any schedule.
		// It is taken whole: a share of each taken from elsewhere would no
		// longer be such a sharing.
		held := len(most[h])
		if fair != nil {
			held = fair[h]
		}

		if i := levels[min(held, len(levels)-1)]; i >= 0 {
			b[i]++
		}
	}
}

// recruiterShareNet returns the network of the shares of
// MaxRecruiterFairShare, times left aside, as candidateShareNet does for
// the candidates, holders and servers the other way round: the meetings
// asked of each recruiter, each held by a candidate of one of its requests
// that some interview can hold. A candidate serves no more than their time
// allows, each interview holding as many meetings of recruiters as the most
// any of theirs does, a joint one counting for each; a recruiter holds no
// more than their time allows, for each of their seats; the rooms, when
// they are counted, no more than roomsServe says. A meeting of an
// organisation is one unit, which any of its delegates may hold. The
// meetings of the interviews kept as they are, are given: their recruiters
// hold them already, and have that much less time for the others.
func (s *searcher) recruiterShareNet() *shareNet {
	in := s.in
	if len(in.options) == 0 {
		return nil
	}

	candidates, recruiters := len(in.p.Candidates), len(in.p.Recruiters)
	n := &shareNet{hold: make([]int, recruiters), serve: make([]int, candidates), asked: make([]int, recruiters)}

	possible := make([]bool, len(in.p.Requests)) // the requests some interview holds

	for o := range in.options {
		opt := &in.options[o]
		if s.keeps(opt.candidate) {
			continue
		}

		for _, r := range opt.requests {
			possible[r] = true
		}
	}

	// The units are the meetings recruiterMeetings counts, as the shares
	// are: n.asked[h] is what the share of h is out of.
	s.recruiterUnits(n, possible, s.fixedUnits())

	shortC, mostC := make([]int, candidates), make([]int, candidates) // the shortest interview, the most units one holds
	shortR, mostR := make([]int, recruiters), make([]int, recruiters)
	short, most := 0, 0

	for o := range in.options {
		opt := &in.options[o]
		if s.keeps(opt.candidate) {
			continue
		}

		units := map[rfUnit]bool{}

		for _, r := range opt.requests {
			if m := s.rfMeeting[r]; m >= 0 {
				units[rfUnit{in.p.Requests[r].Recruiter, m}] = true
			}
		}

		c := opt.candidate
		if shortC[c] == 0 || opt.length < shortC[c] {
			shortC[c] = opt.length
		}

		mostC[c] = max(mostC[c], len(units))

		if short == 0 || opt.length < short {
			short = opt.length
		}

		most = max(most, len(units))

		for _, h := range opt.recruiters {
			if shortR[h] == 0 || opt.length < shortR[h] {
				shortR[h] = opt.length
			}

			own := 0

			for u := range units {
				if u.recruiter == h {
					own++
				}
			}

			mostR[h] = max(mostR[h], own)
		}
	}

	for c := range candidates {
		if shortC[c] > 0 && c < len(in.availC) {
			n.serve[c] = count(in.availC[c]) / shortC[c] * mostC[c]
		}
	}

	for h := range recruiters {
		if shortR[h] > 0 && h < len(in.availR) {
			n.hold[h] = s.freeSlots(h) / shortR[h] * max(1, in.p.Recruiters[h].Capacity) * mostR[h]
		}

		n.hold[h] += n.given[h]
	}

	if rooms := in.roomsAtOnce(); rooms > 0 && len(in.availR) > 0 && short > 0 {
		n.rooms = max(1, rooms*(len(in.availR[0])/short)*most*in.mostSeats())
	}

	return n
}

// fairShares returns the evenest sharings of the networks of the shares:
// the meetings each candidate holds there, for MaxFairShare, and each
// recruiter, for MaxRecruiterFairShare, nil without the objective or the
// network. They depend on the problem alone and on the interviews kept as
// they are, the same for every searcher of the instance: they are worked
// out once without those, for newSearcher, and once with, for apply, which
// on a forum of a thousand candidates took a second each time.
func (s *searcher) fairShares() (candidates, recruiters []int) {
	f := &s.in.fair
	if len(s.fixed) > 0 {
		f = &s.in.fairKept
	}

	f.once.Do(func() {
		if s.fairFrom < s.fairTo {
			if net := s.candidateShareNet(); net != nil {
				f.candidates = net.fairest()
			}
		}

		if s.rfLevel != nil {
			if net := s.recruiterShareNet(); net != nil {
				f.recruiters = net.fairest()
			}
		}
	})

	return f.candidates, f.recruiters
}

// fairCache holds the sharings of fairShares, worked out once.
type fairCache struct {
	once                   sync.Once
	candidates, recruiters []int
}

// candidateShareNet returns the network of the shares of MaxFairShare,
// times left aside (see shareNet): the meetings each candidate asks for,
// counted as MaxMeetings counts them, each to be held by a recruiter of one
// of its requests that some interview can hold — that of a request, any
// member of a team, any alternative of a choice; the members of a jury
// who come along cost nothing. A candidate holds no more than they can
// alone (see mostMeetings), nor than their time allows: their free slots
// over their shortest interview, each holding as many meetings as the
// most any of theirs does. A recruiter serves no more than their time
// allows likewise, for each of their seats, an interview holding as many of
// the requests asked of them as the most any of theirs does — one, but for
// a candidate who asks for them twice at once. The rooms, when they are
// counted, hold no more than roomsServe says. A candidate whose plan is
// kept as it is counts the same in every schedule, and holds nothing here;
// their recruiters have that much less time for the others.
func (s *searcher) candidateShareNet() *shareNet {
	in := s.in
	candidates, recruiters := len(in.p.Candidates), len(in.p.Recruiters)
	n := &shareNet{hold: make([]int, candidates), serve: make([]int, recruiters), asked: in.p.meetingsAsked()}

	possible := make([]bool, len(in.p.Requests))
	shortC, mostC := make([]int, candidates), make([]int, candidates) // the shortest interview, and the most meetings one holds
	shortR, mostR := make([]int, recruiters), make([]int, recruiters)

	for o := range in.options {
		opt := &in.options[o]
		if s.keeps(opt.candidate) {
			continue
		}

		for _, r := range opt.requests {
			possible[r] = true
		}

		if shortC[opt.candidate] == 0 || opt.length < shortC[opt.candidate] {
			shortC[opt.candidate] = opt.length
		}

		mostC[opt.candidate] = max(mostC[opt.candidate], opt.meetings())

		for _, h := range opt.recruiters {
			if shortR[h] == 0 || opt.length < shortR[h] {
				shortR[h] = opt.length
			}

			own := 0 // the requests of h it holds: one, but for a candidate met twice by h at once

			for _, r := range opt.requests {
				if in.p.Requests[r].Recruiter == h {
					own++
				}
			}

			mostR[h] = max(mostR[h], own)
		}
	}

	for c := range candidates {
		if shortC[c] > 0 && c < len(in.availC) {
			n.hold[c] = min(count(in.availC[c])/shortC[c]*mostC[c], s.mostMeetings(c))
		}
	}

	n.rooms = s.roomsServe()

	for h := range recruiters {
		if shortR[h] > 0 && h < len(in.availR) {
			n.serve[h] = s.freeSlots(h) / shortR[h] * max(1, in.p.Recruiters[h].Capacity) * mostR[h]
		}
	}

	n.units, n.holder = shareUnits(in.p, possible)

	return n
}

// rfUnit is a meeting asked of a recruiter, for MaxRecruiterFairShare.
type rfUnit struct{ recruiter, meeting int }

// keeps tells whether the plan of candidate c is kept as it is (see
// SearchOptions.Start): the search never plans them.
func (s *searcher) keeps(c int) bool { return c < len(s.pinned) && s.pinned[c] }

// fixedUnits returns the meetings of the recruiters that the interviews
// kept as they are hold, for MaxRecruiterFairShare.
func (s *searcher) fixedUnits() map[rfUnit]bool {
	kept := map[rfUnit]bool{}

	for _, iv := range s.fixed {
		for _, r := range iv.Requests {
			if r >= 0 && r < len(s.rfMeeting) && s.rfMeeting[r] >= 0 {
				kept[rfUnit{s.in.p.Requests[r].Recruiter, s.rfMeeting[r]}] = true
			}
		}
	}

	return kept
}

// freeSlots returns the slots recruiter h is there and in no interview kept
// as it is, all those they are there when they receive several candidates
// at once: others may join a sitting that is kept.
func (s *searcher) freeSlots(h int) int {
	n := 0

	for t, there := range s.in.availR[h] {
		if there && !s.lost(h, t) {
			n++
		}
	}

	return n
}

// lost tells whether an interview kept as it is takes slot t of recruiter h
// away from every other. Not when they receive several candidates at once;
// and never when one of those kept is off the grid (see offGrid): it takes
// whole slots here and a part of them in truth, and an hour that the grid
// cuts in two halves may still hold an interview of an hour.
func (s *searcher) lost(h, t int) bool {
	return s.fixedBusy != nil && !s.offGrid && !s.in.p.sits(h) && s.fixedBusy[h].has(t)
}

// recruiterUnits sets in n the units of the network of the recruiters'
// shares: the meetings asked of each recruiter, each with the candidates of
// its requests that some interview can hold (possible), and how many each
// recruiter is asked. The meetings held already (kept) are given, and no
// units.
func (s *searcher) recruiterUnits(n *shareNet, possible []bool, kept map[rfUnit]bool) {
	n.given = make([]int, len(n.asked))
	for u := range kept {
		n.given[u.recruiter]++
	}
	unitOf := map[rfUnit]int{}

	for r, m := range s.rfMeeting {
		if m < 0 {
			continue
		}

		req := &s.in.p.Requests[r]

		u, seen := unitOf[rfUnit{req.Recruiter, m}]
		if !seen {
			u = -1
			n.asked[req.Recruiter]++

			if !kept[rfUnit{req.Recruiter, m}] {
				u = len(n.units)
				n.units = append(n.units, nil)
				n.holder = append(n.holder, req.Recruiter)
			}

			unitOf[rfUnit{req.Recruiter, m}] = u
		}

		if u < 0 {
			continue
		}

		if possible[r] && !slices.Contains(n.units[u], req.Candidate) {
			n.units[u] = append(n.units[u], req.Candidate)
		}
	}
}

// roomsServe returns the most meetings the rooms hold in all, when they are
// counted, 0 when they are not: as many sittings at once as there are
// rooms, each seating as many candidates as the most any recruiter
// receives at once (see mostSeats), each candidate holding as many meetings
// as the most any interview does. One interview takes a room, and so does a
// sitting however many candidates sit in it (see mark).
func (s *searcher) roomsServe() int {
	in := s.in
	if in.roomsAtOnce() <= 0 || len(in.options) == 0 {
		return 0
	}

	short, most, slots := 0, 0, 0

	for o := range in.options {
		opt := &in.options[o]

		if short == 0 || opt.length < short {
			short = opt.length
		}

		most = max(most, opt.meetings())
	}

	if len(in.availR) > 0 {
		slots = len(in.availR[0])
	}

	return max(1, in.roomsAtOnce()*(slots/short)*most*in.mostSeats())
}

// mostSeats returns the most candidates one room receives at once: those of
// the largest sitting, of a recruiter who receives several at once (see
// Recruiter.Capacity), one without any. A team seats as many as the member
// with the fewest seats (see compOf): never more.
func (in *instance) mostSeats() int {
	seats := 1

	for h := range in.p.Recruiters {
		r := &in.p.Recruiters[h]
		seats = max(seats, r.Capacity)
	}

	return seats
}

// shareUnits returns the units of a network of the shares: the meetings,
// as meetingsAsked counts them, each with the recruiters who may hold it,
// of the requests some interview holds (possible), and who asks for it.
func shareUnits(p *Problem, possible []bool) (units [][]int, holder []int) {
	type key struct{ candidate, team, meeting, choice, request int }

	unitOf := map[key]int{}

	for r := range p.Requests {
		req := &p.Requests[r]

		k := key{req.Candidate, 0, 0, 0, r}

		switch {
		case req.Team > 0:
			k = key{req.Candidate, 1, req.Meeting, 0, -1}
		case req.Choice > 0:
			k = key{req.Candidate, 0, req.Meeting, req.Choice, -1}
		}

		u, seen := unitOf[k]
		if !seen {
			u = len(units)
			unitOf[k] = u
			units = append(units, nil)
			holder = append(holder, req.Candidate)
		}

		if possible[r] && !slices.Contains(units[u], req.Recruiter) {
			units[u] = append(units[u], req.Recruiter)
		}
	}

	return units, holder
}
