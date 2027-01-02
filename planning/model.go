package planning

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"
)

const (
	// maxOptionsPerGroup bounds the number of ways to combine the
	// requests that one candidate may group together.
	maxOptionsPerGroup = 4096
	// maxSlots bounds the size of the time grid, over the period.
	maxSlots = 20000
	// journeyRounding is the precision of the journeys on the time grid.
	journeyRounding = 5 * time.Minute
)

// grid is the discretised period: every day has perDay slots of step from
// the time of day start, and slot t covers [time(t), time(t)+step) on day
// t/perDay. The nights are left out.
type grid struct {
	start  time.Duration // time of day of the first slot of every day
	step   time.Duration
	perDay int
	slots  int // days * perDay
}

// time returns the start of slot t, from the midnight of the first day.
func (g grid) time(t int) time.Duration {
	return time.Duration(t/g.perDay)*DayLength + g.start + time.Duration(t%g.perDay)*g.step
}

// end returns the end of length slots from slot t, within its day.
func (g grid) end(t, length int) time.Duration {
	return g.time(t) + time.Duration(length)*g.step
}

// day returns the day of slot t.
func (g grid) day(t int) int {
	return t / g.perDay
}

// slot returns the slot starting at time t, or false when t is off the grid.
func (g grid) slot(t time.Duration) (int, bool) {
	if g.perDay == 0 || t < 0 {
		return 0, false
	}

	d := dayOf(t)
	offset := t - time.Duration(d)*DayLength - g.start

	if offset < 0 || offset%g.step != 0 || int(offset/g.step) >= g.perDay || d*g.perDay >= g.slots {
		return 0, false
	}

	return d*g.perDay + int(offset/g.step), true
}

// mask tells, for each slot, whether it lies inside the intervals.
func (g grid) mask(intervals []Interval) []bool {
	m := make([]bool, g.slots)
	for t := range m {
		m[t] = inside(intervals, g.time(t), g.time(t)+g.step)
	}

	return m
}

// masks returns the mask of each of the lists of intervals.
func (g grid) masks(lists [][]Interval) [][]bool {
	out := make([][]bool, len(lists))
	for i := range lists {
		out[i] = g.mask(lists[i])
	}

	return out
}

// timesOfDay returns the times of day of an interval, from the midnight of
// its day.
func timesOfDay(iv Interval) (time.Duration, time.Duration) {
	midnight := time.Duration(iv.Day()) * DayLength

	return iv.Start - midnight, iv.End - midnight
}

// instance is a problem with its options resolved and every time converted
// to slots.
type instance struct {
	p        *Problem
	o        Options
	g        grid
	availC   [][]bool // [candidate][slot]
	freeRuns [][]run  // [candidate]: the runs of free slots, one session each, for MinCandidateStays
	availR   [][]bool // [recruiter][slot]
	// availRoom is when each room may be used (see Problem.Rooms).
	availRoom [][]bool // [room][slot]
	// bases[h][d] is where recruiter h starts and ends day d, and when
	// their day starts and ends (see Recruiter.Bases); nil for a
	// recruiter without any.
	bases [][]dayBase
	// unreached[r] tells that some meeting holding request r has a time
	// when everybody is free, which the journey from where a day starts,
	// or to where it ends, forbids (see based): nil without such a place.
	unreached   []bool
	unhoused    []bool   // [request]: the same, for want of a room (see Schedule.NoRoom)
	availQ      [][]bool // [request][slot], nil when the request has no availability of its own
	day         []int    // [slot]: its day
	minute      []int    // [slot]: its start, in minutes from the midnight of the first day
	stepMinutes int      // the length of a slot
	slotFrom    []int32  // [minute]: the first slot that starts then or later (see firstSlot)
	session     []int    // [slot]: part of a day between breaks, -1 during a break
	sessions    int      // number of sessions
	requestsOf  [][]int  // requests of each candidate
	options     []option
	comps       map[string]int32 // the compositions of the team interviews, by team and recruiters (see compOf)
	compCap     []int            // [composition]: how many candidates it seats at once; 0 for none, outside the teams
	fairKept    fairCache        // the same with the interviews kept as they are
	uses        useCache         // what the criteria take at least of everybody (see leastUse)
	hours       hoursCache       // what the hours of the recruiters let be held at most (see hoursBound)
	pairs       sync.Once        // guards mostPairs
	mostPairs   int              // the most pairs who meet, for MaxEncounters (see mostEncounters)
	fair        fairCache        // the evenest sharings of the networks of the shares (see fairShares)
	crit        []criterion      // the objectives, MaxPriorities and MaxUrgency expanded by level
	trips       journeys         // the journeys between the places of the candidates
	travel      bool             // some journey takes time
}

