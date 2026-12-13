package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The search reads the load of a recruiter off the slots they are busy,
// and adds what the interviews kept off the grid take or leave: after
// every move, and after its undoing, the loads must be those Evaluate finds
// on the plans and the interviews kept, recruiter by recruiter and rank by
// rank. A third of the problems have sittings of several candidates, whose
// time counts once, a third are a forum where a candidate in three chooses
// between two recruiters, and a third have an organisation and guests. The
// interviews of a candidate are kept as they are in two problems in three,
// five minutes off the grid in one of the two: the slots they overlap are
// busy, and their load is their own length.
func TestTheRecruiterLoadsFollowThePlans(t *testing.T) {
	t.Parallel()

	seeds, kept, off := 0, 0, 0

	for seed := range deepSeeds(t, 90) {
		seeds++

		rnd := rand.New(rand.NewPCG(seed, 101))

		var p *Problem

		var o Options

		switch seed % 3 {
		case 0:
			p, o = randomSittings(rnd)
		case 1:
			p, o = randomForum(rnd)

			// A choice between the first two recruiters of a candidate, one
			// time in three: the load is that of whoever comes.
			for i := 0; i+1 < len(p.Requests); i++ {
				a, b := &p.Requests[i], &p.Requests[i+1]
				if a.Candidate == b.Candidate && (i == 0 || p.Requests[i-1].Candidate != a.Candidate) && rnd.IntN(3) == 0 {
					a.Meeting, a.Choice = 1, 1
					b.Meeting, b.Choice = 1, 1
				}
			}
		default:
			p, o = randomOrganisation(rnd)
		}

		o.Objectives = slices.Insert(slices.Clone(o.Objectives), 1+rnd.IntN(len(o.Objectives)), MinRecruiterLoad)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		var start *Schedule

		if way := seed / 3 % 3; way > 0 { // the interviews of a candidate, kept as they are
			first, err := newSearcher(in, seed)
			require.NoError(t, err, "seed %d", seed)

			prep, err := prepare(in, nil)
			require.NoError(t, err, "seed %d", seed)

			first.apply(prep)
			first.greedy()

			start = &Schedule{}

			// The first candidate the greedy serves: tight as these
			// problems are, it leaves a good third of them out.
			served := max(0, slices.IndexFunc(first.plans, func(plan []placed) bool { return len(plan) > 0 }))

			for _, pl := range first.plans[served] {
				iv := first.interview(pl)
				iv.Fixed = true

				if way == 2 { // five minutes late
					iv.Start += 5 * time.Minute
					iv.End += 5 * time.Minute
				}

				start.Interviews = append(start.Interviews, iv)
			}
		}

		prep, err := prepare(in, start)
		require.NoError(t, err, "seed %d", seed)

		if len(prep.fixed) > 0 {
			kept++

			if prep.fixed[0].Start%in.g.step != 0 {
				off++
			}
		}

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)
		s.apply(prep)
		s.greedy()

		requireRecruiterLoads(t, s, o, seed, 0)

		for move := 1; move <= 200; move++ {
			s.log = s.log[:0]
			s.move()

			if move%5 == 0 { // the undoing too
				s.undo()
			}

			requireRecruiterLoads(t, s, o, seed, move)
		}
	}

	if seeds >= 90 { // not when one problem is played again (see deepSeeds)
		require.Greater(t, kept, seeds/3, "problems with interviews kept")
		require.Greater(t, off, seeds/9, "problems with interviews kept off the grid")
	}
}

// requireRecruiterLoads compares the loads of the recruiters in the search
// with those of its plans and of the interviews kept: each recruiter's, and
// the scores of MinRecruiterLoad, which Evaluate ranks from the most loaded.
func requireRecruiterLoads(t *testing.T, s *searcher, o Options, seed uint64, move int) {
	t.Helper()

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	for _, plan := range s.plans {
		for _, pl := range plan {
			sched.Interviews = append(sched.Interviews, s.interview(pl))
		}
	}

	for h, load := range loadsOf(len(s.busy), sched.Interviews) {
		require.Equal(t, load, s.loadOf(h), "%s, seed %d after move %d", s.in.p.Recruiters[h].Name, seed, move)
	}

	scores, err := Evaluate(s.in.p, o, sched)
	require.NoError(t, err)

	internal := s.score()
	rank := 0

	for _, sc := range scores {
		if sc.Objective != MinRecruiterLoad {
			continue
		}

		require.Equal(t, rank+1, sc.Rank)
		require.Equal(t, MinRecruiterLoad, s.crit[s.loadFrom+rank].obj)
		require.Equal(t, sc.Value, internal[s.loadFrom+rank], "rank %d, seed %d after move %d", sc.Rank, seed, move)

		rank++
	}

	require.Equal(t, len(s.busy), rank, "one score for each recruiter")
	require.Equal(t, rank, s.loadTo-s.loadFrom)
}

