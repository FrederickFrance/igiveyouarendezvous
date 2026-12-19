package planning

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// swapProblem is Ada and Ben, who each choose one of Acme and Bolt, with
// room for one meeting each: Ada would rather meet Bolt, Ben Acme.
func swapProblem(t *testing.T, benBolt time.Duration) *searcher {
	t.Helper()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 1}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 3}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 3, Duration: benBolt},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	require.True(t, s.swapping)

	return s
}

// Ada meets Acme at nine and Ben Bolt at ten: they exchange companies and
// times, and every recruiter's day, and every count, stays as it was.
func TestTwoCandidatesExchangeTheirChoices(t *testing.T) {
	t.Parallel()

	s := swapProblem(t, 0)
	nine, ten := s.in.options[s.alone[0]].starts[0], s.in.options[s.alone[3]].starts[1]
	ada, ben := placed{s.alone[0], nine}, placed{s.alone[3], ten}

	s.set(0, []placed{ada})
	s.set(1, []placed{ben})
	s.log = s.log[:0]

	busy := []bool{s.busy[0].has(nine), s.busy[1].has(ten)}

	require.True(t, s.swapBest(0, ada, 0))
	require.Equal(t, []placed{{s.alone[1], ten}}, s.plans[0], "Ada meets Bolt at ten")
	require.Equal(t, []placed{{s.alone[2], nine}}, s.plans[1], "Ben meets Acme at nine")
	require.Equal(t, []int{1, 1}, s.withMeetings)
	require.Equal(t, []bool{s.busy[0].has(nine), s.busy[1].has(ten)}, busy)

	s.undo()
	require.Equal(t, []placed{ada}, s.plans[0])
	require.Equal(t, []placed{ben}, s.plans[1])
}

// Ben's meeting with Bolt lasts two hours, Ada's would last one: Bolt's day
// would change, and the exchange is not made.
func TestAnExchangeKeepsTheLengths(t *testing.T) {
	t.Parallel()

	s := swapProblem(t, 2*time.Hour)
	nine, ten := s.in.options[s.alone[0]].starts[0], s.in.options[s.alone[3]].starts[1]
	ada, ben := placed{s.alone[0], nine}, placed{s.alone[3], ten}

	s.set(0, []placed{ada})
	s.set(1, []placed{ben})
	s.log = s.log[:0]

	require.False(t, s.swapBest(0, ada, 0))
	require.Equal(t, []placed{ada}, s.plans[0])
	require.Equal(t, []placed{ben}, s.plans[1])
	require.Empty(t, s.log)
}

// Ada holds Acme and would rather meet Bolt; Ben and Cleo hold Bolt, and Ben
// likes Acme more than Cleo does: the exchange goes to Ben, the better of
// the two.
func TestAnExchangeTakesTheBestPartner(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Acme", MaxMeetings: 1}, {Name: "Bolt", MaxMeetings: 2}},
		Candidates: []Candidate{{Name: "Ada"}, {Name: "Ben"}, {Name: "Cleo"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1, Score: 3}, {Candidate: 0, Recruiter: 1, Choice: 1, Score: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1, Score: 1}, {Candidate: 1, Recruiter: 1, Choice: 1, Score: 3},
			{Candidate: 2, Recruiter: 0, Choice: 1, Score: 2}, {Candidate: 2, Recruiter: 1, Choice: 1, Score: 3},
		},
	}
	o, err := p.withDefaults(Options{
		Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour,
		MaxGap: Gap{Duration: NoLimit}, Objectives: []Objective{MaxCompleteCandidates, MinPreferences},
	})
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, 1)
	starts := s.in.options[s.alone[0]].starts
	ada := placed{s.alone[0], starts[0]}

	s.set(0, []placed{ada})
	s.set(1, []placed{{s.alone[3], starts[1]}})
	s.set(2, []placed{{s.alone[5], starts[2]}})
	s.log = s.log[:0]

	require.True(t, s.swapBest(0, ada, 0))
	require.Equal(t, []placed{{s.alone[2], starts[0]}}, s.plans[1], "Ben meets Acme")
	require.Equal(t, []placed{{s.alone[5], starts[2]}}, s.plans[2], "Cleo keeps Bolt")
}

// The search draws the exchanges, on a share of the moves of their own,
// on a problem with scores.
func TestTheSearchExchanges(t *testing.T) {
	t.Parallel()

	s := swapProblem(t, 0)
	starts := s.in.options[s.alone[0]].starts

	s.set(0, []placed{{s.alone[0], starts[0]}})
	s.set(1, []placed{{s.alone[3], starts[1]}})

	for range 100 {
		s.log = s.log[:0]
		s.drawnApart()
	}

	require.Positive(t, s.made[swapMove])
}
