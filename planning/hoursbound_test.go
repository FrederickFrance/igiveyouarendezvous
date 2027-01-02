package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Two hours for eight half-hours with Ada, and Bea has time for all: six
// meetings at best, and the search says so. The meetings held in part leave
// open who is met, so nothing after them is proven by them.
func TestTheHoursBoundTheMeetings(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bea"}}}
	for c := range 8 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c / 6})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: 30 * time.Minute,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterLoad},
	}

	s := searchPeriod(t, p, o)
	require.Equal(t, 6, s.Scores[0].Value)
	require.Equal(t, 6, s.Scores[0].Bound, "four with Ada, two with Bea")
	require.True(t, s.Scores[0].Proven)
	require.False(t, s.Scores[1].Proven, "which four Ada meets is not known")
}

// One room, and an hour of lunch in a morning of three: two meetings of an
// hour at best, whoever is free, and the search says so.
func TestTheHoursOfTheRoomsStopAtLunch(t *testing.T) {
	t.Parallel()

	p, o := hall(t, 4, 1)
	o.Duration = time.Hour
	o.Breaks = []planning.Interval{{Start: clock(10, 0), End: clock(11, 0)}}
	o.Objectives = []planning.Objective{planning.MaxMeetings}

	s := searchPeriod(t, p, o)
	require.Equal(t, 2, s.Scores[0].Value)
	require.Equal(t, 2, s.Scores[0].Bound)
	require.True(t, s.Scores[0].Proven)
}

// Against the exhaustive search, on days too short for everybody: what is
// said proven is the best there is, and the bounds are not beaten.
func TestTheHoursAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	proven, tried := 0, 0

	for seed := range planning.DeepSeeds(t, 300) {
		tried++

		rnd := rand.New(rand.NewPCG(seed, 85))
		p, o := tightProblem(rnd)
		best := bestSchedule(t, p, o)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, -1, wrongProof(s.Scores, best.values), "seed %d: %v against %v", seed, s.Scores, best.values)
		require.Equal(t, -1, wrongBound(s.Scores, best.each), "seed %d: %v against %v", seed, s.Scores, best.each)

		if s.Scores[0].Proven && s.Scores[0].Value < len(p.Requests) {
			proven++
		}
	}

	require.Greater(t, proven, tried/4, "cut short, and proven")
}

// tightProblem draws a problem of a few people on a short day: alone, by
// two, joined, with a choice, a most, rooms, several at once, times of
// their own.
func tightProblem(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{}
	for h := range 2 + rnd.IntN(2) {
		r := planning.Recruiter{Name: string(rune('A' + h))}

		switch rnd.IntN(8) {
		case 0:
			r.MaxMeetings = 1 + rnd.IntN(2)
		case 1:
			r.Capacity = 2
		case 2, 3:
			r.Availability = []planning.Interval{{Start: clock(9, 30*rnd.IntN(2)), End: clock(10, 30*rnd.IntN(2))}}
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	sits := func(h int) bool { return p.Recruiters[h].Capacity > 1 }

	for c := range 3 + rnd.IntN(2) {
		cand := planning.Candidate{Name: string(rune('a' + c))}
		if rnd.IntN(4) == 0 {
			cand.Priority = 2
		}

		p.Candidates = append(p.Candidates, cand)

		a := rnd.IntN(len(p.Recruiters))
		b := (a + 1 + rnd.IntN(len(p.Recruiters)-1)) % len(p.Recruiters)

		switch k := rnd.IntN(4); {
		case k == 0 && !sits(a) && !sits(b):
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: a, With: []int{b}})
		case k == 1 && !sits(a) && !sits(b):
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: a, Choice: 1}, planning.Request{Candidate: c, Recruiter: b, Choice: 1})
		case k == 2:
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: a}, planning.Request{Candidate: c, Recruiter: b})
		default:
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: a, Duration: time.Duration(1+rnd.IntN(2)) * 30 * time.Minute})
		}
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 30*rnd.IntN(2))}}, Duration: 30 * time.Minute, Step: 30 * time.Minute,
		MaxGap: planning.Gap{Duration: planning.NoLimit},
	}
	if rnd.IntN(4) == 0 {
		o.Rooms = 1 + rnd.IntN(2)
	}

	o.Objectives = [][]planning.Objective{
		{planning.MaxMeetings, planning.MinRecruiterLoad},
		{planning.MaxMeetings, planning.MinRecruiterBreaks},
		{planning.MaxCompleteCandidates, planning.MaxMeetings, planning.MinRecruiterSpan},
		{planning.MaxPriorities, planning.MaxMeetings},
	}[rnd.IntN(4)]

	return p, o
}
