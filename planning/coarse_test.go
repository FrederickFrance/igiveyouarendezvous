package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The pause of the candidates alone makes the grid finer: the coarse
// problem rounds it up to the grid of the rest, five minutes here, which a
// recruiter's pause sets, and leaves that pause and the options given as
// they were.
func TestCoarseRoundsThePauseOfTheCandidatesUp(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ada", MinGap: 5 * time.Minute}, {Name: "Bo"}},
		Candidates: []Candidate{{Name: "Cy"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	o := Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration: 10 * time.Minute,
		MinGap:   Gap{Duration: 2 * time.Minute},
		MaxGap:   Gap{Duration: NoLimit},
	}

	cp, co, fine, ok := p.coarse(o)
	require.True(t, ok)
	require.Equal(t, time.Minute, fine, "the gcd of 10, 5 and 2 minutes")
	require.Equal(t, 5*time.Minute, co.MinGap.Duration)
	require.Equal(t, 5*time.Minute, cp.Recruiters[0].MinGap, "a recruiter's pause is kept")
	require.Equal(t, 2*time.Minute, o.MinGap.Duration, "the options given are left alone")

	in, err := newInstance(cp, co)
	require.NoError(t, err)
	require.Equal(t, 5*time.Minute, in.g.step, "the coarse problem is on the coarse grid")
}

// Nothing to make coarser: a written step, a pause the grid already holds,
// a pause in days, which does not touch the grid, or the same pause for the
// recruiters, who set the fine grid by themselves.
func TestCoarseLeavesTheOtherGridsAlone(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ada"}, {Name: "Bo"}},
		Candidates: []Candidate{{Name: "Cy"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	paused := &Problem{
		Recruiters: []Recruiter{{Name: "Ada", MinGap: 2 * time.Minute}, {Name: "Bo", MinGap: 2 * time.Minute}},
		Candidates: p.Candidates,
		Requests:   p.Requests,
	}
	base := Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration: 10 * time.Minute,
		MaxGap:   Gap{Duration: NoLimit},
	}
	with := func(step time.Duration, gap Gap) Options {
		o := base
		o.Step, o.MinGap = step, gap

		return o
	}

	for _, tc := range []struct {
		name string
		p    *Problem
		o    Options
	}{
		{"a written step", p, with(2*time.Minute, Gap{Duration: 2 * time.Minute})},
		{"a pause of twenty minutes", p, with(0, Gap{Duration: 20 * time.Minute})},
		{"a pause of a day", p, with(0, Gap{Days: 1})},
		{"no pause", p, base},
		{"the recruiters' pause", paused, with(0, Gap{Duration: 2 * time.Minute})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, _, _, ok := tc.p.coarse(tc.o)
			require.False(t, ok)
		})
	}
}

// On the coarse grid, the pauses are longer than asked: what it proves and
// what it bounds need not hold on the fine grid, and its reports say none
// of it, on the step of the fine grid.
func TestTheCoarseSearchProvesNothing(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ada"}, {Name: "Bo"}},
		Candidates: []Candidate{{Name: "Cy"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   10 * time.Minute,
		MinGap:     Gap{Duration: 2 * time.Minute},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxCompleteCandidates},
	}

	cp, co, fine, ok := p.coarse(o)
	require.True(t, ok)

	var reports []Progress

	s, _, err := search(t.Context(), cp, co, SearchOptions{
		Iterations: 50,
		Progress:   func(pr Progress) { reports = append(reports, pr) },
	}, phase{}, fine)
	require.NoError(t, err)
	require.True(t, s.Scores[0].Proven, "the coarse grid proves the candidate served")
	require.NotEmpty(t, reports)

	for _, pr := range reports {
		require.Equal(t, fine, pr.Schedule.Step)

		for _, sc := range pr.Scores {
			require.False(t, sc.Proven)
			require.Zero(t, sc.Bound)
		}
	}
}
