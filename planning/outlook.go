package planning

import (
	"cmp"
	"slices"
	"time"
)

// Outlook is what the hours of a problem let expect, before any search: how
// many of those who ask can be met at most, who is short of time, and how
// the search will go about it.
type Outlook struct {
	// Limits are the objectives that count candidates or meetings and that
	// the hours cut short, in the order of the options: what they may reach
	// at most, out of what they would with time enough. An objective that
	// everybody may satisfy, as far as the hours go, is not there.
	Limits []Limit

	// Short are the recruiters asked for more time than they have, the most
	// short of it first.
	Short []Shortage

	// Pairs tells that the meetings are all of two recruiters at once, of
	// one length and on one day, as at a business forum: the search then
	// exchanges the times of meetings much more, once those held are proven
	// the most there can be (see Profile.KempePairs).
	Pairs bool
}

// Limit is the most an objective may reach, out of all.
type Limit struct {
	Objective Objective
	Priority  int // of MaxPriorities
	DaysLeft  int // of MaxUrgency
	Most, All int
}

// Shortage is a recruiter asked for more time than they have.
type Shortage struct {
	Recruiter int           // the first of their desks
	Asked     time.Duration // what the candidates need of them, at least
	Free      time.Duration // what whole meetings can fill of their time
}

// Outlook works out what the hours let expect of the problem. It plans
// nothing, and what it leaves out may still not fit: the order of the
// interviews, the gaps and the journeys are left aside.
//
// With a choice made once for the whole schedule (see Problem.Links), it
// tells nothing: the hours are those of whichever group is chosen.
func (p *Problem) Outlook(given Options) (Outlook, error) {
	if len(p.Links) > 0 {
		return Outlook{}, nil
	}

	p, _ = p.withDesks()

	o, err := p.withDefaults(given)
	if err != nil {
		return Outlook{}, err
	}

	in, err := newInstance(p, o)
	if err != nil {
		return Outlook{}, err
	}

	s := newSearcher(in, 0)
	out := Outlook{Pairs: s.ofPairs(), Short: s.shortages()}

	for i, cr := range s.crit {
		if cr.required || cr.broken || cr.returns {
			continue
		}

		var all int

		switch {
		case countsCandidates(cr.obj):
			all = s.possibleOrganisations(cr)

			for c, need := range s.needMask {
				if need != 0 && s.possible[c]&need == need && cr.counts(p, c) {
					all++
				}
			}
		case cr.obj == MaxMeetings:
			all = s.allMeetings()
		default:
			continue
		}

		if most := -s.bound[i]; most < all {
			l := Limit{Objective: cr.obj, Most: most, All: all}

			if cr.obj == MaxPriorities {
				l.Priority = cr.level
			}

			if cr.obj == MaxUrgency {
				l.DaysLeft = cr.level
			}

			out.Limits = append(out.Limits, l)
		}
	}

	return out, nil
}

// shortages returns the recruiters asked for more time than they have, all
// their desks together, the most short of it first.
func (s *searcher) shortages() []Shortage {
	free := s.freeHours()
	desks := make([][]int, len(free))

	for h := range free {
		lead := s.in.p.company(h)
		desks[lead] = append(desks[lead], h)
	}

	asked := make([]int, len(free))

	for c, need := range s.needMask {
		if s.possible[c]&need != need {
			continue
		}

		for _, t := range s.takings(c, desks, false) {
			asked[t.of] += t.slots
		}
	}

	var short []Shortage

	for lead, set := range desks {
		slots := 0
		for _, h := range set {
			slots += free[h]
		}

		if len(set) > 0 {
			if most, ok := s.mostHours(set); ok {
				slots = min(slots, most)
			}
		}

		if asked[lead] > slots {
			step := s.in.g.step
			short = append(short, Shortage{lead, time.Duration(asked[lead]) * step, time.Duration(slots) * step})
		}
	}

	slices.SortStableFunc(short, func(a, b Shortage) int { return cmp.Compare(b.Asked-b.Free, a.Asked-a.Free) })

	return short
}
