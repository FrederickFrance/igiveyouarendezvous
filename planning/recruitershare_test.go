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

// recruiterScores returns the scores of MaxRecruiterFairShare, as share:
// recruiters.
func recruiterScores(scores []planning.Score) []string {
	var out []string

	for _, sc := range scores {
		if sc.Objective == planning.MaxRecruiterFairShare {
			out = append(out, fmt.Sprintf("%d/%d: %d", sc.Held, sc.Asked, sc.Value))
		}
	}

	return out
}

// Rose and Sam are there two hours, an interview each hour. Anne, Bruno
// and Carla ask for Rose, Dan for Sam, and Xavier for both together. Three
// candidates at most fit, whichever two of Rose's hours go: two of the
// three, and Dan, leave Rose and Sam both with half of what was asked of
// them; one of the three, Xavier and Dan, leave Rose with half and give Sam
// all. The candidates served see no difference; the recruiters' share
// takes Xavier.
func TestTheRecruiterFairShareSpreadsTheLossesOut(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{
			{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}, {Name: "Xavier"},
		},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0},
			{Candidate: 3, Recruiter: 1},
			{Candidate: 4, Recruiter: 0, Meeting: 1}, {Candidate: 4, Recruiter: 1, Meeting: 1},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxRecruiterFairShare},
	}

	for seed := range uint64(5) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 2000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 3, s.Scores[0].Value, "seed %d", seed)
		require.Equal(t, []string{"0/1: 0", "1/4: 0", "1/2: 1", "3/4: 0"}, recruiterScores(s.Scores), "seed %d: Rose half, Sam all", seed)
		require.True(t, slices.ContainsFunc(s.Interviews, func(iv planning.Interview) bool { return iv.Candidate == 4 }),
			"seed %d: Xavier served", seed)
	}
}

// What is asked of a recruiter is what names them: Anne asks for Rose, and
// for Sam as a guest; Bruno for Tom or Uma, a choice, asked of whichever
// comes; Carla for Vic's jury, which brings Will along, and for the team of
// Xia and Yann, asked of the team; Dan and Eve, delegates of Acme, share
// one meeting with Rose. Rose is asked for two, Sam and Vic for one, and
// nobody else for any. A meeting of the organisation held by both
// delegates, which Check refuses, still counts once: without Anne, Rose
// has half of what was asked of her.
func TestTheRecruiterFairShareCountsTheMeetingsAskedByName(t *testing.T) {
	t.Parallel()

	free := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Rose"}, {Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"},
			{Name: "Vic"}, {Name: "Will"}, {Name: "Xia"}, {Name: "Yann"},
		},
		Candidates: []planning.Candidate{
			{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}, {Name: "Eve"},
		},
		Teams: [][]int{{6, 7}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Optional: true},
			{Candidate: 1, Recruiter: 2, Meeting: 1, Choice: 1},
			{Candidate: 1, Recruiter: 3, Meeting: 1, Choice: 1},
			{Candidate: 2, Recruiter: 4, With: []int{5}},
			{Candidate: 3, Recruiter: 0, Shared: 1},
			{Candidate: 4, Recruiter: 0, Shared: 1},
			{Candidate: 2, Recruiter: 6, Meeting: 1, Team: 1},
			{Candidate: 2, Recruiter: 7, Meeting: 1, Team: 1},
		},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{3, 4}}},
	}
	o := planning.Options{Day: free, Duration: time.Hour, Objectives: []planning.Objective{planning.MaxRecruiterFairShare}}
	require.NoError(t, p.Validate(o))

	at := func(c int, recruiters, requests []int, h int) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: clock(h, 0), End: clock(h+1, 0)}
	}

	s := &planning.Schedule{
		Interviews: []planning.Interview{
			at(0, []int{0}, []int{0}, 9),
			at(1, []int{2}, []int{2}, 9),
			at(2, []int{4, 5}, []int{4}, 10),
			at(2, []int{6, 7}, []int{7, 8}, 11),
			at(3, []int{0}, []int{5}, 10),
		},
		Unscheduled: []int{1, 3, 6},
	}
	require.NoError(t, planning.Check(p, o, s))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, []string{"0/1: 1", "1/2: 0"}, recruiterScores(scores), "Sam none; Rose and Vic all; the others asked for nothing")
	require.Equal(t, 3, p.Sharing(planning.MaxRecruiterFairShare), "Rose, Sam and Vic")
	require.Equal(t, 5, p.Sharing(planning.MaxFairShare), "every candidate asks for something")
	require.Zero(t, p.Sharing(planning.MaxMeetings))

	// Eve holds the meeting of Acme with Rose too, and Anne is left out.
	s.Interviews = append(s.Interviews[1:], at(4, []int{0}, []int{6}, 11))
	s.Unscheduled = []int{0, 1, 3}
	require.ErrorContains(t, planning.Check(p, o, s), "held by")

	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, []string{"0/1: 1", "1/2: 1"}, recruiterScores(scores),
		"the meeting of Acme once: Rose half of what was asked of her, not all")
}

