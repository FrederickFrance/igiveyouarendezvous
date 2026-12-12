package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// randomOrganisation draws a small problem with an organisation, small
// enough for every schedule to be tried: Acme sends A and B, who share one
// or two meetings, each with a recruiter of its own and now and then a
// guest; each candidate, C included, may have meetings of their own, with
// other recruiters; the hours, the lengths, the priorities and the
// objectives vary.
func randomOrganisation(rnd *rand.Rand) (*Problem, Options) {
	windows := []Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}, {Start: 9*time.Hour + 30*time.Minute, End: 11 * time.Hour}}
	p := &Problem{
		Organisations: []Organisation{{Name: "Acme", Members: []int{0, 1}, Priority: rnd.IntN(3), DaysLeft: rnd.IntN(3)}},
	}

	for h := range 4 {
		r := Recruiter{Name: string(rune('P' + h)), Duration: []time.Duration{30 * time.Minute, time.Hour}[rnd.IntN(2)]}
		if rnd.IntN(4) == 0 {
			r.Availability = []Interval{windows[rnd.IntN(len(windows))]}
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	for c := range 2 + rnd.IntN(2) {
		cand := Candidate{Name: string(rune('A' + c)), Priority: rnd.IntN(3), DaysLeft: rnd.IntN(3)}
		if rnd.IntN(4) == 0 {
			cand.Availability = []Interval{windows[rnd.IntN(len(windows))]}
		}

		p.Candidates = append(p.Candidates, cand)
	}

	recruiters := rnd.Perm(len(p.Recruiters))
	shared := recruiters[:1+rnd.IntN(2)]
	others := recruiters[len(shared):]

	for k, h := range shared {
		guest := -1
		if rnd.IntN(3) == 0 {
			guest = others[0]
		}

		for _, c := range []int{0, 1} {
			if guest < 0 {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h, Shared: k + 1})

				continue
			}

			p.Requests = append(p.Requests,
				Request{Candidate: c, Recruiter: h, Shared: k + 1, Meeting: k + 1},
				Request{Candidate: c, Recruiter: guest, Shared: k + 1, Meeting: k + 1, Optional: true})
		}
	}

	for c := range p.Candidates {
		for _, h := range others {
			if rnd.IntN(4) == 0 && !slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Candidate == c && r.Recruiter == h }) {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
			}
		}
	}

	pool := []Objective{MinEndTimes, MinRecruiterSpan, MinCandidateWait, MinInterviews, MinRecruiterIdle, MinDayEnds}
	first := [][]Objective{{MaxCompleteCandidates, MaxMeetings}, {MaxMeetings, MaxCompleteCandidates}, {MaxPriorities, MaxMeetings}, {MaxUrgency, MaxMeetings}}[rnd.IntN(4)]
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
		MaxGap:     Gap{Duration: NoLimit},
		Objectives: append(slices.Clone(first), pool[rnd.IntN(len(pool))]),
	}

	return p, o
}

// The search counts the organisations as it goes: after every move, its
// score is the one Evaluate finds on its plans, on every objective, the
// complete candidates with Acme among them, and never better than its
// bounds; no shared meeting is held twice. Four hundred problems, three
// milliseconds each: with sixty, a meeting put back on a second delegate by
// eject, in about one problem in two hundred, went through unseen.
func TestTheOrganisationsFollowThePlans(t *testing.T) {
	t.Parallel()

	for seed := range deepSeeds(t, 400) {
		p, o := randomOrganisation(rand.New(rand.NewPCG(seed, 97)))
		require.NoError(t, p.Validate(o), "seed %d", seed)

		in, err := newInstance(p, o)
		require.NoError(t, err, "seed %d", seed)

		prep, err := prepare(in, nil)
		require.NoError(t, err, "seed %d", seed)

		s, err := newSearcher(in, seed)
		require.NoError(t, err, "seed %d", seed)
		s.apply(prep)
		s.greedy()

		requireScore(t, s, seed, 0)

		for move := 1; move <= 200; move++ {
			s.log = s.log[:0]
			s.move()

			if move%5 == 0 {
				s.undo()
			}

			requireScore(t, s, seed, move)
		}
	}
}

