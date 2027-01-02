package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestTheCoversFollowTheMoves walks the moves of the search: after each, the
// places nobody could take that it counts are those Evaluate reads in the
// schedule; and what the placement of an interview adds, by its guide, is what
// it adds once there, when its recruiter stands in for nobody.
func TestTheCoversFollowTheMoves(t *testing.T) {
	t.Parallel()

	bare, guided := 0, 0

	for seed := range deepSeeds(t, 30) {
		rnd := rand.New(rand.NewPCG(seed, 96))
		p, o := randomForum(rnd)
		o.Objectives = []Objective{MaxMeetings, MinUncovered}
		o.Duration, o.Step = 30*time.Minute, 15*time.Minute
		o.Days = 1 + int(seed%2)
		o.Day = []Interval{{Start: 9 * time.Hour, End: 14 * time.Hour}}
		o.Breaks = []Interval{{Start: 12 * time.Hour, End: 13 * time.Hour}}

		for h := range p.Recruiters {
			for _, k := range rnd.Perm(len(p.Recruiters))[:min(len(p.Recruiters), rnd.IntN(3))] {
				if k != h {
					p.Recruiters[h].StandIns = append(p.Recruiters[h].StandIns, k)
				}
			}

			switch rnd.IntN(5) {
			case 4:
				p.Recruiters[h].MaxPerDay = 2
			case 0:
				p.Recruiters[h].Availability = []Interval{{9 * time.Hour, 11 * time.Hour}, {13 * time.Hour, 14 * time.Hour}}
			case 1:
				p.Recruiters[h].MinGap = 15 * time.Minute
			case 2:
				p.Recruiters[h].MaxMeetings = 3
			}
		}

		for r := range p.Requests { // somebody is in the place of another already, or two are
			if by := p.Requests[r].Recruiter; seed%3 == 0 && by > 0 && rnd.IntN(2) == 0 {
				p.Requests[r].StandsFor = []Substitute{{Away: 0, By: by}}
			}
		}

		s := gatherer(t, p, o, seed)
		s.greedy()

		for move := range 150 {
			s.log = s.log[:0]
			s.move()

			scores, err := Evaluate(p, o, standing(s))
			require.NoError(t, err)
			require.Equal(t, scores[1].Value, s.score()[1], "seed %d, move %d", seed, move)
			bare += scores[1].Value
		}

		for c := range p.Candidates {
			plan := slices.Clone(s.plans[c])
			s.log = s.log[:0]
			s.set(c, nil)

			for _, o := range s.optionsOf[c] {
				if slices.ContainsFunc(s.in.options[o].recruiters, func(k int) bool { return len(s.cover.needs[k]) > 0 }) || len(s.cover.away[o]) > 0 {
					continue
				}

				for _, start := range s.in.options[o].starts {
					if !s.free(o, start) {
						continue
					}

					n := s.extend(node{}, o, start)
					before := s.score()[1]
					s.set(c, []placed{{option: o, start: start}})
					require.Equal(t, s.score()[1]-before, n.bare, "seed %d, candidate %d, slot %d", seed, c, start)
					s.set(c, nil)

					guided++
				}
			}

			s.set(c, plan)
		}
	}

	require.Positive(t, bare)
	require.Positive(t, guided)
}
