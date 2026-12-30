package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// randomTables draws a few evenings, one or two hours each, where hosts
// receive two or three guests at once, one or two of them at least: three
// or four guests of one or two seats, some of them kept apart, who are to
// come to one host, or to one or two of several. What holds the meetings
// comes first among the objectives, then the pairs who meet and others, in
// any order.
func randomTables(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{}
	hosts := 1 + rnd.IntN(3)

	for h := range hosts {
		r := planning.Recruiter{Name: string(rune('P' + h)), Capacity: 2 + rnd.IntN(2)}
		r.MinCapacity = rnd.IntN(r.Capacity + 1)

		if rnd.IntN(3) == 0 {
			r.Availability = []planning.Interval{{Start: clock(19, 0), End: clock(20, 0)}}
		}

		p.Recruiters = append(p.Recruiters, r)
	}

	guests := 3 + rnd.IntN(2)
	for c := range guests {
		cand := planning.Candidate{Name: string(rune('a' + c)), Priority: rnd.IntN(3)}
		if rnd.IntN(4) == 0 {
			cand.Seats = 2
		}

		if rnd.IntN(6) == 0 {
			cand.Track = "other"
		}

		p.Candidates = append(p.Candidates, cand)

		perm := rnd.Perm(hosts)

		switch {
		case hosts > 1 && rnd.IntN(2) == 0: // one of two hosts
			for _, h := range perm[:2] {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Choice: 1})
			}
		default:
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: perm[0]})
		}
	}

	if rnd.IntN(2) == 0 {
		p.Apart = [][]int{rnd.Perm(guests)[:2+rnd.IntN(guests-2)]}
	}

	after := []planning.Objective{
		planning.MaxEncounters, planning.MinInterviews, planning.MinRecruiterSpan, planning.MinRecruiters, planning.MinDayEnds, planning.MinEndTimes,
	}
	rnd.Shuffle(len(after), func(i, j int) { after[i], after[j] = after[j], after[i] })

	first := []planning.Objective{planning.MaxMeetings, planning.MaxCompleteCandidates, planning.MaxPriorities, planning.MaxEncounters}[rnd.IntN(4)]

	objectives := []planning.Objective{first}
	for _, obj := range after[:1+rnd.IntN(4)] {
		if obj != first {
			objectives = append(objectives, obj)
		}
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(19, 0), End: clock(20+rnd.IntN(2), 0)}},
		Duration:   time.Hour,
		Rooms:      rnd.IntN(3),
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: objectives,
	}
}

