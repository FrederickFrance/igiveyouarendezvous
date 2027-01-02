package planning

import (
	"fmt"
	"math/bits"
	"slices"
	"time"
)

// An interview that somebody else could hold at the same time is not lost when
// its recruiter does not come: changing one name repairs the schedule. Where that
// is true of each interview, it is a (1,0)-super solution (Hebrard et al., 2004),
// and rosters of staff are built for it (Ingels & Maenhout, 2017). MinUncovered
// counts the interviews of which it is not: none of the stand-ins
// (Recruiter.StandIns) is there and free then. Replace is what repairs the
// schedule on the day.
//
// References:
//   - Hebrard, E., Hnich, B., & Walsh, T. (2004). Super solutions in constraint
//     programming. In J.-C. Régin & M. Rueher (Eds.), Integration of AI and OR
//     techniques in constraint programming for combinatorial optimization
//     problems (Lecture Notes in Computer Science, Vol. 3011, pp. 157–172).
//     Springer. https://doi.org/10.1007/978-3-540-24664-0_11
//   - Ingels, J., & Maenhout, B. (2017). Employee substitutability as a tool to
//     improve the robustness in personnel scheduling. OR Spectrum, 39(3),
//     623–658. https://doi.org/10.1007/s00291-017-0476-0

// Uncovered is a place in a schedule that nobody could take.
type Uncovered struct {
	Interview int // of Schedule.Interviews
	Recruiter int // whose place it is, one who has stand-ins
}

// Uncovered lists the interviews of schedule s where nobody could stand in for
// a recruiter who has stand-ins (see MinUncovered), each on its own: two to
// take over may need the same stand-in. Those who have none,
// those who receive several candidates at once, and those an interview goes on
// without, are left out.
func (p *Problem) Uncovered(o Options, s *Schedule) ([]Uncovered, error) {
	full, err := p.withDefaults(o)
	if err != nil {
		return nil, err
	}

	if err := p.check(full); err != nil {
		return nil, err
	}

	if err := wellFormed(p, s); err != nil {
		return nil, err
	}

	if err := p.checkCovers(); err != nil {
		return nil, err
	}

	return p.uncovered(full, s), nil
}

// ToCover lists the interviews of schedule s where somebody may be asked to
// take the place of recruiter h: what MinUncovered counts, covered or not.
func (p *Problem) ToCover(s *Schedule, h int) []int {
	var out []int

	mine := make([][]int, len(p.Candidates))
	for r := range p.Requests {
		mine[p.Requests[r].Candidate] = append(mine[p.Requests[r].Candidate], r)
	}

	for i, iv := range s.Interviews {
		if slices.Contains(iv.Recruiters, h) && slices.ContainsFunc(p.placesOf(iv, mine[iv.Candidate]), func(pl place) bool { return pl.of == h }) {
			out = append(out, i)
		}
	}

	return out
}

// checkCovers refuses the problems where MinUncovered cannot tell who is free:
// a stand-in an hour away is not.
func (p *Problem) checkCovers() error {
	switch {
	case len(p.Travel.Journeys) > 0 || p.Travel.Default != nil || len(p.Links) > 0:
		return fmt.Errorf("planning: %s does not count the journeys of the stand-ins: leave one or the other out", MinUncovered)
	case p.hasDesks():
		return fmt.Errorf("planning: %s does not know the desks of a recruiter who has several: leave one or the other out", MinUncovered)
	}

	return nil
}

// covers tells whether somebody may be asked to stand in for recruiter h.
func (p *Problem) covers(h int) bool { return len(p.Recruiters[h].StandIns) > 0 && !p.sits(h) }

func (p *Problem) uncovered(o Options, s *Schedule) []Uncovered {
	var out []Uncovered

	d := newCover(p, o, s, Absence{})
	hours := make([][]Interval, len(p.Recruiters))
	with := make([][]Interval, len(p.Recruiters)) // the interviews of each

	for h := range p.Recruiters {
		hours[h] = availability(p.Recruiters[h].Availability, o)
	}

	for _, iv := range s.Interviews {
		for _, h := range iv.Recruiters {
			with[h] = append(with[h], Interval{iv.Start, iv.End})
		}
	}

	free := func(k, led int, iv Interview) bool {
		r := &p.Recruiters[k]

		return inside(hours[k], iv.Start, iv.End) && (r.MaxMeetings == 0 || d.met[k]+led <= r.MaxMeetings) &&
			!overlaps(with[k], iv.Start-r.MinGap, iv.End+r.MinGap) && !d.isGone(k, Interval{iv.Start, iv.End}) &&
			(r.MaxPerDay == 0 || daysHeld(s, k)[dayOf(iv.Start)] < r.MaxPerDay)
	}

	for i, iv := range s.Interviews {
		for _, pl := range p.placesOf(iv, d.mine[iv.Candidate]) {
			if !slices.ContainsFunc(pl.by, func(k int) bool { return free(k, pl.led, iv) }) {
				out = append(out, Uncovered{i, pl.of})
			}
		}
	}

	return out
}

