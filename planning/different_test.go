package planning_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// twoDays is eight candidates for two recruiters, over two days with room
// for all.
func twoDays() (*planning.Problem, planning.Options) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bob"}}}

	for c := range 8 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c % 2})
	}

	return p, planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}}, Days: 2, Duration: time.Hour}
}

// Three schedules that all receive everybody, and in each, half of the
// candidates at a time they had in none of those before.
func TestThreeSchedulesReallyDifferent(t *testing.T) {
	t.Parallel()

	p, o := twoDays()

	list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 6000, Workers: 1}, 3)
	require.NoError(t, err)
	require.Len(t, list, 3)
	require.Empty(t, list[0].Elsewhere)

	for k, d := range list {
		require.NoError(t, planning.Check(p, o, d.Schedule))
		require.Len(t, d.Schedule.Interviews, 8)

		scores, err := planning.Evaluate(p, o, d.Schedule)
		require.NoError(t, err)

		for i := range scores {
			require.Equal(t, scores[i].Value, d.Schedule.Scores[i].Value)
		}

		if k == 0 {
			continue
		}

		same := true // as the first, whose proofs hold for what is worth the same alone

		for i, sc := range d.Schedule.Scores {
			same = same && sc.Value == list[0].Schedule.Scores[i].Value
			require.Equal(t, same && list[0].Schedule.Scores[i].Proven, sc.Proven, sc.Objective)
		}

		require.GreaterOrEqual(t, len(d.Elsewhere), 4)

		for _, c := range d.Elsewhere {
			for _, was := range list[:k] {
				require.False(t, overlapOf(was.Schedule, d.Schedule, c), "%d in schedule %d", c, k)
			}
		}
	}

	require.Nil(t, p.Candidates[0].Availability, "the problem given is left as it was")
}

func overlapOf(a, b *planning.Schedule, c int) bool {
	for _, x := range a.Interviews {
		for _, y := range b.Interviews {
			if x.Candidate == c && y.Candidate == c && x.Start < y.End && y.Start < x.End {
				return true
			}
		}
	}

	return false
}

// Another schedule that serves fewer is no choice: when there is only one way
// to receive everybody, it comes alone.
func TestNoOtherScheduleServesAsWell(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	for c := range 3 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Availability: []planning.Interval{{Start: clock(9+c, 0), End: clock(10+c, 0)}}})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: time.Hour}

	list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 900, Workers: 1}, 3)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Len(t, list[0].Schedule.Interviews, 3)

	// c is free all afternoon, and alone may be elsewhere: one of three.
	p.Candidates[2].Availability = []planning.Interval{{Start: clock(11, 0), End: clock(17, 0)}}

	list, err = planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 9000, Workers: 1}, 2)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, []int{2}, list[1].Elsewhere)
}

// c may be received at another time, but only in the place of somebody who
// may not: a schedule with c elsewhere serves one fewer, and is no choice.
func TestAnotherScheduleNeverServesFewer(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	for c, free := range []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}, {Start: clock(10, 0), End: clock(11, 0)}, {Start: clock(9, 0), End: clock(12, 0)}} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Availability: []planning.Interval{free}})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	p.Candidates[2].Priority = 2 // who would be the one received
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}

	list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 3000, Workers: 1}, 2)
	require.NoError(t, err)
	require.Len(t, list, 1)
}

// What is announced is the same in all of them.
func TestTheFixedAreTheSameInAll(t *testing.T) {
	t.Parallel()

	p, o := twoDays()
	start := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(11, 0), End: clock(12, 0), Fixed: true},
	}}

	list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 3, Iterations: 6000, Workers: 1, Start: start}, 3)
	require.NoError(t, err)
	require.Len(t, list, 3)

	for _, d := range list {
		require.Equal(t, "11:00", startsOf(d.Schedule)[0])
		require.NotContains(t, d.Elsewhere, 0)
	}
}

func TestDifferentsStopInTime(t *testing.T) {
	t.Parallel()

	p, o := twoDays()

	_, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Iterations: 10}, 0)
	require.EqualError(t, err, "planning: at least one schedule")

	// The first leaves the others their time, when nothing else stops it.
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinEndTimes, planning.MinRecruiterIdleSpread}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	start := time.Now()
	list, err := planning.Differents(ctx, p, o, planning.SearchOptions{Seed: 1, Workers: 1}, 3)
	require.NoError(t, err)
	require.Len(t, list, 3)
	require.Less(t, time.Since(start), 10*time.Second)
}

// Who is served comes first wherever it is listed: with the breaks first,
// another schedule holds as many meetings all the same.
func TestAnotherScheduleServesAsWellWhateverTheOrder(t *testing.T) {
	t.Parallel()

	p, o := twoDays()
	o.Objectives = []planning.Objective{planning.MinRecruiterBreaks, planning.MaxMeetings}

	for _, c := range []int{0, 1, 2, 3} { // in pairs, which leave little room
		p.Candidates[c].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}
	}

	for seed := range uint64(10) {
		list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 2400, Workers: 1}, 4)
		require.NoError(t, err)

		for _, d := range list {
			require.GreaterOrEqual(t, len(d.Schedule.Interviews), len(list[0].Schedule.Interviews), "seed %d", seed)
		}
	}
}

// Four people and two dinners for two, each of them at either: the evenings
// exchanged are another schedule, though everybody changes their host.
func TestThoseWhoHaveAChoiceMayBeElsewhere(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Recruiters: []planning.Recruiter{
		{Name: "Monday", Capacity: 2, Availability: []planning.Interval{{Start: clock(19, 0), End: clock(21, 0)}}},
		{Name: "Tuesday", Capacity: 2, Availability: []planning.Interval{{Start: clock(43, 0), End: clock(45, 0)}}},
	}}

	for c := range 4 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0, Choice: 1}, planning.Request{Candidate: c, Recruiter: 1, Choice: 1})
	}

	o := planning.Options{Day: []planning.Interval{{Start: clock(19, 0), End: clock(21, 0)}}, Days: 2, Duration: 2 * time.Hour}

	list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 6000, Workers: 1}, 2)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Len(t, list[1].Schedule.Interviews, 4)
	require.NotEmpty(t, list[1].Elsewhere)
}

// With a few moves each, another schedule is often better than the first
// found: the best comes first all the same.
func TestTheFirstIsTheBestOfAll(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{}
	for h := range 4 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h))})
	}

	for c := range 24 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		for h := range 4 {
			if (c+h)%3 > 0 {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
			}
		}
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}}, Days: 4, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinEndTimes, planning.MinRecruiterIdleSpread},
	}

	for seed := range uint64(20) {
		list, err := planning.Differents(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1}, 3)
		require.NoError(t, err)

		for _, d := range list[1:] {
			for i, sc := range d.Schedule.Scores {
				best := list[0].Schedule.Scores[i].Value
				if sc.Objective.Maximised() {
					require.LessOrEqual(t, sc.Value, best, "seed %d, %s", seed, sc.Objective)
				} else {
					require.GreaterOrEqual(t, sc.Value, best, "seed %d, %s", seed, sc.Objective)
				}

				if sc.Value != best {
					break
				}
			}
		}
	}
}
