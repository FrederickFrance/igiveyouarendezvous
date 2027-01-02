package planning

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// This file is for the day a recruiter does not come: their interviews are
// given to those who may stand in for them (see Recruiter.StandIns), at the
// times told and in the rooms told, so that no candidate is called. It is a
// matching of the interviews with the people who are free then, each of them
// able to take several. In a hospital, it is the rerostering of nurses (Moz &
// Pato, 2003), who may also exchange the shifts of the others: here nobody
// else's day changes.
//
// Reference:
//   - Moz, M., & Pato, M. V. (2003). An integer multicommodity flow model
//     applied to the rerostering of nurse schedules. Annals of Operations
//     Research, 119(1), 285–301. https://doi.org/10.1023/A:1022907212477

// Absence is who does not come, and when.
type Absence struct {
	// Recruiters are those who are away, all at the same times.
	Recruiters []int
	// Times are when they are away: an interview that overlaps one of them
	// is not held by them. Nil is the whole period.
	Times []Interval
}

// Replaced is a schedule without the recruiters who are away.
type Replaced struct {
	// Schedule is the schedule given, with the stand-ins in place of those
	// who are away, and without the interviews of Out.
	Schedule *Schedule
	// Problem is the one Schedule is of: the problem given, where the
	// candidates now ask for their stand-ins (see StandIn).
	Problem *Problem
	// Given are the interviews that stand-ins hold, as they were, in the
	// order of time, and By who takes the place of whom in each.
	Given []Interview
	By    [][]Substitute
	// Without are the interviews held without somebody who is away, a guest
	// or a member their team can do without, as they were.
	Without []Interview
	// Out are the interviews nobody can hold, as they were, and Why says of
	// each why, for each stand-in.
	Out []Interview
	Why []string
	// Proven tells that no way to share the interviews out holds more.
	Proven bool
}

// Substitute is a recruiter in the place of another.
type Substitute struct {
	Away, By int
}

// Replace gives the interviews of the recruiters who are away to those who
// may stand in for them. Every interview keeps its time, its room and its
// length, and the interviews that the stand-ins already hold stay theirs. A
// stand-in is first another alternative that the candidate had for the same
// choice, or another member of the same team, then one that Recruiter.StandIns
// names, in that order, and, for one who is a stand-in already, those of the
// recruiter whose place they hold; they must be available, with the gaps and the
// journeys their day asks for, and not meet the candidate already. Somebody
// whose place another holds already is away too, then, and all that day when they
// have no interview left. A sitting of several candidates is given whole.
//
// Of all the ways to do it, it takes the one that holds the most interviews,
// those of the highest priority first, then the one with the stand-ins named
// first. Past a number of tries, far more than a day asks for, it takes the best
// it has found, and Proven is false.
//
// Like Postpone, it lets go of what no longer holds on such a day: the spread
// of the breaks (Options.BreakSpread), the guests who do not come back
// (Recruiter.Continuous), and the wait that a guest leaves when the interview
// is shorter without them (Options.MaxGap).
func Replace(p *Problem, opts Options, s *Schedule, a Absence) (*Replaced, error) {
	if err := p.given(opts); err != nil {
		return nil, err
	}

	o, err := p.withDefaults(opts)
	if err != nil {
		return nil, err
	}

	if err := p.check(o); err != nil {
		return nil, err
	}

	if err := wellFormed(p, s); err != nil {
		return nil, err
	}

	switch {
	case len(a.Recruiters) == 0:
		return nil, errors.New("planning: nobody is away")
	case slices.ContainsFunc(a.Recruiters, func(h int) bool { return h < 0 || h >= len(p.Recruiters) }):
		return nil, errors.New("planning: nobody is away under that number")
	}

	d := newCover(p, o, s, a)
	d.try(0)
	d.chosen = d.best

	return d.replaced()
}

