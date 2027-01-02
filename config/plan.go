package config

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The plan file, a schedule written by WritePlan and read back by ReadPlan,
// in YAML or JSON:
//
//	from: 2026-11-02      # the period of the schedule; none for one day without date
//	to: 2026-11-06
//	candidates:
//	  candidate A:
//	    fixed: true       # convened: their appointments are kept as they are
//	    interviews:
//	      - date: 2026-11-03
//	        time: 09:00-10:00
//	        recruiters: [recruiter 1]
//	      - date: 2026-11-03
//	        time: 10:00-10:30
//	        recruiters: [recruiter 2, recruiter 3]     # a joint interview
//	      - date: 2026-11-03
//	        time: 11:00-12:00
//	        recruiters: [recruiter 1, recruiter 3]
//	        meeting: jury 2   # the name the problem file gives the meeting held
//	      - date: 2026-11-03
//	        time: 14:00-15:00
//	        recruiters: [recruiter 4]
//	        in-place-of: {recruiter 4: recruiter 5}    # a stand-in, and who is away
//	  candidate B:
//	    fixed: false      # may be planned again
//	    interviews:
//	      - date: 2026-11-04
//	        time: 09:00-10:00
//	        recruiters: [recruiter 3]
//	scores:               # for information, ignored when reading
//	  - {objective: priorities, priority: 1, value: 2, proven: false}
type planFile struct {
	Schema     string               `yaml:"$schema"`
	From       Date                 `yaml:"from"`
	To         Date                 `yaml:"to"`
	Candidates Named[planCandidate] `yaml:"candidates"`
}

type planCandidate struct {
	// Fixed is mandatory: forgetting to fix a convened candidate would move
	// their appointments without notice.
	Fixed      *bool           `yaml:"fixed"`
	Interviews []planInterview `yaml:"interviews"`
}

