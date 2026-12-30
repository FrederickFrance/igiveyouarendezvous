package planning

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// teamed returns a searcher where a team of Ana, Ben and Cleo receives the
// candidates, Ana always and the others when they can: Ana and Cleo seat
// three at once, Ben two. One candidate in three also meets Solo, alone.
// sizes[k] candidates are of track k.
func teamed(t *testing.T, seed uint64, objectives []Objective, sizes ...int) (*searcher, *Problem, Options) {
	t.Helper()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ana", Capacity: 3}, {Name: "Ben", Capacity: 2}, {Name: "Cleo", Capacity: 3}, {Name: "Solo"}},
		Teams:      [][]int{{0, 1, 2}},
	}

	for k, size := range sizes {
		for range size {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("c", c+1), Track: fmt.Sprint("track ", k)})

			for h := range 3 {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Meeting: 1, Team: 1, Optional: h > 0})
			}

			if c%3 == 1 {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 3})
			}
		}
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   30 * time.Minute,
		MaxGap:     Gap{Duration: NoLimit},
		Rooms:      2,
		Objectives: objectives,
	}
	require.NoError(t, p.Validate(o))

	return gatherer(t, p, o, seed), p, o
}

// TestTheTeamSittingsAreKeptThroughTheMoves runs the moves on a crowded
// morning of team sittings: after each, every sitting of a member holds
// the candidates whose plans say so, with the members they say, and the
// time of the members is that of their sittings; the schedule passes
// Check. Some moves recompose a sitting, and some sittings hold several
// candidates with several members.
func TestTheTeamSittingsAreKeptThroughTheMoves(t *testing.T) {
	t.Parallel()

	shared, grown := 0, 0
	recomposed := 0

	for seed := range uint64(5) {
		s, p, o := teamed(t, seed, []Objective{MaxMeetings, MinRecruiterSpan, MaxTeamMembers}, 5, 4)
		s.greedy()

		for i := range 600 {
			s.log = s.log[:0]
			s.move()

			if i%3 == 0 {
				s.undo()
			}

			require.NoError(t, checkRules(p, o, standing(s)), "seed %d, move %d", seed, i)

			for h := range 3 {
				want := make([]sitting, len(s.sit[h]))
				busy := newBitset(len(want))

				for c, plan := range s.plans {
					for _, pl := range plan {
						opt := &s.in.options[pl.option]
						if opt.comp == 0 || !slices.Contains(opt.recruiters, h) {
							continue
						}

						was := want[pl.start]
						want[pl.start] = sitting{
							n: was.n + 1, length: opt.length, track: s.track[c], place: int32(opt.place), comp: opt.comp,
							seats: was.seats + s.takes[c], who: append(was.who, int32(c)),
						}
						busy.set(pl.start, pl.start+opt.length, true)
					}
				}

				for u, st := range s.sit[h] {
					require.Equal(t, want[u].n, st.n, "seed %d, move %d, %s, slot %d", seed, i, p.Recruiters[h].Name, u)

					if st.n > 0 {
						require.Equal(t, inOrderOfWho(want[u]), inOrderOfWho(st), "seed %d, move %d, %s, slot %d", seed, i, p.Recruiters[h].Name, u)
					}

					if st.n > 1 {
						shared++

						if s.in.compCap[st.comp] > 1 && h == 1 {
							grown++ // Ben, who comes when he can, sits with others
						}
					}
				}

				require.Equal(t, busy, s.busy[h], "seed %d, move %d: the time of %s", seed, i, p.Recruiters[h].Name)
			}
		}

		recomposed += s.made[recomposeMove]
	}

	require.Positive(t, shared, "sittings of several candidates")
	require.Positive(t, grown, "sittings of several candidates with a member who may stay away")
	require.Positive(t, recomposed, "sittings recomposed")
}

// TestARecomposedSittingKeepsItsCandidatesTogether places three candidates
// with Ana alone, at the same time, then recomposes until a member comes:
// all three have them, still in one sitting, or Ben is the one drawn and
// has no room for three, and nothing changes.
func TestARecomposedSittingKeepsItsCandidatesTogether(t *testing.T) {
	t.Parallel()

	s, p, o := teamed(t, 1, []Objective{MaxMeetings}, 3)

	with := func(c int, recruiters ...int) int {
		for _, o := range s.optionsOf[c] {
			if slices.Equal(s.in.options[o].recruiters, recruiters) {
				return o
			}
		}

		return -1
	}

	for c := range 3 {
		plan := []placed{{option: with(c, 0), start: 0}}
		if o := with(c, 3); o >= 0 { // Solo, after
			plan = append(plan, placed{option: o, start: 2})
		}

		s.set(c, plan)
	}

	require.Equal(t, 3, s.sit[0][0].n)

	changed := false

	for range 50 {
		s.log = s.log[:0]
		if !s.recompose() {
			continue
		}

		changed = true

		require.NoError(t, checkRules(p, o, standing(s)))

		comp := s.in.options[s.plans[0][0].option].comp
		for c := range 3 {
			require.Equal(t, comp, s.in.options[s.plans[c][0].option].comp, "one composition for the sitting")
			require.Equal(t, 0, s.plans[c][0].start)
		}

		require.Equal(t, 3, s.sit[0][0].n, "the three still sit together")
		require.Equal(t, []int{0, 2}, s.in.options[s.plans[0][0].option].recruiters, "Cleo, who has room for three")

		break
	}

	require.True(t, changed, "Cleo comes in one draw or another")
}

