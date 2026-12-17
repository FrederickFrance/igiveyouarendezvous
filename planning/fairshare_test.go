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
			requireShareBounds(t, p, o, best, s.Scores, "seed %d, objectives %v, problem %+v", seed, o.Objectives, p)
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
			requireShareBounds(t, p, o, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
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

// Anne asks for Rose and for Victor, who never comes; Bruno for Sam alone,
// as guests of a forum. Anne gets half of what she asked at best, and does:
// her share is proven the best there is, as she got all she could alone.
// The bound, which holds only while the shares before it are at theirs,
// stays out of the score.
func TestTheShareOfACandidateWhoGetsAllTheyCanIsProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}, {Name: "Victor", Availability: []planning.Interval{}}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Optional: true},
			{Candidate: 0, Recruiter: 2, Optional: true},
			{Candidate: 1, Recruiter: 1, Optional: true},
		},
	}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, duoOptions(planning.MaxFairShare), planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, []string{"0/1: 0", "1/2: 1"}, fairScores(s), "seed %d", seed)

		for _, sc := range s.Scores {
			require.True(t, sc.Proven, "seed %d, %d/%d", seed, sc.Held, sc.Asked)
			require.Zero(t, sc.Bound, "seed %d: a bound that holds only with the shares before it", seed)
		}
	}
}

// Anne and Bruno ask for Rose, Chloé and David for Sam, at a forum of one
// room open two hours: two of them are met, whatever the schedule, and two
// are not. Each of them alone could be met, so the share of each proves
// nothing; the room, which serves two meetings in all, proves the two left
// out the fewest there can be. With two rooms, all four are met.
func TestTheShareOfAForumOfOneRoomIsProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Chloé"}, {Name: "David"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Optional: true},
			{Candidate: 1, Recruiter: 0, Optional: true},
			{Candidate: 2, Recruiter: 1, Optional: true},
			{Candidate: 3, Recruiter: 1, Optional: true},
		},
	}

	for rooms, want := range map[int]string{1: "0/1: 2", 2: "0/1: 0"} {
		o := planning.Options{
			Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
			Duration:   time.Hour,
			Rooms:      rooms,
			Objectives: []planning.Objective{planning.MaxFairShare},
		}

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, []string{want}, fairScores(s), "%d rooms", rooms)

		for _, sc := range s.Scores {
			require.True(t, sc.Proven, "%d rooms, %d/%d", rooms, sc.Held, sc.Asked)
			require.Zero(t, sc.Bound, "%d rooms: a bound that holds only with the shares before it", rooms)
		}
	}
}

// Anne, there from nine to ten, asks for Rose and for Sam; Bruno for Rose,
// at a forum from nine to eleven. Anne has the time for one meeting: half
// of hers, which she gets, and Bruno all of his. The network of capacities
// gives her as many meetings as her time holds, no fewer: her share and
// Bruno's are proven.
func TestTheShareOfACandidateShortOfTimeIsProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{
			{Name: "Anne", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}},
			{Name: "Bruno"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Optional: true},
			{Candidate: 0, Recruiter: 1, Optional: true},
			{Candidate: 1, Recruiter: 0, Optional: true},
		},
	}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, duoOptions(planning.MaxFairShare), planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, []string{"0/1: 0", "1/2: 1"}, fairScores(s), "seed %d", seed)

		for _, sc := range s.Scores {
			require.True(t, sc.Proven, "seed %d, %d/%d", seed, sc.Held, sc.Asked)
		}
	}
}

// Anne's meeting with Rose, at nine, is announced and kept as it is; Bruno
// and Chloé ask for Rose and for Sam. Everybody is met, and that is proven.
// When Anne also asked for Sam, she keeps half of hers, the same in every
// schedule, and that is proven too: a candidate whose plan is kept counts
// in no bound, as the search counts them apart.
func TestTheShareOfAForumWithAKeptMeetingIsProven(t *testing.T) {
	t.Parallel()

	for _, sam := range []bool{false, true} {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
			Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Chloé"}},
			Requests: []planning.Request{
				{Candidate: 0, Recruiter: 0, Optional: true},
				{Candidate: 1, Recruiter: 0, Optional: true},
				{Candidate: 2, Recruiter: 1, Optional: true},
			},
		}
		start := &planning.Schedule{
			Interviews: []planning.Interview{
				{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true},
			},
			Unscheduled: []int{1, 2},
		}
		want := []string{"0/1: 0"}

		if sam {
			p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1, Optional: true})
			start.Unscheduled = append(start.Unscheduled, 3)
			want = []string{"0/1: 0", "1/2: 1"}
		}

		for seed := range uint64(4) {
			s, err := planning.Search(t.Context(), p, duoOptions(planning.MaxFairShare),
				planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1, Start: start})
			require.NoError(t, err)
			require.Equal(t, want, fairScores(s), "Sam %v, seed %d", sam, seed)

			for _, sc := range s.Scores {
				require.True(t, sc.Proven, "Sam %v, seed %d, %d/%d", sam, seed, sc.Held, sc.Asked)
			}
		}
	}
}

// randomRoomsForum is a small forum where every meeting is optional, one
// or two rooms for a few people: the rooms, more than anyone's time, decide
// who gets what.
func randomRoomsForum(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{}

	for i := range 2 + rnd.IntN(2) {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + i))})
	}

	// Six requests at most: the exhaustive search goes through every
	// schedule, some eight choices a request, without a limit.
	for c := range 3 + rnd.IntN(2) {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})

		for _, h := range rnd.Perm(len(p.Recruiters))[:1+rnd.IntN(2)] {
			if len(p.Requests) < 6 {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Optional: true})
			}
		}
	}

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11+rnd.IntN(2), 0)}},
		Duration:   time.Hour,
		Rooms:      1 + rnd.IntN(2),
		Objectives: []planning.Objective{planning.MaxFairShare, planning.MaxMeetings},
	}

	return p, o
}

// The shares of a forum whose rooms are few are proven by the evenest
// sharing of the network of capacities, rooms counted: never wrongly.
func TestFairShareInFewRoomsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomRoomsForum(rand.New(rand.NewPCG(seed, 107)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			s, err := search(ctx, p, o)

			cancel()
			require.NoError(t, err, "seed %d", seed)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, problem %+v, options %+v", seed, p, o)
			requireShareBounds(t, p, o, best, s.Scores, "seed %d, problem %+v, options %+v", seed, p, o)
		})
	}
}