type planInterview struct {
	Date       string   `yaml:"date"`
	Time       string   `yaml:"time"`
	Recruiters []string `yaml:"recruiters"`
	// InPlaceOf says of a stand-in among them whose place they hold (see
	// planning.Replace): the recruiter the candidate asks for.
	InPlaceOf map[string]string `yaml:"in-place-of"`
	Meeting   string            `yaml:"meeting"` // the name of the meeting held, when the problem file gives it one: it tells it apart from any other
	Rank      int               `yaml:"rank"`    // of the meeting held, when it has one: two of the same people are told apart by it
	Place     *string           `yaml:"place"`   // of the alternative held of a choice with places, "" for one without: two juries of the same people are told apart by it
	Desk      int               `yaml:"desk"`    // of a recruiter at several desks, from 1; nought for the first free (see planning.Interview.Desk)
	Room      string            `yaml:"room"`    // where it is held, among the named rooms; empty for one the search finds
	line      int
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (pi *planInterview) UnmarshalYAML(n *yaml.Node) error { return own(pi.unmarshal(n)) }

func (pi *planInterview) unmarshal(n *yaml.Node) error {
	type plain planInterview

	var v plain
	if err := n.Decode(&v); err != nil {
		return err
	}

	*pi = planInterview(v)
	pi.line = n.Line

	return nil
}

var planKeys = shape{
	"$schema": nil, "from": nil, "to": nil, "scores": nil,
	"candidates": {"*": {"fixed": nil, "interviews": {"date": nil, "time": nil, "recruiters": nil, "in-place-of": {"*": nil}, "meeting": nil, "rank": nil, "place": nil, "desk": nil, "room": nil}}},
}

// Plan is a schedule read back by ReadPlan.
type Plan struct {
	// From and To are the period of the schedule (DateLayout), both empty
	// for one day without date. Its times count from the midnight of From
	// (see planning.Interval).
	From, To string
	// Schedule holds the interviews, as indexes of the problem; the
	// interviews of fixed candidates are marked Fixed.
	Schedule *planning.Schedule
	// Rejected lists the fixed plans left out because a name is not in the
	// problem; planning.Clean checks the others.
	Rejected []Rejected
	// Dropped tells which interviews of candidates who are not fixed are
	// left out, for the same reason.
	Dropped []string
	// Rehoused tells which interviews were held in a room that is not in
	// the problem any more: they are kept, and another room is found.
	Rehoused []string
	// StandIns tells who stands in for whom, and with which candidates: an
	// interview of the plan may be held by a stand-in of somebody the
	// candidate asks for (see planning.Replace).
	StandIns []string
	// Written is the plan as it was written, those who are gone included.
	Written *Written
}

// Rejected is a fixed plan left out by ReadPlan.
type Rejected struct {
	// Candidate is the index of the candidate in the problem, or -1 when
	// they are not in it.
	Candidate int
	// Name is the name of the candidate.
	Name   string
	Reason string
}

// ReadPlan reads a plan file (YAML or JSON) against problem p, which may
// have changed since; with fixAll, every candidate is taken as fixed. Names
// become indexes: the plan of a candidate with a name that is not in p (their
// own, or one of their recruiters) is left out, an alert when they are fixed
// (Rejected), a note otherwise (Dropped). Nothing else is checked:
// planning.Clean, or Search itself, sorts out what still fits.
//
// Where the plan has a stand-in in the place of somebody a candidate asks for
// (in-place-of, or else one of planning.Recruiter.StandIns), p is changed: the candidate asks for the
// stand-in from then on (see planning.Problem.StandIn).
func ReadPlan(data []byte, p *planning.Problem, fixAll bool) (*Plan, error) {
	doc, err := parse(data)
	if err != nil {
		return nil, err
	}

	root := doc.Content[0]
	if err := checkKeys(root, planKeys, ""); err != nil {
		return nil, err
	}

	var f planFile
	if err := root.Decode(&f); err != nil {
		return nil, typeError(err)
	}

	plan := &Plan{Schedule: &planning.Schedule{}}

	dates, err := Period(string(f.From), string(f.To))
	if err != nil {
		return nil, err
	}

	if len(dates) > 0 {
		plan.From, plan.To = dates[0], dates[len(dates)-1]
	}

	candidates := index(p.Candidates, func(c planning.Candidate) string { return c.Name })
	recruiters := index(p.Recruiters, func(r planning.Recruiter) string { return r.Name })

	// A plan of 0.50 or after writes the rank of each interview that holds
	// a ranked request: in it, an interview without one holds none. A plan
	// of 0.49 or before writes none, and tells nothing of ranks.
	ranked := false
	mine := make([][]int, len(p.Candidates)) // the requests of each candidate

	for r := range p.Requests {
		if c := p.Requests[r].Candidate; c >= 0 && c < len(mine) {
			mine[c] = append(mine[c], r)
		}
	}

	for _, e := range f.Candidates {
		for i := range e.Value.Interviews {
			ranked = ranked || e.Value.Interviews[i].Rank > 0
		}
	}

	var (
		stood []stoodIn
		with  []int // their candidates
	)

	for _, e := range f.Candidates {
		if e.Value.Fixed == nil {
			return nil, fmt.Errorf(`line %d: %s: "fixed" is missing (true: their appointments are kept as they are; false: they may be planned again)`,
				e.Line, e.Name)
		}

		fixed := *e.Value.Fixed || fixAll

		c, known := candidates[e.Name]
		if !known {
			if fixed {
				plan.Rejected = append(plan.Rejected, Rejected{Candidate: -1, Name: e.Name, Reason: "not in the problem file any more"})
			} else {
				plan.Dropped = append(plan.Dropped, e.Name+" is not in the problem file any more")
			}

			continue
		}

		ivs, standIns, unknown, err := readInterviews(p, c, mine[c], e.Value.Interviews, fixed, ranked, recruiters, dates)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name, err)
		}

		switch {
		case unknown == "":
			plan.Schedule.Interviews = append(plan.Schedule.Interviews, ivs...)
			plan.Rehoused = append(plan.Rehoused, goneRooms(p, e.Name, e.Value.Interviews)...)

			for _, st := range standIns {
				stood, with = append(stood, st), append(with, c)
			}
		case fixed:
			plan.Rejected = append(plan.Rejected, Rejected{Candidate: c, Name: e.Name, Reason: unknown})
		default:
			plan.Dropped = append(plan.Dropped, fmt.Sprintf("%s: %s", e.Name, unknown))
		}
	}

	plan.StandIns = tellStandIns(p, stood, with)
	plan.Written = writtenPlan(p, &f, dates)

	return plan, nil
}

