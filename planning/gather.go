package planning

import (
	"cmp"
	"slices"
	"time"
)

// gatherTries exchanges are tried for each candidate who has a choice (see
// gather), gatherMost at most. thawPatience is how many moves without a
// better schedule the search makes, for each candidate it keeps at a seat,
// before it gives the seats back (see thawDue).
const (
	gatherTries  = 1500
	gatherMost   = 600000
	thawPatience = 200
)

// cost is what gather minimises, in this order: first the slots recruiters
// are asked for and do not have, then the places they go to and the times
// they change places within a day, these two in the order the objectives
// give them (see gathering.placeAt).
type cost [3]int

// worse tells whether a change of d is for the worse.
func (d cost) worse() bool {
	for _, v := range d {
		if v != 0 {
			return v > 0
		}
	}

	return false
}

func (d cost) plus(e cost) cost {
	for i := range d {
		d[i] += e[i]
	}

	return d
}

func (d cost) less(e cost) bool {
	for i := range d {
		if d[i] != e[i] {
			return d[i] < e[i]
		}
	}

	return false
}

// seat is somewhere a candidate may be heard: a place on a day (-1 when the
// options held there are not all on one day).
type seat struct{ place, day int }

// What seatOf holds for an option that has no seat: one held at no place,
// and one that no time allows.
const (
	noPlace   = -1
	neverHeld = -2
)

// gathering is the first assignment being worked out by gather.
type gathering struct {
	seats  []seat
	seatOf []int   // [option]: its seat, noPlace or neverHeld
	of     [][]int // [candidate]: the seats they may be sent to, as indexes of seats
	who    [][][]int
	length [][]int
	// free[candidate]: the parts of their plan that may be held at each of
	// their seats, which is what being sent to one decides; zero when they
	// have one seat only. The other parts are held where they are held.
	free  []uint64
	at    []int          // seat of each candidate, as an index of of[c]; -1 when they are sent nowhere
	count map[[2]int]int // (recruiter, seat) -> candidates
	days  map[[2]int]int // (recruiter, day) -> seats with a candidate
	cover map[[2]int]int // (recruiter, day) -> slots where they may be heard
	busy  map[[2]int]int // (recruiter, day) -> slots they are asked for
	// time and taken are the same at one seat: (recruiter, seat). Nobody is
	// sent where one of their recruiters has no time left (see left).
	time  map[[2]int]int
	taken map[[2]int]int
	gap   int // slots of the shortest journey between two places
	// placeAt and dayAt are where a place more for a recruiter and a second
	// place in their day count in cost: MinRecruiterPlaces is the first,
	// and the first objective among those a change of place in the day
	// harms (the visits, the breaks, the idle time, the span) stands for
	// the second, which is not counted (-1) when there is none.
	placeAt, dayAt int
	with           map[int][]int // recruiter -> the candidates with a choice who may be heard with them
}

