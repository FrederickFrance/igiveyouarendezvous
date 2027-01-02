package planning

import (
	"slices"
	"sort"
)

// minResequenced is the fewest interviews a day must hold for resequence to
// re-time it: a shorter day gains nothing, and insertion handles it better.
const minResequenced = 4

// unit is what a retiming moves as one piece: one interview of a candidate
// or, when the gaps tie the interviews of a candidate together, all those
// of the day.
type unit struct {
	candidate int
	options   []int
	start     int // where it started, for the order
}

// retiming rebuilds one day of the schedule: it takes its interviews in the
// order of their starts, moves one of them elsewhere in this order, and
// places them again one by one, each at the earliest time of the day that
// the people and the gaps allow.
//
// Ruin and recreate inserts a candidate where the others leave room; a
// retiming makes the others move, which packs a busy day much tighter.
type retiming struct {
	s        *searcher
	day      int
	from, to int      // the slots of the day
	units    []unit   // what moves, in the order to place them
	people   []int    // the candidates with an interview that day
	pending  []unit   // units whose turn has not come (ranks, meetings)
	held     []placed // the interviews marked busy ahead of the plans
	windows  []window // scratch

	// chain holds, per candidate, the interviews of the earlier days and
	// then the new ones; after holds those of the later days, which never
	// move; masks holds the parts of chain, and all those of the whole
	// plan, as it was.
	chain map[int][]placed
	after map[int][]placed
	masks map[int]uint64
	all   map[int]uint64
}

// resequence re-times a random day. The plans of the other days stay as
// they are. It reports whether it changed the schedule; when some interview
// finds no place, nothing changes.
func (s *searcher) resequence() bool {
	// Re-timing a day moves interviews one by one: with sittings, where
	// several candidates share one time, it is left to the other moves.
	if s.sit != nil {
		return false
	}

	day, ok := s.busyDay()
	if !ok {
		return false
	}

	r := &retiming{
		s:     s,
		day:   day,
		from:  day * s.perDay,
		to:    (day+1)*s.perDay - 1,
		chain: map[int][]placed{},
		after: map[int][]placed{},
		masks: map[int]uint64{},
		all:   map[int]uint64{},
	}

	if !r.collect() {
		return false
	}

	r.reorder()
	r.empty()

	// The interviews put back are in the chains until the retiming is
	// over, and not in the plans: the order between candidates must see
	// them there.
	s.ahead = r.chain
	done := r.fill()
	s.ahead = nil

	for _, pl := range r.held {
		s.hold(s.in.options[pl.option].candidate, pl, false)
	}

	if !done {
		s.undo()

		return false
	}

	for _, c := range r.people {
		s.set(c, slices.Concat(r.chain[c], r.after[c]))
	}

	return true
}

// collect splits the plans of the day into what moves and what does not. It
// reports whether the day holds enough interviews to be worth re-timing.
func (r *retiming) collect() bool {
	s := r.s
	tied := s.in.o.MaxGap.Days == 0 && s.in.o.MaxGap.Duration != NoLimit

	for c, plan := range s.plans {
		if len(plan) == 0 || s.pinned[c] {
			continue
		}

		if !slices.ContainsFunc(plan, func(pl placed) bool { return pl.start >= r.from && pl.start <= r.to }) {
			continue
		}

		// A copy sorted in place, in a buffer kept for it rather than a new
		// slice per candidate per move: collecting the iterator into one
		// came to a fifth of all the garbage the search made. The buffer
		// serves one candidate at a time, and nothing below outlives the
		// turn of the candidate it belongs to.
		s.sorted = append(s.sorted[:0], plan...)
		slices.SortFunc(s.sorted, func(a, b placed) int { return a.start - b.start })
		plan = s.sorted

		r.people = append(r.people, c)

		var block []int

		for _, pl := range plan {
			r.all[c] |= s.optMask[pl.option]

			switch {
			case pl.start < r.from:
				r.chain[c] = append(r.chain[c], pl)
				r.masks[c] |= s.optMask[pl.option]
			case pl.start > r.to:
				r.after[c] = append(r.after[c], pl)
			case tied: // the interviews of the day move together
				block = append(block, pl.option)
			default:
				r.units = append(r.units, unit{c, []int{pl.option}, pl.start})
			}
		}

		if len(block) > 0 {
			first := plan[slices.IndexFunc(plan, func(pl placed) bool { return pl.start >= r.from })]
			r.units = append(r.units, unit{c, block, first.start})
		}
	}

	return len(r.units) >= minResequenced
}