// readInterviews converts the interviews pis of candidate c, whose requests
// are mine, in the period of dates, of a plan that gives ranks or not; it
// returns what is no longer in the problem, if anything: the first unknown
// recruiter, or meeting name. A plan of 0.52 or after writes the name of
// each interview that holds a named meeting: of a candidate whose
// interviews give names, an interview without one holds none.
func readInterviews(p *planning.Problem, c int, mine []int, pis []planInterview, fixed, ranked bool,
	recruiters map[string]int, dates []string,
) ([]planning.Interview, []stoodIn, string, error) {
	out := make([]planning.Interview, 0, len(pis))
	ranks := make([]int, 0, len(pis))
	places := make([]string, 0, len(pis))
	names := make([]string, 0, len(pis))

	for i := range pis {
		pi := &pis[i]

		when, err := ParseInterval(pi.Time)
		if err != nil {
			return nil, nil, "", fmt.Errorf("line %d: %w", pi.line, err)
		}

		day, err := dayIn(pi.Date, dates)
		if err != nil {
			return nil, nil, "", fmt.Errorf("line %d: %w", pi.line, err)
		}

		if len(pi.Recruiters) == 0 {
			return nil, nil, "", fmt.Errorf("line %d: an interview without recruiters", pi.line)
		}

		if pi.Rank < 0 {
			return nil, nil, "", fmt.Errorf("line %d: the rank of an interview is 1 or more", pi.line)
		}

		shift := time.Duration(day) * planning.DayLength
		iv := planning.Interview{Candidate: c, Start: when.Start + shift, End: when.End + shift, Fixed: fixed}

		for _, name := range pi.Recruiters {
			if NormalizeName(name) == "" {
				return nil, nil, "", fmt.Errorf("line %d: a recruiter without a name", pi.line)
			}

			h, known := recruiters[NormalizeName(name)]
			if !known {
				return nil, nil, NormalizeName(name) + " is not a recruiter of the problem file any more", nil
			}

			if slices.Contains(iv.Recruiters, h) {
				return nil, nil, "", fmt.Errorf("line %d: %s is given twice", pi.line, NormalizeName(name))
			}

			iv.Recruiters = append(iv.Recruiters, h)
		}

		slices.Sort(iv.Recruiters)

		if err := deskOf(p, &iv, pi); err != nil {
			return nil, nil, "", err
		}

		iv.Room = max(0, roomOf(p, pi.Room)) // of a room that is gone, another one is found (see goneRooms)

		out = append(out, iv)

		name := NormalizeName(pi.Meeting)
		if name != "" && !slices.ContainsFunc(mine, func(r int) bool { return p.Requests[r].MeetingName == name }) {
			return nil, nil, fmt.Sprintf("the meeting %q is not one of theirs in the problem file any more", name), nil
		}

		names = append(names, name)

		if ranked {
			ranks = append(ranks, pi.Rank)
		} else {
			ranks = append(ranks, -1)
		}

		if pi.Place != nil {
			places = append(places, NormalizeName(*pi.Place))
		} else {
			places = append(places, noPlace) // a plan of 0.49, or nothing of a choice with places
		}
	}

	told, unknown, err := toldStandIns(p, mine, out, pis, recruiters)
	if unknown != "" || err != nil {
		return nil, nil, unknown, err
	}

	found := slices.Concat(told, findStandIns(p, mine, out, pis))

	m := newMatcher(p, c, mine)
	m.named = slices.ContainsFunc(names, func(name string) bool { return name != "" })
	m.matchAll(out, ranks, places, names)

	keepStandIns(p, out, found)

	return out, found, "", nil
}

// deskOf sets the desk of iv, read from pi: one of those of its recruiter,
// who holds interviews at several desks, alone.
func deskOf(p *planning.Problem, iv *planning.Interview, pi *planInterview) error {
	if pi.Desk == 0 {
		return nil
	}

	h := iv.Recruiters[0]
	if pi.Desk < 0 || len(iv.Recruiters) > 1 || pi.Desk > max(1, p.Recruiters[h].Desks) {
		return fmt.Errorf("line %d: %s has no desk %d", pi.line, p.Recruiters[h].Name, pi.Desk)
	}

	if p.Recruiters[h].Desks > 1 { // desk 1 is the only one of a recruiter at one desk: a plan written when they had more
		iv.Desk = pi.Desk
	}

	return nil
}

// option is a way an interview may hold requests, and how well (see
// weight).
type option struct {
	requests []int
	score    int
}

// unmatched weighs an interview that holds nothing the plan could mean:
// any way of reading the others that leaves none so is better.
const unmatched = -100

// noPlace is the place of an interview whose plan gives none: no place is
// weighed. It is no name.
const noPlace = "\x00"

// matcher reads the interviews of a plan of one candidate.
type matcher struct {
	p        *planning.Problem
	c        int
	own      []int   // the requests of the candidate outside meetings
	meetings [][]int // the requests of each meeting of theirs, in the order of the problem
	twin     []int   // of each meeting, the first one alike: either holds what the other would
	named    bool    // the plan names the meetings the candidate holds: an interview without a name holds no named one
}