// StandIn returns the problem where recruiter by holds interview iv in the
// place of recruiter away, for good: the requests of iv, which name away or
// bring them along, name by instead, and last as long as iv. In a joint
// interview, a panel or a team, they become one meeting of the people who are
// there. An error tells why by cannot.
//
// Problem p stays as it is.
func (p *Problem) StandIn(iv Interview, away, by int) (*Problem, error) {
	c := iv.Candidate
	name := p.Candidates[c].Name

	var given []int // the requests that are with away

	for _, r := range iv.Requests {
		if slices.Contains(p.people(r), away) {
			given = append(given, r)
		}
	}

	if len(given) == 0 {
		return nil, fmt.Errorf("%s does not meet %s then", name, p.Recruiters[away].Name)
	}

	for r := range p.Requests {
		// Asked for, or asked for first and replaced since.
		asked := slices.Contains(p.people(r), by) || !slices.Contains(given, r) &&
			slices.ContainsFunc(p.Requests[r].StandsFor, func(sub Substitute) bool { return sub.Away == by })

		if p.Requests[r].Candidate == c && asked && !apartMeetings(&p.Requests[r], &p.Requests[given[0]]) {
			return nil, fmt.Errorf("%s is to meet %s too", name, p.Recruiters[by].Name)
		}
	}

	if alone := len(given) == 1 && len(p.people(given[0])) == 1 && len(iv.Requests) == 1 && p.Requests[given[0]].Meeting == 0 &&
		!p.Requests[given[0]].Optional && !p.Candidates[c].Together; !alone && (p.sits(by) || p.Recruiters[by].Desks > 1) {
		return nil, fmt.Errorf("%s only receives candidates alone", p.Recruiters[by].Name)
	}

	if p.panelOf(by) >= 0 && slices.ContainsFunc(given, func(r int) bool { return p.Requests[r].Choice > 0 }) {
		return nil, fmt.Errorf("%s is in a panel, and %s has the choice between several people", p.Recruiters[by].Name, name)
	}

	q := *p
	q.Requests = slices.Clone(p.Requests)

	if !q.gatherAsOne(iv, p.panelOf(by) >= 0) {
		return nil, fmt.Errorf("%s meets %s in one interview, and nobody else", name, recruiterNames(p, iv.Recruiters))
	}

	for _, r := range given {
		req := &q.Requests[r]
		if req.Recruiter == away {
			req.Recruiter = by
		}

		if i := slices.Index(req.With, away); i >= 0 {
			req.With = slices.Clone(req.With)
			req.With[i] = by
		}

		if !p.Candidates[c].Together {
			req.Duration = iv.End - iv.Start
		}

		// Who was asked for, whoever held the place since.
		req.StandsFor = slices.Clone(req.StandsFor)
		if i := slices.IndexFunc(req.StandsFor, func(sub Substitute) bool { return sub.By == away }); i >= 0 {
			req.StandsFor[i].By = by
		} else {
			req.StandsFor = append(req.StandsFor, Substitute{Away: away, By: by})
		}
	}

	if p.Candidates[c].Together {
		q.Candidates = slices.Clone(p.Candidates)
		q.Candidates[c].Duration = iv.End - iv.Start
	}

	return &q, nil
}