// The search against every schedule there is, on evenings with tables: the
// fewest seats a table is held with, the guests who take two, those kept
// apart, the tables one may choose between, and the pairs who meet.
func TestTablesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 80) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomTables(rand.New(rand.NewPCG(seed, 80)))
			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestScheduleWithin(t, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
			requireUseBounds(t, p, o, best, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}

// evening is a host who receives up to three guests at once, for an hour,
// from seven to nine, and three guests.
func evening() (*planning.Problem, planning.Options) {
	return &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Host", Capacity: 3}},
		Candidates: []planning.Candidate{{Name: "Ann"}, {Name: "Ben"}, {Name: "Cy"}},
		Requests:   []planning.Request{{Candidate: 0}, {Candidate: 1}, {Candidate: 2}},
	}, planning.Options{
		Day: []planning.Interval{{Start: clock(19, 0), End: clock(21, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MaxEncounters},
	}
}

// atSeven is the schedule where those guests of evening are at the host's
// at seven, and the others at none.
func atSeven(p *planning.Problem, guests ...int) *planning.Schedule {
	s := &planning.Schedule{}

	for c := range p.Candidates {
		in := false
		for _, g := range guests {
			in = in || g == c
		}

		if in {
			s.Interviews = append(s.Interviews, planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(19, 0), End: clock(20, 0)})
		} else {
			s.Unscheduled = append(s.Unscheduled, c)
		}
	}

	return s
}

// What Check says of a table: too few seats taken, unless it was announced,
// too many, or two guests who are to be kept apart.
func TestCheckTellsWhatIsWrongWithATable(t *testing.T) {
	t.Parallel()

	p, o := evening()
	require.NoError(t, planning.Check(p, o, atSeven(p, 0, 1, 2)))

	p.Recruiters[0].MinCapacity = 2
	require.NoError(t, planning.Check(p, o, atSeven(p, 0, 1)))
	require.ErrorContains(t, planning.Check(p, o, atSeven(p, 0)), "Host holds a sitting at 19:00 with 1 of the 2 seats it takes at least")

	announced := atSeven(p, 0)
	announced.Interviews[0].Fixed = true
	require.NoError(t, planning.Check(p, o, announced), "announced already, it is held")

	p.Candidates[0].Seats = 2
	require.NoError(t, planning.Check(p, o, atSeven(p, 0)), "two seats for Ann")
	require.ErrorContains(t, planning.Check(p, o, atSeven(p, 0, 1, 2)), "Host receives candidates of 4 seats at 19:00, and has room for 3")

	p.Apart = [][]int{{0, 1}}
	require.ErrorContains(t, planning.Check(p, o, atSeven(p, 0, 1)), "Host receives Ann and Ben together, who are to be kept apart")
	require.NoError(t, planning.Check(p, o, atSeven(p, 0)))
}

// What a problem with tables may not say.
func TestTheTablesOfAProblemAreValidated(t *testing.T) {
	t.Parallel()

	for want, change := range map[string]func(p *planning.Problem){
		"recruiter Host: negative fewest seats":                           func(p *planning.Problem) { p.Recruiters[0].MinCapacity = -1 },
		"recruiter Host: a sitting of 4 seats at least, and of 3 at most": func(p *planning.Problem) { p.Recruiters[0].MinCapacity = 4 },
		"recruiter Host: a sitting of 2 seats at least, and of 1 at most": func(p *planning.Problem) { p.Recruiters[0].Capacity, p.Recruiters[0].MinCapacity = 0, 2 },
		"candidate Ann: negative seats":                                   func(p *planning.Problem) { p.Candidates[0].Seats = -1 },
		"candidates apart: two at least, not 1":                           func(p *planning.Problem) { p.Apart = [][]int{{0}} },
		"candidates apart: unknown candidate 7":                           func(p *planning.Problem) { p.Apart = [][]int{{0, 7}} },
		"candidates apart: Ben is given twice":                            func(p *planning.Problem) { p.Apart = [][]int{{1, 0, 1}} },
		"recruiter Host: a fewest number of seats, and a team: the sitting": func(p *planning.Problem) {
			p.Recruiters[0].MinCapacity = 2
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Aide", Capacity: 3})
			p.Teams = [][]int{{0, 1}}
			p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0, Team: 1, Meeting: 1, Optional: true}, {Candidate: 0, Recruiter: 1, Team: 1, Meeting: 1, Optional: true}}
		},
	} {
		p, o := evening()
		change(p)
		require.ErrorContains(t, p.Validate(o), want)
	}
}

// A table is held with enough guests or not at all: with two hosts and
// three guests who may each go to either, two tables of two at least are
// one too many, and the three are together.
func TestATableIsHeldWithEnoughGuestsOrNotAtAll(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Monday", Capacity: 3, MinCapacity: 2}, {Name: "Tuesday", Capacity: 3, MinCapacity: 2}},
		Candidates: []planning.Candidate{{Name: "Ann"}, {Name: "Ben"}, {Name: "Cy"}},
	}
	for c := range 3 {
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0, Choice: 1}, planning.Request{Candidate: c, Recruiter: 1, Choice: 1})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(19, 0), End: clock(20, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings},
	}

	for seed := range uint64(20) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 300})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s), "seed %d", seed)
		require.Len(t, s.Interviews, 3, "seed %d", seed)
		require.Equal(t, s.Interviews[0].Recruiters, s.Interviews[1].Recruiters, "seed %d", seed)
		require.Equal(t, s.Interviews[0].Recruiters, s.Interviews[2].Recruiters, "seed %d", seed)
	}

	// Nobody is met when the two who may come are not enough.
	p.Recruiters[0].MinCapacity, p.Recruiters[1].MinCapacity = 3, 3
	p.Candidates[2].Availability = []planning.Interval{}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 300})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Empty(t, s.Interviews)
}

// Three rounds at two tables of two, four guests: everybody sits with
// everybody once, six pairs, and no more can be, which is proven.
func TestEverybodyMeetsEverybody(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour, MaxGap: planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MaxEncounters},
	}

	for round := range 3 {
		at := []planning.Interval{{Start: clock(9+round, 0), End: clock(10+round, 0)}}
		for table := range 2 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("round ", round, " table ", table), Capacity: 2, Availability: at})
		}
	}

	for c := range 4 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		for round := range 3 {
			for table := range 2 {
				p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 2*round + table, Choice: round + 1})
			}
		}
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 5000})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, 12, s.Scores[0].Value)
	require.Equal(t, 6, s.Scores[1].Value, "every pair")
	require.True(t, s.Scores[1].Proven)

	// Two of them kept apart: five pairs.
	p.Apart = [][]int{{0, 1}}

	s, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 5000})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.LessOrEqual(t, s.Scores[1].Value, 5)
}