// newMatcher returns the matcher of candidate c, whose requests are mine.
func newMatcher(p *planning.Problem, c int, mine []int) *matcher {
	m := &matcher{p: p, c: c}
	at := map[int]int{} // the meetings by their number

	for _, r := range mine {
		req := &p.Requests[r]
		if req.Meeting == 0 {
			m.own = append(m.own, r)

			continue
		}

		k, seen := at[req.Meeting]
		if !seen {
			k = len(m.meetings)
			at[req.Meeting] = k
			m.meetings = append(m.meetings, nil)
		}

		m.meetings[k] = append(m.meetings[k], r)
	}

	first := map[string]int{}

	for k, meeting := range m.meetings {
		alike := make([]planning.Request, len(meeting))
		for i, r := range meeting {
			alike[i] = p.Requests[r]
			alike[i].Meeting = 0
		}

		slices.SortStableFunc(alike, func(a, b planning.Request) int { return cmp.Compare(a.Recruiter, b.Recruiter) })
		key := fmt.Sprintf("%v", alike) // the same people, in any order
		if _, seen := first[key]; !seen {
			first[key] = k
		}

		m.twin = append(m.twin, first[key])
	}

	return m
}

// matchAll sets the requests that interviews ivs hold, each interview at
// its rank in ranks and its place in places (see weight). The interviews
// are matched together: the requests of a meeting held by one are held by
// no other, and of the ways each may hold them (see optionsOf), those of
// the best weight in all are kept — a jury that sits only at nine holds the
// interview of nine, though a meeting of the same people comes first in
// the problem. Of as good ones, one that holds the most requests a served
// candidate holds (neither optional nor a guest's), then one in which the
// ranks follow the times, then the first: that of each interview in turn
// taking its best. Meetings alike are tried once, a way that cannot reach
// the best found is left, and the work stops short all the same, up to 64
// interviews a candidate, with the best found.
func (m *matcher) matchAll(ivs []planning.Interview, ranks []int, places, names []string) {
	// The best each interview may weigh, whatever the others hold.
	left := make([]int, len(ivs)+1) // of the interviews from i on
	for i := len(ivs) - 1; i >= 0; i-- {
		top := 0
		for _, o := range m.optionsOf(ivs[i], ranks[i], places[i], names[i], nil) {
			top = max(top, o.score)
		}

		left[i] = left[i+1] + top
	}

	most := 0 // the requests a served candidate holds

	most += m.needed(m.own)

	for _, meeting := range m.meetings {
		most += m.needed(meeting)
	}

	var (
		taken = map[int]bool{} // the requests held by the interviews before
		now   = make([][]int, len(ivs))
		best  [][]int
		fit   = 0
		held  = 0     // the needed requests the best holds
		order = false // its ranks follow the times
		work  = 0
	)

	var walk func(i, score, count int)

	walk = func(i, score, count int) {
		work++

		switch {
		case best == nil:
		case work > 1<<14, score+left[i] < fit:
			return
		case held == most && order && (score+left[i] == fit || fit == left[0]):
			return // nothing better to find: as good at best, and no tie to break
		}

		if i == len(ivs) {
			follow := ranksFollow(m.p, ivs, now)
			if best == nil || score > fit || score == fit && (count > held || count == held && follow && !order) {
				best, fit, held, order = slices.Clone(now), score, count, follow
			}

			return
		}

		for _, o := range m.optionsOf(ivs[i], ranks[i], places[i], names[i], taken) {
			for _, r := range o.requests {
				taken[r] = true
			}

			now[i] = o.requests
			walk(i+1, score+o.score, count+m.needed(o.requests))

			for _, r := range o.requests {
				delete(taken, r)
			}
		}
	}

	walk(0, 0, 0)

	for i := range ivs {
		ivs[i].Requests = best[i]
	}
}

// needed counts what a served candidate holds among requests: those
// neither optional (a guest's) nor an optional meeting with a team, a
// choice once, whichever of its alternatives.
func (m *matcher) needed(requests []int) int {
	n := 0
	seen := map[[2]int]bool{} // the choices, by meeting and number

	for _, r := range requests {
		req := &m.p.Requests[r]
		if req.Optional || req.OptionalMeeting {
			continue
		}

		if k := [2]int{req.Meeting, req.Choice}; req.Choice > 0 {
			if seen[k] {
				continue
			}

			seen[k] = true
		}

		n++
	}

	return n
}

// choiceHeld tells whether another alternative of the choice of request r,
// outside meetings, is taken: one of them is held, at most.
func (m *matcher) choiceHeld(r int, taken map[int]bool) bool {
	k := m.p.Requests[r].Choice

	return k > 0 && slices.ContainsFunc(m.own, func(o int) bool { return taken[o] && m.p.Requests[o].Choice == k })
}

// ranksFollow tells whether the ranks of what interviews ivs hold, held
// holding requests, follow their times: none after one of a higher rank.
func ranksFollow(p *planning.Problem, ivs []planning.Interview, held [][]int) bool {
	order := make([]int, len(ivs))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(ivs[a].Start, ivs[b].Start) })

	highest := 0

	for _, i := range order {
		rank := rankAmong(p, held[i])
		if rank > 0 && rank < highest {
			return false
		}

		highest = max(highest, rank)
	}

	return true
}