// gatherAsOne makes one meeting of the people of interview iv when it is the
// joint groups, a panel or a team that gather them: a stand-in is of none. An
// interview with a stand-in who is in a panel (panel) is made one too, as the
// candidate may meet that panel besides. It tells whether it could: a team that
// receives several candidates at once only does as a team, a meeting is not of a
// candidate and of their organisation at once, nor two of it, and nobody is
// twice among its alternatives.
func (p *Problem) gatherAsOne(iv Interview, panel bool) bool {
	c, first := iv.Candidate, p.Requests[iv.Requests[0]]

	switch {
	case first.Team > 0 && slices.ContainsFunc(p.Teams[first.Team-1], p.sits):
		return false
	case first.Team > 0:
		for r := range p.Requests {
			if req := &p.Requests[r]; req.Candidate == c && req.Meeting == first.Meeting {
				req.Team, req.OptionalMeeting = 0, false
				req.Optional = !slices.Contains(iv.Requests, r)
			}
		}
	case slices.ContainsFunc(iv.Requests, func(r int) bool { return p.Requests[r].Shared != first.Shared }):
		return false
	case (len(iv.Requests) > 1 || panel) && first.Meeting == 0 && !p.Candidates[c].Together:
		meeting := 1
		for r := range p.Requests {
			if p.Requests[r].Candidate == c {
				meeting = max(meeting, p.Requests[r].Meeting+1)
			}
		}

		people := []int{}

		for _, k := range iv.Requests {
			held := p.Requests[k]

			for r := range p.Requests {
				req := &p.Requests[r]
				if req.Candidate == c && req.Meeting == 0 && (k == r || held.Choice > 0 && held.Choice == req.Choice ||
					p.panelOf(held.Recruiter) >= 0 && p.panelOf(held.Recruiter) == p.panelOf(req.Recruiter)) {
					if slices.Contains(people, req.Recruiter) || req.Shared != first.Shared {
						return false
					}

					req.Meeting, req.gathered = meeting, true
					people = append(people, req.Recruiter)
				}
			}
		}
	}

	return true
}

// checkStandIns verifies who stands in for whom, and that MinUncovered can tell
// who is free.
func (p *Problem) checkStandIns(o Options) error {
	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		for i, by := range r.StandIns {
			switch {
			case by < 0 || by >= len(p.Recruiters):
				return fmt.Errorf("planning: recruiter %s: unknown stand-in %d", r.Name, by)
			case by == h:
				return fmt.Errorf("planning: recruiter %s cannot stand in for themselves", r.Name)
			case slices.Contains(r.StandIns[:i], by):
				return fmt.Errorf("planning: recruiter %s: stand-in %s is given twice", r.Name, p.Recruiters[by].Name)
			}
		}
	}

	if slices.Contains(o.Objectives, MinUncovered) {
		if err := p.checkCovers(); err != nil {
			return err
		}
	}

	return p.checkMostPerDay()
}

// maxCoverTries is how many ways to give the interviews Replace tries.
const maxCoverTries = 50_000

// vacancy is a place to fill: that of a recruiter who is away, in an interview
// or in a sitting.
type vacancy struct {
	block, away int
	all         []substitution // those who may fill it
	options     []substitution // and those whose day allows it, before any other is filled
}

// substitution is a way to fill a seat.
type substitution struct {
	by, desk int
	rank     int         // the first of those who may, 0
	never    string      // why not, whatever the other seats
	requests map[int]int // of the interviews, the request to hold in place of another; nil for a stand-in
}

// cover is the matching of the interviews with their stand-ins.
type cover struct {
	p *Problem
	o Options
	s *Schedule
	a Absence

	blocks  [][]int // the interviews to give, in the schedule, those of a sitting together
	seats   []vacancy
	without map[int][]int // of the interviews held without somebody, their requests

	chosen []int // of each seat, its option, or -1
	best   []int
	cost   []int // of best
	tries  int

	own    map[[2]int]ownDay  // of a stand-in, at a desk
	met    []int              // the meetings of each recruiter
	mine   [][]int            // the requests of each candidate
	gone   map[int][]Interval // of each recruiter, when somebody holds their place
	levels []int              // the priorities, the highest first
}

// ownDay is what a stand-in holds already, and why that no longer holds.
type ownDay struct {
	interviews []Interview
	err        error
}