// option is one possible interview: some requests of a candidate held
// together, at one of the possible starts.
type option struct {
	candidate  int
	requests   []int
	recruiters []int
	length     int    // slots
	starts     []int  // slots where everybody involved is available
	open       bitset // the same, as a set
	place      int    // where it is held (see journeys.placeOfRequests), -1 nowhere in particular
	guests     int    // its guests (see MaxGuestTime): optional requests outside the teams
	members    int    // the members of a team it holds (see MaxTeamMembers)
	comp       int32  // its composition, for a team (see compOf); 0 outside the teams
}

// meetings returns what MaxMeetings counts of the option: its requests, a
// team counting one, whoever came.
func (o *option) meetings() int {
	if o.members == 0 {
		return len(o.requests)
	}

	return len(o.requests) - o.members + 1
}

// compOf returns the composition of an interview with team k (from 1)
// made of recruiters, sorted: the number its sittings share, so that only
// the same members of the same team sit together. It is numbered from 1 on
// first sight, and seats the least of the capacities of its members (see
// Problem.Teams). Outside the teams (k = 0), it is 0.
func (in *instance) compOf(k int, recruiters []int) int32 {
	if k == 0 {
		return 0
	}

	key := fmt.Sprint(k, recruiters)
	if c, ok := in.comps[key]; ok {
		return c
	}

	if in.comps == nil {
		in.comps, in.compCap = map[string]int32{}, []int{0}
	}

	seats := math.MaxInt
	for _, h := range recruiters {
		seats = min(seats, max(1, in.p.Recruiters[h].Capacity))
	}

	c := int32(len(in.compCap)) //nolint:gosec // as many compositions as options at most
	in.comps[key] = c
	in.compCap = append(in.compCap, seats)

	return c
}

// MaxInterviews is the most interviews a candidate may hold: their meetings
// and choices count one each, whatever they hold. The parts of a candidate
// are the bits of one uint64 in the search: which are held,
// needed, or to come first is then one operation on a word, asked millions
// of times while a candidate is inserted. The instance checks it, so that
// Validate says it and not only Search.
//
// TODO: to lift the limit, a wider set of bits in place of every uint64 of
// parts (optMask, fullMask, needMask, possible, before, higher, and the
// masks the explorations carry).
const MaxInterviews = 64

// slotsFrom returns, for each minute up to the start of the last slot, the
// first slot that starts then or later (see instance.firstSlot), from the
// starts of the slots, in minutes.
func slotsFrom(minute []int) []int32 {
	if len(minute) == 0 {
		return nil
	}

	out := make([]int32, minute[len(minute)-1]+1)

	for m, t := 0, 0; m < len(out); m++ {
		for minute[t] < m {
			t++
		}

		out[m] = int32(t)
	}

	return out
}

