package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// duoForum is a morning of a forum where every meeting is optional. Anne
// asks to meet Rose and Sam together, then Victor; Bruno only asks for
// Rose. Rose and Sam are there from 9 to 10, Victor from 10 to 11: whoever
// meets Rose at 9 shuts the other out of her.
func duoForum() *planning.Problem {
	morning := func(from int) []planning.Interval {
		return []planning.Interval{{Start: clock(from, 0), End: clock(from+1, 0)}}
	}

	return &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Rose", Availability: morning(9)},
			{Name: "Sam", Availability: morning(9)},
			{Name: "Victor", Availability: morning(10)},
		},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Optional: true},
			{Candidate: 0, Recruiter: 2, Optional: true},
			{Candidate: 1, Recruiter: 0, Optional: true},
		},
	}
}

// duoOptions is the morning of duoForum, with these objectives.
func duoOptions(objectives ...planning.Objective) planning.Options {
	return planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
		Duration:   time.Hour,
		Objectives: objectives,
	}
}

// fairScores returns the scores of MaxFairShare, as share: candidates.
func fairScores(s *planning.Schedule) []string {
	var out []string

	for _, sc := range s.Scores {
		if sc.Objective == planning.MaxFairShare {
			out = append(out, fmt.Sprintf("%d/%d: %d", sc.Held, sc.Asked, sc.Value))
		}
	}

	return out
}

// The meetings first, Anne gets her three and Bruno nothing; the fair share
// first, Bruno gets Rose and Anne Victor alone: two meetings rather than
// three, but nobody is left with nothing. The shares a candidate may get
// short of all are counted one by one, the least first: 0, 1/3 and 2/3 for
// Anne, who asks for three meetings, 0 for Bruno, who asks for one.
func TestTheFairShareServesTheWorstServedFirst(t *testing.T) {
	t.Parallel()

	s := searchPeriod(t, duoForum(), duoOptions(planning.MaxMeetings, planning.MaxFairShare))
	require.Equal(t, 3, scoreOf(t, s, planning.MaxMeetings))
	require.Equal(t, []string{"0/1: 1", "1/3: 0", "2/3: 0"}, fairScores(s), "Bruno has nothing")

	s = searchPeriod(t, duoForum(), duoOptions(planning.MaxFairShare, planning.MaxMeetings))
	require.Equal(t, 2, scoreOf(t, s, planning.MaxMeetings))
	require.Equal(t, []string{"0/1: 0", "1/3: 1", "2/3: 0"}, fairScores(s), "Anne a third, Bruno all")

	// Nobody with nothing is proven: no schedule has fewer than none. That
	// Anne cannot get more than a third, with Rose taken, is beyond the
	// bounds of the search, which have nothing better than nought.
	require.True(t, s.Scores[0].Proven)
	require.False(t, s.Scores[1].Proven)

	met := map[int][]int{}
	for _, iv := range s.Interviews {
		met[iv.Candidate] = append(met[iv.Candidate], iv.Recruiters...)
	}

	require.Equal(t, map[int][]int{0: {2}, 1: {0}}, met, "Anne meets Victor, Bruno Rose")
}

// The share counts the meetings as MaxMeetings does: a team, or a choice,
// is one meeting, and so is a guest. Zoé asks for three: the team of Ana
// and Ben, one of Cléo and Dan, and a guest, Eve, in an interview with
// Cléo or Dan; she may get 0, 1/3 or 2/3 of them short of all.
func TestTheFairShareCountsTheMeetings(t *testing.T) {
	t.Parallel()

	free := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Ana", Availability: free}, {Name: "Ben", Availability: free}, {Name: "Cléo", Availability: free},
			{Name: "Dan", Availability: free}, {Name: "Eve", Availability: []planning.Interval{}},
		},
		Candidates: []planning.Candidate{{Name: "Zoé"}},
		Teams:      [][]int{{0, 1}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Team: 1},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Team: 1},
			{Candidate: 0, Recruiter: 2, Meeting: 2, Choice: 1},
			{Candidate: 0, Recruiter: 3, Meeting: 2, Choice: 1},
			{Candidate: 0, Recruiter: 4, Meeting: 2, Optional: true},
		},
	}
	o := planning.Options{Day: free, Duration: time.Hour, Objectives: []planning.Objective{planning.MaxFairShare, planning.MaxMeetings}}

	s := searchPeriod(t, p, o)
	require.Equal(t, []string{"0/1: 0", "1/3: 0", "2/3: 1"}, fairScores(s), "Eve is away: the team and the choice, two of three")
	require.Equal(t, 2, scoreOf(t, s, planning.MaxMeetings))

	p.Recruiters[4].Availability = free
	s = searchPeriod(t, p, o)
	require.Equal(t, []string{"0/1: 0", "1/3: 0", "2/3: 0"}, fairScores(s), "all three")
}