// optionsOf returns the ways interview iv, its recruiters sorted, may hold
// requests not taken yet, at rank and place (see weight), the best weighed
// first:
//
//   - a meeting whose people are these recruiters, none of its requests
//     taken, with one alternative of each choice in it (a meeting with
//     Host and Cam1 or Cam2); of meetings alike, the first not taken;
//   - a meeting with a team of which they are members, without the
//     members who did not come (see planning.Request.Team);
//   - requests outside meetings that bring exactly these people, their
//     recruiters and those they bring along (planning.Request.With), one
//     alternative of each choice at most.
//
// As good, they come in that order, as in 0.49. Failing all of them, the
// one way is the requests outside meetings whose people are there, for
// planning.Clean to say what no longer fits, weighed unmatched.
func (m *matcher) optionsOf(iv planning.Interview, rank int, place, name string, taken map[int]bool) []option {
	p, recruiters := m.p, iv.Recruiters
	free := func(meeting []int) bool { return !slices.ContainsFunc(meeting, func(r int) bool { return taken[r] }) }

	// An interview the plan names holds a meeting of that name, and nothing
	// else; one it does not, in a plan that names them, holds no named one.
	allowed := func(meeting []int) bool {
		given := p.Requests[meeting[0]].MeetingName
		if name != "" {
			return given == name
		}

		return !m.named || given == ""
	}

	var out []option

	weigh := func(requests []int) {
		if len(requests) > 0 {
			out = append(out, option{requests, weight(p, requests, iv, rank, place)})
		}
	}

	for k, meeting := range m.meetings {
		if !allowed(meeting) || !free(meeting) || k != m.firstFree(k, free) {
			continue
		}

		for _, held := range alternatives(p, meeting, recruiters) {
			if slices.Equal(peopleOf(p, held), recruiters) {
				weigh(held)
			}
		}
	}

	for k, team := range m.meetings {
		if p.Requests[team[0]].Team == 0 || !allowed(team) || !free(team) || k != m.firstFree(k, free) {
			continue
		}

		var present []int

		for _, r := range team {
			if slices.Contains(recruiters, p.Requests[r].Recruiter) {
				present = append(present, r)
			}
		}

		if len(present) == len(recruiters) && len(present) < len(team) {
			weigh(present)
		}
	}

	if name == "" {
		out = append(out, m.coverOutside(iv, rank, place, taken)...)
	}

	if out != nil {
		// As good, in a plan without ranks, the lowest rank first: the first
		// reading found then follows the times, as interviews go in order.
		order := func(o option) int {
			if r := rankAmong(p, o.requests); rank < 0 && r > 0 {
				return r
			}

			return math.MaxInt
		}

		slices.SortStableFunc(out, func(a, b option) int { return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(order(a), order(b))) })

		return out
	}

	// Nothing brings exactly these people: of the meeting named, those of
	// its requests the interview brings; otherwise the requests outside
	// meetings that bring some of them; for planning.Clean to say what no
	// longer fits — a recruiter no longer needed, one now met in a meeting.
	if name != "" {
		return m.namedOutside(recruiters, allowed, free)
	}

	var some []int

	for _, r := range m.own {
		req := &p.Requests[r]
		if (req.Choice == 0 || m.choiceHeld(r, taken)) && !taken[r] && subset(peopleOf(p, []int{r}), recruiters) {
			some = append(some, r) // an alternative of a choice held already: for Clean to say one is enough
		}
	}

	return []option{{some, unmatched}}
}

// firstFree returns the first meeting alike meeting k, free (none of its
// requests taken): k, or one before it that holds what k would.
func (m *matcher) firstFree(k int, free func([]int) bool) int {
	for j := m.twin[k]; j < k; j++ {
		if m.twin[j] == m.twin[k] && free(m.meetings[j]) {
			return j
		}
	}

	return k
}

