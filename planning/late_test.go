package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const nobody = -1

// lateMorning is Ada's morning, half an hour each: a at nine, b at half past,
// then half an hour free, c at half past ten and d at eleven.
func lateMorning() (*planning.Problem, planning.Options, *planning.Schedule) {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}
	s := &planning.Schedule{}

	for c, at := range []time.Duration{clock(9, 0), clock(9, 30), clock(10, 30), clock(11, 0)} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
		s.Interviews = append(s.Interviews, planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: at, End: at + 30*time.Minute})
	}

	return p, planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: 30 * time.Minute}, s
}

func startsOf(s *planning.Schedule) map[int]string {
	out := map[int]string{}
	for _, iv := range s.Interviews {
		out[iv.Candidate] = planning.Clock(iv.Start)
	}

	return out
}

// Twenty minutes late with a: b waits, and the free half-hour takes it in.
func TestAFreeHalfHourTakesTheDelayIn(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 10), By: 20 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:50", 2: "10:30", 3: "11:00"}, startsOf(late.Schedule))
	require.Equal(t, []planning.Interview{told.Interviews[1]}, late.Moved)
	require.Equal(t, []planning.Interval{{Start: clock(9, 50), End: clock(10, 20)}}, late.To)
	require.Empty(t, late.Out)
	require.Equal(t, clock(9, 30), told.Interviews[1].Start, "the schedule given is left as it was")
}

// An hour and a half late, d would end past noon, when Ada leaves.
func TestWhatNoLongerFitsIsOut(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 10), By: 90 * time.Minute, Recruiter: 0, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "11:00", 2: "11:30"}, startsOf(late.Schedule))
	require.Equal(t, []planning.Interview{told.Interviews[3]}, late.Out)
	require.Equal(t, []int{3}, late.Schedule.Unscheduled)
	require.Equal(t, []string{"12:00-12:30 at best, out of the hours of d and Ada"}, late.Why)
}

// Nobody is with Ada at five past ten: the next one is late.
func TestTheNextOneIsLate(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(10, 5), By: 10 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:30", 2: "10:40", 3: "11:10"}, startsOf(late.Schedule))

	_, err = planning.Postpone(p, o, told, planning.Late{Now: clock(11, 30), By: 10 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.EqualError(t, err, "planning: no interview is under way or still to come that day for whoever is late")

	// Tomorrow's are not late.
	o.Days = 2
	told.Interviews[0].Start += planning.DayLength
	told.Interviews[0].End += planning.DayLength

	_, err = planning.Postpone(p, o, told, planning.Late{Now: clock(11, 30), By: 10 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.Error(t, err)
}

// c's train is forty minutes late: d, who is there, goes first, and nobody
// is out.
func TestTheOthersGoBeforeTheLateCandidate(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()
	p.Candidates[3].Availability = []planning.Interval{{Start: clock(11, 0), End: clock(11, 30)}}

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(10, 5), By: 40 * time.Minute, Recruiter: nobody, Candidate: 2})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:30", 2: "11:30", 3: "11:00"}, startsOf(late.Schedule))
	require.Equal(t, 3, late.After)
	require.Len(t, late.Moved, 1)

	p.Precedences = []planning.Precedence{{Before: 2, After: 3}} // but not when c has to come first

	late, err = planning.Postpone(p, o, told, planning.Late{Now: clock(10, 5), By: 40 * time.Minute, Recruiter: nobody, Candidate: 2})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:30", 2: "11:10"}, startsOf(late.Schedule))
	require.Equal(t, -1, late.After)
	require.Len(t, late.Out, 1)
}

// A candidate whose second interview is late waits before it, longer than
// max-gap and over the lunch when it has to be: the first one, whose
// recruiter is free, keeps its time.
func TestTheFirstInterviewKeepsItsTime(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 1}, {Candidate: 1, Recruiter: 0}, {Candidate: 1, Recruiter: 1}},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}}, Duration: 30 * time.Minute,
		Breaks: []planning.Interval{{Start: clock(10, 15), End: clock(13, 0)}},
	}
	told := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{1}, Requests: []int{0}, Start: clock(9, 0), End: clock(9, 30)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(9, 15), End: clock(9, 45)},
		{Candidate: 1, Recruiters: []int{1}, Requests: []int{2}, Start: clock(9, 45), End: clock(10, 15)},
	}}

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 10), By: 30 * time.Minute, Recruiter: 1, Candidate: nobody})
	require.NoError(t, err)
	require.Empty(t, late.Out)
	require.Equal(t, clock(9, 15), late.Schedule.Interviews[1].Start)
	require.Equal(t, clock(13, 0), late.Schedule.Interviews[2].Start)
}

