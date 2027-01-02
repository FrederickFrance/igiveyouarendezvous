package planning

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"
)

// Somebody who is not received asks why, and "the day was full" is no answer.
// An explanation here is contrastive: what would have to change, as little as
// it can, for them to be received (Junker, 2004, for the sets of constraints
// that cannot hold together; Korikov and Beck, 2021, for the least change that
// gives the answer asked for). It is not what the search thought, which has
// no reason to give, but a schedule each time: one that holds the candidate,
// with the change, keeps every rule, and may be used as it is.
//
// References:
//   - Junker, U. (2004). QuickXplain: Preferred explanations and relaxations
//     for over-constrained problems. In Proceedings of the Nineteenth National
//     Conference on Artificial Intelligence (pp. 167–172). AAAI Press.
//   - Korikov, A., & Beck, J. C. (2021). Counterfactual explanations via
//     inverse constraint programming. In L. D. Michel (Ed.), 27th International
//     Conference on Principles and Practice of Constraint Programming (CP 2021)
//     (LIPIcs, Vol. 210, 35:1–35:16). Schloss Dagstuhl.
//     https://doi.org/10.4230/LIPIcs.CP.2021.35

// Explanation tells what keeps a candidate out of a schedule.
type Explanation struct {
	// Candidate is who it is about.
	Candidate int
	// Received tells that the schedule holds all they need: there is
	// nothing to explain.
	Received bool
	// NeedsNothing tells that they have no meeting of their own that must be
	// held: guests, or the meetings of their organisation, which any delegate
	// may hold. There is nothing to explain either.
	NeedsNothing bool
	// Cut tells that the time ran out: what is missing below was perhaps not
	// looked for, Alone may be false for want of an answer, and fewer than
	// those called back may be enough.
	Cut bool
	// Alone tells that they can be received when nobody else is: what is
	// written of them and of those they meet holds together.
	Alone bool
	// Meetings are the meetings they need, and when each could be.
	Meetings []MeetingTimes
	// Ways are changes that would have them received, each of them enough,
	// in the order of WayKind, and none when none was found.
	Ways []Way
}

// MeetingTimes tells when a meeting could be held.
type MeetingTimes struct {
	// Requests are those of the meeting: one, or the alternatives of a
	// choice and the members of a team.
	Requests []int
	// Length is how long it lasts, the shortest of the alternatives.
	Length time.Duration
	// Together is when the candidate and the people of one of the requests
	// are all there, whoever they receive, outside the breaks; and Free when
	// those people receive nobody else, for long enough.
	Together, Free []Interval
	// Full are the recruiters, among those people, who hold as many meetings
	// as they may already (Recruiter.MaxMeetings).
	Full []int
}

// WayKind is what a Way changes.
type WayKind int

// The ways to have a candidate received, from the one that asks the least of
// the others.
const (
	// PlaceLeft changes nothing: there is a place in the schedule as it is.
	PlaceLeft WayKind = iota
	// CallingBack gives other times to some of the others (Called), all of
	// them being received still: the fewest found. When no single change is
	// enough, it may leave some out too (LeftOut).
	CallingBack
	// MoreHours has the candidate or a recruiter there at other times.
	MoreHours
	// LongerDay opens the day earlier, or closes it later (Times), for those
	// who have no hours of their own; when that is not enough, some of those
	// who have some are there longer too (There).
	LongerDay
	// MoreMeetings lets a recruiter hold more than Recruiter.MaxMeetings.
	MoreMeetings
	// MorePerDay lets a recruiter, or the candidate, have more interviews in a
	// day than their MaxPerDay.
	MorePerDay
	// MoreRooms adds a room.
	MoreRooms
	// LongerWait lets the candidate wait more than Options.MaxGap.
	LongerWait
	// InPlaceOf leaves somebody else out.
	InPlaceOf
)

