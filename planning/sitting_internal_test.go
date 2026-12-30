package planning

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// seated returns a searcher where Koro receives up to capacity candidates
// at once, in a morning of slots half hours on a grid of a quarter of an
// hour, and Solo one at a time: sizes[k] candidates of track k, who each
// meet Koro and, one in two, Solo as well.
func seated(t *testing.T, seed uint64, capacity, slots int, sizes ...int) (*searcher, *Problem, Options) {
	t.Helper()

	p := &Problem{Recruiters: []Recruiter{{Name: "Koro", Capacity: capacity}, {Name: "Solo"}}}

	for k, size := range sizes {
		for range size {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("c", c+1), Track: fmt.Sprint("track ", k)})
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0})

			if c%2 == 1 {
				p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 1})
			}
		}
	}

	o := Options{
		Day:      []Interval{{Start: 9 * time.Hour, End: 9*time.Hour + time.Duration(slots)*30*time.Minute}},
		Duration: 30 * time.Minute,
		Step:     15 * time.Minute,
		MaxGap:   Gap{Duration: NoLimit},
		Rooms:    2,
	}
	require.NoError(t, p.Validate(o))

	return gatherer(t, p, o, seed), p, o
}

// TestTheBoundCountsEveryCandidateOfASitting gives Koro an hour: three at
// once, six candidates fit into it, and the bound says so; one at a time,
// two.
func TestTheBoundCountsEveryCandidateOfASitting(t *testing.T) {
	t.Parallel()

	s, _, _ := seated(t, 1, 3, 2, 8)
	require.Equal(t, 6, s.capacity())

	s, _, _ = seated(t, 1, 1, 2, 8)
	require.Equal(t, 2, s.capacity())
}

// TestTheCandidatesOfASittingAreNotInEachOthersWay places two candidates
// with Koro at the same time: of the same track they are one sitting, and
// neither is in the way of the other; of two tracks, or a quarter of an
// hour apart, they are.
func TestTheCandidatesOfASittingAreNotInEachOthersWay(t *testing.T) {
	t.Parallel()

	s, _, _ := seated(t, 1, 3, 4, 2, 1)
	at := func(c, u int) []placed { return []placed{{option: s.holding[c][0][0], start: u}} }

	require.False(t, s.conflict(at(0, 2), at(1, 2)), "one sitting")
	require.True(t, s.conflict(at(0, 2), at(2, 2)), "two tracks")
	require.True(t, s.conflict(at(0, 2), at(1, 3)), "a quarter of an hour apart")

	s, _, _ = seated(t, 1, 1, 4, 2, 1)
	require.True(t, s.conflict(at(0, 2), at(1, 2)), "one at a time")
}

// TestTheSittingsAreKeptThroughTheMoves runs the moves on a crowded
// morning: after each, the time of Koro is that of the sittings, each
// sitting counts once among their interviews, takes one room and holds the
// candidates whose plans say so, and the schedule passes Check.
func TestTheSittingsAreKeptThroughTheMoves(t *testing.T) {
	t.Parallel()

	shared := 0

	for seed := range uint64(5) {
		s, p, o := seated(t, seed, 3, 4, 7, 5)
		s.greedy()

		for i := range 600 {
			s.log = s.log[:0]
			s.move()

			if i%3 == 0 {
				s.undo()
			}

			require.NoError(t, checkRules(p, o, standing(s)), "seed %d, move %d", seed, i)

			want := make([]sitting, len(s.sit[0]))
			busy := newBitset(len(want))

			for c, plan := range s.plans {
				for _, pl := range plan {
					opt := &s.in.options[pl.option]
					if opt.recruiters[0] != 0 {
						continue
					}

					was := want[pl.start]
					want[pl.start] = sitting{
						n: was.n + 1, length: opt.length, track: s.track[c], place: int32(opt.place), comp: opt.comp,
						seats: was.seats + s.takes[c], who: append(was.who, int32(c)),
					}
					busy.set(pl.start, pl.start+opt.length, true)
				}
			}

			sittings := 0

			for u, st := range s.sit[0] {
				require.Equal(t, want[u].n, st.n, "seed %d, move %d, slot %d", seed, i, u)

				if st.n > 0 {
					require.Equal(t, inOrderOfWho(want[u]), inOrderOfWho(st), "seed %d, move %d, slot %d", seed, i, u)

					sittings++
					shared += min(1, st.n-1)
				}
			}

			require.Equal(t, busy, s.busy[0], "seed %d, move %d: the time of Koro", seed, i)

			for u, n := range s.atSlot {
				rooms := 0
				if s.busy[0].has(u) {
					rooms++
				}

				if s.busy[1].has(u) {
					rooms++
				}

				require.Equal(t, rooms, n, "seed %d, move %d, slot %d: a sitting takes one room", seed, i, u)
			}

			require.Equal(t, sittings, s.meets[0], "seed %d, move %d: a sitting counts once", seed, i)
		}
	}

	require.Positive(t, shared, "sittings of several candidates")
}

