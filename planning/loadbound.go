package planning

import (
	"math/bits"
	"slices"
	"time"
)

// This file holds the bound of MinRecruiterLoad: the loads no schedule can
// go under, rank by rank, once the objectives listed before it are at their
// best.
//
// A schedule with every recruiter idle is the lightest there is, so the
// load has no bound of its own. What bounds it is what comes before it:
// when the meetings are all held, or the candidates all served, each
// recruiter has work that nobody else can do, and the work that several can
// do has to go to one of them. The times are left aside, as they are for
// the other bounds: the recruiters are taken to be free whenever needed.
//
// The work nobody else can do is, candidate by candidate, the least time
// the candidate takes of the recruiter in any of the plans that hold what
// the objectives before the load make them hold. The work several can do —
// a choice between recruiters, a team met by any one of its members — is
// what the candidate takes of all of them together beyond that, and it is
// shared out so that the most loaded recruiter is as light as can be, then
// the next, and so on: by slots, each one given to the least loaded
// recruiter that moving the slots given before can free, which is an
// optimal semi-matching (Harvey et al., 2006). Sharing by slots lets an
// interview be cut between two recruiters, which no schedule does: the
// loads found are no more than those of any schedule, which is what a bound
// is, and they are those of a schedule wherever no interview needs cutting.
//
// The recruiters who receive several candidates at once (see
// Recruiter.Capacity) are counted apart: their time is that of their
// candidates divided by their seats, at least.
//
// References:
//
//   - Harvey, N. J. A., Ladner, R. E., Lovász, L., & Tamir, T. (2006).
//     Semi-matchings for bipartite graphs and load balancing. Journal of
//     Algorithms, 59(1), 53–78. https://doi.org/10.1016/j.jalgor.2005.01.003

// loadBoundWork caps the work spent on one candidate by leastTimes: the
// sets of their parts, times their options, times the sets of recruiters
// counted. Past it the candidate is left out, which only loosens the bound.
const loadBoundWork = 1 << 24

// loadTask is time that one of several recruiters has to give: units
// slots, each to one of on, and at how many each of them has for now.
type loadTask struct {
	units int
	on    []int
	at    []int
}

// loadBounds sets in b, the bounds of the criteria so far, those of
// MinRecruiterLoad: the loads of the recruiters, the most loaded first,
// that no schedule goes under while the criteria before them are at their
// bounds — which is all that proven asks of a bound.
func (s *searcher) loadBounds(b []int) {
	if s.loadFrom == s.loadTo {
		return
	}

	// In minutes, as the loads are: the step is a whole number of them (see
	// Options.Step).
	unit := int(s.in.g.step / time.Minute)

	// What the fixed interviews take, as they are.
	load := make([]int, len(s.busy))

	for h := range load {
		fixed := s.loadOff[h]
		if s.fixedBusy != nil {
			fixed += time.Duration(s.fixedBusy[h].count()) * s.in.g.step
		}

		load[h] = int(fixed / time.Minute)
	}

	most, sure := s.heldBefore(b, s.loadFrom)
	seated := make([]int, len(load)) // [recruiter]: the slots of the candidates they receive several at once

	var tasks []loadTask

	for c, need := range s.needMask {
		if s.possible[c]&need != need || !most && !sure[c] {
			continue // nothing says the candidate is met
		}

		people, groups := s.sharers(c)

		least, ok := s.leastTimes(c, most, people, groups, false)
		if !ok {
			continue
		}

		own := map[int]int{}

		for i, h := range people {
			own[h] = least[i]

			if s.in.p.sits(h) {
				seated[h] += least[i]
			} else {
				load[h] += least[i] * unit
			}
		}

		for i, group := range groups {
			units := least[len(people)+i]
			for _, h := range group {
				units -= own[h]
			}

			if units > 0 {
				tasks = append(tasks, loadTask{units: units, on: group, at: make([]int, len(group))})
			}
		}
	}

	for h, slots := range seated {
		seats := s.in.p.Recruiters[h].Capacity
		if slots > 0 && seats > 0 {
			load[h] = max(load[h], (slots+seats-1)/seats*unit)
		}
	}

	shareOut(load, unit, tasks)
	slices.Sort(load)

	for rank := range load {
		b[s.loadFrom+rank] = load[len(load)-1-rank]
	}
}

