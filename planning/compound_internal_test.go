package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// squeezed is a morning of two hours and two recruiters. Ann and Ben each
// meet one of the two, by a choice; Cy meets the first, and nobody else.
// Ann and Ben hold the two hours of the first recruiter, and the second is
// free: Cy is left out, and no insertion places them.
func squeezed(t *testing.T, away bool) (*searcher, *Problem, Options) {
	t.Helper()

	return squeeze(t, 1, func(p *Problem, _ *Options) {
		if away { // the second recruiter is not there: nobody can give way
			p.Recruiters[1].Availability = []Interval{}
		}
	})
}

// squeeze is squeezed for a seed, the problem and its options changed
// first: Ann holds the first hour of the first recruiter and Ben the last
// one, whatever those are then, and Cy is left out, whom no insertion
// places. Whoever else the problem has is where the greedy placed them.
func squeeze(t *testing.T, seed uint64, change func(*Problem, *Options)) (*searcher, *Problem, Options) {
	t.Helper()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "First"}, {Name: "Second"}},
		Candidates: []Candidate{{Name: "Ann"}, {Name: "Ben"}, {Name: "Cy"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
			{Candidate: 2, Recruiter: 0},
		},
	}
	given := Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
		Duration: time.Hour,
	}

	change(p, &given)

	o, err := p.withDefaults(given)
	require.NoError(t, err)

	in, err := newInstance(p, o)
	require.NoError(t, err)

	s := newSearcher(in, seed)
	s.greedy()
	s.indexAlone()

	for c := range 3 {
		s.set(c, nil)
	}

	first := func(r int) []int { return in.options[s.alone[r]].starts }

	s.set(0, []placed{{s.alone[0], first(0)[0]}})
	s.set(1, []placed{{s.alone[2], first(2)[len(first(2))-1]}})
	s.log = s.log[:0]

	require.NotEqual(t, s.plans[0][0].start, s.plans[1][0].start, "two hours of the first recruiter")
	require.Nil(t, s.firstPlacement(2), "no insertion places Cy")

	return s, p, o
}

// metBy is the recruiter candidate c meets, who has one interview.
func metBy(t *testing.T, s *searcher, c int) int {
	t.Helper()

	require.Len(t, s.plans[c], 1)

	return s.in.p.Requests[s.in.options[s.plans[c][0].option].requests[0]].Recruiter
}

// The compound move brings in a candidate no insertion places: one of the
// two who hold the hours of the recruiter Cy needs meets the other
// recruiter of their choice instead, at the same hour, and Cy takes the
// place. The schedule keeps the rules, and holds everybody.
func TestTheCompoundMoveBringsInACandidateNoInsertionPlaces(t *testing.T) {
	t.Parallel()

	s, p, o := squeezed(t, false)

	require.True(t, s.compounding, "a choice held alone")
	require.True(t, s.compound())

	require.Len(t, s.plans[2], 1, "Cy is in")
	require.Equal(t, 0, p.Requests[s.in.options[s.plans[2][0].option].requests[0]].Recruiter)

	moved := 0

	for c := range 2 {
		require.Len(t, s.plans[c], 1)

		if p.Requests[s.in.options[s.plans[c][0].option].requests[0]].Recruiter == 1 {
			moved++
		}
	}

	require.Equal(t, 1, moved, "one of the two meets the second recruiter, and one only")

	s.best = s.snapshot()
	s.current = s.best.score

	sched := s.schedule()
	require.NoError(t, Check(p, o, sched))
	require.Len(t, sched.Interviews, 3)

	// Undone, the move leaves the schedule as it was.
	s.undo()
	require.Empty(t, s.plans[2])
	require.Equal(t, 0, p.Requests[s.in.options[s.plans[0][0].option].requests[0]].Recruiter)
	require.Equal(t, 0, p.Requests[s.in.options[s.plans[1][0].option].requests[0]].Recruiter)
}