func newCover(p *Problem, o Options, s *Schedule, a Absence) *cover {
	d := &cover{p: p, o: o, s: s, a: a, without: map[int][]int{}, own: map[[2]int]ownDay{}, gone: map[int][]Interval{}, met: make([]int, len(p.Recruiters))}
	together := map[string]int{}

	d.mine = make([][]int, len(p.Candidates))
	for r := range p.Requests {
		d.mine[p.Requests[r].Candidate] = append(d.mine[p.Requests[r].Candidate], r)
	}

	for i, iv := range s.Interviews {
		for _, r := range iv.Requests {
			d.met[p.Requests[r].Recruiter]++

			for _, sub := range p.Requests[r].StandsFor {
				d.gone[sub.Away] = append(d.gone[sub.Away], Interval{iv.Start, iv.End})
			}
		}

		if !slices.ContainsFunc(iv.Recruiters, func(h int) bool { return d.isAway(h, Interval{iv.Start, iv.End}) }) {
			continue
		}

		if rest := d.goesOnWithout(iv); rest != nil {
			d.without[i] = rest

			continue
		}

		key := fmt.Sprint(iv.Start, iv.End, iv.Recruiters, iv.Desk)
		if b, ok := together[key]; ok && slices.ContainsFunc(iv.Recruiters, p.sits) {
			d.blocks[b] = append(d.blocks[b], i)
		} else {
			together[key] = len(d.blocks)
			d.blocks = append(d.blocks, []int{i})
		}
	}

	slices.SortStableFunc(d.blocks, func(x, y []int) int { return cmp.Compare(s.Interviews[x[0]].Start, s.Interviews[y[0]].Start) })

	for b, block := range d.blocks {
		first := s.Interviews[block[0]]

		for _, h := range first.Recruiters {
			if d.isAway(h, Interval{first.Start, first.End}) {
				d.seats = append(d.seats, vacancy{block: b, away: h})
			}
		}
	}

	for c := range p.Candidates {
		if !slices.Contains(d.levels, p.priority(c)) {
			d.levels = append(d.levels, p.priority(c))
		}
	}

	slices.SortFunc(d.levels, func(x, y int) int { return y - x })

	d.chosen = make([]int, len(d.seats))
	for k := range d.chosen {
		d.chosen[k] = -1
	}

	for k := range d.seats {
		st := &d.seats[k]
		st.all = d.substitutions(*st)

		for i := range st.all {
			st.all[i].never = d.never(*st, st.all[i])
			if d.refuses(k, st.all[i]) == "" {
				st.options = append(st.options, st.all[i])
			}
		}
	}

	return d
}

// isAway tells whether recruiter h is away at some of a time.
func (d *cover) isAway(h int, at Interval) bool {
	return slices.Contains(d.a.Recruiters, h) && (d.a.Times == nil || overlaps(d.a.Times, at.Start, at.End))
}

// isGone tells whether recruiter h, whose place a stand-in holds already, is not
// there at a time: then, and all that day when they have no interview left.
func (d *cover) isGone(h int, at Interval) bool {
	day := slices.DeleteFunc(slices.Clone(d.gone[h]), func(iv Interval) bool { return iv.Day() != at.Day() })
	if len(day) == 0 {
		return false
	}

	left := slices.ContainsFunc(d.s.Interviews, func(iv Interview) bool { return dayOf(iv.Start) == at.Day() && slices.Contains(iv.Recruiters, h) })

	return !left || overlaps(day, at.Start, at.End)
}

// goesOnWithout returns the requests that interview iv holds without those
// who are away, when nobody needs them there; nil otherwise.
func (d *cover) goesOnWithout(iv Interview) []int {
	at := Interval{iv.Start, iv.End}

	rest := slices.DeleteFunc(slices.Clone(iv.Requests), func(r int) bool {
		return d.p.Requests[r].Optional && slices.ContainsFunc(d.p.people(r), func(h int) bool { return d.isAway(h, at) })
	})

	needed := func(r int) bool { return d.p.Requests[r].Team > 0 || !d.p.Requests[r].Optional }

	if slices.ContainsFunc(d.p.gather(rest), func(h int) bool { return d.isAway(h, at) }) || !slices.ContainsFunc(rest, needed) {
		return nil
	}

	return rest
}