// heldBefore tells what the criteria before the one at upto hold when they
// are at their bounds b: whether every candidate has as
// many meetings as a plan of theirs can hold (see mostMeetings), and which
// candidates are complete for sure.
func (s *searcher) heldBefore(b []int, upto int) (most bool, sure []bool) {
	sure = make([]bool, len(s.needMask))
	able := func(c int) bool { return s.needMask[c] != 0 && s.possible[c]&s.needMask[c] == s.needMask[c] }

	for i, cr := range s.crit[:upto] {
		switch {
		case cr.required:
			for c := range sure {
				sure[c] = sure[c] || s.needed[c] && able(c)
			}
		case cr.broken, cr.returns, cr.called:
		case cr.obj == MaxMeetings:
			// When the recruiters' hours cut the count short, some
			// candidates go without: which ones is not known.
			most = -b[i] == s.allMeetings()
		case countsCandidates(cr.obj):
			n := s.possibleOrganisations(cr)

			for c := range sure {
				if able(c) && cr.counts(s.in.p, c) {
					n++
				}
			}

			if -b[i] != n {
				continue // the recruiters' hours cut the count short: which candidates is not known
			}

			for c := range sure {
				sure[c] = sure[c] || able(c) && cr.counts(s.in.p, c)
			}
		}
	}

	return most, sure
}

// sharers returns the recruiters the options of candidate c involve, and
// the groups of two or more among them that share a choice of the candidate
// or a team they meet, joined when they have a recruiter in common. A
// recruiter who receives several candidates at once makes no group: their
// time is not the sum of their candidates'.
func (s *searcher) sharers(c int) (people []int, groups [][]int) {
	for _, o := range s.optionsOf[c] {
		for _, h := range s.in.options[o].recruiters {
			if !slices.Contains(people, h) {
				people = append(people, h)
			}
		}
	}

	slices.Sort(people)

	type key struct{ meeting, choice, team int }

	group := map[int]int{} // [recruiter]: the group they are of, by its first member
	first := map[key]int{}

	find := func(h int) int {
		for group[h] != h {
			h = group[h]
		}

		return h
	}

	for _, r := range s.in.requestsOf[c] {
		req := &s.in.p.Requests[r]
		if req.Choice == 0 && req.Team == 0 {
			continue
		}

		k := key{req.Meeting, req.Choice, req.Team}

		for _, h := range append([]int{req.Recruiter}, req.With...) {
			if _, ok := group[h]; !ok {
				group[h] = h
			}

			if f, ok := first[k]; ok {
				group[find(h)] = find(f)
			} else {
				first[k] = h
			}
		}
	}

	members := map[int][]int{}

	for _, h := range people {
		if _, ok := group[h]; ok {
			members[find(h)] = append(members[find(h)], h)
		}
	}

	for _, h := range people { // in the order of the recruiters
		if _, ok := group[h]; !ok {
			continue
		}

		if m := members[find(h)]; len(m) > 1 && m[0] == h && !slices.ContainsFunc(m, s.in.p.sits) {
			groups = append(groups, m)
		}
	}

	return people, groups
}

// leastTimes returns the least time, in slots, that the plans of candidate
// c take of each of people, then of each of groups as a whole: over the
// plans that hold all the candidate needs and, with most, as many meetings
// as a plan can (see mostMeetings). With whole, two more come last: the
// least time of the candidate themselves, and the fewest interviews. It is
// not ok for a candidate with too many parts to tabulate.
func (s *searcher) leastTimes(c int, most bool, people []int, groups [][]int, whole bool) (least []int, ok bool) {
	k := bits.OnesCount64(s.fullMask[c])
	opts := s.optionsOf[c]

	involved := len(people) + len(groups)

	sets := involved
	if whole {
		sets += 2
	}

	if k == 0 || k > maxFewest || sets == 0 || (1<<k)*len(opts)*sets > loadBoundWork {
		return nil, false
	}

	// weight[i*sets+j]: the time option i takes of set j.
	weight := make([]int32, len(opts)*sets)

	for i, o := range opts {
		opt := &s.in.options[o]

		if whole {
			weight[i*sets+involved] = int32(opt.length) //nolint:gosec // a few slots
			weight[i*sets+involved+1] = 1
		}

		for j := range involved {
			set := []int{0}
			if j < len(people) {
				set[0] = people[j]
			} else {
				set = groups[j-len(people)]
			}

			n := 0

			for _, h := range opt.recruiters {
				if slices.Contains(set, h) {
					n++
				}
			}

			weight[i*sets+j] = int32(n * opt.length) //nolint:gosec // a few people for a few slots
		}
	}

	return s.leastOf(c, most, weight, sets)
}

