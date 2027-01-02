package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Elsewhere is at none of the times of all the schedules before, and not of
// the first alone.
func TestElsewhereIsFromAllThoseBefore(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Ada"}}, Candidates: []Candidate{{Name: "a"}}, Requests: []Request{{}}}
	o := Options{Day: []Interval{{9 * time.Hour, 12 * time.Hour}}, Duration: time.Hour}
	at := func(h time.Duration) *Schedule {
		return &Schedule{Interviews: []Interview{{Recruiters: []int{0}, Requests: []int{0}, Start: h * time.Hour, End: (h + 1) * time.Hour}}}
	}
	before := []Different{{Schedule: at(9)}, {Schedule: at(10)}}

	q, err := p.elsewhere(o, before, []int{0})
	require.NoError(t, err)
	require.Equal(t, []Interval{{11 * time.Hour, 12 * time.Hour}}, q.Candidates[0].Availability)

	require.Empty(t, received(p, before, at(10)))
	require.Equal(t, []int{0}, received(p, before, at(11)))

	all := []Different{before[0], before[1], {Schedule: at(11)}}
	q, err = p.elsewhere(o, all, []int{0})
	require.NoError(t, err)
	require.NotNil(t, q.Candidates[0].Availability, "never, and not the whole day")
	require.Empty(t, q.Candidates[0].Availability)

	movable, err := p.movable(o, all)
	require.NoError(t, err)
	require.Empty(t, movable)
}

// The proofs of the first schedule hold for another as long as it is worth
// the same: past the first objective where it is not, nothing is known.
func TestTheProofsOfAnotherSchedule(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Ada"}}, Candidates: []Candidate{{Name: "a"}}, Requests: []Request{{}}}
	o := Options{Day: []Interval{{9 * time.Hour, 12 * time.Hour}}, Duration: time.Hour, Objectives: []Objective{MaxMeetings, MinEndTimes, MinInterviews}}
	first := &Schedule{Scores: []Score{{Objective: MaxMeetings, Value: 1, Proven: true, Bound: 1}, {Objective: MinEndTimes, Value: 600, Proven: true}, {Objective: MinInterviews, Value: 1, Proven: true}}}
	s := &Schedule{Interviews: []Interview{{Recruiters: []int{0}, Requests: []int{0}, Start: 10 * time.Hour, End: 11 * time.Hour}}}

	scores := s.of(p, o, first).Scores
	require.Len(t, scores, 3)
	require.Equal(t, []bool{true, false, false}, []bool{scores[0].Proven, scores[1].Proven, scores[2].Proven})
	require.Equal(t, 1, scores[0].Bound)
}

// A schedule found after the first may be better: it comes first, and those
// that serve fewer than it are no choice any more.
func TestTheBestComesFirst(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Ada"}}, Candidates: []Candidate{{Name: "a"}, {Name: "b"}}, Requests: []Request{{}, {Candidate: 1}}}
	o := Options{Day: []Interval{{9 * time.Hour, 13 * time.Hour}}, Duration: time.Hour, Objectives: []Objective{MaxMeetings, MinEndTimes}}
	at := func(hours ...time.Duration) Different {
		s := &Schedule{}
		for c, h := range hours {
			s.Interviews = append(s.Interviews, Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: h * time.Hour, End: (h + 1) * time.Hour})
		}

		var err error
		s.Scores, err = Evaluate(p, o, s)
		require.NoError(t, err)

		return Different{Schedule: s, Elsewhere: []int{9}}
	}

	one, two, other := at(9), at(10, 9), at(11, 12)

	list := bestFirst(p, o, []Different{one, other, two})
	require.Len(t, list, 2)
	require.Equal(t, two.Schedule, list[0].Schedule)
	require.Empty(t, list[0].Elsewhere)
	require.Equal(t, other.Schedule, list[1].Schedule)
	require.Equal(t, []int{0, 1}, list[1].Elsewhere)

	list = bestFirst(p, o, []Different{two, other})
	require.Equal(t, []int{9}, list[1].Elsewhere, "in order already")
}

// Half an hour free is no time for an interview of an hour.
func TestWhoCanBeElsewhere(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Ada"}}, Candidates: []Candidate{{Name: "a"}}, Requests: []Request{{}}}
	o := Options{Day: []Interval{{9 * time.Hour, 12 * time.Hour}}, Duration: time.Hour}
	before := []Different{{Schedule: &Schedule{Interviews: []Interview{{Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour}}}}}

	for end, want := range map[time.Duration][]int{11*time.Hour + 30*time.Minute: nil, 12 * time.Hour: {0}} {
		p.Candidates[0].Availability = []Interval{{9 * time.Hour, 10 * time.Hour}, {11 * time.Hour, end}}

		who, err := p.movable(o, before)
		require.NoError(t, err)
		require.Equal(t, want, who)
	}
}

// Who is served counts wherever it is listed, and how many are received when
// nothing else says it.
func TestWhatServingAsWellIs(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Ada"}}, Candidates: []Candidate{{Name: "a"}, {Name: "b"}}, Requests: []Request{{}, {Candidate: 1}}}
	one := Interview{Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour}
	two := Interview{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: 11 * time.Hour, End: 12 * time.Hour}

	for _, objectives := range [][]Objective{{MaxMeetings}, {MinRecruiterBreaks, MaxMeetings}, {MinRecruiterBreaks}} {
		o := Options{Day: []Interval{{9 * time.Hour, 12 * time.Hour}}, Duration: time.Hour, Objectives: objectives}
		both, alone := &Schedule{Interviews: []Interview{one, two}}, &Schedule{Interviews: []Interview{one}}

		for _, s := range []*Schedule{both, alone} {
			var err error
			s.Scores, err = Evaluate(p, o, s)
			require.NoError(t, err)
		}

		require.False(t, servesAsWell(p, o, both, alone), objectives)
		require.True(t, servesAsWell(p, o, alone, both), objectives)
		require.True(t, servesAsWell(p, o, both, both), objectives)
	}
}
