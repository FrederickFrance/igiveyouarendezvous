package planning

import (
	"context"
	"time"
)

// DeepSeeds is deepSeeds, for the tests of package planning_test.
var DeepSeeds = deepSeeds

// UsualSeeds is usualSeeds, for the tests of package planning_test.
var UsualSeeds = usualSeeds

// DeepMissed is deepMissed, for the tests of package planning_test.
var DeepMissed = deepMissed

// DeepLimit is deepLimit, for the tests of package planning_test.
var DeepLimit = deepLimit

// DeepTooLarge is deepTooLarge, for the tests of package planning_test.
var DeepTooLarge = deepTooLarge

// GridOf returns the step of the time grid the search gives problem p, and
// whether an interview of sched starts off that grid or lasts no whole
// number of steps: the search cannot hold such a schedule, and drops these
// interviews when it starts from it (see Clean).
func GridOf(p *Problem, o Options, sched *Schedule) (step time.Duration, off bool, err error) {
	if q, d := p.withDesks(); d != nil {
		p = q
	}

	in, err := newInstance(p, o)
	if err != nil {
		return 0, false, err
	}

	g := in.g

	for _, iv := range sched.Interviews {
		offset := iv.Start - time.Duration(dayOf(iv.Start))*DayLength - g.start
		if offset%g.step != 0 || (iv.End-iv.Start)%g.step != 0 {
			return g.step, true, nil
		}
	}

	return g.step, false, nil
}

// WithClock gives the search the clock now for the elapsed times it reports.
func WithClock(so SearchOptions, now func() time.Time) SearchOptions {
	so.now = now

	return so
}

// RandomOrganisation is randomOrganisation, for the tests of package
// planning_test.
var RandomOrganisation = randomOrganisation

// InternalBounds returns the bounds the search starts from on p, criterion
// by criterion as the scores come, those kept out of Score.Bound included
// (the shares, the loads): what the tests hold against the best schedule
// there is. The search's own criteria before those of the objectives are
// left out, as evaluate leaves them; those after them come last.
func InternalBounds(p *Problem, o Options) ([]int, error) {
	in, err := newInstance(p, o)
	if err != nil {
		return nil, err
	}

	s := newSearcher(in, 1)

	own := 0
	for own < len(s.crit) && (s.crit[own].required || s.crit[own].broken) {
		own++
	}

	return s.bound[own:], nil
}

// TurnsBefore runs the turns of a replanning on the objectives before the
// changes (see beforeChanges), and returns the moves they take off the
// budget and the schedule the search on all the objectives goes on from,
// nil for none.
func TurnsBefore(ctx context.Context, p *Problem, o Options, so SearchOptions) (int, *Schedule) {
	after, _ := beforeChanges(ctx, p, o, so, phase{})
	if after.Start == so.Start {
		return so.Iterations - after.Iterations, nil
	}

	return so.Iterations - after.Iterations, after.Start
}

// InOrder makes the workers of the search run one after another in that
// order, rather than together.
func InOrder(so SearchOptions, order ...int) SearchOptions {
	so.order = order

	return so
}
