package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// crumbs evaluates the time Ada loses with interviews of half an hour at
// the starts given, hours after midnight, and lunch from noon to one.
func crumbs(t *testing.T, useful time.Duration, starts ...float64) int {
	t.Helper()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	s := &planning.Schedule{}

	for c, h := range starts {
		start := time.Duration(h * float64(time.Hour))
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		s.Interviews = append(s.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: start, End: start + 30*time.Minute,
		})
	}

	scores, err := planning.Evaluate(p, planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(18, 0)}}, Breaks: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}},
		Duration: 30 * time.Minute, UsefulBreak: useful, Objectives: []planning.Objective{planning.MinRecruiterCrumbs},
	}, s)
	require.NoError(t, err)

	return scores[0].Value
}

// What counts is the time lost in the waits shorter than an hour; a longer
// one counts nothing, and lunch cuts a wait in two.
func TestTheTimeLostInShortWaits(t *testing.T) {
	t.Parallel()

	require.Zero(t, crumbs(t, 0, 9, 9.5, 10), "no wait")
	require.Equal(t, 30, crumbs(t, 0, 9, 10), "half an hour")
	require.Zero(t, crumbs(t, 0, 9, 10.5), "an hour is of use")
	require.Equal(t, 60, crumbs(t, 0, 9, 10, 11), "twice half an hour")
	require.Equal(t, 30, crumbs(t, 0, 9, 10, 14), "and an hour and a half before noon, an hour after one")
	require.Equal(t, 60, crumbs(t, 0, 11, 13.5), "half an hour on each side of lunch")
	require.Zero(t, crumbs(t, 0, 11.5, 13), "lunch alone")
	require.Equal(t, 60, crumbs(t, 90*time.Minute, 9, 10.5), "an hour, when it takes an hour and a half")
	require.Zero(t, crumbs(t, 30*time.Minute, 9, 10), "half an hour, when it is enough")
	require.Zero(t, crumbs(t, 0, 15), "one interview")
}

// Ada has two interviews to come at nine and at one, and two people free
// all morning: with the shortest day alike, the search leaves her one long
// wait and not two short ones.
func TestOneLongWaitRatherThanCrumbs(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	for c, when := range [][]planning.Interval{
		{{Start: clock(9, 0), End: clock(9, 30)}}, {{Start: clock(12, 0), End: clock(12, 30)}}, {{Start: clock(9, 0), End: clock(12, 0)}}, {{Start: clock(9, 0), End: clock(12, 0)}},
	} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Availability: when})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 30)}}, Duration: 30 * time.Minute, Step: 15 * time.Minute,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterCrumbs},
	}

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 4)
	require.Zero(t, s.Scores[1].Value)
	require.True(t, s.Scores[1].Proven, "nothing is lost")

	long := time.Duration(0)
	for i, iv := range s.Interviews[1:] {
		long = max(long, iv.Start-s.Interviews[i].End)
	}

	require.GreaterOrEqual(t, long, time.Hour)
}

// A wait that is too short to be negative is refused, and so is the word
// for it written wrong.
func TestTheUsefulBreakIsChecked(t *testing.T) {
	t.Parallel()

	p, o := hall(t, 1, 0)
	o.UsefulBreak = -time.Minute

	_, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Iterations: 1})
	require.ErrorContains(t, err, "negative useful break")

	obj, err := planning.ParseObjective("recruiter-crumbs")
	require.NoError(t, err)
	require.Equal(t, planning.MinRecruiterCrumbs, obj)
}

// Against the exhaustive search, with a lunch and people who are free at
// different times: the best is nearly always found, and nothing is proven
// wrongly.
func TestTheCrumbsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	missed, tried := 0, 0

	for seed := range planning.DeepSeeds(t, 100) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 90))
		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "A"}, {Name: "B"}}}

		for c := range 3 + rnd.IntN(2) {
			from := rnd.IntN(4)
			p.Candidates = append(p.Candidates, planning.Candidate{
				Name:         string(rune('a' + c)),
				Availability: []planning.Interval{{Start: clock(9, 30*from), End: clock(9, 30*(from+2+rnd.IntN(4)))}},
			})
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: rnd.IntN(2)})
		}

		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 30)}}, Duration: 30 * time.Minute, Step: 30 * time.Minute,
			Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterCrumbs, planning.MinRecruiterIdle},
		}
		if rnd.IntN(2) == 0 {
			o.Breaks = []planning.Interval{{Start: clock(11, 0), End: clock(11, 30)}}
		}

		best := bestSchedule(t, p, o)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, -1, wrongProof(s.Scores, best.values), "seed %d: %v against %v", seed, s.Scores, best.values)

		for i, v := range best.values {
			if s.Scores[i].Value != v {
				missed++

				break
			}
		}
	}

	require.LessOrEqual(t, missed, tried/20, "the best schedule is found")
}