// Only the optional meetings make the shares differ: without one, every
// candidate gets all they asked for or nothing, which the candidates
// served count already, and that is said.
func TestAFairShareWithNothingToShareIsADoubt(t *testing.T) {
	t.Parallel()

	p := duoForum()
	o := duoOptions(planning.MaxFairShare, planning.MaxMeetings)
	require.Empty(t, p.Doubts(o))

	for i := range p.Requests {
		p.Requests[i].Optional = false
	}

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Equal(t, `objectives: "fair-share" and no optional meeting: every candidate gets all they asked for or `+
		`nothing, so it only counts the candidates served, as "complete-candidates" does — it shares out the `+
		`optional meetings: guests, optional meetings with a team, the meetings of a forum where nobody needs `+
		`any one of them`, doubts[0].String())

	require.Empty(t, p.Doubts(duoOptions(planning.MaxMeetings)), "not without it")

	// A team the candidate needs, its manager required and the others
	// optional, is one meeting asked for, whoever comes: nothing to share
	// out either, though some of its members are optional.
	team := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})
	fair := planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxFairShare, planning.MaxMeetings, planning.MaxTeamMembers}}
	require.NoError(t, team.Validate(fair))

	doubts = team.Doubts(fair)
	require.Len(t, doubts, 1)
	require.Contains(t, doubts[0].String(), `"fair-share" and no optional meeting`)
}

// A candidate kept as they are, from a schedule to start from, keeps their
// share: it counts in the scores, and changes nothing the search chooses.
// Anne's meeting with Rose and Sam is fixed: Bruno can have nothing, and
// Anne, whose interviews are all kept as they are, is not planned again:
// two of her three.
func TestAFixedCandidateKeepsTheirShare(t *testing.T) {
	t.Parallel()

	p := duoForum()
	o := duoOptions(planning.MaxFairShare, planning.MaxMeetings)
	start := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0, 1}, Start: clock(9, 0), End: clock(10, 0), Fixed: true,
	}}}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500, Start: start})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []string{"0/1: 1", "1/3: 0", "2/3: 1"}, fairScores(s), "Bruno nothing, Anne two of three")
}

// The search against every schedule there is, on small random problems
// with guests (see TestGuestsAgainstBruteForce), the fair share among the
// objectives at a random place, often first: whatever comes before it, the
// shares must be those of the best schedule, level by level.
func TestFairShareAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomGuests(rand.New(rand.NewPCG(seed, 59)))

			rnd := rand.New(rand.NewPCG(seed, 61))
			o.Objectives = slices.DeleteFunc(slices.Clone(o.Objectives), func(obj planning.Objective) bool {
				return obj == planning.MaxFairShare
			})
			at := 0
			if rnd.IntN(2) == 0 {
				at = rnd.IntN(len(o.Objectives) + 1)
			}

			o.Objectives = slices.Insert(o.Objectives, at, planning.MaxFairShare)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			best := bestSchedule(t, p, o)
			if best.values == nil { // no schedule holds the required candidates
				require.ErrorContains(t, err, "required, and left out of the schedule", "seed %d", seed)

				return
			}

			require.NoError(t, err, "seed %d", seed)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, objectives %v, problem %+v", seed, o.Objectives, p)
		})
	}
}

// The same against the problems with teams (see TestTeamsAgainstBruteForce),
// the meeting with the team optional for some candidates: a team is one
// meeting, held whoever comes, and the share counts it so.
func TestFairShareOfTeamsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomTeam(rand.New(rand.NewPCG(seed, 47)))

			rnd := rand.New(rand.NewPCG(seed, 71))
			optional := make([]bool, len(p.Candidates))

			for c := range optional {
				optional[c] = rnd.IntN(2) == 0
			}

			for i := range p.Requests {
				if r := &p.Requests[i]; r.Team > 0 {
					r.OptionalMeeting = optional[r.Candidate]
				}
			}

			o.Objectives = slices.Insert(slices.Clone(o.Objectives), rnd.IntN(len(o.Objectives)+1), planning.MaxFairShare)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}

// The shares are in lowest terms: two of four is a half, as one of two is,
// and the two candidates who have it are counted together. A choice is
// one meeting in each meeting it is made in, whatever its number, and a
// candidate who asks for nothing has no share at all.
func TestTheSharesAreCountedTogether(t *testing.T) {
	t.Parallel()

	free := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Ana", Availability: free}, {Name: "Ben", Availability: free},
			{Name: "Cléo", Availability: free}, {Name: "Dan", Availability: free},
		},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carl"}},
		Requests: []planning.Request{
			// Anne asks for two meetings, each one of two recruiters, both
			// choices numbered one.
			{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1, Optional: true},
			{Candidate: 0, Recruiter: 2, Meeting: 2, Choice: 1, Optional: true},
			{Candidate: 0, Recruiter: 3, Meeting: 2, Choice: 1, Optional: true},
			// Bruno asks for four.
			{Candidate: 1, Recruiter: 0, Optional: true},
			{Candidate: 1, Recruiter: 1, Optional: true},
			{Candidate: 1, Recruiter: 2, Optional: true},
			{Candidate: 1, Recruiter: 3, Optional: true},
		},
	}
	o := planning.Options{Day: free, Duration: time.Hour, Objectives: []planning.Objective{planning.MaxFairShare}}

	at := func(c, r int, h int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{p.Requests[r].Recruiter}, Requests: []int{r}, Start: clock(h, 0), End: clock(h+1, 0)}
	}

	s := &planning.Schedule{
		Interviews:  []planning.Interview{at(0, 0, 9), at(1, 5, 10), at(1, 6, 11)},
		Unscheduled: []int{1, 2, 3, 4, 7},
	}
	require.NoError(t, planning.Check(p, o, s))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)

	got := map[string]int{}
	for _, sc := range scores {
		got[fmt.Sprintf("%d/%d", sc.Held, sc.Asked)] = sc.Value
	}

	require.Equal(t, map[string]int{"0/1": 0, "1/4": 0, "1/2": 2, "3/4": 0}, got,
		"Anne one of two, Bruno two of four; Carl, who asks for nothing, nowhere")
}
