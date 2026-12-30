package planning

import (
	"fmt"
	"math/bits"
	"slices"
)

// checkOrganisations validates the organisations and the meetings they
// share: a name of their own, a priority and days left as a candidate's;
// known delegates, each of one organisation at most; the copies of a shared
// meeting among the delegates of one organisation, a part of each
// delegate's own of them alone, a meeting or a choice.
func (p *Problem) checkOrganisations() error {
	if err := uniqueNames("organisation", len(p.Organisations), func(i int) string { return p.Organisations[i].Name }); err != nil {
		return err
	}

	of := make([]int, len(p.Candidates)) // the organisation of each candidate, from 1

	for k, org := range p.Organisations {
		switch {
		case len(org.Members) == 0:
			return fmt.Errorf("planning: organisation %s has no delegates", org.Name)
		case org.Priority < 0:
			return fmt.Errorf("planning: organisation %s: negative priority", org.Name)
		case org.DaysLeft < 0:
			return fmt.Errorf("planning: organisation %s: negative days left", org.Name)
		}

		for _, c := range org.Members {
			switch {
			case c < 0 || c >= len(p.Candidates):
				return fmt.Errorf("planning: organisation %s: unknown candidate %d", org.Name, c)
			case of[c] == k+1:
				return fmt.Errorf("planning: organisation %s: %s is given twice", org.Name, p.Candidates[c].Name)
			case of[c] != 0:
				return fmt.Errorf("planning: %s is a delegate of %s and of %s: of one organisation at most",
					p.Candidates[c].Name, p.Organisations[of[c]-1].Name, org.Name)
			}

			of[c] = k + 1
		}
	}

	type part struct{ candidate, meeting, choice int }

	owner := map[int]int{}      // the organisation of each shared meeting, from 1
	sharedOf := map[part]int{}  // the shared meeting of each part of a delegate's, 0 for their own
	partOf := map[[2]int]part{} // the part of each delegate's copies of a shared meeting

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Candidate < 0 || r.Candidate >= len(p.Candidates) {
			continue // checkRequests names it
		}

		name := p.Candidates[r.Candidate].Name

		switch {
		case r.Shared < 0:
			return fmt.Errorf("planning: request %d: shared meeting %d", i, r.Shared)
		case r.Shared > 0 && of[r.Candidate] == 0:
			return fmt.Errorf("planning: %s holds a meeting of an organisation and is the delegate of none", name)
		case r.Shared > 0 && p.Candidates[r.Candidate].Together:
			return fmt.Errorf("planning: %s meets everybody together, and cannot hold a meeting of their organisation", name)
		}

		if r.Shared > 0 {
			if k, ok := owner[r.Shared]; ok && k != of[r.Candidate] {
				return fmt.Errorf("planning: shared meeting %d is of %s and of %s: of one organisation only",
					r.Shared, p.Organisations[k-1].Name, p.Organisations[of[r.Candidate]-1].Name)
			}

			owner[r.Shared] = of[r.Candidate]
		}

		// The part of the request: its meeting, else its choice, else the
		// request alone, which no other request shares.
		pt := part{r.Candidate, r.Meeting, r.Choice}
		if r.Meeting > 0 {
			pt.choice = 0
		} else if r.Choice == 0 {
			pt = part{r.Candidate, -1, -1 - i}
		}

		if k, ok := sharedOf[pt]; ok && k != r.Shared {
			return fmt.Errorf("planning: %s: a meeting or a choice is of their organisation or their own, not both", name)
		}

		sharedOf[pt] = r.Shared

		if r.Shared == 0 {
			continue
		}

		key := [2]int{r.Candidate, r.Shared}
		if was, ok := partOf[key]; ok && was != pt {
			return fmt.Errorf("planning: %s holds shared meeting %d in two meetings of theirs: it is one", name, r.Shared)
		}

		partOf[key] = pt
	}

	return nil
}

// organisationOf returns the organisation of each candidate, -1 for none.
func (p *Problem) organisationOf() []int {
	out := make([]int, len(p.Candidates))
	for c := range out {
		out[c] = -1
	}

	for k, org := range p.Organisations {
		for _, c := range org.Members {
			if c >= 0 && c < len(out) {
				out[c] = k
			}
		}
	}

	return out
}