// substitutions lists who may fill a seat, whatever their day: those the
// candidates could have met instead, then the stand-ins.
func (d *cover) substitutions(st vacancy) []substitution {
	var out []substitution

	add := func(by int, requests map[int]int) {
		if !slices.ContainsFunc(out, func(sub substitution) bool { return sub.by == by }) {
			for desk := range max(1, d.p.Recruiters[by].Desks) {
				if d.p.Recruiters[by].Desks > 1 {
					desk++
				}

				out = append(out, substitution{by: by, desk: desk, rank: len(out), requests: requests})
			}
		}
	}

	block := d.blocks[st.block]

	for by := range d.p.Recruiters {
		if by == st.away {
			continue
		}

		instead := map[int]int{}

		for _, i := range block {
			if r := d.alternative(d.s.Interviews[i], st.away, by); r >= 0 {
				instead[i] = r
			}
		}

		if len(instead) == len(block) {
			add(by, instead)
		}
	}

	for _, by := range d.p.Recruiters[st.away].StandIns {
		add(by, nil)
	}

	for _, r := range d.s.Interviews[block[0]].Requests {
		for _, sub := range d.p.Requests[r].StandsFor {
			if sub.By != st.away {
				continue
			}

			for _, by := range d.p.Recruiters[sub.Away].StandIns {
				if by != st.away {
					add(by, nil)
				}
			}
		}
	}

	return out
}

// alternative returns the request with recruiter by that the candidate of
// interview iv could have held there in place of the one with recruiter away:
// the other alternative of a choice, or the other member of a team, with the
// same people besides, for as long and at the same place; -1 for none.
func (d *cover) alternative(iv Interview, away, by int) int {
	given := slices.DeleteFunc(slices.Clone(iv.Requests), func(r int) bool { return !slices.Contains(d.p.people(r), away) })
	if len(given) != 1 {
		return -1
	}

	old := d.p.Requests[given[0]]

	for _, r := range d.mine[iv.Candidate] {
		req := &d.p.Requests[r]
		if req.Recruiter != by || req.Meeting != old.Meeting || req.Place != old.Place || slices.Contains(iv.Requests, r) ||
			(old.Choice == 0 || req.Choice != old.Choice) && (old.Team == 0 || req.Team != old.Team || !old.Optional) {
			continue
		}

		held := instead(iv.Requests, given[0], r)
		if old.Meeting == 0 && (d.meets(iv.Candidate, by) || d.p.panel(iv.Candidate, d.p.heads(held)) != nil || d.p.joint(iv.Candidate, d.p.heads(held), d.o) != nil) {
			continue
		}

		if slices.Equal(d.p.gather(held), instead(iv.Recruiters, away, by)) && d.p.length(held, d.o) == iv.End-iv.Start &&
			(req.Availability == nil || inside(availability(req.Availability, d.o), iv.Start, iv.End)) {
			return r
		}
	}

	return -1
}

// meets tells whether candidate c meets recruiter h in the schedule, outside
// their meetings.
func (d *cover) meets(c, h int) bool {
	return slices.ContainsFunc(d.s.Interviews, func(iv Interview) bool {
		return iv.Candidate == c && slices.ContainsFunc(iv.Requests, func(r int) bool { return d.p.Requests[r].Meeting == 0 && slices.Contains(d.p.people(r), h) })
	})
}

// instead returns a sorted list with one in place of another.
func instead(list []int, old, now int) []int {
	out := append(slices.DeleteFunc(slices.Clone(list), func(x int) bool { return x == old }), now)
	slices.Sort(out)

	return out
}

// given lists the interviews that stand-in by holds at a desk in place of
// others, among the seats filled so far.
func (d *cover) given(by, desk int) []Interview {
	var out []Interview

	for k, i := range d.chosen {
		if i >= 0 && d.seats[k].options[i].by == by && d.seats[k].options[i].desk == desk {
			out = append(out, d.with(k, d.seats[k].options[i])...)
		}
	}

	return out
}

// with lists the interviews of the seat k with a stand-in there.
func (d *cover) with(k int, sub substitution) []Interview {
	block := d.blocks[d.seats[k].block]
	out := make([]Interview, 0, len(block))

	for _, i := range block {
		iv := d.s.Interviews[i]
		iv.Recruiters, iv.Desk = instead(iv.Recruiters, d.seats[k].away, sub.by), sub.desk
		out = append(out, iv)
	}

	return out
}

