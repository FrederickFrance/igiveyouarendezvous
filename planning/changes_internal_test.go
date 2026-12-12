package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The search counts the changes as it goes: every interview of the schedule
// to compare with from the start, less one for each a plan holds as it
// was; and the changed agendas, the candidates in their plans and the
// recruiters from what they hold. After every move both counts must be
// those Evaluate finds on the plans and the fixed interviews, and never
// below their bounds. The schedule
// to compare with is the greedy one of the same forum, some of its
// interviews an hour later, one dropped, one twice and one of a candidate
// who is not there; now and then, the first candidate's plan is kept as it
// is, from a start schedule that moved it, so that their fixed interviews
// keep some and change others.
func TestTheChangesFollowThePlans(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 30) {
		rnd := rand.New(rand.NewPCG(seed, 83))
		p, o := randomForum(rnd)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		greedy, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)

		prep, err := prepare(in, nil)
		require.NoError(t, err, "seed %d", seed)

		greedy.apply(prep)
		greedy.greedy()

		previous := &Schedule{}

		for _, plan := range greedy.plans {
			for _, pl := range plan {
				iv := greedy.interview(pl)
				if rnd.IntN(4) == 0 {
					iv.Start, iv.End = iv.Start+time.Hour, iv.End+time.Hour
				}

				previous.Interviews = append(previous.Interviews, iv)
			}
		}

		require.NotEmpty(t, previous.Interviews, "seed %d", seed)

		previous.Interviews = append(previous.Interviews[1:], previous.Interviews[len(previous.Interviews)-1],
			Interview{Candidate: len(p.Candidates), Recruiters: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour})

		o.Previous = previous
		o.Objectives = slices.Insert(o.Objectives, rnd.IntN(len(o.Objectives)+1), MinChanges)
		o.Objectives = slices.Insert(o.Objectives, rnd.IntN(len(o.Objectives)+1), MinChangedAgendas)

		in, err = newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		var start *Schedule

		if seed%3 == 0 && len(greedy.plans[0]) > 0 {
			start = &Schedule{}
			for i, pl := range greedy.plans[0] {
				iv := greedy.interview(pl)
				iv.Fixed = true

				if i == 0 && rnd.IntN(2) == 0 { // not where it was
					iv.Start, iv.End = iv.Start+in.g.step, iv.End+in.g.step
				}

				start.Interviews = append(start.Interviews, iv)
			}
		}

		prep, err = prepare(in, start)
		require.NoError(t, err, "seed %d", seed)

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)
		s.apply(prep)
		s.greedy()

		requireChanges(t, s, o, seed, 0)

		for move := 1; move <= 200; move++ {
			s.log = s.log[:0]
			s.move()

			if move%5 == 0 {
				s.undo()
			}

			requireChanges(t, s, o, seed, move)
		}
	}
}

// requireChanges compares the counts of MinChanges and MinChangedAgendas of
// the search with those Evaluate finds on its plans and the interviews
// kept, and with their bounds.
func requireChanges(t *testing.T, s *searcher, o Options, seed uint64, move int) {
	t.Helper()

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	for _, plan := range s.plans {
		for _, pl := range plan {
			sched.Interviews = append(sched.Interviews, s.interview(pl))
		}
	}

	scores, err := Evaluate(s.in.p, o, sched)
	require.NoError(t, err)

	for _, obj := range []Objective{MinChanges, MinChangedAgendas} {
		k := slices.IndexFunc(scores, func(sc Score) bool { return sc.Objective == obj })
		i := indexOf(s.crit, obj)

		if k < 0 {
			continue
		}

		require.Equal(t, scores[k].Value, s.score()[i], "seed %d after move %d: %v", seed, move, obj)
		require.LessOrEqual(t, s.bound[i], scores[k].Value, "seed %d after move %d: %v below the bound", seed, move, obj)
	}
}

// changesSearcher is a searcher of p and o, ready, with nothing placed.
func changesSearcher(t *testing.T, p *Problem, o Options, start *Schedule) *searcher {
	t.Helper()

	in, err := newInstance(p, o)
	require.NoError(t, err)

	prep, err := prepare(in, start)
	require.NoError(t, err)

	s, err := newSearcher(in, 1)
	require.NoError(t, err)
	s.apply(prep)

	return s
}