func newInstance(p *Problem, opts Options) (*instance, error) {
	o, err := p.withDefaults(opts)
	if err != nil {
		return nil, err
	}

	if err := p.check(o); err != nil {
		return nil, err
	}

	in := &instance{p: p, o: o, crit: searchCriteria(p, o), trips: p.journeys()}
	in.travel = in.trips.needed()

	// Everything the grid must represent exactly, as times of day. A step
	// given must hold the lengths in use only: the default length of the
	// options, or of a recruiter, that no request falls back on is no
	// reason to refuse it. The step found keeps them all, as it always has,
	// the grid and the schedules it gives staying what they were.
	keep := p.lengthsToHold(o)

	var values []gridValue
	if keep(o.Duration) {
		values = append(values, gridValue{o.Duration, "the length of the interviews"})
	}

	first, last := time.Duration(math.MaxInt64), time.Duration(0)

	addIntervals := func(intervals []Interval, whose string) {
		for _, iv := range intervals {
			start, end := timesOfDay(iv)
			values = append(values, gridValue{start, whose}, gridValue{end, whose})
			first, last = min(first, start), max(last, end)
		}
	}

	recAvail := make([][]Interval, len(p.Recruiters))
	for h := range p.Recruiters {
		recAvail[h] = availability(p.Recruiters[h].Availability, o)
		addIntervals(recAvail[h], "the times of "+p.Recruiters[h].Name)

		if keep(p.duration(h, o)) {
			values = append(values, gridValue{p.duration(h, o), "the length of the interviews of " + p.Recruiters[h].Name})
		}
	}

	roomAvail, roomValues := p.roomTimes(o)
	values = append(values, roomValues...)

	candAvail := make([][]Interval, len(p.Candidates))
	for c := range p.Candidates {
		candAvail[c] = availability(p.Candidates[c].Availability, o)
		addIntervals(candAvail[c], "the times of "+p.Candidates[c].Name)

		if d := p.Candidates[c].Duration; d > 0 {
			values = append(values, gridValue{d, "the length of the interviews of " + p.Candidates[c].Name})
		}
	}

	for _, b := range o.Breaks {
		values = append(values, gridValue{b.Start, "the breaks"}, gridValue{b.End, "the breaks"})
	}

	reqAvail := make([][]Interval, len(p.Requests))
	for i := range p.Requests {
		r := &p.Requests[i]
		meeting := "the meeting of " + p.Candidates[r.Candidate].Name + " with " + p.Recruiters[r.Recruiter].Name

		if r.Duration > 0 {
			values = append(values, gridValue{r.Duration, "the length of " + meeting})
		}

		if r.Availability != nil {
			// Given, it is the only times the request may be held, and
			// stays given when none of them is in the period: nil would be
			// no availability of its own, and the request held at any time.
			reqAvail[i] = append([]Interval{}, availability(r.Availability, o)...)
			addIntervals(reqAvail[i], "the times of "+meeting)
		}
	}

	step, err := chooseStep(o.Step, append(values, p.shifts(o)...))
	if err != nil {
		return nil, err
	}

	if first > last { // nobody is ever available
		first, last = 0, 0
	}

	perDay := int((last - first) / step)
	in.g = grid{start: first, step: step, perDay: perDay, slots: o.days() * perDay}

	if in.g.slots > maxSlots {
		return nil, fmt.Errorf("planning: %d time slots, use a coarser step or a shorter period", in.g.slots)
	}

	in.day, in.minute = make([]int, in.g.slots), make([]int, in.g.slots)
	for t := range in.g.slots {
		in.day[t], in.minute[t] = in.g.day(t), int(in.g.time(t)/time.Minute)
	}

	in.slotFrom = slotsFrom(in.minute)
	in.stepMinutes = int(step / time.Minute)

	// Sessions: the parts of each day between breaks. Nobody is available
	// during a break.
	in.session = make([]int, in.g.slots)
	pause := in.g.mask(o.everyDay(o.Breaks))
	current, seen := 0, false

	for t := range in.session {
		if pause[t] {
			in.session[t] = -1

			continue
		}

		if seen && (pause[t-1] || t%perDay == 0) {
			current++
		}

		in.session[t], seen = current, true
	}

	in.sessions = current + 1

	in.availR = make([][]bool, len(p.Recruiters))

	for h := range p.Recruiters {
		in.availR[h] = in.g.mask(recAvail[h])
		removeBreaks(in.availR[h], pause)
	}

	in.availRoom = in.g.masks(roomAvail)

	in.bases = in.basesOf(recAvail)
	in.availQ = in.requestMasks(reqAvail)

	in.availC = make([][]bool, len(p.Candidates))
	for c := range p.Candidates {
		in.availC[c] = in.g.mask(candAvail[c])
		removeBreaks(in.availC[c], pause)
		clear(in.availC[c][:o.NotBefore*in.g.perDay]) // the fixed interviews, only, come before
	}

	if indexOf(in.crit, MinCandidateStays) >= 0 {
		in.freeRuns = in.runs()
	}

	in.unhoused = make([]bool, len(p.Requests))

	in.requestsOf = make([][]int, len(p.Candidates))
	for r := range p.Requests {
		c := p.Requests[r].Candidate
		in.requestsOf[c] = append(in.requestsOf[c], r)
	}

	for c := range p.Candidates {
		if err := in.addOptions(c); err != nil {
			return nil, err
		}
	}

	if _, parts := in.parts(); slices.Max(append(parts, 0)) > MaxInterviews {
		c := slices.IndexFunc(parts, func(n int) bool { return n > MaxInterviews })

		return nil, fmt.Errorf("planning: %s has more than %d interviews to hold", p.Candidates[c].Name, MaxInterviews)
	}

	return in, nil
}