// alternatives returns the ways meeting may be held by an interview with
// recruiters: its requests outside choices, with one alternative of each
// choice in it whose people are there; a few of them.
func alternatives(p *planning.Problem, meeting, recruiters []int) [][]int {
	var (
		sure    []int
		choices [][]int
		at      = map[int]int{}
	)

	for _, r := range meeting {
		k := p.Requests[r].Choice
		if k == 0 {
			sure = append(sure, r)

			continue
		}

		if !subset(peopleOf(p, []int{r}), recruiters) {
			continue // not this alternative
		}

		i, seen := at[k]
		if !seen {
			i = len(choices)
			at[k] = i
			choices = append(choices, nil)
		}

		choices[i] = append(choices[i], r)
	}

	if len(choices) < len(choiceNumbers(p, meeting)) {
		return nil // a choice of which no alternative is there
	}

	out := [][]int{sure}

	for _, alts := range choices {
		var next [][]int

		for _, held := range out {
			for _, r := range alts {
				if len(next) < 64 {
					next = append(next, append(slices.Clone(held), r))
				}
			}
		}

		out = next
	}

	for _, held := range out {
		slices.Sort(held)
	}

	return out
}

// choiceNumbers returns the choices of meeting, each once.
func choiceNumbers(p *planning.Problem, meeting []int) []int {
	var out []int

	for _, r := range meeting {
		if k := p.Requests[r].Choice; k > 0 && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}

	return out
}

// weight is how well requests fit interview iv at rank and place: 4 when
// the interview is inside the times of each of them, 2 when it lasts their
// length, 1 when the rank is theirs, 1 when the place is theirs (that of
// an alternative of a choice, see planning.Request.Place; "" for none).
// Rank 0, in a plan that gives ranks, is that of an interview holding no
// ranked request; -1, a plan that gives none, of 0.49 or before, weighs no
// rank: neither the ranked requests nor the others are preferred, and the
// times tell them apart (see matchAll). A plan says the place of each
// interview holding an alternative of a choice of which one has a place;
// noPlace, given for the others and in a plan of 0.49 or before, weighs
// none.
func weight(p *planning.Problem, requests []int, iv planning.Interview, rank int, place string) int {
	score := 0

	if within(p, requests, iv) {
		score += 4
	}

	if fits(p, requests, iv.End-iv.Start) {
		score += 2
	}

	if rank >= 0 && rankAmong(p, requests) == rank {
		score++
	}

	if place != noPlace && placeAmong(p, requests) == place {
		score++ // "" for none: a jury without a room of its own, where the plan says so
	}

	return score
}

// choiceOf returns the choice of request r: its candidate, meeting and
// number; that of no choice when it is none of one.
func choiceOf(p *planning.Problem, r int) [3]int {
	if req := &p.Requests[r]; req.Choice > 0 {
		return [3]int{req.Candidate, req.Meeting, req.Choice}
	}

	return [3]int{-1, 0, 0}
}

// placedChoices returns the choices of which an alternative has a place of
// its own.
func placedChoices(p *planning.Problem) map[[3]int]bool {
	out := map[[3]int]bool{}

	for r := range p.Requests {
		if p.Requests[r].Place != "" && p.Requests[r].Choice > 0 {
			out[choiceOf(p, r)] = true
		}
	}

	return out
}

// placeAmong returns the place of requests, the first that has one, "" for
// none.
func placeAmong(p *planning.Problem, requests []int) string {
	for _, r := range requests {
		if p.Requests[r].Place != "" {
			return p.Requests[r].Place
		}
	}

	return ""
}

// within tells whether interview iv is inside the times of each of
// requests that has times of its own.
func within(p *planning.Problem, requests []int, iv planning.Interview) bool {
	for _, r := range requests {
		times := slices.Clone(p.Requests[r].Availability)
		if times == nil {
			continue
		}

		slices.SortFunc(times, func(a, b planning.Interval) int { return cmp.Compare(a.Start, b.Start) })

		inside := false

		for i := 0; i < len(times) && !inside; i++ {
			from, to := times[i].Start, times[i].End
			for j := i + 1; j < len(times) && times[j].Start <= to; j++ { // nine to ten and ten to eleven
				to = max(to, times[j].End)
			}

			inside = from <= iv.Start && iv.End <= to
		}

		if !inside {
			return false
		}
	}

	return true
}

// fits tells whether requests, held in one interview, last length: the
// longest of their own durations, when they give one.
func fits(p *planning.Problem, requests []int, length time.Duration) bool {
	own := time.Duration(0)
	for _, r := range requests {
		own = max(own, p.Requests[r].Duration)
	}

	return own == 0 || own == length
}

// meetingNameOf returns the name of the meeting requests hold, "" for one
// without a name or none: a meeting is held alone, so its requests are
// those of one meeting.
func meetingNameOf(p *planning.Problem, requests []int) string {
	for _, r := range requests {
		if name := p.Requests[r].MeetingName; name != "" {
			return name
		}
	}

	return ""
}

// rankAmong returns the rank of requests, the first that has one, 0 for
// none.
func rankAmong(p *planning.Problem, requests []int) int {
	for _, r := range requests {
		if p.Requests[r].Rank > 0 {
			return p.Requests[r].Rank
		}
	}

	return 0
}

