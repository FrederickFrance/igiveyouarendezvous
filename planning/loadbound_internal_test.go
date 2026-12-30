package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// lightestByHand returns the loads, the most loaded first, of the best way
// to give the units of the tasks, one by one, each to one of the recruiters
// of its task: every way is tried.
func lightestByHand(load []int, unit int, tasks []loadTask) []int {
	var (
		best []int
		give func(t, left int)
	)

	give = func(t, left int) {
		switch {
		case t == len(tasks):
			sorted := slices.Clone(load)
			slices.SortFunc(sorted, func(a, b int) int { return b - a })

			if best == nil || slices.Compare(sorted, best) < 0 {
				best = sorted
			}
		case left == 0:
			next := 0
			if t+1 < len(tasks) {
				next = tasks[t+1].units
			}

			give(t+1, next)
		default:
			for _, h := range tasks[t].on {
				load[h] += unit
				give(t, left-1)
				load[h] -= unit
			}
		}
	}

	first := 0
	if len(tasks) > 0 {
		first = tasks[0].units
	}

	give(0, first)

	return best
}

// Sharing the units out by the paths that reduce the cost leaves the most
// loaded recruiter as light as can be, then the next, and so on: as every
// way of giving them, tried one by one, on small random cases where the
// recruiters start with loads of their own, off the grid for some.
func TestSharingOutIsTheLightestThereIs(t *testing.T) {
	t.Parallel()

	for seed := range uint64(400) {
		rnd := rand.New(rand.NewPCG(seed, 49))
		unit := []int{15, 30, 60}[rnd.IntN(3)]
		load := make([]int, 2+rnd.IntN(3))

		for h := range load {
			if rnd.IntN(2) == 0 {
				load[h] = rnd.IntN(4)*unit + rnd.IntN(2)*7
			}
		}

		var tasks []loadTask

		for range rnd.IntN(5) {
			on := rnd.Perm(len(load))[:1+rnd.IntN(len(load))]
			slices.Sort(on)

			tasks = append(tasks, loadTask{units: 1 + rnd.IntN(3), on: on, at: make([]int, len(on))})
		}

		want := lightestByHand(slices.Clone(load), unit, tasks)
		before := slices.Clone(load)

		shareOut(load, unit, tasks)

		// Each unit is somebody's, and the loads are what they were given.
		given := make([]int, len(load))

		for _, task := range tasks {
			total := 0

			for i, n := range task.at {
				require.GreaterOrEqual(t, n, 0, "seed %d", seed)

				total += n
				given[task.on[i]] += n * unit
			}

			require.Equal(t, task.units, total, "seed %d: every unit of %+v is given", seed, task)
		}

		for h := range load {
			require.Equal(t, before[h]+given[h], load[h], "seed %d, recruiter %d", seed, h)
		}

		slices.SortFunc(load, func(a, b int) int { return b - a })
		require.Equal(t, want, load, "seed %d: loads %v, tasks %+v", seed, before, tasks)
	}
}

// A unit goes to the least loaded recruiter it can reach, through the
// units given before: the second task has nobody but the first recruiter,
// who then hands the unit they had of the first task to the second
// recruiter.
func TestAUnitTakesThePlaceOfAnotherThatMovesOn(t *testing.T) {
	t.Parallel()

	load := []int{0, 0, 0}
	tasks := []loadTask{
		{units: 1, on: []int{0, 1}, at: make([]int, 2)},
		{units: 1, on: []int{0}, at: make([]int, 1)},
		{units: 1, on: []int{0, 2}, at: make([]int, 2)},
	}

	shareOut(load, 60, tasks)

	require.Equal(t, []int{60, 60, 60}, load)
	require.Equal(t, []int{0, 1}, tasks[0].at, "moved on to the second recruiter")
	require.Equal(t, []int{1}, tasks[1].at)
	require.Equal(t, []int{0, 1}, tasks[2].at, "the first recruiter has their hour already")

	// A recruiter loaded from the start is given less, and nothing at all
	// once the others cannot catch up.
	load = []int{90, 0}
	tasks = []loadTask{{units: 3, on: []int{0, 1}, at: make([]int, 2)}}

	shareOut(load, 30, tasks)
	require.Equal(t, []int{90, 90}, load)
	require.Equal(t, []int{0, 3}, tasks[0].at)

	// Without a task, the loads stay as they are.
	load = []int{45, 10}
	shareOut(load, 30, nil)
	require.Equal(t, []int{45, 10}, load)
}

// boundSearcher returns a searcher of p for the objectives, on a morning of
// hours from nine.
func boundSearcher(t *testing.T, p *Problem, hours int, objectives ...Objective) *searcher {
	t.Helper()

	in, err := newInstance(p, Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: time.Duration(9+hours) * time.Hour}},
		Duration:   time.Hour,
		Objectives: objectives,
	})
	require.NoError(t, err)

	s := newSearcher(in, 1)

	return s
}

