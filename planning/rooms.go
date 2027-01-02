package planning

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"
)

// Room is a room that interviews are held in (see Problem.Rooms).
type Room struct {
	Name string
	// Seats is how many people it holds, the recruiters included: three for
	// a candidate before two recruiters. Zero is no limit.
	Seats int
	// Availability is when the room may be used, as for a recruiter (see
	// Recruiter.Availability): nil for every day, all day.
	Availability []Interval
}

// The search does not choose a room for each interview it tries. It counts,
// slot by slot, that there are enough of them: of the interviews that need
// a room for three people or more, no more than there are such rooms free
// then; and so on for four, for five. In one slot this is exact, since a
// room that holds more people holds fewer too.
//
// Over several slots it is not quite: an interview keeps its room until its
// end, and two interviews of an hour may leave half a room each. So each
// schedule about to become the best one is given its rooms for good, by
// giveRooms, and is refused when they cannot be found. The search never
// returns a schedule without a room for everybody, and only spends that
// time on its records.

// checkRoomList verifies the rooms of p.
func (p *Problem) checkRoomList(o Options) error {
	if len(p.Rooms) == 0 {
		return nil
	}

	if o.Rooms > 0 {
		return errors.New("planning: the rooms are either counted (Options.Rooms) or named (Problem.Rooms), not both")
	}

	for i, r := range p.Rooms {
		switch {
		case r.Name == "":
			return fmt.Errorf("planning: room %d has no name", i+1)
		case r.Seats < 0:
			return fmt.Errorf("planning: room %s has a negative number of seats", r.Name)
		case slices.ContainsFunc(p.Rooms[:i], func(q Room) bool { return q.Name == r.Name }):
			return fmt.Errorf("planning: two rooms are named %s", r.Name)
		}

		if r.Availability != nil {
			if _, err := normalize(r.Availability, o.days()); err != nil {
				return fmt.Errorf("planning: room %s: %w", r.Name, err)
			}
		}
	}

	return nil
}

// holds tells whether the room holds n people.
func (r *Room) holds(n int) bool { return r.Seats == 0 || r.Seats >= n }

// sameAs tells whether nothing but their names tells rooms r and q apart.
func (r *Room) sameAs(q *Room) bool {
	return r.Seats == q.Seats && (r.Availability == nil) == (q.Availability == nil) &&
		slices.Equal(r.Availability, q.Availability)
}

// stay is what takes one room: an interview, or the interviews that make a
// sitting (see Recruiter.Capacity).
type stay struct {
	start, end time.Duration
	interviews []int // indexes in the schedule
	recruiters []int
	people     int // whom its room must hold (see Problem.peopleIn)
	room       int // from 1; zero for one to find
	given      bool
}

// staysOf returns the stays of the interviews, in the order of time.
func staysOf(p *Problem, interviews []Interview) []*stay {
	type sitting struct {
		recruiters string
		start, end time.Duration
	}

	var stays []*stay

	seated := map[sitting]*stay{}

	for i, iv := range interviews {
		var key sitting

		sits := seatsOf(p, iv) > 1
		if sits {
			key = sitting{fmt.Sprint(iv.Recruiters), iv.Start, iv.End}
		}

		if st := seated[key]; sits && st != nil { // one more in the sitting
			st.interviews = append(st.interviews, i)

			if st.room == 0 {
				st.room = iv.Room
			}

			continue
		}

		st := &stay{start: iv.Start, end: iv.End, interviews: []int{i}, recruiters: iv.Recruiters, people: p.peopleIn(iv.Candidate, iv.Recruiters), room: iv.Room}
		stays = append(stays, st)

		if sits {
			seated[key] = st
		}
	}

	for _, st := range stays {
		st.given = st.room != 0
	}

	slices.SortStableFunc(stays, func(a, b *stay) int {
		return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(a.end, b.end), cmp.Compare(a.interviews[0], b.interviews[0]))
	})

	return stays
}

// housing gives their rooms to stays.
type housing struct {
	p     *Problem
	open  [][]Interval // [room]: when it may be used
	twin  []int        // [room]: the first room that nothing but its name tells from it
	taken [][]*stay    // [room]: the stays in it
	tries int          // how many more rooms may be tried (see walk)
	// hint returns the room a stay would rather have, or 0.
	hint func(*stay) int
	// days lists the stays of each recruiter on each day, in the order of
	// time (see moves).
	days map[[2]int][]*stay
}