// Two rooms, or two desks, that have no number: whoever comes waits for the
// first that is free, and not for the one of somebody else.
func TestAnyRoomThatIsFree(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{}
	told := &planning.Schedule{}

	for c, at := range []time.Duration{clock(9, 0), clock(9, 0), clock(10, 0), clock(10, 30)} {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + c))})
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: c})
		told.Interviews = append(told.Interviews, planning.Interview{Candidate: c, Recruiters: []int{c}, Requests: []int{c}, Start: at, End: at + time.Hour})
	}

	told.Interviews[1].End = clock(9, 30) // as written once, whatever the duration now
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour, Rooms: 2}
	l := planning.Late{Now: clock(9, 50), By: 45 * time.Minute, Recruiter: 0, Candidate: nobody}

	late, err := planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:00", 2: "10:00", 3: "10:45"}, startsOf(late.Schedule), "c takes the room of b, and d the one of a")

	o.Rooms = 0
	p.Rooms = []planning.Room{{Name: "Hopper"}, {Name: "Monet"}} // and the plan names rooms that are gone

	late, err = planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:00", 2: "10:00", 3: "10:45"}, startsOf(late.Schedule))
}

// Ann is late for a sitting. Zoe and Max are there: with time for it they
// wait for her, and otherwise the sitting begins without her. And nobody
// goes before her whom Zoe is to meet after.
func TestASittingAndTheOneWhoIsLate(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Capacity: 3}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "Ann"}, {Name: "Zoe"}, {Name: "Max"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0, Rank: 1}, {Candidate: 2, Recruiter: 0}, {Candidate: 1, Recruiter: 1, Rank: 2},
		},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}
	told := &planning.Schedule{}

	for c := range 3 {
		told.Interviews = append(told.Interviews, planning.Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: clock(9, 0), End: clock(10, 0)})
	}

	told.Interviews = append(told.Interviews, planning.Interview{Candidate: 1, Recruiters: []int{1}, Requests: []int{3}, Start: clock(10, 0), End: clock(11, 0)})
	l := planning.Late{Now: clock(8, 50), By: 20 * time.Minute, Recruiter: nobody, Candidate: 0}

	starts := func(s *planning.Schedule) []string {
		var out []string
		for _, iv := range s.Interviews {
			out = append(out, p.Candidates[iv.Candidate].Name+" "+planning.Clock(iv.Start))
		}

		return out
	}

	late, err := planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Equal(t, []string{"Ann 09:20", "Zoe 09:20", "Max 09:20", "Zoe 10:20"}, starts(late.Schedule))
	require.Equal(t, -1, late.After)

	p.Recruiters[0].Availability = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}

	late, err = planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Equal(t, []string{"Zoe 09:00", "Max 09:00", "Zoe 10:00"}, starts(late.Schedule))
	require.Equal(t, []planning.Interview{told.Interviews[0]}, late.Out)
	require.Equal(t, []string{"late, and the others begin without them"}, late.Why)

	p.Recruiters[0].MinCapacity = 3 // the sitting is not held for two

	late, err = planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Len(t, late.Out, 3)
}