// Way is one change that has the candidate received.
type Way struct {
	Kind WayKind
	// Schedule holds the candidate; the others are where they were, but for
	// those of Called and LeftOut.
	Schedule *Schedule
	// Called are the candidates who change times.
	Called []int
	// Rehoused are the candidates received at the same times, in another
	// room (see Problem.Rooms).
	Rehoused []int
	// Times are the hours the day gains (LongerDay).
	Times []Interval
	// There are those who are there longer: one of them or, when nobody is
	// enough alone, several (MoreHours); and those who have to be there when
	// the day is longer (LongerDay).
	There []Presence
	// Recruiter is who meets more people (MoreMeetings, MorePerDay), or -1:
	// the candidate, for MorePerDay.
	Recruiter int
	// LeftOut are the candidates who are not received any more.
	LeftOut []int
}

// Presence is somebody there out of the hours written for them.
type Presence struct {
	Recruiter int // or -1 for the candidate
	Times     []Interval
}

// extensions are how much longer somebody is asked to be there, at each end of
// their hours, one try after the other; the last is the whole of the days. A
// day is made longer by the others.
var extensions = []time.Duration{30 * time.Minute, time.Hour, 2 * time.Hour, 0}

// placingMoves is how long the search of a place for one candidate lasts,
// everybody else staying where they are.
const placingMoves = 300

// betterTimes is how long the search goes on once it calls back one candidate.
const betterTimes = 500 * time.Millisecond

// Explain tells why candidate c is not received in schedule s, by what would
// have them received. The interviews of s stay where they are, but where a way
// says otherwise, and those marked Fixed stay in every way.
//
// The search of a place among the others is short. That of the fewest
// candidates to call back is a whole Search, with the options so, in at most
// half of the time that is left: give it a limit (the context, Iterations or
// Patience). What is not found is not proven impossible.
func Explain(ctx context.Context, p *Problem, o Options, so SearchOptions, s *Schedule, c int) (*Explanation, error) {
	if c < 0 || c >= len(p.Candidates) {
		return nil, errors.New("planning: no such candidate")
	}

	if err := p.Validate(o); err != nil {
		return nil, err
	}

	if err := wellFormed(p, s); err != nil {
		return nil, err
	}

	full, err := p.withDefaults(o)
	if err != nil {
		return nil, err
	}

	e := newExplainer(p, o, full, s, c)
	out := &Explanation{Candidate: c, Received: e.complete[c]}

	if out.Received {
		return out, nil
	}

	out.Meetings = e.meetings()
	if out.NeedsNothing = len(out.Meetings) == 0; out.NeedsNothing {
		return out, nil
	}

	ctx = timely(ctx) // a time limit is seen where nothing preempts the search
	defer func() { out.Cut = out.Cut || ctx.Err() != nil }()

	if sched := e.place(ctx, e.p, e.o, e.others); sched != nil {
		out.Alone, out.Ways = true, e.way(PlaceLeft, sched)

		return out, nil
	}

	out.Alone = e.place(ctx, e.p, e.o, nil) != nil

	// The short ones first: calling back takes what time there is.
	hours := e.moreHours(ctx)
	out.Ways = slices.Concat(hours, e.longerDay(ctx, len(hours) == 0))

	if i := slices.IndexFunc(out.Ways, func(way Way) bool { return way.Kind == PlaceLeft }); i >= 0 {
		out.Alone, out.Ways = true, out.Ways[i:i+1]

		return out, nil
	}

	out.Ways = append(out.Ways, e.moreOf(ctx)...)

	if out.Alone {
		var back []Way

		back, out.Cut = e.callingBack(ctx, so, true)
		if len(back) > 0 && back[0].Kind == PlaceLeft { // there was a place after all
			out.Ways = back

			return out, nil
		}

		out.Ways = append(back, out.Ways...)

		// The room of somebody they have nobody in common with is of use only
		// if one more room is.
		room := slices.ContainsFunc(out.Ways, func(way Way) bool { return way.Kind == MoreRooms })
		out.Ways = append(out.Ways, e.inPlaceOf(ctx, room)...)

		if len(out.Ways) == 0 { // whatever it takes
			var cut bool

			out.Ways, cut = e.callingBack(ctx, so, false)
			out.Cut = out.Cut || cut
		}
	}

	return out, nil
}

