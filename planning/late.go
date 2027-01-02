package planning

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

// This file sets a day again that runs late: the interviews still to come
// wait for those before them, as little as they can. In a workshop, it is the
// right-shift rescheduling (Vieira et al., 2003).
//
// Reference:
//   - Vieira, G. E., Herrmann, J. W., & Lin, E. (2003). Rescheduling
//     manufacturing systems: A framework of strategies, policies, and methods.
//     Journal of Scheduling, 6(1), 39–62.
//     https://doi.org/10.1023/A:1022235519958

// Late is a delay on the day of the interviews.
type Late struct {
	// Now is the time it is, in the period: the interviews that have begun
	// stay where they are.
	Now time.Duration
	// By is how late: the interviews under way end that much after their
	// time, or else the next ones start that much after theirs.
	By time.Duration
	// Recruiter and Candidate are the one who is late, below zero for
	// neither, and everybody is late when both are.
	Recruiter, Candidate int
}

// Postponed is a schedule set again after a delay.
type Postponed struct {
	// Schedule is the schedule given, with the interviews of the day at
	// their new times, in the order of time, and without those of Out.
	Schedule *Schedule
	// Moved are the interviews that changed, as they were, in the order of
	// their new times, and To their new times.
	Moved []Interview
	To    []Interval
	// Out are the interviews that no longer fit in the day, as they were,
	// and Why says of each when it would be held at best, and who or which
	// room is not available then.
	Out []Interview
	Why []string
	// After is the candidate the late one now comes after, who is received
	// in the meantime, or -1 when the order is the one of before.
	After int
}

// Postpone sets the rest of the day of schedule s again after a delay. Each
// interview keeps its people, its room and its place in the order, and
// starts at its time or, when it cannot, as soon as those before it are over:
// no schedule that keeps the order lets anybody start earlier. (With a number
// of rooms, Options.Rooms, and no names, each takes the first one that is
// free, in the same order.) The waits, the breaks and the ends of the
// availabilities take the delay in; an interview that would go past the end
// of somebody's day is left out. The late candidate alone lets others go
// before them, or a sitting begin without them, when that leaves fewer out or
// has fewer people to tell.
//
// What no longer holds on such a day is let go: a candidate may wait between
// two interviews longer than Options.MaxGap, and over a break, and one whose
// last interview is left out has had the others.
func Postpone(p *Problem, opts Options, s *Schedule, l Late) (*Postponed, error) {
	if err := p.given(opts); err != nil {
		return nil, err
	}

	o, err := p.withDefaults(opts)
	if err != nil {
		return nil, err
	}

	if err := wellFormed(p, s); err != nil {
		return nil, err
	}

	switch {
	case l.By <= 0:
		return nil, errors.New("planning: a delay is more than nothing")
	case l.Now < 0 || l.Now >= time.Duration(o.days())*DayLength:
		return nil, errors.New("planning: the time it is is out of the period")
	case l.Recruiter >= len(p.Recruiters) || l.Candidate >= len(p.Candidates):
		return nil, errors.New("planning: nobody is late under that number")
	}

	d := newLateDay(p, o, s, l)
	if len(d.late) == 0 {
		return nil, errNoneLeft
	}

	best := d.settle(d.order)

	if l.Candidate >= 0 {
		best = d.letOthersGo(best)
	}

	best = beginWithout(best)

	return best.day.postponed(s, best), nil
}

var errNoneLeft = errors.New("planning: no interview is under way or still to come that day for whoever is late")

// block is what is held together: an interview, or those of a sitting.
type block struct {
	interviews []int // in the schedule
	at         Interval
	begun      bool
	resources  []resource
	free       []Interval // when it may be held
}

// resource is what one interview at a time may use, or several: one of the
// rooms, one of the desks.
type resource struct {
	kind, number, part int
}

const (
	aCandidate = iota
	aRecruiter
	aRoom
)

type lateDay struct {
	p      *Problem
	o      Options
	s      *Schedule
	j      journeys
	breaks []Interval
	blocks []block
	order  []int        // the blocks, by the time they were told
	late   map[int]bool // the blocks that are late themselves
	by     time.Duration
	of     int              // the candidate who is late, or -1
	many   map[resource]int // how many interviews may use it at once, when more than one
	alone  []int            // the interviews left out of their sitting, which begins without them
}

