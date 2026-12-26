package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A time limit and nothing else ends the search on every path where Search
// searches more than once: the combinations of the links, the two phases of
// a fine grid, the turns before the changes of a replanning, the desks, and
// these together. Where nothing preempts a search, under WebAssembly, the
// deadline of a context is only seen where the search reads the clock: a
// path that did not would never end there, and this test with it. It is a
// test for that build: elsewhere the timer of the context ends the search
// whatever the search reads.
func TestATimeLimitAloneEndsTheSearchOnEveryPath(t *testing.T) {
	t.Parallel()

	const limit = 400 * time.Millisecond

	run := func(name string, p *planning.Problem, o planning.Options, so planning.SearchOptions) {
		ctx, cancel := context.WithTimeout(t.Context(), limit)
		defer cancel()

		began := time.Now()

		s, err := planning.Search(ctx, p, o, so)
		require.NoError(t, err, name)
		require.NoError(t, planning.Check(p, o, s), name)
		require.Less(t, time.Since(began), 20*time.Second, "%s: a limit of %s", name, limit)
	}

	choice := []planning.Link{{Groups: [][]int{{0}, {1}}}}

	p, o := fullDay(1)
	p.Links = choice
	run("links", p, o, planning.SearchOptions{Seed: 1, Workers: 1})

	p, o = fullDay(2)
	p.Links = []planning.Link{{Groups: [][]int{{0}, {1}, {2}}}}
	run("links of three groups, two workers", p, o, planning.SearchOptions{Seed: 1, Workers: 2})

	// The pause of the candidates alone makes the grid finer: two phases.
	p, o = fullDay(3)
	o.MinGap = planning.Gap{Duration: 5 * time.Minute}
	run("fine grid", p, o, planning.SearchOptions{Seed: 1, Workers: 1})

	p.Links = choice
	run("fine grid and links", p, o, planning.SearchOptions{Seed: 1, Workers: 1})

	// A replanning: the changes come after the meetings, from a schedule.
	p, o = fullDay(3)
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinChanges, planning.MinRecruiterSpan}

	before, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 300})
	require.NoError(t, err)

	o.Previous = before
	run("changes", p, o, planning.SearchOptions{Seed: 2, Workers: 1, Start: before})

	p.Links = choice
	run("changes and links", p, o, planning.SearchOptions{Seed: 2, Workers: 1, Start: before})

	// The same on a fine grid: the turns before the changes, then two phases.
	p.Links = nil
	o.MinGap = planning.Gap{Duration: 5 * time.Minute}
	run("changes on a fine grid", p, o, planning.SearchOptions{Seed: 2, Workers: 1, Start: before})

	// A recruiter at two desks.
	p, o = fullDay(4)
	p.Recruiters[2].Desks = 2
	run("desks", p, o, planning.SearchOptions{Seed: 1, Workers: 1})

	p.Links = choice
	run("desks and links", p, o, planning.SearchOptions{Seed: 1, Workers: 1})

	p.Links = nil
	o.MinGap = planning.Gap{Duration: 5 * time.Minute}
	run("desks on a fine grid", p, o, planning.SearchOptions{Seed: 1, Workers: 1})
}