func newHousing(p *Problem, o Options) *housing {
	h := &housing{p: p, open: make([][]Interval, len(p.Rooms)), twin: make([]int, len(p.Rooms)), taken: make([][]*stay, len(p.Rooms))}

	for r := range p.Rooms {
		h.open[r] = availability(p.Rooms[r].Availability, o)
		h.twin[r] = slices.IndexFunc(p.Rooms, func(q Room) bool { return q.sameAs(&p.Rooms[r]) })
	}

	return h
}

// opens tells whether room r may be used from start to end.
func (h *housing) opens(r int, start, end time.Duration) bool {
	return slices.ContainsFunc(h.open[r], func(iv Interval) bool { return iv.Start <= start && end <= iv.End })
}

// clear tells whether nothing of room r is in the way from start to end,
// but for except.
func (h *housing) clear(r int, start, end time.Duration, except *stay) bool {
	return !slices.ContainsFunc(h.taken[r], func(st *stay) bool { return st != except && st.start < end && start < st.end })
}

// suits tells whether room r may hold stay st, whatever else is in it.
func (h *housing) suits(r int, st *stay) bool {
	return h.p.Rooms[r].holds(st.people) && h.opens(r, st.start, st.end)
}

func (h *housing) enter(r int, st *stay) {
	st.room = r + 1
	h.taken[r] = append(h.taken[r], st)
}

func (h *housing) leave(st *stay) {
	r := st.room - 1
	h.taken[r] = slices.DeleteFunc(h.taken[r], func(o *stay) bool { return o == st })
	st.room = 0
}

// Giving rooms is hard in general: some orders of the lengths and of the
// seats ask for every combination. Two ways: a repair, which puts a stay
// where the fewest are in its way and sends those looking for another room,
// and which finds nearly always, fast; and a walk through the combinations,
// which alone tells that there is no way, when it has gone through all of
// them. For a schedule given, whose rooms are looked for once, a short
// repair, then the walk of the days left, then a long repair where the walk
// was cut short.
const (
	quickRepair = 300    // the stays a short repair moves
	startRepair = 2000   // the same for the schedule a search starts from
	longRepair  = 200000 // the same when nothing else has found
	walkTries   = 20000  // the rooms the walk tries for one day
)

// place puts the stays that have a room in it, and tells what is wrong with
// one of them.
func (h *housing) place(stays []*stay) error {
	for _, st := range stays {
		if !st.given {
			continue
		}

		r := st.room - 1

		switch {
		case r < 0 || r >= len(h.p.Rooms):
			return errors.New("an interview in a room that is not there")
		case !h.p.Rooms[r].holds(st.people):
			return fmt.Errorf("%s in room %s at %s, which holds %d", persons(st.people), h.p.Rooms[r].Name, Clock(st.start), h.p.Rooms[r].Seats)
		case !h.opens(r, st.start, st.end):
			return fmt.Errorf("room %s cannot be used at %s", h.p.Rooms[r].Name, Clock(st.start))
		case !h.clear(r, st.start, st.end, nil):
			return fmt.Errorf("two interviews in room %s at %s", h.p.Rooms[r].Name, Clock(st.start))
		}

		h.taken[r] = append(h.taken[r], st)
	}

	return nil
}

// fill finds a room for each stay without one, first the room at gives it,
// if any and if it is free; and returns those left without any when a
// repair of budget stays does not find how.
func (h *housing) fill(stays []*stay, at func(*stay) int, budget int) []*stay {
	var todo []*stay

	for _, st := range stays {
		if st.room > 0 {
			continue
		}

		if at != nil {
			if r := at(st) - 1; r >= 0 && r < len(h.taken) && h.suits(r, st) && h.clear(r, st.start, st.end, nil) {
				h.enter(r, st)

				continue
			}
		}

		todo = append(todo, st)
	}

	return h.repair(todo, budget)
}