// place is one to cover in an interview: that of a recruiter, the stand-ins who
// may take it, and how many meetings of theirs it makes (see
// Recruiter.MaxMeetings).
type place struct {
	of  int
	by  []int
	led int
}

// placesOf lists the places to cover in interview iv of a candidate whose
// requests are mine: not those of the people the interview goes on without, a
// guest or the member of a team, nor of those nobody may be asked to stand in
// for. Who may take one is as Replace has it: the stand-ins, and those of
// whoever it was held for first.
func (p *Problem) placesOf(iv Interview, mine []int) []place {
	var out []place

	d := cover{p: p, mine: make([][]int, iv.Candidate+1)}
	d.mine[iv.Candidate] = mine

	for _, h := range iv.Recruiters {
		if p.sits(h) {
			continue
		}

		asked := slices.Clone(p.Recruiters[h].StandIns)
		led := 0

		for _, r := range iv.Requests {
			if p.Requests[r].Recruiter == h {
				led++
			}

			for _, sub := range p.Requests[r].StandsFor {
				if sub.By == h {
					asked = append(asked, p.Recruiters[sub.Away].StandIns...)
				}
			}
		}

		d.a = Absence{Recruiters: []int{h}}
		if len(asked) == 0 || d.goesOnWithout(iv) != nil {
			continue
		}

		// Somebody who receives several at once may want a larger room, or more of
		// them.
		out = append(out, place{h, slices.DeleteFunc(asked, func(k int) bool {
			return k == h || p.sits(k) && (len(p.Rooms) > 0 || p.Recruiters[k].MinCapacity > 1) || d.standIn(iv, h, k) != nil
		}), led})
	}

	return out
}

// coverDoubts reports MinUncovered when it counts nothing: no recruiter has a
// stand-in.
func (p *Problem) coverDoubts(o Options) []Doubt {
	if !slices.Contains(o.Objectives, MinUncovered) {
		return nil
	}

	for h := range p.Recruiters {
		if p.covers(h) {
			return nil
		}
	}

	return []Doubt{{
		About: "objectives",
		Text: fmt.Sprintf("%q and no recruiter who receives one candidate at a time has stand-ins: it counts nothing — "+
			"write who may stand in for them (stand-ins)", MinUncovered.String()),
	}}
}

// ungranted is the value of MinUnpreferredHours, of MinUncovered or of
// MinBusiestDays.
func ungranted(p *Problem, o Options, s *Schedule, obj Objective) int {
	switch obj {
	case MinUncovered:
		return len(p.uncovered(o, s))
	case MinBusiestDays:
		return busiestDays(p, s)
	default:
		return unpreferred(p, s)
	}
}

// ungranted is what a placement counts on MinUnpreferredHours, MinUncovered or
// MinBusiestDays.
func (n *node) ungranted(obj Objective) int {
	switch obj {
	case MinUncovered:
		return n.bare
	case MinBusiestDays:
		return n.busier
	default:
		return n.wishes
	}
}

// covering is what the search knows of the stand-ins, for MinUncovered. Who is
// free depends on everybody: what an interview changes is counted again, and
// nothing else, when the score is asked for.
type covering struct {
	places [][]place // [option]: those to cover
	away   [][]int   // [option]: those whose place somebody holds in it (Request.StandsFor)
	kept   []keptPlaces
	from   [][]int   // [recruiter][slot]: with an interview that starts there, the first slot that is to be free, for their gap
	until  [][]int   // [recruiter][slot]: with one that ends before it, the slot after the last
	there  [][]int32 // [recruiter][slot]: how many slots from there on they are available
	needs  [][]int   // [recruiter]: those whose places they may take
	gone   []bitset  // [recruiter]: when somebody holds their place; nil when nobody does
	goneBy [][]int16 // [recruiter][slot]: how many people do

	at    [][]int32 // [recruiter][slot]: the option whose interview starts there, from 1
	bare  []int     // [unit]: the places that nobody could take
	total int       // their sum
	stale []bool    // [unit]: bare is to be counted again
	todo  []int     // the units of stale
}

// keptPlaces are those of an interview kept as it is, from a slot to another.
type keptPlaces struct {
	places   []place
	from, to int
}