func removeBreaks(available, pause []bool) {
	for t, p := range pause {
		if p {
			available[t] = false
		}
	}
}

// run is a range of slots, from included, to excluded.
type run struct{ from, to int }

// runs returns, for each candidate, the runs of slots they are free in, cut
// where a session ends: a candidate arrives at the start of the run that
// holds their first interview of the day (see MinCandidateStays), as
// Problem.freeParts has it from the times.
func (in *instance) runs() [][]run {
	out := make([][]run, len(in.availC))

	for c, free := range in.availC {
		for t := 0; t < len(free); t++ {
			if !free[t] {
				continue
			}

			from := t
			for t+1 < len(free) && free[t+1] && in.session[t+1] == in.session[from] {
				t++
			}

			out[c] = append(out[c], run{from, t + 1})
		}
	}

	return out
}

// arrival returns the slot at which candidate c arrives for an interview at
// slot t: the start of the run that holds it, or t itself for an interview
// kept where they are not free (a fixed one).
func (in *instance) arrival(c, t int) int {
	runs := in.freeRuns[c]

	i, _ := slices.BinarySearchFunc(runs, t, func(r run, t int) int { return cmp.Compare(r.to, t+1) })
	if i < len(runs) && runs[i].from <= t {
		return runs[i].from
	}

	return t
}

// shifts returns the times that shift the next interview and that the grid
// must hold too: the pauses and the journeys.
func (p *Problem) shifts(o Options) []gridValue {
	var values []gridValue

	for h := range p.Recruiters { // a gap shifts the next interview by as much
		r := &p.Recruiters[h]
		if r.MinGap > 0 {
			values = append(values, gridValue{r.MinGap, "the gap of " + r.Name})
		}
	}

	// An explicit step leaves the rest out. A candidate's gap: on a grid of
	// ten minutes, a pause of two minutes after an interview of ten pushed
	// the next one ten minutes on, a whole slot lost; Problem.Doubts says
	// what an explicit step costs. The journeys, rounded up to
	// journeyRounding: an estimate of 2h07 counts as 2h10 rather than making
	// a grid of one minute; with an explicit step, the interview after a
	// journey starts at the next step.
	if o.Step > 0 {
		return values
	}

	if o.MinGap.Days == 0 && o.MinGap.Duration > 0 {
		values = append(values, gridValue{o.MinGap.Duration, "the gap of the candidates"})
	}

	for _, d := range p.Travel.durations() {
		values = append(values, gridValue{(d + journeyRounding - 1) / journeyRounding * journeyRounding, "a journey"})
	}

	return values
}

// coarse returns the problem with the pause of the candidates (Options.MinGap,
// when a duration) rounded up to the grid the rest of the problem sets, and
// the fine step, when that pause alone makes the grid finer: interviews of
// ten minutes and a pause of two make a grid of two minutes, five times as
// many starts to try. A schedule of the coarse problem holds in the fine
// one, where its pauses are only longer. The pauses of the recruiters stay
// as they are: rounded up, they would take away half the interviews of a
// recruiter whose pause of two minutes follows interviews of ten. A written
// step is kept, and so is its grid.
func (p *Problem) coarse(o Options) (*Problem, Options, time.Duration, bool) {
	if o.Step > 0 || o.MinGap.Days > 0 || o.MinGap.Duration == 0 {
		return nil, o, 0, false
	}

	fine, err := newInstance(p, o)
	if err != nil {
		return nil, o, 0, false
	}

	bo := o
	bo.MinGap.Duration = 0

	in, err := newInstance(p, bo)
	if err != nil || in.g.step <= fine.g.step {
		return nil, o, 0, false
	}

	step := in.g.step
	bo.MinGap.Duration = (o.MinGap.Duration + step - 1) / step * step

	return p, bo, fine.g.step, true
}