// search finds a room for each of stays, left being those a repair has
// left without any, by every way there is. It returns one left without any
// otherwise, and whether that is sure.
func (h *housing) search(stays, left []*stay) (*stay, bool) {
	for from := 0; from < len(stays); {
		day, to := dayOf(stays[from].start), from
		for to < len(stays) && dayOf(stays[to].start) == day {
			to++
		}

		today := stays[from:to]
		from = to

		if !slices.ContainsFunc(left, func(st *stay) bool { return dayOf(st.start) == day }) {
			continue
		}

		stuck, sure := h.walkDay(today)
		if stuck == nil {
			continue
		}

		if sure {
			return stuck, true
		}

		if rest := h.repair(slices.DeleteFunc(slices.Clone(today), func(st *stay) bool { return st.room > 0 }), longRepair); len(rest) > 0 {
			return rest[0], false
		}
	}

	return nil, false
}

// repair gives a room to each of todo: the one where the fewest are in the
// way, those sent out before counting more, and these look for another one
// in their turn. It moves budget stays at most, and returns those left out
// then; or those that no room suits.
func (h *housing) repair(todo []*stay, budget int) []*stay {
	sent := map[*stay]int{} // how many times each was sent out

	var hopeless []*stay

	for ; len(todo) > 0 && budget > 0; budget-- {
		st := todo[0]
		todo = todo[1:]

		best, least := -1, 0

		for r := range h.p.Rooms {
			if !h.suits(r, st) {
				continue
			}

			cost, held := 0, false

			for _, o := range h.taken[r] {
				if o.start < st.end && st.start < o.end {
					cost += 1 + sent[o]
					held = held || o.given
				}
			}

			if held { // by an interview announced there
				continue
			}

			if best < 0 || cost < least || cost == least && h.tighter(r, best) {
				best, least = r, cost
			}
		}

		if best < 0 {
			hopeless = append(hopeless, st)

			continue
		}

		for _, o := range slices.Clone(h.taken[best]) {
			if o.start < st.end && st.start < o.end {
				h.leave(o)

				sent[o]++
				todo = append(todo, o)
			}
		}

		sent[st]++

		h.enter(best, st)
	}

	return append(hopeless, todo...)
}

// tighter tells whether room r holds fewer people than room q.
func (h *housing) tighter(r, q int) bool {
	a, b := h.p.Rooms[r].Seats, h.p.Rooms[q].Seats

	return a > 0 && (b == 0 || a < b)
}

// walkDay gives their rooms to the stays of one day, all of them again, by
// a walk through the combinations. It returns one left without any when it
// does not find how, the stays being as they were, and whether it is sure:
// whether it has gone through all of them.
func (h *housing) walkDay(stays []*stay) (*stay, bool) {
	was := map[*stay]int{}

	var todo []*stay

	for _, st := range stays {
		if st.given {
			continue
		}

		if was[st] = st.room; st.room > 0 {
			h.leave(st)
		}

		todo = append(todo, st)
	}

	var stuck *stay

	h.tries = walkTries
	if h.walk(todo, &stuck) {
		return nil, false
	}

	for _, st := range todo {
		if was[st] > 0 {
			h.enter(was[st]-1, st)
		}
	}

	return stuck, h.tries >= 0
}

// walk gives a room to todo, one after the other, going back on its choices
// when one has none left. It leaves the stays without room when it fails,
// and stuck is the furthest it could not house.
func (h *housing) walk(todo []*stay, stuck **stay) bool {
	if len(todo) == 0 {
		return true
	}

	st := todo[0]

	var failed []int // the rooms tried in vain

	for _, r := range h.choices(st) {
		// A room that nothing tells from one tried in vain fails the same
		// way: free at this time, and nothing given in it later.
		if slices.ContainsFunc(failed, func(f int) bool { return h.twin[f] == h.twin[r] && h.bare(f, st) && h.bare(r, st) }) {
			continue
		}

		h.tries--
		if h.tries < 0 {
			break
		}

		h.enter(r, st)

		if h.walk(todo[1:], stuck) {
			return true
		}

		h.leave(st)

		failed = append(failed, r)
	}

	if *stuck == nil || st.start > (*stuck).start {
		*stuck = st
	}

	return false
}

// bare tells whether room r holds nothing that starts after st does.
func (h *housing) bare(r int, st *stay) bool {
	return !slices.ContainsFunc(h.taken[r], func(o *stay) bool { return o.start >= st.start })
}

