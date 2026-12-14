package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// recruiterLoads returns the scores of MinRecruiterLoad, in minutes, the
// most loaded recruiter first, after checking that they come in that order.
func recruiterLoads(t *testing.T, scores []planning.Score) []int {
	t.Helper()

	var out []int

	for _, sc := range scores {
		if sc.Objective == planning.MinRecruiterLoad {
			require.Equal(t, len(out)+1, sc.Rank, "the ranks, from the most loaded")
			out = append(out, sc.Value)
		}
	}

	require.True(t, slices.IsSortedFunc(out, func(a, b int) int { return b - a }), "the most loaded first: %v", out)

	return out
}

// either is the requests of candidate c for one of the recruiters,
// whichever suits the schedule (see planning.Request.Choice).
func either(c int, recruiters ...int) []planning.Request {
	out := make([]planning.Request, len(recruiters))
	for i, h := range recruiters {
		out[i] = planning.Request{Candidate: c, Recruiter: h, Meeting: 1, Choice: 1}
	}

	return out
}

// Sam and Tom are there four hours, an interview an hour. Anne, Bruno and
// Carla ask for either of them, and Eve for Sam: the four are met whoever
// the three go to, and Sam may hold them all. The load sends one of the
// three to Sam and two to Tom: two hours each.
func TestTheRecruiterLoadSharesTheWorkOut(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Eve"}},
		Requests: slices.Concat(either(0, 0, 1), either(1, 0, 1), either(2, 0, 1),
			[]planning.Request{{Candidate: 3, Recruiter: 0}}),
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterLoad},
	}
	require.Empty(t, p.Doubts(o))

	for seed := range uint64(6) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 2000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 4, s.Scores[0].Value, "seed %d", seed)
		require.Equal(t, []int{120, 120}, recruiterLoads(t, s.Scores), "seed %d: two hours each", seed)

		sam := 0

		for _, iv := range s.Interviews {
			if slices.Contains(iv.Recruiters, 0) {
				sam++
			}
		}

		require.Equal(t, 2, sam, "seed %d: Eve and one of the three", seed)
	}
}

// The most loaded first, then the next: Anne, Bruno and Carla ask for Sam,
// whose three hours nothing lightens, and Dan and Eve for Tom or Uma. Both
// with Tom, the most loaded recruiter is none the worse; the load looks
// below Sam, and gives Tom and Uma an hour each.
func TestTheRecruiterLoadSharesOutBelowTheMostLoaded(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}, {Name: "Eve"}},
		Requests: slices.Concat([]planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
			either(3, 1, 2), either(4, 1, 2)),
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}},
		Duration:   time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MinRecruiterLoad},
	}

	for seed := range uint64(6) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 2000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Equal(t, 5, s.Scores[0].Value, "seed %d", seed)
		require.Equal(t, []int{180, 60, 60}, recruiterLoads(t, s.Scores), "seed %d: Sam three hours, Tom and Uma one each", seed)
	}
}