// What the load is bound by is what the criteria before it hold when they
// are at their bounds. The meetings before it: every candidate with as many
// as they can have. The candidates served: each of them, unless the
// recruiters' hours cut the count short, which then says how many and not
// who. A candidate the schedule is no answer without: that one, whatever
// the order. What comes after the load holds nothing for it.
func TestWhatIsHeldBeforeTheLoad(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla", Priority: 2}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
	}

	held := func(hours int, objectives ...Objective) (bool, []bool) {
		s := boundSearcher(t, p, hours, objectives...)

		return s.heldBefore(s.bound, s.loadFrom)
	}

	most, sure := held(3, MaxMeetings, MinRecruiterLoad)
	require.True(t, most)
	require.Equal(t, []bool{false, false, false}, sure)

	most, sure = held(3, MinRecruiterLoad, MaxMeetings, MaxCompleteCandidates)
	require.False(t, most, "after the load")
	require.Equal(t, []bool{false, false, false}, sure)

	most, sure = held(3, MaxCompleteCandidates, MinRecruiterLoad)
	require.False(t, most)
	require.Equal(t, []bool{true, true, true}, sure, "three hours for three")

	_, sure = held(2, MaxCompleteCandidates, MinRecruiterLoad)
	require.Equal(t, []bool{false, false, false}, sure, "two hours for three: which two is not known")

	// Level by level: the two of the lower priority have two hours, and
	// Carla, alone at hers, one. Three hours for the three; with two, the
	// count of each level is cut short.
	_, sure = held(3, MaxPriorities, MinRecruiterLoad)
	require.Equal(t, []bool{true, true, true}, sure)

	_, sure = held(1, MaxPriorities, MinRecruiterLoad)
	require.Equal(t, []bool{false, false, true}, sure, "an hour holds Carla, and neither of the two others")

	// The urgency counts those who have days left, and nobody else.
	p.Candidates[1].DaysLeft = 1
	_, sure = held(3, MaxUrgency, MinRecruiterLoad)
	require.Equal(t, []bool{false, true, false}, sure)

	// Required: held for sure wherever the load is, and counted by no
	// objective.
	p.Candidates[0].Required = true
	_, sure = held(3, MinRecruiterLoad, MaxMeetings)
	require.Equal(t, []bool{true, false, false}, sure)

	_, sure = held(3, MaxCompleteCandidates, MinRecruiterLoad)
	require.Equal(t, []bool{true, true, true}, sure)

	// Somebody who cannot be met is held by nothing.
	p.Recruiters = append(p.Recruiters, Recruiter{Name: "Tom", Availability: []Interval{}})
	p.Requests[1].Recruiter = 1
	_, sure = held(3, MaxCompleteCandidates, MinRecruiterLoad)
	require.Equal(t, []bool{true, false, true}, sure, "Tom is never there for Bruno")

	// An organisation is counted with the candidates served, and its
	// delegates need nothing on their own account: Anne is held for sure
	// beside it, and they are not.
	p = &Problem{
		Recruiters:    []Recruiter{{Name: "Sam"}},
		Candidates:    []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}},
		Organisations: []Organisation{{Name: "Acme", Members: []int{1, 2}}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0, Shared: 1}, {Candidate: 2, Recruiter: 0, Shared: 1},
		},
	}

	_, sure = held(3, MaxCompleteCandidates, MinRecruiterLoad)
	require.Equal(t, []bool{true, false, false}, sure)
}