// sharedHolders returns, for each shared meeting, the delegates who hold it
// in held: those who hold their copy whole, every request of it that is
// not a guest (see Request.Optional), or one alternative of a choice. It is
// a list, which the rules make one delegate at most (see Check), and the
// counts read as one meeting however many hold it.
func (p *Problem) sharedHolders(held []bool) map[int][]int {
	unit, n := p.units()
	got := make([]bool, n)

	for r, h := range held {
		got[unit[r]] = got[unit[r]] || h
	}

	one := p.anyOne()
	missing := map[[2]int]bool{} // a delegate's copy of a shared meeting, short of a request
	some := map[[2]int]bool{}    // a copy of which something is held

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Shared == 0 {
			continue
		}

		key := [2]int{r.Shared, r.Candidate}
		some[key] = some[key] || got[unit[i]]

		if guest := r.Optional && !one[i]; !guest && !got[unit[i]] {
			missing[key] = true
		}
	}

	out := map[int][]int{}

	// A copy short of nothing is held only if something of it is: a copy
	// made of guests alone is short of nothing, and held by nobody when
	// none of them came.
	for key, something := range some {
		if something && !missing[key] {
			out[key[0]] = append(out[key[0]], key[1])
		}
	}

	for k := range out {
		slices.Sort(out[k])
	}

	return out
}

// guestShared tells which shared meetings are made of guests alone (see
// Request.Optional), or are an optional meeting with a team
// (Request.OptionalMeeting): one of them is no meeting the organisation needs, as a
// guest is none a candidate needs, and an organisation is complete without
// it. An organisation that needs none of its meetings is never complete, as
// a candidate who needs nothing is not.
func (p *Problem) guestShared() map[int]bool {
	one := p.anyOne()
	out := map[int]bool{}

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Shared == 0 {
			continue
		}

		guest := r.Optional && !one[i] || r.OptionalMeeting // a meeting with a team the organisation may do without, too
		if all, seen := out[r.Shared]; seen {
			out[r.Shared] = all && guest
		} else {
			out[r.Shared] = guest
		}
	}

	return out
}

// organisationsComplete tells which organisations hold each of the
// meetings they need, by any of their delegates (see guestShared).
func organisationsComplete(p *Problem, held []bool) []bool {
	holders := p.sharedHolders(held)
	out := make([]bool, len(p.Organisations))
	has := make([]bool, len(p.Organisations))
	of := p.organisationOf()
	guests := p.guestShared()

	for k := range out {
		out[k] = true
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Shared == 0 || guests[r.Shared] || r.Candidate < 0 || r.Candidate >= len(of) || of[r.Candidate] < 0 {
			continue
		}

		k := of[r.Candidate]
		has[k] = true
		out[k] = out[k] && len(holders[r.Shared]) > 0
	}

	for k := range out {
		out[k] = out[k] && has[k]
	}

	return out
}

// countsOrganisation tells whether criterion cr counts the complete
// organisation k, as counts does a candidate.
func (cr criterion) countsOrganisation(p *Problem, k int) bool {
	switch cr.obj {
	case MaxCompleteCandidates:
		return true
	case MaxPriorities:
		return max(1, p.Organisations[k].Priority) == cr.level
	case MaxUrgency:
		return p.Organisations[k].DaysLeft == cr.level
	default:
		return false
	}
}

// checkShared verifies that each shared meeting is held by one delegate at
// most: the rule of a meeting of an organisation, which any one of its
// delegates holds (see Request.Shared). It is the one place that says one:
// that a meeting is held when a delegate holds it is counted elsewhere,
// whoever holds it.
func checkShared(p *Problem, held []bool) error {
	for k, who := range p.sharedHolders(held) {
		if len(who) > 1 {
			names := make([]string, len(who))
			for i, c := range who {
				names[i] = p.Candidates[c].Name
			}

			return fmt.Errorf("shared meeting %d is held by %v: one delegate holds a meeting of the organisation", k, names)
		}
	}

	return nil
}