// peopleOf returns the people requests bring, sorted, each once: their
// recruiters and those who come along (see planning.Request.With).
func peopleOf(p *planning.Problem, requests []int) []int {
	var out []int

	for _, r := range requests {
		for _, h := range append([]int{p.Requests[r].Recruiter}, p.Requests[r].With...) {
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
	}

	slices.Sort(out)

	return out
}

// namedOutside returns what an interview named in the plan holds when it
// brings other people than its meeting: of the first meeting of the name
// that is free (allowed, free), the requests of the recruiters it brings;
// nothing when none is free.
func (m *matcher) namedOutside(recruiters []int, allowed, free func([]int) bool) []option {
	for k, meeting := range m.meetings {
		if !allowed(meeting) || !free(meeting) || k != m.firstFree(k, free) {
			continue
		}

		var some []int

		for _, r := range meeting {
			if slices.Contains(recruiters, m.p.Requests[r].Recruiter) {
				some = append(some, r)
			}
		}

		return []option{{some, unmatched}}
	}

	return []option{{nil, unmatched}}
}

// coverOutside returns the ways requests of the candidate outside meetings,
// not taken, bring exactly the recruiters of interview iv together, one
// alternative of each choice at most: the best weighed first (see weight),
// and of as good ones, the fewest requests, then the first in the order of
// the requests; a few of them, none when none do. A candidate who meets everybody together
// (planning.Candidate.Together) has one interview, which holds all their
// requests whose people are there, and an alternative of each choice
// whose people are, the most: a member of a jury met on their own account
// too is there once.
func (m *matcher) coverOutside(iv planning.Interview, rank int, place string, taken map[int]bool) []option {
	p, recruiters := m.p, iv.Recruiters

	var outside, sure []int

	together := p.Candidates[m.c].Together

	for _, r := range m.own {
		if taken[r] || m.choiceHeld(r, taken) || !subset(peopleOf(p, []int{r}), recruiters) {
			continue
		}

		req := &p.Requests[r]

		// In their one interview, whatever else is: the most requests win a
		// tie anyway, but tried in or out one by one, the requests of a
		// candidate with twenty of them would keep the search below busy up
		// to its limit of work.
		if together && req.Choice == 0 {
			sure = append(sure, r)

			continue
		}

		outside = append(outside, r)
	}

	// A depth-first search over these requests, each in or out, until the
	// people are exactly the recruiters. A candidate has few requests: the
	// work stops short all the same.
	var (
		found []option
		work  = 0
		chose = map[int]bool{} // the choices taken on the way
	)

	var walk func(i int, chosen []int)

	walk = func(i int, chosen []int) {
		work++
		if work > 1<<14 {
			return
		}

		if i == len(outside) {
			all := append(slices.Clone(sure), chosen...)
			if len(all) == 0 || !slices.Equal(peopleOf(p, all), recruiters) {
				return
			}

			found = append(found, option{all, weight(p, all, iv, rank, place)})

			return
		}

		r := outside[i]
		if k := p.Requests[r].Choice; (k == 0 || !chose[k]) && !m.sameChosen(r, chosen) {
			if k > 0 {
				chose[k] = true
			}

			walk(i+1, append(chosen, r))

			if k > 0 {
				chose[k] = false
			}
		}

		walk(i+1, chosen)
	}

	walk(0, nil)

	slices.SortStableFunc(found, func(a, b option) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}

		if together {
			return cmp.Compare(len(b.requests), len(a.requests)) // the most of them: all of theirs that are there
		}

		return cmp.Compare(len(a.requests), len(b.requests))
	})

	return found[:min(len(found), 16)]
}

// sameChosen tells whether request r, of a choice, has the recruiter of
// one of chosen, of another choice: choices that share recruiters meet each
// once (see planning.Request.Choice), and an interview with one of them
// holds one of these choices.
func (m *matcher) sameChosen(r int, chosen []int) bool {
	req := &m.p.Requests[r]

	return req.Choice > 0 && len(req.With) == 0 && slices.ContainsFunc(chosen, func(q int) bool {
		other := &m.p.Requests[q]

		return other.Choice > 0 && len(other.With) == 0 && other.Recruiter == req.Recruiter
	})
}

// subset tells whether every element of a is in b.
func subset(a, b []int) bool {
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}

	return true
}

// dayIn returns the day of date in the period of dates.
func dayIn(date string, dates []string) (int, error) {
	switch {
	case len(dates) == 0 && date == "":
		return 0, nil
	case len(dates) == 0:
		return 0, errors.New("an interview with a date in a plan without from and to")
	case date == "":
		return 0, errors.New(`the "date" of the interview is missing`)
	}

	d, err := ParseDate(date)
	if err != nil {
		return 0, err
	}

	day := slices.Index(dates, d)
	if day < 0 {
		return 0, fmt.Errorf("%s is out of the period of the plan, from %s to %s", d, dates[0], dates[len(dates)-1])
	}

	return day, nil
}