// Two who sit together three times are one pair, in the schedule and in the
// search alike.
func TestAPairIsCountedOnce(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Candidates: []planning.Candidate{{Name: "Ann"}, {Name: "Ben"}}}
	for h := range 3 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("table ", h), Capacity: 2})
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h}, planning.Request{Candidate: 1, Recruiter: h})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan, planning.MaxEncounters},
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.Equal(t, 6, s.Scores[0].Value)
	require.Equal(t, 1, s.Scores[2].Value)

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 1, scores[2].Value)
}

// A table announced to one guest is held, and others may join it, but not
// one kept apart from them, nor more than it seats.
func TestAnAnnouncedTableMayBeJoined(t *testing.T) {
	t.Parallel()

	p, o := evening()
	p.Recruiters[0].MinCapacity = 3
	o.Day = []planning.Interval{{Start: clock(19, 0), End: clock(20, 0)}}

	start := atSeven(p, 0)
	start.Interviews[0].Fixed = true

	search := func() *planning.Schedule {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 200, Start: start})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))

		return s
	}

	require.Len(t, search().Interviews, 3)

	p.Apart = [][]int{{0, 1}}
	require.Len(t, search().Interviews, 2, "Ben is kept apart from Ann")

	p.Candidates[2].Seats = 3
	require.Len(t, search().Interviews, 1, "and there are two seats left, not three")
}

// What -check says of a table nobody can hold: the guests who ask for it
// are too few, or one takes more seats than there are.
func TestDoubtsAboutTables(t *testing.T) {
	t.Parallel()

	p, o := evening()
	p.Recruiters[0].MinCapacity = 3
	require.Empty(t, p.Doubts(o), "three guests, three seats")

	p.Candidates[2].Track = "other"
	require.Equal(t, []planning.Doubt{{
		About: "Host", Text: "holds a sitting with 3 seats taken at least, and those who ask for it take 2 together: none is ever held",
	}}, p.Doubts(o), "Cy is not of their track")

	p.Candidates[0].Seats = 2
	require.Empty(t, p.Doubts(o), "Ann takes two")

	p.Apart = [][]int{{0, 1}}
	require.Equal(t, []planning.Doubt{{
		About: "Host", Text: "holds a sitting with 3 seats taken at least, and those who ask for it take 2 together: none is ever held",
	}}, p.Doubts(o), "Ann and Ben never sit together, and Cy is of another track")

	p.Candidates[2].Track = ""
	require.Empty(t, p.Doubts(o), "Ann and Cy take three")

	p.Apart = [][]int{{0, 1}, {1, 2}}
	require.Empty(t, p.Doubts(o), "Ann and Cy still may")

	p.Apart = nil
	p.Candidates[2].Seats = 4
	require.Equal(t, []planning.Doubt{{About: "Cy", Text: "takes 4 seats, and Host has 3: the two never meet"}}, p.Doubts(o))
}

// dinner is one evening of tables of ten at most, one after the other at
// the same hour, and guests who may each go to any of them.
func dinner(guests, tables, least, tracks int) (*planning.Problem, planning.Options) {
	p := &planning.Problem{}
	for h := range tables {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("T", h), Capacity: 10, MinCapacity: least})
	}

	for c := range guests {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("g", c), Track: strconv.Itoa(c % tracks)})
		for h := range tables {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Choice: 1})
		}
	}

	return p, planning.Options{
		Day: []planning.Interval{{Start: clock(19, 0), End: clock(22, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxCompleteCandidates},
	}
}

// Nobody can open alone a table held with several guests at least, and the
// construction opens it whole: however many it takes, for guests who sit
// by track too, and for guests who must be there. It was once left to the
// moves, which try a few waiting guests at a time: a table of six at
// least was never held.
func TestATableOfAnySizeIsOpened(t *testing.T) {
	t.Parallel()

	for _, x := range []struct{ guests, tables, least, tracks, moves int }{
		{8, 1, 6, 1, 1}, {10, 1, 10, 1, 1}, {20, 2, 10, 1, 1}, {30, 6, 5, 6, 1}, {40, 8, 5, 8, 1}, {24, 4, 6, 4, 1},
		{24, 3, 8, 1, 2000}, // two tables of ten leave four guests: the moves share them out
	} {
		for seed := range uint64(5) {
			for _, required := range []bool{false, true} {
				p, o := dinner(x.guests, x.tables, x.least, x.tracks)
				for c := range p.Candidates {
					p.Candidates[c].Required = required
				}

				s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: x.moves})
				require.NoError(t, err, "%+v seed %d", x, seed)
				require.NoError(t, planning.Check(p, o, s), "%+v seed %d", x, seed)
				require.Len(t, s.Interviews, x.guests, "%+v seed %d", x, seed)
			}
		}
	}
}