// dayOfOwn returns what stand-in by holds already at a desk.
func (d *cover) dayOfOwn(by, desk int) ownDay {
	day, known := d.own[[2]int{by, desk}]
	if known {
		return day
	}

	for i, iv := range d.s.Interviews {
		if rest, without := d.without[i]; without {
			iv = d.left(iv, rest)
		}

		if slices.Contains(iv.Recruiters, by) && (iv.Desk == desk || iv.Desk == 0 || desk == 0) && !d.isAway(by, Interval{iv.Start, iv.End}) {
			day.interviews = append(day.interviews, iv)
		}
	}

	day.err = d.holds(day.interviews)
	d.own[[2]int{by, desk}] = day

	return day
}

// left is interview iv with the rest of its requests: no longer than they are.
func (d *cover) left(iv Interview, rest []int) Interview {
	iv.Requests, iv.Recruiters = rest, d.p.gather(rest)
	iv.End = min(iv.End, iv.Start+d.p.length(rest, d.o))

	return iv
}

// holds tells whether the interviews of one recruiter follow each other.
func (d *cover) holds(ivs []Interview) error {
	s := &Schedule{Interviews: ivs}

	return cmp.Or(checkOverlaps(d.p, s), checkBases(d.p, d.o, s), checkPerDay(d.p, s))
}

// never tells why a stand-in cannot fill a seat, whatever the others; "" when
// they might.
func (d *cover) never(st vacancy, sub substitution) string {
	block := d.blocks[st.block]
	first := d.s.Interviews[block[0]]
	at := Interval{first.Start, first.End}
	r := &d.p.Recruiters[sub.by]

	switch {
	case d.isAway(sub.by, at) || d.isGone(sub.by, at):
		return r.Name + " is away too"
	case !inside(availability(r.Availability, d.o), at.Start, at.End):
		return fmt.Sprintf("%s is not available %s", r.Name, at)
	}

	own := d.dayOfOwn(sub.by, sub.desk)
	if own.err != nil {
		return "the day of " + r.Name + " no longer holds: " + own.err.Error()
	}

	if reason := d.busy(sub.by, at, own.interviews); reason != "" {
		return reason
	}

	for _, i := range block {
		iv := d.s.Interviews[i]
		iv.Recruiters = instead(iv.Recruiters, st.away, sub.by)

		if sub.requests == nil {
			if err := d.standIn(d.s.Interviews[i], st.away, sub.by); err != nil {
				return err.Error()
			}
		}

		// A room holds who they are, and the seats of whoever receives several.
		if iv.Room > 0 && iv.Room <= len(d.p.Rooms) {
			if room := d.p.Rooms[iv.Room-1]; room.Seats > 0 && d.p.peopleIn(iv.Candidate, iv.Recruiters) > room.Seats {
				return fmt.Sprintf("%s receives up to %s at once, and %s has %s", r.Name, plural(r.Capacity, "candidate"), room.Name, plural(room.Seats, "seat"))
			}
		}
	}

	return ""
}

// standIn tells why StandIn refuses, from the requests of the candidate alone.
func (d *cover) standIn(iv Interview, away, by int) error {
	mine := d.mine[iv.Candidate]
	p := *d.p
	p.Requests = make([]Request, len(mine))

	for i, r := range mine {
		p.Requests[i] = d.p.Requests[r]
	}

	iv.Requests = slices.Clone(iv.Requests)
	for i, r := range iv.Requests {
		iv.Requests[i] = slices.Index(mine, r)
	}

	_, err := p.StandIn(iv, away, by)

	return err
}

// busy tells whom recruiter by is with at a time, among interviews of theirs,
// but for a sitting of that very time, which may be joined.
func (d *cover) busy(by int, at Interval, ivs []Interview) string {
	for _, iv := range ivs {
		if iv.Start < at.End && at.Start < iv.End && (!d.p.sits(by) || iv.Start != at.Start || iv.End != at.End) {
			return fmt.Sprintf("%s is with %s %s", d.p.Recruiters[by].Name, d.p.Candidates[iv.Candidate].Name, Interval{iv.Start, iv.End})
		}
	}

	return ""
}

