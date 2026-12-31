package planning

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// crowdSearcher is a searcher on a problem drawn at random, with a schedule.
func crowdSearcher(t *testing.T) *searcher {
	t.Helper()

	p, given := Crowd(rand.New(rand.NewPCG(9, 81)), 30)

	o, err := p.withDefaults(given)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	s.apply(prepare(in, nil))

	return s
}

// The returns share the moves of the search in equal parts, or its time when
// it is not given moves, and there are as many as the profile asks for.
func TestWhenTheSearchGoesBack(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.prof.GoBack = 3

	var due []int

	for it := 1; it <= 400; it++ {
		if s.goBackDue(it, 400) {
			due = append(due, it)
			s.wentBack++
		}
	}

	require.Equal(t, []int{101, 201, 301}, due, "after a quarter of the moves, a half, three quarters")

	s.startGoingBack(t.Context())
	require.Zero(t, s.wentBack, "each run counts its own")
	require.False(t, s.goBackDue(1000, 0), "neither moves nor time to share")

	s.backFrom, s.backTime = time.Now().Add(-time.Minute), 3*time.Minute
	require.True(t, s.goBackDue(1, 0), "a third of the time is past, more than a quarter")

	s.wentBack = 1
	require.False(t, s.goBackDue(1, 0), "a third, not a half")

	s.wentBack = 0
	s.prof.GoBack = 0
	require.False(t, s.goBackDue(1000, 100), "never")

	ctx, cancel := context.WithTimeout(t.Context(), time.Hour)
	defer cancel()

	s.startGoingBack(ctx)
	require.InDelta(t, time.Hour, s.backTime, float64(time.Minute))
}

// A search with a time limit alone, as the command makes it, goes back too:
// as many times as asked when it lasts to the end, and what it does then
// neither gives it more time than its patience nor counts as progress.
func TestATimedSearchGoesBack(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)

	ctx, cancel := context.WithTimeout(t.Context(), 600*time.Millisecond)
	defer cancel()

	s.run(ctx, SearchOptions{}, func(*searcher, int) {})
	require.Equal(t, DefaultProfile().GoBack, s.wentBack)

	// Returns every tenth of a second or so, and a patience of half a second:
	// were a return taken for progress, the search would last its minute.
	s = crowdSearcher(t)
	s.prof.GoBack = 600

	ctx, cancel = context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	last := time.Now()
	s.run(ctx, SearchOptions{Patience: 500 * time.Millisecond}, func(*searcher, int) { last = time.Now() })
	require.NoError(t, ctx.Err(), "the patience ends it")
	require.Less(t, time.Since(last), 5*time.Second)
	require.Positive(t, s.wentBack)
}

// A shake may find a schedule better than the best one noted: the return due
// then waits for the next move, which notes it, rather than losing it.
func TestAReturnWaitsForWhatAShakeFound(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.current = s.snapshot()
	s.best = s.current
	s.prof.GoBack = 1
	require.True(t, s.goBackDue(60, 100))

	s.best.score = slices.Clone(s.best.score)
	s.best.score[0]++ // the current one is now better
	require.False(t, s.goBackDue(60, 100))
}

// Going back makes the best schedule the current one, whatever the search
// made of it since, and what is kept next is measured against it alone.
func TestTheSearchGoesBackToItsBestSchedule(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.run(t.Context(), SearchOptions{Iterations: 200}, func(*searcher, int) {})

	best := s.best

	for range 40 { // whatever they cost
		s.log = s.log[:0]
		s.move()
	}

	s.current = s.snapshot()
	require.Positive(t, compare(s.current.score, best.score), "the moves left the schedule as good")

	for i := range s.history {
		s.history[i] = s.current.score
	}

	s.wentBack = 0
	s.goBack()

	require.Equal(t, 1, s.wentBack)
	require.Empty(t, s.log, "nothing to undo")
	require.Equal(t, best.score, s.current.score)
	require.Equal(t, best.score, s.score(), "what the searcher counts is that of the schedule")

	for c := range best.plans {
		require.True(t, slices.Equal(best.plans[c], s.plans[c]), "candidate %d", c)
	}

	for i := range s.history {
		require.Equal(t, best.score, s.history[i])
	}
}

// While a growing start holds candidates out, the best schedule is not one
// of the whole problem: the return is let go by.
func TestAGrowingStartDoesNotGoBack(t *testing.T) {
	t.Parallel()

	s := crowdSearcher(t)
	s.prof.GrowStart = true
	s.prof.GoBack = 0
	s.run(t.Context(), SearchOptions{Iterations: 50}, func(*searcher, int) {})

	s.heldOut = []int{0} // as in the middle of it
	require.True(t, s.growing())

	s.history[0] = []int{7}
	s.goBack()

	require.Equal(t, 1, s.wentBack)
	require.Equal(t, []int{7}, s.history[0], "the history is that of the stage")
}

// A number of returns that no search has is refused.
func TestTheReturnsAreBounded(t *testing.T) {
	t.Parallel()

	pr := DefaultProfile()
	pr.GoBack = maxGoBack
	require.NoError(t, pr.Validate())

	for _, n := range []int{-1, maxGoBack + 1} {
		pr.GoBack = n
		require.ErrorContains(t, pr.Validate(), "from 0 to 1000")
	}
}

// meetings is a problem of forty candidates who each meet three of sixteen
// recruiters, where everybody can be served and nobody should wait.
func meetings() (*Problem, Options) {
	rnd := rand.New(rand.NewPCG(9, 81))
	p := &Problem{Recruiters: make([]Recruiter, 16), Candidates: make([]Candidate, 40)}

	for h := range p.Recruiters {
		p.Recruiters[h].Name = fmt.Sprintf("R%d", h)
	}

	for c := range p.Candidates {
		p.Candidates[c].Name = fmt.Sprintf("C%d", c)

		for _, h := range rnd.Perm(len(p.Recruiters))[:3] {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	return p, Options{
		Day:        []Interval{{Start: 8 * time.Hour, End: 18 * time.Hour}},
		Duration:   30 * time.Minute,
		Rooms:      7,
		Objectives: []Objective{MaxMeetings, MinRecruiterBreaks},
	}
}

// Going back does what it is for: with the same moves, the search ends with
// better schedules far more often than without, on days with little room
// where nobody should wait.
func TestGoingBackFindsBetterSchedules(t *testing.T) {
	t.Parallel()

	p, o := meetings()

	better, worse := 0, 0

	never := DefaultProfile()
	never.GoBack = 0

	for seed := range uint64(6) {
		with, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 2000, Workers: 1})
		require.NoError(t, err)

		without, err := Search(t.Context(), p, o, SearchOptions{Seed: seed, Iterations: 2000, Workers: 1, Profile: &never})
		require.NoError(t, err)

		switch c := compareScores(with.Scores, without.Scores); {
		case c < 0:
			better++
		case c > 0:
			worse++
		}
	}

	t.Logf("better %d, worse %d", better, worse)
	require.Greater(t, better, 2*worse)
}