// With nothing asked of a recruiter by name, only choices, the recruiters'
// share counts nothing, and -check says so; one meeting asked by name is
// enough to share.
func TestARecruiterFairShareWithNothingAskedByNameIsADoubt(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []planning.Candidate{{Name: "Anne"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxRecruiterFairShare},
	}

	doubts := p.Doubts(o)
	require.Len(t, doubts, 1)
	require.Equal(t, "objectives", doubts[0].About)
	require.Equal(t, `"recruiter-fair-share" and no meeting asked of a recruiter by name: a choice or a team is asked of `+
		`whichever of them comes, and counts for nobody, so it counts nothing`, doubts[0].Text)

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1})
	require.Empty(t, p.Doubts(o))

	o.Objectives = o.Objectives[:1]
	p.Requests = p.Requests[:2]
	require.Empty(t, p.Doubts(o), "not among the objectives")
}

// recruiterShareSearch searches p with the recruiters' share among the
// objectives at a random place, often first, and compares the result with
// the best schedule there is: whatever comes before it, the shares must be
// those of the best, level by level.
func recruiterShareSearch(t *testing.T, seed uint64, p *planning.Problem, o planning.Options) {
	t.Helper()

	rnd := rand.New(rand.NewPCG(seed, 73))
	o.Objectives = slices.DeleteFunc(slices.Clone(o.Objectives), func(obj planning.Objective) bool {
		return obj == planning.MaxRecruiterFairShare
	})

	at := 0
	if rnd.IntN(2) == 0 {
		at = rnd.IntN(len(o.Objectives) + 1)
	}

	o.Objectives = slices.Insert(o.Objectives, at, planning.MaxRecruiterFairShare)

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
}

// The search against every schedule there is, on small random problems
// with guests (see TestGuestsAgainstBruteForce), with teams (see
// TestTeamsAgainstBruteForce) and with an organisation (see
// TestOrganisationsAgainstBruteForce).
func TestRecruiterFairShareAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("guests ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomGuests(rand.New(rand.NewPCG(seed, 59)))
			recruiterShareSearch(t, seed, p, o)
		})

		t.Run(fmt.Sprint("teams ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomTeam(rand.New(rand.NewPCG(seed, 47)))
			recruiterShareSearch(t, seed, p, o)
		})

		t.Run(fmt.Sprint("organisation ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := planning.RandomOrganisation(rand.New(rand.NewPCG(seed, 97)))
			recruiterShareSearch(t, seed, p, o)
		})
	}
}

// Anne and Bruno each ask to meet Victor, as guests of a forum; Anne is
// there only in the afternoon, Victor only in the morning: Victor gets half
// of what is asked of him at best, and does. His share is proven the best
// there is; the bound, which holds only while the shares before it are at
// theirs, stays out of the score.
func TestTheShareOfARecruiterWhoGetsAllTheyCanIsProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Victor", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}}},
		Candidates: []planning.Candidate{
			{Name: "Anne", Availability: []planning.Interval{{Start: clock(14, 0), End: clock(17, 0)}}},
			{Name: "Bruno"},
		},
		Requests: []planning.Request{{Candidate: 0, Recruiter: 0, Optional: true}, {Candidate: 1, Recruiter: 0, Optional: true}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxRecruiterFairShare},
	}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)

		var levels []string

		for _, sc := range s.Scores {
			levels = append(levels, fmt.Sprintf("%d/%d: %d", sc.Held, sc.Asked, sc.Value))
			require.True(t, sc.Proven, "seed %d, %d/%d", seed, sc.Held, sc.Asked)
			require.Zero(t, sc.Bound, "seed %d: a bound that holds only with the shares before it", seed)
		}

		require.Equal(t, []string{"0/1: 0", "1/2: 1"}, levels, "seed %d", seed)
	}
}