// Inserting a candidate puts them back where they were, of all the hours
// that are as good on the objectives before the changes; those after come
// after. Anne met Victor at eleven, and Victor is free all day: she goes
// back to eleven, not to nine, the first hour, nor to one at random, even
// with the earliest interviews asked for after the changes.
func TestAPlacementGoesBackWhereItWas(t *testing.T) {
	t.Parallel()

	day := []Interval{{Start: 9 * time.Hour, End: 17 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: day}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}},
	}
	before := &Schedule{Interviews: []Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 11 * time.Hour, End: 12 * time.Hour}}}

	for _, objectives := range [][]Objective{{MinChanges}, {MaxMeetings, MinChanges, MinEndTimes}} {
		s := changesSearcher(t, p, Options{Day: day, Duration: time.Hour, Objectives: objectives, Previous: before}, nil)

		plan := s.bestPlacement(0)
		require.Len(t, plan, 1)
		require.Equal(t, 11*time.Hour, s.interview(plan[0]).Start, "%v", objectives)
	}

	// Earlier than the changes, the earliest interviews win.
	s := changesSearcher(t, p, Options{Day: day, Duration: time.Hour, Objectives: []Objective{MaxMeetings, MinEndTimes, MinChanges}, Previous: before}, nil)
	require.Equal(t, 9*time.Hour, s.interview(s.bestPlacement(0)[0]).Start)
}

// The bound of the changes counts what no schedule can keep: Anne's
// interview at eleven where Victor is no longer there, Bruno's at a time
// off the grid, and the one of Carl's two that his fixed plan does not
// hold; Bruno's other one and Dora's can be kept, and the interview of a
// candidate who left counts nothing.
func TestTheBoundOfTheChanges(t *testing.T) {
	t.Parallel()

	morning := []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
	day := []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: morning}, {Name: "Wanda", Availability: day}, {Name: "Xavier", Availability: day}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carl"}, {Name: "Dora"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}, {Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 1}, {Candidate: 2, Recruiter: 2}, {Candidate: 3, Recruiter: 1},
		},
	}
	hour := func(h int) time.Duration { return time.Duration(h) * time.Hour }
	iv := func(c, h int, from, to time.Duration) Interview {
		return Interview{Candidate: c, Recruiters: []int{h}, Start: from, End: to}
	}

	before := &Schedule{Interviews: []Interview{
		iv(0, 0, hour(11), hour(12)),                               // Victor is gone by then
		iv(1, 1, hour(9)+15*time.Minute, hour(10)+15*time.Minute),  // off the grid
		iv(1, 0, hour(10), hour(11)),                               // may be kept
		iv(2, 1, hour(11), hour(12)), iv(2, 2, hour(12), hour(13)), // Carl, fixed below
		iv(3, 1, hour(12), hour(13)), // may be kept
		iv(4, 1, hour(9), hour(10)),  // left
	}}
	fixed := &Schedule{Interviews: []Interview{
		{Candidate: 2, Recruiters: []int{2}, Requests: []int{4}, Start: hour(10), End: hour(11), Fixed: true},
		{Candidate: 2, Recruiters: []int{1}, Requests: []int{3}, Start: hour(11), End: hour(12), Fixed: true},
	}}
	o := Options{Day: day, Duration: time.Hour, Objectives: []Objective{MinChanges}, Previous: before}

	s := changesSearcher(t, p, o, fixed)
	i := indexOf(s.crit, MinChanges)

	require.True(t, s.pinned[2], "Carl's fixed plan holds")
	require.Equal(t, 3, s.bound[i], "Anne's, Bruno's off the grid, Carl's moved by his fixed plan")
	require.Equal(t, 6-1, s.score()[i], "nothing placed: all of them but the one Carl's fixed plan keeps")
}