func newLateDay(p *Problem, o Options, s *Schedule, l Late) *lateDay {
	d := &lateDay{p: p, o: o, s: s, j: p.journeys(), late: map[int]bool{}, by: l.By, of: l.Candidate, many: map[resource]int{}}
	day := Interval{Start: l.Now, End: l.Now}.Day()
	d.breaks = o.everyDay(o.Breaks)

	together := map[string]int{}

	for i, iv := range s.Interviews {
		at := Interval{iv.Start, iv.End}
		if at.Day() != day {
			continue
		}

		key := fmt.Sprint(at, iv.Recruiters, iv.Room, iv.Desk)
		sitting := slices.ContainsFunc(iv.Recruiters, p.sits)

		if b, ok := together[key]; ok && sitting {
			d.blocks[b].interviews = append(d.blocks[b].interviews, i)

			continue
		}

		together[key] = len(d.blocks)
		d.blocks = append(d.blocks, block{interviews: []int{i}, at: at, begun: iv.Start <= l.Now})
	}

	d.order = make([]int, len(d.blocks))
	for b := range d.blocks {
		d.order[b] = b
	}

	slices.SortStableFunc(d.order, func(a, b int) int { return cmp.Compare(d.blocks[a].at.Start, d.blocks[b].at.Start) })

	d.share()
	d.find(l)

	return d
}

// share gives each block what it uses, and the times it may be held at.
func (d *lateDay) share() {
	// One of the rooms, when only their number is known, or when the room of
	// some interview is not of the problem any more.
	anyRoom, rooms := resource{kind: aRoom}, d.o.Rooms

	if slices.ContainsFunc(d.blocks, func(bl block) bool { return d.s.Interviews[bl.interviews[0]].Room == 0 }) {
		rooms = max(rooms, len(d.p.Rooms))
	}

	d.many[anyRoom] = rooms

	for _, b := range d.order {
		bl := &d.blocks[b]
		first := d.s.Interviews[bl.interviews[0]]

		bl.free = without([]Interval{{bl.at.Start - bl.at.Start%DayLength, bl.at.Start - bl.at.Start%DayLength + DayLength}}, d.breaks)

		for _, i := range bl.interviews {
			iv := d.s.Interviews[i]
			bl.resources = append(bl.resources, resource{kind: aCandidate, number: iv.Candidate})
			bl.free = intersect(bl.free, availability(d.p.Candidates[iv.Candidate].Availability, d.o))

			for _, r := range iv.Requests {
				if a := d.p.Requests[r].Availability; a != nil {
					bl.free = intersect(bl.free, availability(a, d.o))
				}
			}
		}

		for _, h := range first.Recruiters {
			of := resource{kind: aRecruiter, number: h}
			bl.free = intersect(bl.free, availability(d.p.Recruiters[h].Availability, d.o))

			switch {
			case d.p.Recruiters[h].Desks <= 1:
			case first.Desk > 0:
				of.part = first.Desk
			default:
				d.many[of] = d.p.Recruiters[h].Desks
			}

			bl.resources = append(bl.resources, of)
		}

		if rooms > 0 {
			bl.resources = append(bl.resources, anyRoom)
		}

		if first.Room > 0 && first.Room <= len(d.p.Rooms) {
			bl.resources = append(bl.resources, resource{kind: aRoom, number: first.Room})

			if own := d.p.Rooms[first.Room-1].Availability; own != nil {
				bl.free = intersect(bl.free, availability(own, d.o))
			}
		}

		// The time told is one that holds, whatever the file says since.
		bl.free, _ = normalize(append(bl.free, bl.at), d.o.days())
	}
}

// find finds the blocks that are late themselves: those under way of who is
// late, or else their next one, and the next ones of all when nothing of
// everybody's is under way.
func (d *lateDay) find(l Late) {
	concerns := func(b int) bool {
		return l.Recruiter < 0 && l.Candidate < 0 || slices.ContainsFunc(d.blocks[b].resources, func(r resource) bool {
			return r.kind == aRecruiter && r.number == l.Recruiter || r.kind == aCandidate && r.number == l.Candidate
		})
	}

	for _, b := range d.order {
		if bl := &d.blocks[b]; bl.begun && bl.at.End > l.Now && concerns(b) {
			d.late[b] = true
		}
	}

	if len(d.late) > 0 {
		return
	}

	next := time.Duration(-1)

	for _, b := range d.order {
		if bl := &d.blocks[b]; !bl.begun && concerns(b) && (next < 0 || bl.at.Start == next) {
			d.late[b], next = true, bl.at.Start
		}
	}
}

