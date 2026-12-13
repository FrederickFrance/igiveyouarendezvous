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
