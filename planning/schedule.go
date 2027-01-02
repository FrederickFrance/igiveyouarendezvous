package planning

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Interview is a meeting between a candidate and one or more recruiters.
type Interview struct {
	Candidate  int
	Recruiters []int // sorted; more than one for a joint interview
	Requests   []int // the requests held by this interview
	Start, End time.Duration
	// Fixed marks an interview already announced, which the search keeps
	// exactly as it is (see SearchOptions.Start).
	Fixed bool
	// Desk is the desk of the recruiter where the interview is held, from
	// 1, when the recruiter holds interviews at several desks (see
	// Recruiter.Desks); zero otherwise, though desk 1, the only desk of a
	// recruiter who has one, is accepted for them in a schedule given. Zero
	// in a schedule given, it is the first desk free for the interview once
	// those of the others given are placed (see desks).
	Desk int
	// Room is the room where the interview is held, from 1, among
	// Problem.Rooms; zero without rooms. Zero in a schedule given, with
	// rooms, it is one the search finds, and Check finds that there is one.
	Room int
}

// Score is the value reached on one objective, or on one level of
// MaxPriorities, MaxUrgency, MaxFairShare, MaxRecruiterFairShare,
// MinRecruiterLoad or MinRegret.
type Score struct {
	Objective Objective
	// Priority is the priority level counted, for MaxPriorities.
	Priority int
	// DaysLeft is the number of days left counted, for MaxUrgency.
	DaysLeft int
	// Held and Asked are the share counted, for MaxFairShare: the
	// candidates who get Held of every Asked meetings they asked for, in
	// lowest terms (0 and 1 for those who get none); for
	// MaxRecruiterFairShare, the recruiters who get Held of every Asked
	// meetings asked of them.
	Held, Asked int
	// Rank is the recruiter counted, for MinRecruiterLoad: 1 for the most
	// loaded, 2 for the next, and so on down to the least.
	Rank int
	// Regret is the regret counted, for MinRegret: the candidates whose
	// regret is that much.
	Regret int
	// Value is a count for MaxPriorities and MaxUrgency (the complete
	// candidates of the level), MaxFairShare (the candidates with the share),
	// MaxRecruiterFairShare (the recruiters with the share), MinRegret
	// (the candidates with the regret), MaxCompleteCandidates, MaxMeetings, MinInterviews,
	// MinRecruiters, MinRecruiterHalfDays, MinRecruiterPlaces, MinRecruiterVisits
	// and MinPanelSpread, a sum of scores for MinPreferences, and minutes for the other
	// objectives (for MinEndTimes: the sum of the end times, in minutes after
	// midnight; for MinRecruiterLoad: the time the interviews of the
	// recruiter of that rank cover).
	Value int
	// Proven tells whether Value is proven optimal, given the values reached
	// on the previous objectives.
	Proven bool
	// Bound is a value no schedule can beat on this criterion, when one is
	// known: the most candidates the recruiters have the hours for, say. It
	// says how much room is left above a Value that is not proven — "147
	// served, at most 154 possible" is of use, "147, not proven" is not. It
	// counts the interviews kept from the schedule to start from, as Value
	// does. Zero when nothing better than the obvious is known, and for the
	// objectives whose bound only holds for the schedules that do as well on
	// the objectives before it, such as MinRecruiterLoad or
	// MinRecruiterSpan: it proves without being told.
	Bound int
}

// Schedule is the plan of a period.
type Schedule struct {
	Interviews  []Interview // sorted by start, then candidate
	Unscheduled []int       // requests not held; Remaining tells which are still to plan
	Impossible  []int       // unscheduled requests that no day with the same availabilities can hold
	// OutOfReach lists the impossible requests that a journey alone
	// forbids: the candidate and the recruiters are free together long
	// enough, but not once the journey from where a recruiter starts the
	// day, or to where they end it, is counted (see Recruiter.Bases).
	OutOfReach []int
	// NoRoom lists the impossible requests that the rooms alone forbid:
	// everybody is free together long enough, but no room that holds them
	// all is (see Problem.Rooms).
	NoRoom []int
	// Absent lists the people, as indexes of their requests' recruiters and
	// candidates, who are available at no time of the period (on the open
	// days, within the hours of the day, outside the breaks): their
	// requests are all impossible.
	Absent struct{ Recruiters, Candidates []int }
	Scores []Score // one per objective (MaxPriorities, MaxUrgency: per level), in priority order
	Step   time.Duration
}

// Proven tells whether every score is proven optimal.
func (s *Schedule) Proven() bool {
	for _, sc := range s.Scores {
		if !sc.Proven {
			return false
		}
	}

	return true
}

// Remaining returns the problem left: the same people, with the same
// availabilities, and only the requests still to hold. Those are the
// requests that were not held, but for the optional ones (see
// Request.Optional) of the candidates who are complete — their interviews
// took place, and a guest who missed one is not asked again to an interview
// that is over — for the alternatives of a choice made (see
// Request.Choice), and for the members who missed a meeting with their
// team that took place (see Request.Team): it is over too, and a member
// asked again on their own would be no team. A meeting of an organisation
// (see Request.Shared) remains whole, every delegate's copy of it, when no
// delegate held it, and not at all when one did. The links (see
// Problem.Links) remain as they are written: the group the schedule met
// is not carried over, and what remains chooses again.
func (s *Schedule) Remaining(p *Problem) *Problem {
	next := &Problem{
		Recruiters:    slices.Clone(p.Recruiters),
		Candidates:    slices.Clone(p.Candidates),
		JointGroups:   p.JointGroups,
		Panels:        p.Panels,
		Teams:         p.Teams,
		Organisations: p.Organisations,
		Travel:        p.Travel,
		Precedences:   p.Precedences,
		Apart:         p.Apart,
		Links:         p.Links,
	}

	held := make([]bool, len(p.Requests))
	for r := range held {
		held[r] = !slices.Contains(s.Unscheduled, r)
	}

	complete := completeCandidates(p, held)

	unit, n := p.units()
	chosen := make([]bool, n) // a choice made: its other alternatives are not to plan
	spare := p.spares()

	type meeting struct{ candidate, meeting int }

	met := map[meeting]bool{} // the meetings with a team that took place

	for r, h := range held {
		chosen[unit[r]] = chosen[unit[r]] || h

		if req := &p.Requests[r]; h && req.Team > 0 {
			met[meeting{req.Candidate, req.Meeting}] = true
		}
	}

	holders := p.sharedHolders(held)

	for _, r := range s.Unscheduled {
		req := p.Requests[r]
		if req.Team > 0 && met[meeting{req.Candidate, req.Meeting}] {
			continue
		}

		if req.Shared > 0 {
			if len(holders[req.Shared]) == 0 && !chosen[unit[r]] {
				next.Requests = append(next.Requests, req)
			}

			continue
		}

		if !chosen[unit[r]] && (!spare[r] || !complete[req.Candidate]) {
			next.Requests = append(next.Requests, req)
		}
	}

	return next
}

func sortInterviews(interviews []Interview) {
	slices.SortFunc(interviews, func(a, b Interview) int {
		return cmp.Or(
			cmp.Compare(a.Start, b.Start),
			cmp.Compare(a.Candidate, b.Candidate),
			slices.Compare(a.Recruiters, b.Recruiters),
		)
	})
}

// Check verifies, independently of the search, that the schedule satisfies
// every rule of the problem and options, and holds every candidate marked
// Required: a schedule without them is no answer (see Candidate.Required),
// and Search returns none.
func Check(p *Problem, opts Options, s *Schedule) error {
	if len(p.Links) > 0 {
		if err := p.given(opts); err != nil {
			return err
		}

		if err := Check(p.unlinked(), opts, s); err != nil {
			return err
		}

		return checkLinks(p, s)
	}

	if q, d := p.withDesks(); d != nil {
		return checkWithDesks(p, q, d, opts, s)
	}

	if err := checkRules(p, opts, s); err != nil {
		return err
	}

	return requiredHeld(p, s)
}