// choices returns the rooms free for st, the first to try first: the
// smallest, then the one used the most lately.
func (h *housing) choices(st *stay) []int {
	type choice struct{ room, seats, since int }

	var out []choice

	for r := range h.p.Rooms {
		if !h.suits(r, st) || !h.clear(r, st.start, st.end, nil) {
			continue
		}

		c := choice{room: r, seats: h.p.Rooms[r].Seats, since: math.MaxInt}
		if c.seats == 0 {
			c.seats = math.MaxInt
		}

		for _, o := range h.taken[r] {
			if dayOf(o.start) == dayOf(st.start) && o.start <= st.start {
				c.since = min(c.since, int(st.start-o.end))
			}
		}

		out = append(out, c)
	}

	slices.SortFunc(out, func(a, b choice) int {
		return cmp.Or(cmp.Compare(a.seats, b.seats), cmp.Compare(a.since, b.since), a.room-b.room)
	})

	rooms := make([]int, len(out))
	for i, c := range out {
		rooms[i] = c.room
	}

	return rooms
}

// settle changes rooms, one stay or two at a time, as long as people move
// less for it.
func (h *housing) settle(stays []*stay) {
	const passes = 4 // each goes over every stay; they hardly ever find anything after two

	h.days = map[[2]int][]*stay{}

	for _, st := range stays {
		for _, x := range st.recruiters {
			key := [2]int{x, dayOf(st.start)}
			h.days[key] = append(h.days[key], st)
		}
	}

	for range passes {
		better := false

		for _, st := range stays {
			if !st.given && h.settleOne(st) {
				better = true
			}
		}

		if !better {
			return
		}
	}
}

// settleOne moves st to a room where people move less, trading rooms with
// the stay in its way when there is one, and tells whether it did.
func (h *housing) settleOne(st *stay) bool {
	here := st.room - 1

	for r := range h.p.Rooms {
		if r == here || !h.suits(r, st) {
			continue
		}

		var other *stay

		blocked := false

		for _, o := range h.taken[r] {
			if o.start >= st.end || st.start >= o.end {
				continue
			}

			if other != nil || o.given || !h.suits(here, o) || !h.clear(here, o.start, o.end, st) {
				blocked = true

				break
			}

			other = o
		}

		if blocked {
			continue
		}

		before := h.moves(st) + h.moves(other)

		h.leave(st)

		if other != nil {
			h.leave(other)
			h.enter(here, other)
		}

		h.enter(r, st)

		if h.moves(st)+h.moves(other) < before {
			return true
		}

		h.leave(st)

		if other != nil {
			h.leave(other)
			h.enter(r, other)
		}

		h.enter(here, st)
	}

	return false
}

// moves counts what the room of st costs: much for a room that is not the
// one it had (see housing.hint), then each time one of its recruiters
// changes rooms, before it or after it on that day.
func (h *housing) moves(st *stay) int {
	if st == nil {
		return 0
	}

	const kept = 100 // more than the changes of any interview

	n := 0

	if h.hint != nil {
		if hint := h.hint(st); hint > 0 && hint != st.room {
			n += kept
		}
	}

	for _, x := range st.recruiters {
		var before, after *stay

		for _, o := range h.days[[2]int{x, dayOf(st.start)}] {
			if o == st {
				continue
			}

			if o.start < st.start {
				before = o // the last one, in the order of time
			} else if after == nil {
				after = o
			}
		}

		if before != nil && before.room != st.room {
			n++
		}

		if after != nil && after.room != st.room {
			n++
		}
	}

	return n
}

// giveRooms returns the room of each interview, from 1, those that have one
// keeping it: for the others, one that at gives them when it is free (at may
// be nil), then so that they are in the one they would rather have (hint,
// which may be nil) and that the recruiters change rooms as little as it
// finds. It returns an error that tells who has no room otherwise, and nil
// without rooms.
func giveRooms(p *Problem, o Options, interviews []Interview, at, hint func(Interview) int) ([]int, error) {
	if len(p.Rooms) == 0 {
		return nil, nil
	}

	of := func(by func(Interview) int) func(*stay) int {
		if by == nil {
			return nil
		}

		return func(st *stay) int { return by(interviews[st.interviews[0]]) }
	}

	// From the rooms they would rather have first: it is how most of them
	// get it. Then from those that are known to do.
	starts := slices.DeleteFunc([]func(Interview) int{hint, at}, func(f func(Interview) int) bool { return f == nil })
	if len(starts) == 0 {
		starts = append(starts, nil)
	}

	for i, from := range starts {
		last := i == len(starts)-1

		h := newHousing(p, o)
		h.hint = of(hint)

		stays := staysOf(p, interviews)
		if err := h.place(stays); err != nil {
			return nil, err
		}

		if left := h.fill(stays, of(from), quickRepair); len(left) > 0 {
			if !last {
				continue
			}

			if st, sure := h.search(stays, left); st != nil {
				return nil, noRoomFor(st, sure)
			}
		}

		h.settle(stays)

		return roomsOf(stays, len(interviews)), nil
	}

	return nil, errNoRoom // never: the rooms of at do
}