// explainer looks for the ways to have candidate c received.
type explainer struct {
	p        *Problem // where only c, and those in the schedule, are to be received
	given    *Problem
	o, full  Options
	s        *Schedule
	c        int
	complete []bool
	others   []Interview // those of s, but those of c, all fixed; never nil, which is nobody else
}

func newExplainer(p *Problem, o, full Options, s *Schedule, c int) *explainer {
	e := &explainer{given: p, o: o, full: full, s: s, c: c, others: []Interview{}}

	held := make([]bool, len(p.Requests))
	in := make([]bool, len(p.Candidates))

	for _, iv := range s.Interviews {
		in[iv.Candidate] = true

		for _, r := range iv.Requests {
			held[r] = true
		}

		if iv.Candidate != c {
			iv.Fixed = true
			e.others = append(e.others, iv)
		}
	}

	e.complete = completeCandidates(p, held)

	// Nobody else who is left out is to take the place.
	q := *p
	q.Candidates = slices.Clone(p.Candidates)

	for k := range q.Candidates {
		q.Candidates[k].Required = k == c
		if k != c && !in[k] {
			q.Candidates[k].Availability = []Interval{}
		}
	}

	e.p = &q

	return e
}

// place looks for a schedule of problem p that holds candidate c with the
// interviews kept, which do not move, or with nobody else when kept is nil;
// nil when it finds none.
func (e *explainer) place(ctx context.Context, p *Problem, o Options, kept []Interview) *Schedule {
	if ctx.Err() != nil {
		return nil
	}

	if kept == nil { // alone
		q := *p
		q.Candidates, q.Recruiters = slices.Clone(p.Candidates), slices.Clone(p.Recruiters)

		for k := range q.Candidates {
			if k != e.c {
				q.Candidates[k].Availability = []Interval{}
			}
		}

		for h := range q.Recruiters { // the others there would make the number
			q.Recruiters[h].MinCapacity = 0
		}

		p = &q
	}

	o.Previous, o.MostCalled = nil, nil

	// Nothing to compare with, and the candidate comes first, being required.
	o.Objectives = slices.DeleteFunc(slices.Clone(e.full.Objectives), func(obj Objective) bool { return obj == MinChanges || obj == MinChangedAgendas })

	few := e.around(p, o, kept)

	tries := uint64(1)
	if kept == nil {
		tries = 3 // what is said of them alone is said for good
	}

	var (
		s   *Schedule
		err error
	)

	for seed := uint64(1); seed <= tries; seed++ {
		if s, err = Search(ctx, few.p, o, SearchOptions{Seed: seed, Iterations: placingMoves, Start: &Schedule{Interviews: few.kept}}); err == nil {
			break
		}
	}

	if err != nil {
		return nil
	}

	for _, iv := range few.kept { // a fixed plan that does not hold is planned again
		if !slices.ContainsFunc(s.Interviews, func(now Interview) bool {
			return now.Candidate == iv.Candidate && now.Start == iv.Start && slices.Equal(now.Requests, iv.Requests)
		}) {
			return nil
		}
	}

	out := e.asGiven(few.back(p, s, kept))
	if Check(p, o, out) != nil { // what is fixed for the search may be excused a rule, such as Recruiter.MinCapacity
		return nil
	}

	return out
}

// few is the part of a problem where a candidate may find a place: them, and
// those who meet the same people.
type few struct {
	p          *Problem
	kept       []Interview
	candidates []int // of few, which of the problem; nil when it is the whole
	requests   []int
}