// The load of a recruiter is the time their interviews take. Rose hears
// Anne and Dan twenty minutes each; Sam hears Anne an hour, and Tom, a
// guest, sits through it; Koro receives Bruno and Carla at once, three
// quarters of an hour spent once; Vic hears Dan an hour and a half, and
// Will, of the jury, comes along. Interviews that overlap, which no
// schedule may hold, cover their time once all the same.
func TestTheRecruiterLoadCountsTheTimeInInterviews(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Rose", Duration: 20 * time.Minute}, {Name: "Sam"}, {Name: "Tom"},
			{Name: "Koro", Duration: 45 * time.Minute, Capacity: 3},
			{Name: "Vic", Duration: 90 * time.Minute}, {Name: "Will"},
		},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Meeting: 1},
			{Candidate: 0, Recruiter: 2, Meeting: 1, Optional: true},
			{Candidate: 1, Recruiter: 3},
			{Candidate: 2, Recruiter: 3},
			{Candidate: 3, Recruiter: 4, With: []int{5}},
			{Candidate: 3, Recruiter: 0},
		},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}},
		Duration:   time.Hour,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterLoad},
	}
	require.NoError(t, p.Validate(o))

	at := func(c int, recruiters, requests []int, start, end time.Duration) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: start, End: end}
	}

	s := &planning.Schedule{Interviews: []planning.Interview{
		at(0, []int{0}, []int{0}, clock(9, 0), clock(9, 20)),
		at(0, []int{1, 2}, []int{1, 2}, clock(9, 30), clock(10, 30)),
		at(1, []int{3}, []int{3}, clock(9, 0), clock(9, 45)),
		at(2, []int{3}, []int{4}, clock(9, 0), clock(9, 45)),
		at(3, []int{4, 5}, []int{5}, clock(10, 0), clock(11, 30)),
		at(3, []int{0}, []int{6}, clock(11, 40), clock(12, 0)),
	}}
	require.NoError(t, planning.Check(p, o, s))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Len(t, scores, 1+len(p.Recruiters), "one score for each recruiter")
	require.Equal(t, []int{90, 90, 60, 60, 45, 40}, recruiterLoads(t, scores),
		"Vic and Will, Sam and Tom, Koro's sitting once, Rose's two interviews")

	for _, sc := range scores[1:] {
		require.Zero(t, sc.Bound)
		require.False(t, sc.Proven)
	}

	// Sam from nine to ten as well, half an hour of it with Anne already.
	s.Interviews = append(s.Interviews, at(1, []int{1}, nil, clock(9, 0), clock(10, 0)))

	scores, err = planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, []int{90, 90, 90, 60, 45, 40}, recruiterLoads(t, scores), "Sam from nine to half past ten")

	// Nobody in interview: nothing lighter, and it is proven.
	scores, err = planning.Evaluate(p, planning.Options{Day: o.Day, Duration: o.Duration, Objectives: o.Objectives[1:]}, &planning.Schedule{})
	require.NoError(t, err)
	require.Equal(t, []int{0, 0, 0, 0, 0, 0}, recruiterLoads(t, scores))
}

// Every interview is a load: listed before whatever holds the meetings,
// the load keeps them all away, and -check says so.
func TestARecruiterLoadBeforeTheMeetingsIsADoubt(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests:   slices.Concat(either(0, 0, 1), []planning.Request{{Candidate: 1, Recruiter: 0}, {Candidate: 1, Recruiter: 1, Optional: true}}),
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}

	about := func(objectives ...planning.Objective) []planning.Doubt {
		o.Objectives = objectives

		return slices.DeleteFunc(p.Doubts(o), func(d planning.Doubt) bool { return !strings.Contains(d.Text, `"recruiter-load"`) })
	}

	doubts := about(planning.MinRecruiterLoad, planning.MaxMeetings)
	require.Len(t, doubts, 1)
	require.Equal(t, "objectives", doubts[0].About)
	require.Equal(t, `"recruiter-load" before every objective that holds the meetings: no schedule does better on it than `+
		`the one that holds nothing, so nothing is held — list it after "complete-candidates" or "meetings"`,
		doubts[0].Text)

	require.Len(t, about(planning.MinRecruiterLoad), 1, "alone")
	require.Len(t, about(planning.MinCandidateWait, planning.MinRecruiterLoad, planning.MaxCompleteCandidates), 1,
		"what comes before holds nothing")

	for _, first := range []planning.Objective{
		planning.MaxCompleteCandidates, planning.MaxMeetings, planning.MaxPriorities, planning.MaxFairShare,
	} {
		require.Empty(t, about(first, planning.MinRecruiterLoad), "after %v", first)
		require.Empty(t, about(first, planning.MinCandidateWait, planning.MinRecruiterLoad), "after %v, not right after", first)
	}

	// The recruiters' shares ask for Bruno, who meets Sam by name, and not
	// for Anne, who meets whichever of the two.
	doubts = about(planning.MaxRecruiterFairShare, planning.MinRecruiterLoad)
	require.Len(t, doubts, 1)
	require.Equal(t, `1 candidate (the first: Anne) asked for by nothing listed before "recruiter-load", which is at its best when `+
		`nothing is held: they are met only where it loses nothing — list "complete-candidates" or "meetings" before it`,
		doubts[0].Text)

	require.Empty(t, about(planning.MinCandidateWait, planning.MaxMeetings), "not among the objectives")
	require.Empty(t, about(), "the default order leaves it out")
	require.NotContains(t, planning.DefaultObjectives(), planning.MinRecruiterLoad)

	// First, it holds nothing; after the meetings, it holds them all.
	for seed := range uint64(3) {
		o.Objectives = []planning.Objective{planning.MinRecruiterLoad, planning.MaxMeetings}
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500})
		require.NoError(t, err)
		require.Empty(t, s.Interviews, "seed %d", seed)

		o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterLoad}
		s, err = planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500})
		require.NoError(t, err)
		require.Equal(t, 3, s.Scores[0].Value, "seed %d", seed)
		require.Equal(t, []int{120, 60}, recruiterLoads(t, s.Scores), "seed %d: Bruno with each, and Anne with either", seed)
	}
}

