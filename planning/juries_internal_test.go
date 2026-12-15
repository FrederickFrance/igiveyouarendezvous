package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The requests that bring the same people to the same place at the same
// times are one jury: the people in whatever order, and the times to the
// day, a morning of Monday not being one of Tuesday, however it is cut; and
// the times given as none left (never) are not the times not given (any
// time).
func TestWhatMakesTwoRequestsOneJury(t *testing.T) {
	t.Parallel()

	monday := []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
	tuesday := []Interval{{Start: DayLength + 9*time.Hour, End: DayLength + 12*time.Hour}}

	p := &Problem{Requests: []Request{
		{Candidate: 0, Recruiter: 0, With: []int{1, 2}, Availability: monday},
		{Candidate: 1, Recruiter: 0, With: []int{2, 1}, Availability: monday},  // the same, written the other way
		{Candidate: 2, Recruiter: 0, With: []int{1, 2}, Availability: tuesday}, // another day
		{Candidate: 3, Recruiter: 0, With: []int{1, 2}},                        // any time
		{Candidate: 4, Recruiter: 0, With: []int{1, 2}, Availability: []Interval{}},
		{Candidate: 5, Recruiter: 3},
		{Candidate: 6, Recruiter: 0, With: []int{1, 2}, Availability: []Interval{ // Monday morning in two
			{Start: 10 * time.Hour, End: 12 * time.Hour}, {Start: 9 * time.Hour, End: 10 * time.Hour},
		}},
	}}

	jury, n := p.juries()
	require.Equal(t, []int{0, 0, 1, 2, 3, -1, 0}, jury)
	require.Equal(t, 4, n)
}
