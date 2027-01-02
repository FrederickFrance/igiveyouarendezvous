package planning

import (
	"testing"
	"time"
)

// A longer day that turns out to be of no use, the hours of Ada within the day
// being enough, is told as what it is: Ada there longer.
func TestALongerDayOfNoUseIsNotTold(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Ada", Availability: []Interval{{9 * time.Hour, 10 * time.Hour}}}},
		Candidates: []Candidate{{Name: "Ann"}, {Name: "Zoe", Availability: []Interval{{10 * time.Hour, 11 * time.Hour}}}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := Options{Day: []Interval{{9 * time.Hour, 11 * time.Hour}}, Duration: time.Hour}
	s := &Schedule{Interviews: []Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour}}, Unscheduled: []int{1}}

	full, err := p.withDefaults(o)
	if err != nil {
		t.Fatal(err)
	}

	ways := newExplainer(p, o, full, s, 1).daysLonger(t.Context(), []int{0})
	if len(ways) != 1 || ways[0].Kind != MoreHours || len(ways[0].Times) != 0 || len(ways[0].There) != 1 {
		t.Errorf("enough: %+v", ways)
	}

	// Or when nobody has to be there longer: there was a place.
	p.Recruiters[0].Availability = []Interval{{9 * time.Hour, 11 * time.Hour}}

	e := newExplainer(p, o, full, s, 1)
	for _, ways := range [][]Way{e.daysLonger(t.Context(), []int{0}), e.longerDays(t.Context(), 0)} {
		if len(ways) != 1 || ways[0].Kind != PlaceLeft || len(ways[0].Times)+len(ways[0].There) != 0 {
			t.Errorf("a place: %+v", ways)
		}
	}
}