// When nobody can give way — the second recruiter is away —, or when
// nobody is left out, the compound move changes nothing, and says so.
func TestTheCompoundMoveThatFailsChangesNothing(t *testing.T) {
	t.Parallel()

	s, _, _ := squeezed(t, true)

	before := [][]placed{slices.Clone(s.plans[0]), slices.Clone(s.plans[1]), slices.Clone(s.plans[2])}

	require.False(t, s.compound())

	after := [][]placed{s.plans[0], s.plans[1], s.plans[2]}
	require.Equal(t, before, after)
	require.Empty(t, s.log, "nothing to undo")

	// Nobody left out: nothing to bring in.
	t2, _, _ := squeezed(t, false)
	t2.set(0, nil)
	t2.set(2, t2.firstPlacement(2))
	t2.set(0, t2.firstPlacement(0))
	t2.log = t2.log[:0]

	// Whoever the move draws: sixteen tries draw each of the three.
	for try := range 16 {
		require.False(t, t2.compound(), "try %d", try)
		require.Empty(t, t2.log, "try %d", try)
	}
}

// The compound move is a setting: nought in the default profile, and a
// share like the others. That a search then draws nothing for it is
// checked with the registry of the moves, and that a problem without a
// choice is planned as before, with the search itself.
func TestTheCompoundMoveIsOffByDefault(t *testing.T) {
	t.Parallel()

	require.Zero(t, Profiles()[0].Compound)

	pr := Profiles()[0]
	pr.Compound = 0.05
	require.NoError(t, pr.Validate())

	pr.Compound = 1.5
	require.ErrorContains(t, pr.Validate(), "compound is a share, between 0 and 1")
}

// A try that frees a place the candidate left out cannot take is undone
// before the next: Cy also meets a third recruiter, there at nine only, so
// that only the hour of ten of the first recruiter will do. Whichever of
// the two is tried first, one candidate has given way at the end, the one
// of ten, and the other still meets the first recruiter.
func TestTheCompoundMoveUndoesATryThatFails(t *testing.T) {
	t.Parallel()

	for seed := range uint64(8) {
		p := &Problem{
			Recruiters: []Recruiter{{Name: "First"}, {Name: "Second"}, {Name: "Third", Availability: []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}}},
			Candidates: []Candidate{{Name: "Ann"}, {Name: "Ben"}, {Name: "Cy"}},
			Requests: []Request{
				{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
				{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
				{Candidate: 2, Recruiter: 0}, {Candidate: 2, Recruiter: 2},
			},
		}

		o, err := p.withDefaults(Options{
			Day:      []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
			Duration: time.Hour,
			MaxGap:   Gap{Duration: NoLimit},
		})
		require.NoError(t, err)

		in, err := newInstance(p, o)
		require.NoError(t, err)

		s := newSearcher(in, seed)
		s.greedy()
		s.indexAlone()

		for c := range s.plans {
			s.set(c, nil)
		}

		starts := in.options[s.alone[0]].starts
		s.set(0, []placed{{s.alone[0], starts[0]}})
		s.set(1, []placed{{s.alone[2], starts[len(starts)-1]}})
		s.log = s.log[:0]

		require.Nil(t, s.firstPlacement(2), "seed %d", seed)
		require.True(t, s.compound(), "seed %d", seed)
		require.Len(t, s.plans[2], 2, "seed %d: Cy meets the first and the third", seed)

		with := func(c int) int { return p.Requests[in.options[s.plans[c][0].option].requests[0]].Recruiter }

		require.Equal(t, 0, with(0), "seed %d: Ann, at nine, still meets the first recruiter", seed)
		require.Equal(t, 1, with(1), "seed %d: Ben, at ten, gave way", seed)

		s.best = s.snapshot()
		s.current = s.best.score
		require.NoError(t, Check(p, o, s.schedule()), "seed %d", seed)
	}
}

// Whoever gives way keeps their hour when the other recruiter is free
// then: Ann, at nine, or Ben, at ten, meets the second recruiter at the
// hour they had, on every seed, though the other hour is as free.
func TestTheOneWhoGivesWayKeepsTheirHour(t *testing.T) {
	t.Parallel()

	gave := [2]int{}

	for seed := range uint64(16) {
		s, _, _ := squeeze(t, seed, func(*Problem, *Options) {})
		before := [2]int{s.plans[0][0].start, s.plans[1][0].start}

		require.True(t, s.compound(), "seed %d", seed)
		require.Equal(t, 0, metBy(t, s, 2), "seed %d: Cy is in", seed)

		for c := range 2 {
			if metBy(t, s, c) == 1 {
				gave[c]++

				require.Equal(t, before[c], s.plans[c][0].start, "seed %d: the hour they had", seed)
			}
		}
	}

	require.Positive(t, gave[0], "Ann never gave way: the test tells nothing of her hour")
	require.Positive(t, gave[1], "Ben never gave way: the test tells nothing of his hour")
}

// When the other recruiter is not free at that hour, whoever gives way
// meets them at another: the second recruiter comes at eleven, after the
// two hours of the first.
func TestTheOneWhoGivesWayMeetsTheOtherRecruiterAtAnotherHour(t *testing.T) {
	t.Parallel()

	for seed := range uint64(8) {
		s, p, o := squeeze(t, seed, func(p *Problem, o *Options) {
			o.Day = []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
			p.Recruiters[0].Availability = []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
			p.Recruiters[1].Availability = []Interval{{Start: 11 * time.Hour, End: 12 * time.Hour}}
		})

		require.True(t, s.compound(), "seed %d", seed)
		require.Equal(t, 0, metBy(t, s, 2), "seed %d: Cy is in", seed)

		s.best = s.snapshot()
		s.current = s.best.score

		sched := s.schedule()
		require.NoError(t, Check(p, o, sched), "seed %d", seed)
		require.Len(t, sched.Interviews, 3, "seed %d", seed)

		for _, iv := range sched.Interviews {
			if slices.Equal(iv.Recruiters, []int{1}) {
				require.Equal(t, 11*time.Hour, iv.Start, "seed %d: the second recruiter, at eleven", seed)
			}
		}
	}
}

// The other recruiter is another one: with the second away, Ann does not
// make room by meeting the first at another hour, though the first has
// one free and Cy, there at nine only, would then come in.
func TestGivingWayIsMeetingAnotherRecruiter(t *testing.T) {
	t.Parallel()

	for seed := range uint64(8) {
		s, _, _ := squeeze(t, seed, func(p *Problem, o *Options) {
			o.Day = []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}
			p.Recruiters[1].Availability = []Interval{}
			p.Candidates[2].Availability = []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}
		})

		before := [][]placed{slices.Clone(s.plans[0]), slices.Clone(s.plans[1]), slices.Clone(s.plans[2])}

		require.False(t, s.compound(), "seed %d", seed)

		after := [][]placed{s.plans[0], s.plans[1], s.plans[2]}
		require.Equal(t, before, after, "seed %d", seed)
		require.Empty(t, s.log, "seed %d", seed)
	}
}