// reorder puts the units in the order of their starts, those that start
// together in a random order among themselves, and then moves one of them
// elsewhere in this order, or swaps two.
//
// The order comes out of counting the slots and not out of a sort. The
// starts are slots of one day, so there are few of them and they are known,
// where shuffling the units and sorting them again on every move cost a
// seventh of the whole search to produce an order that is nearly the same
// every time. The counting is O(units + slots) and the shuffling is kept,
// but only among the units that really do start together, which is all the
// shuffle was ever for: their order decides who gets the earliest place
// when they cannot all have it.
func (r *retiming) reorder() {
	rnd, units := r.s.rnd, r.units
	slots := r.to - r.from + 1

	bucket := r.s.bucket
	if cap(bucket) < slots {
		bucket = make([]int, slots)
	}

	bucket = bucket[:slots]
	clear(bucket)
	r.s.bucket = bucket

	for _, u := range units {
		bucket[u.start-r.from]++
	}

	total := 0
	for at, n := range bucket {
		total += n
		bucket[at] = total // the end of the bucket, for now
	}

	byStart := r.s.byStart
	if cap(byStart) < len(units) {
		byStart = make([]unit, len(units))
	}

	byStart = byStart[:len(units)]
	copy(byStart, units)
	r.s.byStart = byStart

	for _, u := range byStart {
		at := u.start - r.from
		bucket[at]-- // walked down to the start of the bucket
		units[bucket[at]] = u
	}

	for at := range slots {
		end := total
		if at+1 < slots {
			end = bucket[at+1]
		}

		if start := bucket[at]; end-start > 1 {
			rnd.Shuffle(end-start, func(i, j int) {
				units[start+i], units[start+j] = units[start+j], units[start+i]
			})
		}
	}

	i, j := rnd.IntN(len(units)), rnd.IntN(len(units))

	if rnd.IntN(3) == 0 {
		units[i], units[j] = units[j], units[i]

		return
	}

	u := units[i]
	units = slices.Delete(units, i, i+1)
	r.units = slices.Insert(units, j, u)
}

// empty removes the interviews of the day, keeping those of the other days:
// the new ones must respect them.
func (r *retiming) empty() {
	for _, c := range r.people {
		rest := slices.Concat(r.chain[c], r.after[c])
		if len(rest) == 0 {
			rest = nil
		}

		r.s.set(c, rest)
	}
}

// fill places the units in their order, each as early as it fits, and
// reports whether the whole day found a place.
func (r *retiming) fill() bool {
	for _, u := range r.units {
		if !r.ready(u) { // its turn comes after another of the same candidate
			r.pending = append(r.pending, u)

			continue
		}

		if !r.place(u) {
			return false
		}

		if !r.release(u.candidate) {
			return false
		}
	}

	return len(r.pending) == 0 && r.follows()
}

// release places the units of candidate c that were waiting for the one
// just placed.
func (r *retiming) release(c int) bool {
	for again := true; again; {
		again = false

		for k, u := range r.pending {
			if u.candidate == c && r.ready(u) {
				r.pending = slices.Delete(r.pending, k, k+1)
				again = true

				if !r.place(u) {
					return false
				}

				break
			}
		}
	}

	return true
}

// ready tells whether every interview that u must follow is placed: what
// its candidate needs before it, and whatever else they hold of a lower
// rank, such as a guest who came.
func (r *retiming) ready(u unit) bool {
	o, c := u.options[0], u.candidate

	return (r.s.before[o]|r.s.lower[o]&r.all[c])&^r.masks[c] == 0
}

// follows tells whether the interviews of the later days still come after
// the new ones.
func (r *retiming) follows() bool {
	for _, c := range r.people {
		if len(r.after[c]) == 0 {
			continue
		}

		chain := r.chain[c]
		last, next := chain[len(chain)-1], r.after[c][0]

		w, ok := r.s.windowOn(r.windows[:0], last, r.s.in.day[next.start])
		if !ok || next.start < w.from || next.start > w.to {
			return false
		}
	}

	return true
}

// place puts the interviews of u at the earliest time of the day that the
// people and the gaps allow, after the ones already placed for its
// candidate.
func (r *retiming) place(u unit) bool {
	s, c := r.s, u.candidate
	cur := r.chain[c]

	// The chain so far and the interviews of the later days, for the gaps
	// of a recruiter this candidate meets twice.
	others := cur
	if len(r.after[c]) > 0 {
		others = slices.Concat(cur, r.after[c])
	}

	w := window{r.from, r.to}

	if len(cur) > 0 {
		var ok bool

		if w, ok = s.windowOn(r.windows[:0], cur[len(cur)-1], r.day); !ok {
			return false
		}
	}

	for t := w.from; ; t++ {
		t, ok := s.quickest(u.options[0], t, w.to, others)
		if !ok {
			return false
		}

		block, ok := r.grow(u, cur, placed{u.options[0], t})
		if !ok {
			continue
		}

		for _, pl := range block[len(cur):] {
			s.hold(c, pl, true)
			r.held = append(r.held, pl)
			r.masks[c] |= s.optMask[pl.option]
		}

		r.chain[c] = block

		return true
	}
}