// lengthsToHold tells which default lengths, of the options or of a
// recruiter, the grid must hold: all of them when it finds its step, only
// those some request takes when the step is given.
func (p *Problem) lengthsToHold(o Options) func(time.Duration) bool {
	if o.Step == 0 {
		return func(time.Duration) bool { return true }
	}

	inUse := map[time.Duration]bool{}
	for r := range p.Requests {
		inUse[p.requestDuration(r, o)] = true
	}

	return func(length time.Duration) bool { return inUse[length] }
}

// gridValue is a time the grid must hold, and whose it is, for the error
// that says it does not.
type gridValue struct {
	value time.Duration
	whose string
}

// chooseStep returns the explicit step after checking that it divides every
// value, or the coarsest step (in whole minutes) that does.
func chooseStep(step time.Duration, values []gridValue) (time.Duration, error) {
	if step > 0 {
		for _, v := range values {
			if v.value%step != 0 {
				return 0, fmt.Errorf("planning: %s is not a multiple of the step %s (%s)", v.value, step, v.whose)
			}
		}

		return step, nil
	}

	g := 0

	for _, v := range values {
		if v.value%time.Minute != 0 {
			return 0, fmt.Errorf("planning: %s is not a whole number of minutes (%s)", v.value, v.whose)
		}

		g = gcd(g, int(v.value/time.Minute))
	}

	if g == 0 {
		g = 60
	}

	return time.Duration(g) * time.Minute, nil
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}

	return a
}

// addOptions lists the interviews candidate c can have: each request alone,
// and every subset of the requests whose recruiters share a joint group, at
// every start where everybody involved is available.
// meetingsOf splits the requests of a candidate into the meetings they ask
// for, in the order the meetings first appear, and the requests that belong
// to no meeting.
func (in *instance) meetingsOf(c int) (order []int, meetings map[int][]int, others []int) {
	meetings = map[int][]int{}

	for _, r := range in.requestsOf[c] {
		m := in.p.Requests[r].Meeting
		switch {
		case m == 0:
			others = append(others, r)
		case meetings[m] == nil:
			order = append(order, m)

			fallthrough
		default:
			meetings[m] = append(meetings[m], r)
		}
	}

	return order, meetings, others
}

func (in *instance) addOptions(c int) error {
	seen := map[string]bool{}
	add := func(subset []int) {
		rank := 0

		for i, r := range subset { // never two ranks in one interview
			if k := in.p.Requests[r].Rank; k > 0 && rank > 0 && k != rank {
				return
			} else if k > 0 {
				rank = k
			}

			if in.choiceTwice(r, subset[:i]) {
				return
			}
		}

		if key := fmt.Sprint(subset); !seen[key] {
			seen[key] = true
			in.addOption(c, subset)
		}
	}

	// The meetings, each as it is given; the other requests make the
	// interviews below.
	order, meetings, others := in.meetingsOf(c)

	// gather offers an interview that gathers several people, with every
	// choice of its guests (see withGuests).
	gather := func(requests []int) error {
		choices, err := in.withGuests(c, requests)
		for _, subset := range choices {
			add(subset)
		}

		return err
	}

	for _, m := range order {
		if err := gather(meetings[m]); err != nil {
			return err
		}
	}

	if in.p.Candidates[c].Together { // one interview with everybody
		if len(others) > 0 {
			return gather(others)
		}

		return nil
	}

	// The members of a panel, all at once, but for its guests; the others
	// alone, or with the joint groups (which have no member of a panel).
	held := map[int]bool{}

	for k := range in.p.Panels {
		var members []int

		for _, r := range others {
			if in.p.panelOf(in.p.Requests[r].Recruiter) == k {
				members = append(members, r)
				held[r] = true
			}
		}

		if len(members) > 0 {
			if err := gather(members); err != nil {
				return err
			}
		}
	}

	for _, r := range others {
		if !held[r] {
			add([]int{r})
		}
	}

	for _, group := range in.p.JointGroups {
		var members []int

		for _, r := range others {
			if slices.Contains(group, in.p.Requests[r].Recruiter) {
				members = append(members, r)
			}
		}

		limit := len(members)
		if in.o.MaxJointSize > 0 {
			limit = min(limit, in.o.MaxJointSize)
		}

		if limit < 2 {
			continue
		}

		if !fewSubsets(len(members), limit) {
			return fmt.Errorf("planning: %s has %d requests in one joint group, too many combinations: set MaxJointSize",
				in.p.Candidates[c].Name, len(members))
		}

		forEachSubset(members, limit, func(subset []int) {
			if len(subset) > 1 {
				add(subset)
			}
		})
	}

	return nil
}

