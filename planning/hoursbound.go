package planning

import (
	"cmp"
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"sync"
)

// This file holds the bound of what is counted by candidate — the complete
// ones, of a priority or not, and the meetings — when there is not enough
// time for everybody.
//
// Whoever is met takes time of the recruiters, and the time of each of them
// is known. Put a price on the time of those who are asked for more than
// they have, and nothing on the others': a schedule sells no more than the
// time there is, so it is worth at most the price of all that time, plus,
// for each candidate, what they are worth beyond the price of the time they
// take, when that is something. That holds whatever the prices (it is weak
// duality: a Lagrangian relaxation, Held & Karp, 1970; Fisher, 1981), so
// they may be looked for by any means, and the bound is worked out from
// them in whole numbers.
//
// They are looked for one at a time: the bound as a function of one price
// is convex and made of straight lines, so that the best price is where the
// candidates it still leaves something fill the time of the recruiter. Such
// a descent may stop short of the best prices, all together: it starts
// again a few times, in other orders and from other prices, always the same.
//
// The times of the interviews are left aside, but for the runs of free time
// they have to fit into: a recruiter free for fifty minutes gives half an
// hour to meetings of half an hour.
//
// References:
//
//   - Fisher, M. L. (1981). The Lagrangian relaxation method for solving
//     integer programming problems. Management Science, 27(1), 1–18.
//     https://doi.org/10.1287/mnsc.27.1.1
//   - Held, M., & Karp, R. M. (1970). The traveling-salesman problem and
//     minimum spanning trees. Operations Research, 18(6), 1138–1162.
//     https://doi.org/10.1287/opre.18.6.1138

const (
	hoursStarts = 10      // the prices the descent starts from
	hoursRounds = 50      // the most times it goes over all of them
	hoursUnit   = 1 << 20 // the prices are whole numbers of these parts of one
)

// claim is what a candidate is worth when they are met, and the slots they
// take at least of each set of recruiters that has not enough of them.
type claim struct {
	worth int
	takes []taking
}

// taking is slots taken of the time numbered of.
type taking struct{ of, slots int }

// mostWorth returns the most that the claims held together may be worth,
// or more, when they share the hours.
func mostWorth(claims []claim, hours []int) int {
	// A claim that takes more than there is of anything cannot be held, and
	// where everybody asking can be satisfied there is nothing to share.
	claims = slices.DeleteFunc(slices.Clone(claims), func(cl claim) bool {
		return cl.worth <= 0 || slices.ContainsFunc(cl.takes, func(t taking) bool { return t.slots > hours[t.of] })
	})

	asked := make([]int, len(hours))
	all := 0

	for _, cl := range claims {
		all += cl.worth
		for _, t := range cl.takes {
			asked[t.of] += t.slots
		}
	}

	by := make([][]taking, len(hours)) // [time]: the claims on it, of being the claim here

	var short []int // the times that are not enough

	for i := range hours {
		if asked[i] > hours[i] {
			short = append(short, i)
		}
	}

	if len(short) == 0 {
		return all
	}

	for j, cl := range claims {
		for _, t := range cl.takes {
			if asked[t.of] > hours[t.of] && t.slots > 0 {
				by[t.of] = append(by[t.of], taking{j, t.slots})
			}
		}
	}

	// The most short of time first: the first priced takes on itself all it
	// can, and leaves the others little to add.
	slices.SortStableFunc(short, func(a, b int) int { return cmp.Compare(asked[b]*hours[a], asked[a]*hours[b]) })

	dearest := 0. // no price above it leaves anything to anybody

	for _, i := range short {
		for _, t := range by[i] {
			dearest = max(dearest, float64(claims[t.of].worth)/float64(t.slots))
		}
	}

	best := all
	rnd := rand.New(rand.NewPCG(1, 85)) //nolint:gosec // the same starts every time, not a secret

	// Free first, then in another order each time, from free and from
	// prices drawn in turn: a descent stops where no price alone lowers the
	// bound, and two of them would together.
	for start := range hoursStarts {
		price := make([]float64, len(hours))

		if start > 0 {
			rnd.Shuffle(len(short), func(i, j int) { short[i], short[j] = short[j], short[i] })
		}

		if start > 1 && start%2 == 1 {
			for _, i := range short {
				price[i] = float64(rnd.IntN(5)) / 4 * dearest
			}
		}

		lowerPrices(claims, by, hours, short, price)
		best = min(best, worthAt(claims, by, hours, price))
	}

	// Meetings of three recruiters each count by three: seventeen are
	// fifteen.
	step := 0
	for _, cl := range claims {
		step = gcd(step, cl.worth)
	}

	return best - best%step
}

