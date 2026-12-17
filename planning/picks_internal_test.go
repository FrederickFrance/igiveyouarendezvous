package planning

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Ada chooses two of Acme, Bolt and Coil, Acme first. With the end of her
// plan kept, Acme at eleven for her second choice, the beginning searched
// again holds Bolt for the first, though Acme is free at nine and she would
// rather meet it: a company once.
func TestTheBeginningOfAPlanKeepsTheSharedRecruitersOfItsEnd(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}, {Name: "Coil"}},
		Candidates: []Candidate{{Name: "Ada"}},
	}

	for ch := 1; ch <= 2; ch++ {
		for h, sc := range []int{1, 2, 3} {
			p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: h, Choice: ch, Score: sc})
		}
	}

	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	acme := s.alone[3] // the second choice, with Acme
	eleven := s.in.options[acme].starts[2]

	plan := s.bestPlacementBetween(0, nil, []placed{{acme, eleven}})
	require.Len(t, plan, 2, "the beginning, and the end kept")
	require.Equal(t, placed{acme, eleven}, plan[1])
	require.Equal(t, []int{1}, s.in.options[plan[0].option].recruiters, "Bolt, the best left")
	require.False(t, slices.Contains(s.in.options[plan[0].option].recruiters, 0), "Acme once")
}

// Of twin choices, the second waits for the first while a plan is built;
// choices whose alternatives differ, though they share a recruiter, wait
// for nothing.
func TestOnlyTwinsWaitForEachOther(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}, {Name: "Coil"}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 0, Recruiter: 0, Choice: 2}, {Candidate: 0, Recruiter: 1, Choice: 2},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 1, Choice: 2}, {Candidate: 1, Recruiter: 2, Choice: 2},
		},
	}
	o, err := p.withDefaults(Options{Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)

	for o, opt := range s.in.options {
		req := p.Requests[opt.requests[0]]
		waits := req.Candidate == 0 && req.Choice == 2 && len(opt.requests) == 1

		require.Equal(t, waits, s.pickFirst[o] != 0, "%v", opt.requests)
	}
}