// Ann is late for the sitting because the one before ends late: with Ada gone
// at eleven, the others begin without her all the same, and without Max too,
// who was with her.
func TestASittingDoesNotWaitForTheInterviewBefore(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada", Capacity: 3, Availability: []planning.Interval{{Start: clock(10, 0), End: clock(11, 0)}}}, {Name: "Bob"}, {Name: "Cid"}},
		Candidates: []planning.Candidate{{Name: "Ann"}, {Name: "Zoe"}, {Name: "Max"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 1}, {Candidate: 2, Recruiter: 2}, {Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0},
		},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}
	at := func(c, h, r int, start time.Duration) planning.Interview {
		return planning.Interview{Candidate: c, Recruiters: []int{h}, Requests: []int{r}, Start: start, End: start + time.Hour}
	}
	told := &planning.Schedule{Interviews: []planning.Interview{
		at(0, 1, 0, clock(9, 0)), at(2, 2, 1, clock(9, 0)), at(0, 0, 2, clock(10, 0)), at(1, 0, 3, clock(10, 0)), at(2, 0, 4, clock(10, 0)),
	}}

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 30), By: 10 * time.Minute, Recruiter: 1, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, []planning.Interview{told.Interviews[2]}, late.Out)
	require.Empty(t, late.Moved)

	late, err = planning.Postpone(p, o, told, planning.Late{Now: clock(9, 30), By: 10 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, []planning.Interview{told.Interviews[2], told.Interviews[4]}, late.Out, "one, then the other")
	require.Equal(t, []string{"late, and the others begin without them", "late, and the others begin without them"}, late.Why)
	require.Empty(t, late.Moved)
}

