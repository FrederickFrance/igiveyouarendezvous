package planning

import (
	"cmp"
	"math/bits"
	"slices"
	"time"
)

// This file holds MinRecruiterLoad: the time each recruiter spends in
// interviews, the most loaded first.

// recruiterLoads returns the time the recruiters of p spend in interviews,
// in minutes, from the most loaded to the least: what MinRecruiterLoad
// counts, rank by rank.
func recruiterLoads(p *Problem, interviews []Interview) []int {
	out := make([]int, len(p.Recruiters))
	for h, load := range loadsOf(len(out), interviews) {
		out[h] = int(load / time.Minute)
	}

	slices.SortFunc(out, func(a, b int) int { return b - a })

	return out
}

// loadsOf returns, for each of n recruiters, the time their interviews
// cover. Interviews held at the same time count once, since nobody sits in
// two: a sitting of several candidates (see Recruiter.Capacity) is as long
// as one interview.
func loadsOf(n int, interviews []Interview) []time.Duration {
	spans := make([][]Interval, n)

	for _, iv := range interviews {
		for _, h := range iv.Recruiters {
			if h >= 0 && h < n {
				spans[h] = append(spans[h], Interval{iv.Start, iv.End})
			}
		}
	}

	out := make([]time.Duration, n)

	for h, mine := range spans {
		slices.SortFunc(mine, func(a, b Interval) int { return cmp.Compare(a.Start, b.Start) })

		var end time.Duration

		for i, span := range mine {
			if i == 0 || span.Start > end {
				end = span.Start
			}

			if span.End > end {
				out[h] += span.End - end
				end = span.End
			}
		}
	}

	return out
}

// holdsMeetings tells whether obj makes a meeting worth holding: the
// objectives that are maximised, and the fair shares, where whoever is left
// out is the worst served.
func holdsMeetings(obj Objective) bool {
	return obj.Maximised() || obj == MaxFairShare || obj == MaxRecruiterFairShare
}

// indexLoads sets the range of the criteria of MinRecruiterLoad, one per
// recruiter, and what counting them needs. The loads are read from the busy
// slots, by score: nothing is kept as the plans are marked, so nothing can
// be left behind by one of the places that take slots.
func (s *searcher) indexLoads() {
	found := false

	for i, cr := range s.crit {
		if cr.obj == MinRecruiterLoad {
			if !found {
				s.loadFrom, found = i, true
			}

			s.loadTo = i + 1
		}
	}

	if found {
		s.loadOff = make([]time.Duration, len(s.busy))
		s.loads = make([]int, len(s.busy))
	}
}

// fixLoads sets what the fixed interviews count for MinRecruiterLoad beside
// the slots they take: they count as they are, to the minute, where the
// slots would count them rounded out to the grid, and not at all outside
// it. A recruiter's load is then that of Evaluate, whatever the grid.
func (s *searcher) fixLoads(fixed []Interview) {
	if s.loadFrom == s.loadTo {
		return
	}

	for h, load := range loadsOf(len(s.busy), fixed) {
		s.loadOff[h] = load

		if s.fixedBusy != nil {
			s.loadOff[h] -= time.Duration(s.fixedBusy[h].count()) * s.in.g.step
		}
	}
}

// loadOf returns the time recruiter h spends in interviews as the plans
// stand: their busy slots, and the fixed interviews as they are.
func (s *searcher) loadOf(h int) time.Duration {
	return time.Duration(s.busy[h].count())*s.in.g.step + s.loadOff[h]
}

// recruiterLoad adds to score the loads of the recruiters, in minutes, the
// most loaded first: the criteria of MinRecruiterLoad.
func (s *searcher) recruiterLoad(score []int) {
	for h := range s.loads {
		s.loads[h] = int(s.loadOf(h) / time.Minute)
	}

	slices.Sort(s.loads)

	for rank := range s.loads {
		score[s.loadFrom+rank] += s.loads[len(s.loads)-1-rank]
	}
}

// loadAfter returns the load of recruiter h, in minutes, with an interview
// of length slots more: what steers a placement towards the recruiter who
// has the least to do (see node.loadTop). Of two recruiters one interview
// may go to, the one it leaves with the lesser load is the better choice
// for MinRecruiterLoad, whatever the loads of the others and the lengths
// of the interview with each; and when both are left with the same, the
// one with whom it is the shorter.
func (s *searcher) loadAfter(h, length int) int {
	return int((s.loadOf(h) + time.Duration(length)*s.in.g.step) / time.Minute)
}

// count returns the number of slots of the set.
func (b bitset) count() int {
	n := 0
	for _, word := range b {
		n += bits.OnesCount64(word)
	}

	return n
}
