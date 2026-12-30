package config

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Organisation is a group of candidates, its delegates, who share the
// meetings of the organisation: any one of them may hold each (see
// planning.Problem.Organisations). Meet is written as a candidate's, and
// copied to every delegate; Priority is that of the organisation as a
// whole.
type Organisation struct {
	Members  []string `yaml:"members"`
	Meet     Meets    `yaml:"meet"`
	Priority int      `yaml:"priority"`
}

// organisations adds the organisations of the file to p, the candidates
// being named in candidates: their meetings, copied to each delegate, with
// the number of the shared meeting of each copy (planning.Request.Shared),
// and their days left from first, when known.
func (f *File) organisations(p *planning.Problem, candidates, recruiters map[string]int, juries map[string]jury,
	teams map[string]crew, first string, dates []string,
) error {
	shared := 0

	for _, e := range f.Organisations {
		where := fmt.Sprintf("line %d: organisations: %s", e.Line, e.Name)
		if _, ok := candidates[e.Name]; ok {
			return fmt.Errorf("%s is also a candidate: an organisation needs a name of its own", where)
		}

		if len(e.Value.Members) == 0 {
			return fmt.Errorf("%s has no members", where)
		}

		if len(e.Value.Meet) == 0 {
			return fmt.Errorf("%s has nothing to meet", where)
		}

		org := planning.Organisation{Name: e.Name, Priority: e.Value.Priority}

		var people []Availability

		for _, name := range e.Value.Members {
			c, ok := candidates[NormalizeName(name)]

			switch {
			case !ok:
				return fmt.Errorf("%s: %q is not a candidate of the file", where, name)
			case slices.Contains(org.Members, c):
				return fmt.Errorf("%s: %s is given twice", where, p.Candidates[c].Name)
			}

			org.Members = append(org.Members, c)
			people = append(people, f.Candidates[c].Value.Availability)
		}

		// The same meeting has the same number for every delegate: one per
		// entry of meet, the alternatives of a choice making one.
		number := map[string]int{}

		for _, c := range org.Members {
			before := len(p.Requests)

			requests, _, entry, err := meetsOf(p, c, "organisation "+e.Name, e.Line, e.Value.Meet, recruiters, juries, teams, dates)
			if err != nil {
				return err
			}

			for i := before; i < len(requests); i++ {
				m := e.Value.Meet[entry[i-before]]

				key := "#" + strconv.Itoa(entry[i-before])
				if m.Choice != "" {
					key = "choice " + m.Choice
				}

				if number[key] == 0 {
					shared++
					number[key] = shared
				}

				requests[i].Shared = number[key]

				if own := slices.IndexFunc(requests[:before], func(r planning.Request) bool {
					return r.Candidate == c && r.Recruiter == requests[i].Recruiter && r.Shared == 0
				}); own >= 0 {
					return fmt.Errorf("%s: %s meets %s on their own already", where, p.Candidates[c].Name, p.Recruiters[requests[i].Recruiter].Name)
				}
			}

			p.Requests = requests
		}

		if first != "" {
			org.DaysLeft = f.daysLeftOf(people, e.Value.Meet, nil, nil, first)
		}

		p.Organisations = append(p.Organisations, org)
	}

	return nil
}