// TestTheCandidatesOfATeamSittingAreNotInEachOthersWay places two
// candidates with the team at the same time: with the same members they are
// one sitting, and neither is in the way of the other; with other members,
// they are, whoever is in both.
func TestTheCandidatesOfATeamSittingAreNotInEachOthersWay(t *testing.T) {
	t.Parallel()

	s, _, _ := teamed(t, 1, []Objective{MaxMeetings}, 3)

	with := func(c int, recruiters ...int) []placed {
		for _, o := range s.optionsOf[c] {
			if slices.Equal(s.in.options[o].recruiters, recruiters) {
				return []placed{{option: o, start: 2}}
			}
		}

		require.Failf(t, "no option", "candidate %d with %v", c, recruiters)

		return nil
	}

	require.False(t, s.conflict(with(0, 0, 2), with(2, 0, 2)), "Ana and Cleo: one sitting")
	require.False(t, s.conflict(with(0, 0, 1), with(2, 0, 1)), "Ana and Ben, who has room for two")
	require.True(t, s.conflict(with(0, 0), with(2, 0, 2)), "Ana alone, and Ana with Cleo")
	require.True(t, s.conflict(with(0, 0, 1), with(2, 0, 1, 2)), "Ana and Ben, and the three of them")
}

// TestATeamWithAMemberForOneSeatsOne places two candidates with a team of
// Ana, who has room for three, and Dora, who has room for one: together
// they seat one, so two candidates at the same time are in each other's
// way; Ana alone seats three.
func TestATeamWithAMemberForOneSeatsOne(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ana", Capacity: 3}, {Name: "Dora"}},
		Teams:      [][]int{{0, 1}},
	}

	for c := range 2 {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("c", c+1)})
		p.Requests = append(p.Requests,
			Request{Candidate: c, Recruiter: 0, Meeting: 1, Team: 1},
			Request{Candidate: c, Recruiter: 1, Meeting: 1, Team: 1, Optional: true})
	}

	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute}
	s := gatherer(t, p, o, 1)

	with := func(c int, recruiters ...int) []placed {
		for _, o := range s.optionsOf[c] {
			if slices.Equal(s.in.options[o].recruiters, recruiters) {
				return []placed{{option: o, start: 2}}
			}
		}

		require.Failf(t, "no option", "candidate %d with %v", c, recruiters)

		return nil
	}

	require.True(t, s.conflict(with(0, 0, 1), with(1, 0, 1)), "Ana and Dora seat one")
	require.False(t, s.conflict(with(0, 0), with(1, 0)), "Ana alone seats three")
}

// TestARecomposedSittingKeepsTheTimesOfItsMembers places three candidates
// with Ana alone at nine, when Cleo is not there yet, and recomposes again
// and again: Cleo never joins that sitting, and the schedule holds.
func TestARecomposedSittingKeepsTheTimesOfItsMembers(t *testing.T) {
	t.Parallel()

	_, p, o := teamed(t, 1, []Objective{MaxMeetings}, 3)
	p.Recruiters[2].Availability = []Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}
	s := gatherer(t, p, o, 1)

	for c := range 3 {
		for _, opt := range s.optionsOf[c] {
			if slices.Equal(s.in.options[opt].recruiters, []int{0}) {
				plan := []placed{{option: opt, start: 0}}

				for _, solo := range s.optionsOf[c] {
					if slices.Equal(s.in.options[solo].recruiters, []int{3}) {
						plan = append(plan, placed{option: solo, start: 2})
					}
				}

				s.set(c, plan)
			}
		}
	}

	for range 200 {
		s.log = s.log[:0]
		s.recompose()

		require.NoError(t, checkRules(p, o, standing(s)))

		for c := range 3 {
			require.NotContains(t, s.in.options[s.plans[c][0].option].recruiters, 2, "Cleo comes at ten")
		}
	}
}