// gather chooses, before anybody is placed, where each candidate who may be
// heard in several places would best be: it sets prefer, the place and day
// they are sent to, and frozen, the options this leaves them (see freeze).
//
// The insertion places the candidates one at a time, each where there is
// room, and so spreads the candidates of one recruiter over many places: a
// supervisor whose five students go before five juries walks to five rooms.
// Gathering them first, by exchanges, while no time is fixed yet, lets the
// construction start from a schedule where they are together, which the
// search then keeps if it is asked to (MinRecruiterPlaces).
//
// A candidate has a choice when parts of their plan may each be held at
// several seats, and all of them at two seats at least: a defence before
// one of the juries, each in its room. Being sent to a seat decides for
// these parts only. An interview held at one place whatever happens is
// not a choice, and keeps its options: a candidate who meets one recruiter
// here and another there, or one on Monday and another on Tuesday, is sent
// nowhere.
//
// The seats are then all the candidates have for these parts (see freeze)
// until the search has stopped improving with them (see thawDue): left
// free at once, it undoes the gathering one candidate at a time before it
// has ordered the days around it. Somebody who cannot be placed where they
// were sent is placed elsewhere from then on. Who is placed already, in a
// schedule to start from, stays where they are and counts there.
//
// The cost has no weights. It counts first the slots recruiters are asked
// for and do not have, then the places they go to and the changes of place
// within a day, these two in the order of the objectives.
//
// It does nothing, and draws nothing, unless MinRecruiterPlaces is among the
// objectives and somebody has a choice of places: a seed gives what it gave.
func (s *searcher) gather() {
	s.prefer, s.frozen = nil, nil

	if s.placesAt < 0 {
		return
	}

	g := s.seatsOf()
	if g == nil {
		return
	}

	var choosing []int

	for c, seats := range g.of {
		switch {
		case len(seats) == 0:
		case len(s.plans[c]) > 0: // placed already (a schedule to start from): where they are
			if k := g.held(s, c); k >= 0 {
				g.put(c, k, +1)
				g.at[c] = k
			}
		case len(seats) > 1:
			choosing = append(choosing, c)
		default: // no choice, but they take room and bring their recruiters
			g.put(c, 0, +1)
			g.at[c] = 0
		}
	}

	if len(choosing) == 0 {
		return
	}

	s.rnd.Shuffle(len(choosing), func(a, b int) { choosing[a], choosing[b] = choosing[b], choosing[a] })
	slices.SortStableFunc(choosing, func(a, b int) int { return cmp.Compare(len(g.of[a]), len(g.of[b])) })

	g.with = map[int][]int{}

	for _, c := range choosing {
		var seen []int

		for _, who := range g.who[c] {
			for _, h := range who {
				if !slices.Contains(seen, h) {
					seen = append(seen, h)
					g.with[h] = append(g.with[h], c)
				}
			}
		}
	}

	for _, c := range choosing { // the fewest choices first, each at the cheapest seat with time left
		best, bestCost := -1, cost{}

		for k := range g.of[c] {
			if g.left(c, k) < g.length[c][k] {
				continue
			}

			d := g.put(c, k, +1)
			g.put(c, k, -1)

			if best < 0 || d.less(bestCost) {
				best, bestCost = k, d
			}
		}

		if best < 0 { // no time anywhere: where the least is missing, the construction will see
			best = 0
			for k := range g.of[c] {
				if g.left(c, k) > g.left(c, best) {
					best = k
				}
			}
		}

		g.put(c, best, +1)
		g.at[c] = best
	}

	for range min(gatherTries*len(choosing), gatherMost) {
		g.exchange(s, choosing)
	}

	s.prefer, s.frozen = make([]seat, len(g.of)), make([][]int, len(g.of))

	for c := range s.prefer {
		s.prefer[c], s.frozen[c] = seat{-1, -1}, s.optionsOf[c]
		if g.at[c] < 0 {
			continue
		}

		sent := g.of[c][g.at[c]]
		s.prefer[c] = g.seats[sent]

		if g.free[c] == 0 {
			continue
		}

		// What being sent there leaves them: every option but those that
		// hold, at another seat, nothing but the parts sent.
		s.frozen[c] = make([]int, 0, len(s.optionsOf[c]))

		for _, o := range s.optionsOf[c] {
			if i := g.seatOf[o]; i < 0 || i == sent || s.optMask[o]&^g.free[c] != 0 {
				s.frozen[c] = append(s.frozen[c], o)
			}
		}
	}
}