// WritePlan writes schedule s of problem p, for the period from from to to
// (empty for one day without date), in format fm, to be read back with
// ReadPlan. A candidate is written as fixed when their interviews are; the
// others are written with fixed: false, to set to true once they are
// convened.
func WritePlan(w io.Writer, p *planning.Problem, s *planning.Schedule, from, to string, fm Format) error {
	var order []int

	byCandidate := map[int][]planning.Interview{}
	placed := placedChoices(p)

	for _, iv := range s.Interviews {
		if _, ok := byCandidate[iv.Candidate]; !ok {
			order = append(order, iv.Candidate)
		}

		byCandidate[iv.Candidate] = append(byCandidate[iv.Candidate], iv)
	}

	cands := mapping()

	for _, c := range order {
		fixed := false
		ivs := make([]*yaml.Node, 0, len(byCandidate[c]))

		for _, iv := range byCandidate[c] {
			fixed = fixed || iv.Fixed

			who := make([]string, len(iv.Recruiters))
			for i, h := range iv.Recruiters {
				who[i] = p.Recruiters[h].Name
			}

			when := planning.Interval{Start: iv.Start, End: iv.End}

			item := mapping()
			if from != "" {
				item.Content = append(item.Content, scalar("date"), plain(DateOf(from, when.Day())))
			}

			item.Content = append(item.Content, scalar("time"), plain(when.String()), scalar("recruiters"), names(who))
			if places := placesHeld(p, iv); len(places) > 0 {
				item.Content = append(item.Content, scalar("in-place-of"), mapping(places...))
			}

			if iv.Desk > 0 {
				item.Content = append(item.Content, scalar("desk"), number(iv.Desk))
			}

			if iv.Room > 0 {
				item.Content = append(item.Content, scalar("room"), scalar(p.Rooms[iv.Room-1].Name))
			}

			if name := meetingNameOf(p, iv.Requests); name != "" {
				item.Content = append(item.Content, scalar("meeting"), scalar(name))
			}

			if rank := rankAmong(p, iv.Requests); rank > 0 {
				item.Content = append(item.Content, scalar("rank"), number(rank))
			}

			if slices.ContainsFunc(iv.Requests, func(r int) bool { return placed[choiceOf(p, r)] }) {
				item.Content = append(item.Content, scalar("place"), scalar(placeAmong(p, iv.Requests))) // "" for a jury without a room
			}
			if fm == JSON {
				item.Style = yaml.FlowStyle // one line
			}

			ivs = append(ivs, item)
		}

		cands.Content = append(cands.Content, scalar(p.Candidates[c].Name),
			mapping(scalar("fixed"), boolean(fixed), scalar("interviews"), list(ivs...)))
	}

	root := mapping()
	if from != "" {
		root.Content = append(root.Content, scalar("from"), plain(from), scalar("to"), plain(cmp.Or(to, from)))
	}

	root.Content = append(root.Content, scalar("candidates"), cands)

	if len(s.Scores) > 0 {
		scores := make([]*yaml.Node, len(s.Scores))

		for i, sc := range s.Scores {
			item := mapping(scalar("objective"), scalar(sc.Objective.String()))
			switch sc.Objective {
			case planning.MaxPriorities:
				item.Content = append(item.Content, scalar("priority"), number(sc.Priority))
			case planning.MaxUrgency:
				item.Content = append(item.Content, scalar("days-left"), number(sc.DaysLeft))
			case planning.MaxFairShare, planning.MaxRecruiterFairShare:
				item.Content = append(item.Content, scalar("share"), plain(fmt.Sprintf("%d/%d", sc.Held, sc.Asked)))
			case planning.MinRecruiterLoad:
				item.Content = append(item.Content, scalar("rank"), number(sc.Rank))
			case planning.MinRegret:
				item.Content = append(item.Content, scalar("regret"), number(sc.Regret))
			default:
			}

			item.Content = append(item.Content, scalar("value"), number(sc.Value), scalar("proven"), boolean(sc.Proven))
			item.Style = yaml.FlowStyle
			scores[i] = item
		}

		root.Content = append(root.Content, scalar("scores"), list(scores...))
	}

	return write(w, &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{root}}, fm)
}

func index[T any](items []T, name func(T) string) map[string]int {
	out := make(map[string]int, len(items))
	for i, it := range items {
		out[name(it)] = i
	}

	return out
}