// The recruiters who share the work of a candidate are those of one choice
// of theirs, the members of a jury who come along included, and those of a
// team they meet: joined when a recruiter is in two of them, and left out
// when one of them receives several candidates at once, whose time is no
// sum.
func TestWhoSharesTheWorkOfACandidate(t *testing.T) {
	t.Parallel()

	names := []string{"Sam", "Tom", "Uma", "Val", "Wim", "Xia", "Yan"}
	p := &Problem{Candidates: []Candidate{{Name: "Anne"}}, Teams: [][]int{{4, 5}}}

	for _, name := range names {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: name})
	}

	// Sam alone; then Tom or the jury of Uma and Val; then the team of Wim
	// and Xia, any one of them.
	p.Requests = []Request{
		{Candidate: 0, Recruiter: 0},
		{Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1},
		{Candidate: 0, Recruiter: 2, With: []int{3}, Meeting: 1, Choice: 1},
		{Candidate: 0, Recruiter: 4, Meeting: 2, Team: 1, Optional: true},
		{Candidate: 0, Recruiter: 5, Meeting: 2, Team: 1, Optional: true},
	}

	s := boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people, groups := s.sharers(0)
	require.Equal(t, []int{0, 1, 2, 3, 4, 5}, people, "Yan meets nobody")
	require.Equal(t, [][]int{{1, 2, 3}, {4, 5}}, groups)

	// A second choice, between Val and Xia, joins the two groups: Wim
	// comes with Xia, whose team he is of.
	p.Requests = append(p.Requests,
		Request{Candidate: 0, Recruiter: 3, Meeting: 3, Choice: 1}, Request{Candidate: 0, Recruiter: 5, Meeting: 3, Choice: 1})
	s = boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	_, groups = s.sharers(0)
	require.Equal(t, [][]int{{1, 2, 3, 4, 5}}, groups)

	// Two choices in one meeting are two groups: the numbers of the
	// choices tell them apart, as the meetings do.
	p.Requests = []Request{
		{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1},
		{Candidate: 0, Recruiter: 2, Meeting: 1, Choice: 2}, {Candidate: 0, Recruiter: 3, Meeting: 1, Choice: 2},
		{Candidate: 0, Recruiter: 0, Meeting: 2, Choice: 2}, {Candidate: 0, Recruiter: 6, Meeting: 2, Choice: 2},
	}
	p.Teams = nil
	s = boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	_, groups = s.sharers(0)
	require.Equal(t, [][]int{{0, 1, 6}, {2, 3}}, groups, "Sam is in two of them")

	// A choice of which one recruiter only can ever be there is no choice:
	// Sam is counted on his own, and makes no group.
	p = &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}, {Name: "Tom", Availability: []Interval{}}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1}},
	}
	s = boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people, groups = s.sharers(0)
	require.Equal(t, []int{0}, people)
	require.Empty(t, groups)

	// A member who receives several candidates at once: the team makes no
	// group, and its members are counted each on their own.
	p = &Problem{
		Recruiters: []Recruiter{{Name: "Koro", Capacity: 2}, {Name: "Val", Capacity: 2}},
		Candidates: []Candidate{{Name: "Anne"}},
		Teams:      [][]int{{0, 1}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Team: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Team: 1, Optional: true},
		},
	}
	s = boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people, groups = s.sharers(0)
	require.Equal(t, []int{0, 1}, people)
	require.Empty(t, groups)
}

// The least time the plans of a candidate take of a recruiter is counted
// over the plans that hold what the candidate needs, and over those with
// the most meetings when the meetings come first: Anne's guest costs Tom
// an hour then, and nothing otherwise. A group is counted as a whole: one
// of Uma and Val has her hour, whichever.
func TestTheLeastTimeOfTheRecruitersOfACandidate(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Uma"}, {Name: "Val"}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Optional: true},
			{Candidate: 0, Recruiter: 2, Meeting: 1, Choice: 1},
			{Candidate: 0, Recruiter: 3, Meeting: 1, Choice: 1},
		},
	}

	s := boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people, groups := s.sharers(0)
	require.Equal(t, [][]int{{2, 3}}, groups)

	least, ok := s.leastTimes(0, true, people, groups, false)
	require.True(t, ok)
	require.Equal(t, []int{1, 1, 0, 0, 1}, least, "Sam, the guest, neither of the two for sure, one of them")

	least, ok = s.leastTimes(0, false, people, groups, false)
	require.True(t, ok)
	require.Equal(t, []int{1, 0, 0, 0, 1}, least, "the guest may stay at home")

	_, ok = s.leastTimes(0, true, nil, nil, false)
	require.False(t, ok, "nobody to count")

	// More parts than are tabulated: the candidate is left out, which only
	// loosens the bound.
	p.Requests = nil
	for h := range maxFewest + 1 {
		p.Recruiters = append(p.Recruiters, Recruiter{Name: "R" + string(rune('a'+h)), Duration: 15 * time.Minute})
		p.Requests = append(p.Requests, Request{Candidate: 0, Recruiter: 4 + h})
	}

	s = boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people, groups = s.sharers(0)
	require.Len(t, people, maxFewest+1)

	_, ok = s.leastTimes(0, true, people, groups, false)
	require.False(t, ok)

	for _, bound := range s.bound[s.loadFrom:s.loadTo] {
		require.Zero(t, bound, "nothing is known of the load")
	}
}

// A meeting of an organisation counts nothing of Anne's own: her plans
// with Sam and Tom hold as many meetings with Victor, of Acme, as without
// him. The least time they take of Victor is that of the plans without
// him, nothing, though the plan with him comes last; and the plan with Sam
// and Victor, which holds fewer meetings, takes nothing of Tom's time, but
// is no plan with the most meetings.
func TestTheLeastTimeOfAPlanWithAMeetingOfAnOrganisation(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters:    []Recruiter{{Name: "Sam"}, {Name: "Tom"}, {Name: "Victor"}},
		Candidates:    []Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Organisations: []Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0},
			{Candidate: 0, Recruiter: 1, Optional: true},
			{Candidate: 0, Recruiter: 2, Shared: 1, Optional: true},
			{Candidate: 1, Recruiter: 2, Shared: 1, Optional: true},
		},
	}

	s := boundSearcher(t, p, 4, MaxMeetings, MinRecruiterLoad)
	people := []int{0, 1, 2}

	least, ok := s.leastTimes(0, true, people, nil, false)
	require.True(t, ok)
	require.Equal(t, []int{1, 1, 0}, least, "Sam and Tom, for the most meetings; Victor, of the organisation, not for sure")
}