// The tries of the move are spent on the interviews that can make room:
// those held by a choice with a recruiter the candidate left out needs.
// Twenty others hold an interview by a choice between two recruiters Cy
// does not meet; freeing one of theirs would be a try for nothing, and
// eight tries drawn among them all would often miss Ann and Ben.
func TestTheTriesAreForTheInterviewsThatCanMakeRoom(t *testing.T) {
	t.Parallel()

	for seed := range uint64(12) {
		s, p, o := squeeze(t, seed, func(p *Problem, o *Options) {
			o.Day = []Interval{{Start: 9 * time.Hour, End: 13 * time.Hour}}
			o.Duration = 10 * time.Minute

			twenty := []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + 20*time.Minute}}
			p.Recruiters[0].Availability, p.Recruiters[1].Availability = twenty, twenty
			p.Recruiters = append(p.Recruiters, Recruiter{Name: "Third"}, Recruiter{Name: "Fourth"})

			for c := range 20 {
				p.Candidates = append(p.Candidates, Candidate{Name: "other " + string(rune('a'+c))})
				p.Requests = append(p.Requests,
					Request{Candidate: 3 + c, Recruiter: 2, Choice: 1}, Request{Candidate: 3 + c, Recruiter: 3, Choice: 1})
			}
		})

		require.True(t, s.compound(), "seed %d", seed)
		require.Equal(t, 0, metBy(t, s, 2), "seed %d: Cy is in", seed)

		s.best = s.snapshot()
		s.current = s.best.score
		require.NoError(t, Check(p, o, s.schedule()), "seed %d", seed)
	}
}

// The share of the move is the share of the draws it is drawn on: never
// with nought, always with one, and about half of them with a half.
func TestTheCompoundMoveIsDrawnOnItsShare(t *testing.T) {
	t.Parallel()

	s, _, _ := squeezed(t, false)

	draws := func(share float64) int {
		s.prof.Compound = share
		n := 0

		for range 1000 {
			if registry[compoundMove].drawn(s) {
				n++
			}
		}

		return n
	}

	require.Zero(t, draws(0))
	require.Equal(t, 1000, draws(1))
	require.InDelta(t, 500, draws(0.5), 100)
	require.InDelta(t, 100, draws(0.1), 60)
}