// around returns the part of problem p that matters to candidate c when nobody
// else moves: the days of the people they may meet. It is the whole when
// the rooms, or something else, bind the candidates to each other (see bound).
func (e *explainer) around(p *Problem, o Options, kept []Interview) few {
	if len(p.Rooms) > 0 || o.Rooms > 0 || bound(p, o) {
		return few{p: p, kept: kept}
	}

	people := e.people()
	at := map[int]int{e.c: 0} // the candidates, by their place in few
	f := few{candidates: []int{e.c}}

	for _, iv := range kept {
		if _, known := at[iv.Candidate]; !known && slices.ContainsFunc(iv.Recruiters, func(h int) bool { return slices.Contains(people, h) }) {
			at[iv.Candidate] = len(f.candidates)
			f.candidates = append(f.candidates, iv.Candidate)
		}
	}

	q := *p
	q.Candidates, q.Requests = make([]Candidate, len(f.candidates)), nil

	for i, k := range f.candidates {
		q.Candidates[i] = p.Candidates[k]
	}

	now := map[int]int{}

	for r := range p.Requests {
		if k, in := at[p.Requests[r].Candidate]; in {
			now[r] = len(f.requests)
			f.requests = append(f.requests, r)
			q.Requests = append(q.Requests, p.Requests[r])
			q.Requests[len(q.Requests)-1].Candidate = k
		}
	}

	for _, iv := range kept {
		if k, in := at[iv.Candidate]; in {
			iv.Candidate, iv.Requests = k, slices.Clone(iv.Requests)
			for i, r := range iv.Requests {
				iv.Requests[i] = now[r]
			}

			f.kept = append(f.kept, iv)
		}
	}

	f.p = &q

	return f
}

// bound tells whether something binds candidates who meet nobody in common, but
// for the rooms: an order, an organisation, and so on.
func bound(p *Problem, o Options) bool {
	return o.BreakSpread != nil || len(p.Precedences) > 0 || len(p.Apart) > 0 || len(p.Organisations) > 0 || len(p.Links) > 0
}

// back returns the schedule of the whole problem that a schedule of few gives:
// with the interviews kept, and those of the candidate.
func (f few) back(p *Problem, s *Schedule, kept []Interview) *Schedule {
	if f.candidates == nil {
		return s
	}

	out := &Schedule{Interviews: slices.Clone(kept), Step: s.Step}

	for _, iv := range s.Interviews {
		if iv.Candidate == 0 {
			iv.Candidate, iv.Requests = f.candidates[0], slices.Clone(iv.Requests)
			for i, r := range iv.Requests {
				iv.Requests[i] = f.requests[r]
			}

			out.Interviews = append(out.Interviews, iv)
		}
	}

	slices.SortFunc(out.Interviews, func(a, b Interview) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Candidate, b.Candidate))
	})

	held := make([]bool, len(p.Requests))

	for _, iv := range out.Interviews {
		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	for r := range held {
		if !held[r] {
			out.Unscheduled = append(out.Unscheduled, r)
		}
	}

	return out
}

// asGiven returns schedule s with what was fixed in the schedule given, and
// nothing else.
func (e *explainer) asGiven(s *Schedule) *Schedule {
	out := &Schedule{Interviews: slices.Clone(s.Interviews), Unscheduled: slices.Clone(s.Unscheduled), Step: s.Step}

	for i := range out.Interviews {
		iv := &out.Interviews[i]
		iv.Fixed = slices.ContainsFunc(e.s.Interviews, func(was Interview) bool {
			return was.Fixed && was.Candidate == iv.Candidate && was.Start == iv.Start
		})
	}

	return out
}

// way makes a Way of a schedule found, or nothing of none.
func (e *explainer) way(kind WayKind, sched *Schedule) []Way {
	if sched == nil {
		return nil
	}

	return []Way{{Kind: kind, Schedule: sched, Recruiter: -1, Rehoused: e.rehoused(sched)}}
}