// checkRules is Check without the required candidates: what a schedule
// the search starts from, or is still building, must keep.
func checkRules(p *Problem, opts Options, s *Schedule) error {
	o, err := p.withDefaults(opts)
	if err != nil {
		return err
	}

	if err := p.check(o); err != nil {
		return err
	}

	if slices.ContainsFunc(s.Interviews, func(iv Interview) bool { return iv.Desk < 0 || iv.Desk > 1 }) { // desk 1 is the only one of all (see desks)
		return errDesks
	}

	held := make([]int, len(p.Requests))
	breaks := o.everyDay(o.Breaks)
	g := newCheckIndex(p)

	for _, iv := range s.Interviews {
		if err := checkInterview(p, o, iv, held, breaks, g); err != nil {
			return err
		}
	}

	if err := checkMeetingsWhole(p, s); err != nil {
		return err
	}

	var unscheduled []int

	for r, n := range held {
		switch n {
		case 0:
			unscheduled = append(unscheduled, r)
		case 1:
		default:
			return fmt.Errorf("%s meets %s %d times", candidateOf(p, r), recruiterOf(p, r), n)
		}
	}

	if !slices.Equal(unscheduled, s.Unscheduled) {
		return errors.New("the list of unscheduled requests is wrong")
	}

	if err := checkShared(p, heldOnce(held)); err != nil {
		return err
	}

	for h, n := range meetingsWith(p, heldOnce(held)) {
		if most := p.Recruiters[h].MaxMeetings; most > 0 && n > most {
			return fmt.Errorf("%s has %d meetings, more than %d", p.Recruiters[h].Name, n, most)
		}
	}

	if err := cmp.Or(checkOverlaps(p, s), checkPerDay(p, s)); err != nil {
		return err
	}

	if err := checkBases(p, o, s); err != nil {
		return err
	}

	if err := checkRooms(p, o, s); err != nil {
		return err
	}

	if err := checkNamedRooms(p, o, s); err != nil {
		return err
	}

	if err := checkSpread(p, o, s); err != nil {
		return err
	}

	if err := checkPrecedences(p, s); err != nil {
		return err
	}

	if err := checkContinuous(p, s); err != nil {
		return err
	}

	return checkCandidates(p, o, s, held, breaks)
}

// checkContinuous tells whether every continuous guest (see
// Recruiter.Continuous), once away from a visit they are invited to, stays
// away for the rest of the day.
func checkContinuous(p *Problem, s *Schedule) error {
	for g := range p.Recruiters {
		r := &p.Recruiters[g]
		if !r.Continuous {
			continue
		}

		if day, back := comesBack(p, s.Interviews, g); back {
			return fmt.Errorf("%s leaves the visits of day %d and comes back to a later one, and is continuous",
				r.Name, day+1)
		}
	}

	return nil
}

// comesBack tells whether guest g, on some day, is in a visit, away from a
// later one and back at a later one still; and on which day first. The
// visits are the interviews of the candidates who meet g, as a guest or
// not, in the order of time. Those that start together are read together,
// whichever is listed first, and do not hide one another: in one of them, g
// is still away from the others, and back if in a later one. Read so, a
// schedule that keeps the rule keeps it with any of its interviews taken
// out, which resuming from a part of it relies on.
func comesBack(p *Problem, interviews []Interview, g int) (int, bool) {
	inviting := map[int]bool{}

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Recruiter == g {
			inviting[r.Candidate] = true
		}
	}

	var visits []Interview

	for _, iv := range interviews {
		if inviting[iv.Candidate] {
			visits = append(visits, iv)
		}
	}

	slices.SortFunc(visits, func(a, b Interview) int { return cmp.Compare(a.Start, b.Start) })

	first := -1

	seen, away := false, false

	for i := 0; i < len(visits); {
		day := int(visits[i].Start / DayLength)
		if i > 0 && day != int(visits[i-1].Start/DayLength) {
			seen, away = false, false
		}

		with, without := false, false

		j := i
		for ; j < len(visits) && visits[j].Start == visits[i].Start; j++ {
			if slices.Contains(visits[j].Recruiters, g) {
				with = true
			} else {
				without = true
			}
		}

		if with && away && (first < 0 || day < first) {
			first = day
		}

		seen = seen || with
		away = seen && without
		i = j
	}

	return first, first >= 0
}

// checkPrecedences tells whether every candidate asked to come before
// another is over before that one begins. A candidate with no interview
// constrains nobody: the order holds between the interviews that take
// place, and a candidate left out of the schedule holds nothing back.
func checkPrecedences(p *Problem, s *Schedule) error {
	if len(p.Precedences) == 0 {
		return nil
	}

	first := map[int]time.Duration{}
	last := map[int]time.Duration{}

	for _, iv := range s.Interviews {
		if t, seen := first[iv.Candidate]; !seen || iv.Start < t {
			first[iv.Candidate] = iv.Start
		}

		if t, seen := last[iv.Candidate]; !seen || iv.End > t {
			last[iv.Candidate] = iv.End
		}
	}

	for _, pr := range p.Precedences {
		end, held := last[pr.Before]
		start, taken := first[pr.After]

		if !held || !taken {
			continue
		}

		if end > start {
			return fmt.Errorf("%s comes before %s, but ends at %s and %s starts at %s",
				p.Candidates[pr.Before].Name, p.Candidates[pr.After].Name,
				Clock(end), p.Candidates[pr.After].Name, Clock(start))
		}
	}

	return nil
}

// checkSpread tells whether the recruiters' breaks sit within
// Options.BreakSpread, counting only those with at least two interviews.
func checkSpread(p *Problem, o Options, s *Schedule) error {
	if o.BreakSpread == nil {
		return nil
	}

	lo, hi, loAt, hiAt := -1, 0, "", ""

	for h := range p.Recruiters {
		if interviewsWith(p, s, h) < 2 {
			continue
		}

		n := recruiterBreaks(s, h)
		if lo < 0 || n < lo {
			lo, loAt = n, p.Recruiters[h].Name
		}

		if n > hi {
			hi, hiAt = n, p.Recruiters[h].Name
		}
	}

	if lo < 0 || hi-lo <= *o.BreakSpread {
		return nil
	}

	return fmt.Errorf("%s waits %s and %s %s, which is %d apart for a break spread of %d",
		hiAt, plural(hi, "time"), loAt, plural(lo, "time"), hi-lo, *o.BreakSpread)
}

// interviewsWith counts the interviews recruiter h sits in, a sitting as one
// (see sittings).
func interviewsWith(p *Problem, s *Schedule, h int) int {
	var mine []Interview

	for _, iv := range s.Interviews {
		if slices.Contains(iv.Recruiters, h) {
			mine = append(mine, iv)
		}
	}

	return p.sittings(h, mine)
}

// sittings counts the interviews ivs of recruiter h as the recruiter lives
// them: one by one, or, for a recruiter who receives several candidates at
// once (see Recruiter.Capacity), one per sitting. Whoever receives three
// candidates together came once, and is no more to be compared with those
// who wait between two interviews than somebody who met one candidate.
func (p *Problem) sittings(h int, ivs []Interview) int {
	if !p.sits(h) {
		return len(ivs)
	}

	starts := map[time.Duration]bool{}
	for _, iv := range ivs {
		starts[iv.Start] = true
	}

	return len(starts)
}