// An interview kept five minutes off the grid takes the two slots it
// overlaps, and loads the recruiter with the hour it lasts: not with the
// two hours of its slots. The interviews planned around it add theirs.
func TestAnInterviewKeptOffTheGridLoadsItsOwnTime(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxMeetings, MinRecruiterLoad},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)
	require.Equal(t, time.Hour, in.g.step)

	late := 9*time.Hour + 5*time.Minute
	prep, err := prepare(in, &Schedule{Interviews: []Interview{
		{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: late, End: late + time.Hour, Fixed: true},
	}})
	require.NoError(t, err)
	require.Empty(t, prep.rejected)
	require.Len(t, prep.fixed, 1)

	s, err := newSearcher(in, 1)
	require.NoError(t, err)
	s.apply(prep)

	require.Equal(t, 2, s.busy[0].count(), "from nine to eleven")
	require.Equal(t, time.Hour, s.loadOf(0))
	require.Zero(t, s.loadOf(1))
	require.Equal(t, []int{60, 0}, s.score()[s.loadFrom:s.loadTo])

	s.set(1, s.bestPlacement(1))
	require.Equal(t, 2*time.Hour, s.loadOf(0), "and Bruno's hour")
	require.Equal(t, []int{120, 0}, s.score()[s.loadFrom:s.loadTo])
	requireRecruiterLoads(t, s, o, 1, 1)
}

// juryOf returns the recruiters of each interview of plan.
func juryOf(s *searcher, plan []placed) [][]int {
	out := make([][]int, len(plan))
	for i, pl := range plan {
		out[i] = s.in.options[pl.option].recruiters
	}

	return out
}

// A placement is guided towards the less loaded: Anne asks for Sam or Tom,
// both free all morning and alike in everything else. With an hour of Sam's
// taken she goes to Tom, whatever the seed, where chance would send her to
// Sam one time in two; with two hours of Tom's taken since, to Sam.
func TestAPlacementGoesToTheLessLoadedRecruiter(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 1}, {Candidate: 3, Recruiter: 1},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 14 * time.Hour}},
		Duration:   time.Hour,
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxMeetings, MinRecruiterLoad},
	}

	for seed := range uint64(10) {
		s := fairSearcher(t, p, o, seed)

		s.set(1, s.bestPlacement(1))
		require.Equal(t, [][]int{{1}}, juryOf(s, s.bestPlacement(0)), "seed %d: Tom, who has nothing yet", seed)

		s.set(2, s.bestPlacement(2))
		s.set(3, s.bestPlacement(3))
		require.Equal(t, [][]int{{0}}, juryOf(s, s.bestPlacement(0)), "seed %d: Sam, an hour against two", seed)

		// Not among the objectives, the load guides nothing: nothing is
		// counted for it.
		plain := o
		plain.Objectives = o.Objectives[:1]
		require.Zero(t, fairSearcher(t, p, plain, seed).extend(node{}, 0, 0).loadTop)
	}
}