// The bound of the changed agendas counts the people no schedule can leave
// as they were, on the same morning: Anne and Bruno, one of whose
// interviews cannot be kept, and Carl, whose fixed plan moved one of his;
// Dora may keep hers. The recruiters are not counted. With nothing placed,
// the agendas changed are those of everybody who had an interview, Carl
// as he is fixed, and of the three recruiters: their interviews are gone,
// but for those of Carl's fixed plan, which do not bring Wanda's or
// Xavier's back to what they were.
func TestTheBoundOfTheChangedAgendas(t *testing.T) {
	t.Parallel()

	day := []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}
	morning := []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: morning}, {Name: "Wanda", Availability: day}, {Name: "Xavier", Availability: day}},
		Candidates: []Candidate{{Name: "Anne"}, {Name: "Bruno"}, {Name: "Carl"}, {Name: "Dora"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1}, {Candidate: 1, Recruiter: 0},
			{Candidate: 2, Recruiter: 1}, {Candidate: 2, Recruiter: 2}, {Candidate: 3, Recruiter: 1},
		},
	}
	hour := func(h int) time.Duration { return time.Duration(h) * time.Hour }
	iv := func(c, h int, from, to time.Duration) Interview {
		return Interview{Candidate: c, Recruiters: []int{h}, Start: from, End: to}
	}

	before := &Schedule{Interviews: []Interview{
		iv(0, 0, hour(11), hour(12)),
		iv(1, 1, hour(9)+15*time.Minute, hour(10)+15*time.Minute),
		iv(1, 0, hour(10), hour(11)),
		iv(2, 1, hour(11), hour(12)), iv(2, 2, hour(12), hour(13)),
		iv(3, 1, hour(12), hour(13)),
		iv(4, 1, hour(9), hour(10)),
	}}
	fixed := &Schedule{Interviews: []Interview{
		{Candidate: 2, Recruiters: []int{2}, Requests: []int{4}, Start: hour(10), End: hour(11), Fixed: true},
		{Candidate: 2, Recruiters: []int{1}, Requests: []int{3}, Start: hour(11), End: hour(12), Fixed: true},
	}}
	o := Options{Day: day, Duration: time.Hour, Objectives: []Objective{MinChangedAgendas}, Previous: before}

	s := changesSearcher(t, p, o, fixed)
	i := indexOf(s.crit, MinChangedAgendas)

	require.True(t, s.pinned[2], "Carl's fixed plan holds")
	require.Equal(t, 3, s.bound[i], "Anne, Bruno, Carl")
	require.Equal(t, 4+3, s.score()[i], "nothing placed: the four candidates and the three recruiters")

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	scores, err := Evaluate(p, o, sched)
	require.NoError(t, err)
	require.Equal(t, scores[0].Value, s.score()[i], "as Evaluate counts")
}

// The first search of a replanning goes by turns, and stops at the first
// that finds nothing better on the objectives before the changes: Anne
// meets Victor at nine, and nothing can end it earlier, though no bound
// proves it. The first turn finds the schedule it starts from, the second
// nothing better: two turns, and the rest of the budget is left to the
// search on all the objectives, from that schedule.
func TestTheFirstSearchStopsWhenATurnFindsNothing(t *testing.T) {
	t.Parallel()

	day := []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: day}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}},
	}
	before := &Schedule{Interviews: []Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour}}}
	o := Options{Day: day, Duration: time.Hour, Objectives: []Objective{MaxMeetings, MinEndTimes, MinChanges}, Previous: before}

	so, done := beforeChanges(t.Context(), p, o, SearchOptions{Seed: 1, Iterations: 4000, Workers: 1, Start: before}, phase{})
	require.Equal(t, 4000-2*turnMoves, so.Iterations)
	require.Equal(t, []int{2 * turnMoves}, done.moves, "the moves of the two turns, for the progress")
	require.NotNil(t, so.Start)
	require.Equal(t, before.Interviews[0].Start, so.Start.Interviews[0].Start)

	// Without objectives before the changes, nothing is done.
	o.Objectives = []Objective{MinChanges, MaxMeetings, MinEndTimes}
	so, _ = beforeChanges(t.Context(), p, o, SearchOptions{Seed: 1, Iterations: 4000, Workers: 1, Start: before}, phase{})
	require.Equal(t, 4000, so.Iterations)
	require.Same(t, before, so.Start)
}