// TestADayWithSittingsIsNotRetimed runs the moves on forums where a day is
// re-timed and a recruiter's day set exactly, then gives one recruiter a
// capacity: those two moves take interviews one by one, so they are left
// out, and every schedule along the way holds.
func TestADayWithSittingsIsNotRetimed(t *testing.T) {
	t.Parallel()

	plain, seated := 0, 0

	for seed := range uint64(6) {
		for _, capacity := range []int{0, 3} {
			p, o := randomForum(rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15)))

			if capacity > 0 {
				h := 0
				for ; h < len(p.Recruiters); h++ { // one who sits alone
					p.Recruiters[h].Capacity = capacity
					if p.Validate(o) == nil {
						break
					}

					p.Recruiters[h].Capacity = 0
				}

				if h == len(p.Recruiters) {
					continue
				}

				seated++
			}

			in, err := newInstance(p, o)
			require.NoError(t, err)

			prep := prepare(in, nil)

			s := newSearcher(in, seed)

			s.exact = 0.5
			s.apply(prep)
			s.greedy()

			for move := 1; move <= 300; move++ {
				s.log = s.log[:0]
				s.move()
				requireValid(t, s, o, seed, move)
			}

			if capacity > 0 {
				require.Zero(t, s.made[retimeMove]+s.made[exactMove], "seed %d: with sittings", seed)
			} else {
				plain += s.made[retimeMove] + s.made[exactMove]
			}
		}
	}

	require.Positive(t, plain, "without sittings, days are re-timed")
	require.Positive(t, seated, "forums where a recruiter sits alone")
}

// seatWith returns the option where candidate c meets recruiter h alone.
func seatWith(t *testing.T, s *searcher, c, h int) int {
	t.Helper()

	for _, o := range s.optionsOf[c] {
		if opt := &s.in.options[o]; len(opt.recruiters) == 1 && opt.recruiters[0] == h {
			return o
		}
	}

	require.FailNow(t, "no such option", "candidate %d with recruiter %d", c, h)

	return -1
}

// TestAFixedSittingCountsOnce resumes from a sitting announced to two
// candidates: it is one interview of Koro and takes one room, as the search
// counts those it places itself, and whoever may join it still can. Five
// minutes off the grid it counts the same, but nobody starts when it does.
func TestAFixedSittingCountsOnce(t *testing.T) {
	t.Parallel()

	_, p, o := seated(t, 1, 3, 4, 4)
	announced := func(c, r int, start time.Duration) Interview {
		return Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{r}, Start: start, End: start + 30*time.Minute, Fixed: true}
	}

	for _, off := range []time.Duration{0, 5 * time.Minute} {
		at := 9*time.Hour + 15*time.Minute + off
		start := &Schedule{Interviews: []Interview{announced(0, 0, at), announced(2, 3, at)}}

		in, err := newInstance(p, o)
		require.NoError(t, err)

		prep := prepare(in, start)
		require.Empty(t, prep.rejected, "%s off the grid", off)
		require.Len(t, prep.fixed, 2)

		s := newSearcher(in, 1)

		s.apply(prep)

		to := 3
		if off > 0 {
			to = 4 // the quarters it overlaps
		}

		require.Equal(t, 1, s.meets[0], "%s off the grid: one interview of Koro", off)
		require.Equal(t, 1, s.dayMeets[s.unit(0, 1)], "%s off the grid", off)

		for u := 1; u < to; u++ {
			require.Equal(t, 1, s.atSlot[u], "%s off the grid, slot %d: one room", off, u)
			require.True(t, s.busy[0].has(u))
		}

		third := seatWith(t, s, 1, 0)

		if off == 0 {
			require.Equal(t, sitting{n: 2, length: 2, track: s.track[0], place: -1, seats: 2, who: []int32{0, 2}, kept: true}, s.sit[0][1])
			require.True(t, s.free(third, 1), "a seat is left")

			continue
		}

		require.Zero(t, s.sit[0][1].n)
		require.False(t, s.free(third, 1), "nobody starts with a sitting off the grid")
	}
}

