package planning

import (
	"math"
	"slices"
)

// MaxScore is the highest score a candidate may give (see Request.Score).
const MaxScore = 99

// maxRegretLevels is the most criteria MinRegret may stand for: one per
// regret, from the highest a candidate may have down to 1.
const maxRegretLevels = 256

// preferences sums up the scores of a problem (see Request.Score), for
// MinPreferences and MinRegret.
type preferences struct {
	// worst[candidate]: the sum of the worst score of each of their choices
	// with scores, what they count with none of them held.
	worst []int
	// best[candidate]: the least sum of scores a schedule can give them,
	// each alternative held once at most among the choices that share
	// recruiters (see Problem.sharedChoices).
	best []int
	// choiceWorst[choice]: the worst score of each choice with scores.
	choiceWorst map[choiceKey]int
	// most is the highest regret a candidate may have: the most levels of
	// MinRegret.
	most int
}

// scoredChoice is a choice with scores, and its alternatives.
type scoredChoice struct {
	key          choiceKey
	recruiters   []int  // of the alternatives
	scores       []int  // their scores, in the same order
	juries       []bool // whether each brings others along (Request.With): met apart from the shared ones
	worst, least int
}

// preferences returns the scores of the problem, summed up.
func (p *Problem) preferences() preferences {
	out := preferences{
		worst:       make([]int, len(p.Candidates)),
		best:        make([]int, len(p.Candidates)),
		choiceWorst: map[choiceKey]int{},
	}

	choices := p.scoredChoices()

	for c, cs := range choices {
		for _, ch := range cs {
			out.worst[c] += ch.worst
			out.choiceWorst[ch.key] = ch.worst
		}

		out.best[c] = leastScores(cs)
		out.most = max(out.most, out.worst[c]-out.best[c])
	}

	return out
}

// scoredChoices returns the choices with scores of each candidate, in the
// order of their first alternative.
func (p *Problem) scoredChoices() [][]scoredChoice {
	out := make([][]scoredChoice, len(p.Candidates))
	at := map[choiceKey]int{} // [choice]: where it is in out[candidate]

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Score <= 0 || r.Choice <= 0 || r.Candidate < 0 || r.Candidate >= len(p.Candidates) {
			continue
		}

		k := choiceKey{r.Candidate, r.Meeting, r.Choice}

		j, ok := at[k]
		if !ok {
			j = len(out[r.Candidate])
			at[k] = j
			out[r.Candidate] = append(out[r.Candidate], scoredChoice{key: k, least: math.MaxInt})
		}

		ch := &out[r.Candidate][j]
		ch.recruiters = append(ch.recruiters, p.company(r.Recruiter)) // the desks of a recruiter are one (see desks)
		ch.scores = append(ch.scores, r.Score)
		ch.juries = append(ch.juries, len(r.With) > 0)
		ch.worst = max(ch.worst, r.Score)
		ch.least = min(ch.least, r.Score)
	}

	return out
}

// leastScores returns the least sum of scores of the choices of one
// candidate: each choice held by one of its alternatives or by none, for its
// worst score, and a recruiter held once at most among the choices outside
// meetings, which share them (see Problem.sharedChoices). The choices of a
// meeting take their least score each: a meeting is met as given.
//
// The choices outside meetings and the recruiters make an assignment
// problem, a column of its own for each choice standing for none of its
// alternatives held; the Hungarian method (Kuhn, 1955) solves it.
func leastScores(choices []scoredChoice) int {
	total := 0

	var outside []scoredChoice

	for _, ch := range choices {
		if ch.key.meeting != 0 {
			total += ch.least
		} else {
			outside = append(outside, ch)
		}
	}

	if len(outside) == 0 {
		return total
	}

	// A column for each recruiter the choices share, and one of its own for
	// each jury, which the rule of the shared recruiters leaves alone (see
	// Problem.sharedChoices).
	var recruiters []int

	juries := 0

	for _, ch := range outside {
		for k, h := range ch.recruiters {
			if ch.juries[k] {
				juries++
			} else if !slices.Contains(recruiters, h) {
				recruiters = append(recruiters, h)
			}
		}
	}

	n, m := len(outside), len(recruiters)+juries+len(outside)
	cost := make([][]int, n)
	jury := len(recruiters) // the next column of a jury

	for i, ch := range outside {
		cost[i] = make([]int, m)
		for j := range cost[i] {
			cost[i][j] = unassignable
		}

		for k, h := range ch.recruiters {
			if ch.juries[k] {
				cost[i][jury] = ch.scores[k]
				jury++
			} else {
				cost[i][slices.Index(recruiters, h)] = ch.scores[k]
			}
		}

		cost[i][len(recruiters)+juries+i] = ch.worst // none of its alternatives
	}

	return total + assignment(cost)
}

// unassignable is the cost of a row and a column that may not go together.
const unassignable = math.MaxInt32

// assignment returns the least cost of an assignment of every row of cost
// to a column of its own, no column twice, with at least as many columns
// as rows: the Hungarian method with potentials, in O(n²m).
//
// References:
//
//   - Kuhn, H. W. (1955). The Hungarian method for the assignment problem.
//     Naval Research Logistics Quarterly, 2(1–2), 83–97.
//     https://doi.org/10.1002/nav.3800020109
func assignment(cost [][]int) int {
	total, _ := assignmentOf(cost)

	return total
}