// withGuests returns the interviews on offer for requests of candidate c
// held together: with everybody the interview cannot do without and, in
// turn, every choice of its guests (see Request.Optional) and of the
// alternatives of its choices (see Request.Choice). Each guest comes along
// when they are free at that time, and the interview is held all the same
// without those who are not; each choice is made by one of its
// alternatives, or by nobody for a choice of guests. The most people come
// first, and the interview without any guest last. An interview made of
// guests only has nobody to be held around: it is offered whole. A team
// is the exception: its optional members are guests here, and when every
// member is optional, every gathering of one of them at least is offered
// (see Request.Team).
func (in *instance) withGuests(c int, requests []int) ([][]int, error) {
	// The places of the interview: a request, or the alternatives of a
	// choice, which fill one place between them.
	type place struct {
		requests []int
		guest    bool
	}

	var places []place

	guests := true
	team := in.p.Requests[requests[0]].Team > 0 // a meeting with a team holds its members only

	for _, r := range requests {
		req := in.p.Requests[r]
		guests = guests && req.Optional

		if req.Choice > 0 {
			if k := slices.IndexFunc(places, func(pl place) bool {
				q := in.p.Requests[pl.requests[0]]

				return q.Choice == req.Choice && q.Meeting == req.Meeting
			}); k >= 0 {
				places[k].requests = append(places[k].requests, r)

				continue
			}
		}

		places = append(places, place{requests: []int{r}, guest: req.Optional})
	}

	// Each place takes one of its requests, or nobody for a guest: way[i]
	// from 0 to len(requests), the last one being nobody.
	total := 1

	for i := range places {
		places[i].guest = places[i].guest && (!guests || team)

		ways := len(places[i].requests)
		if places[i].guest {
			ways++
		}

		total *= ways
		if total > maxOptionsPerGroup {
			return nil, fmt.Errorf("planning: %s has more than %d ways to gather one interview, with its guests and its choices: too many combinations",
				in.p.Candidates[c].Name, maxOptionsPerGroup)
		}
	}

	type gathering struct {
		requests []int
		present  int
	}

	out := make([]gathering, 0, total)

	for n := range total {
		var g gathering

		for _, pl := range places {
			ways := len(pl.requests)
			if pl.guest {
				ways++
			}

			if k := n % ways; k < len(pl.requests) {
				g.requests = append(g.requests, pl.requests[k])
				g.present++
			}

			n /= ways
		}

		if g.present == 0 { // a team met by any one of its members, with none of them
			continue
		}

		slices.Sort(g.requests)
		out = append(out, g)
	}

	slices.SortStableFunc(out, func(a, b gathering) int { return b.present - a.present })

	choices := make([][]int, len(out))
	for i, g := range out {
		choices[i] = g.requests
	}

	return choices, nil
}

// fewSubsets tells whether a set of n items has at most maxOptionsPerGroup
// non-empty subsets of at most limit items.
func fewSubsets(n, limit int) bool {
	total, binomial := 0, 1

	for k := 1; k <= limit; k++ {
		binomial = binomial * (n - k + 1) / k

		total += binomial
		if total > maxOptionsPerGroup {
			return false
		}
	}

	return true
}

// forEachSubset calls fn with every non-empty subset of items of at most
// limit elements, keeping the order of items.
func forEachSubset(items []int, limit int, fn func([]int)) {
	var current []int

	var walk func(from int)

	walk = func(from int) {
		for i := from; i < len(items); i++ {
			current = append(current, items[i])
			fn(slices.Clone(current))

			if len(current) < limit {
				walk(i + 1)
			}

			current = current[:len(current)-1]
		}
	}

	walk(0)
}