// rehoused lists the candidates whose interviews have the same times in
// another room.
func (e *explainer) rehoused(sched *Schedule) []int {
	var out []int

	for _, iv := range sched.Interviews {
		if !slices.Contains(out, iv.Candidate) && slices.ContainsFunc(e.s.Interviews, func(was Interview) bool {
			return was.Candidate == iv.Candidate && was.Start == iv.Start && was.Room > 0 && was.Room != iv.Room
		}) {
			out = append(out, iv.Candidate)
		}
	}

	slices.Sort(out)

	return out
}

// callingBack looks for the fewest candidates to give other times to, with
// all those received still received (all) or some left out, and everything
// else as written. It takes half of the time that is left at most, and tells
// whether that stopped it when there was something left to find: one candidate
// is the fewest there can be.
func (e *explainer) callingBack(ctx context.Context, so SearchOptions, all bool) ([]Way, bool) {
	if deadline, timed := ctx.Deadline(); timed {
		half, cancel := context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/2))
		defer cancel()

		ctx = timely(half)
	}

	q := *e.p
	q.Candidates = slices.Clone(e.p.Candidates)

	for k := range q.Candidates {
		q.Candidates[k].Required = k == e.c || e.complete[k] && (all || e.given.Candidates[k].Required)
	}

	nobody := 0
	o := e.o
	o.Previous, o.MostCalled = e.s, &nobody // nobody, or else as few as can be
	so.Start = &Schedule{Interviews: slices.DeleteFunc(slices.Clone(e.s.Interviews), func(iv Interview) bool { return iv.Candidate == e.c })}

	// One is the fewest there can be, with no place left: the search has a
	// moment more to give them the best times, and no longer. A number of
	// moves stays what it is, and its schedule the same.
	inner, cancel := context.WithCancel(ctx)
	defer cancel()

	short := &soon{Context: inner}

	var once sync.Once

	so.Progress = func(pr Progress) {
		if so.Iterations == 0 && len(called(e.p, e.s, pr.Schedule)) <= 1 {
			once.Do(func() {
				short.at.Store(time.Now().Add(betterTimes).UnixNano())
				time.AfterFunc(betterTimes, cancel)
			})
		}
	}

	s, err := Search(short, &q, o, so)
	if err != nil {
		return nil, ctx.Err() != nil
	}

	back := slices.DeleteFunc(called(e.p, e.s, s), func(k int) bool { return k == e.c })
	way := e.way(CallingBack, e.asGiven(s))
	way[0].Rehoused = slices.DeleteFunc(way[0].Rehoused, func(k int) bool { return slices.Contains(back, k) })

	if len(back) == 0 && len(way[0].Rehoused) == 0 {
		way[0].Kind = PlaceLeft
	}

	for _, k := range back {
		if slices.ContainsFunc(s.Interviews, func(iv Interview) bool { return iv.Candidate == k }) {
			way[0].Called = append(way[0].Called, k)
		} else {
			way[0].LeftOut = append(way[0].LeftOut, k)
		}
	}

	return way, ctx.Err() != nil && len(back) > 1
}

// people lists the recruiters that the candidate may meet, each once.
func (e *explainer) people() []int {
	var all []int

	for r := range e.p.Requests {
		if e.p.Requests[r].Candidate == e.c {
			all = append(all, r)
		}
	}

	return e.p.gather(all)
}

// moreHours asks the candidate, then each of those they may meet, to be there
// longer; and all of them when nobody is enough alone.
func (e *explainer) moreHours(ctx context.Context) []Way {
	var out []Way

	all := append([]int{-1}, e.people()...)
	for _, h := range all {
		out = append(out, e.longerDays(ctx, h)...)
	}

	if len(out) == 0 {
		out = e.longerDays(ctx, all...)
	}

	return out
}

// longerDay opens the days earlier and closes them later, for everybody who is
// there whenever the day allows it; and, when that is not enough (and too is
// true), for the candidate and those they may meet, whatever their hours.
func (e *explainer) longerDay(ctx context.Context, too bool) []Way {
	if ways := e.daysLonger(ctx, nil); ways != nil || !too {
		return ways
	}

	var written []int // those who have hours of their own

	for _, h := range append([]int{-1}, e.people()...) {
		if e.hours(h) != nil {
			written = append(written, h)
		}
	}

	if len(written) == 0 {
		return nil
	}

	return e.daysLonger(ctx, written)
}