// grow appends to cur the interviews of u, the first one at first and each
// next as early as the gaps allow. A block that does not fit starts later.
func (r *retiming) grow(u unit, cur []placed, first placed) ([]placed, bool) {
	s := r.s
	block := make([]placed, 0, len(cur)+len(u.options))
	block = append(append(block, cur...), first)

	for _, o := range u.options[1:] {
		next, ok := s.windowOn(r.windows[:0], block[len(block)-1], r.day)
		if !ok {
			return nil, false
		}

		at, ok := s.quickest(o, next.from, next.to, slices.Concat(block, r.after[u.candidate]))
		if !ok {
			return nil, false
		}

		block = append(block, placed{o, at})
	}

	return block, true
}

// busyDay returns the day of a random interview that may move.
func (s *searcher) busyDay() (int, bool) {
	var served []int

	for c, plan := range s.plans {
		if len(plan) > 0 && !s.pinned[c] {
			served = append(served, c)
		}
	}

	if len(served) == 0 {
		return 0, false
	}

	plan := s.plans[served[s.rnd.IntN(len(served))]]

	return s.in.day[plan[s.rnd.IntN(len(plan))].start], true
}

// windowOn returns the slots of day where the interview after last, of the
// same candidate, may start.
func (s *searcher) windowOn(buf []window, last placed, day int) (window, bool) {
	for _, w := range s.windows(buf, last.start, last.start+s.in.options[last.option].length) {
		if s.in.day[w.from] == day {
			return w, true
		}
	}

	return window{}, false
}

// hold sets or clears the busy slots of one interview, ahead of the plans.
// It is the second place that occupies slots, beside mark, so it owes the
// room count the same upkeep: a retiming that held interviews without
// counting them read a stale count and packed a day past its rooms.
func (s *searcher) hold(_ int, pl placed, busy bool) {
	opt := &s.in.options[pl.option]

	if s.cover != nil {
		s.noteCovers(pl.option, pl.start, busy)
	}

	// The meetings of a recruiter too: a retiming that let go of an
	// interview while it still counted it found its recruiter at their most
	// and put it nowhere.
	if s.withMeetings != nil {
		for _, r := range opt.requests {
			if busy {
				s.withMeetings[s.in.p.company(s.in.p.Requests[r].Recruiter)]++
			} else {
				s.withMeetings[s.in.p.company(s.in.p.Requests[r].Recruiter)]--
			}
		}
	}

	for _, h := range opt.recruiters {
		s.busy[h].set(pl.start, pl.start+opt.length, busy)

		if busy {
			s.meets[h]++
			s.dayMeets[s.unit(h, pl.start)]++

			s.own(h, pl.start, pl.start+opt.length, opt.place)
		} else {
			s.meets[h]--
			s.dayMeets[s.unit(h, pl.start)]--
		}
	}

	if s.atSlot != nil {
		s.occupy(pl.start, pl.start+opt.length, busy)
	}

	if s.count != nil {
		s.count.count(s.count.kind[pl.option], pl.start, pl.start+opt.length, busy)
	}
}

// quickest is nextFree for a busy day: it returns the earliest start of
// option o in [from, latest], and jumps over the busy slots rather than
// trying every start.
func (s *searcher) quickest(o, from, latest int, plan []placed) (int, bool) {
	opt := &s.in.options[o]
	starts := opt.starts

	for i := sort.SearchInts(starts, from); i < len(starts) && starts[i] <= latest; {
		t := starts[i]

		if next := s.busyUntil(opt, t); next > t {
			i += sort.SearchInts(starts[i:], next)

			continue
		}

		if s.free(o, t) && s.clearOfChain(o, t, plan) {
			return t, true
		}

		i++
	}

	return 0, false
}

// busyUntil returns the slot after the last busy slot of the recruiters of
// opt in the slots of an interview starting at t, or t when they are free.
func (s *searcher) busyUntil(opt *option, t int) int {
	next := t

	for _, h := range opt.recruiters {
		busy := s.busy[h]
		for u := t + opt.length - 1; u >= next; u-- {
			if busy.has(u) {
				next = u + 1

				break
			}
		}
	}

	return next
}
