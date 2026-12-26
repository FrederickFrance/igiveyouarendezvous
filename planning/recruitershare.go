package planning

// This file holds MaxRecruiterFairShare: the share of the meetings asked
// of each recruiter that is held, the worst served first.

// recruiterMeetings returns, for each recruiter, the meetings asked of them
// for MaxRecruiterFairShare, and for each request the meeting it is one of:
// its own index, that of the first copy for a meeting of an organisation,
// or -1 for a request that counts for nobody — an alternative of a choice,
// or the request of a member of a team, which are asked of whichever of
// them comes.
func (p *Problem) recruiterMeetings() (asked, meeting []int) {
	type key struct{ organisation, shared, recruiter int }

	asked = make([]int, len(p.Recruiters))
	meeting = make([]int, len(p.Requests))
	first := map[key]int{}
	of := p.organisationOf()

	for i := range p.Requests {
		r := &p.Requests[i]
		meeting[i] = -1

		if r.Choice > 0 || r.Team > 0 || r.Recruiter < 0 || r.Recruiter >= len(asked) {
			continue
		}

		if r.Shared > 0 {
			org := -1
			if r.Candidate >= 0 && r.Candidate < len(of) {
				org = of[r.Candidate]
			}

			k := key{org, r.Shared, r.Recruiter}
			if j, ok := first[k]; ok {
				meeting[i] = j

				continue
			}

			first[k] = i
		}

		meeting[i] = i
		asked[r.Recruiter]++
	}

	return asked, meeting
}

// recruiterShares counts the recruiters asked for meetings by the share of
// them that is held, as MaxRecruiterFairShare does: a meeting of an
// organisation held by two delegates, which Check refuses, still counts
// once.
func recruiterShares(p *Problem, held []bool) map[share]int {
	asked, meeting := p.recruiterMeetings()
	got := make([]int, len(p.Recruiters))
	seen := map[int]bool{}

	for r, h := range held {
		if m := meeting[r]; h && m >= 0 && !seen[m] {
			seen[m] = true
			got[p.Requests[r].Recruiter]++
		}
	}

	out := map[share]int{}

	for r, n := range asked {
		if n > 0 {
			out[shareOf(got[r], n)]++
		}
	}

	return out
}

// Sharing returns how many the share objective obj shares the meetings out
// between: the candidates who ask for one at least, for MaxFairShare, and
// the recruiters asked for one at least, for MaxRecruiterFairShare. Those
// whose shares no score counts got all of theirs. Nought for any other
// objective.
func (p *Problem) Sharing(obj Objective) int {
	var asked []int

	switch obj {
	case MaxFairShare:
		asked = p.meetingsAsked()
	case MaxRecruiterFairShare:
		asked, _ = p.recruiterMeetings()
	default:
		return 0
	}

	n := 0

	for _, a := range asked {
		if a > 0 {
			n++
		}
	}

	return n
}

// indexRecruiterShares sets the tables of MaxRecruiterFairShare: the range
// of its criteria, the criterion each recruiter counts on with each number
// of their meetings held (-1 with all of them), and the meeting each
// request is one of. The meetings held are counted as the plans are marked
// (see holdRecruiterShares) and the recruiters by score.
func (s *searcher) indexRecruiterShares() {
	at := map[share]int{}

	for i, cr := range s.crit {
		if cr.obj == MaxRecruiterFairShare {
			if len(at) == 0 {
				s.rfFrom = i
			}

			at[cr.share] = i
			s.rfTo = i + 1
		}
	}

	if len(at) == 0 {
		return
	}

	var asked []int

	asked, s.rfMeeting = s.in.p.recruiterMeetings()
	s.rfLevel = make([][]int, len(asked))
	s.rfHeld = make([]int, len(asked))

	for r, n := range asked {
		if n == 0 {
			continue
		}

		s.rfLevel[r] = make([]int, n+1)
		for k := range n {
			s.rfLevel[r][k] = at[shareOf(k, n)]
		}

		s.rfLevel[r][n] = -1
	}
}

// holdRecruiterShares counts the meetings of option o's requests as held
// with their recruiters, or no longer, for MaxRecruiterFairShare. The copies
// of a meeting of an organisation are one meeting, and one delegate at most
// holds it (see sharedFree).
func (s *searcher) holdRecruiterShares(requests []int, busy bool) {
	for _, r := range requests {
		if r < 0 || r >= len(s.rfMeeting) || s.rfMeeting[r] < 0 {
			continue
		}

		if busy {
			s.rfHeld[s.in.p.Requests[r].Recruiter]++
		} else {
			s.rfHeld[s.in.p.Requests[r].Recruiter]--
		}
	}
}

// recruiterFairShare adds to score the recruiters at each share of
// MaxRecruiterFairShare.
func (s *searcher) recruiterFairShare(score []int) {
	for r, levels := range s.rfLevel {
		if len(levels) == 0 {
			continue
		}

		if i := levels[min(s.rfHeld[r], len(levels)-1)]; i >= 0 {
			score[i]++
		}
	}
}

// recruiterSharesOf adds to dst, the vector of a plan of a candidate who
// has no interview (see vector), what the plan changes of
// MaxRecruiterFairShare, when it is the first of the objectives of the
// problem: each recruiter the plan holds a meeting with leaves the share
// they are at for the next one up, as score will count it. The criteria
// the search puts before those of the objectives (see searchCriteria) do
// not make the shares second.
//
// vector leaves those criteria at nought, the shares being counted
// recruiter by recruiter, and the placements of a candidate were compared
// as if the shares were no objective. A meeting that only they reward — an
// optional one — was then never better than no meeting: no placement held
// it, the greedy and its refinement left it out, and it waited for a
// rebuild to put it back at random.
//
// Behind another objective, whatever it counts in the problem, the
// placements go on not seeing the shares: a guest held there takes the
// time of somebody the objective before counts, whom the placement of one
// candidate does not see either, and the search gave worse schedules with
// the shares seen than without.
func (s *searcher) recruiterSharesOf(dst []int, plan []placed) {
	if s.rfFrom == s.rfTo || s.in.o.Objectives[0] != MaxRecruiterFairShare {
		return
	}

	s.rfStepped = s.rfStepped[:0]

	for _, pl := range plan {
		for _, r := range s.in.options[pl.option].requests {
			if r < 0 || r >= len(s.rfMeeting) || s.rfMeeting[r] < 0 {
				continue
			}

			h := s.in.p.Requests[r].Recruiter

			levels := s.rfLevel[h]
			if len(levels) == 0 {
				continue
			}

			if i := levels[min(s.rfHeld[h], len(levels)-1)]; i >= 0 {
				dst[i]--
			}

			// Two meetings of the plan with one recruiter are two steps.
			s.rfHeld[h]++
			s.rfStepped = append(s.rfStepped, h)

			if i := levels[min(s.rfHeld[h], len(levels)-1)]; i >= 0 {
				dst[i]++
			}
		}
	}

	for _, h := range s.rfStepped {
		s.rfHeld[h]--
	}
}