// assignmentOf is assignment, with the column of each row.
func assignmentOf(cost [][]int) (total int, columns []int) {
	n := len(cost)
	if n == 0 {
		return 0, nil
	}

	m := len(cost[0])
	u, v := make([]int, n+1), make([]int, m+1)
	row := make([]int, m+1) // [column, from 1]: its row, from 1; 0 for none
	way := make([]int, m+1)
	least, used := make([]int, m+1), make([]bool, m+1) // for each row in turn

	for i := 1; i <= n; i++ {
		row[0] = i
		j0 := 0

		for j := range least {
			least[j] = math.MaxInt
		}

		clear(used)

		for {
			used[j0] = true
			i0, delta, j1 := row[j0], math.MaxInt, 0

			for j := 1; j <= m; j++ {
				if used[j] {
					continue
				}

				if cur := cost[i0-1][j-1] - u[i0] - v[j]; cur < least[j] {
					least[j], way[j] = cur, j0
				}

				if least[j] < delta {
					delta, j1 = least[j], j
				}
			}

			for j := 0; j <= m; j++ {
				if used[j] {
					u[row[j]] += delta
					v[j] -= delta
				} else {
					least[j] -= delta
				}
			}

			j0 = j1
			if row[j0] == 0 {
				break
			}
		}

		for j0 != 0 {
			j1 := way[j0]
			row[j0] = row[j1]
			j0 = j1
		}
	}

	columns = make([]int, n)

	for j := 1; j <= m; j++ {
		if row[j] > 0 {
			total += cost[row[j]-1][j-1]
			columns[row[j]-1] = j - 1
		}
	}

	return total, columns
}

// preferencesHeld returns, for each candidate, the sum of the scores they
// get with the requests held: the score of the alternative held of each
// choice with scores, or its worst score.
func (p *Problem) preferencesHeld(held []bool, pr preferences) []int {
	out := slices.Clone(pr.worst)

	for r, h := range held {
		req := &p.Requests[r]
		if !h || req.Score == 0 {
			continue
		}

		out[req.Candidate] += req.Score - pr.choiceWorst[choiceKey{req.Candidate, req.Meeting, req.Choice}]
	}

	return out
}

// indexPreferences fills prefs and prefGain when an objective looks at the
// scores.
func (s *searcher) indexPreferences() {
	if !slices.ContainsFunc(s.crit, func(cr criterion) bool { return cr.obj == MinPreferences || cr.obj == MinRegret }) {
		return
	}

	p := s.in.p
	s.prefs = p.preferences()
	s.prefGain = make([]int, len(s.in.options))

	// Every candidate starts from nothing held, as their contribution tells
	// once they are placed (see nothingHeld): one never placed counts the
	// worst of each choice, not nought.
	for c := range s.contrib {
		for i, cr := range s.crit {
			var v int

			switch cr.obj {
			case MinPreferences:
				v = s.prefs.worst[c]
			case MinRegret:
				v = s.regretValue(cr, c, 0)
			default:
				continue
			}

			s.contrib[c][i] += v
			s.total[i] += v
		}
	}

	for o := range s.in.options {
		for _, r := range s.in.options[o].requests {
			if req := &p.Requests[r]; req.Score > 0 {
				s.prefGain[o] += req.Score - s.prefs.choiceWorst[choiceKey{req.Candidate, req.Meeting, req.Choice}]
			}
		}
	}
}

// gainOf is prefGain[o], or nought without the scores.
func (s *searcher) gainOf(o int) int {
	if s.prefGain == nil {
		return 0
	}

	return s.prefGain[o]
}

// regretValue is what candidate c counts on criterion cr of MinRegret, with
// gain taken off their worst scores: 1 when their regret is the level of
// cr.
func (s *searcher) regretValue(cr criterion, c, gain int) int {
	if s.prefs.worst[c]+gain-s.prefs.best[c] == cr.level {
		return 1
	}

	return 0
}

// Regrets returns the regret of each candidate in schedule s, as MinRegret
// counts it: the sum of the scores they get, a choice not held counting its
// worst score, less the least sum any schedule could give them; nought for
// a candidate without scores.
func (p *Problem) Regrets(s *Schedule) []int {
	held := make([]bool, len(p.Requests))

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			if r >= 0 && r < len(held) {
				held[r] = true
			}
		}
	}

	pr := p.preferences()
	out := p.preferencesHeld(held, pr)

	for c := range out {
		out[c] -= pr.best[c]
	}

	return out
}

// ScoresOf returns the scores of the requests interview iv holds, in their
// order: what the candidate thinks of the alternatives held (see
// Request.Score), none for the requests without one.
func (p *Problem) ScoresOf(iv Interview) []int {
	var out []int

	for _, r := range iv.Requests {
		if r >= 0 && r < len(p.Requests) && p.Requests[r].Score > 0 {
			out = append(out, p.Requests[r].Score)
		}
	}

	return out
}

// preferencesBound is the obvious bound of MinPreferences: each candidate
// their best, whatever the others get, or their worst when no plan holds
// all they need, which the search never places; nothing for the candidates
// kept as they are, whose contribution the search does not count (see
// apply).
func (s *searcher) preferencesBound() int {
	bound := 0

	for c, best := range s.prefs.best {
		switch {
		case s.pinned[c]:
		case s.possible[c]&s.needMask[c] != s.needMask[c]: // never placed: no plan holds all they need
			bound += s.prefs.worst[c]
		default:
			bound += best
		}
	}

	return bound
}