// indexCovers prepares the count of MinUncovered.
func (s *searcher) indexCovers() {
	if s.coverAt < 0 {
		return
	}

	p, n, slots, step := s.in.p, len(s.in.p.Recruiters), s.in.g.slots, s.in.g.step
	v := &covering{
		places: make([][]place, len(s.in.options)), away: make([][]int, len(s.in.options)), from: make([][]int, n), until: make([][]int, n),
		needs: make([][]int, n), at: make([][]int32, n), bare: make([]int, n*s.days), stale: make([]bool, n*s.days),
	}
	s.cover = v

	for h := range v.at {
		v.at[h] = make([]int32, slots)
	}

	for o := range s.in.options {
		opt := &s.in.options[o]
		v.places[o] = p.placesOf(Interview{
			Candidate: opt.candidate, Recruiters: opt.recruiters, Requests: opt.requests, End: time.Duration(opt.length) * step,
		}, s.in.requestsOf[opt.candidate])
		v.asks(v.places[o])
		v.away[o] = s.awayOf(opt.requests)
	}

	all := make([][]Interval, n)

	for k := range p.Recruiters {
		all[k] = append([]Interval{}, availability(p.Recruiters[k].Availability, s.in.o)...)
		v.from[k], v.until[k] = make([]int, slots), make([]int, slots+1)
		gap := int((p.Recruiters[k].MinGap + time.Minute - 1) / time.Minute)

		for t := range slots {
			first := t
			for first > 0 && s.endMinutes(first-1, 1) > s.in.minute[t]-gap {
				first--
			}

			last := t + 1
			for last < slots && s.in.minute[last] < s.endMinutes(t, 1)+gap {
				last++
			}

			v.from[k][t], v.until[k][t+1] = first, last
		}
	}

	v.there = s.wishes(all)
}

// asks notes who may be asked to take some places.
func (v *covering) asks(places []place) {
	for _, pl := range places {
		for _, k := range pl.by {
			if !slices.Contains(v.needs[k], pl.of) {
				v.needs[k] = append(v.needs[k], pl.of)
			}
		}
	}
}

// awayOf lists the recruiters whose place somebody holds in requests, and
// readies the count of when.
func (s *searcher) awayOf(requests []int) []int {
	var out []int

	for _, r := range requests {
		for _, sub := range s.in.p.Requests[r].StandsFor {
			out = append(out, sub.Away)
		}
	}

	if len(out) > 0 && s.cover.gone == nil {
		s.cover.gone, s.cover.goneBy = make([]bitset, len(s.in.p.Recruiters)), make([][]int16, len(s.in.p.Recruiters))
		for k := range s.cover.gone {
			s.cover.gone[k], s.cover.goneBy[k] = newBitset(s.in.g.slots), make([]int16, s.in.g.slots)
		}
	}

	return out
}

// keepCovers counts an interview kept as it is, held in the slots from from to
// to.
func (s *searcher) keepCovers(iv Interview, from, to int) {
	places := s.in.p.placesOf(iv, s.in.requestsOf[iv.Candidate])
	s.cover.asks(places)
	s.cover.kept = append(s.cover.kept, keptPlaces{places, from, to})

	for _, k := range s.awayOf(iv.Requests) {
		s.cover.replaced(k, from, to, true)
	}
}

// replaced notes that somebody holds the place of recruiter k from a slot to
// another, or no longer: two people may at once, in two interviews.
func (v *covering) replaced(k, from, to int, held bool) {
	for t := from; t < to; t++ {
		if held {
			v.goneBy[k][t]++
		} else {
			v.goneBy[k][t]--
		}

		v.gone[k].set(t, t+1, v.goneBy[k][t] > 0)
	}
}

// noteCovers tells the count of MinUncovered that an interview of option o is
// held at slot t, or no longer.
func (s *searcher) noteCovers(o, t int, busy bool) {
	v, opt := s.cover, &s.in.options[o]

	for _, h := range opt.recruiters {
		v.at[h][t] = 0
		if busy {
			v.at[h][t] = int32(o) + 1 //nolint:gosec // fewer options than an int32 holds
		}

		s.recountCovers(s.unit(h, t))
		s.recountNeeds(h, t)
	}

	for _, k := range v.away[o] {
		v.replaced(k, t, t+opt.length, busy)
		s.recountNeeds(k, t)
	}
}