// Those who sit together stay together, and those who share a room, a desk
// or nobody wait for what they share alone.
func TestWhatIsSharedIsWaitedFor(t *testing.T) {
	t.Parallel()

	day := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}, Duration: time.Hour}
	l := planning.Late{Now: clock(9, 0), By: 15 * time.Minute, Recruiter: 0, Candidate: nobody}
	four := func(recruiters ...int) (*planning.Problem, *planning.Schedule) {
		p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bob"}, {Name: "Cid"}}}
		s := &planning.Schedule{}

		for c, h := range recruiters {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
			at := clock(9+c/2, 0)
			s.Interviews = append(s.Interviews, planning.Interview{Candidate: c, Recruiters: []int{h}, Requests: []int{c}, Start: at, End: at + time.Hour})
		}

		return p, s
	}

	p, told := four(0, 1, 2, 1)
	late, err := planning.Postpone(p, day, told, l)
	require.NoError(t, err)
	require.Empty(t, late.Moved, "Ada receives nobody else")

	rooms := day
	rooms.Rooms = 2

	late, err = planning.Postpone(p, rooms, told, l)
	require.NoError(t, err)
	require.Len(t, late.Moved, 1, "two rooms, and one of them is still taken")

	p.Rooms = []planning.Room{{Name: "Hopper"}, {Name: "Monet"}}
	for i, room := range []int{1, 2, 2, 1} {
		told.Interviews[i].Room = room
	}

	late, err = planning.Postpone(p, day, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:00", 2: "10:00", 3: "10:15"}, startsOf(late.Schedule), "d waits for Hopper")

	p, told = four(0, 0, 0, 0)
	p.Recruiters[0].Capacity = 2

	late, err = planning.Postpone(p, day, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:00", 2: "10:15", 3: "10:15"}, startsOf(late.Schedule), "one sitting after the other")

	p.Recruiters[0].Capacity, p.Recruiters[0].Desks = 0, 2
	for i := range told.Interviews {
		told.Interviews[i].Desk = i%2 + 1
	}

	l.Recruiter, l.Candidate = nobody, 1

	late, err = planning.Postpone(p, day, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:00", 2: "10:00", 3: "10:15"}, startsOf(late.Schedule), "the second desk alone")
}

// The time between two interviews of a recruiter, and their journeys, are
// kept; the other days are left alone.
func TestTheGapsAreKept(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()
	p.Recruiters[0].MinGap = 5 * time.Minute
	p.Candidates[2].Place, p.Candidates[3].Place = "Lille", "Roubaix"
	p.Travel = planning.Travel{Journeys: []planning.Journey{{From: "Lille", To: "Roubaix", Duration: 10 * time.Minute}}}
	o.Days = 2
	told.Interviews[0].Start += planning.DayLength
	told.Interviews[0].End += planning.DayLength
	told.Interviews[3].Start, told.Interviews[3].End = clock(11, 15), clock(11, 45)

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 40), By: 40 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:30", 2: "10:45", 3: "11:30"}, startsOf(late.Schedule))
}

func TestWhatPostponeRefuses(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()
	good := planning.Late{Now: clock(9, 10), By: time.Minute, Recruiter: nobody, Candidate: nobody}

	for want, change := range map[string]func(*planning.Late){
		"a delay is more than nothing":      func(l *planning.Late) { l.By = 0 },
		"the time it is is out of":          func(l *planning.Late) { l.Now = planning.DayLength },
		"nobody is late under that number":  func(l *planning.Late) { l.Candidate = 9 },
		"nobody is late under that number ": func(l *planning.Late) { l.Recruiter = 9 },
	} {
		l := good
		change(&l)

		_, err := planning.Postpone(p, o, told, l)
		require.ErrorContains(t, err, want[:len(want)-1])
	}

	_, err := planning.Postpone(p, o, nil, good)
	require.Error(t, err)

	told.Interviews[0].Candidate = 9
	_, err = planning.Postpone(p, o, told, good)
	require.Error(t, err)
}

// On small days drawn at random, the day set again keeps the rules, and no
// other that keeps the order, tried one after the other every five minutes,
// starts any interview earlier.
func TestNothingStartsEarlierThatKeepsTheOrder(t *testing.T) {
	t.Parallel()

	tried := 0

	for seed := range uint64(400) {
		rnd := rand.New(rand.NewPCG(seed, 91))

		p := &planning.Problem{}
		for h := range 2 {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: string(rune('A' + h)), MinGap: time.Duration(rnd.IntN(2)*5) * time.Minute})
		}

		for c := range 3 {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
			for h := range 2 {
				if rnd.IntN(3) > 0 {
					p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h})
				}
			}
		}

		o := planning.Options{
			Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 30+5*rnd.IntN(4))}}, Duration: 15 * time.Minute, Step: 5 * time.Minute,
			Breaks: []planning.Interval{{Start: clock(9, 45), End: clock(9, 50+5*rnd.IntN(2))}},
			MaxGap: planning.Gap{Duration: []time.Duration{0, 10 * time.Minute, planning.NoLimit}[rnd.IntN(3)]},
		}

		told, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 60, Workers: 1})
		require.NoError(t, err)

		if len(told.Interviews) == 0 {
			continue
		}

		l := planning.Late{Now: told.Interviews[0].Start - time.Minute + time.Duration(rnd.IntN(30))*time.Minute, By: time.Duration(5+5*rnd.IntN(4)) * time.Minute, Recruiter: rnd.IntN(3) - 1, Candidate: nobody}

		late, err := planning.Postpone(p, o, told, l)
		if err != nil {
			continue // nobody left who is late
		}

		tried++

		d := lateRules{p: p, o: o, told: kept(told, late), l: l}
		starts := make([]time.Duration, len(d.told))

		for i, iv := range d.told {
			at := indexOf(late, iv)
			starts[i] = late.Schedule.Interviews[at].Start
		}

		require.True(t, d.keeps(starts), "seed %d: %v", seed, late)
		require.Equal(t, starts, d.least(), "seed %d", seed)
	}

	require.Greater(t, tried, 200)
}