// roomsOf returns the room of each of n interviews, in stays.
func roomsOf(stays []*stay, n int) []int {
	rooms := make([]int, n)

	for _, st := range stays {
		for _, i := range st.interviews {
			rooms[i] = st.room
		}
	}

	return rooms
}

// errNoRoom is the error of a schedule whose rooms were known, and are not
// found again.
var errNoRoom = errors.New("no room found for each interview")

// noRoomFor is the error of a stay left without room, for sure or as far as
// it is known.
func noRoomFor(st *stay, sure bool) error {
	if sure {
		return fmt.Errorf("no room at %s for %s, with those the others need", Clock(st.start), persons(st.people))
	}

	return fmt.Errorf("no room found at %s for %s, with those the others need: write the room of each interview if there is a way", Clock(st.start), persons(st.people))
}

// checkNamedRooms verifies the rooms of schedule s: each interview in one
// that is there, that holds everybody, free then, and of nobody else at
// that time. The interviews without a room must have one to go to.
func checkNamedRooms(p *Problem, o Options, s *Schedule) error {
	if len(p.Rooms) == 0 {
		if slices.ContainsFunc(s.Interviews, func(iv Interview) bool { return iv.Room != 0 }) {
			return errors.New("an interview in a room that is not there")
		}

		return nil
	}

	for i, iv := range s.Interviews { // a sitting is in one room
		for _, other := range s.Interviews[:i] {
			if iv.Room != other.Room && iv.Room != 0 && other.Room != 0 && iv.Start == other.Start && iv.End == other.End &&
				slices.Equal(iv.Recruiters, other.Recruiters) && seatsOf(p, iv) > 1 {
				return fmt.Errorf("one sitting in two rooms, %s and %s, at %s", p.roomName(iv.Room), p.roomName(other.Room), Clock(iv.Start))
			}
		}
	}

	_, err := giveRooms(p, o, s.Interviews, nil, nil)

	return err
}

// roomName returns the name of room r, from 1.
func (p *Problem) roomName(r int) string {
	if r < 1 || r > len(p.Rooms) {
		return strconv.Itoa(r)
	}

	return p.Rooms[r-1].Name
}

// roomCount counts, slot by slot, the interviews by how many people they
// need a room for, against the rooms there are (see checkRoomList for why).
type roomCount struct {
	need  []int   // the numbers of people that some interview needs, in order
	kind  []int   // [option]: the index in need of what it needs
	rooms [][]int // [kind][slot]: the rooms free then that hold as many
	held  [][]int // [kind][slot]: the interviews that need as many, or more
}

// peopleIn returns how many people an interview of candidate c with
// recruiters takes a room for. A sitting (see Recruiter.Capacity) takes one
// for everybody it may receive, however many come: a table for eight is
// laid where eight fit, and whoever joins it later has a chair.
func (p *Problem) peopleIn(c int, recruiters []int) int {
	seats := 1
	if c >= 0 && c < len(p.Candidates) {
		seats = p.seatsTaken(c)
	}

	if len(recruiters) == 0 {
		return seats
	}

	return len(recruiters) + max(seats, seatsOf(p, Interview{Recruiters: recruiters}))
}

// roomTimes returns when each room may be used, and the times that the grid
// holds for them, as it does for the people. They do not stretch the day,
// which is that of the people.
func (p *Problem) roomTimes(o Options) ([][]Interval, []gridValue) {
	var values []gridValue

	open := make([][]Interval, len(p.Rooms))

	for r := range p.Rooms {
		open[r] = availability(p.Rooms[r].Availability, o)

		for _, iv := range open[r] {
			start, end := timesOfDay(iv)
			whose := "the times of room " + p.Rooms[r].Name
			values = append(values, gridValue{start, whose}, gridValue{end, whose})
		}
	}

	return open, values
}