// lowerPrices moves the prices of the times in short, one after the other,
// each to where the bound is the lowest, until none moves.
func lowerPrices(claims []claim, by [][]taking, hours, short []int, price []float64) {
	paid := make([]float64, len(claims)) // [claim]: the price of what it takes

	for _, i := range short {
		for _, t := range by[i] {
			paid[t.of] += price[i] * float64(t.slots)
		}
	}

	type kink struct {
		at    float64 // the price under which the claim is still worth something
		slots int
	}

	var kinks []kink

	for range hoursRounds {
		moved := false

		for _, i := range short {
			kinks = kinks[:0]

			for _, t := range by[i] {
				rest := float64(claims[t.of].worth) - paid[t.of] + price[i]*float64(t.slots)
				if at := rest / float64(t.slots); at > 0 {
					kinks = append(kinks, kink{at, t.slots})
				}
			}

			slices.SortFunc(kinks, func(a, b kink) int {
				switch {
				case a.at > b.at:
					return -1
				case a.at < b.at:
					return 1
				default:
					return a.slots - b.slots
				}
			})

			next, sold := 0., 0

			for _, k := range kinks {
				if sold += k.slots; sold > hours[i] {
					next = k.at

					break
				}
			}

			if d := next - price[i]; d > 1e-9 || d < -1e-9 {
				for _, t := range by[i] {
					paid[t.of] += d * float64(t.slots)
				}

				price[i], moved = next, true
			}
		}

		if !moved {
			return
		}
	}
}

// worthAt is the bound at those prices, rounded to whole parts of one: it
// holds whatever they are, and whatever became of them on the way.
func worthAt(claims []claim, by [][]taking, hours []int, price []float64) int {
	paid := make([]int, len(claims))
	total := 0

	for i, p := range price {
		parts := max(0, int(p*hoursUnit+0.5))
		total += parts * hours[i]

		for _, t := range by[i] {
			paid[t.of] += parts * t.slots
		}
	}

	for j, cl := range claims {
		total += max(0, cl.worth*hoursUnit-paid[j])
	}

	return total / hoursUnit
}

// hoursBound returns the most that criterion cr, one that counts candidates
// or meetings, may reach over the candidates of the search, or more, given
// the hours of the recruiters. The meetings of the organisations are left
// to the caller: they are nobody's in particular.
func (s *searcher) hoursBound(cr criterion) int {
	c := &s.in.hours
	key := hoursKey{obj: cr.obj, level: cr.level, kept: len(s.fixed)}

	c.mu.Lock()
	defer c.mu.Unlock()

	if n, ok := c.most[key]; ok {
		return n
	}

	n := s.workOutHours(cr)

	if c.most == nil {
		c.most = map[hoursKey]int{}
	}

	c.most[key] = n

	return n
}

// hoursCache keeps what hoursBound works out for the searchers of an
// instance, which all ask the same.
type hoursCache struct {
	mu   sync.Mutex
	most map[hoursKey]int
}

type hoursKey struct {
	obj         Objective
	level, kept int
}

func (s *searcher) workOutHours(cr criterion) int {
	worth := make([]int, len(s.needMask))

	for c, need := range s.needMask {
		switch {
		case s.possible[c]&need != need:
		case cr.obj == MaxMeetings:
			worth[c] = s.mostMeetings(c)
		case need != 0 && cr.counts(s.in.p, c):
			worth[c] = 1
		}
	}

	// The sets of recruiters whose time is counted together: each on their
	// own; the desks of one of them; those who share a choice or a team,
	// when only one of them has to come.
	sets := make([][]int, 0, len(s.busy))
	seen := map[string]bool{}
	add := func(set []int) {
		var key []byte
		for _, h := range set {
			key = binary.AppendVarint(key, int64(h))
		}

		if !seen[string(key)] {
			seen[string(key)] = true
			sets = append(sets, set)
		}
	}

	desks := make([][]int, len(s.busy))
	for h := range s.busy {
		add([]int{h})

		lead := s.in.p.company(h)
		desks[lead] = append(desks[lead], h)
	}

	for _, set := range desks {
		if len(set) > 1 {
			add(set)
		}
	}

	for c := range worth {
		if worth[c] > 0 {
			_, groups := s.sharers(c)
			for _, set := range groups {
				add(set)
			}
		}
	}

	hours := make([]int, len(sets), len(sets)+1)
	free := s.freeHours()

	for i, set := range sets {
		for _, h := range set {
			hours[i] += free[h]
		}

		if most, ok := s.mostHours(set); ok {
			hours[i] = min(hours[i], most)
		}
	}

	// The rooms last: one for each interview, but for the sittings, which
	// several candidates share.
	if !slices.ContainsFunc(s.optionsOfAll(), func(o int) bool {
		return slices.ContainsFunc(s.in.options[o].recruiters, s.in.p.sits)
	}) {
		hours = append(hours, s.roomHours()...)
	}

	rooms := len(hours) - len(sets)

	claims := make([]claim, 0, len(worth))

	for c, w := range worth {
		if w <= 0 {
			continue
		}

		claims = append(claims, claim{worth: w, takes: s.takings(c, sets, rooms)})
	}

	return mostWorth(claims, hours)
}