// kept lists the interviews told that are not out, by start.
func kept(told *planning.Schedule, late *planning.Postponed) []planning.Interview {
	var out []planning.Interview

	for _, iv := range told.Interviews {
		if !holdsSame(late.Out, iv) {
			out = append(out, iv)
		}
	}

	return out
}

func holdsSame(list []planning.Interview, iv planning.Interview) bool {
	for _, x := range list {
		if x.Requests[0] == iv.Requests[0] {
			return true
		}
	}

	return false
}

func indexOf(late *planning.Postponed, iv planning.Interview) int {
	for i, x := range late.Schedule.Interviews {
		if x.Requests[0] == iv.Requests[0] {
			return i
		}
	}

	return -1
}

// lateRules is the rules of a late day, written again.
type lateRules struct {
	p    *planning.Problem
	o    planning.Options
	told []planning.Interview
	l    planning.Late
}

func (d lateRules) begun(i int) bool { return d.told[i].Start <= d.l.Now }

func (d lateRules) with(i int) bool {
	return d.l.Recruiter < 0 || d.told[i].Recruiters[0] == d.l.Recruiter
}

// late tells the interviews that are late themselves.
func (d lateRules) late(i int) bool {
	underWay := false

	for k, iv := range d.told {
		underWay = underWay || d.begun(k) && iv.End > d.l.Now && d.with(k)
	}

	if underWay {
		return d.begun(i) && d.told[i].End > d.l.Now && d.with(i)
	}

	if d.begun(i) || !d.with(i) {
		return false
	}

	for k, iv := range d.told {
		if !d.begun(k) && d.with(k) && iv.Start < d.told[i].Start {
			return false
		}
	}

	return true
}

func (d lateRules) keeps(at []time.Duration) bool {
	length := d.o.Duration

	for i, iv := range d.told {
		if d.begun(i) {
			if at[i] != iv.Start {
				return false
			}

			continue
		}

		b := d.o.Breaks[0]
		if at[i] < iv.Start || d.late(i) && at[i] < iv.Start+d.l.By || at[i]+length > d.o.Day[0].End || at[i] < b.End && b.Start < at[i]+length {
			return false
		}
	}

	for i, a := range d.told {
		for k, b := range d.told {
			if a.Start >= b.Start || d.begun(k) {
				continue
			}

			end := at[i] + length
			if d.begun(i) && d.late(i) {
				end += d.l.By
			}

			if a.Recruiters[0] == b.Recruiters[0] && at[k] < end+d.p.Recruiters[a.Recruiters[0]].MinGap {
				return false
			}

			if a.Candidate != b.Candidate {
				continue
			}

			if at[k] < end {
				return false
			}
		}
	}

	return true
}

// least returns the least start of each interview among all the days that
// keep the rules.
func (d lateRules) least() []time.Duration {
	var best []time.Duration

	at := make([]time.Duration, len(d.told))

	var try func(i int)

	try = func(i int) {
		if i == len(at) {
			if !d.keeps(at) {
				return
			}

			if best == nil {
				best = append(best, at...)
			}

			for k := range at {
				best[k] = min(best[k], at[k])
			}

			return
		}

		last := d.o.Day[0].End - d.o.Duration
		if d.begun(i) {
			last = d.told[i].Start
		}

		for at[i] = d.told[i].Start; at[i] <= last; at[i] += 5 * time.Minute {
			try(i + 1)
		}
	}

	try(0)

	return best
}