// refuses tells why a stand-in cannot fill seat k, with the seats filled so
// far; "" when they can.
func (d *cover) refuses(k int, sub substitution) string {
	if sub.never != "" {
		return sub.never
	}

	st := d.seats[k]
	block := d.blocks[st.block]
	at := Interval{d.s.Interviews[block[0]].Start, d.s.Interviews[block[0]].End}
	r := &d.p.Recruiters[sub.by]
	meetings := d.met[sub.by]
	others := d.given(sub.by, sub.desk)

	for j, i := range d.chosen {
		if i < 0 || d.seats[j].options[i].by != sub.by {
			continue
		}

		for _, i := range d.blocks[d.seats[j].block] {
			meetings += d.led(i, d.seats[j].away)

			if slices.ContainsFunc(block, func(k int) bool { return d.sameMeeting(i, k) }) {
				return fmt.Sprintf("%s is to meet %s too", d.p.Candidates[d.s.Interviews[i].Candidate].Name, r.Name)
			}
		}
	}

	for _, i := range block {
		meetings += d.led(i, st.away)
	}

	if r.MaxMeetings > 0 && meetings > r.MaxMeetings {
		return fmt.Sprintf("%s has %s at most", r.Name, plural(r.MaxMeetings, "meeting"))
	}

	if reason := d.busy(sub.by, at, others); reason != "" {
		return reason
	}

	now := d.with(k, sub)

	all := slices.Concat(d.dayOfOwn(sub.by, sub.desk).interviews, others)
	if slices.ContainsFunc(all, func(b Interview) bool { return b.Start == at.Start && b.Room != now[0].Room }) {
		return fmt.Sprintf("%s receives others in another room %s", r.Name, at)
	}

	if err := d.holds(append(all, now...)); err != nil {
		return err.Error()
	}

	if len(d.p.Links) > 0 {
		if err := checkLinks(d.p, &Schedule{Interviews: slices.Concat(d.s.Interviews, now)}); err != nil {
			return err.Error()
		}
	}

	return ""
}

// sameMeeting tells whether interviews i and k are of one candidate, who
// does not meet the same people in both.
func (d *cover) sameMeeting(i, k int) bool {
	a, b := d.s.Interviews[i], d.s.Interviews[k]

	return a.Candidate == b.Candidate && !apartMeetings(&d.p.Requests[a.Requests[0]], &d.p.Requests[b.Requests[0]])
}

// apartMeetings tells whether two requests of a candidate are of two meetings
// of theirs (see Request.Meeting), where they may meet the same people.
func apartMeetings(a, b *Request) bool {
	return a.Meeting != b.Meeting && a.Meeting > 0 && b.Meeting > 0 && !a.gathered && !b.gathered
}

// led counts the requests of interview i that are with a recruiter, and not
// with another who brings them along.
func (d *cover) led(i, h int) int {
	n := 0

	for _, r := range d.s.Interviews[i].Requests {
		if d.p.Requests[r].Recruiter == h {
			n++
		}
	}

	return n
}

// try fills the seats from k on in every way that may be better than the best
// one found, and keeps the best.
func (d *cover) try(k int) {
	d.tries++

	cost := d.costFrom(k)
	if d.best != nil && (d.tries > maxCoverTries || slices.Compare(cost, d.cost) >= 0) {
		return
	}

	if k == len(d.seats) {
		d.best, d.cost = slices.Clone(d.chosen), cost

		return
	}

	for i, sub := range d.seats[k].options {
		if d.refuses(k, sub) == "" {
			d.chosen[k] = i
			d.try(k + 1)
			d.chosen[k] = -1
		}
	}

	// Or the interview is left out, whoever was found for its other seats.
	from, to := k, k
	for from > 0 && d.seats[from-1].block == d.seats[k].block {
		from--
	}

	for to < len(d.seats) && d.seats[to].block == d.seats[k].block {
		to++
	}

	before := slices.Clone(d.chosen[from:k])
	for j := from; j < k; j++ {
		d.chosen[j] = -1
	}

	d.try(to)
	copy(d.chosen[from:k], before)
}