func (in *instance) addOption(c int, requests []int) {
	opt := option{candidate: c, requests: requests, place: in.trips.placeOfRequests(in.p, c, requests)}

	team := false

	for _, r := range requests {
		switch {
		case in.p.guest(r):
			opt.guests++
		case in.p.Requests[r].Team > 0:
			opt.members++
			team = true
		}
	}

	opt.recruiters = in.p.gather(requests)
	opt.length = int(in.p.length(requests, in.o) / in.g.step)

	if team {
		opt.comp = in.compOf(in.p.Requests[requests[0]].Team, opt.recruiters)
	}

	people := in.p.peopleIn(c, opt.recruiters) // who its room holds
	cramped := false                           // some time is lost for want of a room alone
	far := false                               // some time is lost to the journey from a base alone

	for t := 0; t+opt.length <= in.g.slots; t++ {
		if t%in.g.perDay+opt.length > in.g.perDay || !in.free(c, opt.recruiters, t, opt.length) ||
			!in.within(requests, t, opt.length) {
			continue
		}

		if !in.roomy(people, t, opt.length) {
			cramped = true

			continue
		}

		if in.based(opt.recruiters, opt.place, t, opt.length) {
			opt.starts = append(opt.starts, t)
		} else {
			far = true
		}
	}

	if len(opt.starts) > 0 {
		opt.open = newBitset(in.g.slots)
		for _, t := range opt.starts {
			opt.open.set(t, t+1, true)
		}

		in.options = append(in.options, opt)

		return
	}

	if cramped && !far {
		for _, r := range requests {
			in.unhoused[r] = true
		}
	}

	if far {
		if in.unreached == nil {
			in.unreached = make([]bool, len(in.p.Requests))
		}

		for _, r := range requests {
			in.unreached[r] = true
		}
	}
}

// outOfReach tells whether the journey from where a day starts, or to
// where it ends, is all that forbids request r: no meeting can hold it,
// and one could without that journey.
func (in *instance) outOfReach(r int) bool {
	return r < len(in.unreached) && in.unreached[r]
}

// dayBase is a day of a recruiter who starts it somewhere, or ends it
// somewhere (see Recruiter.Bases): the places, -1 without one, and the
// times their day starts and ends, from the midnight of the first day.
type dayBase struct {
	from, to   int
	start, end time.Duration
}

// basesOf returns the days of the recruiters who start or end some of
// them at a place, from their availabilities; nil for the others.
func (in *instance) basesOf(avail [][]Interval) [][]dayBase {
	out := make([][]dayBase, len(in.p.Recruiters))

	for h := range in.p.Recruiters {
		r := &in.p.Recruiters[h]
		if !r.Bases.Named() {
			continue
		}

		out[h] = make([]dayBase, in.o.days())

		for d := range out[h] {
			day := dayBase{from: -1, to: -1}

			if start, end, ok := dayBounds(avail[h], d); ok {
				day = dayBase{from: in.trips.base(r.Bases.starts(), d), to: in.trips.base(r.Bases.ends(), d), start: start, end: end}
			}

			out[h][d] = day
		}
	}

	return out
}

// based tells whether the recruiters can all hold an interview at place
// from slot t for length slots, given where they start the day and where
// they end it: the journey from the one fits before the interview, and
// the journey to the other after it. An interview without a place is held
// on the way.
func (in *instance) based(recruiters []int, place, t, length int) bool {
	if place < 0 {
		return true
	}

	from, to := in.g.time(t), in.g.end(t, length)

	for _, h := range recruiters {
		if in.bases[h] == nil {
			continue
		}

		day := in.bases[h][in.g.day(t)]

		if day.from >= 0 && from-day.start < in.trips.apart(day.from, place) {
			return false
		}

		if day.to >= 0 && day.end-to < in.trips.apart(place, day.to) {
			return false
		}
	}

	return true
}