// roomy tells whether some room holds everybody from slot t for length
// slots, whatever else is planned.
func (in *instance) roomy(people, t, length int) bool {
	if len(in.p.Rooms) == 0 {
		return true
	}

	for r := range in.p.Rooms {
		if in.p.Rooms[r].holds(people) && !slices.Contains(in.availRoom[r][t:t+length], false) {
			return true
		}
	}

	return false
}

// newRoomCount prepares the count of the rooms, nil without named rooms.
func newRoomCount(in *instance) *roomCount {
	if len(in.p.Rooms) == 0 {
		return nil
	}

	rc := &roomCount{kind: make([]int, len(in.options))}
	people := make([]int, len(in.options))

	for o := range in.options {
		people[o] = in.p.peopleIn(in.options[o].candidate, in.options[o].recruiters)
		rc.need = append(rc.need, people[o])
	}

	slices.Sort(rc.need)
	rc.need = slices.Compact(rc.need)

	for o, n := range people {
		rc.kind[o], _ = slices.BinarySearch(rc.need, n)
	}

	rc.rooms, rc.held = make([][]int, len(rc.need)), make([][]int, len(rc.need))

	for k, n := range rc.need {
		rc.rooms[k], rc.held[k] = make([]int, in.g.slots), make([]int, in.g.slots)

		for r := range in.p.Rooms {
			if !in.p.Rooms[r].holds(n) {
				continue
			}

			for t, open := range in.availRoom[r] {
				if open {
					rc.rooms[k][t]++
				}
			}
		}
	}

	return rc
}

// fits tells whether a room is left for option o in the slots [from, to).
func (rc *roomCount) fits(o, from, to int) bool {
	for k := range rc.kind[o] + 1 {
		held, rooms := rc.held[k], rc.rooms[k]
		for t := from; t < to; t++ {
			if held[t] >= rooms[t] {
				return false
			}
		}
	}

	return true
}

// count counts an interview that needs a room of kind k in, or out of, the
// slots [from, to); a negative kind needs none that anybody else wants.
func (rc *roomCount) count(k, from, to int, taken bool) {
	d := 1
	if !taken {
		d = -1
	}

	for i := range k + 1 {
		for t := from; t < to; t++ {
			rc.held[i][t] += d
		}
	}
}

// kindOf returns the kind that interview iv, kept as it is, takes a room
// of: that of the room it is in, larger than what it needs or not, or that
// of what it needs when its room is not known.
func (rc *roomCount) kindOf(in *instance, iv Interview) int {
	people := in.p.peopleIn(iv.Candidate, iv.Recruiters)

	if iv.Room > 0 {
		people = in.p.Rooms[iv.Room-1].Seats
		if people == 0 {
			return len(rc.need) - 1
		}
	}

	k, exact := slices.BinarySearch(rc.need, people)
	if !exact {
		k--
	}

	return k
}

// interviewsNow returns the interviews the search holds, those kept as they
// are first.
func (s *searcher) interviewsNow() []Interview {
	out := slices.Clone(s.fixed)

	for _, plan := range s.plans {
		for _, pl := range plan {
			opt := &s.in.options[pl.option]
			out = append(out, Interview{
				Candidate: opt.candidate, Recruiters: opt.recruiters, Requests: opt.requests,
				Start: s.in.g.time(pl.start), End: s.in.g.end(pl.start, opt.length),
			})
		}
	}

	return out
}

// inRoom names an interview of a schedule: a candidate is in one place at a
// time.
type inRoom struct {
	candidate int
	start     time.Duration
}

// roomed returns the room that rooms gives interview iv, or 0.
func roomed(rooms map[inRoom]int) func(Interview) int {
	return func(iv Interview) int { return rooms[inRoom{iv.Candidate, iv.Start}] }
}

// housed tells whether each interview the search holds has a room to go to,
// and keeps their rooms (see searcher.rooming). It starts from those of the
// last time, so that it only looks for a room for what has changed since.
func (s *searcher) housed() bool {
	if s.count == nil {
		return true
	}

	_, left := s.houseNow(quickRepair)

	return len(left) == 0
}