// Acme sends Anne and Bruno to meet Victor, as one meeting of the
// organisation that either of them may hold; Carl asks for Victor too, but is there only when Victor is
// not. Two meetings are asked of Victor — that of Acme once, whichever
// delegate holds it — and one can be held: his share is proven at a half.
func TestTheShareOfARecruiterCountsAMeetingOfAnOrganisationOnce(t *testing.T) {
	t.Parallel()

	morning := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Victor", Availability: morning}},
		Candidates: []planning.Candidate{
			{Name: "Anne"}, {Name: "Bruno"},
			{Name: "Carl", Availability: []planning.Interval{{Start: clock(14, 0), End: clock(17, 0)}}},
		},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1, Optional: true},
			{Candidate: 1, Recruiter: 0, Shared: 1, Optional: true},
			{Candidate: 2, Recruiter: 0, Optional: true},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxRecruiterFairShare},
	}

	for seed := range uint64(4) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1})
		require.NoError(t, err)

		half := false

		for _, sc := range s.Scores {
			require.True(t, sc.Proven, "seed %d, %d/%d: %d", seed, sc.Held, sc.Asked, sc.Value)

			if sc.Held == 1 && sc.Asked == 2 {
				half = true

				require.Equal(t, 1, sc.Value, "seed %d: Victor at a half", seed)
			}
		}

		require.True(t, half, "seed %d: the share of a half", seed)
	}
}

// Anne and Bruno ask for Rose, Chloé and David for Sam, at a forum of one
// room open two hours: two meetings are held in all. Each recruiter alone
// could hold both of theirs, so the share of each proves nothing; the room
// proves that one of them holding both leaves the other with none, and
// that each holding half is the evenest there is. With two rooms, all four
// are held. The meetings come next, as they would at a forum: alone, the
// shares of the recruiters leave a meeting to the search, which the
// placement of the candidates does not see.
func TestTheShareOfARecruiterInAForumOfOneRoomIsProven(t *testing.T) {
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

	for rooms, want := range map[int][]string{1: {"0/1: 0", "1/2: 2"}, 2: {"0/1: 0", "1/2: 0"}} {
		o := planning.Options{
			Day:        []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}},
			Duration:   time.Hour,
			Rooms:      rooms,
			Objectives: []planning.Objective{planning.MaxRecruiterFairShare, planning.MaxMeetings},
		}

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, want, recruiterScores(s.Scores), "%d rooms", rooms)

		for _, sc := range s.Scores {
			if sc.Objective != planning.MaxRecruiterFairShare {
				continue
			}

			require.True(t, sc.Proven, "%d rooms, %d/%d", rooms, sc.Held, sc.Asked)
			require.Zero(t, sc.Bound, "%d rooms: a bound that holds only with the shares before it", rooms)
		}
	}
}

// The recruiters' shares of a forum whose rooms are few are proven by the
// evenest sharing of the network of capacities, rooms counted: never
// wrongly (see randomRoomsForum).
func TestRecruiterFairShareInFewRoomsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomRoomsForum(rand.New(rand.NewPCG(seed, 107)))
			recruiterShareSearch(t, seed, p, o)
		})
	}
}

// Anne, there from nine to ten, is asked for by Rose and by Sam, there all
// morning. She meets one of them: one recruiter gets none of what was asked
// of them, which the time of Anne proves, though each alone could have her.
// When Rose and Sam may meet a candidate together, she meets both at once,
// an interview counting for each of them, and nobody is left with none.
func TestTheShareOfRecruitersSharingACandidateShortOfTimeIsProven(t *testing.T) {
	t.Parallel()

	for _, joint := range []bool{false, true} {
		p := &planning.Problem{
			Recruiters: []planning.Recruiter{{Name: "Rose"}, {Name: "Sam"}},
			Candidates: []planning.Candidate{{Name: "Anne", Availability: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}}},
			Requests: []planning.Request{
				{Candidate: 0, Recruiter: 0, Optional: true},
				{Candidate: 0, Recruiter: 1, Optional: true},
			},
		}
		want := []string{"0/1: 1"}

		if joint {
			p.JointGroups = [][]int{{0, 1}}
			want = []string{"0/1: 0"}
		}

		o := planning.Options{
			Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
			Duration:   time.Hour,
			Objectives: []planning.Objective{planning.MaxRecruiterFairShare, planning.MaxMeetings},
		}

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, want, recruiterScores(s.Scores), "joint %v", joint)

		for _, sc := range s.Scores {
			if sc.Objective == planning.MaxRecruiterFairShare {
				require.True(t, sc.Proven, "joint %v, %d/%d", joint, sc.Held, sc.Asked)
			}
		}
	}
}
