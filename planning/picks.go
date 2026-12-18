package planning

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// indexPicks fills picks and pickFirst, given the part of each request.
//
// Several choices of a candidate may share recruiters, such as three
// interviews among the same fifteen companies: each is a part of its own,
// held by one company, and picks keeps a plan from holding a company for
// two of them. Twin choices, with the same alternatives, are told apart by
// nothing but their number: a plan that holds the first with one company
// and the second with another is the plan that holds them the other way
// round. While a plan is built, in the order of time, each twin waits for
// the ones before it (pickFirst), so that the exploration tries each plan
// once rather than once for each order of the twins. It is not a rule of
// the schedule: a plan moved later may hold them in any order.
func (s *searcher) indexPicks(part []int) {
	in := s.in
	shared, _ := in.p.sharedChoices()

	bit := make([]map[int]uint64, len(shared)) // [candidate][recruiter]
	for c, hs := range shared {
		if len(hs) == 0 {
			continue
		}

		bit[c] = make(map[int]uint64, len(hs))
		for i, h := range hs {
			bit[c][h] = 1 << i
		}
	}

	earlier := in.twinChoices(part) // [candidate][part]: the parts of the twins before it

	for o := range in.options {
		opt := &in.options[o]
		c := opt.candidate

		for _, r := range opt.requests {
			req := &in.p.Requests[r]
			if req.Meeting != 0 || req.Choice == 0 || len(req.With) > 0 {
				continue
			}

			s.picks[o] |= bit[c][in.p.company(req.Recruiter)]
			s.pickFirst[o] |= earlier[c][part[r]]
		}

		s.pickFirst[o] &^= s.optMask[o]
	}
}

// twinChoices returns, for each candidate, the parts of their twin choices
// before each part: the choices outside meetings whose alternatives are the
// same in everything (recruiters, ranks, lengths, availabilities, scores),
// in the order of their numbers. Nil for a candidate without twins.
func (in *instance) twinChoices(part []int) []map[int]uint64 {
	out := make([]map[int]uint64, len(in.p.Candidates))

	for c, requests := range in.requestsOf {
		alternatives := map[int][]string{} // [part]: the alternatives of its choice, written out
		partOf := map[int]int{}

		for _, r := range requests {
			req := in.p.Requests[r]
			if req.Meeting != 0 || req.Choice <= 0 || len(req.With) > 0 {
				continue
			}

			p := part[r]
			partOf[req.Choice] = p
			req.Choice = 0
			alternatives[p] = append(alternatives[p], fmt.Sprintf("%+v", req))
		}

		groups := map[string][]int{} // [alternatives]: the parts of the twins, in order
		for _, ch := range slices.Sorted(maps.Keys(partOf)) {
			p := partOf[ch]
			alts := alternatives[p]
			slices.Sort(alts)
			key := strings.Join(alts, "\n")
			groups[key] = append(groups[key], p)
		}

		for _, ps := range groups {
			if len(ps) < 2 {
				continue
			}

			if out[c] == nil {
				out[c] = map[int]uint64{}
			}

			var before uint64
			for _, p := range ps {
				out[c][p] = before
				before |= 1 << p
			}
		}
	}

	return out
}