// houseNow looks for a room for each interview the search holds, and keeps
// them when all have one; it returns the interviews, and the stays left
// without any.
func (s *searcher) houseNow(budget int) ([]Interview, []*stay) {
	interviews := s.interviewsNow()
	stays := staysOf(s.in.p, interviews)
	last := roomed(s.rooming)

	h := s.houses.emptied()
	if h.place(stays) != nil {
		return interviews, nil // of the interviews kept alone, which were checked
	}

	left := h.fill(stays, func(st *stay) int { return last(interviews[st.interviews[0]]) }, budget)
	if len(left) > 0 {
		return interviews, left
	}

	s.rooming = make(map[inRoom]int, len(interviews)) // a new one: the best schedule keeps the old (see solution)
	for i, r := range roomsOf(stays, len(interviews)) {
		s.rooming[inRoom{interviews[i].Candidate, interviews[i].Start}] = r
	}

	return interviews, nil
}

// emptied returns the housing without anybody in it.
func (h *housing) emptied() *housing {
	for r := range h.taken {
		h.taken[r] = h.taken[r][:0]
	}

	return h
}

// house takes out of the schedule those who have no room to go to: the
// counts allow what no choice of rooms does, now and then, and the search
// starts from a schedule that holds.
func (s *searcher) house() {
	if s.count == nil {
		return
	}

	for {
		interviews, left := s.houseNow(startRepair)
		if len(left) == 0 {
			return
		}

		// The candidates left without a room, or else one the search may
		// move who is there at the same time, then that day, then ever.
		out := map[int]bool{}

		for _, st := range left {
			for _, i := range st.interviews {
				if c := interviews[i].Candidate; !s.pinned[c] {
					out[c] = true
				}
			}
		}

		for _, near := range []func(Interview) bool{
			func(iv Interview) bool { return iv.Start < left[0].end && left[0].start < iv.End },
			func(iv Interview) bool { return dayOf(iv.Start) == dayOf(left[0].start) },
			func(Interview) bool { return true },
		} {
			if len(out) > 0 {
				break
			}

			for _, iv := range interviews {
				if !s.pinned[iv.Candidate] && near(iv) {
					out[iv.Candidate] = true

					break
				}
			}
		}

		if len(out) == 0 {
			return // nobody the search may move
		}

		for _, c := range slices.Sorted(maps.Keys(out)) {
			s.set(c, nil)
		}
	}
}

// showRooms writes the room of each interview of sched, the best schedule
// of s: those it was housed in, changed so that people keep the rooms they
// had before (see roomBefore) and change them little.
func (s *searcher) showRooms(sched *Schedule) {
	if s.count == nil {
		return
	}

	rooms, err := giveRooms(s.in.p, s.in.o, sched.Interviews, roomed(s.best.rooms), s.roomBefore)
	if err != nil {
		return // never: the schedule was housed, and starts from those rooms
	}

	for i, r := range rooms {
		sched.Interviews[i].Room = r
	}
}

// roomBefore returns the room interview iv had in the schedule the search
// started from, or in the one it is compared with (see Options.Previous),
// or 0: that of the same meeting at the same time, or else of the same
// meeting.
func (s *searcher) roomBefore(iv Interview) int {
	room := 0

	for _, old := range s.roomsBefore {
		if old.Candidate != iv.Candidate || old.Room == 0 || old.Room > len(s.in.p.Rooms) || !slices.Equal(old.Recruiters, iv.Recruiters) {
			continue
		}

		if old.Start == iv.Start {
			return old.Room
		}

		room = old.Room
	}

	return room
}

// dropUnhoused drops the interviews of the start schedule that no room is
// left for, those of the candidates planned last first.
func (p *prepared) dropUnhoused(s *searcher, candidates []int) {
	s.house()
	p.rooming = s.rooming

	for _, c := range candidates {
		if plan := p.plans[c]; len(plan) > 0 && len(s.plans[c]) == 0 {
			for _, pl := range plan {
				p.dropped = append(p.dropped, Dropped{s.interview(pl), "no room is left for it"})
			}

			delete(p.plans, c)
		}
	}
}

// roomsAtOnce returns the most interviews held at once for the rooms there
// are, counted or named; 0 for no limit.
func (in *instance) roomsAtOnce() int {
	if len(in.p.Rooms) > 0 {
		return len(in.p.Rooms)
	}

	return in.o.Rooms
}

