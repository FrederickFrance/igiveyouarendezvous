package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// week is wishDay over several days, for the interviews to spread on.
func week(days, from, to int, meets ...[2]int) (*planning.Problem, planning.Options) {
	p, o := wishDay(from, to, meets...)
	o.Days, o.Objectives = days, []planning.Objective{planning.MaxMeetings, planning.MinBusiestDays}

	return p, o
}

// perDay counts the interviews of a day that keep tells.
func perDay(s *planning.Schedule, keep func(iv planning.Interview) bool) []int {
	var out []int

	for _, iv := range s.Interviews {
		day := int(iv.Start / planning.DayLength)
		for len(out) <= day {
			out = append(out, 0)
		}

		if keep(iv) {
			out[day]++
		}
	}

	return out
}

// TestTheInterviewsAreSpreadOverTheDays searches weeks where the busiest days
// can be told by hand, and whether it is known.
func TestTheInterviewsAreSpreadOverTheDays(t *testing.T) {
	t.Parallel()

	five := [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}}

	for _, tt := range []struct {
		name     string
		days     int
		meets    [][2]int
		change   func(p *planning.Problem)
		held     int
		busiest  int
		unproven bool
	}{
		{"five over three days", 3, five, func(*planning.Problem) {}, 5, 2, false},
		{"away on one of them", 3, five, func(p *planning.Problem) {
			p.Recruiters[0].Availability = wish(clock(9, 0), clock(13, 0))
			p.Recruiters[0].Availability = append(p.Recruiters[0].Availability, planning.Interval{Start: 24*time.Hour + clock(9, 0), End: 24*time.Hour + clock(13, 0)})
		}, 5, 3, false},
		{"two recruiters", 2, [][2]int{{0, 0}, {1, 0}, {2, 1}, {3, 1}}, func(*planning.Problem) {}, 4, 2, false},
		{"no more than one a day", 3, five, func(p *planning.Problem) { p.Recruiters[0].MaxPerDay = 1 }, 3, 1, true},
		{"one a day for the candidate", 2, [][2]int{{0, 0}, {0, 1}}, func(p *planning.Problem) { p.Candidates[0].MaxPerDay = 1 }, 2, 2, false},
		{"and too few days", 2, [][2]int{{0, 0}, {0, 1}, {0, 2}, {1, 0}}, func(p *planning.Problem) { p.Candidates[0].MaxPerDay = 1 }, 1, 1, true},
		{"a sitting is one", 2, five, func(p *planning.Problem) {
			p.Recruiters[0].Capacity, p.Recruiters[0].MaxPerDay, p.Candidates[0].MaxPerDay = 3, 1, 2
		}, 5, 1, false},
		{"a sitting joined after another", 1, [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}, {2, 0}, {2, 1}}, func(p *planning.Problem) {
			p.Recruiters[0].Capacity, p.Recruiters[0].MaxPerDay, p.Candidates[0].MaxPerDay = 3, 1, 2
			for r := range p.Requests { // Bob first
				p.Requests[r].Rank = 2 - r%2
			}
		}, 6, 4, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o := week(tt.days, 9, 13, tt.meets...)
			tt.change(p)

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 800, Workers: 1})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))
			require.Equal(t, tt.held, s.Scores[0].Value)
			require.Equal(t, tt.busiest, s.Scores[1].Value)
			require.Equal(t, !tt.unproven, s.Scores[1].Proven)

			for c := range p.Candidates {
				if most := p.Candidates[c].MaxPerDay; most > 0 {
					for _, n := range perDay(s, func(iv planning.Interview) bool { return iv.Candidate == c }) {
						require.LessOrEqual(t, n, most)
					}
				}
			}
		})
	}
}

// TestPerDayAgainstBruteForce compares with the best schedule of all, the most
// a day given or not.
func TestPerDayAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried, proven := 0, 0, 0

	for seed := range planning.DeepSeeds(t, 100) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 97))
		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "A", MaxPerDay: rnd.IntN(3)}, {Name: "B", MaxPerDay: rnd.IntN(3)}}}

		for c := range 3 + rnd.IntN(2) {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), MaxPerDay: rnd.IntN(2)})
			h := rnd.IntN(2)
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})

			if c < 2 && rnd.IntN(2) == 0 {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1 - h})
			}
		}

		o := planning.Options{
			Days: 2, Day: wish(clock(9, 0), clock(10, 30)), Duration: 30 * time.Minute, Step: 30 * time.Minute, MaxGap: planning.Gap{Duration: planning.NoLimit},
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinBusiestDays, planning.MinEndTimes},
		}

		best := bestSchedule(t, p, o)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 800, Workers: 1})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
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
	}

	t.Log(missed, "missed,", proven, "proven, of", tried)
	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
}