// tightChoices draws a small forum, short of time, where candidates have
// choices, with what takes a search off the beaten track: lengths that
// differ, most and fewest meetings, scores, rooms, the spread of the
// breaks, absences, required candidates, desks, days.
func tightChoices(rnd *rand.Rand) (*Problem, Options) {
	people := 3 + rnd.IntN(4)
	p := &Problem{}

	for i := range people {
		r := Recruiter{Name: string(rune('A' + i))}

		switch rnd.IntN(6) {
		case 0:
			r.Availability = []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
		case 1:
			r.MaxMeetings = 2 + rnd.IntN(3)
		case 2:
			r.MinMeetings = 1 + rnd.IntN(2)
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	n := 6 + rnd.IntN(10)
	scores, lengths := rnd.IntN(2) == 0, rnd.IntN(3) == 0

	for c := range n {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})

		perm := rnd.Perm(people)
		k := 1 + rnd.IntN(min(3, people))

		switch rnd.IntN(6) {
		case 0: // requests of their own
			for _, h := range perm[:k] {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
			}
		case 1: // a request and a choice
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: perm[0]})

			for _, h := range perm[1:min(people, 1+max(k, 2))] {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1})
			}
		case 4: // two choices among the same recruiters
			for _, h := range perm[:max(k, 2)] {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1}, Request{Candidate: c, Recruiter: h, Choice: 2})
			}
		case 5: // two choices that share a recruiter
			p.Requests = append(p.Requests,
				Request{Candidate: c, Recruiter: perm[0], Choice: 1}, Request{Candidate: c, Recruiter: perm[1], Choice: 1},
				Request{Candidate: c, Recruiter: perm[1], Choice: 2}, Request{Candidate: c, Recruiter: perm[2], Choice: 2})
		default: // a choice
			for _, h := range perm[:max(k, 2)] {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Choice: 1})
			}
		}
	}

	for i := range p.Requests {
		if scores && p.Requests[i].Choice > 0 {
			p.Requests[i].Score = 1 + rnd.IntN(5)
		}

		if lengths && rnd.IntN(3) == 0 {
			p.Requests[i].Duration = 30 * time.Minute
		}
	}

	if rnd.IntN(4) == 0 {
		p.Candidates[rnd.IntN(n)].Required = true
	}

	switch rnd.IntN(8) {
	case 0:
		p.Recruiters[rnd.IntN(people)].Desks = 2
	case 1:
		p.Recruiters[rnd.IntN(people)].MinGap = 30 * time.Minute
	case 2:
		p.JointGroups = [][]int{{0, 1}}
	case 3:
		p.Recruiters[rnd.IntN(people)].Capacity = 2
	case 4:
		for c := range p.Candidates {
			if rnd.IntN(3) == 0 {
				p.Candidates[c].Availability = []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}}
			}
		}
	}

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + time.Duration(2+rnd.IntN(3))*time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxMeetings, MinRecruiterBreaks, MinRecruiterSpan, MinCandidateBreaks},
	}

	if rnd.IntN(4) == 0 {
		o.Days = 2
	}

	if rnd.IntN(2) == 0 {
		o.MaxGap = Gap{Duration: NoLimit}
	}

	if rnd.IntN(3) == 0 {
		o.Rooms = 1 + rnd.IntN(3)
	}

	if rnd.IntN(4) == 0 {
		spread := rnd.IntN(3)
		o.BreakSpread = &spread
	}

	if scores {
		o.Objectives = append(o.Objectives, MinPreferences)
	}

	return p, o
}

