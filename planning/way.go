package planning

import "time"

// Ways returns the time of the journey between two places by their names,
// through other places when that is shorter (see Travel): what the search
// leaves a person between two of their interviews held there, on top of
// their MinGap. It is zero for one place, for a place without a name or
// that the problem does not know, and for two places no journey links when
// Travel has no Default. The journeys are worked out once, at the call of
// Ways.
func (p *Problem) Ways() func(from, to string) time.Duration {
	trips := p.journeys()

	return func(from, to string) time.Duration {
		a, okA := trips.index[from]
		b, okB := trips.index[to]

		if !okA || !okB || trips.time[a][b] >= unreachable {
			return 0
		}

		return trips.time[a][b]
	}
}