// TestTheMostInADayIsARule refuses the schedules that break it, and the numbers
// that make none.
func TestTheMostInADayIsARule(t *testing.T) {
	t.Parallel()

	two := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{1}, Start: clock(10, 0), End: clock(11, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{2}, Start: clock(11, 0), End: clock(12, 0)},
	}}

	p, o := week(2, 9, 13, [2]int{0, 0}, [2]int{0, 1}, [2]int{1, 0})
	require.NoError(t, planning.Check(p, o, two))

	p.Candidates[0].MaxPerDay = 1
	require.ErrorContains(t, planning.Check(p, o, two), "a has 1 interview a day at most")

	p.Candidates[0].MaxPerDay, p.Recruiters[0].MaxPerDay = 0, 1
	require.ErrorContains(t, planning.Check(p, o, two), "Ada has 1 interview a day at most")

	// Kept as they are, the second no longer holds, and is planned again.
	told := *two
	told.Interviews = []planning.Interview{two.Interviews[0], two.Interviews[1], two.Interviews[2]}

	for i := range told.Interviews {
		told.Interviews[i].Fixed = true
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300, Workers: 1, Start: &told})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, 3, s.Scores[0].Value)

	// A stand-in keeps to theirs.
	p.Recruiters[0].MaxPerDay, p.Recruiters[1].MaxPerDay, p.Recruiters[0].StandIns = 0, 1, []int{1}
	r, err := planning.Replace(p, o, two, planning.Absence{Recruiters: []int{0}, Times: wish(clock(11, 0), clock(12, 0))})
	require.NoError(t, err)
	require.Len(t, r.Out, 1)

	bare, err := p.Uncovered(o, two)
	require.NoError(t, err)
	require.Len(t, bare, 2)

	p.Recruiters[1].MaxPerDay = -1
	require.ErrorContains(t, p.Validate(o), "a negative number of interviews a day")

	p.Recruiters[1].MaxPerDay, p.Candidates[1].MaxPerDay = 0, -1
	require.ErrorContains(t, p.Validate(o), "a negative number of interviews a day")

	p.Recruiters[1].MaxPerDay, p.Recruiters[1].Desks, p.Candidates[1].MaxPerDay = 2, 2, 0
	require.ErrorContains(t, p.Validate(o), "several desks")
}

// TestExplainOneMoreADay tells when the most in a day is what is missing.
func TestExplainOneMoreADay(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada)}, at(0, 1, []int{ada}, []int{1}))
	p.Recruiters[ada].MaxPerDay = 1

	e, err := planning.Explain(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300}, s, 0)
	require.NoError(t, err)
	require.Equal(t, planning.MorePerDay, e.Ways[0].Kind)
	require.Equal(t, ada, e.Ways[0].Recruiter)

	p, o, s = standInDay([]planning.Request{meets(0, ada), meets(0, bob), meets(1, ada)}, at(0, 1, []int{ada}, []int{2}))
	p.Candidates[0].MaxPerDay = 1

	e, err = planning.Explain(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300}, s, 0)
	require.NoError(t, err)
	require.Len(t, e.Ways, 1)
	require.Equal(t, planning.MorePerDay, e.Ways[0].Kind)
	require.Equal(t, -1, e.Ways[0].Recruiter)
}

// Somebody else comes in the place of a whole sitting, when the recruiter holds
// one a day: taking one of its three out is not enough.
func TestTheMostInADayWithASittingInTheWay(t *testing.T) {
	t.Parallel()

	p, o := week(1, 9, 12, [2]int{0, 0}, [2]int{1, 0}, [2]int{2, 0}, [2]int{3, 0}, [2]int{4, 0})
	p.Recruiters[0].Capacity, p.Recruiters[0].MaxPerDay = 3, 1

	for c := range p.Candidates {
		p.Candidates[c].Track = []string{"sales", "sales", "sales", "research", "research"}[c]
	}

	for seed := range uint64(20) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 3, s.Scores[0].Value)
	}
}
