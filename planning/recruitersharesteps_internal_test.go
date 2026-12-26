package planning

import (
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A request that counts for nobody is no step of the shares a placement
// sees: Anne chooses between Victor and Wanda, a choice asked of whichever
// comes, and Bob and Carl each ask for Victor by name. The vector of a
// plan of Anne is left as it was, whoever she meets; that of a plan of
// Bob or of Carl has Victor leave the share of nobody met for that of one
// in two.
func TestAChoiceIsNoStepOfTheSharesAPlacementSees(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor"}, {Name: "Wanda"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bob"}, {Name: "Carl"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Optional: true, Meeting: 1, Choice: 1},
			{Candidate: 0, Recruiter: 1, Optional: true, Meeting: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Optional: true},
			{Candidate: 2, Recruiter: 0, Optional: true},
		},
	}
	o := Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}, Duration: time.Hour,
		Objectives: []Objective{MaxRecruiterFairShare},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.prof = DefaultProfile()
	s.retime, s.exact, s.kempe = s.prof.Retime, s.prof.Exact, s.prof.Kempe
	s.cutAt(s.prof.CutFrom)
	s.apply(prepare(in, nil))

	require.Negative(t, s.rfMeeting[0], "the choice counts for somebody: the test tests nothing")
	require.Negative(t, s.rfMeeting[1], "the choice counts for somebody: the test tests nothing")
	require.GreaterOrEqual(t, s.rfMeeting[2], 0)

	seen := 0

	for i, opt := range in.options {
		vec := make([]int, len(s.crit))
		s.recruiterSharesOf(vec, []placed{{option: i, start: opt.starts[0]}})

		if opt.candidate == 0 {
			require.Equal(t, make([]int, len(s.crit)), vec, "a plan of Anne, requests %v", opt.requests)

			continue
		}

		require.Contains(t, vec, 1, "a plan of Bob or of Carl")
		require.Contains(t, vec, -1, "a plan of Bob or of Carl")

		seen++
	}

	require.Equal(t, 2, seen)
	require.True(t, slices.ContainsFunc(in.options, func(o option) bool { return o.candidate == 0 }))
}

// Two meetings of a plan with one recruiter are two steps: Anne asks for
// Victor twice, Bob once, and a plan of Anne that holds both has Victor
// leave the share of nobody met for that of two in three — nothing at one
// in three, which he only passes.
func TestTwoMeetingsWithOneRecruiterAreTwoSteps(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bob"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Optional: true, Meeting: 1},
			{Candidate: 0, Recruiter: 0, Optional: true, Meeting: 2},
			{Candidate: 1, Recruiter: 0, Optional: true},
		},
	}
	o := Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}, Duration: time.Hour,
		Objectives: []Objective{MaxRecruiterFairShare},
	}

	s := shareSearcher(t, p, o, 1)

	require.Len(t, s.rfLevel[0], 4, "Victor is asked for three meetings")

	first := slices.IndexFunc(s.in.options, func(o option) bool { return o.candidate == 0 && slices.Equal(o.requests, []int{0}) })
	second := slices.IndexFunc(s.in.options, func(o option) bool { return o.candidate == 0 && slices.Equal(o.requests, []int{1}) })
	require.GreaterOrEqual(t, first, 0)
	require.GreaterOrEqual(t, second, 0)

	held := slices.Clone(s.rfHeld)
	vec := make([]int, len(s.crit))
	s.recruiterSharesOf(vec, []placed{
		{option: first, start: s.in.options[first].starts[0]}, {option: second, start: s.in.options[second].starts[2]},
	})

	require.Equal(t, held, s.rfHeld)

	want := make([]int, len(s.crit))
	want[s.rfLevel[0][0]]--
	want[s.rfLevel[0][2]]++
	require.Equal(t, want, vec)
}

// The placements that keep the end of a plan see the shares too (see
// bestPlacementBetween): Anne needs Rose, whom she keeps at ten, and
// invites Sam, whom only his share rewards. The placement before the
// interview kept holds Sam at nine, whatever is drawn: without the shares
// it was a tie with not inviting him, broken at random.
func TestThePlacementsThatKeepAnEndSeeTheShares(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1, Optional: true}},
	}
	o := Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}, Duration: time.Hour,
		Objectives: []Objective{MaxRecruiterFairShare},
	}

	for seed := range uint64(16) {
		s := shareSearcher(t, p, o, seed)

		rose := slices.IndexFunc(s.in.options, func(o option) bool { return slices.Equal(o.requests, []int{0}) })
		sam := slices.IndexFunc(s.in.options, func(o option) bool { return slices.Equal(o.requests, []int{1}) })
		require.GreaterOrEqual(t, rose, 0)
		require.GreaterOrEqual(t, sam, 0)

		kept := placed{option: rose, start: s.in.options[rose].starts[1]}

		plan := s.bestPlacementBetween(0, nil, []placed{kept})
		require.Len(t, plan, 2, "seed %d: Sam is invited", seed)
		require.Equal(t, placed{option: sam, start: s.in.options[sam].starts[0]}, plan[0], "seed %d", seed)
		require.Equal(t, kept, plan[1], "seed %d", seed)
	}
}

// shareSearcher makes a searcher of the problem, as search does, with
// nobody placed.
func shareSearcher(t *testing.T, p *Problem, o Options, seed uint64) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, seed)
	s.prof = DefaultProfile()
	s.retime, s.exact, s.kempe = s.prof.Retime, s.prof.Exact, s.prof.Kempe
	s.cutAt(s.prof.CutFrom)
	s.apply(prepare(in, nil))

	return s
}
