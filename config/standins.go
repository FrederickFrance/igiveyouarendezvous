package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// standIns reads who may stand in for each recruiter of p.
func (f *File) standIns(p *planning.Problem, recruiters map[string]int) error {
	for h, e := range f.Recruiters {
		for _, text := range e.Value.StandIns {
			name := NormalizeName(text)
			by, known := recruiters[name]

			switch {
			case !known:
				return fmt.Errorf("line %d: recruiter %s: stand-in %q is not among the recruiters", e.Line, e.Name, name)
			case by == h:
				return fmt.Errorf("line %d: recruiter %s cannot stand in for themselves", e.Line, e.Name)
			case slices.Contains(p.Recruiters[h].StandIns, by):
				return fmt.Errorf("line %d: recruiter %s: stand-in %s is given twice", e.Line, e.Name, name)
			}

			p.Recruiters[h].StandIns = append(p.Recruiters[h].StandIns, by)
		}
	}

	return nil
}

// stoodIn is a place that a plan gives to a stand-in: interview k of the
// candidate, where by holds the place of away.
type stoodIn struct{ k, away, by int }

// toldStandIns puts back, in the interviews ivs that a plan gives a candidate,
// those whose place a stand-in holds, as the plan tells it (in-place-of): pis
// are the interviews as written. Where the candidate no longer asks for them,
// the stand-in is there in their own name. It also returns who is not in the
// problem any more, if anybody.
func toldStandIns(p *planning.Problem, mine []int, ivs []planning.Interview, pis []planInterview, recruiters map[string]int) ([]stoodIn, string, error) {
	var out []stoodIn

	for k := range ivs {
		for _, text := range slices.Sorted(maps.Keys(pis[k].InPlaceOf)) {
			by, known := recruiters[NormalizeName(text)]
			if !known || !slices.Contains(ivs[k].Recruiters, by) {
				return nil, "", fmt.Errorf("line %d: in-place-of: %s is not one of the recruiters of the interview", pis[k].line, NormalizeName(text))
			}

			name := NormalizeName(pis[k].InPlaceOf[text])
			if name == "" {
				return nil, "", fmt.Errorf("line %d: in-place-of: whose place does %s hold?", pis[k].line, NormalizeName(text))
			}

			away, known := recruiters[name]
			if !known {
				return nil, name + " is not a recruiter of the problem file any more", nil
			}

			if slices.Contains(ivs[k].Recruiters, away) {
				return nil, "", fmt.Errorf("line %d: in-place-of: %s is in the interview", pis[k].line, name)
			}

			if slices.ContainsFunc(mine, func(r int) bool { return p.Requests[r].Recruiter == away || slices.Contains(p.Requests[r].With, away) }) {
				ivs[k].Recruiters = swapped(ivs[k].Recruiters, by, away)
				out = append(out, stoodIn{k, away, by})
			}
		}
	}

	return out, "", nil
}

// placesHeld says, for a plan, whose place each stand-in of interview iv holds.
func placesHeld(p *planning.Problem, iv planning.Interview) []*yaml.Node {
	held := map[int]int{}

	for _, r := range iv.Requests {
		for _, sub := range p.Requests[r].StandsFor {
			if slices.Contains(iv.Recruiters, sub.By) {
				held[sub.By] = sub.Away
			}
		}
	}

	out := make([]*yaml.Node, 0, 2*len(held))
	for _, by := range slices.Sorted(maps.Keys(held)) {
		out = append(out, scalar(p.Recruiters[by].Name), scalar(p.Recruiters[held[by]].Name))
	}

	return out
}

// findStandIns does the same where the plan, written by hand, does not tell: it
// puts back those whose place a stand-in takes, somebody the candidate does not
// ask for, and who may stand in for one they ask for more often than the plan
// has them meet.
func findStandIns(p *planning.Problem, mine []int, ivs []planning.Interview, pis []planInterview) []stoodIn {
	asked := map[int]int{} // how many times

	for _, r := range mine {
		asked[p.Requests[r].Recruiter]++
		for _, h := range p.Requests[r].With {
			asked[h]++
		}
	}

	met := func(h int) int {
		n := 0

		for _, iv := range ivs {
			if slices.Contains(iv.Recruiters, h) {
				n++
			}
		}

		return n
	}

	var out []stoodIn

	for k := range ivs {
		if len(pis[k].InPlaceOf) > 0 {
			continue // told
		}

		for _, by := range slices.Clone(ivs[k].Recruiters) {
			if asked[by] > 0 {
				continue
			}

			for away := range p.Recruiters {
				if asked[away] > met(away) && slices.Contains(p.Recruiters[away].StandIns, by) {
					ivs[k].Recruiters = swapped(ivs[k].Recruiters, by, away)
					out = append(out, stoodIn{k, away, by})

					break
				}
			}
		}
	}

	return out
}

// keepStandIns gives their places back to the stand-ins, and has problem p
// know that they hold them. Where the problem cannot tell it (see
// planning.Problem.StandIn), the interview is read all the same: a delay or
// another absence is set from it, and a search plans the candidate again.
func keepStandIns(p *planning.Problem, ivs []planning.Interview, found []stoodIn) {
	for _, st := range found {
		iv := &ivs[st.k]

		if len(iv.Requests) > 0 {
			if q, err := p.StandIn(*iv, st.away, st.by); err == nil {
				*p = *q
			}
		}

		iv.Recruiters = swapped(iv.Recruiters, st.away, st.by)
	}
}

// swapped returns a sorted list with one in place of another.
func swapped(list []int, old, now int) []int {
	out := slices.Clone(list)
	out[slices.Index(out, old)] = now
	slices.Sort(out)

	return out
}

// tellStandIns says who stands in for whom, with which candidates, in the
// order of the plan.
func tellStandIns(p *planning.Problem, all []stoodIn, candidates []int) []string {
	type pair struct{ away, by int }

	var order []pair

	with := map[pair][]string{}

	for i, st := range all {
		pr := pair{st.away, st.by}
		if with[pr] == nil {
			order = append(order, pr)
		}

		with[pr] = append(with[pr], p.Candidates[candidates[i]].Name)
	}

	out := make([]string, 0, len(order))
	for _, pr := range order {
		out = append(out, fmt.Sprintf("%s stands in for %s with %s", p.Recruiters[pr.by].Name, p.Recruiters[pr.away].Name, strings.Join(with[pr], ", ")))
	}

	return out
}