// seatsOf lists the seats and those each candidate may be sent to; nil when
// nobody has a choice.
func (s *searcher) seatsOf() *gathering {
	n := len(s.optionsOf)
	g := &gathering{
		seatOf: make([]int, len(s.in.options)),
		of:     make([][]int, n), who: make([][][]int, n), length: make([][]int, n),
		free: make([]uint64, n), at: make([]int, n),
		count: map[[2]int]int{}, days: map[[2]int]int{}, cover: map[[2]int]int{}, busy: map[[2]int]int{},
		time: map[[2]int]int{}, taken: map[[2]int]int{},
	}
	index := map[seat]int{}
	present := map[[2]int]map[int]bool{} // (recruiter, day) -> slots
	there := map[[2]int]map[int]bool{}   // (recruiter, seat) -> slots

	for _, options := range s.optionsOf {
		for _, o := range options {
			opt := &s.in.options[o]

			switch {
			case len(opt.starts) == 0:
				g.seatOf[o] = neverHeld

				continue
			case opt.place < 0:
				g.seatOf[o] = noPlace

				continue
			}

			st := seat{opt.place, s.in.day[opt.starts[0]]}
			if s.in.day[opt.starts[len(opt.starts)-1]] != st.day {
				st.day = -1
			}

			i, ok := index[st]
			if !ok {
				i = len(g.seats)
				index[st] = i
				g.seats = append(g.seats, st)
			}

			g.seatOf[o] = i

			for _, h := range opt.recruiters {
				if there[[2]int{h, i}] == nil {
					there[[2]int{h, i}] = map[int]bool{}
				}

				for _, t := range opt.starts {
					for u := t; u < t+opt.length; u++ {
						there[[2]int{h, i}][u] = true

						key := [2]int{h, s.in.day[u]}
						if present[key] == nil {
							present[key] = map[int]bool{}
						}

						present[key][u] = true
					}
				}
			}
		}
	}

	choice := false

	for c := range s.optionsOf {
		g.at[c] = -1
		s.sendable(g, c)

		choice = choice || len(g.of[c]) > 1
	}

	if !choice {
		return nil
	}

	g.placeAt, g.dayAt = 1, -1

	for _, at := range []int{s.visitsAt, s.gapAt, s.idleAt, s.crumbsAt, s.spanAt} {
		switch {
		case at < 0:
		case at < s.placesAt:
			g.placeAt, g.dayAt = 2, 1
		case g.dayAt < 0:
			g.dayAt = 2
		}
	}

	for key, slots := range present {
		g.cover[key] = len(slots)
	}

	for key, slots := range there {
		g.time[key] = len(slots)
	}

	step := int(s.in.g.step / time.Minute)

	for _, a := range g.seats {
		for _, b := range g.seats {
			if j := (s.journey(a.place, b.place) + step - 1) / step; j > 0 && (g.gap == 0 || j < g.gap) {
				g.gap = j
			}
		}
	}

	return g
}

// sendable sets the seats candidate c may be sent to, with the recruiters
// they would be heard by at each and the slots it would take: the seats
// where every part that has a choice of seats may be held, when there are
// two at least; or their one seat, when all they have is held there. A
// candidate who is neither is sent nowhere and counts nowhere.
func (s *searcher) sendable(g *gathering, c int) {
	var (
		free  uint64
		seats []int // of the parts that have a choice, in the order of the options
		all   []int // of every option
	)

	for part, holders := range s.holding[c] {
		var mine []int

		elsewhere := false // held at no place too: no seat decides for it

		for _, o := range holders {
			switch i := g.seatOf[o]; {
			case i == noPlace:
				elsewhere = true
			case i >= 0 && !slices.Contains(mine, i):
				mine = append(mine, i)
			}
		}

		if elsewhere || len(mine) < 2 {
			continue
		}

		if free == 0 {
			seats = mine
		} else {
			seats = slices.DeleteFunc(seats, func(i int) bool { return !slices.Contains(mine, i) })
		}

		free |= 1 << part
	}

	for _, o := range s.optionsOf[c] {
		if i := g.seatOf[o]; i >= 0 && !slices.Contains(all, i) {
			all = append(all, i)
		}
	}

	switch {
	case len(seats) > 1:
		g.free[c] = free
	case free == 0 && len(all) == 1:
		seats = all
	default:
		return
	}

	// In the order of the options, as the seats were met.
	slices.SortFunc(seats, func(a, b int) int { return cmp.Compare(slices.Index(all, a), slices.Index(all, b)) })

	g.of[c] = seats
	g.who[c] = make([][]int, len(seats))
	g.length[c] = make([]int, len(seats))

	for _, o := range s.optionsOf[c] {
		k := slices.Index(seats, g.seatOf[o])
		if k < 0 || g.free[c] != 0 && s.optMask[o]&g.free[c] == 0 {
			continue
		}

		opt := &s.in.options[o]
		if g.length[c][k] == 0 || opt.length < g.length[c][k] {
			g.length[c][k] = opt.length
		}

		for _, h := range opt.recruiters {
			if !slices.Contains(g.who[c][k], h) {
				g.who[c][k] = append(g.who[c][k], h)
			}
		}
	}
}