// checkRooms tells whether the schedule ever holds more interviews at once
// than there are rooms. It sweeps the starts and the ends in time order,
// counting what is open: an interview ending where another begins does not
// need two rooms, so the ends are taken before the starts at an equal time.
func checkRooms(p *Problem, o Options, s *Schedule) error {
	if o.Rooms <= 0 {
		return nil
	}

	type sitting struct {
		recruiters string
		start, end time.Duration
	}

	seen := map[sitting]bool{} // a sitting takes one room, however many candidates are in

	type event struct {
		at    time.Duration
		delta int
	}

	events := make([]event, 0, 2*len(s.Interviews))

	for _, iv := range s.Interviews {
		if seatsOf(p, iv) > 1 {
			key := sitting{fmt.Sprint(iv.Recruiters), iv.Start, iv.End}
			if seen[key] {
				continue
			}

			seen[key] = true
		}

		events = append(events, event{iv.Start, 1}, event{iv.End, -1})
	}

	slices.SortFunc(events, func(a, b event) int {
		if a.at != b.at {
			return int(a.at - b.at)
		}

		return a.delta - b.delta
	})

	open := 0

	for _, e := range events {
		if open += e.delta; open > o.Rooms {
			return fmt.Errorf("%d interviews at %s, with %s", open, Clock(e.at), plural(o.Rooms, "room"))
		}
	}

	return nil
}

// checkMeetingsWhole checks that a meeting is held in one interview: its
// requests are met at once (see Request.Meeting), so that two interviews
// holding requests of the same meeting of a candidate, each with some of
// its people, are one meeting held twice, even when no request is.
func checkMeetingsWhole(p *Problem, s *Schedule) error {
	type meeting struct{ candidate, meeting int }

	seen := map[meeting]bool{}

	for _, iv := range s.Interviews {
		if len(iv.Requests) == 0 || iv.Requests[0] < 0 || iv.Requests[0] >= len(p.Requests) {
			continue // told by checkInterview
		}

		m := meeting{iv.Candidate, p.Requests[iv.Requests[0]].Meeting}
		if m.meeting == 0 {
			continue
		}

		if seen[m] {
			return fmt.Errorf("%s has meeting %d in two interviews: a meeting is held in one", p.Candidates[iv.Candidate].Name, m.meeting)
		}

		seen[m] = true
	}

	return nil
}

// checkIndex is what checkGathering reads of a problem, made once for all
// the interviews of a schedule: the unit of each request (see
// Problem.units), and the requests of each candidate, in their order.
type checkIndex struct {
	unit []int
	mine [][]int
}

func newCheckIndex(p *Problem) *checkIndex {
	g := &checkIndex{mine: make([][]int, len(p.Candidates))}
	g.unit, _ = p.units()

	for r := range p.Requests {
		if c := p.Requests[r].Candidate; c >= 0 && c < len(g.mine) {
			g.mine[c] = append(g.mine[c], r)
		}
	}

	return g
}

func checkInterview(p *Problem, o Options, iv Interview, held []int, breaks []Interval, g *checkIndex) error {
	if iv.Candidate < 0 || iv.Candidate >= len(p.Candidates) {
		return fmt.Errorf("interview with unknown candidate %d", iv.Candidate)
	}

	candidate := p.Candidates[iv.Candidate].Name
	if len(iv.Requests) == 0 {
		return fmt.Errorf("interview of %s without request", candidate)
	}

	var recruiters []int

	meeting := -1 // of the requests, 0 outside meetings

	for _, r := range iv.Requests {
		if r < 0 || r >= len(p.Requests) || p.Requests[r].Candidate != iv.Candidate {
			return fmt.Errorf("interview of %s holds a request of somebody else", candidate)
		}

		m := p.Requests[r].Meeting
		if meeting >= 0 && m != meeting {
			return fmt.Errorf("interview of %s mixes meetings", candidate)
		}

		meeting = m

		held[r]++
	}

	recruiters = p.gather(iv.Requests)

	if err := checkGathering(p, o, iv, recruiters, meeting, g); err != nil {
		return err
	}

	length := p.length(iv.Requests, o)

	if !slices.Equal(recruiters, iv.Recruiters) {
		return fmt.Errorf("interview of %s: recruiters do not match the requests", candidate)
	}

	if iv.End-iv.Start != length {
		return fmt.Errorf("interview of %s lasts %s instead of %s", candidate, iv.End-iv.Start, length)
	}

	when := Interval{iv.Start, iv.End}

	switch {
	case when.Day() < 0 || when.Day() >= o.days() || iv.End > time.Duration(when.Day()+1)*DayLength:
		return fmt.Errorf("interview of %s %s out of the days of the period", candidate, when)
	case !o.open(when.Day()):
		return fmt.Errorf("interview of %s on day %d, which is closed", candidate, when.Day())
	case !iv.Fixed && when.Day() < o.NotBefore:
		return fmt.Errorf("interview of %s on day %d, before day %d of the new interviews, without being fixed", candidate, when.Day(), o.NotBefore)
	case overlaps(breaks, iv.Start, iv.End):
		return fmt.Errorf("interview of %s %s during a break", candidate, when)
	case !inside(availability(p.Candidates[iv.Candidate].Availability, o), iv.Start, iv.End):
		return fmt.Errorf("%s is not available %s", candidate, when)
	}

	for _, h := range recruiters {
		if !inside(availability(p.Recruiters[h].Availability, o), iv.Start, iv.End) {
			return fmt.Errorf("%s is not available %s", p.Recruiters[h].Name, when)
		}
	}

	for _, r := range iv.Requests {
		if a := p.Requests[r].Availability; a != nil && !inside(availability(a, o), iv.Start, iv.End) {
			return fmt.Errorf("interview of %s with %s %s, out of the times of that meeting", candidate, p.Recruiters[p.Requests[r].Recruiter].Name, when)
		}
	}

	return nil
}

// checkOverlaps verifies that nobody is in two interviews at once.
func checkOverlaps(p *Problem, s *Schedule) error {
	type busy struct {
		name string
		iv   Interval
	}

	byPerson := map[string][]busy{}

	for _, iv := range s.Interviews {
		span := Interval{iv.Start, iv.End}
		name := p.Candidates[iv.Candidate].Name
		byPerson["c"+name] = append(byPerson["c"+name], busy{name, span})

		for _, h := range iv.Recruiters {
			if p.sits(h) {
				continue // see checkSittings
			}

			name, key := p.Recruiters[h].Name, fmt.Sprint("r", h) // by index: the desks of a recruiter share their name
			byPerson[key] = append(byPerson[key], busy{name, span})
		}
	}

	for _, list := range byPerson {
		for i, a := range list {
			for _, b := range list[:i] {
				if a.iv.Start < b.iv.End && b.iv.Start < a.iv.End {
					return fmt.Errorf("%s has two interviews at once (%s and %s)", a.name, b.iv, a.iv)
				}
			}
		}
	}

	if err := checkSittings(p, s); err != nil {
		return err
	}

	if err := checkTablesHeld(p, s); err != nil {
		return err
	}

	return checkRecruiterGaps(p, s)
}

// checkSittings verifies the interviews of the recruiters who receive
// several candidates at once (see Recruiter.Capacity): those that overlap
// are one sitting, with the same start and the same end, at the same place,
// of candidates of one track, as many as the capacity at most.
func checkSittings(p *Problem, s *Schedule) error {
	j := p.journeys()

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if !p.sits(h) {
			continue
		}

		var list []Interview

		for _, iv := range s.Interviews {
			if slices.Contains(iv.Recruiters, h) {
				list = append(list, iv)
			}
		}

		for i, a := range list {
			seated := p.seatsTaken(a.Candidate)

			for k, b := range list {
				if k == i || a.Start >= b.End || b.Start >= a.End {
					continue
				}

				ca, cb := p.Candidates[a.Candidate], p.Candidates[b.Candidate]

				switch {
				case a.Start != b.Start || a.End != b.End:
					return fmt.Errorf("%s has two sittings at once (%s and %s)", r.Name, Interval{b.Start, b.End}, Interval{a.Start, a.End})
				case !slices.Equal(a.Recruiters, b.Recruiters) || teamOf(p, a) != teamOf(p, b):
					return fmt.Errorf("%s receives %s and %s at once, with others each time", r.Name, ca.Name, cb.Name)
				case ca.Track != cb.Track:
					return fmt.Errorf("%s receives %s and %s together, who are not of the same track", r.Name, ca.Name, cb.Name)
				case j.placeOfInterview(p, a) != j.placeOfInterview(p, b):
					return fmt.Errorf("%s receives %s and %s together, who are not at the same place", r.Name, ca.Name, cb.Name)
				}

				seated += p.seatsTaken(b.Candidate)
			}

			if seats := seatsOf(p, a); seated > seats && len(a.Recruiters) > 1 {
				return fmt.Errorf("%s receive %s at %s, and have room for %d together",
					recruiterNames(p, a.Recruiters), p.seatedText(seated), Clock(a.Start), seats)
			} else if seated > seats {
				return fmt.Errorf("%s receives %s at %s, and has room for %d", r.Name, p.seatedText(seated), Clock(a.Start), seats)
			}
		}
	}

	return nil
}