// What tells is the load an interview leaves a recruiter with, not the one
// they have: Sam, whose interviews last half an hour, has an hour of them,
// and Tom, whose interviews last an hour, three quarters of an hour. Anne,
// who asks for either, goes to Sam, the more loaded of the two as they
// stand: an hour and a half with her, against an hour and three quarters.
func TestAPlacementCountsTheInterviewItAdds(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam", Duration: 30 * time.Minute}, {Name: "Tom", Duration: time.Hour}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carla"}, {Name: "Dan"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Choice: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}, {Candidate: 3, Recruiter: 1, Duration: 45 * time.Minute},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 14 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: []Objective{MaxMeetings, MinRecruiterLoad},
	}

	for seed := range uint64(10) {
		s := fairSearcher(t, p, o, seed)

		for c := 1; c <= 3; c++ {
			s.set(c, s.bestPlacement(c))
		}

		require.Equal(t, []time.Duration{time.Hour, 45 * time.Minute}, []time.Duration{s.loadOf(0), s.loadOf(1)}, "seed %d", seed)
		require.Equal(t, [][]int{{0}}, juryOf(s, s.bestPlacement(0)), "seed %d: Sam", seed)
	}
}

// Joining a sitting that is there already loads nobody: Koro receives
// three candidates at once, and Bruno is with them. Next to Bruno, Anne
// costs Koro no more time; at any other time, half an hour. She joins the
// sitting, whatever the seed, where chance would seat her there one time in
// six, and Koro's load is that of one sitting.
func TestJoiningASittingLoadsNobody(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Koro", Capacity: 3}, {Name: "Solo"}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   30 * time.Minute,
		Objectives: []Objective{MaxMeetings, MinRecruiterLoad},
	}

	for seed := range uint64(10) {
		s := fairSearcher(t, p, o, seed)

		bruno := s.bestPlacement(1)
		require.Len(t, bruno, 1)
		s.set(1, bruno)

		anne := s.bestPlacement(0)
		require.Len(t, anne, 1)
		require.Equal(t, bruno[0].start, anne[0].start, "seed %d: next to Bruno", seed)

		s.set(0, anne)
		require.Equal(t, 30*time.Minute, s.loadOf(0), "seed %d: one sitting", seed)
		require.Equal(t, []int{30, 0}, s.score()[s.loadFrom:s.loadTo], "seed %d", seed)
		requireRecruiterLoads(t, s, o, seed, 2)
	}
}

// A guest who comes brings nobody higher than the interview does without
// them, and takes an hour more of the recruiters: Anne meets Sam, and Tom
// if he is free. With the load before the meetings, which count a guest
// who comes, the placement leaves Tom at home, whatever the seed — the
// highest load alone would not tell, and the meetings after it would send
// for him; with the meetings first, he comes.
func TestAGuestWhoOnlyAddsLoadStaysAtHome(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}, {Name: "Tom"}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1}, {Candidate: 0, Recruiter: 1, Meeting: 1, Optional: true},
		},
	}
	o := Options{Day: []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: time.Hour}

	for seed := range uint64(6) {
		o.Objectives = []Objective{MaxCompleteCandidates, MinRecruiterLoad, MaxMeetings}
		s := fairSearcher(t, p, o, seed)
		require.Equal(t, [][]int{{0}}, juryOf(s, s.bestPlacement(0)), "seed %d: Sam alone", seed)

		o.Objectives = []Objective{MaxMeetings, MinRecruiterLoad}
		s = fairSearcher(t, p, o, seed)
		require.Equal(t, [][]int{{0, 1}}, juryOf(s, s.bestPlacement(0)), "seed %d: Sam and his guest", seed)
	}
}

// With one recruiter the load has one criterion, and the guide writes
// nothing past it: the objective listed after it still tells the
// placements apart. Anne asks for Sam, who is alone and free all day; the
// earliest hour wins, whatever the seed, where the time taken of the
// recruiters, written on the criterion of the end times, would leave every
// hour as good as another.
func TestTheGuideOfALoneRecruiterStaysOnItsCriterion(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Sam"}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxMeetings, MinRecruiterLoad, MinEndTimes},
	}

	for seed := range uint64(8) {
		s := fairSearcher(t, p, o, seed)
		require.Equal(t, 1, s.loadTo-s.loadFrom, "one recruiter, one criterion")

		plan := s.bestPlacement(0)
		require.Len(t, plan, 1)
		require.Equal(t, 9*time.Hour, s.interview(plan[0]).Start, "seed %d: the earliest, not one of the hours at random", seed)

		s.set(0, plan)
		require.Equal(t, []int{60}, s.score()[s.loadFrom:s.loadTo], "seed %d", seed)
		requireRecruiterLoads(t, s, o, seed, 1)
	}
}