// held returns the seat where candidate c, placed already, is: the one of
// the parts they would be sent for, as an index of their seats, or -1 when
// they are at none of them.
func (g *gathering) held(s *searcher, c int) int {
	for _, pl := range s.plans[c] {
		if g.free[c] != 0 && s.optMask[pl.option]&g.free[c] == 0 {
			continue
		}

		if k := slices.Index(g.of[c], g.seatOf[pl.option]); k >= 0 {
			return k
		}
	}

	return -1
}

// left returns the slots that the recruiter of candidate c with the least
// time left at their k-th seat still has there; below zero, somebody is
// asked for more than they have.
//
// This is what bounds a seat, and it is counted for each recruiter. A place
// is not a room: two recruiters hear two candidates there at the same
// time, each for as long as they are there. A jury, whose members are at
// every interview held before it, hears one candidate at a time.
func (g *gathering) left(c, k int) int {
	i := g.of[c][k]
	least := 0

	for n, h := range g.who[c][k] {
		key := [2]int{h, i}
		if l := g.time[key] - g.taken[key]; n == 0 || l < least {
			least = l
		}
	}

	return least
}

// over returns the slots recruiter h is asked for on a day and does not
// have: the candidates gathered before them, and a journey for each place
// after the first, against the slots where they may be heard.
func (g *gathering) over(h, day int) int {
	if day < 0 {
		return 0
	}

	key := [2]int{h, day}

	return max(0, g.busy[key]+max(0, g.days[key]-1)*g.gap-g.cover[key])
}

// put adds (sign +1) or removes (-1) candidate c at their k-th seat and
// returns what it changes to the cost.
func (g *gathering) put(c, k, sign int) cost {
	i := g.of[c][k]
	day := g.seats[i].day

	var d cost

	for _, h := range g.who[c][k] {
		d[0] -= g.over(h, day)

		place, second := g.count1(h, i, sign)
		d[g.placeAt] += sign * place

		if g.dayAt >= 0 {
			d[g.dayAt] += sign * second
		}

		if day >= 0 {
			g.busy[[2]int{h, day}] += sign * g.length[c][k]
		}

		g.taken[[2]int{h, i}] += sign * g.length[c][k]

		d[0] += g.over(h, day)
	}

	return d
}

// count1 counts one candidate of recruiter h more (sign +1) or fewer (-1)
// at seat i. It returns 1 as place when the seat becomes, or stops being,
// one where they go, and then 1 as second when it is not the only one of
// their day.
func (g *gathering) count1(h, i, sign int) (place, second int) {
	key := [2]int{h, i}

	g.count[key] += sign
	if sign > 0 && g.count[key] > 1 || sign < 0 && g.count[key] > 0 {
		return 0, 0
	}

	day := g.seats[i].day
	if day < 0 {
		return 1, 0
	}

	g.days[[2]int{h, day}] += sign
	if others := g.days[[2]int{h, day}] - max(sign, 0); others > 0 {
		return 1, 1
	}

	return 1, 0
}