// free tells whether the candidate and the recruiters are all available
// from slot t for length slots.
func (in *instance) free(c int, recruiters []int, t, length int) bool {
	for s := t; s < t+length; s++ {
		if !in.availC[c][s] {
			return false
		}

		for _, h := range recruiters {
			if !in.availR[h][s] {
				return false
			}
		}
	}

	return true
}

// requestMasks puts the availabilities of the requests on the grid (see
// Request.Availability): nil for a request without one.
func (in *instance) requestMasks(avail [][]Interval) [][]bool {
	out := make([][]bool, len(avail))

	for i, a := range avail {
		if a != nil {
			out[i] = in.g.mask(a)
		}
	}

	return out
}

// within tells whether the requests that have an availability of their
// own (see Request.Availability) may all be held from slot t for length
// slots.
func (in *instance) within(requests []int, t, length int) bool {
	for _, r := range requests {
		if q := in.availQ[r]; q != nil {
			for s := t; s < t+length; s++ {
				if !q[s] {
					return false
				}
			}
		}
	}

	return true
}

// count returns the number of true flags.
func count(flags []bool) int {
	n := 0

	for _, f := range flags {
		if f {
			n++
		}
	}

	return n
}

// parts returns the part of each request in its candidate's plan, as an
// index from 0, and the number of parts of each candidate: a request
// outside meetings is a part, a whole meeting is one (see Request.Meeting),
// and so are the alternatives of a choice outside meetings (see
// Request.Choice): a plan holds each part once, so it holds one of them.
func (in *instance) parts() (part, parts []int) {
	part = make([]int, len(in.p.Requests))
	parts = make([]int, len(in.p.Candidates))

	for c, requests := range in.requestsOf {
		meeting := map[int]int{} // the part of each meeting
		choice := map[int]int{}  // the part of each choice outside meetings

		for _, r := range requests {
			req := in.p.Requests[r]

			if k, ok := meeting[req.Meeting]; ok && req.Meeting > 0 {
				part[r] = k

				continue
			}

			if k, ok := choice[req.Choice]; ok && req.Meeting == 0 && req.Choice > 0 {
				part[r] = k

				continue
			}

			part[r] = parts[c]

			switch {
			case req.Meeting > 0:
				meeting[req.Meeting] = parts[c]
			case req.Choice > 0:
				choice[req.Choice] = parts[c]
			}

			parts[c]++
		}
	}

	return part, parts
}

// repeats tells, for each candidate, whether a recruiter with a gap
// (Recruiter.MinGap) is in two of their parts: their plan must then keep the
// gap between its own interviews.
func (in *instance) repeats() []bool {
	out := make([]bool, len(in.p.Candidates))
	partOf, _ := in.parts()

	for c, requests := range in.requestsOf {
		// recruiter → the part they are in: two requests outside meetings
		// are two parts, a jury brought along (Request.With) to one and
		// the same member met on their own in the other.
		part := map[int]int{}

		// With a place to an alternative, two interviews of the candidate
		// may be at two places, and a recruiter in both needs the journey.
		elsewhere := in.travel && slices.ContainsFunc(requests, func(r int) bool { return in.p.Requests[r].Place != "" })

		for _, r := range requests {
			for _, h := range in.p.people(r) {
				if in.p.Recruiters[h].MinGap <= 0 && !elsewhere {
					continue
				}

				if k, ok := part[h]; ok && k != partOf[r] {
					out[c] = true
				}

				part[h] = partOf[r]
			}
		}
	}

	return out
}

// isMeeting tells whether option o holds a meeting (see Request.Meeting).
func (in *instance) isMeeting(o int) bool {
	return in.p.Requests[in.options[o].requests[0]].Meeting > 0
}

// choiceTwice tells whether request r, of a choice, may not be held along
// with requests before: never two alternatives of one choice, one is
// enough; nor the same recruiter for two choices that share them.
func (in *instance) choiceTwice(r int, before []int) bool {
	req := &in.p.Requests[r]

	return req.Choice > 0 && slices.ContainsFunc(before, func(q int) bool {
		other := &in.p.Requests[q]

		return other.Choice == req.Choice && other.Meeting == req.Meeting ||
			other.Choice > 0 && other.Meeting == 0 && req.Meeting == 0 && other.Recruiter == req.Recruiter &&
				len(other.With) == 0 && len(req.With) == 0
	})
}