// leastOf returns, for each of sets of weights, the least a plan of candidate
// c weighs (see leastTimes), weight[i*sets+j] being that of their option i in
// set j.
func (s *searcher) leastOf(c int, most bool, weight []int32, sets int) (least []int, ok bool) {
	k := bits.OnesCount64(s.fullMask[c])
	opts := s.optionsOf[c]

	// count[m]: the most meetings of a plan holding exactly the parts of m,
	// or none; spent[m*sets+j]: the least time such a plan takes of set j.
	const none = -1

	count := make([]int16, 1<<k)
	spent := make([]int32, (1<<k)*sets)

	for m := 1; m < len(count); m++ {
		count[m] = none
		low := m & -m

		for i, o := range opts {
			// The options of c only hold its k <= maxFewest parts.
			om := int(s.optMask[o]) //nolint:gosec // at most maxFewest bits
			rest := m ^ om

			if om&low == 0 || om&^m != 0 || count[rest] == none {
				continue
			}

			n := int16(0)
			if most {
				n = count[rest] + int16(s.ownMeetings(o)) //nolint:gosec // the requests of an interview
			}

			for j := range sets {
				t := spent[rest*sets+j] + weight[i*sets+j]
				if n > count[m] || n == count[m] && t < spent[m*sets+j] {
					spent[m*sets+j] = t
				}
			}

			count[m] = max(count[m], n)
		}
	}

	need := int(s.needMask[c]) //nolint:gosec // at most maxFewest bits
	best := int16(none)
	least = make([]int, sets)

	for m, n := range count {
		if m&need != need || n == none || n < best {
			continue
		}

		for j := range sets {
			if t := int(spent[m*sets+j]); n > best || t < least[j] {
				least[j] = t
			}
		}

		best = n
	}

	return least, best != none
}

// shareOut gives the units of the tasks to the recruiters, on top of their
// loads, a unit of time each, so that the most loaded recruiter is as light
// as can be, then the next, and so on. Each unit goes to the least loaded
// recruiter that it can reach: one of those of its task, or one that takes
// over a unit from them, or from one who takes over in turn (the
// cost-reducing paths of Harvey et al.). A unit given this way leaves the
// loads as light as they can be for the units given so far.
func shareOut(load []int, unit int, tasks []loadTask) {
	type seat struct{ task, at int }

	// of[h]: the tasks recruiter h may take units of, and where they are
	// among those of the task.
	of := make([][]seat, len(load))

	for t := range tasks {
		for i, h := range tasks[t].on {
			of[h] = append(of[h], seat{t, i})
		}
	}

	var (
		from    = make([]seat, len(load)) // [recruiter]: the task a unit comes to them from
		reached = make([]bool, len(load))
		through = make([]int, len(tasks)) // [task]: where, among its recruiters, the one it gives a unit up from
		seen    = make([]bool, len(tasks))
		queue   []int
	)

	for t := range tasks {
		for range tasks[t].units {
			clear(reached)
			clear(seen)

			queue = append(queue[:0], t)
			seen[t] = true
			to := -1

			for len(queue) > 0 {
				task := queue[0]
				queue = queue[1:]

				for i, h := range tasks[task].on {
					if reached[h] {
						continue
					}

					reached[h], from[h] = true, seat{task, i}
					if to < 0 || load[h] < load[to] {
						to = h
					}

					// The tasks with a unit on h may send it elsewhere.
					for _, other := range of[h] {
						if !seen[other.task] && tasks[other.task].at[other.at] > 0 {
							seen[other.task], through[other.task] = true, other.at
							queue = append(queue, other.task)
						}
					}
				}
			}

			if to < 0 {
				break // a task nobody can take
			}

			load[to] += unit //nolint:gosec // a recruiter: one was reached

			for h := to; ; {
				via := from[h]
				tasks[via.task].at[via.at]++

				if via.task == t {
					break
				}

				tasks[via.task].at[through[via.task]]--
				h = tasks[via.task].on[through[via.task]]
			}
		}
	}
}