// settled is a day set again: the start of each block, at best for those
// out.
type settled struct {
	day   *lateDay
	order []int
	start []time.Duration
	out   []bool
	after int
}

// settle sets the blocks in an order: one after the other, each as early as
// those before it let it. Whoever is before only ever pushes a block later,
// so each is at the least of its starts among all the days of that order.
func (d *lateDay) settle(order []int) *settled {
	st := &settled{day: d, order: slices.Clone(order), start: make([]time.Duration, len(d.blocks)), out: make([]bool, len(d.blocks)), after: -1}

	for i, b := range order {
		bl := &d.blocks[b]
		at := bl.at.Start

		if bl.begun {
			st.start[b] = at

			continue
		}

		if d.late[b] {
			at += d.by
		}

		before := slices.DeleteFunc(slices.Clone(order[:i]), func(a int) bool { return st.out[a] })

		for _, a := range before {
			at = max(at, d.waits(a, b, d.end(a, st)))
		}

		start, ok := d.fit(b, at)
		for ok { // then until one of the rooms, or of the desks, is free
			free := d.whenFree(b, start, before, st)
			if free == start {
				break
			}

			start, ok = d.fit(b, free)
		}

		if !ok {
			st.out[b], start = true, at
		}

		st.start[b] = start
	}

	return st
}

// end is when block a is over.
func (d *lateDay) end(a int, st *settled) time.Duration {
	end := st.start[a] + d.length(a)
	if d.blocks[a].begun && d.late[a] {
		end += d.by
	}

	return end
}

// whenFree returns start when block b, started then, finds free one of each
// of what several may use at once; else the first end, among those who use
// it meanwhile, when it may be tried again.
func (d *lateDay) whenFree(b int, start time.Duration, before []int, st *settled) time.Duration {
	for _, r := range d.blocks[b].resources {
		most := d.many[r]
		if most == 0 {
			continue
		}

		var meanwhile []int

		for _, a := range before {
			if slices.Contains(d.blocks[a].resources, r) && st.start[a] < start+d.length(b) && start < d.end(a, st) {
				meanwhile = append(meanwhile, a)
			}
		}

		// The most at once is at the start of one of them, or of b.
		for _, at := range append([]time.Duration{start}, startsIn(st, meanwhile, start)...) {
			n, next := 0, time.Duration(-1)

			for _, a := range meanwhile {
				if end := d.end(a, st); st.start[a] <= at && at < end {
					n++

					if next < 0 || end < next {
						next = end
					}
				}
			}

			if n >= most {
				return next
			}
		}
	}

	return start
}

// startsIn lists the starts of blocks that come after a time.
func startsIn(st *settled, blocks []int, after time.Duration) []time.Duration {
	var out []time.Duration

	for _, a := range blocks {
		if st.start[a] > after {
			out = append(out, st.start[a])
		}
	}

	return out
}

func (d *lateDay) length(b int) time.Duration { return d.blocks[b].at.End - d.blocks[b].at.Start }

// waits is the earliest block b starts after block a, which is over at end:
// at once for two that share nobody.
func (d *lateDay) waits(a, b int, end time.Duration) time.Duration {
	at := time.Duration(0)

	for _, r := range d.blocks[b].resources {
		if d.many[r] > 0 || !slices.Contains(d.blocks[a].resources, r) {
			continue
		}

		gap := time.Duration(0)

		switch r.kind {
		case aCandidate:
			gap = d.o.MinGap.Duration
		case aRecruiter:
			ia, ib := d.s.Interviews[d.blocks[a].interviews[0]], d.s.Interviews[d.blocks[b].interviews[0]]
			gap = d.p.Recruiters[r.number].MinGap + d.j.apart(d.j.placeOfInterview(d.p, ia), d.j.placeOfInterview(d.p, ib))
		}

		at = max(at, end+gap)
	}

	for _, pr := range d.p.Precedences {
		if d.holds(a, pr.Before) && d.holds(b, pr.After) {
			at = max(at, end)
		}
	}

	return at
}

func (d *lateDay) holds(b, c int) bool {
	return slices.Contains(d.blocks[b].resources, resource{kind: aCandidate, number: c})
}