// costFrom is the cost of the seats before k, and the least of the others: the
// interviews left out, by priority, then how far down the lists the stand-ins
// are.
func (d *cover) costFrom(k int) []int {
	cost := make([]int, len(d.levels)+1)
	out := map[int]bool{}

	for j, st := range d.seats {
		switch {
		case j < k && d.chosen[j] >= 0:
			cost[len(d.levels)] += st.options[d.chosen[j]].rank
		case j >= k && len(st.options) > 0:
			cost[len(d.levels)] += st.options[0].rank
		default:
			out[st.block] = true
		}
	}

	for b := range out {
		for _, i := range d.blocks[b] {
			cost[slices.Index(d.levels, d.p.priority(d.s.Interviews[i].Candidate))]++
		}
	}

	return cost
}

// replaced gives the schedule its stand-ins.
func (d *cover) replaced() (*Replaced, error) {
	out := &Replaced{Schedule: &Schedule{}, Problem: d.p, Proven: d.tries <= maxCoverTries}
	by, why := map[int][]Substitute{}, map[int]string{}
	now := slices.Clone(d.s.Interviews)

	for k, st := range d.seats {
		i := d.chosen[k]
		if i < 0 {
			for _, n := range d.blocks[st.block] {
				why[n] = d.why(st.block)
			}

			continue
		}

		sub := st.options[i]

		for _, n := range d.blocks[st.block] {
			by[n] = append(by[n], Substitute{Away: st.away, By: sub.by})

			if r, other := sub.requests[n]; other {
				old := slices.IndexFunc(now[n].Requests, func(r int) bool { return slices.Contains(d.p.people(r), st.away) })
				now[n].Requests = instead(now[n].Requests, now[n].Requests[old], r)
			} else {
				q, err := out.Problem.StandIn(now[n], st.away, sub.by)
				if err != nil {
					return nil, err
				}

				out.Problem = q
			}

			now[n].Recruiters, now[n].Desk = instead(now[n].Recruiters, st.away, sub.by), sub.desk
		}
	}

	held := make([]bool, len(d.p.Requests))

	for i, iv := range d.s.Interviews {
		rest, without := d.without[i]

		switch {
		case without:
			out.Without = append(out.Without, iv)
			now[i] = d.left(iv, rest)
		case why[i] != "":
			out.Out = append(out.Out, iv)
			out.Why = append(out.Why, why[i])

			continue
		case by[i] != nil:
			out.Given = append(out.Given, iv)
			out.By = append(out.By, by[i])
		}

		out.Schedule.Interviews = append(out.Schedule.Interviews, now[i])

		for _, r := range now[i].Requests {
			held[r] = true
		}
	}

	for r := range held {
		if !held[r] {
			out.Schedule.Unscheduled = append(out.Schedule.Unscheduled, r)
		}
	}

	return out, nil
}

// why says why nobody fills the seats of a block, in the day as it is at the
// end.
func (d *cover) why(block int) string {
	var out, absent []string

	for k, st := range d.seats {
		if st.block != block {
			continue
		}

		absent = append(absent, d.p.Recruiters[st.away].Name)
		subs := st.all
		free := slices.ContainsFunc(subs, func(sub substitution) bool { return d.refuses(k, sub) == "" })

		switch {
		case len(subs) == 0:
			out = append(out, "nobody stands in for "+d.p.Recruiters[st.away].Name)
		case !free:
			for _, sub := range subs {
				if reason := d.refuses(k, sub); !slices.Contains(out, reason) {
					out = append(out, reason)
				}
			}
		}
	}

	if len(out) == 0 {
		return "not enough stand-ins for " + joinNames(absent) + " at once"
	}

	return strings.Join(out, "; ")
}
