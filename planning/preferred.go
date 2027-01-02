package planning

import (
	"fmt"
	"math/bits"
	"slices"
	"time"
)

// Somebody free all day may still rather come in the morning. The hours they
// give (Availability) are a rule; those they prefer (Prefers) are a wish,
// which the schedule grants as far as what comes before in the objectives
// allows: the preferred hours of the teachers in timetabling (Rudová, 2001),
// the windows that the patients of a radiotherapy centre ask for (Vieira et
// al., 2020, who count the minutes out of them).
// MinUnpreferredHours counts the wishes that are not granted: for each
// interview, the people there who prefer other hours. Neither how far from them
// it is, a quarter of an hour late being as much out of the morning as three
// hours, nor how much anybody cares.
//
// References:
//   - Rudová, H. (2001). Soft scheduling. arXiv.
//     https://doi.org/10.48550/arXiv.cs/0106004
//   - Vieira, B., Demirtas, D., van de Kamer, J. B., Hans, E. W., Rousseau,
//     L.-M., Lahrichi, N., & van Harten, W. H. (2020). Radiotherapy treatment
//     scheduling considering time window preferences. Health Care Management
//     Science, 23(4), 520–534. https://doi.org/10.1007/s10729-020-09510-8

// prefers tells whether somebody of the problem prefers some hours.
func (p *Problem) prefers() bool {
	return slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.Prefers != nil }) ||
		slices.ContainsFunc(p.Candidates, func(c Candidate) bool { return c.Prefers != nil })
}

// checkHours validates the hours of somebody: when they are there, and when they
// would rather be.
func checkHours(available, prefers []Interval, o Options) error {
	if _, err := normalize(available, o.days()); err != nil {
		return err
	}

	if _, err := normalize(prefers, o.days()); err != nil {
		return fmt.Errorf("prefers: %w", err)
	}

	return nil
}

// preferredTimes are the hours each recruiter and each candidate prefer over
// the period, sorted and merged; nil for those who have no preference.
type preferredTimes struct {
	recruiters, candidates [][]Interval
}

func (p *Problem) preferredTimes() preferredTimes {
	out := preferredTimes{recruiters: make([][]Interval, len(p.Recruiters)), candidates: make([][]Interval, len(p.Candidates))}

	for h := range p.Recruiters {
		out.recruiters[h] = preferred(p.Recruiters[h].Prefers)
	}

	for c := range p.Candidates {
		out.candidates[c] = preferred(p.Candidates[c].Prefers)
	}

	return out
}

// preferred returns the hours preferred, sorted and merged: nil for none
// given, which is not the same as no hour at all.
func preferred(own []Interval) []Interval {
	if own == nil {
		return nil
	}

	merged, _ := normalize(own, MaxDays) // already validated by check

	return append([]Interval{}, merged...)
}

// against counts the people of interview iv who prefer other hours.
func (t preferredTimes) against(iv Interview) int {
	n := 0
	if wanted := t.candidates[iv.Candidate]; wanted != nil && !inside(wanted, iv.Start, iv.End) {
		n++
	}

	for _, h := range iv.Recruiters {
		if wanted := t.recruiters[h]; wanted != nil && !inside(wanted, iv.Start, iv.End) {
			n++
		}
	}

	return n
}

// unpreferred is the value of MinUnpreferredHours.
func unpreferred(p *Problem, s *Schedule) int {
	total, times := 0, p.preferredTimes()
	for _, iv := range s.Interviews {
		total += times.against(iv)
	}

	return total
}

// Unpreferred tells who, in interview iv, would rather have it at other hours
// (see MinUnpreferredHours): whether the candidate does, and which of the
// recruiters.
func (p *Problem) Unpreferred(iv Interview) (candidate bool, recruiters []int) {
	away := func(own []Interval) bool { return own != nil && !inside(preferred(own), iv.Start, iv.End) }

	for _, h := range iv.Recruiters {
		if away(p.Recruiters[h].Prefers) {
			recruiters = append(recruiters, h)
		}
	}

	return away(p.Candidates[iv.Candidate].Prefers), recruiters
}