// TestJoiningASittingCostsTheRecruiterNothing weighs a candidate in a
// sitting that is there already: Koro spends no more time, comes no more
// days and waits no more than before, where a sitting of their own takes
// the half hour it lasts. With the spread of the free time as an objective,
// joining the second sitting of Koro, who waits half an hour between the
// two while Solo does not wait, leaves the spread as it is.
func TestJoiningASittingCostsTheRecruiterNothing(t *testing.T) {
	t.Parallel()

	s, _, _ := seated(t, 1, 3, 4, 3)
	s.set(0, []placed{{option: seatWith(t, s, 0, 0), start: 2}})

	own := s.extend(node{}, seatWith(t, s, 2, 0), 4)
	require.Equal(t, 2, own.heldDelta)
	require.Equal(t, 2, own.spanDelta)

	joined := s.extend(node{}, seatWith(t, s, 2, 0), 2)
	require.Zero(t, joined.heldDelta)
	require.Zero(t, joined.spanDelta)
	require.Zero(t, joined.gapDelta)
	require.Zero(t, joined.usedDelta)
	require.Zero(t, joined.halfDelta)
	require.Equal(t, 1, joined.blocks, "the candidate is heard all the same")

	_, p, o := seated(t, 1, 3, 8, 6)
	o.Objectives = []Objective{MaxMeetings, MinRecruiterIdleSpread}
	s = gatherer(t, p, o, 1)

	s.set(0, []placed{{option: seatWith(t, s, 0, 0), start: 0}})
	s.set(2, []placed{{option: seatWith(t, s, 2, 0), start: 4}})
	s.set(1, []placed{{option: seatWith(t, s, 1, 1), start: 8}})
	s.set(3, []placed{{option: seatWith(t, s, 3, 1), start: 10}})
	require.Equal(t, []int{2, 2}, []int{s.dayMeets[s.unit(0, 0)], s.dayMeets[s.unit(1, 0)]})
	require.Equal(t, 2, s.score()[s.idleSpreadAt], "Koro waits two quarters, Solo none")

	require.Zero(t, s.extend(node{}, seatWith(t, s, 4, 0), 4).rangeDelta)
}

