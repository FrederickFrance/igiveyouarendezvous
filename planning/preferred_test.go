package planning_test

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// wish is one span of hours somebody prefers.
func wish(from, to time.Duration) []planning.Interval {
	return []planning.Interval{{Start: from, End: to}}
}

// wishDay is a day of an hour each, with Ada, Bob, Cid and Dan, and the meetings given
// as candidate and recruiter.
func wishDay(from, to int, meets ...[2]int) (*planning.Problem, planning.Options) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bob"}, {Name: "Cid"}, {Name: "Dan"}}}

	for _, m := range meets {
		for len(p.Candidates) <= m[0] {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + len(p.Candidates)))})
		}

		p.Requests = append(p.Requests, planning.Request{Candidate: m[0], Recruiter: m[1]})
	}

	return p, planning.Options{
		Day: wish(clock(from, 0), clock(to, 0)), Duration: time.Hour, MaxGap: planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinUnpreferredHours},
	}
}

// TestPreferredHoursAreGranted searches days where the wishes can be told by
// hand: what is granted, what cannot be, and that it is known.
func TestPreferredHoursAreGranted(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name     string
		from, to int
		meets    [][2]int
		change   func(p *planning.Problem)
		want     int
	}{
		{"each at their own", 9, 12, [][2]int{{0, 0}, {1, 0}, {2, 0}}, func(p *planning.Problem) {
			p.Candidates[0].Prefers, p.Candidates[2].Prefers = wish(clock(11, 0), clock(12, 0)), wish(clock(9, 0), clock(10, 0))
		}, 0},
		{"an hour for two", 9, 12, [][2]int{{0, 0}, {1, 1}}, func(p *planning.Problem) {
			p.Candidates[0].Prefers, p.Recruiters[0].Prefers = wish(clock(11, 0), clock(12, 0)), wish(clock(9, 0), clock(10, 0))
		}, 1},
		{"more than the morning holds", 9, 15, [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].Prefers = wish(clock(9, 0), clock(11, 0))
		}, 3},
		{"half in is out", 9, 11, [][2]int{{0, 0}, {1, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].Prefers = wish(clock(9, 30), clock(11, 0))
		}, 1},
		{"two stretches that touch", 9, 10, [][2]int{{0, 0}}, func(p *planning.Problem) {
			p.Candidates[0].Prefers = []planning.Interval{{Start: clock(9, 30), End: clock(10, 0)}, {Start: clock(9, 0), End: clock(9, 30)}}
		}, 0},
		{"a candidate's afternoon, for two meetings", 9, 15, [][2]int{{0, 0}, {0, 1}}, func(p *planning.Problem) {
			p.Candidates[0].Prefers = wish(clock(14, 0), clock(15, 0))
		}, 1},
		{"the same hour for two", 9, 12, [][2]int{{0, 0}, {1, 0}}, func(p *planning.Problem) {
			p.Candidates[0].Prefers, p.Candidates[1].Prefers = wish(clock(10, 0), clock(11, 0)), wish(clock(10, 0), clock(11, 0))
		}, 1},
		{"a jury, and one of two", 9, 12, [][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}}, func(p *planning.Problem) {
			p.Panels = [][]int{{0, 1}}
			p.Requests[2].Choice, p.Requests[3].Choice = 1, 1
			p.Recruiters[2].Prefers, p.Recruiters[3].Prefers = wish(clock(14, 0), clock(15, 0)), wish(clock(14, 0), clock(15, 0))
		}, 1},
		{"a long one is one", 9, 15, [][2]int{{0, 0}, {1, 0}, {2, 0}, {3, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].Prefers, p.Candidates[3].Duration = wish(clock(9, 0), clock(11, 0)), 2*time.Hour
		}, 2},
		{"one of two, the easier", 9, 12, [][2]int{{0, 0}, {1, 0}}, func(p *planning.Problem) {
			p.Recruiters[0].MaxMeetings, p.Candidates[0].Prefers = 1, wish(clock(14, 0), clock(15, 0))
		}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o := wishDay(tt.from, tt.to, tt.meets...)
			tt.change(p)

			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Workers: 1})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))
			require.Equal(t, tt.want, s.Scores[1].Value)
			require.True(t, s.Scores[1].Proven, "told proven")

			n := 0

			for _, iv := range s.Interviews {
				them, recruiters := p.Unpreferred(iv)
				if them {
					n++
				}

				n += len(recruiters)
			}

			require.Equal(t, tt.want, n, "the people Unpreferred names")
		})
	}
}