// The compound move, called again and again on tight problems drawn at
// random, among moves of the search: when it fails, nothing has changed
// and there is nothing to undo; when it succeeds, what the searcher counts
// move after move is what its plans hold, the scores are those of a
// searcher given the same plans afresh, the rules hold, nobody who was in
// is out, and undone it leaves the plans and the scores of before.
func TestTheCompoundMoveOnTightProblemsDrawnAtRandom(t *testing.T) {
	t.Parallel()

	made, undone := 0, 0

	for seed := range uint64(120) {
		p, given := tightChoices(rand.New(rand.NewPCG(seed, 68)))

		o, err := p.withDefaults(given)
		if err != nil {
			continue
		}

		in, err := newInstance(p, o)
		if err != nil {
			continue
		}

		s := newSearcher(in, seed)
		s.apply(prepare(in, nil))
		s.greedy()
		s.prof.Compound = 1

		if !s.compounding {
			continue
		}

		fresh := func() []int {
			f := newSearcher(in, seed)
			f.apply(prepare(in, nil))

			for c, plan := range s.plans {
				if len(plan) > 0 {
					f.set(c, slices.Clone(plan))
				}
			}

			return f.score()
		}

		for move := 1; move <= 90; move++ {
			s.log = s.log[:0]

			if move%3 == 0 { // a move of the search now and then, for the schedule to change
				s.move()
				s.log = s.log[:0]
			}

			before, scores := plansOf(s), s.score()
			ok := s.compound()

			requireCounters(t, s, seed, move)
			require.Equal(t, fresh(), s.score(), "seed %d move %d: the scores kept are not those of the plans", seed, move)

			// A rule over several candidates, the spread of the breaks, may
			// be broken: the search takes such a move back, as it does here.
			if ok && !s.fair() {
				s.undo()
				require.Equal(t, before, plansOf(s), "seed %d move %d: taken back", seed, move)
				requireCounters(t, s, seed, move)
				requireValid(t, s, o, seed, move)

				continue
			}

			requireValid(t, s, o, seed, move)

			if !ok {
				require.Equal(t, before, plansOf(s), "seed %d move %d: the move failed, and the plans changed", seed, move)
				require.Empty(t, s.log, "seed %d move %d: the move failed, and left something to undo", seed, move)
				require.Equal(t, scores, s.score(), "seed %d move %d: the move failed, and the scores changed", seed, move)

				continue
			}

			made++

			for c := range before {
				if len(before[c]) > 0 {
					require.NotEmpty(t, s.plans[c], "seed %d move %d: candidate %d was in, and is out", seed, move, c)
				}
			}

			if move%2 == 0 {
				undone++

				s.undo()
				require.Equal(t, before, plansOf(s), "seed %d move %d: undone", seed, move)
				require.Equal(t, scores, s.score(), "seed %d move %d: undone", seed, move)
				requireCounters(t, s, seed, move)
			}
		}
	}

	require.Greater(t, made, 100, "too few compound moves made for the test to tell anything")
	require.Positive(t, undone)
}

// A whole search with the compound move, on its share and on every draw
// it may have: the schedule keeps the rules, its scores are those Evaluate
// gives it, and what the moves are told to have done adds up.
func TestASearchWithTheCompoundMoveKeepsTheRules(t *testing.T) {
	t.Parallel()

	searched, compounds := 0, 0

	for seed := range uint64(80) {
		p, o := tightChoices(rand.New(rand.NewPCG(seed, 68)))

		for _, share := range []float64{0.05, 1} {
			prof := DefaultProfile()
			prof.Compound = share

			var counts []MoveCount

			s, err := Search(t.Context(), p, o, SearchOptions{
				Seed: seed, Workers: 1 + int(seed%2), Iterations: 400, Profile: &prof,
				Moves: func(c []MoveCount) { counts = slices.Clone(c) },
			})
			if err != nil { // a problem the draw made no problem, or a required candidate nobody can hold
				continue
			}

			searched++

			require.NoError(t, Check(p, o, s), "seed %d, share %v", seed, share)

			scores, err := Evaluate(p, o, s)
			require.NoError(t, err)
			require.Len(t, s.Scores, len(scores))

			for i := range scores {
				require.Equal(t, scores[i].Value, s.Scores[i].Value, "seed %d, share %v: score %d", seed, share, i)
			}

			for _, c := range counts {
				require.LessOrEqual(t, c.Made, c.Tried, "seed %d %s", seed, c.Move)
				require.LessOrEqual(t, c.Kept, c.Made, "seed %d %s", seed, c.Move)
				require.LessOrEqual(t, c.Better, c.Kept, "seed %d %s", seed, c.Move)
				require.LessOrEqual(t, c.Best, c.Kept, "seed %d %s", seed, c.Move)

				if c.Move == "compound" {
					compounds += c.Made
				}
			}
		}
	}

	require.Greater(t, searched, 60)
	require.Positive(t, compounds, "no compound move made in any search: the test tells nothing")
}