// An interview is kept only if it lasts as long as it did: Victor's
// interviews now take half an hour, and Anne's hour with him at nine cannot
// be held again, even from nine. The search knows no start that keeps it,
// and counts it in its bound.
func TestAShorterInterviewIsAChange(t *testing.T) {
	t.Parallel()

	day := []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
	p := &Problem{
		Recruiters: []Recruiter{{Name: "Victor", Availability: day, Duration: 30 * time.Minute}},
		Candidates: []Candidate{{Name: "Anne"}},
		Requests:   []Request{{Candidate: 0, Recruiter: 0}},
	}
	before := &Schedule{Interviews: []Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour}}}
	o := Options{Day: day, Objectives: []Objective{MaxMeetings, MinChanges}, Previous: before}

	s := changesSearcher(t, p, o, nil)
	for o, starts := range s.kept {
		require.Empty(t, starts, "option %d", o)
	}

	require.Equal(t, 1, s.bound[indexOf(s.crit, MinChanges)])

	scores, err := Evaluate(p, o, &Schedule{Interviews: []Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 9*time.Hour + 30*time.Minute}}})
	require.NoError(t, err)
	require.Equal(t, 1, scores[1].Value)
}

// Inserting a candidate puts their new interviews with the recruiters whose
// agenda changes anyway. Anne met Rose at nine and Bruno met Sam at nine;
// Anne now comes at ten, which changes Rose's agenda, and Bruno is back at
// nine with Sam. Carla, new, asks for Rose or Sam: with Rose, three people
// to tell (Anne, Rose, Carla); with Sam, four. The insertion chooses Rose
// whatever the seed, though both hold the same meetings.
func TestAPlacementGoesWhereAnAgendaChangesAnyway(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Rose", Duration: time.Hour}, {Name: "Sam", Duration: time.Hour}},
		Candidates: []Candidate{
			{Name: "Anne", Availability: []Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}},
			{Name: "Bruno"}, {Name: "Carla"},
		},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 1},
			{Candidate: 2, Recruiter: 1, Choice: 1}, {Candidate: 2, Recruiter: 0, Choice: 1},
		},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Objectives: []Objective{MaxMeetings, MinChangedAgendas},
		Previous: &Schedule{Interviews: []Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 9 * time.Hour, End: 10 * time.Hour},
			{Candidate: 1, Recruiters: []int{1}, Requests: []int{1}, Start: 9 * time.Hour, End: 10 * time.Hour},
		}},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	for seed := range uint64(20) {
		prep, err := prepare(in, nil)
		require.NoError(t, err)

		s, err := newSearcher(in, seed)
		require.NoError(t, err)
		s.apply(prep)

		for _, c := range []int{0, 1} {
			s.set(c, s.bestPlacement(c))
		}

		require.Equal(t, 9*time.Hour, s.interview(s.plans[1][0]).Start, "seed %d: Bruno back at nine", seed)

		carla := s.bestPlacement(2)
		require.Len(t, carla, 1, "seed %d", seed)
		require.Equal(t, []int{0}, s.interview(carla[0]).Recruiters, "seed %d: with Rose", seed)
	}
}

// Joining a sitting adds an interview to the recruiter's agenda like any
// other. Rose receives up to two candidates at once; Anne, who can only
// come at ten, sits with her at ten as before. Carla, new, can come at any
// time: joining Anne at ten or sitting alone with Rose at nine changes
// Rose's agenda all the same, and Carla, who leaves earlier from nine,
// takes nine whatever the seed.
func TestJoiningASittingChangesTheAgendaToo(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Rose", Duration: time.Hour, Capacity: 2}},
		Candidates: []Candidate{
			{Name: "Anne", Availability: []Interval{{Start: 10 * time.Hour, End: 11 * time.Hour}}},
			{Name: "Carla"},
		},
		Requests: []Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Objectives: []Objective{MaxMeetings, MinChangedAgendas, MinCandidateDayEnds},
		Previous: &Schedule{Interviews: []Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: 10 * time.Hour, End: 11 * time.Hour},
		}},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	for seed := range uint64(20) {
		prep, err := prepare(in, nil)
		require.NoError(t, err)

		s, err := newSearcher(in, seed)
		require.NoError(t, err)
		s.apply(prep)
		s.set(0, s.bestPlacement(0))

		carla := s.bestPlacement(1)
		require.Len(t, carla, 1, "seed %d", seed)
		require.Equal(t, 9*time.Hour, s.interview(carla[0]).Start, "seed %d: alone at nine", seed)
	}
}