// fit is the first time from at on when block b may be held.
func (d *lateDay) fit(b int, at time.Duration) (time.Duration, bool) {
	for _, free := range d.blocks[b].free {
		if start := max(at, free.Start); start+d.length(b) <= free.End && d.home(b, start) {
			return start, true
		}
	}

	return 0, false
}

// home tells whether the recruiters of block b, started at start, are back
// in time where they end their day.
func (d *lateDay) home(b int, start time.Duration) bool {
	iv := d.s.Interviews[d.blocks[b].interviews[0]]
	place := d.j.placeOfInterview(d.p, iv)
	iv.Start, iv.End = start, start+d.length(b)

	return !slices.ContainsFunc(iv.Recruiters, func(h int) bool {
		r := &d.p.Recruiters[h]

		return r.Bases.Named() && d.j.baseError(r, availability(r.Availability, d.o), iv, place) != nil
	})
}

// letOthersGo tries the late candidate after each of the next ones, as long
// as their own next interview and the order between candidates allow, and
// returns the best of the days: the fewest interviews out, then the fewest
// people to tell, then the least delay in all.
func (d *lateDay) letOthersGo(best *settled) *settled {
	i := slices.IndexFunc(d.order, func(b int) bool { return d.late[b] && !d.blocks[b].begun && d.holds(b, d.of) })
	if i < 0 {
		return best
	}

	order := slices.Clone(d.order)

	for ; i+1 < len(order); i++ {
		b, next := order[i], order[i+1]
		shared := func(r resource) bool { return r.kind == aCandidate && slices.Contains(d.blocks[next].resources, r) }
		if slices.ContainsFunc(d.blocks[b].resources, shared) || slices.ContainsFunc(d.p.Precedences, func(pr Precedence) bool { return d.holds(b, pr.Before) && d.holds(next, pr.After) }) {
			break
		}

		order[i], order[i+1] = next, b

		if !slices.ContainsFunc(d.blocks[next].resources, func(r resource) bool { return slices.Contains(d.blocks[b].resources, r) }) {
			continue // they were not waiting for each other
		}

		st := d.settle(order)
		st.after = d.s.Interviews[d.blocks[next].interviews[0]].Candidate

		if slices.Compare(d.cost(st), best.day.cost(best)) < 0 {
			best = st
		}
	}

	return best
}

// beginWithout tries each sitting that waits without those it waits for, the
// last to come first, and returns the best of the days: those who are there
// need not wait, nor lose it, for one who is not.
func beginWithout(best *settled) *settled {
	for b := range best.day.blocks {
		bl := &best.day.blocks[b]
		if bl.begun || len(bl.interviews) < 2 || !best.out[b] && best.start[b] == bl.at.Start {
			continue
		}

		with, order, after := best.day, best.order, best.after

		for _, i := range best.lastToCome(b) {
			if with = with.without(b, i); with == nil {
				break
			}

			st := with.settle(order)
			st.after = after

			if slices.Compare(with.cost(st), best.day.cost(best)) < 0 {
				best = st
			}
		}
	}

	return best
}

// lastToCome lists the interviews of sitting b whose candidates come after
// its time, the last one first.
func (st *settled) lastToCome(b int) []int {
	d := st.day
	comes := map[int]time.Duration{}

	var out []int

	for _, i := range d.blocks[b].interviews {
		c := d.s.Interviews[i].Candidate
		if d.late[b] && c == d.of {
			comes[i] = d.blocks[b].at.Start + d.by
		}

		for _, a := range st.order {
			if a == b {
				break // those before it
			}

			if !st.out[a] && d.holds(a, c) {
				comes[i] = max(comes[i], d.end(a, st)+d.o.MinGap.Duration)
			}
		}

		if comes[i] > d.blocks[b].at.Start {
			out = append(out, i)
		}
	}

	slices.SortStableFunc(out, func(i, k int) int { return cmp.Compare(comes[k], comes[i]) })

	return out
}