// TestPreferredHoursAgainstBruteForce compares with the best schedule of all,
// and what is told proven with it.
func TestPreferredHoursAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried, proven := 0, 0, 0

	for seed := range planning.DeepSeeds(t, 100) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 95))
		draw := func() []planning.Interval {
			if rnd.IntN(3) == 0 {
				return nil
			}

			from := rnd.IntN(5)

			return wish(clock(9, 30*from), clock(9, 30*(from+1+rnd.IntN(3))))
		}

		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "A", Prefers: draw()}, {Name: "B", Prefers: draw()}}}

		for c := range 3 + rnd.IntN(2) {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Prefers: draw()})
			h := rnd.IntN(2)
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})

			if c == 0 && rnd.IntN(2) == 0 {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 1 - h})
			}
		}

		o := planning.Options{
			Day: wish(clock(9, 0), clock(12, 0)), Duration: 30 * time.Minute, Step: 30 * time.Minute, MaxGap: planning.Gap{Duration: planning.NoLimit},
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinUnpreferredHours, planning.MinRecruiterSpan},
		}
		if rnd.IntN(3) == 0 {
			p.JointGroups = [][]int{{0, 1}}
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
	}

	t.Log(missed, "missed,", proven, "proven, of", tried)
	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
	require.Greater(t, proven, tried/2, "and known to be")
}

// TestTheWishesAreTheLastByDefault adds the objective to the default ones when
// somebody prefers some hours, and only then.
func TestTheWishesAreTheLastByDefault(t *testing.T) {
	t.Parallel()

	p, o := wishDay(9, 12, [2]int{0, 0})
	o.Objectives = nil

	last := func() planning.Objective {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 10, Workers: 1})
		require.NoError(t, err)

		return s.Scores[len(s.Scores)-1].Objective
	}

	require.NotEqual(t, planning.MinUnpreferredHours, last())

	p.Recruiters[1].Prefers = wish(clock(9, 0), clock(10, 0))
	require.Equal(t, planning.MinUnpreferredHours, last())
}

// TestTheWishesThatCountForNothing are reported.
func TestTheWishesThatCountForNothing(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, want string
		change     func(p *planning.Problem, o *planning.Options)
	}{
		{"nobody prefers any", "nobody prefers any hours", func(*planning.Problem, *planning.Options) {}},
		{"the objective is not there", "they count for nothing", func(p *planning.Problem, o *planning.Options) {
			p.Recruiters[0].Prefers, o.Objectives = wish(clock(9, 0), clock(10, 0)), []planning.Objective{planning.MaxMeetings}
		}},
		{"never there then", "never there for 1h in a row at the hours they prefer", func(p *planning.Problem, _ *planning.Options) {
			p.Recruiters[0].Prefers, p.Recruiters[0].Availability = wish(clock(9, 0), clock(10, 0)), wish(clock(9, 30), clock(12, 0))
		}},
		{"too short", "never there for 1h in a row", func(p *planning.Problem, _ *planning.Options) {
			p.Candidates[0].Prefers = wish(clock(9, 0), clock(9, 45))
		}},
		{"nothing to say", "", func(p *planning.Problem, _ *planning.Options) {
			p.Candidates[0].Prefers, p.Recruiters[1].Prefers = wish(clock(9, 0), clock(10, 0)), wish(clock(9, 0), clock(9, 5)) // Bob meets nobody
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o := wishDay(9, 12, [2]int{0, 0})
			tt.change(p, &o)

			of := slices.DeleteFunc(p.Doubts(o), func(d planning.Doubt) bool { return !strings.Contains(d.Text, "prefer") })
			if tt.want == "" {
				require.Empty(t, of)

				return
			}

			require.Len(t, of, 1)
			require.Contains(t, of[0].Text, tt.want)
		})
	}

	p, o := wishDay(9, 12, [2]int{0, 0})
	p.Candidates[0].Prefers = wish(clock(10, 0), clock(9, 0))
	require.ErrorContains(t, p.Validate(o), "candidate a: prefers: ")

	p.Candidates[0].Prefers, p.Recruiters[0].Prefers = nil, wish(clock(10, 0), clock(9, 0))
	require.ErrorContains(t, p.Validate(o), "recruiter Ada: prefers: ")
}
