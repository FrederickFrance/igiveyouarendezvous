package planning_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// loadProofs returns, for each recruiter from the most loaded, whether the
// load is proven the lightest there is.
func loadProofs(scores []planning.Score) []bool {
	var out []bool

	for _, sc := range scores {
		if sc.Objective == planning.MinRecruiterLoad {
			out = append(out, sc.Proven)
		}
	}

	return out
}

// loadsOf searches p for the objectives and returns the schedule, which
// holds together.
func loadsOf(t *testing.T, p *planning.Problem, o planning.Options, objectives ...planning.Objective) *planning.Schedule {
	t.Helper()

	o.Objectives = objectives
	require.NoError(t, p.Validate(o))

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 2000, Workers: 1})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	return s
}

// hourly is a morning from nine to one, an interview an hour.
func hourly() planning.Options {
	return planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(13, 0)}}, Duration: time.Hour}
}

// Sam and Tom, and four candidates: three for either of them, Eve for Sam.
// Once the four are met, Sam has Eve's hour whatever happens and three
// hours are left to share: two hours each is the lightest there is, and the
// schedule that reaches it is proven, recruiter by recruiter. The bound
// holds for the schedules that hold the four, and is told to nobody as a
// bound of the load.
func TestTheLoadIsProvenWhenTheWorkIsSharedAsEvenlyAsCanBe(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Eve"}},
		Requests:   slices.Concat(either(0, 0, 1), either(1, 0, 1), either(2, 0, 1), []planning.Request{{Candidate: 3, Recruiter: 0}}),
	}

	s := loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 120}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
	require.True(t, s.Proven())

	for _, sc := range s.Scores[1:] {
		require.Zero(t, sc.Bound, "the bound of a load is no bound for every schedule")
	}

	// After the candidates served, who are all served: the same.
	s = loadsOf(t, p, hourly(), planning.MaxCompleteCandidates, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 120}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	// Eve for Tom as well: Sam with two of them and Tom with three is the
	// best there is, five hours for two.
	p.Requests = append(p.Requests, planning.Request{Candidate: 3, Recruiter: 1})
	s = loadsOf(t, p, planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(14, 0)}}, Duration: time.Hour},
		planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{180, 120}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	// First, the load holds nothing: nothing lighter, and it is proven.
	s = loadsOf(t, p, hourly(), planning.MinRecruiterLoad, planning.MaxMeetings)
	require.Empty(t, s.Interviews)
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// The bound shares the work by slots, and no schedule cuts an interview in
// two: Anne's two hours with Sam or with Tom are one hour each for the
// bound and two hours for one of them in every schedule. The load is the
// best there is, and it is not proven.
func TestAnInterviewThatCannotBeCutIsNotProven(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}},
		Requests:   either(0, 0, 1),
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Duration: 2 * time.Hour, Step: time.Hour}

	s := loadsOf(t, p, o, planning.MaxMeetings, planning.MinRecruiterLoad)
	require.True(t, s.Scores[0].Proven)
	require.Equal(t, []int{120, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{false, false}, loadProofs(s.Scores), "one hour each is what no schedule does")

	// On a grid of two hours, the interview is one slot, and whole.
	o.Step = 2 * time.Hour
	s = loadsOf(t, p, o, planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// The work nobody else can do is what every plan of the candidate takes of
// the recruiter. A guest comes when the meetings come first, and stays at
// home when the candidates served do: an hour each, then an hour for Sam
// alone, and both proven. Met jointly, Sam's half-hour would last Tom's
// hour: apart, it is half an hour, and proven so.
func TestTheLoadNobodyElseCanTakeIsCountedToTheRecruiter(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1, Optional: true}},
	}

	s := loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 60}, recruiterLoads(t, s.Scores), "the guest comes")
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	s = loadsOf(t, p, hourly(), planning.MaxCompleteCandidates, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 0}, recruiterLoads(t, s.Scores), "the guest stays at home")
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	p = &planning.Problem{
		Recruiters:  []planning.Recruiter{{Name: "Sam", Duration: 30 * time.Minute}, {Name: "Tom", Duration: time.Hour}},
		Candidates:  []planning.Candidate{{Name: "Anne"}},
		Requests:    []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 0, Recruiter: 1}},
		JointGroups: [][]int{{0, 1}},
	}

	s = loadsOf(t, p, planning.Options{Day: hourly().Day}, planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 30}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
	require.Len(t, s.Interviews, 2, "apart")

	// Anne meets Sam, then Sam or Tom in a meeting of its own: Sam's hour
	// is his, and the second is one of the two's, not two more of them.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}},
		Requests:   slices.Concat([]planning.Request{{Candidate: 0, Recruiter: 0}}, either(0, 0, 1)),
	}

	s = loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 60}, recruiterLoads(t, s.Scores), "the second with Tom")
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// A whole jury is one way to hold a choice, and Tom alone the other: the
// bound takes the hour of each candidate to whoever among the three is the
// least loaded, a slot at a time, where the schedule must send a whole jury
// or Tom. The two most loaded are proven, and the third is not: the hour
// Uma spends beside Sam is in no bound.
func TestAChoiceBetweenAJuryAndARecruiterIsBoundByTheLighter(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, With: []int{2}, Meeting: 1, Choice: 1},
			planning.Request{Candidate: c, Recruiter: 1, Meeting: 1, Choice: 1})
	}

	s := loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 60, 60}, recruiterLoads(t, s.Scores), "one to the jury, one to Tom")
	require.Equal(t, []bool{true, true, false}, loadProofs(s.Scores))

	// Two juries to choose from, Sam with Uma or Tom with Val: whichever is
	// held takes two of the four for the hour, and one candidate to each
	// jury is an hour for everybody, proven down to the last.
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Val"})
	for r := range p.Requests {
		if p.Requests[r].Recruiter == 1 {
			p.Requests[r].With = []int{3}
		}
	}

	s = loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{60, 60, 60, 60}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true, true, true}, loadProofs(s.Scores))
}

