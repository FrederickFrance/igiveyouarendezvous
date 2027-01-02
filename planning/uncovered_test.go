package planning_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestSomebodyIsKeptToStandIn searches days where the places that nobody could
// take can be told by hand, and whether it is known.
func TestSomebodyIsKeptToStandIn(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		from, to int
		meets    [][2]int
		change   func(p *planning.Problem)
		want     int
		proven   bool
	}{
		{"each at the other's free hour", 9, 11, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].StandIns = []int{1}, []int{0}
		}, 0, true},
		{"no hour left", 9, 10, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].StandIns = []int{1}, []int{0}
		}, 2, false},
		{"the stand-in is away", 9, 12, [][2]int{{0, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].Availability = []int{1}, wish(clock(9, 0), clock(9, 30))
		}, 1, true},
		{"there for a while", 9, 12, [][2]int{{0, 0}, {1, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].Availability = []int{1}, wish(clock(11, 0), clock(12, 0))
		}, 1, false},
		{"she meets them too", 9, 12, [][2]int{{0, 0}, {0, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns = []int{1}
		}, 1, true},
		{"the gap of the stand-in", 9, 11, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].MinGap = []int{1}, 30*time.Minute
		}, 1, false},
		{"the most they hold", 9, 11, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].MaxMeetings = []int{1}, 1
		}, 1, false},
		{"who receives several may stand in", 9, 11, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].Capacity = []int{1}, 3
		}, 0, true},
		{"but not in a room that may be small", 9, 11, [][2]int{{0, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].Capacity, p.Rooms = []int{1}, 3, []planning.Room{{Name: "Small", Seats: 2}}
		}, 1, true},
		{"nor alone when more are wanted", 9, 11, [][2]int{{0, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[1].Capacity, p.Recruiters[1].MinCapacity = []int{1}, 3, 2
		}, 1, true},
		{"a guest it goes on without", 9, 10, [][2]int{{0, 0}, {0, 1}}, func(p *planning.Problem) {
			p.Candidates[0].Together, p.Requests[1].Optional = true, true
			p.Recruiters[1].StandIns, p.Recruiters[2].Availability = []int{2}, []planning.Interval{}
		}, 0, true},
		{"a group is nobody's", 9, 11, [][2]int{{0, 0}, {1, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].StandIns, p.Recruiters[0].Capacity, p.Recruiters[1].Availability = []int{1}, 2, []planning.Interval{}
		}, 0, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o := wishDay(tt.from, tt.to, tt.meets...)
			o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinUncovered}
			tt.change(p)

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Workers: 1})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))
			require.Equal(t, tt.want, s.Scores[1].Value)
			require.Equal(t, tt.proven, s.Scores[1].Proven, "told proven")

			bare, err := p.Uncovered(o, s)
			require.NoError(t, err)
			require.Len(t, bare, tt.want)
		})
	}
}

// TestUncoveredAgainstBruteForce compares with the best schedule of all; and
// the places told covered with what Replace does when somebody is away then.
func TestUncoveredAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried, proven, replaced := 0, 0, 0, 0

	for seed := range planning.DeepSeeds(t, 100) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 96))
		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}}}

		for h := range p.Recruiters {
			for _, k := range rnd.Perm(3)[:rnd.IntN(3)] {
				if k != h {
					p.Recruiters[h].StandIns = append(p.Recruiters[h].StandIns, k)
				}
			}

			if rnd.IntN(3) == 0 {
				p.Recruiters[h].Availability = wish(clock(9, 0), clock(10, 30))
			}
		}

		for c := range 3 + rnd.IntN(2) {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
			for _, h := range rnd.Perm(3)[:1+rnd.IntN(2)*(1-min(c, 1))] {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
			}
		}

		o := planning.Options{
			Day: wish(clock(9, 0), clock(11, 0)), Duration: 30 * time.Minute, Step: 30 * time.Minute, MaxGap: planning.Gap{Duration: planning.NoLimit},
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinUncovered, planning.MinRecruiterSpan},
		}

		best := bestSchedule(t, p, o)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, -1, wrongProof(s.Scores, best.values), "seed %d: %v against %v", seed, s.Scores, best.values)

		if s.Scores[1].Proven {
			proven++
		}

		for i, v := range best.values {
			if s.Scores[i].Value != v {
				missed++

				break
			}
		}

		bare, err := p.Uncovered(o, s)
		require.NoError(t, err)

		open := map[planning.Uncovered]bool{}
		for _, b := range bare {
			open[b] = true
		}

		for i, iv := range s.Interviews {
			for _, h := range iv.Recruiters {
				if len(p.Recruiters[h].StandIns) == 0 {
					continue
				}

				r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{h}, Times: []planning.Interval{{Start: iv.Start, End: iv.End}}})
				require.NoError(t, err)
				require.Equal(t, open[planning.Uncovered{Interview: i, Recruiter: h}], len(r.Out) > 0, "seed %d, interview %d", seed, i)

				replaced++
			}
		}
	}

	t.Log(missed, "missed,", proven, "proven, of", tried, replaced, "replaced")
	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
}