// randomSittings draws a morning where Koro, and Solo now and then, receive
// several candidates at once and Duo one at a time: candidates of two
// tracks who each meet one to three of them, with what is counted by
// recruiter and by day among the objectives, and the same number of breaks
// asked for everybody one time in two.
func randomSittings(rnd *rand.Rand) (*Problem, Options) {
	p := &Problem{Recruiters: []Recruiter{{Name: "Koro", Capacity: 2 + rnd.IntN(3)}, {Name: "Solo"}, {Name: "Duo"}}}

	if rnd.IntN(3) == 0 {
		p.Recruiters[1].Capacity = 2
	}

	// Once away from the candidates who meet them, away for the day.
	p.Recruiters[rnd.IntN(3)].Continuous = rnd.IntN(4) == 0

	for c := range 6 + rnd.IntN(8) {
		p.Candidates = append(p.Candidates, Candidate{Name: fmt.Sprint("c", c+1), Track: fmt.Sprint("track ", rnd.IntN(2))})

		for _, h := range rnd.Perm(3)[:1+rnd.IntN(3)] {
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
		}
	}

	objectives := []Objective{
		MinRecruiterBreaks, MinRecruiterIdleSpread, MinRecruiterIdle, MinRecruiterSpan,
		MinRecruiters, MinRecruiterHalfDays, MinRecruiterVisits,
		MinInterviews, MinCandidateWait, MinCandidateBreaks, MinDayEnds, MinEndTimes, MinSpan,
	}
	rnd.Shuffle(len(objectives), func(i, j int) { objectives[i], objectives[j] = objectives[j], objectives[i] })

	o := Options{
		Day:        []Interval{{Start: 9 * time.Hour, End: time.Duration(12+rnd.IntN(4)) * time.Hour}},
		Duration:   30 * time.Minute,
		Step:       time.Duration(15+15*rnd.IntN(2)) * time.Minute,
		MaxGap:     Gap{Duration: NoLimit},
		Rooms:      rnd.IntN(4),
		Objectives: append([]Objective{MaxMeetings}, objectives[:2+rnd.IntN(6)]...),
	}

	if rnd.IntN(2) == 0 {
		spread := rnd.IntN(2)
		o.BreakSpread = &spread
	}

	return p, o
}

// TestTheEngineAndTheScoreboardAgreeOnSittings walks a search over random
// mornings with sittings and, after each move, counts what is counted by
// recruiter both ways: the engine from the time of the recruiters, where a
// sitting is there once, and Evaluate from the interviews, where it is
// there once per candidate. Every plan is put to the rules too, the spread
// of the breaks among them, which leaves out whoever comes once.
func TestTheEngineAndTheScoreboardAgreeOnSittings(t *testing.T) {
	t.Parallel()

	lone := 0       // schedules where somebody holds one sitting of several candidates, and nothing else
	continuous := 0 // schedules where a recruiter with a capacity may not come back

	for seed := range deepSeeds(t, 40) {
		p, o := randomSittings(rand.New(rand.NewPCG(seed, 0x2545f4914f6cdd1d)))
		require.NoError(t, p.Validate(o), "seed %d", seed)

		s := gatherer(t, p, o, seed)
		s.greedy()

		step := int(s.in.g.step / time.Minute)

		for move := range 150 {
			if move > 0 {
				s.log = s.log[:0]
				s.move()
			}

			sched := standing(s)
			require.NoError(t, checkRules(p, o, sched), "seed %d, move %d", seed, move)

			scores, err := Evaluate(p, o, sched)
			require.NoError(t, err)

			// Before the objectives, when a recruiter is Continuous: how
			// many times they come back, which no schedule kept may do.
			inside, own := s.score(), 0

			if s.crit[0].broken {
				require.Zero(t, inside[0], "seed %d, move %d: once away, away for the day", seed, move)

				own = 1

				if h := slices.IndexFunc(p.Recruiters, func(r Recruiter) bool { return r.Continuous }); s.sits(h) && s.meets[h] > 1 {
					continuous++
				}
			}

			require.Len(t, scores, len(s.crit)-own)

			for i, cr := range s.crit[own:] {
				want := inside[own+i]

				switch cr.obj {
				case MaxMeetings:
					want = -want
				case MinRecruiterIdle, MinRecruiterIdleSpread, MinRecruiterSpan, MinCandidateWait:
					want *= step
				default:
				}

				require.Equal(t, want, scores[i].Value, "%s, seed %d, move %d", cr.obj, seed, move)
			}

			for h := range p.Recruiters {
				if s.sits(h) && s.meets[h] == 1 && interviewsWith(&Problem{Recruiters: make([]Recruiter, len(p.Recruiters))}, sched, h) > 1 {
					lone++
				}
			}
		}
	}

	require.Positive(t, lone, "schedules with a sitting that is all a recruiter holds")
	require.Positive(t, continuous, "schedules where a recruiter who may not come back holds several sittings")
}

// inOrderOfWho is a sitting with those who sit in it in the order of the
// candidates, and not in that of their coming.
func inOrderOfWho(st sitting) sitting {
	st.who = slices.Sorted(slices.Values(st.who))

	return st
}