// A team met by any one of its members sends one of them: two candidates,
// two members, an hour each, proven.
func TestATeamMetByAnyMemberSharesItsMeetings(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Uma"}, {Name: "Val"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Teams:      [][]int{{0, 1}},
	}

	for c := range p.Candidates {
		for h := range p.Recruiters {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Meeting: 1, Team: 1, Optional: true})
		}
	}

	s := loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, 2, s.Scores[0].Value)
	require.Equal(t, []int{60, 60}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// A recruiter who receives three candidates at once spends, for four of
// them, two sittings at least: two hours, and not four. Solo, who receives
// one at a time, has an hour for each.
func TestTheSittingsAreBoundByTheirSeats(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 3}, {Name: "Solo"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}},
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	s := loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 1}, planning.Request{Candidate: 1, Recruiter: 1})
	s = loadsOf(t, p, hourly(), planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 120}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// The bound rests on what the objectives before the load hold. When the
// recruiters' hours cut the candidates served short, two of three, the
// count is proven and says nothing of which two: nothing is known of the
// load, which is not proven. Nor is it when the meetings are cut short.
// A candidate the schedule is no answer without is held for sure, whatever
// the order.
func TestTheLoadIsBoundByWhatIsHeldForSure(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour}

	s := loadsOf(t, p, o, planning.MaxCompleteCandidates, planning.MinRecruiterLoad)
	require.Equal(t, 2, s.Scores[0].Value)
	require.True(t, s.Scores[0].Proven, "two hours hold two candidates")
	require.Equal(t, []int{120, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{false, false}, loadProofs(s.Scores), "which two is not known")

	s = loadsOf(t, p, o, planning.MaxMeetings, planning.MinRecruiterLoad)
	require.Equal(t, 2, s.Scores[0].Value)
	require.True(t, s.Scores[0].Proven, "two hours hold two meetings")
	require.Equal(t, []bool{false, false}, loadProofs(s.Scores))

	// Two candidates: both are served, and Sam has their two hours.
	p.Candidates, p.Requests = p.Candidates[:2], p.Requests[:2]
	s = loadsOf(t, p, o, planning.MaxCompleteCandidates, planning.MinRecruiterLoad)
	require.Equal(t, []int{120, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	// Anne is required, and Bruno is not: first, the load keeps him at
	// home, and Sam's hour with Anne is the lightest there is.
	p.Candidates[0].Required = true
	s = loadsOf(t, p, o, planning.MinRecruiterLoad, planning.MaxMeetings)
	require.Len(t, s.Interviews, 1)
	require.Equal(t, []int{60, 0}, recruiterLoads(t, s.Scores))
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))
}

// The interviews kept from a schedule to start from count as they are, to
// the minute: Sam has Anne's hour, announced five minutes off the grid, so
// it takes two slots and counts for one hour. Bruno's hour with either
// goes to Tom, and an hour each is proven.
func TestTheLoadOfTheInterviewsKeptIsCountedAsItIs(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests:   slices.Concat([]planning.Request{{Candidate: 0, Recruiter: 0}}, either(1, 0, 1)),
	}
	o := hourly()
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterLoad}

	kept := planning.Interview{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 5), End: clock(10, 5), Fixed: true,
	}

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{
		Seed: 1, Iterations: 2000, Workers: 1, Start: &planning.Schedule{Interviews: []planning.Interview{kept}},
	})
	require.NoError(t, err)
	require.Contains(t, s.Interviews, kept)
	require.Equal(t, 2, s.Scores[0].Value)
	require.Equal(t, []int{60, 60}, recruiterLoads(t, s.Scores), "Bruno with Tom")
	require.Equal(t, []bool{true, true}, loadProofs(s.Scores))

	// A sitting kept has its free seats: Koro receives three at once, Anne
	// is announced at nine, and Bruno and Carla join her. The hour kept is
	// the whole of Koro's load, and not an hour more for the two of them.
	p = &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Koro", Capacity: 3}},
		Candidates: []planning.Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
	}
	kept = planning.Interview{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true}

	s, err = planning.Search(context.Background(), p, o, planning.SearchOptions{
		Seed: 1, Iterations: 2000, Workers: 1, Start: &planning.Schedule{Interviews: []planning.Interview{kept}},
	})
	require.NoError(t, err)
	require.Contains(t, s.Interviews, kept)
	require.Equal(t, 3, s.Scores[0].Value)
	require.Equal(t, []int{60}, recruiterLoads(t, s.Scores), "one sitting")
	require.Equal(t, []bool{true}, loadProofs(s.Scores))
}
