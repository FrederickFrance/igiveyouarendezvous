package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Bolt came for one meeting and has none: an interview with Bolt takes one
// off the shortfall, one with Acme, who asked for nothing, does not. That is
// what sends a candidate to Bolt rather than to Acme when both would do.
func TestAPlacementTowardsAMinimumCounts(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme"}, {Name: "Bolt", MinMeetings: 1}},
		Candidates: []Candidate{{Name: "Ada"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1}},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MinShortfall, MaxCompleteCandidates},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	at := s.alone

	if at == nil { // no scores and a minimum only: the options by hand
		at = make([]int, len(p.Requests))
		for o, opt := range s.in.options {
			if len(opt.requests) == 1 {
				at[opt.requests[0]] = o
			}
		}
	}

	acme := s.then(node{}, at[0], s.in.options[at[0]].starts[0])
	bolt := s.then(node{}, at[1], s.in.options[at[1]].starts[0])

	require.Zero(t, s.choiceValue(s.crit[0], 0, &acme))
	require.Equal(t, -1, s.choiceValue(s.crit[0], 0, &bolt))
}

// A retiming lets go of an interview before it puts it elsewhere: with its
// recruiter at their most, the time freed and the meeting with it, the
// interview fits at another time.
func TestAnInterviewLetGoOfFitsAgain(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 2}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxMeetings},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	ada, ben := s.optionsOf[0][0], s.optionsOf[1][0]
	starts := s.in.options[ada].starts

	s.set(0, []placed{{ada, starts[0]}})
	s.set(1, []placed{{ben, starts[2]}})
	require.False(t, s.free(ada, starts[1]), "Acme at their most")

	s.hold(0, placed{ada, starts[0]}, false)
	require.True(t, s.free(ada, starts[1]), "Ada's meeting let go of with her time")
	s.hold(0, placed{ada, starts[1]}, true)
	require.Equal(t, []int{2}, s.withMeetings)
}