// without returns the day where block b is held without the candidate of its
// interview i, on time if they are the one who is late; nil when too few
// would be left (see Recruiter.MinCapacity).
func (d *lateDay) without(b, i int) *lateDay {
	c := d.s.Interviews[i].Candidate
	bl := d.blocks[b]
	bl.interviews = slices.DeleteFunc(slices.Clone(bl.interviews), func(k int) bool { return k == i })
	bl.resources = slices.DeleteFunc(slices.Clone(bl.resources), func(r resource) bool { return r == resource{kind: aCandidate, number: c} })

	seats := 0
	for _, k := range bl.interviews {
		seats += d.p.seatsTaken(d.s.Interviews[k].Candidate)
	}

	for _, h := range d.s.Interviews[i].Recruiters {
		if seats < d.p.Recruiters[h].MinCapacity {
			return nil
		}
	}

	with := *d
	with.blocks = slices.Clone(d.blocks)
	with.blocks[b] = bl
	with.alone = append(slices.Clone(d.alone), i)

	if c == d.of && d.late[b] {
		with.late = maps.Clone(d.late)
		delete(with.late, b)
	}

	return &with
}

// cost is what a day set again costs, the most important first.
func (d *lateDay) cost(st *settled) []int {
	out, delay := len(d.alone), time.Duration(0)
	told := map[resource]bool{}

	for _, i := range d.alone {
		told[resource{kind: aCandidate, number: d.s.Interviews[i].Candidate}] = true
	}

	for b := range d.blocks {
		bl := &d.blocks[b]
		if st.out[b] {
			out += len(bl.interviews)
		} else {
			delay += st.start[b] - bl.at.Start
		}

		if st.out[b] || st.start[b] != bl.at.Start {
			for _, r := range bl.resources {
				if r.kind != aRoom {
					told[resource{kind: r.kind, number: r.number}] = true
				}
			}
		}
	}

	return []int{out, len(told), int(delay / time.Minute)}
}

// why says of an interview that no longer fits when it would be held at best,
// and who is not available then.
func (d *lateDay) why(iv Interview, at Interval) string {
	var away []string

	missing := func(name string, own []Interval) {
		if !inside(availability(own, d.o), at.Start, at.End) {
			away = append(away, name)
		}
	}

	missing(d.p.Candidates[iv.Candidate].Name, d.p.Candidates[iv.Candidate].Availability)

	for _, h := range iv.Recruiters {
		missing(d.p.Recruiters[h].Name, d.p.Recruiters[h].Availability)
	}

	if iv.Room > 0 && iv.Room <= len(d.p.Rooms) && d.p.Rooms[iv.Room-1].Availability != nil {
		missing(d.p.Rooms[iv.Room-1].Name, d.p.Rooms[iv.Room-1].Availability)
	}

	if len(away) == 0 { // over a break, out of the times of the meeting, or no way home
		return fmt.Sprintf("%s at best, which does not fit", at)
	}

	return fmt.Sprintf("%s at best, out of the hours of %s", at, joinNames(away))
}

// postponed gives the schedule its new times.
func (d *lateDay) postponed(s *Schedule, st *settled) *Postponed {
	out := &Postponed{Schedule: &Schedule{Unscheduled: slices.Clone(s.Unscheduled)}, After: st.after}
	at := map[int]Interval{}
	gone := map[int]bool{}

	for b := range d.blocks {
		for _, i := range d.blocks[b].interviews {
			at[i], gone[i] = Interval{st.start[b], st.start[b] + d.length(b)}, st.out[b]
		}
	}

	for _, i := range d.alone {
		at[i], gone[i] = Interval{s.Interviews[i].Start, s.Interviews[i].End}, true
	}

	moved := []int{}

	for i, iv := range s.Interviews {
		switch now, today := at[i]; {
		case gone[i]:
			out.Out = append(out.Out, iv)

			if slices.Contains(d.alone, i) {
				out.Why = append(out.Why, "late, and the others begin without them")
			} else {
				out.Why = append(out.Why, d.why(iv, now))
			}

			out.Schedule.Unscheduled = append(out.Schedule.Unscheduled, iv.Requests...)

			continue
		case today && now.Start != iv.Start:
			moved = append(moved, i)
			iv.Start, iv.End = now.Start, now.End
		}

		out.Schedule.Interviews = append(out.Schedule.Interviews, iv)
	}

	slices.SortStableFunc(moved, func(a, b int) int { return cmp.Compare(at[a].Start, at[b].Start) })

	for _, i := range moved {
		out.Moved = append(out.Moved, s.Interviews[i])
		out.To = append(out.To, at[i])
	}

	sortInterviews(out.Schedule.Interviews)
	slices.Sort(out.Schedule.Unscheduled)

	return out
}