// So does the start that brings the guests in half after half, each half
// at whole tables (see Profile.GrowStart).
func TestTheGrowingStartOpensTables(t *testing.T) {
	t.Parallel()

	pr := planning.DefaultProfile()
	pr.GrowStart = true

	for seed := range uint64(5) {
		p, o := dinner(40, 4, 10, 1)

		var first int

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{
			Seed: seed, Workers: 1, Iterations: 1, Profile: &pr,
			Progress: func(told planning.Progress) {
				if first == 0 {
					first = len(told.Schedule.Interviews)
				}
			},
		})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Len(t, s.Interviews, 40, "seed %d", seed)
		require.Equal(t, 40, first, "seed %d", seed)
	}
}

// A table opens where enough guests can come, and not at the first hour,
// where only some of them can.
func TestATableIsOpenedWhereEnoughCanCome(t *testing.T) {
	t.Parallel()

	p, o := dinner(8, 1, 7, 1)

	for c := range p.Candidates {
		switch {
		case c < 5:
		case c < 7:
			p.Candidates[c].Availability = []planning.Interval{{Start: clock(20, 0), End: clock(21, 0)}}
		default:
			p.Candidates[c].Availability = []planning.Interval{{Start: clock(19, 0), End: clock(20, 0)}}
		}
	}

	for seed := range uint64(5) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 1})
		require.NoError(t, err)
		require.Len(t, s.Interviews, 7, "seed %d", seed)

		for _, iv := range s.Interviews {
			require.Equal(t, clock(20, 0), iv.Start, "seed %d", seed)
		}
	}
}

// A guest leaves a table held with as many as came: that table is taken
// apart when the search starts again from its schedule, and told so; the
// other table and the interviews of somebody else stay as they were.
func TestOnlyTheTableThatIsTooSmallIsTakenApart(t *testing.T) {
	t.Parallel()

	p, o := dinner(8, 2, 4, 1)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Ada"})
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Zoe"})
	p.Requests = append(p.Requests, planning.Request{Candidate: 8, Recruiter: 2})

	start := &planning.Schedule{Step: time.Hour, Interviews: []planning.Interview{{
		Candidate: 8, Recruiters: []int{2}, Requests: []int{16}, Start: clock(20, 0), End: clock(21, 0),
	}}}
	for c := range 8 {
		start.Interviews = append(start.Interviews, planning.Interview{
			Candidate: c, Recruiters: []int{c / 4}, Requests: []int{2*c + c/4}, Start: clock(19, 0), End: clock(20, 0),
		})
	}

	kept, err := planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, kept.Schedule.Interviews, 9)

	p.Candidates[7].Availability = []planning.Interval{}

	kept, err = planning.Clean(p, o, start)
	require.NoError(t, err)
	require.Len(t, kept.Schedule.Interviews, 5, "Zoe and the first table")
	require.Len(t, kept.Dropped, 4)

	short := 0
	for _, d := range kept.Dropped {
		if strings.Contains(d.Reason, "a sitting of") {
			require.Contains(t, d.Reason, "short of the fewest seats it is held with")
			short++
		}
	}

	require.Equal(t, 3, short, "the three left at the second table")
}

// Of a group with one guest in two groups, one place counts: Ann, who takes
// two seats, comes without Ben and without Cy, who may come together.
func TestAGuestOfTwoGroupsCountsOnce(t *testing.T) {
	t.Parallel()

	p, o := evening()
	p.Recruiters[0].Capacity, p.Recruiters[0].MinCapacity = 4, 4
	p.Candidates[0].Seats = 2
	p.Apart = [][]int{{0, 1}, {0, 2}}

	require.Equal(t, []planning.Doubt{{
		About: "Host", Text: "holds a sitting with 4 seats taken at least, and those who ask for it take 3 together: none is ever held",
	}}, p.Doubts(o))
}

// Two rounds of tables of two bring four pairs together, and no more can
// be: the seats beside each guest are two, though three others come.
func TestTheSeatsBoundThePairs(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(11, 0)}}, Duration: time.Hour, MaxGap: planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MaxEncounters},
	}

	for h := range 4 {
		at := []planning.Interval{{Start: clock(9+h/2, 0), End: clock(10+h/2, 0)}}
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("table ", h), Capacity: 2, Availability: at})
	}

	for c := range 4 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("g", c)})
		for h := range 4 {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Choice: h/2 + 1})
		}
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 2000})
	require.NoError(t, err)
	require.Equal(t, 4, s.Scores[1].Value)
	require.True(t, s.Scores[1].Proven)
}

// What a schedule leaves to plan still keeps apart those it kept apart.
func TestWhatRemainsKeepsApart(t *testing.T) {
	t.Parallel()

	p, _ := evening()
	p.Apart = [][]int{{0, 1}}

	left := atSeven(p).Remaining(p)
	require.Equal(t, p.Apart, left.Apart)
}
