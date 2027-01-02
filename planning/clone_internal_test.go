package planning

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A copy of a schedule holds what the schedule holds, and shares nothing
// with it: the schedules told along the way are the listener's, to keep or
// to change, while the search goes on from its own. Every field of the
// schedule is set here, and a field added later fails the test until it
// is set too: whoever adds it then also changes it in the copy below, or
// its sharing goes unseen.
func TestACopyOfAScheduleSharesNothingWithIt(t *testing.T) {
	t.Parallel()

	full := func() *Schedule {
		s := &Schedule{
			Interviews: []Interview{{
				Candidate: 1, Recruiters: []int{2, 3}, Requests: []int{4, 5}, Start: time.Hour, End: 2 * time.Hour, Fixed: true, Desk: 2,
			}},
			Unscheduled: []int{6, 7},
			Impossible:  []int{6},
			OutOfReach:  []int{6},
			NoRoom:      []int{6},
			Scores:      []Score{{Value: 8, Proven: true, Bound: 9}},
			Step:        5 * time.Minute,
		}
		s.Absent.Recruiters, s.Absent.Candidates = []int{10}, []int{11}

		return s
	}

	s := full()

	for i := range reflect.TypeFor[Schedule]().NumField() {
		require.False(t, reflect.ValueOf(*s).Field(i).IsZero(), "%s is not set: the test tells nothing of it",
			reflect.TypeFor[Schedule]().Field(i).Name)
	}

	c := s.clone()
	require.Equal(t, s, c)

	c.Interviews[0].Recruiters[0], c.Interviews[0].Requests[0], c.Interviews[0].Start = 90, 91, 0
	c.Unscheduled[0], c.Impossible[0], c.OutOfReach[0], c.NoRoom[0] = 92, 93, 94, 98
	c.Absent.Recruiters[0], c.Absent.Candidates[0] = 95, 96
	c.Scores[0].Value = 97

	require.Equal(t, full(), s, "the copy was changed, and the schedule with it")
}