// wishDoubts reports the hours preferred that count for nothing: nobody listed
// the objective, or nobody is there then for long enough; and the objective
// with nobody who prefers any.
func (p *Problem) wishDoubts(o Options) []Doubt {
	listed := slices.Contains(o.Objectives, MinUnpreferredHours)

	switch some := p.prefers(); {
	case !some && !listed:
		return nil
	case !some:
		return []Doubt{{
			About: "objectives",
			Text:  fmt.Sprintf("%q and nobody prefers any hours: it counts nothing", MinUnpreferredHours.String()),
		}}
	case !listed:
		return []Doubt{{
			About: "objectives",
			Text: fmt.Sprintf("hours somebody prefers, and not %q: they count for nothing — add it to the objectives, after those that hold the meetings",
				MinUnpreferredHours.String()),
		}}
	}

	var out []Doubt

	never := func(name string, own, there []Interval, length time.Duration) {
		if own == nil || length == 0 {
			return
		}

		times := without(intersect(preferred(own), availability(there, o)), o.everyDay(o.Breaks))
		if !slices.ContainsFunc(times, func(iv Interval) bool { return iv.End-iv.Start >= length }) {
			out = append(out, Doubt{
				About: name,
				Text:  fmt.Sprintf("never there for %s in a row at the hours they prefer: no interview can be held then", Length(length)),
			})
		}
	}

	recruiters, candidates := p.shortest(o)
	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		never(r.Name, r.Prefers, r.Availability, recruiters[h])
	}

	for c := range p.Candidates {
		cand := &p.Candidates[c]
		never(cand.Name, cand.Prefers, cand.Availability, candidates[c])
	}

	return out
}

// shortest returns the length of the shortest meeting of each recruiter and of
// each candidate, nought for those who have none.
func (p *Problem) shortest(o Options) (recruiters, candidates []time.Duration) {
	recruiters, candidates = make([]time.Duration, len(p.Recruiters)), make([]time.Duration, len(p.Candidates))

	least := func(at *time.Duration, length time.Duration) {
		if *at == 0 || length < *at {
			*at = length
		}
	}

	for r := range p.Requests {
		length := p.requestDuration(r, o)
		least(&candidates[p.Requests[r].Candidate], length)

		for _, h := range p.people(r) {
			least(&recruiters[h], length)
		}
	}

	return recruiters, candidates
}

// indexPreferred prepares the count of MinUnpreferredHours: for each slot, how
// many slots from it on are all in the hours somebody prefers.
func (s *searcher) indexPreferred() {
	if s.wishAt < 0 {
		return
	}

	times := s.in.p.preferredTimes()
	s.wishR, s.wishC = s.wishes(times.recruiters), s.wishes(times.candidates)
}

func (s *searcher) wishes(times [][]Interval) [][]int32 {
	out := make([][]int32, len(times))

	for i, wanted := range times {
		if wanted == nil {
			continue
		}

		out[i] = make([]int32, s.in.g.slots)

		for t := range out[i] {
			start := time.Duration(s.in.minute[t]) * time.Minute
			for _, iv := range wanted {
				if iv.Start <= start && start < iv.End {
					out[i][t] = int32((iv.End - start) / s.in.g.step) //nolint:gosec // fewer slots than an int32 holds
				}
			}
		}
	}

	return out
}

// against counts the people of option opt at slot t who prefer other hours.
func (s *searcher) against(opt *option, t int) int {
	n := 0
	if wanted := s.wishC[opt.candidate]; len(wanted) > 0 && int(wanted[t]) < opt.length {
		n++
	}

	for _, h := range opt.recruiters {
		if wanted := s.wishR[h]; len(wanted) > 0 && int(wanted[t]) < opt.length {
			n++
		}
	}

	return n
}

// wishBound is a number of wishes that no schedule grants, when it holds the
// candidates sure and, with most, every candidate as many meetings as a plan
// of theirs can hold (see useBounds). It is the best of two counts. The first
// is by interview: where the candidate prefers the morning and their recruiter
// the afternoon, one of them is not granted, whenever it is; and the interviews
// of a recruiter share out their times, no two at once. The second is by person,
// whatever the lengths: twelve interviews of an hour do not fit in the three
// hours of a recruiter's morning.
func (s *searcher) wishBound(most bool, sure []bool) int {
	return max(s.wishesByInterview(most, sure), s.wishesByPerson(most, sure))
}