// orgTables are the searcher's tables of the organisations, nil without
// any (see Problem.Organisations).
type orgTables struct {
	of       []int     // [candidate]: their organisation, -1 for none
	meetings [][]int   // [organisation]: the shared meetings it needs, those of guests alone left out
	partOf   [][]int   // [candidate][part]: the shared meeting the part holds, 0 for their own
	byOption [][]int   // [option]: the shared meetings it holds
	holder   []int     // [shared meeting]: the delegate who holds it, -1 for nobody
	held     []int     // [shared meeting]: how many delegates hold it
	parts    [][]sPart // [shared meeting]: each delegate's part of it
}

// sPart is a delegate's part of a shared meeting: the candidate, and the
// bit of the part among theirs.
type sPart struct {
	candidate int
	bit       uint64
}

// indexOrganisations sets the tables of the organisations from part, the
// part of each request in its candidate's plan.
func (s *searcher) indexOrganisations(part []int) {
	p := s.in.p
	if len(p.Organisations) == 0 {
		return
	}

	most := 0
	for i := range p.Requests {
		most = max(most, p.Requests[i].Shared)
	}

	t := &orgTables{
		of:       p.organisationOf(),
		meetings: make([][]int, len(p.Organisations)),
		partOf:   make([][]int, len(p.Candidates)),
		byOption: make([][]int, len(s.in.options)),
		holder:   make([]int, most+1),
		held:     make([]int, most+1),
		parts:    make([][]sPart, most+1),
	}

	for k := range t.holder {
		t.holder[k] = -1
	}

	guests := p.guestShared()

	for c := range p.Candidates {
		t.partOf[c] = make([]int, bits.Len64(s.fullMask[c]))
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Shared == 0 {
			continue
		}

		if org := t.of[r.Candidate]; !guests[r.Shared] && !slices.Contains(t.meetings[org], r.Shared) {
			t.meetings[org] = append(t.meetings[org], r.Shared) // those the organisation needs
		}

		if t.partOf[r.Candidate][part[i]] == 0 {
			t.parts[r.Shared] = append(t.parts[r.Shared], sPart{r.Candidate, 1 << part[i]})
		}

		t.partOf[r.Candidate][part[i]] = r.Shared
	}

	for o := range s.in.options {
		opt := &s.in.options[o]

		for _, r := range opt.requests {
			if k := p.Requests[r].Shared; k > 0 && !slices.Contains(t.byOption[o], k) {
				t.byOption[o] = append(t.byOption[o], k)
			}
		}
	}

	s.org = t
}

// holdShared marks the shared meetings of option o as held by its
// candidate, or no longer when busy is false.
func (s *searcher) holdShared(o int, busy bool) {
	t := s.org
	for _, k := range t.byOption[o] {
		if busy {
			t.held[k]++
			t.holder[k] = s.in.options[o].candidate

			continue
		}

		t.held[k]--
		if t.held[k] == 0 {
			t.holder[k] = -1
		}
	}
}

// holdFixedShared marks the shared meetings the fixed interview iv holds.
func (s *searcher) holdFixedShared(iv Interview) {
	t := s.org
	for _, r := range iv.Requests {
		if r < 0 || r >= len(s.in.p.Requests) {
			continue
		}

		if k := s.in.p.Requests[r].Shared; k > 0 {
			t.held[k]++
			t.holder[k] = iv.Candidate
		}
	}
}

// sharedFree tells whether option o may be placed as far as the shared
// meetings go: none of them held by another delegate. It is the one place
// of the search that keeps a meeting of an organisation to one delegate
// (see checkShared).
func (s *searcher) sharedFree(o int) bool {
	t := s.org
	for _, k := range t.byOption[o] {
		if t.held[k] > 0 && t.holder[k] != s.in.options[o].candidate {
			return false
		}
	}

	return true
}

// heldByOthers tells whether shared meeting k is held by a delegate other
// than c.
func (t *orgTables) heldByOthers(k, c int) bool {
	return t.held[k] > 0 && t.holder[k] != c
}