// seatsOf returns how many candidates interview iv may hold at once: the
// least of the capacities of its recruiters, which is the capacity of a
// recruiter who interviews alone, and of the members of a team present
// (see Problem.Teams).
func seatsOf(p *Problem, iv Interview) int {
	seats := math.MaxInt
	for _, h := range iv.Recruiters {
		seats = min(seats, max(1, p.Recruiters[h].Capacity))
	}

	return seats
}

// teamOf returns the team (from 1) that interview iv meets, or 0.
func teamOf(p *Problem, iv Interview) int {
	if len(iv.Requests) == 0 {
		return 0
	}

	return p.Requests[iv.Requests[0]].Team
}

// checkRecruiterGaps verifies the time between any two interviews of each
// recruiter, nights included: their gap, and the journey between the places
// of the interviews (that of the candidate, or of the alternative held).
func checkRecruiterGaps(p *Problem, s *Schedule) error {
	j := p.journeys()
	travel := j.needed()

	type meeting struct {
		iv        Interval
		candidate int
		place     int
	}

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if r.MinGap <= 0 && !travel {
			continue
		}

		var list []meeting

		for _, iv := range s.Interviews {
			if slices.Contains(iv.Recruiters, h) {
				list = append(list, meeting{Interval{iv.Start, iv.End}, iv.Candidate, j.placeOfInterview(p, iv)})
			}
		}

		slices.SortFunc(list, func(a, b meeting) int { return cmp.Compare(a.iv.Start, b.iv.Start) })

		for i, a := range list {
			for _, b := range list[i+1:] {
				if b.iv.Start >= a.iv.End+r.MinGap+j.longest[a.candidate] {
					break // and so are the next ones
				}

				if r.Capacity > 1 && a.iv == b.iv {
					continue // one sitting
				}

				journey := j.apart(a.place, b.place)
				if gap := b.iv.Start - a.iv.End; gap < r.MinGap+journey {
					return gapError(*r, gap, a.iv, b.iv, j.places, a.place, b.place, journey)
				}
			}
		}
	}

	return nil
}

// checkBases verifies the journeys of the recruiters from where they start
// a day and to where they end it (see Recruiter.Bases): each of their
// interviews at a place leaves the time of the journey from the start of
// their day, and to its end.
func checkBases(p *Problem, o Options, s *Schedule) error {
	var j *journeys

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if !r.Bases.Named() {
			continue
		}

		if j == nil {
			trips := p.journeys()
			j = &trips
		}

		avail := availability(r.Availability, o)

		for _, iv := range s.Interviews {
			if !slices.Contains(iv.Recruiters, h) {
				continue
			}

			if err := j.baseError(r, avail, iv, j.placeOfInterview(p, iv)); err != nil {
				return err
			}
		}
	}

	return nil
}

// gapError tells that recruiter r has only gap between interviews a and b,
// at places pa and pb (indices into places).
func gapError(r Recruiter, gap time.Duration, a, b Interval, places []string, pa, pb int, journey time.Duration) error {
	if journey == 0 {
		return fmt.Errorf("%s has %s between two interviews (%s and %s), less than their gap of %s",
			r.Name, gap, a, b, r.MinGap)
	}

	need := "the journey of " + journey.String()
	if r.MinGap > 0 {
		need += " and their gap of " + r.MinGap.String()
	}

	return fmt.Errorf("%s has %s between two interviews (%s in %s and %s in %s), less than %s",
		r.Name, gap, a, places[pa], b, places[pb], need)
}

// checkGathering verifies who meets candidate c in interview iv: the whole
// of one meeting and nobody else, or the rules of the panels, the joint
// groups and Candidate.Together outside meetings.
func checkGathering(p *Problem, o Options, iv Interview, recruiters []int, meeting int, g *checkIndex) error {
	c := iv.Candidate
	candidate := p.Candidates[c].Name

	for i, h := range recruiters {
		if slices.Contains(recruiters[:i], h) {
			return fmt.Errorf("interview of %s: %s twice", candidate, p.Recruiters[h].Name)
		}
	}

	if meeting > 0 {
		var all []int

		for _, r := range g.mine[c] {
			if p.Requests[r].Meeting == meeting {
				all = append(all, r)
			}
		}

		if ok, who := gathered(p, g.unit, all, iv.Requests); !ok {
			return fmt.Errorf("%s meets %s in one interview, without anybody else", candidate, who)
		}

		return nil
	}

	// The panels and joint groups are those of the recruiters of the
	// requests: who comes along with a request comes with it (see
	// Request.With), whatever the groups.
	heads := p.heads(iv.Requests)

	if err := p.panel(c, heads); err != nil {
		return err
	}

	if err := p.joint(c, heads, o); err != nil {
		return fmt.Errorf("joint interview of %s with %w", candidate, err)
	}

	// Two meetings with one recruiter, alone and at the head of a jury for
	// instance, are two interviews as well, unless they may be joined.
	if len(heads) == 1 && len(iv.Requests) > 1 && !p.Candidates[c].Together && p.panelOf(heads[0]) < 0 &&
		!slices.ContainsFunc(p.JointGroups, func(group []int) bool { return slices.Contains(group, heads[0]) }) {
		return fmt.Errorf("joint interview of %s with %s, twice, and of no joint group", candidate, p.Recruiters[heads[0]].Name)
	}

	// The most of a joint interview counts the meetings it joins, as the
	// search does, somebody asked for twice included.
	if o.MaxJointSize > 0 && len(iv.Requests) > o.MaxJointSize && !p.Candidates[c].Together && p.panelOf(heads[0]) < 0 {
		return fmt.Errorf("joint interview of %s: more than %s", candidate, plural(o.MaxJointSize, "meeting"))
	}

	if p.Candidates[c].Together {
		if ok, _ := gathered(p, g.unit, g.mine[c], iv.Requests); !ok {
			return fmt.Errorf("%s meets everybody together, in one interview", candidate)
		}
	}

	return nil
}

// gathered tells whether an interview holding the requests held gathers
// everybody the requests of all cannot do without: everybody but the guests
// (see Request.Optional), each of whom comes along when they are free at
// that time, and one alternative of each choice (see Request.Choice). A
// gathering made of guests only has nobody to be held around: it is held
// whole. It also returns who is needed, in words, for a message.
func gathered(p *Problem, unit, all, held []int) (bool, string) {
	guests := true // all of them: then nobody is let off
	for _, r := range all {
		guests = guests && p.Requests[r].Optional
	}

	// The units needed, each with its recruiters, in the order of the
	// recruiters, and whether the interview holds one of them.
	type need struct {
		names []int
		in    bool
	}

	var (
		order []int
		needs = map[int]*need{}
	)

	for _, r := range all {
		if p.Requests[r].Optional && !guests {
			continue
		}

		u := unit[r]
		if needs[u] == nil {
			needs[u] = &need{}
			order = append(order, u)
		}

		needs[u].names = append(needs[u].names, p.Requests[r].Recruiter)
		needs[u].in = needs[u].in || slices.Contains(held, r)
	}

	slices.SortStableFunc(order, func(a, b int) int { return slices.Min(needs[a].names) - slices.Min(needs[b].names) })

	ok := true
	words := make([]string, 0, len(order))

	for _, u := range order {
		ok = ok && needs[u].in

		names := slices.Sorted(slices.Values(needs[u].names))
		if len(names) == 1 {
			words = append(words, p.Recruiters[names[0]].Name)

			continue
		}

		alternatives := make([]string, len(names))
		for i, h := range names {
			alternatives[i] = p.Recruiters[h].Name
		}

		words = append(words, "one of "+strings.Join(alternatives, " or "))
	}

	return ok, joinNames(words)
}