// daysLonger makes the days longer at each end, and the hours of some people
// with them.
func (e *explainer) daysLonger(ctx context.Context, people []int) []Way {
	for _, by := range extensions[:len(extensions)-1] {
		o := e.o
		o.Day = wider(e.full.Day, by)

		q := e.withHours(people, func(own []Interval) []Interval { return wider(own, by) })

		ways := e.way(LongerDay, e.place(ctx, q, o, e.others))
		if ways == nil {
			continue
		}

		ways[0].Times = e.outside(ways[0].Schedule, -1, e.full.everyDay(e.full.Day))

		for _, h := range people {
			if times := e.outside(ways[0].Schedule, h, e.hours(h)); len(times) > 0 {
				ways[0].There = append(ways[0].There, Presence{Recruiter: h, Times: times})
			}
		}

		switch { // what was enough all along, and not found so
		case len(ways[0].Times) > 0:
		case len(ways[0].There) > 0:
			ways[0].Kind = MoreHours
		default:
			ways[0].Kind = PlaceLeft
		}

		return ways
	}

	return nil
}

// wider returns times with some more at each end, within a day.
func wider(times []Interval, by time.Duration) []Interval {
	out := make([]Interval, 0, len(times))

	for _, iv := range times {
		day := iv.Start / DayLength * DayLength
		out = append(out, Interval{max(day, iv.Start-by), min(day+DayLength, iv.End+by)})
	}

	return joined(out, nil)
}

// withHours returns the problem with other hours for some people.
func (e *explainer) withHours(people []int, hours func(own []Interval) []Interval) *Problem {
	q := *e.p
	q.Recruiters, q.Candidates = slices.Clone(e.p.Recruiters), slices.Clone(e.p.Candidates)

	for _, h := range people {
		if h < 0 {
			q.Candidates[e.c].Availability = hours(e.hours(h))
		} else {
			q.Recruiters[h].Availability = hours(e.hours(h))
		}
	}

	return &q
}

// hours returns the availability written of recruiter h, or of the candidate
// below zero.
func (e *explainer) hours(h int) []Interval {
	if h < 0 {
		return e.p.Candidates[e.c].Availability
	}

	return e.p.Recruiters[h].Availability
}

// longerDays asks some people to be there longer: half an hour at each end of
// their hours, then an hour, and so on.
func (e *explainer) longerDays(ctx context.Context, people ...int) []Way {
	people = slices.DeleteFunc(slices.Clone(people), func(h int) bool { return e.hours(h) == nil }) // all the hours of the days
	if len(people) == 0 {
		return nil
	}

	for _, by := range extensions {
		q := e.withHours(people, func(own []Interval) []Interval { return e.longer(own, by) })

		ways := e.way(MoreHours, e.place(ctx, q, e.o, e.others))
		if ways == nil {
			continue
		}

		for _, h := range people {
			if times := e.outside(ways[0].Schedule, h, e.hours(h)); len(times) > 0 {
				ways[0].There = append(ways[0].There, Presence{Recruiter: h, Times: times})
			}
		}

		if len(ways[0].There) == 0 {
			ways[0].Kind = PlaceLeft
		}

		return ways
	}

	return nil
}

// longer returns hours with some more at each end, within those of the days;
// nought is all of them.
func (e *explainer) longer(own []Interval, by time.Duration) []Interval {
	if by == 0 {
		return nil
	}

	out := []Interval{}
	for _, iv := range own {
		out = append(out, intersect([]Interval{{iv.Start - by, iv.End + by}}, e.full.everyDay(e.full.Day))...)
	}

	return out
}