// The objective is refused where it cannot tell who is free, and reported where
// it counts nothing.
func TestUncoveredIsRefusedWithJourneysAndDesks(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, want string
		change     func(p *planning.Problem)
	}{
		{"journeys", "does not count the journeys", func(p *planning.Problem) { p.Travel.Default = new(time.Duration) }},
		{"desks", "does not know the desks", func(p *planning.Problem) { p.Recruiters[1].Desks = 2 }},
	} {
		p, o := wishDay(9, 11, [2]int{0, 0})
		p.Recruiters[0].StandIns = []int{1}
		tt.change(p)
		require.NoError(t, p.Validate(o), tt.name)

		_, err := p.Uncovered(o, &planning.Schedule{})
		require.ErrorContains(t, err, tt.want)

		o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinUncovered}
		require.ErrorContains(t, p.Validate(o), tt.want)
	}

	p, o := wishDay(9, 11, [2]int{0, 0})
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinUncovered}
	require.Contains(t, fmt.Sprint(p.Doubts(o)), "it counts nothing")

	p.Recruiters[0].StandIns = []int{1}
	require.NotContains(t, fmt.Sprint(p.Doubts(o)), "it counts nothing")
}

// An appointment already told counts with the others: Bob is kept free for it.
func TestAKeptInterviewIsCoveredToo(t *testing.T) {
	t.Parallel()

	p, o := wishDay(9, 11, [2]int{0, 0}, [2]int{1, 1})
	p.Recruiters[0].StandIns = []int{1}
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinUncovered, planning.MinEndTimes}
	told := &planning.Schedule{Interviews: []planning.Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true}}}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1, Start: told})
	require.NoError(t, err)
	require.Zero(t, s.Scores[1].Value)
	require.True(t, s.Scores[1].Proven)
}

// Who is away cannot stand in: somebody holds their place. And those who may
// take it from Bob are Ada's stand-ins.
func TestWhoIsAwayStandsInForNobody(t *testing.T) {
	t.Parallel()

	p, o := wishDay(9, 11, [2]int{0, 0}, [2]int{1, 1})
	p.Recruiters[0].StandIns, p.Recruiters[1].StandIns = []int{1, 2}, []int{0}
	p.Recruiters[2].Availability = wish(clock(10, 0), clock(11, 0))

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0)},
	}}

	r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{0}})
	require.NoError(t, err)
	require.Empty(t, r.Out)

	// Bob is in Ada's place at nine, when Cid, her other stand-in, is not there;
	// and with b at ten, when Ada, his, is away.
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinUncovered}
	bare, err := r.Problem.Uncovered(o, r.Schedule)
	require.NoError(t, err)
	require.Len(t, bare, 2)

	// The search puts a at ten, where Cid could take over from Bob.
	best, err := planning.Search(t.Context(), r.Problem, o, planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1, Start: r.Schedule})
	require.NoError(t, err)
	require.Equal(t, 1, best.Scores[1].Value)
	require.Equal(t, clock(10, 0), best.Interviews[slices.IndexFunc(best.Interviews, func(iv planning.Interview) bool { return iv.Candidate == 0 })].Start)
}