// joinNames joins names as recruiterNames does: "A and B", "A, B and C".
func joinNames(names []string) string {
	if len(names) < 3 {
		return strings.Join(names, " and ")
	}

	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// checkCandidates verifies "all or nothing", and the gaps and the order of
// the interviews of each candidate.
func checkCandidates(p *Problem, o Options, s *Schedule, held []int, breaks []Interval) error {
	unit, n := p.units()
	needed := make([]int, len(p.Candidates)) // the units that are not optional
	got := make([]int, len(p.Candidates))    // every request held, guests included
	kept := make([]int, len(p.Candidates))   // the units held that are not optional
	first := make([]int, n)                  // the request held of each unit, or -1
	counted := make([]bool, n)

	for u := range first {
		first[u] = -1
	}

	spare := p.spares()

	for r := range p.Requests {
		req := &p.Requests[r]
		u := unit[r]
		if !counted[u] && !spare[r] { // a guest may be missing without the rest failing
			counted[u] = true
			needed[req.Candidate]++
		}

		if held[r] == 0 {
			continue
		}

		got[req.Candidate]++

		// One alternative is enough, and two are one too many; the
		// members of a team met by any one of them may all come.
		q := first[u]
		if q >= 0 && req.Team == 0 {
			return fmt.Errorf("%s meets %s and %s, one choice of which is enough",
				p.Candidates[req.Candidate].Name, recruiterOf(p, q), recruiterOf(p, r))
		}

		if q < 0 {
			first[u] = r

			if !spare[r] {
				kept[req.Candidate]++
			}
		}
	}

	for c := range p.Candidates {
		if got[c] > 0 && kept[c] < needed[c] {
			return fmt.Errorf("%s is only partly served", p.Candidates[c].Name)
		}

		if err := planProblem(p, o, interviewsOf(s, c), breaks); err != nil {
			return err
		}
	}

	return nil
}

// interviewsOf returns the interviews of candidate c, by start.
func interviewsOf(s *Schedule, c int) []Interview {
	var out []Interview

	for _, iv := range s.Interviews {
		if iv.Candidate == c {
			out = append(out, iv)
		}
	}

	slices.SortFunc(out, func(a, b Interview) int { return cmp.Compare(a.Start, b.Start) })

	return out
}

// planProblem checks the interviews of one candidate, sorted by start, that
// do not overlap: the gaps, the breaks on a same day, and the ranks.
func planProblem(p *Problem, o Options, ivs []Interview, breaks []Interval) error {
	return checkPlan(p, o, ivs, breaks, true)
}

// errPlan is what checkPlan returns of a plan that breaks a rule, when
// asked for no reason.
var errPlan = errors.New("planning: a plan that breaks a rule")

// checkPlan is planProblem, saying which rule the plan breaks when explain
// is set, and errPlan otherwise: the search asks it again and again, and a
// reason it does not read costs it as much as the check.
func checkPlan(p *Problem, o Options, ivs []Interview, breaks []Interval, explain bool) error {
	if len(ivs) == 0 {
		return nil
	}

	name := p.Candidates[ivs[0].Candidate].Name

	for i := 1; i < len(ivs); i++ {
		a, b := Interval{ivs[i-1].Start, ivs[i-1].End}, Interval{ivs[i].Start, ivs[i].End}
		gap, days := b.Start-a.End, b.Day()-a.Day()

		switch {
		case o.MinGap.Days > 0 && days < o.MinGap.Days:
			return explained(explain, func() error {
				return fmt.Errorf("%s has %d days between two interviews, fewer than %s", name, days, o.MinGap)
			})
		case o.MinGap.Days == 0 && gap < o.MinGap.Duration:
			return explained(explain, func() error {
				return fmt.Errorf("%s has %s between two interviews, less than %s", name, Length(gap), o.MinGap)
			})
		case o.MaxGap.Days > 0 && days > o.MaxGap.Days:
			return explained(explain, func() error {
				return fmt.Errorf("%s has %d days between two interviews, more than %s", name, days, o.MaxGap)
			})
		case o.MaxGap.IsZero() && gap > 0:
			return explained(explain, func() error {
				return fmt.Errorf("%s waits %s between two interviews, which must follow each other", name, Length(gap))
			})
		case o.MaxGap.Days == 0 && o.MaxGap.Duration != NoLimit && gap > o.MaxGap.Duration:
			return explained(explain, func() error {
				return fmt.Errorf("%s waits %s between two interviews, more than %s", name, Length(gap), o.MaxGap)
			})
		case days == 0 && overlaps(breaks, a.End, b.Start):
			return explained(explain, func() error {
				return fmt.Errorf("two interviews of %s lie on both sides of a break (%s, %s)", name, a, b)
			})
		}
	}

	last := 0 // the rank of the previous ranked interview
	var few [8][2]int
	chosen := few[:0] // [recruiter, choice]: the choice outside meetings that brings them, a few of them

	for _, iv := range ivs {
		for _, r := range iv.Requests {
			req := &p.Requests[r]
			if req.Meeting != 0 || req.Choice == 0 || len(req.With) > 0 {
				continue
			}

			h := p.company(req.Recruiter) // the desks of a recruiter are one (see desks)
			if ch := choiceOf(chosen, h); ch != 0 && ch != req.Choice {
				return explained(explain, func() error { return fmt.Errorf("%s meets %s for two choices", name, p.Recruiters[h].Name) })
			}

			chosen = append(chosen, [2]int{h, req.Choice})
		}
	}

	for _, iv := range ivs {
		rank := 0

		for _, r := range iv.Requests {
			switch k := p.Requests[r].Rank; {
			case k == 0:
			case rank > 0 && k != rank:
				return explained(explain, func() error { return fmt.Errorf("an interview of %s holds meetings of ranks %d and %d", name, rank, k) })
			default:
				rank = k
			}
		}

		if rank > 0 && rank < last {
			return explained(explain, func() error {
				return fmt.Errorf("%s meets %s, of rank %d, after a meeting of rank %d", name, recruiterNames(p, iv.Recruiters), rank, last)
			})
		}

		last = max(last, rank)
	}

	return nil
}

// choiceOf returns the choice of recruiter h among chosen, 0 for none.
func choiceOf(chosen [][2]int, h int) int {
	for _, hc := range chosen {
		if hc[0] == h {
			return hc[1]
		}
	}

	return 0
}

// explained returns the error reason makes, when explain is set, and
// errPlan otherwise (see checkPlan).
func explained(explain bool, reason func() error) error {
	if explain {
		return reason()
	}

	return errPlan
}

func recruiterNames(p *Problem, recruiters []int) string {
	names := make([]string, len(recruiters))
	for i, h := range recruiters {
		names[i] = p.Recruiters[h].Name
	}

	if len(names) < 3 {
		return strings.Join(names, " and ")
	}

	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// candidateWait returns the time candidate c waits between interviews of a
// same day.
func candidateWait(s *Schedule, c int) time.Duration {
	ivs := interviewsOf(s, c)
	wait := time.Duration(0)

	for i := 1; i < len(ivs); i++ {
		if dayOf(ivs[i].Start) == dayOf(ivs[i-1].Start) {
			wait += ivs[i].Start - ivs[i-1].End
		}
	}

	return wait
}

// recruiterIdle returns the free time inside recruiter h's days, day by
// day: the time from the start of their first interview to the end of their
// last, less the interviews themselves. Interviews held at the same time
// count once, since the recruiter cannot sit in two, and overlapping ones
// count the time they cover.
//
// byDay is the days of h with at least how many interviews the caller asks
// for: two, for the spread, which leaves out whoever comes once.
func recruiterIdle(s *Schedule, h, least int) time.Duration {
	idle := time.Duration(0)

	for _, ivs := range recruiterDays(s, h) {
		if len(ivs) >= least {
			idle += dayIdle(ivs)
		}
	}

	return idle
}

// dayIdle returns the free time inside one day of interviews: from the
// start of the first to the end of the last, less the time they cover.
// Interviews held at the same time count once, since nobody sits in two.
func dayIdle(ivs []Interview) time.Duration {
	slices.SortFunc(ivs, func(a, b Interview) int { return int(a.Start - b.Start) })

	held, end := time.Duration(0), ivs[0].Start

	for _, iv := range ivs {
		held += iv.End - max(iv.Start, end)
		end = max(end, iv.End)
	}

	return end - ivs[0].Start - held
}

// recruiterDays returns the interviews of recruiter h, day by day.
func recruiterDays(s *Schedule, h int) map[int][]Interview {
	byDay := map[int][]Interview{}

	for _, iv := range s.Interviews {
		if slices.Contains(iv.Recruiters, h) {
			d := dayOf(iv.Start)
			byDay[d] = append(byDay[d], iv)
		}
	}

	return byDay
}

// recruiterBreaks returns the number of breaks in recruiter h's days: a run
// of free time between two of their interviews of the same day, counting
// one however long it lasts.
func recruiterBreaks(s *Schedule, h int) int {
	byDay := map[int][]Interview{}

	for _, iv := range s.Interviews {
		if slices.Contains(iv.Recruiters, h) {
			d := dayOf(iv.Start)
			byDay[d] = append(byDay[d], iv)
		}
	}

	breaks := 0

	for _, ivs := range byDay {
		slices.SortFunc(ivs, func(a, b Interview) int { return int(a.Start - b.Start) })

		end := ivs[0].End

		for _, iv := range ivs[1:] {
			if iv.Start > end {
				breaks++
			}

			end = max(end, iv.End)
		}
	}

	return breaks
}

// candidateBreaks returns the number of breaks in candidate c's days: a run
// of free time between two interviews of the same day, counting one however
// long it lasts.
func candidateBreaks(s *Schedule, c int) int {
	ivs := interviewsOf(s, c)
	breaks := 0

	for i := 1; i < len(ivs); i++ {
		if dayOf(ivs[i].Start) == dayOf(ivs[i-1].Start) && ivs[i].Start > ivs[i-1].End {
			breaks++
		}
	}

	return breaks
}

// Evaluate computes the value of each objective of the options on the
// schedule, MaxPriorities, MaxUrgency, MaxFairShare and
// MaxRecruiterFairShare giving one score per level, and MinRecruiterLoad
// one per recruiter. Proven is left false.
//
// The problem must hold together (see [Problem.Validate]) and the schedule
// be well formed: every index it holds names a candidate, a request of
// that candidate or a recruiter. A schedule that breaks the rules of the
// problem is evaluated all the same, as one planned before the problem
// changed is: [Check] is what tells whether it keeps them.
func Evaluate(p *Problem, opts Options, s *Schedule) ([]Score, error) {
	if len(p.Links) > 0 { // the scores of a schedule are those of the problem without its links
		if err := p.given(opts); err != nil {
			return nil, err
		}

		return Evaluate(p.unlinked(), opts, s)
	}

	if q, d := p.withDesks(); d != nil {
		return evaluateWithDesks(p, q, d, opts, s)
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

	if slices.ContainsFunc(s.Interviews, func(iv Interview) bool { return iv.Desk < 0 || iv.Desk > 1 }) { // desk 1 is the only one of all (see desks)
		return nil, errDesks
	}

	return scoresOf(p, o, s), nil
}

// wellFormed tells whether every index of schedule s names somebody of p:
// the candidate of each interview, its requests, which are that
// candidate's, and its recruiters; and the requests left unscheduled. An
// interview without requests is read all the same: it holds nothing, and
// still takes its recruiters' time and counts in the changes.
func wellFormed(p *Problem, s *Schedule) error {
	if s == nil {
		return errors.New("no schedule")
	}

	for _, iv := range s.Interviews {
		if iv.Candidate < 0 || iv.Candidate >= len(p.Candidates) {
			return fmt.Errorf("interview with unknown candidate %d", iv.Candidate)
		}

		candidate := p.Candidates[iv.Candidate].Name

		for _, r := range iv.Requests {
			if r < 0 || r >= len(p.Requests) || p.Requests[r].Candidate != iv.Candidate {
				return fmt.Errorf("interview of %s holds a request of somebody else", candidate)
			}
		}

		for _, h := range iv.Recruiters {
			if h < 0 || h >= len(p.Recruiters) {
				return fmt.Errorf("interview of %s with unknown recruiter %d", candidate, h)
			}
		}
	}

	for _, r := range s.Unscheduled {
		if r < 0 || r >= len(p.Requests) {
			return fmt.Errorf("unknown unscheduled request %d", r)
		}
	}

	return nil
}

// scoresOf is Evaluate, for a problem and options checked and completed and
// a schedule well formed.
func scoresOf(p *Problem, o Options, s *Schedule) []Score {
	held := make([]bool, len(p.Requests))

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	crit := criteria(p, o.Objectives)
	scores := make([]Score, len(crit))

	var fair, rfair map[share]int // counted once for all the shares

	var loads []int // and once for all the ranks

	var prefs *preferences // and once for all the regrets

	for i, cr := range crit {
		switch {
		case cr.obj == MaxFairShare && fair == nil:
			fair = fairShares(p, held)
		case cr.obj == MaxRecruiterFairShare && rfair == nil:
			rfair = recruiterShares(p, held)
		case cr.obj == MinRecruiterLoad && loads == nil:
			loads = recruiterLoads(p, s.Interviews)
		case (cr.obj == MinPreferences || cr.obj == MinRegret) && prefs == nil:
			pr := p.preferences()
			prefs = &pr
		}

		switch cr.obj {
		case MaxFairShare:
			scores[i] = cr.score(fair[cr.share])

			continue
		case MaxRecruiterFairShare:
			scores[i] = cr.score(rfair[cr.share])

			continue
		case MinRecruiterLoad:
			scores[i] = cr.score(loads[cr.level-1])

			continue
		case MinPreferences, MinRegret:
			scores[i] = cr.score(choiceValueWith(p, cr, held, *prefs))

			continue
		default:
		}

		scores[i] = cr.score(evaluate(p, o, s, cr, held))
	}

	return scores
}

// minuteSum adds durations up as a number of whole minutes, the way their
// sum in nanoseconds would be: the ends of the interviews of a long period,
// added up, run past the largest time.Duration after some three hundred of
// them, and the minutes they make do not.
type minuteSum struct {
	whole int           // the whole minutes of the durations added
	rest  time.Duration // and what is left of them, less than a minute each
}

// add adds duration d to the sum.
func (m *minuteSum) add(d time.Duration) {
	m.whole += int(d / time.Minute)
	m.rest += d % time.Minute
}

// minutes returns the sum as a whole number of minutes, rounded toward
// zero as time.Duration(sum) / time.Minute is.
func (m *minuteSum) minutes() int {
	q, r := m.whole+int(m.rest/time.Minute), m.rest%time.Minute

	switch {
	case q > 0 && r < 0:
		q--
	case q < 0 && r > 0:
		q++
	}

	return q
}

// dayEndMinutes is the end of the last interview of each day, as a time of
// day, added over the days that hold interviews.
func dayEndMinutes(s *Schedule) int {
	last := map[int]time.Duration{} // by day, as a time of day
	for _, iv := range s.Interviews {
		d := dayOf(iv.Start)
		last[d] = max(last[d], iv.End-time.Duration(d)*DayLength)
	}

	var total minuteSum
	for _, end := range last {
		total.add(end)
	}

	return total.minutes()
}

// candidateDayEndMinutes is the end of the last interview of each candidate,
// day by day, as a time of day, added over the candidates and the days they
// come.
func candidateDayEndMinutes(s *Schedule) int {
	last := map[[2]int]time.Duration{} // by candidate and day, as a time of day

	for _, iv := range s.Interviews {
		d := dayOf(iv.Start)
		k := [2]int{iv.Candidate, d}
		last[k] = max(last[k], iv.End-time.Duration(d)*DayLength)
	}

	var total minuteSum
	for _, end := range last {
		total.add(end)
	}

	return total.minutes()
}

// candidateStayMinutes is the time each candidate stays, day by day, from
// their arrival to the end of their last interview (see MinCandidateStays),
// added over the candidates and the days they come.
func candidateStayMinutes(p *Problem, o Options, s *Schedule) int {
	type stay struct{ first, last time.Duration }

	days := map[[2]int]stay{} // by candidate and day

	for _, iv := range s.Interviews {
		k := [2]int{iv.Candidate, dayOf(iv.Start)}
		if d, ok := days[k]; ok {
			days[k] = stay{min(d.first, iv.Start), max(d.last, iv.End)}
		} else {
			days[k] = stay{iv.Start, iv.End}
		}
	}

	free := map[int][]Interval{}
	var total minuteSum

	for k, d := range days {
		parts, ok := free[k[0]]
		if !ok {
			parts = p.freeParts(k[0], o)
			free[k[0]] = parts
		}

		total.add(d.last - arrival(parts, d.first))
	}

	return total.minutes()
}

// freeParts returns the times candidate c is free as the search sees them,
// in the order of time: their availability on the open days from
// Options.NotBefore, without the breaks. The availability and the hours of
// the day come joined where they touch (see normalize), and so do the parts.
func (p *Problem) freeParts(c int, o Options) []Interval {
	from := time.Duration(o.NotBefore) * DayLength

	return slices.DeleteFunc(without(availability(p.Candidates[c].Availability, o), o.everyDay(o.Breaks)),
		func(iv Interval) bool { return iv.Start < from })
}

// without returns the parts of the intervals of a outside every interval of
// b.
func without(a, b []Interval) []Interval {
	out := slices.Clone(a)

	for _, cut := range b {
		var next []Interval

		for _, iv := range out {
			if cut.End <= iv.Start || cut.Start >= iv.End {
				next = append(next, iv)

				continue
			}

			if iv.Start < cut.Start {
				next = append(next, Interval{Start: iv.Start, End: cut.Start})
			}

			if cut.End < iv.End {
				next = append(next, Interval{Start: cut.End, End: iv.End})
			}
		}

		out = next
	}

	return out
}

// arrival returns when a candidate who is free in parts arrives for an
// interview at t: the start of the part that holds it, or t itself for an
// interview kept where they are not free (a fixed one).
func arrival(parts []Interval, t time.Duration) time.Duration {
	i, _ := slices.BinarySearchFunc(parts, t, func(iv Interval, t time.Duration) int {
		return cmp.Compare(iv.End, t+1)
	})
	if i < len(parts) && parts[i].Start <= t {
		return parts[i].Start
	}

	return t
}

// spanMinutes is the time from the start of the first interview to the end
// of the last one, over the whole period, nights included.
func spanMinutes(s *Schedule) int {
	if len(s.Interviews) == 0 {
		return 0
	}

	first, last := s.Interviews[0].Start, time.Duration(0)

	for _, iv := range s.Interviews {
		first = min(first, iv.Start)
		last = max(last, iv.End)
	}

	return int((last - first) / time.Minute)
}

func evaluate(p *Problem, o Options, s *Schedule, cr criterion, held []bool) int {
	switch obj := cr.obj; obj {
	case MinRecruiters, MinRecruiterHalfDays: // by recruiter and day
		return recruitersUsed(o, s, obj == MinRecruiterHalfDays)
	case MinRecruiterPlaces:
		return recruiterPlaces(p, s)
	case MinRecruiterVisits: // the days they come, and their breaks
		return recruitersUsed(o, s, false) + waitScore(p, o, s, MinRecruiterBreaks)
	case MinPanelSpread:
		return panelSpread(p, s)
	case MaxEncounters:
		return encounters(p, s)
	case MaxCompleteCandidates, MaxPriorities, MaxUrgency:
		return completeCount(p, cr, held)
	case MaxMeetings:
		return meetingsHeld(p, held)
	case MaxFairShare:
		return fairShares(p, held)[cr.share]
	case MaxRecruiterFairShare:
		return recruiterShares(p, held)[cr.share]
	case MinRecruiterLoad:
		return recruiterLoads(p, s.Interviews)[cr.level-1]
	case MinShortfall, MinPreferences, MinRegret:
		return choiceValue(p, cr, held)
	case MaxGuestTime:
		var total minuteSum

		for _, iv := range s.Interviews {
			for _, r := range iv.Requests {
				if p.guest(r) {
					total.add(iv.End - iv.Start)
				}
			}
		}

		return total.minutes()
	case MaxTeamMembers:
		n := 0

		for r, h := range held {
			if h && p.Requests[r].Team > 0 {
				n++
			}
		}

		return n
	case MinInterviews:
		return len(s.Interviews)
	case MinRecruiterSpan, MinCandidateWait, MinRecruiterBreaks, MinCandidateBreaks,
		MinRecruiterIdle, MinRecruiterIdleSpread, MinRecruiterIdleMax, MinRecruiterCrumbs:
		return waitScore(p, o, s, obj)
	case MinEndTimes:
		var total minuteSum
		for _, iv := range s.Interviews {
			total.add(iv.End)
		}

		return total.minutes()
	case MinSpan:
		return spanMinutes(s)
	case MinDayEnds:
		return dayEndMinutes(s)
	case MinCandidateDayEnds:
		return candidateDayEndMinutes(s)
	case MinCandidateStays:
		return candidateStayMinutes(p, o, s)
	case MinUnpreferredHours, MinUncovered, MinBusiestDays:
		return ungranted(p, o, s, obj)
	case MinChanges, MinChangedAgendas:
		return changedSince(p, o.Previous, s, obj)
	}

	return 0
}

// panelSpread is the difference between the jury that holds the most
// interviews and the one that holds the least (see MinPanelSpread).
func panelSpread(p *Problem, s *Schedule) int {
	jury, n := p.juries()
	held := make([]int, n)

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			if jury[r] >= 0 {
				held[jury[r]]++
			}
		}
	}

	return spreadOf(held)
}

// recruitersUsed counts the recruiters at work, day by day, or the half
// days they are at work when halfDays is set.
func recruitersUsed(o Options, s *Schedule, halfDays bool) int {
	used := map[[2]int][2]bool{}

	for _, iv := range s.Interviews {
		halves := halfDaysOf(o, iv.Start, iv.End)
		for _, h := range iv.Recruiters {
			key := [2]int{h, dayOf(iv.Start)}
			used[key] = [2]bool{used[key][0] || halves[0], used[key][1] || halves[1]}
		}
	}

	n := 0

	for _, u := range used {
		switch {
		case halfDays:
			n += count(u[:])
		case u[0] || u[1]:
			n++
		}
	}

	return n
}

// waitScore is the value of an objective about how long or how often
// people wait, and how evenly.
func waitScore(p *Problem, o Options, s *Schedule, obj Objective) int {
	switch obj {
	case MinRecruiterSpan: // by recruiter and day
		first, last := map[[2]int]time.Duration{}, map[[2]int]time.Duration{}

		for _, iv := range s.Interviews {
			for _, h := range iv.Recruiters {
				key := [2]int{h, dayOf(iv.Start)}
				if f, seen := first[key]; !seen || iv.Start < f {
					first[key] = iv.Start
				}

				last[key] = max(last[key], iv.End)
			}
		}

		var total minuteSum
		for key, f := range first {
			total.add(last[key] - f)
		}

		return total.minutes()
	case MinCandidateWait:
		var total minuteSum
		for c := range p.Candidates {
			total.add(candidateWait(s, c))
		}

		return total.minutes()
	case MinRecruiterBreaks:
		total := 0
		for h := range p.Recruiters {
			total += recruiterBreaks(s, h)
		}

		return total
	case MinCandidateBreaks:
		total := 0
		for c := range p.Candidates {
			total += candidateBreaks(s, c)
		}

		return total
	case MinRecruiterCrumbs:
		var total minuteSum
		for h := range p.Recruiters {
			total.add(recruiterCrumbs(o, s, h))
		}

		return total.minutes()
	case MinRecruiterIdle:
		var total minuteSum
		for h := range p.Recruiters {
			total.add(recruiterIdle(s, h, 1))
		}

		return total.minutes()
	case MinRecruiterIdleSpread:
		// Only the recruiters with two interviews in a day are compared,
		// and a recruiter is compared day by day like the span: whoever
		// has no such day is not in it at all. A sitting is one interview,
		// however many candidates it holds.
		var idle []time.Duration

		for h := range p.Recruiters {
			for _, ivs := range recruiterDays(s, h) {
				if p.sittings(h, ivs) >= 2 {
					idle = append(idle, dayIdle(ivs))
				}
			}
		}

		if len(idle) == 0 {
			return 0
		}

		return int((slices.Max(idle) - slices.Min(idle)) / time.Minute)
	case MinRecruiterIdleMax:
		// The day where somebody waits the most. A day with one
		// interview has no waiting, so it needs no leaving out.
		longest := time.Duration(0)

		for h := range p.Recruiters {
			for _, ivs := range recruiterDays(s, h) {
				longest = max(longest, dayIdle(ivs))
			}
		}

		return int(longest / time.Minute)
	default: // not about waiting: evaluate never asks
		return 0
	}
}

// completeCount counts the candidates criterion cr counts complete with
// held, the organisations included (see Problem.Organisations).
func completeCount(p *Problem, cr criterion, held []bool) int {
	n := 0

	for c, complete := range completeCandidates(p, held) {
		if complete && cr.counts(p, c) {
			n++
		}
	}

	for k, complete := range organisationsComplete(p, held) {
		if complete && cr.countsOrganisation(p, k) {
			n++
		}
	}

	return n
}

// meetingsHeld counts the requests held, as MaxMeetings does: a team counts
// one, whichever of its members came (see Request.Team).
func meetingsHeld(p *Problem, held []bool) int {
	n := 0

	for _, k := range meetingsHeldBy(p, held) {
		n += k
	}

	return n
}

// meetingsHeldBy counts the requests held of each candidate, as
// meetingsHeld does.
func meetingsHeldBy(p *Problem, held []bool) []int {
	type key struct{ candidate, meeting int }

	teams := map[key]bool{}
	out := make([]int, len(p.Candidates))

	// A meeting of an organisation counts once, for the first delegate who
	// holds it, however many do.
	var holders map[int][]int
	if len(p.Organisations) > 0 {
		holders = p.sharedHolders(held)
	}

	for r, h := range held {
		if !h {
			continue
		}

		if k := p.Requests[r].Shared; k > 0 && len(holders[k]) > 0 && holders[k][0] != p.Requests[r].Candidate {
			continue
		}

		if req := p.Requests[r]; req.Team > 0 {
			k := key{req.Candidate, req.Meeting}
			if teams[k] {
				continue
			}

			teams[k] = true
		}

		out[p.Requests[r].Candidate]++
	}

	return out
}

// fairShares counts the candidates who ask for meetings by the share of
// them they get, as MaxFairShare does.
func fairShares(p *Problem, held []bool) map[share]int {
	got, asked := meetingsHeldBy(p, held), p.meetingsAsked()
	out := map[share]int{}

	for c, n := range asked {
		if n > 0 {
			out[shareOf(got[c], n)]++
		}
	}

	return out
}

// completeCandidates tells which candidates have all their mandatory
// requests held. A guest invited with Request.Optional and unable to come
// does not make the candidate incomplete — that is the whole point of the
// guest — so only the requests that are not optional are counted, exactly
// as checkCandidates counts them for "all or nothing", and one alternative
// of a choice holds the whole choice (see Request.Choice). A candidate
// whose every request is optional needs nothing and is never complete,
// whatever they hold: their interviews are a bonus, counted as meetings and
// not as a candidate served.
func completeCandidates(p *Problem, held []bool) []bool {
	unit, n := p.units()
	got := make([]bool, n)

	for r, h := range held {
		got[unit[r]] = got[unit[r]] || h
	}

	missing := make([]int, len(p.Candidates))
	needs := make([]bool, len(p.Candidates))
	spare := p.spares()

	for r := range p.Requests {
		req := &p.Requests[r]
		if spare[r] {
			continue
		}

		needs[req.Candidate] = true

		if !got[unit[r]] {
			missing[req.Candidate]++
		}
	}

	complete := make([]bool, len(p.Candidates))
	for c := range complete {
		complete[c] = needs[c] && missing[c] == 0
	}

	return complete
}

func candidateOf(p *Problem, r int) string {
	return p.Candidates[p.Requests[r].Candidate].Name
}

func recruiterOf(p *Problem, r int) string {
	return p.Recruiters[p.Requests[r].Recruiter].Name
}

// recruiterPlaces counts the places where each recruiter has an interview,
// day by day (see MinRecruiterPlaces).
func recruiterPlaces(p *Problem, s *Schedule) int {
	type key struct{ recruiter, day, place int }

	trips := p.journeys()
	seen := map[key]bool{}

	for _, iv := range s.Interviews {
		place := trips.placeOfRequests(p, iv.Candidate, iv.Requests)
		for _, h := range iv.Recruiters {
			seen[key{h, Interval{iv.Start, iv.End}.Day(), place}] = true
		}
	}

	return len(seen)
}

// PlaceOf returns where interview iv is held: the place of the alternative
// held, a restaurant or the room of a jury (see Request.Place), or else the
// candidate's (Candidate.Place); "" for nowhere in particular.
func (p *Problem) PlaceOf(iv Interview) string {
	for _, r := range iv.Requests {
		if r >= 0 && r < len(p.Requests) && p.Requests[r].Place != "" {
			return p.Requests[r].Place
		}
	}

	return p.Candidates[iv.Candidate].Place
}

// heldOnce returns which requests the counts of Check hold, at least once.
func heldOnce(held []int) []bool {
	out := make([]bool, len(held))
	for r, n := range held {
		out[r] = n > 0
	}

	return out
}

// meetingsWith returns the meetings held with each recruiter, as
// Recruiter.MaxMeetings counts them: the requests naming them that are
// held.
func meetingsWith(p *Problem, held []bool) []int {
	out := make([]int, len(p.Recruiters))

	for r, h := range held {
		if h {
			out[p.company(p.Requests[r].Recruiter)]++ // the desks of a recruiter share their meetings (see desks)
		}
	}

	return out
}

// choiceValue is evaluate for the objectives of the choices with scores and
// of the counts of meetings: MinShortfall, MinPreferences and MinRegret.
func choiceValue(p *Problem, cr criterion, held []bool) int {
	if cr.obj == MinShortfall {
		value := 0
		for h, n := range meetingsWith(p, held) {
			value += max(0, p.Recruiters[h].MinMeetings-n)
		}

		return value
	}

	return choiceValueWith(p, cr, held, p.preferences())
}

// choiceValueWith is choiceValue for MinPreferences and MinRegret, the
// scores of the problem summed up once (see Problem.preferences): the
// Hungarian method for every candidate, at every level of the regret,
// slowed every report of the progress down.
func choiceValueWith(p *Problem, cr criterion, held []bool, pr preferences) int {
	value := 0

	switch cr.obj {
	case MinPreferences:
		for _, v := range p.preferencesHeld(held, pr) {
			value += v
		}
	default: // MinRegret: the candidates with the regret of the level
		for c, v := range p.preferencesHeld(held, pr) {
			if v-pr.best[c] == cr.level {
				value++
			}
		}
	}

	return value
}
