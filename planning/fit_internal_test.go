package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// fit, which says nothing of why, answers as fits does, on plans that fit
// and plans that do not: each candidate's plan of a greedy schedule taken
// out and tried back, then moved about at random, on problems with choices
// and ranks too; and a plan that fits keeps the rules of a plan, checked on
// interviews of its own, as before the views.
func TestFitAnswersAsFits(t *testing.T) {
	t.Parallel()

	fitting, failing := 0, 0

	for seed := range deepSeeds(t, 40) {
		rnd := rand.New(rand.NewPCG(seed, 57))
		p, o := randomForum(rnd)
		if seed%2 == 1 {
			p, o = randomMeetings(rnd)
		}

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))
		s.greedy()

		for c := range p.Candidates {
			plan := slices.Clone(s.plans[c])
			s.set(c, nil)

			for try := range 20 {
				trial := slices.Clone(plan)

				if try > 0 && len(trial) > 0 { // moved about, or another option of the candidate
					k := rnd.IntN(len(trial))
					trial[k].start = rnd.IntN(len(in.minute))

					if opts := s.optionsOf[c]; rnd.IntN(2) == 0 && len(opts) > 0 {
						trial[k].option = opts[rnd.IntN(len(opts))]
					}

					slices.SortFunc(trial, func(a, b placed) int { return a.start - b.start })
				}

				why := s.fits(c, trial)
				require.Equal(t, why == "", s.fit(c, trial), "seed %d, candidate %d: %q", seed, c, why)

				if why == "" { // the rules of a plan, as they were checked before: on interviews of their own
					ivs := make([]Interview, 0, len(trial))
					for _, pl := range trial {
						ivs = append(ivs, s.interview(pl))
					}

					require.NoError(t, planProblem(s.in.p, s.in.o, ivs, s.breaks), "seed %d, candidate %d", seed, c)
				}

				if why == "" {
					fitting++
				} else {
					failing++
				}
			}

			s.set(c, plan)
		}
	}

	require.Positive(t, fitting)
	require.Positive(t, failing)
}

// checkPlan, asked for no reason, breaks a rule when planProblem does, each
// rule in turn, and holds when it holds.
func TestCheckPlanAsPlanProblem(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}},
		Candidates: []Candidate{{Name: "Ada"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 0, Recruiter: 0, Choice: 2}, {Candidate: 0, Recruiter: 0, Rank: 2}, {Candidate: 0, Recruiter: 1, Rank: 1},
		},
	}
	at := func(start, end time.Duration, requests ...int) Interview {
		return Interview{Candidate: 0, Recruiters: []int{p.Requests[requests[0]].Recruiter}, Requests: requests, Start: start, End: end}
	}
	day := 24 * time.Hour
	free := Gap{Duration: NoLimit}

	for name, c := range map[string]struct {
		o      Options
		ivs    []Interview
		breaks []Interval
		fails  bool
	}{
		"fine":            {Options{MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(11*time.Hour, 12*time.Hour, 4)}, nil, false},
		"days between":    {Options{MinGap: Gap{Days: 2}, MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(day+9*time.Hour, day+10*time.Hour, 4)}, nil, true},
		"time between":    {Options{MinGap: Gap{Duration: time.Hour}, MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(10*time.Hour, 11*time.Hour, 4)}, nil, true},
		"days apart":      {Options{MaxGap: Gap{Days: 1}}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(3*day+9*time.Hour, 3*day+10*time.Hour, 4)}, nil, true},
		"one after other": {Options{}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(11*time.Hour, 12*time.Hour, 4)}, nil, true},
		"wait":            {Options{MaxGap: Gap{Duration: 30 * time.Minute}}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(11*time.Hour, 12*time.Hour, 4)}, nil, true},
		"break":           {Options{MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(11*time.Hour, 12*time.Hour, 4)}, []Interval{{10 * time.Hour, 11 * time.Hour}}, true},
		"two choices":     {Options{MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 0), at(11*time.Hour, 12*time.Hour, 2)}, nil, true},
		"two ranks":       {Options{MaxGap: free}, []Interview{{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{3, 4}, Start: 9 * time.Hour, End: 10 * time.Hour}}, nil, true},
		"rank back":       {Options{MaxGap: free}, []Interview{at(9*time.Hour, 10*time.Hour, 3), at(11*time.Hour, 12*time.Hour, 4)}, nil, true},
	} {
		explained := planProblem(p, c.o, c.ivs, c.breaks)
		quiet := checkPlan(p, c.o, c.ivs, c.breaks, false)

		require.Equal(t, c.fails, explained != nil, "%s: %v", name, explained)

		if c.fails {
			require.ErrorIs(t, quiet, errPlan, name)
		} else {
			require.NoError(t, quiet, name)
		}
	}
}

// Ada meets Bolt, of rank 1, before Acme, of rank 2: the plan the other way
// round breaks the order of the ranks, which fit sees as fits does, through
// the requests of its interviews; the right way round fits.
func TestFitKeepsTheRanks(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt"}},
		Candidates: []Candidate{{Name: "Ada"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0, Rank: 2}, {Candidate: 0, Recruiter: 1, Rank: 1}},
	}
	o := Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.apply(prepare(in, nil))

	of := func(h int) int {
		k := slices.IndexFunc(in.options, func(opt option) bool { return slices.Equal(opt.recruiters, []int{h}) })
		require.GreaterOrEqual(t, k, 0)

		return k
	}
	acme, bolt := of(0), of(1)
	nine, ten := 0, int(time.Hour/in.g.step)

	wrong := []placed{{option: acme, start: nine}, {option: bolt, start: ten}}
	require.Contains(t, s.fits(0, wrong), "rank")
	require.False(t, s.fit(0, wrong))

	right := []placed{{option: bolt, start: nine}, {option: acme, start: ten}}
	require.Empty(t, s.fits(0, right))
	require.True(t, s.fit(0, right))
}
