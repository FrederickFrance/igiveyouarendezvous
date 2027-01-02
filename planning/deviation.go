package planning

import (
	"slices"
	"time"
)

const (
	// worsenings is how many of the last worsenings the search draws the
	// deviation from: enough for a hundredth of them to be two.
	worsenings = 200
	// deviationEvery is how many moves a deviation serves before the next
	// one is drawn: sorting the worsenings at each move would cost more
	// than many moves do.
	deviationEvery = 50
	// deviationShare is the deviation of the default profile (see
	// Profile.Deviation), measured against the history all along with
	// paired seeds and a rule of decision written first. Deviating before
	// the first objective is at its bound left more people out; and before
	// the first return, small problems searched for long were scheduled a
	// little worse.
	deviationShare = 0.2
)

// startDeviation readies the run for the deviation from the record, when the
// profile asks for it (see Profile.Deviation) and the run has moves or a
// time to share. It is called after startGoingBack, which notes the time.
func (s *searcher) startDeviation(iterations int) {
	s.worsened, s.worsenedAt, s.allowed = nil, 0, nil
	s.deviates = false
	s.mayDeviate = s.prof.Deviation > 0 && (iterations > 0 || s.backTime > 0)
}

// leads tells whether the best schedule is proven the best there is on the
// first objective, on every criterion of it (each priority, for instance)
// and on those the search puts before it: the candidates required, the
// guests whose visits are in one piece. A growing start holds candidates
// out, and the bounds are those of the whole problem: not before everybody
// is in play.
func (s *searcher) leads() bool {
	if s.growing() {
		return false
	}

	first := -1

	for i, proven := range s.proven(s.best.score) {
		if cr := s.crit[i]; !cr.required && !cr.broken && !cr.called {
			if first < 0 {
				first = i
			}

			if cr.returns || cr.obj != s.crit[first].obj {
				return true
			}
		}

		if !proven {
			return false
		}
	}

	return first >= 0
}

// paceDeviation has the search accept by the deviation from the record once
// it went back to its best schedule (see goBack) and that schedule leads (see
// leads), and draws, before move it, the deviation it allows from there,
// every deviationEvery moves.
//
// As long as the first objective can still be better, everybody served for
// instance, the search keeps its history: it often has to lose on that
// objective for a while to win on it in the end, and a search that lets
// little through gives it up. Once it is proven the best there is, only the
// next ones are left to better, and the closer to the best schedule the
// better. Not from the start, though: on a small problem everybody is served
// at once, and the history gets the search out of dead ends that the
// deviation does not. The best schedule never loses the first objective: the
// change is made once.
//
// The record-to-record travel (Dueck, 1993) keeps a schedule that is not
// worse than the best one found, the record, by more than a deviation, which
// shrinks to nothing along the search (Santini et al., 2018). That deviation
// is an amount, or a share, of the one number to minimise. The objectives
// here are compared one after the other and have no common scale. But the
// order they are compared in does not change when the same amounts are added
// on both sides, so that the worsenings of the moves can be put in that
// order too: the deviation is one of those the search has just met, by its
// rank among them, as thresholds are drawn from the differences observed
// (Winker & Fang, 1997). A threshold on the second objective of two, from the
// best schedule, is in Geiger (2012); the first objective, then the next one,
// each with a search of its own, in Bent & Van Hentenryck (2004). Here one
// search goes on, and what it accepts changes.
//
// References:
//
//   - Bent, R., & Van Hentenryck, P. (2004). A two-stage hybrid local search
//     for the vehicle routing problem with time windows. Transportation
//     Science, 38(4), 515–530. https://doi.org/10.1287/trsc.1030.0049
//   - Dueck, G. (1993). New optimization heuristics: The great deluge
//     algorithm and the record-to-record travel. Journal of Computational
//     Physics, 104(1), 86–92. https://doi.org/10.1006/jcph.1993.1010
//   - Geiger, M. J. (2012). Applying the threshold accepting metaheuristic
//     to curriculum based course timetabling: A contribution to the second
//     international timetabling competition ITC 2007. Annals of Operations
//     Research, 194(1), 189–202. https://doi.org/10.1007/s10479-010-0703-4
//   - Santini, A., Ropke, S., & Hvattum, L. M. (2018). A comparison of
//     acceptance criteria for the adaptive large neighbourhood search
//     metaheuristic. Journal of Heuristics, 24(5), 783–815.
//     https://doi.org/10.1007/s10732-018-9377-x
//   - Winker, P., & Fang, K.-T. (1997). Application of threshold-accepting
//     to the evaluation of the discrepancy of a set of points. SIAM Journal
//     on Numerical Analysis, 34(5), 2028–2042.
//     https://doi.org/10.1137/S0036142995286076
func (s *searcher) paceDeviation(it, iterations int) {
	if s.mayDeviate && !s.deviates {
		s.deviates = s.wentBack > 0 && s.leads()
	}

	if !s.deviates || it%deviationEvery != 0 {
		return
	}

	left := 1 - float64(it)/float64(max(iterations, 1))
	if iterations == 0 {
		left = 1 - float64(time.Since(s.backFrom))/float64(s.backTime)
	}

	s.allowed = nil

	if rank := int(s.prof.Deviation * left * float64(len(s.worsened))); rank > 0 {
		sorted := slices.Clone(s.worsened)
		slices.SortFunc(sorted, compare)
		s.allowed = sorted[rank-1]
	}
}

// deviated tells whether a schedule of that score, worse than the current
// one, is close enough to the best one, and notes by how much it is worse
// than the current one.
func (s *searcher) deviated(score []int) bool {
	worse := make([]int, len(score))
	for i := range score {
		worse[i] = score[i] - s.current[i]
	}

	if len(s.worsened) < worsenings {
		s.worsened = append(s.worsened, worse)
	} else {
		s.worsened[s.worsenedAt%worsenings] = worse
	}

	s.worsenedAt++

	for i := range score {
		by := score[i] - s.best.score[i]
		if s.allowed != nil {
			by -= s.allowed[i]
		}

		if by != 0 {
			return by < 0
		}
	}

	return true
}