func (s *searcher) wishesByInterview(most bool, sure []bool) int {
	total := 0
	rows := make([][][]int, len(s.wishR)) // of each recruiter, for each interview: what each slot costs

	for c, need := range s.needMask {
		if s.pinned[c] || s.possible[c]&need != need || !most && !sure[c] {
			continue // not counted by the search, or nothing says they are met
		}

		if !s.oneWay(c) {
			total += s.leastAgainst(c, most)

			continue
		}

		for _, o := range s.optionsOf[c] {
			opt := &s.in.options[o]
			cost := make([]int, s.in.g.slots)

			for t := range cost {
				cost[t] = unassignable
			}

			for _, t := range opt.starts {
				cost[t] = s.against(opt, t)
			}

			h := opt.recruiters[0] // with others or not, they are in no other interview then
			rows[h] = append(rows[h], cost)
		}
	}

	for _, cost := range rows {
		if len(cost) == 0 || len(cost) > s.in.g.slots {
			continue
		}

		if least := assignment(cost); least < unassignable {
			total += least
		}
	}

	return total
}

// oneWay tells whether candidate c is met in one way only, whenever it is:
// each of their meetings is needed and held by one option, with a recruiter who
// receives one candidate at a time.
func (s *searcher) oneWay(c int) bool {
	opts := s.optionsOf[c]
	if s.needMask[c] != s.fullMask[c] || len(opts) != bits.OnesCount64(s.fullMask[c]) {
		return false
	}

	return !slices.ContainsFunc(opts, func(o int) bool {
		opt := &s.in.options[o]

		return bits.OnesCount64(s.optMask[o]) != 1 || slices.ContainsFunc(opt.recruiters, s.in.p.sits)
	})
}

// leastAgainst returns the fewest wishes not granted in a plan of candidate c,
// the other candidates left aside (see leastTimes); nought when they have too
// many parts to tell.
func (s *searcher) leastAgainst(c int, most bool) int {
	opts := s.optionsOf[c]

	k := bits.OnesCount64(s.fullMask[c])
	if k == 0 || k > maxFewest || (1<<k)*len(opts) > loadBoundWork {
		return 0
	}

	weight := make([]int32, len(opts))

	for i, o := range opts {
		opt := &s.in.options[o]
		least := len(opt.recruiters) + 1

		for _, t := range opt.starts {
			if least = min(least, s.against(opt, t)); least == 0 {
				break
			}
		}

		weight[i] = int32(least) //nolint:gosec // a few people
	}

	least, ok := s.leastOf(c, most, weight, 1)
	if !ok {
		return 0
	}

	return least[0]
}

func (s *searcher) wishesByPerson(most bool, sure []bool) int {
	if len(s.fixed) > 0 {
		return 0 // what is kept as it is takes the hours too, and the search does not count its wishes
	}

	use := s.leastUse(most, sure)
	longestR, longestC := make([]int, len(s.wishR)), make([]int, len(s.wishC))

	for o := range s.in.options {
		opt := &s.in.options[o]
		if len(opt.starts) == 0 {
			continue
		}

		longestC[opt.candidate] = max(longestC[opt.candidate], opt.length)
		for _, h := range opt.recruiters {
			longestR[h] = max(longestR[h], opt.length)
		}
	}

	total := 0

	// over counts the interviews that do not fit in the hours preferred, each
	// as long as can be.
	over := func(wanted []int32, slots, longest int, may func(t int) bool) {
		if wanted == nil || longest == 0 {
			return
		}

		for t := range wanted {
			if wanted[t] > 0 && may(t) {
				slots--
			}
		}

		if slots > 0 {
			total += (slots + longest - 1) / longest
		}
	}

	for h, wanted := range s.wishR {
		if !s.in.p.sits(h) {
			over(wanted, use.slots[h], longestR[h], func(t int) bool { return s.mayBeBusy(h, t) })
		}
	}

	for c, wanted := range s.wishC {
		over(wanted, use.own[c], longestC[c], func(t int) bool { return s.in.availC[c][t] && s.in.session[t] >= 0 })
	}

	return total
}