// outside lists the times of the candidate's interviews, those with recruiter
// h when there is one, that are out of the hours written.
func (e *explainer) outside(s *Schedule, h int, own []Interval) []Interval {
	var out []Interval

	for _, iv := range s.Interviews {
		if iv.Candidate == e.c && (h < 0 || slices.Contains(iv.Recruiters, h)) {
			out = append(out, without([]Interval{{iv.Start, iv.End}}, availability(own, e.full))...)
		}
	}

	return joined(out, nil)
}

// moreOf lifts the limits written, one at a time: the meetings of each
// recruiter, the rooms, the wait.
func (e *explainer) moreOf(ctx context.Context) []Way {
	var out []Way

	for _, h := range e.people() {
		if e.p.Recruiters[h].MaxMeetings == 0 {
			continue
		}

		q := *e.p
		q.Recruiters = slices.Clone(e.p.Recruiters)
		q.Recruiters[h].MaxMeetings = 0

		ways := e.way(MoreMeetings, e.place(ctx, &q, e.o, e.others))
		for i := range ways {
			ways[i].Recruiter = h
		}

		out = append(out, ways...)
	}

	out = append(out, e.morePerDay(ctx)...)

	switch {
	case len(e.p.Rooms) > 0:
		q := *e.p
		q.Rooms = append(slices.Clone(e.p.Rooms), Room{Name: "one more room"})
		out = append(out, e.way(MoreRooms, e.place(ctx, &q, e.o, e.others))...)
	case e.o.Rooms > 0:
		o := e.o
		o.Rooms++
		out = append(out, e.way(MoreRooms, e.place(ctx, e.p, o, e.others))...)
	}

	if e.o.MaxGap.Duration != NoLimit {
		o := e.o
		o.MaxGap = Gap{Duration: NoLimit}
		out = append(out, e.way(LongerWait, e.place(ctx, e.p, o, e.others))...)
	}

	return out
}

// morePerDay lifts the most interviews in a day of the candidate, then of each
// recruiter they may meet.
func (e *explainer) morePerDay(ctx context.Context) []Way {
	var out []Way

	for _, h := range append([]int{-1}, e.people()...) {
		q := *e.p

		switch {
		case h < 0 && e.p.Candidates[e.c].MaxPerDay > 0:
			q.Candidates = slices.Clone(e.p.Candidates)
			q.Candidates[e.c].MaxPerDay = 0
		case h >= 0 && e.p.Recruiters[h].MaxPerDay > 0:
			q.Recruiters = slices.Clone(e.p.Recruiters)
			q.Recruiters[h].MaxPerDay = 0
		default:
			continue
		}

		ways := e.way(MorePerDay, e.place(ctx, &q, e.o, e.others))
		for i := range ways {
			ways[i].Recruiter = h
		}

		out = append(out, ways...)
	}

	return out
}

// inPlaceOf leaves the others out one at a time, those of the lowest priority
// first: those who meet somebody the candidate may meet, or anybody when a room
// is what is missing (room) or something else binds them (see bound). The candidates fixed or required stay.
func (e *explainer) inPlaceOf(ctx context.Context, room bool) []Way {
	var who []int

	people, all := e.people(), room || bound(e.p, e.o)

	for _, iv := range e.s.Interviews {
		if k := iv.Candidate; k != e.c && !slices.Contains(who, k) && !e.given.Candidates[k].Required &&
			(all || slices.ContainsFunc(iv.Recruiters, func(h int) bool { return slices.Contains(people, h) })) {
			who = append(who, k)
		}
	}

	slices.Sort(who)
	slices.SortStableFunc(who, func(a, b int) int { return e.p.priority(a) - e.p.priority(b) })

	var out []Way

	for _, k := range who {
		if slices.ContainsFunc(e.s.Interviews, func(iv Interview) bool { return iv.Candidate == k && iv.Fixed }) {
			continue
		}

		q := *e.p
		q.Candidates = slices.Clone(e.p.Candidates)
		q.Candidates[k].Availability = []Interval{}

		kept := slices.DeleteFunc(slices.Clone(e.others), func(iv Interview) bool { return iv.Candidate == k })
		if kept == nil {
			kept = []Interview{}
		}

		ways := e.way(InPlaceOf, e.place(ctx, &q, e.o, kept))
		for i := range ways {
			ways[i].LeftOut = []int{k}
		}

		out = append(out, ways...)
	}

	return out
}

