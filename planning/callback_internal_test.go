package planning

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The list holds one schedule for each number of calls, each better than
// the one before: two plans of two calls would be written in one file.
func TestTheListOfTheCallBacks(t *testing.T) {
	t.Parallel()

	back := func(meetings int, called ...int) CallBack {
		return CallBack{Called: called, Schedule: &Schedule{Scores: []Score{{Objective: MaxMeetings, Value: meetings}}}}
	}

	out := withBetter(nil, back(5, 1))
	out = withBetter(out, back(5, 1, 2))
	require.Len(t, out, 1, "no better for one call more")

	out = withBetter(out, back(6, 1, 2))
	require.Len(t, out, 2)

	out = withBetter(out, back(7, 1, 3))
	require.Equal(t, []CallBack{back(5, 1), back(7, 1, 3)}, out, "better with as many")

	out = withBetter(out, back(6, 1, 2, 3))
	require.Len(t, out, 2)
}

// A better schedule that calls back fewer takes the place of all those that
// call back as many or more: one schedule for each number of calls.
func TestOneScheduleForEachNumberOfCalls(t *testing.T) {
	t.Parallel()

	back := func(calls, span int) CallBack {
		return CallBack{Called: make([]int, calls), Schedule: &Schedule{Scores: []Score{{Objective: MinRecruiterSpan, Value: span}}}}
	}

	var kept []CallBack
	for _, b := range []CallBack{back(0, 9), back(1, 8), back(2, 7), back(1, 6), back(3, 5)} {
		kept = withBetter(kept, b)
	}

	var calls []int
	for _, b := range kept {
		calls = append(calls, len(b.Called))
	}

	require.Equal(t, []int{0, 1, 3}, calls)
	require.Equal(t, 6, kept[1].Schedule.Scores[0].Value)
}