// recountNeeds has the places that stand-in k may take counted again, after a
// change at slot t: those of the day, or of all the days when their gap or the
// most they hold goes over the nights.
func (s *searcher) recountNeeds(k, t int) {
	r := &s.in.p.Recruiters[k]

	for _, h := range s.cover.needs[k] {
		if r.MaxMeetings == 0 && r.MinGap == 0 {
			s.recountCovers(s.unit(h, t))

			continue
		}

		for d := range s.days {
			s.recountCovers(h*s.days + d)
		}
	}
}

func (s *searcher) recountCovers(u int) {
	if v := s.cover; !v.stale[u] {
		v.stale[u] = true
		v.todo = append(v.todo, u)
	}
}

// countUncovered is the value of MinUncovered, for score.
func (s *searcher) countUncovered() int {
	v := s.cover

	for _, u := range v.todo {
		h, d := u/s.days, u%s.days
		n := 0

		for t := d * s.perDay; t < (d+1)*s.perDay; t++ {
			if v.at[h][t] == 0 {
				continue
			}

			o := int(v.at[h][t]) - 1
			for _, pl := range v.places[o] {
				if pl.of == h && !s.covered(pl, t, s.in.options[o].length) {
					n++
				}
			}
		}

		v.total += n - v.bare[u]
		v.bare[u], v.stale[u] = n, false
	}

	v.todo = v.todo[:0]
	total := v.total

	for _, kept := range v.kept {
		for _, pl := range kept.places {
			if !s.covered(pl, kept.from, kept.to-kept.from) {
				total++
			}
		}
	}

	return total
}

// covered tells whether somebody may take a place in an interview of length
// slots from slot t.
func (s *searcher) covered(pl place, t, length int) bool {
	return slices.ContainsFunc(pl.by, func(k int) bool { return s.standsFree(k, pl.led, t, length) })
}

// standsFree tells whether stand-in k is there and free for an interview of
// length slots from slot t, which makes led meetings of theirs.
func (s *searcher) standsFree(k, led, t, length int) bool {
	v := s.cover
	if int(v.there[k][t]) < length || !s.busy[k].free(v.from[k][t], v.until[k][t+length]) {
		return false
	}

	// Away that day, when somebody holds their place and they hold nothing
	// else, or then (see cover.isGone).
	if v.gone != nil {
		day := s.in.day[t] * s.perDay
		if !v.gone[k].free(day, day+s.perDay) && (s.dayMeets[s.unit(k, t)] == 0 || !v.gone[k].free(t, t+length)) {
			return false
		}
	}

	if len(s.dayMostR) > 0 && s.dayMostR[k] > 0 && s.dayMeets[s.unit(k, t)] >= s.dayMostR[k] {
		return false
	}

	most := s.in.p.Recruiters[k].MaxMeetings

	return most == 0 || s.withMeetings[k]+led <= most
}

// uncoverIncrease is the growth of MinUncovered, near enough to guide the
// placement, when option o is held at slot t: its own places that nobody may
// take, and those of the others whose only stand-in it keeps busy.
func (s *searcher) uncoverIncrease(o, t int) int {
	opt, n := &s.in.options[o], 0

	for _, at := range s.cover.places[o] {
		if !s.covered(at, t, opt.length) {
			n++
		}
	}

	for _, k := range opt.recruiters {
		for _, h := range s.cover.needs[k] {
			if s.busy[h].free(t, t+opt.length) || !s.standsFree(k, 0, t, opt.length) {
				continue
			}

			if !slices.ContainsFunc(s.in.p.Recruiters[h].StandIns, func(other int) bool { return other != k && s.standsFree(other, 0, t, opt.length) }) {
				n++
			}
		}
	}

	return n
}

// coverBound is a number of places that no schedule covers, when it holds the
// candidates sure and, with most, every candidate as many meetings as a plan of
// theirs can hold (see useBounds): those of the interviews that nobody may take
// whenever they are, the days of the stand-ins empty.
func (s *searcher) coverBound(most bool, sure []bool) int {
	total := 0

	for c, need := range s.needMask {
		opts := s.optionsOf[c]
		if k := bits.OnesCount64(s.fullMask[c]); s.pinned[c] || s.possible[c]&need != need || !most && !sure[c] ||
			k == 0 || k > maxFewest || (1<<k)*len(opts) > loadBoundWork {
			continue
		}

		weight := make([]int32, len(opts))

		for i, o := range opts {
			opt := &s.in.options[o]

			for _, at := range s.cover.places[o] {
				if !slices.ContainsFunc(at.by, func(k int) bool {
					return slices.ContainsFunc(opt.starts, func(t int) bool { return int(s.cover.there[k][t]) >= opt.length })
				}) {
					weight[i]++
				}
			}
		}

		if least, ok := s.leastOf(c, most, weight, 1); ok {
			total += least[0]
		}
	}

	return total
}