// takings returns what the plans of candidate c that hold all they need
// take at least of each of sets, and of the time of the rooms, numbered
// after them, one number for each kind of rooms (see roomHours). Nothing for a candidate with too many parts to
// tabulate (see leastTimes), which only loosens the bound.
func (s *searcher) takings(c int, sets [][]int, rooms int) []taking {
	var (
		groups [][]int
		number []int
	)

	people, _ := s.sharers(c)

	for i, set := range sets {
		if slices.ContainsFunc(set, func(h int) bool { return slices.Contains(people, h) }) {
			groups, number = append(groups, set), append(number, i)
		}
	}

	least, ok := s.leastTimes(c, false, nil, groups, true)
	if !ok {
		return nil
	}

	var takes []taking

	for k, i := range number {
		if least[k] > 0 {
			takes = append(takes, taking{i, least[k]})
		}
	}

	for k := range rooms {
		if k <= s.kindAtLeast(c) {
			takes = append(takes, taking{len(sets) + k, least[len(groups)]})
		}
	}

	return takes
}

// optionsOfAll returns every option of the candidates.
func (s *searcher) optionsOfAll() []int {
	return slices.Concat(s.optionsOf...)
}

// lengthsWith returns the lengths, in slots, of the options recruiter h is
// in, or of all of them for nil, each once.
func (s *searcher) lengthsWith(h *int) []int {
	var lengths []int

	for o := range s.in.options {
		opt := &s.in.options[o]
		if h != nil && !slices.Contains(opt.recruiters, *h) || slices.Contains(lengths, opt.length) {
			continue
		}

		lengths = append(lengths, opt.length)
	}

	return lengths
}

// freeHours returns the slots each recruiter can give at most to interviews
// the search places: what fits whole into their runs of free time, times
// the candidates they receive at once.
func (s *searcher) freeHours() []int {
	free := make([]int, len(s.busy))

	for h := range free {
		lengths := s.lengthsWith(&h)

		if len(lengths) == 0 {
			continue
		}

		free[h] = s.fillable(lengths, func(t int) bool {
			return s.in.availR[h][t] && !s.lost(h, t)
		}) * max(1, s.in.p.Recruiters[h].Capacity)
	}

	return free
}

// mostHours returns the slots that the most meetings of a recruiter (see
// Recruiter.MaxMeetings) last at most, set being all their desks: only when
// they receive one candidate at a time, and in meetings of their own alone,
// the others' that they join counting for nothing there (see overMost).
func (s *searcher) mostHours(set []int) (int, bool) {
	p := s.in.p
	lead := p.company(set[0])
	most := p.Recruiters[lead].MaxMeetings

	if day := p.Recruiters[lead].MaxPerDay; day > 0 {
		if all := day * max(1, s.days); most == 0 || all < most {
			most = all
		}
	}

	if most == 0 {
		return 0, false
	}

	for h := range p.Recruiters {
		if (p.company(h) == lead) != slices.Contains(set, h) {
			return 0, false // other people, or not all the desks
		}
	}

	longest := 0

	for o := range s.in.options {
		opt := &s.in.options[o]
		if !slices.ContainsFunc(opt.recruiters, func(h int) bool { return slices.Contains(set, h) }) {
			continue
		}

		if slices.ContainsFunc(opt.recruiters, p.sits) ||
			!slices.ContainsFunc(opt.requests, func(r int) bool { return p.company(p.Requests[r].Recruiter) == lead }) {
			return 0, false
		}

		longest = max(longest, opt.length)
	}

	return most * longest, true
}

// fillable returns the most slots that interviews of those lengths fill, in
// the runs of slots of the hours of the day that may tells, one after the
// other in each run.
func (s *searcher) fillable(lengths []int, may func(t int) bool) int {
	total, run := 0, 0

	end := func() {
		// reach[n]: whether interviews one after the other last n slots.
		reach := make([]bool, run+1)
		reach[0] = true
		most := 0

		for n := range reach {
			for _, l := range lengths {
				if n >= l && reach[n-l] {
					reach[n], most = true, n
				}
			}
		}

		total += most
		run = 0
	}

	for t := range s.in.day {
		if t > 0 && s.in.day[t] != s.in.day[t-1] {
			end()
		}

		if s.in.session[t] < 0 || !may(t) {
			end()

			continue
		}

		run++
	}

	end()

	return total
}