// Whoever leaves, a room taken back, the times of the meeting itself and the
// way home: each of them says until when the last interview may be held.
func TestEverybodysHoursAreKept(t *testing.T) {
	t.Parallel()

	until := []planning.Interval{{Start: clock(9, 0), End: clock(11, 35)}}
	home := planning.Travel{Journeys: []planning.Journey{{From: "Lille", To: "Lyon", Duration: 30 * time.Minute}}}

	for name, change := range map[string]func(*planning.Problem, *planning.Schedule){
		"a day that ends later": func(*planning.Problem, *planning.Schedule) {},
		"Ada":                   func(p *planning.Problem, _ *planning.Schedule) { p.Recruiters[0].Availability = until },
		"d":                     func(p *planning.Problem, _ *planning.Schedule) { p.Candidates[3].Availability = until },
		"the meeting":           func(p *planning.Problem, _ *planning.Schedule) { p.Requests[3].Availability = until },
		"Hopper": func(p *planning.Problem, s *planning.Schedule) {
			p.Rooms = []planning.Room{{Name: "Hopper", Availability: until}, {Name: "Monet"}}
			for i := range s.Interviews {
				s.Interviews[i].Room = 2 - i/3
			}
		},
		"the way home": func(p *planning.Problem, _ *planning.Schedule) {
			p.Travel = home
			p.Candidates[3].Place = "Lille"
			p.Recruiters[0].Bases = &planning.Bases{EndsAt: []string{"Lyon"}}
		},
	} {
		p, o, told := lateMorning()
		change(p, told)

		late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(10, 35), By: 10 * time.Minute, Recruiter: nobody, Candidate: nobody})
		require.NoError(t, err, name)

		if name == "a day that ends later" {
			require.Empty(t, late.Out)

			continue
		}

		require.Equal(t, []planning.Interview{told.Interviews[3]}, late.Out, name)
	}
}

// Two people who can go first, at the same price but for whom to tell: the
// fewest are told, rather than the least time lost.
func TestTheFewestAreTold(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()
	o.Day[0].End = clock(17, 0)

	// c is an hour late: d goes first, and c after d; the order kept would
	// have moved both.
	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(10, 5), By: 20 * time.Minute, Recruiter: nobody, Candidate: 2})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:30", 2: "11:30", 3: "11:00"}, startsOf(late.Schedule))
	require.Len(t, late.Moved, 1)
}

// b is not to begin before a is over, with another recruiter: b waits.
func TestTheOneWhoComesAfterWaits(t *testing.T) {
	t.Parallel()

	p, o, told := lateMorning()
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Bob"})
	p.Requests[1].Recruiter = 1
	told.Interviews[1].Recruiters = []int{1}
	l := planning.Late{Now: clock(9, 10), By: 20 * time.Minute, Recruiter: 0, Candidate: nobody}

	late, err := planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Empty(t, late.Moved)

	p.Precedences = []planning.Precedence{{Before: 0, After: 1}}

	late, err = planning.Postpone(p, o, told, l)
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "09:50", 2: "10:30", 3: "11:00"}, startsOf(late.Schedule))
}

// Two rooms. Ada and Eve are late together; then each receives somebody for
// half an hour, at once. Bob, whose hour would begin in the free room just
// before them, has to let both go by.
func TestARoomIsFreeUntilTheEnd(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Eve"}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "x"}, {Name: "y"}, {Name: "b"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, With: []int{1}, Meeting: 1}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 1}, {Candidate: 3, Recruiter: 2},
		},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(14, 0)}}, Duration: time.Hour, Rooms: 2}
	told := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
		{Candidate: 1, Recruiters: []int{0}, Requests: []int{1}, Start: clock(10, 0), End: clock(10, 30)},
		{Candidate: 2, Recruiters: []int{1}, Requests: []int{2}, Start: clock(10, 0), End: clock(10, 30)},
		{Candidate: 3, Recruiters: []int{2}, Requests: []int{3}, Start: clock(10, 30), End: clock(11, 30)},
	}}

	late, err := planning.Postpone(p, o, told, planning.Late{Now: clock(9, 30), By: 45 * time.Minute, Recruiter: nobody, Candidate: nobody})
	require.NoError(t, err)
	require.Equal(t, map[int]string{0: "09:00", 1: "10:45", 2: "10:45", 3: "11:15"}, startsOf(late.Schedule))
}