// exchange tries one change, kept when it is not for the worse: a candidate
// to another of their seats where their recruiters have time left, two
// candidates in each other's seat, or the candidates of a recruiter
// together to one seat (see follow).
func (g *gathering) exchange(s *searcher, choosing []int) {
	a := choosing[s.rnd.IntN(len(choosing))]
	ka := g.at[a]

	kind := s.rnd.IntN(4)
	if kind == 1 {
		g.follow(s, a)

		return
	}

	if kind == 0 {
		kb := s.rnd.IntN(len(g.of[a]))
		if kb == ka || g.left(a, kb) < g.length[a][kb] {
			return
		}

		if g.put(a, ka, -1).plus(g.put(a, kb, +1)).worse() {
			g.put(a, kb, -1)
			g.put(a, ka, +1)

			return
		}

		g.at[a] = kb

		return
	}

	b := choosing[s.rnd.IntN(len(choosing))]
	kb := g.at[b]
	// a's seat among b's, and b's among a's
	ab, ba := slices.Index(g.of[b], g.of[a][ka]), slices.Index(g.of[a], g.of[b][kb])

	if a == b || ab < 0 || ba < 0 || g.of[a][ka] == g.of[b][kb] {
		return
	}

	d := g.put(a, ka, -1).plus(g.put(b, kb, -1)).plus(g.put(a, ba, +1)).plus(g.put(b, ab, +1))
	if d.worse() || g.left(a, ba) < 0 || g.left(b, ab) < 0 {
		g.put(a, ba, -1)
		g.put(b, ab, -1)
		g.put(a, ka, +1)
		g.put(b, kb, +1)

		return
	}

	g.at[a], g.at[b] = ba, ab
}

// follow moves candidate a to another of their seats and, with them, the
// other candidates of one of their recruiters who may go there, as long as
// their recruiters have time left there; all come back when it is for the
// worse. One at a time they
// would not go: the first to leave opens a place more for the recruiter,
// and only the last to arrive closes one.
func (g *gathering) follow(s *searcher, a int) {
	kb := s.rnd.IntN(len(g.of[a]))
	if kb == g.at[a] {
		return
	}

	to := g.of[a][kb]
	if len(g.who[a][kb]) == 0 {
		return
	}

	h := g.who[a][kb][s.rnd.IntN(len(g.who[a][kb]))]

	var (
		d     cost
		moved [][2]int // candidate, the seat they left
	)

	for _, b := range g.with[h] {
		k := slices.Index(g.of[b], to)
		if k < 0 || k == g.at[b] || !slices.Contains(g.who[b][k], h) || g.left(b, k) < g.length[b][k] {
			continue
		}

		d = d.plus(g.put(b, g.at[b], -1)).plus(g.put(b, k, +1))
		moved = append(moved, [2]int{b, g.at[b]})
		g.at[b] = k
	}

	if !d.worse() {
		return
	}

	for _, m := range slices.Backward(moved) {
		g.put(m[0], g.at[m[0]], -1)
		g.put(m[0], m[1], +1)
		g.at[m[0]] = m[1]
	}
}

// freeze leaves each candidate the options gather kept for them: for the
// parts it sent somewhere, those held there. thaw gives them all back.
func (s *searcher) freeze() {
	if s.frozen == nil || s.every != nil {
		return
	}

	s.every, s.optionsOf = s.optionsOf, s.frozen

	kept := 0

	for c := range s.frozen {
		if len(s.frozen[c]) < len(s.every[c]) {
			kept++
		}
	}

	s.thawAfter = min(s.prof.Stall, thawPatience*kept)
}

func (s *searcher) thaw() {
	if s.every != nil {
		s.optionsOf, s.every = s.every, nil
	}
}

// thawDue tells, at move it of a search that last found a better schedule
// at move settled, whether the seats are to be given back.
//
// They are once the search has stopped improving with them: for as many
// moves as it takes to say so, which grows with the candidates kept at a
// seat (thawPatience each) up to a stall (see Profile.Stall). Three candidates are
// put in order in a few hundred moves, and keeping them longer where
// gather sent them only keeps the search from a better schedule elsewhere;
// two hundred take a long time, and are best left gathered meanwhile.
//
// A search that is given a number of moves gives the seats back at half of
// them at the latest: it would otherwise end, when they are few, without
// ever having looked elsewhere.
func (s *searcher) thawDue(it, settled, iterations int) bool {
	return s.every != nil && (it-settled > s.thawAfter || iterations > 0 && it > iterations/2)
}