// meetings tells when each meeting the candidate needs could be held.
func (e *explainer) meetings() []MeetingTimes {
	var out []MeetingTimes

	unit, _ := e.p.units()
	spare := e.p.spares()
	at := map[int]int{} // of a unit, its place in out
	breaks := e.full.everyDay(e.full.Breaks)

	for r := range e.p.Requests {
		req := &e.p.Requests[r]
		if req.Candidate != e.c || spare[r] { // a guest, or a meeting of their organisation
			continue
		}

		length := e.p.requestDuration(r, e.full)

		there := intersect(availability(e.p.Candidates[e.c].Availability, e.full), availability(req.Availability, e.full))
		for _, h := range e.p.people(r) {
			there = intersect(there, availability(e.p.Recruiters[h].Availability, e.full))
		}

		there = without(there, breaks)

		free := there
		for _, h := range e.p.people(r) {
			free = without(free, e.taken(h))
		}

		free = slices.DeleteFunc(slices.Clone(free), func(iv Interval) bool { return iv.End-iv.Start < length })

		var full []int

		for _, h := range e.p.people(r) {
			if most := e.p.Recruiters[h].MaxMeetings; most > 0 && e.met(h) >= most {
				full = append(full, h)
			}
		}

		k, known := at[unit[r]]
		if !known {
			at[unit[r]] = len(out)
			out = append(out, MeetingTimes{Requests: []int{r}, Length: length, Together: there, Free: free, Full: full})

			continue
		}

		m := &out[k]
		m.Requests = append(m.Requests, r)
		m.Full = append(m.Full, full...)
		m.Length = min(m.Length, length)
		m.Together, m.Free = joined(m.Together, there), joined(m.Free, free)
	}

	return out
}

// met counts the meetings of recruiter h with the others, as
// Recruiter.MaxMeetings does.
func (e *explainer) met(h int) int {
	n := 0

	for _, iv := range e.others {
		for _, r := range iv.Requests {
			if e.p.Requests[r].Recruiter == h {
				n++
			}
		}
	}

	return n
}

// taken lists the times when recruiter h can receive nobody else: each of
// their interviews or, when they have several desks or seats, the times when
// all are taken.
func (e *explainer) taken(h int) []Interval {
	most := max(1, e.p.Recruiters[h].Capacity) * max(1, e.p.Recruiters[h].Desks)

	var (
		mine []Interview
		out  []Interval
	)

	for _, iv := range e.others {
		if slices.Contains(iv.Recruiters, h) {
			mine = append(mine, iv)
		}
	}

	for _, iv := range mine {
		// Full from the start of one of them to the first end among those
		// held then, if they are as many as can be.
		end, seats := iv.End, 0

		for _, other := range mine {
			if other.Start <= iv.Start && iv.Start < other.End {
				seats += e.p.seatsTaken(other.Candidate)
				end = min(end, other.End)
			}
		}

		if most == 1 || seats >= most {
			out = append(out, Interval{iv.Start, end})
		}
	}

	return joined(out, nil)
}

// joined returns the times in one list or the other, sorted, those that touch
// being one.
func joined(a, b []Interval) []Interval {
	all := slices.Concat(a, b)
	slices.SortFunc(all, func(x, y Interval) int { return int(x.Start - y.Start) })

	var out []Interval

	for _, iv := range all {
		if n := len(out); n > 0 && iv.Start <= out[n-1].End {
			out[n-1].End = max(out[n-1].End, iv.End)
		} else {
			out = append(out, iv)
		}
	}

	return out
}
