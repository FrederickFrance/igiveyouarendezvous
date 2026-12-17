package planning

import "time"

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