// roomHours returns the slots that interviews can fill at most in the
// rooms: of all of them when they are counted (Options.Rooms), and of those
// that hold as many people as each kind needs when they are named (see
// roomCount); nil without rooms.
func (s *searcher) roomHours() []int {
	lengths := s.lengthsWith(nil)

	if s.rooms > 0 {
		return []int{s.rooms * s.fillable(lengths, func(int) bool { return true })}
	}

	if s.count == nil {
		return nil
	}

	hours := make([]int, len(s.count.need))

	for r := range s.in.p.Rooms {
		filled := s.fillable(lengths, func(t int) bool { return s.in.availRoom[r][t] })

		for k, people := range s.count.need {
			if s.in.p.Rooms[r].holds(people) {
				hours[k] += filled
			}
		}
	}

	return hours
}

// kindAtLeast returns the kind of room (see roomCount) that every interview
// of candidate c needs at least.
func (s *searcher) kindAtLeast(c int) int {
	if s.count == nil {
		return 0
	}

	least := len(s.count.need) - 1
	for _, o := range s.optionsOf[c] {
		least = min(least, s.count.kind[o])
	}

	return least
}

// roomDoubts reports the rooms free at no time of the period, and the
// recruiters with a meeting of more people than any room holds.
func (p *Problem) roomDoubts(o Options) []Doubt {
	var out []Doubt

	largest := 0

	for i := range p.Rooms {
		r := &p.Rooms[i]

		switch {
		case len(availability(r.Availability, o)) == 0:
			out = append(out, Doubt{About: r.Name, Text: "a room free at no time of the period, within the hours of the day: nothing is held there"})
		case r.Seats == 0:
			largest = math.MaxInt
		default:
			largest = max(largest, r.Seats)
		}
	}

	if largest == 0 { // no room at all, or none ever free
		return out
	}

	told := map[int]bool{}

	for c := range p.Candidates {
		for _, requests := range p.gatherings(c, o) {
			who := p.Requests[requests[0]].Recruiter
			if people := p.fewestPeople(c, requests); people > largest && !told[who] {
				told[who] = true
				out = append(out, Doubt{
					About: p.Recruiters[who].Name,
					Text:  fmt.Sprintf("needs a room for %d people, everybody included, and the largest holds %d", people, largest),
				})
			}
		}
	}

	return out
}

// fewestPeople returns how many people the interview of candidate c holding
// requests takes a room for; of a choice, the alternative with the fewest.
func (p *Problem) fewestPeople(c int, requests []int) int {
	people := p.peopleIn(c, p.gather(requests))

	first := &p.Requests[requests[0]]
	if first.Choice == 0 || len(requests) > 1 {
		return people
	}

	for i := range p.Requests {
		if r := &p.Requests[i]; r.Candidate == c && r.Choice == first.Choice && r.Meeting == first.Meeting {
			people = min(people, p.peopleIn(c, p.gather([]int{i})))
		}
	}

	return people
}

// persons counts people: "1 person", "3 people".
func persons(n int) string {
	if n == 1 {
		return "1 person"
	}

	return fmt.Sprintf("%d people", n)
}

// countRooms prepares the count of the rooms, and what they are kept from.
func (s *searcher) countRooms() {
	s.count = newRoomCount(s.in)
	if s.count != nil {
		s.houses = newHousing(s.in.p, s.in.o)
	}

	if s.count != nil && s.in.o.Previous != nil {
		s.roomsBefore = s.in.o.Previous.Interviews
	}
}

// takeRoom counts the room of interview iv, kept as it is.
func (s *searcher) takeRoom(iv Interview, from, to int) {
	// A fixed interview takes a room like any other, and this is the
	// third place that takes slots after mark and hold: a counter left
	// out here is a cap the search plans against without seeing what
	// is already taken.
	if s.atSlot != nil {
		s.occupy(from, to, true)
	}

	if s.count != nil {
		s.count.count(s.count.kindOf(s.in, iv), from, to, true)
	}
}

// keepRooms makes the rooms of the start schedule those the search gives
// again when it can.
func (s *searcher) keepRooms(pr *prepared) {
	if len(pr.rooms) > 0 {
		s.roomsBefore = pr.rooms
	}

	s.rooming = pr.rooming
}

// record tells whether the schedule the search holds, of this score, may be
// the best one: any that is not better may stay, and one that is needs a
// room for each interview (see Room).
func (s *searcher) record(score []int) bool {
	return s.count == nil || compare(score, s.best.score) >= 0 || s.housed()
}