// recruiterLoadSearch searches p with the recruiters' load among the
// objectives at a random place, and compares the result with the best
// schedule there is: whatever comes before it, the loads must be those of
// the best, recruiter by recruiter from the most loaded.
func recruiterLoadSearch(t *testing.T, seed uint64, p *planning.Problem, o planning.Options) {
	t.Helper()

	rnd := rand.New(rand.NewPCG(seed, 83))
	o.Objectives = slices.DeleteFunc(slices.Clone(o.Objectives), func(obj planning.Objective) bool {
		return obj == planning.MinRecruiterLoad
	})

	// After the first objective most of the time, which is seldom one that
	// holds nothing: first, the lightest schedule is the empty one.
	at := 1 + rnd.IntN(len(o.Objectives))
	if rnd.IntN(8) == 0 {
		at = 0
	}

	o.Objectives = slices.Insert(o.Objectives, at, planning.MinRecruiterLoad)
	require.NoError(t, p.Validate(o), "seed %d", seed)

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
	recruiterLoads(t, s.Scores)

	requireBest(t, best, s.Scores, "seed %d, objectives %v, problem %+v", seed, o.Objectives, p)
}

// The search against every schedule there is, on small random problems
// where somebody chooses who does the work: with juries to choose from,
// some of two members (see TestGatherAgainstBruteForce), with guests and
// choices (see TestGuestsAgainstBruteForce), with teams any member of which
// may come (see TestTeamsAgainstBruteForce), with sittings of several
// candidates, whose time counts once (see TestSittingsAgainstBruteForce),
// and with an organisation, any delegate of which may hold its meetings
// (see TestOrganisationsAgainstBruteForce). What the search says is proven
// is the best there is (see requireBest): the bound of the load is no more
// than the load of any schedule, on every one of them.
func TestRecruiterLoadAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	// The juries take the exhaustive search longest: fewer of them, as in
	// the test they come from. So do the longest mornings of the teams,
	// cut to an hour and a half: three starts, where five take a minute.
	for _, family := range []struct {
		name  string
		seeds int
		draw  func(*rand.Rand) (*planning.Problem, planning.Options)
	}{
		{"juries", 10, randomJuries}, {"guests", 30, randomGuests}, {"teams", 30, randomTeam}, {"sittings", 30, randomSitting},
		{"organisations", 20, planning.RandomOrganisation},
	} {
		for seed := range planning.DeepSeeds(t, family.seeds) {
			t.Run(fmt.Sprint(family.name, " ", seed), func(t *testing.T) {
				t.Parallel()

				p, o := family.draw(rand.New(rand.NewPCG(seed, 61)))
				if family.name == "teams" {
					o.Day[0].End = min(o.Day[0].End, clock(10, 30))
				}

				recruiterLoadSearch(t, seed, p, o)
			})
		}
	}
}