// orgValue is what the plan of candidate c, holding the parts of mask,
// adds on criterion cr to the organisations complete: -1 when it makes
// theirs complete, the other delegates holding the rest, and the criterion
// counts it; nought otherwise. The score counts the organisations (see
// completeOrganisations): placements are guided by it, contributions
// leave it out.
func (s *searcher) orgValue(cr criterion, c int, mask uint64) int {
	t := s.org
	if t == nil || t.of[c] < 0 || !cr.countsOrganisation(s.in.p, t.of[c]) {
		return 0
	}

	ours := func(k int) bool {
		for bit, shared := range t.partOf[c] {
			if shared == k && mask&(1<<bit) != 0 {
				return true
			}
		}

		return false
	}

	before, after := true, true

	for _, k := range t.meetings[t.of[c]] {
		others := t.heldByOthers(k, c)
		before = before && others
		after = after && (others || ours(k))
	}

	if after && !before {
		return -1
	}

	return 0
}

// completeOrganisations counts, on each criterion that counts complete
// candidates, the organisations that hold each of their meetings, into
// score, downwards like every maximum.
func (s *searcher) completeOrganisations(score []int) {
	t := s.org

	for org, meetings := range t.meetings {
		complete := len(meetings) > 0

		for _, k := range meetings {
			complete = complete && t.held[k] > 0
		}

		if !complete {
			continue
		}

		for i, cr := range s.crit {
			if countsCandidates(cr.obj) && !cr.required && cr.countsOrganisation(s.in.p, org) {
				score[i]--
			}
		}
	}
}

// possibleOrganisations counts the organisations criterion cr could count
// complete: each meeting of theirs held already, by an interview kept from
// the schedule to start from, or possible for one of their delegates. A
// delegate whose interviews are all kept has nothing left possible, and yet
// holds what they hold (see holdFixedShared).
func (s *searcher) possibleOrganisations(cr criterion) int {
	t := s.org
	if t == nil {
		return 0
	}

	n := 0

	for org, meetings := range t.meetings {
		ok := len(meetings) > 0 && cr.countsOrganisation(s.in.p, org)

		for _, k := range meetings {
			ok = ok && (t.held[k] > 0 ||
				slices.ContainsFunc(t.parts[k], func(sp sPart) bool { return s.possible[sp.candidate]&sp.bit != 0 }))
		}

		if ok {
			n++
		}
	}

	return n
}

// ownMeetings is what MaxMeetings counts of option o for its candidate:
// its meetings, but those of their organisation, which sharedMeetings
// counts once for all the delegates.
func (s *searcher) ownMeetings(o int) int {
	opt := &s.in.options[o]
	if s.org == nil || len(s.org.byOption[o]) == 0 {
		return opt.meetings()
	}

	n, team := 0, false

	for _, r := range opt.requests {
		switch req := &s.in.p.Requests[r]; {
		case req.Shared > 0:
		case req.Team > 0:
			team = true
		default:
			n++
		}
	}

	if team {
		n++
	}

	return n
}

// sharedMeetings returns as many meetings as the organisations can hold, or
// more: each of their meetings whole, a choice and a team counting one, as
// in MaxMeetings, once whichever delegate holds it — the delegate whose copy
// counts the most, the copies being free to differ (a guest in one of them,
// say).
func (s *searcher) sharedMeetings() int {
	if s.org == nil {
		return 0
	}

	type unit struct{ shared, delegate, choice, team int }

	seen := map[unit]bool{}
	copies := map[[2]int]int{} // [shared meeting, delegate]: the meetings of that copy

	for i := range s.in.p.Requests {
		req := &s.in.p.Requests[i]
		if req.Shared == 0 {
			continue
		}

		u := unit{req.Shared, req.Candidate, req.Choice, -1 - i}

		switch {
		case req.Team > 0:
			u = unit{req.Shared, req.Candidate, 0, 0}
		case req.Choice > 0:
			u.team = 0
		}

		if !seen[u] {
			seen[u] = true
			copies[[2]int{req.Shared, req.Candidate}]++
		}
	}

	most := map[int]int{} // [shared meeting]: the most of its copies

	for k, n := range copies {
		most[k[0]] = max(most[k[0]], n)
	}

	total := 0
	for _, n := range most {
		total += n
	}

	return total
}