// requireScore compares the counts of the search, the complete candidates,
// the meetings and the interviews, with those Evaluate finds on its plans,
// the maxima counted downwards inside, and checks the plans and the
// bounds.
func requireScore(t *testing.T, s *searcher, seed uint64, move int) {
	t.Helper()

	sched := &Schedule{Step: s.in.g.step, Interviews: slices.Clone(s.fixed)}
	held := make([]bool, len(s.in.p.Requests))

	for _, plan := range s.plans {
		for _, pl := range plan {
			iv := s.interview(pl)
			sched.Interviews = append(sched.Interviews, iv)

			for _, r := range iv.Requests {
				held[r] = true
			}
		}
	}

	for r, h := range held {
		if !h {
			sched.Unscheduled = append(sched.Unscheduled, r)
		}
	}

	require.NoError(t, Check(s.in.p, s.in.o, sched), "seed %d after move %d", seed, move)

	scores, err := Evaluate(s.in.p, s.in.o, sched)
	require.NoError(t, err)

	inside := s.score()
	k := 0

	for i, cr := range s.crit {
		if cr.required || cr.returns || cr.broken {
			continue
		}

		want := scores[k].Value
		if cr.obj.Maximised() {
			want = -want
		}

		k++

		// The counts; the times are counted in slots inside.
		if !countsCandidates(cr.obj) && cr.obj != MaxMeetings && cr.obj != MinInterviews {
			continue
		}

		require.Equal(t, want, inside[i], "seed %d after move %d: %v", seed, move, cr.obj)
		require.LessOrEqual(t, s.bound[i], inside[i], "seed %d after move %d: %v beyond its bound", seed, move, cr.obj)
	}
}

// Inserting a delegate is guided by the organisation they complete: Alice
// holds Rose for Acme, and Bruno, who asks for nothing of his own, completes
// Acme by seeing Sam, which only the complete candidates count: inserted,
// he sees Sam, whatever the seed.
func TestInsertingADelegateCompletesTheOrganisation(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []Candidate{{Name: "Alice"}, {Name: "Bruno"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 0, Recruiter: 1, Shared: 2},
			{Candidate: 1, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 1, Shared: 2},
		},
		Organisations: []Organisation{{Name: "Acme", Members: []int{0, 1}}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 11 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxCompleteCandidates},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	for seed := range uint64(10) {
		prep, err := prepare(in, nil)
		require.NoError(t, err)

		s, err := newSearcher(in, seed)
		require.NoError(t, err)
		s.apply(prep)

		rose := slices.IndexFunc(s.optionsOf[0], func(o int) bool { return slices.Equal(in.options[o].recruiters, []int{0}) })
		require.GreaterOrEqual(t, rose, 0)
		s.set(0, []placed{{s.optionsOf[0][rose], 0}})

		bruno := s.bestPlacement(1)
		require.Len(t, bruno, 1, "seed %d", seed)
		require.Equal(t, []int{1}, in.options[bruno[0].option].recruiters, "seed %d: Sam", seed)
	}
}

// A delegate taken out is not put back where they were on a meeting of the
// organisation that another delegate has held since: eject puts a candidate
// back and removes those in the way of the recruiters, and the other
// delegate is in nobody's way, so the meeting would be held twice. The deep
// run found it on seed 7533414 of TestTheOrganisationsFollowThePlans, after
// 78 moves.
func TestAnEjectedDelegateIsNotPutBackOnAMeetingHeldSince(t *testing.T) {
	t.Parallel()

	p := &Problem{
		Recruiters: []Recruiter{{Name: "Rose"}, {Name: "Sam"}},
		Candidates: []Candidate{{Name: "Alice"}, {Name: "Bruno"}},
		Requests: []Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 0, Shared: 1},
			{Candidate: 0, Recruiter: 1}, // Alice's own, so that eject takes her as idle
		},
		Organisations: []Organisation{{Name: "Acme", Members: []int{0, 1}}},
	}
	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}},
		Duration:   time.Hour,
		Objectives: []Objective{MaxCompleteCandidates, MaxMeetings},
	}

	in, err := newInstance(p, o)
	require.NoError(t, err)

	for seed := range uint64(10) {
		prep, err := prepare(in, nil)
		require.NoError(t, err)

		s, err := newSearcher(in, seed)
		require.NoError(t, err)
		s.apply(prep)

		// Alice holds the meeting with Rose, then is taken out.
		alice := s.bestPlacement(0)
		rose := slices.IndexFunc(alice, func(pl placed) bool { return slices.Equal(in.options[pl.option].recruiters, []int{0}) })
		require.GreaterOrEqual(t, rose, 0, "seed %d: Alice holds the meeting with Rose", seed)
		s.set(0, alice)
		s.set(0, nil)

		// Bruno holds it, at an hour that leaves Alice's free.
		was := alice[rose]
		bruno := s.optionsOf[1][0]
		at := slices.IndexFunc(in.options[bruno].starts, func(start int) bool {
			return start+in.options[bruno].length <= was.start || was.start+in.options[was.option].length <= start
		})
		require.GreaterOrEqual(t, at, 0, "seed %d", seed)
		s.set(1, []placed{{bruno, in.options[bruno].starts[at]}})
		require.True(t, s.amongOthers(was.option, was.start), "seed %d: only the organisation keeps Alice from her place", seed)

		require.Nil(t, s.heldPlace(0), "seed %d", seed)

		s.eject([]int{1})
		require.False(t, len(s.plans[1]) > 0 && slices.ContainsFunc(s.plans[0], func(pl placed) bool { return pl.option == was.option }),
			"seed %d: the meeting with Rose held by both", seed)
		requireScore(t, s, seed, 1)
	}
}
