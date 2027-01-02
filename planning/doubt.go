package planning

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// outOfScale is how many times the median journey a journey has to exceed
// to look like a mistake rather than a long trip. A file of ten-minute
// journeys with one of two hours and a half is a city with one trip out of
// town, and says nothing; a file of twenty-minute journeys with one of
// seventy-two hours is a model that wrote three days where it meant three
// hours.
const outOfScale = 20

// shortNames are the names too short for a single letter apart to mean a
// misspelling: Ann and Anna are two people, Hauteville and Hautevile are
// one place written twice.
const shortNames = 5

// A Doubt is something in a problem that looks like a mistake without being
// one: the problem holds together, the program runs, and the answer may
// still not be the one the file meant to ask for. A journey of three days
// between two streets of the same town, a candidate free for exactly as
// long as their one visit, a recruiter nobody meets — each is allowed, each
// is usually a slip of the pen.
//
// A Doubt is written to be acted upon by whoever or whatever wrote the
// file, a person or a model: it names the key it bears on, the value found,
// and what makes that value look wrong, so that the file can be corrected
// from the text alone.
type Doubt struct {
	// About is what the doubt bears on: a place, a person, or the key of a
	// setting such as "travel".
	About string
	// Text is one sentence: what looks wrong, and against what it is being
	// compared.
	Text string
}

// String formats the doubt as "about: text".
func (d Doubt) String() string {
	return d.About + ": " + d.Text
}

// Doubts returns what looks like a mistake in the problem without being
// one, in a stable order: the journeys first, then the availabilities, then
// the people, then the sittings, the rooms, the guests and the teams, then
// the objectives listed where they hold the meetings back, then the gaps
// the grid does not hold.
// It returns nothing for a problem that does not hold together — that is
// what [Problem.Validate] is for, and it comes first.
//
// The list is deliberately short of cases that merely cost time: a break
// that shortens a window, two interviews that could be held jointly. A
// checker that cries wolf is a checker nobody reads.
func (p *Problem) Doubts(opts Options) []Doubt {
	// The doubts read the requests as they are, and a request naming
	// somebody who is not there is for Validate to report, not for them to
	// stumble on.
	if p.Validate(opts) != nil {
		return nil
	}

	o, err := p.withDefaults(opts)
	if err != nil {
		return nil
	}

	var out []Doubt
	out = append(out, p.travelDoubts()...)
	out = append(out, p.availabilityDoubts(o)...)
	out = append(out, p.precedenceDoubts(o)...)
	out = append(out, p.peopleDoubts()...)
	out = append(out, p.tableDoubts()...)
	out = append(out, p.roomDoubts(o)...)
	out = append(out, p.guestDoubts(o)...)
	out = append(out, p.teamDoubts(o)...)
	out = append(out, p.optionalTeamDoubts(o)...)
	out = append(out, p.fairShareDoubts(o)...)
	out = append(out, p.recruiterFairShareDoubts(o)...)
	out = append(out, p.emptyingDoubts(o)...)
	out = append(out, p.gridDoubts(o)...)
	out = append(out, p.wishDoubts(o)...)
	out = append(out, p.coverDoubts(o)...)
	out = append(out, p.perDayDoubts(o)...)
	out = append(out, p.linkDoubts()...)

	return out
}

// tableDoubts reports the sittings that can never be held: those of a
// recruiter whom too few candidates ask for to take the fewest seats (see
// Recruiter.MinCapacity), all of one track, and those of a candidate who
// takes more seats than the recruiter has.
func (p *Problem) tableDoubts() []Doubt {
	var out []Doubt

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if !p.sits(h) {
			continue
		}

		asking := map[int]bool{}
		who := map[string][]int{} // by track, whose candidates sit together

		var tracks []string

		for i := range p.Requests {
			c := p.Requests[i].Candidate
			if p.Requests[i].Recruiter != h || asking[c] {
				continue
			}

			asking[c] = true

			cand := &p.Candidates[c]
			if n := p.seatsTaken(c); n > r.Capacity {
				out = append(out, Doubt{
					About: cand.Name,
					Text:  fmt.Sprintf("takes %d seats, and %s has %d: the two never meet", n, r.Name, r.Capacity),
				})

				continue
			}

			if who[cand.Track] == nil {
				tracks = append(tracks, cand.Track)
			}

			who[cand.Track] = append(who[cand.Track], c)
		}

		most := 0
		for _, track := range tracks {
			most = max(most, p.seatsTogether(who[track]))
		}

		if most > 0 && most < r.MinCapacity {
			out = append(out, Doubt{
				About: r.Name,
				Text: fmt.Sprintf("holds a sitting with %d seats taken at least, and those who ask for it take %d together: none is ever held",
					r.MinCapacity, most),
			})
		}
	}

	return out
}

// seatsTogether returns the seats the candidates of who take in one sitting,
// or more: of those of a group kept apart (see Problem.Apart) one comes at
// most, the one who takes the most. A candidate counts in the first of
// their groups only.
func (p *Problem) seatsTogether(who []int) int {
	seats, counted := 0, map[int]bool{}

	for _, group := range p.Apart {
		one := 0

		for _, c := range group {
			if slices.Contains(who, c) && !counted[c] {
				counted[c] = true
				one = max(one, p.seatsTaken(c))
			}
		}

		seats += one
	}

	for _, c := range who {
		if !counted[c] {
			seats += p.seatsTaken(c)
		}
	}

	return seats
}

// linkDoubts reports the groups of the links (see Problem.Links) that no
// candidate meets. Taking such a group is taking nothing: the link then
// only says that the other groups may be left out, which they may anyway,
// and the group is more likely one whose meetings were forgotten.
// groupNeeded returns a recruiter of the group that candidate c cannot be
// held without, and whether there is one: a recruiter of a request of
// their own, or one who comes along with it, or the first alternative of a
// choice of theirs whose every alternative brings somebody of the group.
// What a candidate may do without is no need: a guest, an optional
// meeting, a meeting of their organisation that another delegate may
// hold, a team met by whichever member comes, nor a choice with one of
// these among its alternatives.
func (p *Problem) groupNeeded(c int, group []int) (int, bool) {
	inGroup := func(i int) (int, bool) {
		for _, h := range p.people(i) {
			if slices.Contains(group, h) {
				return h, true
			}
		}

		return 0, false
	}

	type choice struct {
		first  int  // somebody of the group its first alternative brings
		all    bool // every alternative brings somebody of the group
		spared bool // an alternative the candidate may do without
	}

	var (
		ids     []int
		choices = map[int]*choice{}
	)

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Candidate != c {
			continue
		}

		spared := r.Optional || r.OptionalMeeting || r.Shared > 0 || r.Team > 0
		h, in := inGroup(i)

		if r.Choice == 0 {
			if in && !spared {
				return h, true
			}

			continue
		}

		ch := choices[r.Choice]
		if ch == nil {
			ch = &choice{first: h, all: true}
			choices[r.Choice] = ch
			ids = append(ids, r.Choice)
		}

		ch.all = ch.all && in
		ch.spared = ch.spared || spared
	}

	for _, id := range ids {
		if ch := choices[id]; ch.all && !ch.spared {
			return ch.first, true
		}
	}

	return 0, false
}

func (p *Problem) linkDoubts() []Doubt {
	if len(p.Links) == 0 {
		return nil
	}

	met := make([]bool, len(p.Recruiters))

	for i := range p.Requests {
		r := &p.Requests[i]
		met[r.Recruiter] = true

		for _, h := range r.With {
			met[h] = true
		}

		if r.Team > 0 && r.Team <= len(p.Teams) {
			for _, h := range p.Teams[r.Team-1] {
				met[h] = true
			}
		}
	}

	var out []Doubt

	// A candidate who needs recruiters of two groups of a link is never
	// held: the schedule meets one group.
	for c := range p.Candidates {
		for _, l := range p.Links {
			var needed []int // a recruiter the candidate needs in each group they need one of

			for _, group := range l.Groups {
				if h, ok := p.groupNeeded(c, group); ok {
					needed = append(needed, h)
				}
			}

			if len(needed) > 1 {
				out = append(out, Doubt{
					About: p.Candidates[c].Name,
					Text: fmt.Sprintf("meets %s and %s, of two groups of a choice made once for the whole schedule (one-of): "+
						"the schedule meets one group at most, and they can never be held — give them a choice between the two, "+
						"or take one of the two out of its group", p.Recruiters[needed[0]].Name, p.Recruiters[needed[1]].Name),
				})
			}
		}
	}

	for _, l := range p.Links {
		for _, group := range l.Groups {
			if !slices.ContainsFunc(group, func(h int) bool { return met[h] }) {
				out = append(out, Doubt{
					About: p.groupNames(group),
					Text: "one of the groups of a choice made once for the whole schedule (one-of), and no candidate " +
						"meets them: taking this group is taking nothing — give them their meetings, or take the group out",
				})
			}
		}
	}

	return out
}

// gridDoubts reports the gaps of the candidates the grid does not hold.
// The grid divides a minimum gap unless a step is written; then a gap that
// is not a multiple of the step pushes the next interview to the next start
// of the grid, and a pause of two minutes after an interview of ten costs
// ten. A maximum gap that is not a multiple is cut down to the one below:
// said when the step is written, or when nothing is left of it. Each doubt
// names a step that holds the gap, to write in place of the grid's (see
// stepToWrite): the grid does not take a maximum gap in on its own, a finer
// one having more starts to try for a gap that most schedules do not need.
func (p *Problem) gridDoubts(o Options) []Doubt {
	in, err := newInstance(p, o)
	if err != nil {
		return nil
	}

	step := in.g.step

	// The maximum gap cut by a minute or two on a fine grid is no news; one
	// cut by a step written in the file, or cut to nothing, is.
	lowGap, highGap := o.MinGap, o.MaxGap
	low := lowGap.Days == 0 && lowGap.Duration > 0 && lowGap.Duration%step != 0
	high := highGap.Days == 0 && highGap.Duration > 0 && highGap.Duration%step != 0 &&
		(o.Step > 0 || highGap.Duration < step)

	var gaps []time.Duration

	if low {
		gaps = append(gaps, lowGap.Duration)
	}

	if high {
		gaps = append(gaps, highGap.Duration)
	}

	var out []Doubt

	if low {
		g := lowGap.Duration
		taken := (g + step - 1) / step * step

		advice := "leave the step out, or write one that divides both, such as %s"
		if len(gaps) > 1 {
			advice = "leave the step out, or write one that divides it and the maximum gap, such as %s"
		}

		out = append(out, Doubt{
			About: "min-gap",
			Text: fmt.Sprintf("%s is not a multiple of the step, %s: two interviews of a candidate are then %s apart "+
				"at least, not %s — %s",
				gapLength(g), Length(step), Length(taken), gapLength(g), stepToWrite(in.g, g, gaps, advice)),
		})
	}

	if high {
		g := highGap.Duration
		cut := g / step * step

		wait := "waits " + Length(cut) + " at most between two interviews"
		if cut == 0 {
			wait = "has their interviews one after the other, with no wait at all"
		}

		advice := "write a step that divides both, such as %s"
		if len(gaps) > 1 {
			advice = "write a step that divides it and the minimum gap, such as %s"
		}

		out = append(out, Doubt{
			About: "max-gap",
			Text: fmt.Sprintf("%s is not a multiple of the step, %s: a candidate %s, not up to %s — %s",
				gapLength(g), Length(step), wait, gapLength(g), stepToWrite(in.g, g, gaps, advice)),
		})
	}

	return out
}

// gapLength writes a gap as Length does, and to the second when it is no
// whole number of minutes, which Length would cut: 30m30s is not 30 min.
func gapLength(d time.Duration) string {
	if d%time.Minute != 0 {
		return d.String()
	}

	return Length(d)
}

// stepToWrite is the end of a doubt of the grid about gap: the step to
// write so that the grid holds it, in advice, which has one %s for it. The
// step divides the grid's and every gap of gaps, the gaps the grid does not
// hold, so that the two doubts of a file name the same one and writing it
// answers both. Two cases have no step to name, and say so: a gap that is
// no whole number of minutes, when every step is one; and a step the
// search would refuse, for the starts it makes over the period: a grid n
// times finer has n times the starts, and newInstance takes maxSlots.
func stepToWrite(g grid, gap time.Duration, gaps []time.Duration, advice string) string {
	if gap%time.Minute != 0 {
		return "write the gap in whole minutes: a step is a whole number of minutes, and none holds " + gapLength(gap)
	}

	minutes := int(g.step / time.Minute)

	for _, other := range gaps {
		if other%time.Minute == 0 {
			minutes = gcd(minutes, int(other/time.Minute))
		}
	}

	finer := time.Duration(minutes) * time.Minute

	if g.slots*int(g.step/finer) > maxSlots {
		return fmt.Sprintf("no step holds it over this period: the one that would, %s, makes more starts than "+
			"the search takes — change the gap, or plan a shorter period", Length(finer))
	}

	return fmt.Sprintf(advice, Length(finer))
}

// guestDoubts reports the optional meetings nothing pays for. A guest costs
// the time they spend like anybody, and the meetings held, the guests' time
// and the shares are the only objectives that count them (see
// Request.Optional): when neither MaxMeetings, MaxGuestTime nor
// MaxFairShare is among the objectives, nor MaxRecruiterFairShare for a
// guest asked by name, no guest is ever invited, which is hardly what
// "optional" was written for. With it after the objectives on the
// recruiters' time, a guest comes only where it costs nothing, and that may
// well be what is meant: nothing is said then.
func (p *Problem) guestDoubts(o Options) []Doubt {
	for _, obj := range []Objective{MaxMeetings, MaxGuestTime, MaxFairShare} {
		if slices.Contains(o.Objectives, obj) {
			return nil
		}
	}

	var named []int // the guests MaxRecruiterFairShare counts: those asked by name

	if slices.Contains(o.Objectives, MaxRecruiterFairShare) {
		_, named = p.recruiterMeetings()
	}

	first, n := -1, 0

	for r := range p.Requests {
		if p.guest(r) && (len(named) == 0 || named[r] < 0) {
			n++

			if first < 0 {
				first = r
			}
		}
	}

	if n == 0 {
		return nil
	}

	return []Doubt{{
		About: "objectives",
		Text: fmt.Sprintf("%s (the first: %s with %s) and nothing to hold them for: a guest costs their time "+
			"like anybody, and only %q, %q and %q count them, and %q a guest asked by name — add one of "+
			"them to the objectives, before those on the recruiters' time, or the guests all stay at home",
			plural(n, "optional meeting"), candidateOf(p, first), recruiterOf(p, first),
			MaxMeetings.String(), MaxGuestTime.String(), MaxFairShare.String(), MaxRecruiterFairShare.String()),
	}}
}

// teamDoubts reports the members of the teams nothing brings along: a
// member the team can do without costs their time like anybody, and only
// MaxTeamMembers counts them (see Request.Team). Without it among the
// objectives, the teams come with the members they need and nobody else.
func (p *Problem) teamDoubts(o Options) []Doubt {
	if slices.Contains(o.Objectives, MaxTeamMembers) {
		return nil
	}

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Team > 0 && req.Optional {
			return []Doubt{{
				About: "objectives",
				Text: fmt.Sprintf("the teams have members they can do without (the first: %s with %s) and nothing to "+
					"bring them along: only %q counts them — add it to the objectives, or the teams come with the "+
					"members they need and nobody else",
					candidateOf(p, r), recruiterOf(p, r), MaxTeamMembers.String()),
			}}
		}
	}

	return nil
}

// fairShareDoubts reports MaxFairShare when it has nothing to share out:
// without an optional meeting, every candidate gets all they asked for or
// nothing, and the candidates who get nothing are those the candidates
// served count already. An optional member of a team the candidate needs
// is no optional meeting: the meeting with the team counts once, whoever
// comes (see Problem.meetingsAsked).
func (p *Problem) fairShareDoubts(o Options) []Doubt {
	if !slices.Contains(o.Objectives, MaxFairShare) {
		return nil
	}

	for r, spare := range p.spares() {
		if req := &p.Requests[r]; spare && (req.Team == 0 || req.OptionalMeeting) {
			return nil
		}
	}

	return []Doubt{{
		About: "objectives",
		Text: fmt.Sprintf("%q and no optional meeting: every candidate gets all they asked for or nothing, so it only "+
			"counts the candidates served, as %q does — it shares out the optional meetings: guests, optional "+
			"meetings with a team, the meetings of a forum where nobody needs any one of them",
			MaxFairShare.String(), MaxCompleteCandidates.String()),
	}}
}

// recruiterFairShareDoubts reports MaxRecruiterFairShare when no meeting is
// asked of a recruiter by name: choices and teams count for nobody (see
// MaxRecruiterFairShare), and it then counts nothing.
func (p *Problem) recruiterFairShareDoubts(o Options) []Doubt {
	if !slices.Contains(o.Objectives, MaxRecruiterFairShare) || p.Sharing(MaxRecruiterFairShare) > 0 {
		return nil
	}

	return []Doubt{{
		About: "objectives",
		Text: fmt.Sprintf("%q and no meeting asked of a recruiter by name: a choice or a team is asked of whichever of "+
			"them comes, and counts for nobody, so it counts nothing", MaxRecruiterFairShare.String()),
	}}
}

// emptiesSchedules tells whether obj is at its best on the schedule that
// holds nothing, and nowhere else: the first interview costs it something,
// whatever it is. The waits, the breaks and the idle time are not of them —
// interviews held one after the other cost them nothing, and listing them
// first asks for exactly that — nor are the objectives that compare with a
// schedule to start from, which giving everything up serves worst.
func emptiesSchedules(obj Objective) bool {
	switch obj {
	case MinInterviews, MinRecruiters, MinRecruiterHalfDays, MinRecruiterPlaces, MinRecruiterVisits,
		MinRecruiterSpan, MinRecruiterLoad, MinCandidateDayEnds, MinCandidateStays, MinEndTimes, MinDayEnds, MinSpan, MinBusiestDays:
		return true
	default:
		return false
	}
}

// fillsGaps tells whether obj may gain by an interview that nothing else
// asks for: one that fills a recruiter's free time, joins two runs of
// theirs, or evens the juries out. The waits and the breaks of the
// candidates gain nothing by another candidate, whose own are added, and
// the runs of the recruiters (MinRecruiterVisits) are at their fewest with
// none.
func fillsGaps(obj Objective) bool {
	switch obj {
	case MinRecruiterIdle, MinRecruiterIdleSpread, MinRecruiterIdleMax, MinRecruiterCrumbs, MinRecruiterBreaks, MinPanelSpread:
		return true
	default:
		return false
	}
}

// asksFor returns the candidates obj makes worth meeting, and whether it
// chooses them: the meetings and the candidates' shares ask for everybody,
// the objectives that count the candidates served say which candidates
// matter, where the guests' time, the members of the teams and the
// recruiters' shares only bring along the candidates who happen to have a
// guest, a team or a recruiter asked by name.
func (p *Problem) asksFor(obj Objective) (asked []bool, chooses bool) {
	asked = make([]bool, len(p.Candidates))
	spare := p.spares()
	of := p.organisationOf()

	var named []int

	if obj == MaxRecruiterFairShare {
		_, named = p.recruiterMeetings()
	}

	for r := range p.Requests {
		req := &p.Requests[r]
		c := req.Candidate

		// Who counts for the candidates served: those who need something,
		// and the delegates of an organisation, which counts as one.
		days := p.Candidates[c].DaysLeft
		if req.Shared > 0 && of[c] >= 0 {
			days = p.Organisations[of[c]].DaysLeft
		}

		// A required candidate is held whatever the order, and counted by
		// none of these objectives (see criterion.counts).
		counted := (!spare[r] || req.Shared > 0) && !p.Candidates[c].Required

		switch obj {
		case MaxMeetings, MaxFairShare:
			asked[c] = true
		case MaxCompleteCandidates, MaxPriorities:
			asked[c] = asked[c] || counted
		case MaxUrgency:
			asked[c] = asked[c] || counted && days > 0
		case MaxGuestTime:
			asked[c] = asked[c] || p.guest(r)
		case MaxTeamMembers:
			asked[c] = asked[c] || req.Team > 0
		case MaxEncounters:
			asked[c] = asked[c] || p.sits(req.Recruiter)
		case MaxRecruiterFairShare:
			asked[c] = asked[c] || named[r] >= 0
		default:
		}
	}

	return asked, countsCandidates(obj)
}

// emptyingDoubts reports the first objective that is at its best when
// nothing is held (see emptiesSchedules) and comes before what holds the
// meetings: listed there, it keeps at home whoever nothing before it asks
// for, which is hardly what the objectives listed after it are there for.
// Nothing is said once an objective before it chooses candidates, even
// some of them only: the urgent ones first and the others where they cost
// nothing may well be what is meant.
func (p *Problem) emptyingDoubts(o Options) []Doubt {
	at := slices.IndexFunc(o.Objectives, emptiesSchedules)
	if at < 0 {
		return nil
	}

	held := make([]bool, len(p.Candidates))
	minimised := false

	for _, obj := range o.Objectives[:at] {
		if (obj == MinChanges || obj == MinChangedAgendas) && o.Previous != nil {
			return nil // the schedule to start from holds its meetings
		}

		asked, chooses := p.asksFor(obj)
		if chooses && slices.Contains(asked, true) {
			return nil
		}

		for c, a := range asked {
			held[c] = held[c] || a
		}

		minimised = minimised || fillsGaps(obj)
	}

	some := slices.Contains(held, true)
	first, n := -1, 0

	for r := range p.Requests {
		c := p.Requests[r].Candidate
		if p.Candidates[c].Required {
			some = true
		} else if !held[c] {
			held[c] = true // counted once
			n++

			if first < 0 {
				first = c
			}
		}
	}

	name := o.Objectives[at].String()

	switch {
	case n == 0:
		return nil
	case !some:
		return []Doubt{{
			About: "objectives",
			Text: fmt.Sprintf("%q before every objective that holds the meetings: no schedule does better on it than "+
				"the one that holds nothing, so nothing is held — list it after %q or %q",
				name, MaxCompleteCandidates.String(), MaxMeetings.String()),
		}}
	case minimised: // meeting them may serve what is listed before it (see fillsGaps)
		return nil
	default:
		return []Doubt{{
			About: "objectives",
			Text: fmt.Sprintf("%s (the first: %s) asked for by nothing listed before %q, which is at its best when "+
				"nothing is held: they are met only where it loses nothing — list %q or %q before it",
				plural(n, "candidate"), p.Candidates[first].Name, name,
				MaxCompleteCandidates.String(), MaxMeetings.String()),
		}}
	}
}

// optionalTeamDoubts reports the optional meetings with a team nothing
// pays for (see Request.OptionalMeeting): a team costs the time of its
// members like anybody, and only MaxMeetings, MaxTeamMembers and
// MaxFairShare, which counts a meeting with a team as one asked for, count
// such a meeting. Without any of them among the objectives, none is ever
// held.
func (p *Problem) optionalTeamDoubts(o Options) []Doubt {
	if slices.ContainsFunc(o.Objectives, func(obj Objective) bool {
		return obj == MaxMeetings || obj == MaxTeamMembers || obj == MaxFairShare
	}) {
		return nil
	}

	type key struct{ candidate, meeting int }

	seen := map[key]bool{}
	first := -1

	for r := range p.Requests {
		req := &p.Requests[r]
		if !req.OptionalMeeting || req.Team <= 0 || req.Team > len(p.Teams) {
			continue
		}

		seen[key{req.Candidate, req.Meeting}] = true

		if first < 0 {
			first = r
		}
	}

	if first < 0 {
		return nil
	}

	n := len(seen)
	what := "1 optional meeting with a team"

	if n > 1 {
		what = fmt.Sprintf("%d optional meetings with teams", n)
	}

	return []Doubt{{
		About: "objectives",
		Text: fmt.Sprintf("%s (the first: %s with the team %s) and nothing to hold them for: a team costs the time of "+
			"its members like anybody, and only %q, %q and %q count such a meeting — add one of them to the objectives, "+
			"before those on the recruiters' time, or these meetings never take place",
			what, candidateOf(p, first), recruiterNames(p, p.Teams[p.Requests[first].Team-1]),
			MaxMeetings.String(), MaxTeamMembers.String(), MaxFairShare.String()),
	}}
}

// Validate checks the problem and the options without planning anything: it
// returns the error Search would return, and nil when the file holds
// together. It is the first half of a check of a file written by hand or by
// a model; [Problem.Doubts] is the second.
func (p *Problem) Validate(o Options) error {
	if q, d := p.withDesks(); d != nil {
		if err := p.given(o); err != nil { // the problem as given, before any desk
			return err
		}

		p = q
	}

	_, err := newInstance(p, o)

	return err
}

// travelDoubts reports the journeys that look wrong: the ones a way through
// other places undoes, the places left unlinked, the places named and never
// visited, the names a letter apart and the journeys out of scale.
func (p *Problem) travelDoubts() []Doubt {
	// A default of zero undoes the whole of travel at once: every pair of
	// places is free, so every journey written is void and every place is
	// a way through to everywhere. Said pair by pair that is one doubt per
	// line of the file, all of them the same fact; said once it is the
	// fact. A checker that cries wolf is a checker nobody reads.
	if free := p.freeDefaultDoubt(); free != nil {
		return free
	}

	var out []Doubt

	for _, c := range p.Shortcuts() {
		out = append(out, Doubt{
			About: c.From + " to " + c.To,
			Text: fmt.Sprintf("given as %s, but a way through other places takes %s, which is what counts: "+
				"a journey given to forbid a link does not forbid it",
				Length(c.Given), Length(c.Through)),
		})
	}

	out = append(out, p.unvisitedDoubts()...)
	out = append(out, nearNames("place", p.placeNames())...)

	return append(out, p.outOfScaleDoubts()...)
}

// placeNames returns the places of the problem, the candidates' first, in
// the order they appear.
func (p *Problem) placeNames() []string {
	return p.journeys().places
}

// freeDefaultDoubt reports a travel.default of zero that leaves pairs of
// visited places costing nothing. A default of zero is not "no link": it is
// a free link between every pair the journeys do not give, and because a
// free link is also a free way through, it undoes the journeys that are
// given as well. The places then change nothing at all, and the file would
// plan the same with none of them.
//
// Only a default of zero reaches this. A default that takes time links the
// pairs honestly, and no default at all refuses them outright (see
// unlinked): a pair nothing links is an error and not a doubt, because
// there is no time to plan with and inventing one is how a schedule comes
// out impossible on the day.
func (p *Problem) freeDefaultDoubt() []Doubt {
	if p.Travel.Default == nil || *p.Travel.Default != 0 {
		return nil
	}

	trips := p.journeys()
	visited := map[int]bool{}

	for a, used := range trips.used {
		if used {
			visited[a] = true
		}
	}

	if len(visited) < 2 {
		return nil
	}

	var free []string

	for _, a := range slices.Sorted(maps.Keys(visited)) {
		for _, b := range slices.Sorted(maps.Keys(visited)) {
			if a < b && trips.time[a][b] == 0 {
				free = append(free, trips.places[a]+" to "+trips.places[b])
			}
		}
	}

	if len(free) == 0 {
		return nil
	}

	return []Doubt{{
		About: "travel.default",
		Text: fmt.Sprintf("zero, which is a free link and not the absence of one: that makes %s of "+
			"places free (%s), so people move between them for nothing and the places change "+
			"nothing — take travel out, or give a default that takes time",
			plural(len(free), "pair"), abbreviate(free, 3)),
	}}
}

// plural writes a number and its noun: "1 pair", "5 pairs".
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// abbreviate joins up to most of the items, and says how many are left.
func abbreviate(items []string, most int) string {
	if len(items) <= most {
		return strings.Join(items, ", ")
	}

	return fmt.Sprintf("%s and %d more", strings.Join(items[:most], ", "), len(items)-most)
}

// unvisitedDoubts reports the places that journeys names, that no candidate
// is at, and that no way through uses: a name spelt differently from the
// candidate's, which opens a door nobody wanted, or a line left over from
// an earlier version of the file.
//
// A place that a way through does use is left alone, because that is a use
// of its own and a good one: a station nobody is met at is how the hotel
// comes to be an hour and a quarter from the next town without a line
// saying so. Reporting those would make the checker complain about the very
// thing the journeys are for.
func (p *Problem) unvisitedDoubts() []Doubt {
	trips := p.journeys()
	visited := map[string]bool{}

	for a, used := range trips.used {
		if used {
			visited[trips.places[a]] = true
		}
	}

	for _, chain := range p.Chains() {
		for _, name := range chain.Through {
			visited[name] = true
		}
	}

	var out []Doubt

	for _, name := range trips.places {
		if visited[name] {
			continue
		}

		out = append(out, Doubt{
			About: name,
			Text: "named in the journeys and nobody is there: a place one only passes through, " +
				"or a name spelt differently from the one of a candidate",
		})
	}

	return out
}

// outOfScaleDoubts reports the journeys far longer than the others, which
// is what a wrong unit looks like: 72h where 72m was meant.
func (p *Problem) outOfScaleDoubts() []Doubt {
	if len(p.Travel.Journeys) < 4 {
		return nil // too few to tell a scale from an exception
	}

	sorted := make([]time.Duration, 0, len(p.Travel.Journeys))
	for _, j := range p.Travel.Journeys {
		sorted = append(sorted, j.Duration)
	}

	slices.Sort(sorted)

	median := sorted[len(sorted)/2]
	if median <= 0 {
		return nil
	}

	var out []Doubt

	for _, j := range p.Travel.Journeys {
		if j.Duration < outOfScale*median {
			continue
		}

		out = append(out, Doubt{
			About: j.From + " to " + j.To,
			Text: fmt.Sprintf("%s, when the middle journey of the file is %s: a unit written for another "+
				"(%s rather than %s?)", Length(j.Duration), Length(median),
				Length(j.Duration), Length(j.Duration/time.Hour*time.Minute)),
		})
	}

	return out
}

// availabilityDoubts reports the availabilities cut by the hours of the day,
// those too short to hold what is asked, and those exactly as long: the
// shape of a schedule written by hand and handed to the program to copy
// back.
func (p *Problem) availabilityDoubts(o Options) []Doubt {
	var out []Doubt

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		out = append(out, cutDoubt(r.Name, p.Recruiters[h].Availability, o)...)
	}

	for c := range p.Candidates {
		cand := &p.Candidates[c]
		out = append(out, cutDoubt(cand.Name, cand.Availability, o)...)
		out = append(out, p.roomDoubt(c, o)...)
	}

	return append(out, p.timesDoubts(o)...)
}

// timesDoubts reports the meetings whose own times (Request.Availability)
// never hold them, whoever comes: within the hours of the day and outside
// the breaks, no stretch of them is as long as the meeting. Such a meeting
// is never held — the alternative of a choice that the candidate never
// has, a train whose hour was mistyped, a sitting shorter than a defence —
// and nothing else says so: the search simply takes the other, or leaves
// the candidate out.
//
// The people are not counted: a jury that sits when this candidate is
// away is a jury for the others, and no slip. Nor are times that are all
// on closed days, or none at all (the file then gave dates outside the
// period it is planned over, or "none"): nothing there was mistyped, as
// far as the problem tells. The file knows more (see config.File.Doubts).
//
// The length is that of the interview the meeting is held in. For a
// candidate met by everybody at once (Candidate.Together) it is the one
// interview they have, as long as its longest part: the part that is
// always held, with the shortest alternative of each choice, for a meeting
// that is always held; that part and its own for an alternative or a
// guest. That interview is within the times of every meeting it holds, so
// the times of those that are always held are taken together: two of them
// that never meet for long enough are told once, of both.
//
// The times of an entry of meet are told of the candidate, who wrote them.
// Those of a meeting of an organisation are one line of the file, copied
// to each delegate, and the meeting is held when one delegate holds their
// copy: it is told when no copy can be held, once, of the organisation,
// with the length of the shortest. Those of a panel are its sittings, the
// same for everybody it hears: they are told once, of the panel, by its
// name when it has one, for all the meetings of one length.
func (p *Problem) timesDoubts(o Options) []Doubt {
	var out []Doubt

	hours := "within the hours of the day"
	if len(o.Breaks) > 0 {
		hours += " and outside the breaks"
	}

	type sitting struct {
		panel        string
		named        bool
		room, length time.Duration
	}

	var (
		at       = p.ownTimes(o)
		sittings []sitting
		heard    = map[sitting][]int{} // the candidates of each, in the order of the requests
		// The meetings of the organisations, each with one recruiter (the
		// alternatives of a choice are as many): told, or that a delegate
		// can hold; and the length of the shortest copy.
		shared   = map[[2]int]bool{}
		shortest = map[[2]int]time.Duration{}
		orgs     = p.organisationOf()
	)

	for r := range p.Requests {
		if req := &p.Requests[r]; req.Shared > 0 {
			s, length := [2]int{req.Shared, req.Recruiter}, at.length(r)
			if times, ok := at.times[r]; !ok || room(times) >= length {
				shared[s] = true
			}

			if l, ok := shortest[s]; !ok || length < l {
				shortest[s] = length
			}
		}
	}

	// with names whom the requests are with, as the file names them.
	with := func(requests ...int) string {
		names := make([]string, len(requests))
		for i, q := range requests {
			names[i] = p.metAs(q)
		}

		return joinNames(names)
	}

	for r := range p.Requests {
		req := &p.Requests[r]

		times, ok := at.times[r]
		if !ok {
			continue
		}

		length := at.length(r)
		about := p.Candidates[req.Candidate].Name

		switch own, all := room(times), room(intersect(times, at.always(r))); {
		case own < length && req.sits():
			s := sitting{p.metAs(r), req.PanelName != "", own, length}
			if heard[s] == nil {
				sittings = append(sittings, s)
			}

			heard[s] = append(heard[s], req.Candidate)
		case own < length:
			if s := [2]int{req.Shared, req.Recruiter}; req.Shared > 0 {
				if shared[s] {
					continue
				}

				shared[s], length = true, shortest[s]
				if k := orgs[req.Candidate]; k >= 0 {
					about = p.Organisations[k].Name
				}
			}

			out = append(out, Doubt{
				About: about,
				Text: fmt.Sprintf("meets %s at times given to this meeting that cannot hold it: %s in a row at most %s, "+
					"and it lasts %s — it is never held", with(r), Length(own), hours, Length(length)),
			})
		case all >= length:
		case at.must[r]:
			// Each of them holds the interview, and together they do not:
			// told once, at the first.
			if others := at.others(r); others[0] > r {
				out = append(out, Doubt{
					About: about,
					Text: fmt.Sprintf("meets %s in one meeting, at times given to each that are never the same for long "+
						"enough: %s in a row at most %s, and it lasts %s — it is never held",
						with(append([]int{r}, others...)...), Length(all), hours, Length(length)),
				})
			}
		case room(at.always(r)) < at.visit[req.Candidate]: // told of those that are always held
		default:
			out = append(out, Doubt{
				About: about,
				Text: fmt.Sprintf("meets %s at times given to this meeting that are never those given to %s for long "+
					"enough: %s in a row at most %s, and it lasts %s — it is never held",
					with(r), with(at.others(r)...), Length(all), hours, Length(length)),
			})
		}
	}

	for _, s := range sittings {
		sit, whom, each, none := "sit together at times that cannot hold their", "meeting with "+p.Candidates[heard[s][0]].Name, "it", "it is never held"
		if s.named {
			sit = "sits at times that cannot hold its"
		}

		switch others := len(heard[s]) - 1; {
		case others == 1:
			whom, each, none = "meetings with "+p.Candidates[heard[s][0]].Name+" and "+p.Candidates[heard[s][1]].Name, "each", "none is ever held"
		case others > 1:
			whom, each, none = fmt.Sprintf("meetings with %s and %d others", p.Candidates[heard[s][0]].Name, others), "each", "none is ever held"
		}

		out = append(out, Doubt{
			About: s.panel,
			Text: fmt.Sprintf("%s %s: %s in a row at most %s, and %s lasts %s — %s",
				sit, whom, Length(s.room), hours, each, Length(s.length), none),
		})
	}

	return out
}

// sits tells whether the request is with a panel met as one, whose times
// are its sittings: a jury met by its name, or several people at once.
func (r *Request) sits() bool {
	return r.PanelName != "" || len(r.With) > 0
}

// metAs names whom request r is with, as the file names them: the panel by
// its name, with its members, the members when it has none, or the
// recruiter.
func (p *Problem) metAs(r int) string {
	req := &p.Requests[r]

	members := p.groupNames(append([]int{req.Recruiter}, req.With...))
	if req.PanelName != "" {
		return req.PanelName + " (" + members + ")"
	}

	return members
}

// ownTimes is what timesDoubts reads of the meetings that have times of
// their own.
type ownTimes struct {
	p *Problem
	o Options
	// times are those of each such request, within the hours of the day
	// and outside the breaks. A request whose times are not to be looked
	// at has none: an error, times that are all on closed days, or none.
	times map[int][]Interval
	// must tells the requests always held in one interview with others:
	// those of a candidate met by everybody at once, and those of the
	// members of a panel (Problem.Panels), but for a guest and for one of
	// a choice.
	must map[int]bool
	// panel is the panel of those members, from 1.
	panel map[int]int
	// visit is the shortest that one interview can be, by candidate.
	visit map[int]time.Duration
	// fits tells the requests whose times hold their interview alone: the
	// others are told for themselves, and are not held against the rest.
	fits map[int]bool
}

// ownTimes reads the times of the requests that have some.
func (p *Problem) ownTimes(o Options) ownTimes {
	at := ownTimes{
		p: p, o: o, times: map[int][]Interval{}, must: map[int]bool{}, visit: map[int]time.Duration{}, fits: map[int]bool{},
		panel: map[int]int{},
	}

	breaks := o.everyDay(o.Breaks)
	one, spare := p.anyOne(), p.spares()

	for r := range p.Requests {
		req := &p.Requests[r]

		if c := req.Candidate; p.Candidates[c].Together {
			at.must[r] = !spare[r] && req.Choice == 0 && !one[r]

			if _, ok := at.visit[c]; !ok {
				at.visit[c] = 0
				if lengths := p.interviews(c, o); len(lengths) > 0 {
					at.visit[c] = lengths[0]
				}
			}
		} else if req.Meeting == 0 && len(req.With) == 0 && !spare[r] && req.Choice == 0 && !one[r] {
			if k := slices.IndexFunc(p.Panels, func(g []int) bool { return slices.Contains(g, req.Recruiter) }); k >= 0 {
				at.must[r], at.panel[r] = true, k+1
			}
		}

		if req.Availability == nil {
			continue
		}

		merged, err := normalize(req.Availability, o.days())
		if err != nil || !slices.ContainsFunc(merged, func(iv Interval) bool { return o.open(iv.Day()) }) {
			continue // an error is not a doubt, and neither are other days
		}

		at.times[r] = without(availability(req.Availability, o), breaks)
	}

	for r, times := range at.times {
		at.fits[r] = room(times) >= at.length(r)
	}

	return at
}

// length returns the length of the interview request r is held in, or the
// least it can be.
func (at ownTimes) length(r int) time.Duration {
	own := at.p.requestDuration(r, at.o)

	c := at.p.Requests[r].Candidate
	if !at.p.Candidates[c].Together {
		for q := range at.p.Requests { // with the rest of the panel, if any
			if at.panel[r] > 0 && at.panel[q] == at.panel[r] && at.p.Requests[q].Candidate == c {
				own = max(own, at.p.requestDuration(q, at.o))
			}
		}

		return own
	}

	if at.must[r] {
		return max(own, at.visit[c])
	}

	// An alternative or a guest: with the part that is always held. A
	// guest joins an interview that is held without them.
	always := own
	for q := range at.p.Requests {
		if at.must[q] && at.p.Requests[q].Candidate == c {
			always = max(always, at.p.requestDuration(q, at.o))
		}
	}

	if at.p.Requests[r].Choice == 0 {
		return max(always, at.visit[c])
	}

	return always
}

// others lists the requests held in the interview of request r whenever it
// is, whose own times hold it: those of the same candidate, met by
// everybody at once or by a panel, that are always held, but r.
func (at ownTimes) others(r int) []int {
	var out []int

	for q := range at.p.Requests {
		if q != r && at.fits[q] && at.must[q] && at.panel[q] == at.panel[r] &&
			at.p.Requests[q].Candidate == at.p.Requests[r].Candidate && (at.panel[r] > 0 || at.must[r] || at.p.Candidates[at.p.Requests[r].Candidate].Together) {
			out = append(out, q)
		}
	}

	return out
}

// always returns the times of the others of r, taken together: the whole
// period when there are none.
func (at ownTimes) always(r int) []Interval {
	out := []Interval{{Start: 0, End: time.Duration(at.o.days()) * DayLength}}

	for _, q := range at.others(r) {
		out = intersect(out, at.times[q])
	}

	return out
}

// room returns the longest stretch of the times.
func room(times []Interval) time.Duration {
	var longest time.Duration
	for _, iv := range times {
		longest = max(longest, iv.End-iv.Start)
	}

	return longest
}

// cutDoubt reports an availability the hours of the day cut: somebody said
// to be free until ten on a day that ends at half past nine is free until
// half past nine, and the file does not say what it looks like it says.
//
// The closed days are left out of the comparison, because an availability
// written without a date is a daily pattern and it is no mistake for a
// pattern not to apply on a day that does not exist. Counting them made the
// flagship example of this repository report two doubts about a file that
// was right: three hours a day over five days, one of which is a holiday,
// is twelve hours and not a slip of the pen.
func cutDoubt(name string, own []Interval, o Options) []Doubt {
	if own == nil {
		return nil
	}

	merged, err := normalize(own, o.days())
	if err != nil {
		return nil // an invalid interval is an error, not a doubt
	}

	open := slices.DeleteFunc(slices.Clone(merged), func(iv Interval) bool { return !o.open(iv.Day()) })

	given, kept := total(open), total(availability(own, o))
	if kept >= given {
		return nil
	}

	return []Doubt{{
		About: name,
		Text: fmt.Sprintf("free for %s on the open days and for %s once the hours of the day are taken out: "+
			"widen day, or move the availability inside it", Length(given), Length(kept)),
	}}
}

// roomDoubt reports a candidate whose availability cannot hold their longest
// interview, and one whose availability is exactly as long as everything
// they are asked to attend.
//
// The second is not reported for a Required candidate, where a window of
// exactly the right length is the point and not a slip: the booked train
// leaves at 09:10 and the ride takes an hour, so its window is an hour from
// 09:10 and the search has nothing to choose — which is how one pins an
// appointment that is already fixed.
func (p *Problem) roomDoubt(c int, o Options) []Doubt {
	lengths := p.interviews(c, o)
	if len(lengths) == 0 {
		return nil
	}

	// No interview runs through a break: a morning cut by one is two
	// stretches of time, not one.
	free := without(availability(p.Candidates[c].Availability, o), o.everyDay(o.Breaks))

	var room time.Duration
	for _, iv := range free {
		room = max(room, iv.End-iv.Start)
	}

	longest, whole := slices.Max(lengths), sum(lengths)
	name := p.Candidates[c].Name

	switch {
	case room < longest:
		return []Doubt{{
			About: name,
			Text: fmt.Sprintf("never free for %s in a row, the length of their longest interview, "+
				"but for %s at most: they cannot be served at all", Length(longest), Length(room)),
		}}
	case p.Candidates[c].Availability != nil && total(free) == whole && !p.Candidates[c].Required:
		return []Doubt{{
			About: name,
			Text: fmt.Sprintf("free for %s and asked to attend %s: the file leaves the search nothing to "+
				"choose and only copies a schedule back — give the hours they are really free",
				Length(total(free)), Length(whole)),
		}}
	}

	return nil
}

// interviews returns the length of each interview candidate c is asked to
// attend (see gatherings).
func (p *Problem) interviews(c int, o Options) []time.Duration {
	var lengths []time.Duration

	for _, requests := range p.gatherings(c, o) {
		lengths = append(lengths, p.length(requests, o))
	}

	return lengths
}

// gatherings returns the requests of each interview candidate c is asked to
// attend: one for everybody at once when Together, one per meeting, one per
// panel, and one per request held on its own, a choice counting for its shortest
// alternative. Joint groups may still gather some of them, which only
// shortens the total.
func (p *Problem) gatherings(c int, o Options) [][]int {
	var alone [][]int

	meetings, panels := map[int][]int{}, map[int][]int{}

	var own []int

	// One alternative of each choice, the shortest: a candidate who cannot
	// be served with it cannot be served at all.
	unit, _ := p.units()
	shortest := map[int]int{}
	one, spare := p.anyOne(), p.spares()

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Candidate == c && (req.Choice > 0 || one[r]) { // a team met by any one of its members, too
			if q, ok := shortest[unit[r]]; !ok || p.requestDuration(r, o) < p.requestDuration(q, o) {
				shortest[unit[r]] = r
			}
		}
	}

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Candidate != c || spare[r] || (req.Choice > 0 || one[r]) && shortest[unit[r]] != r {
			continue
		}

		own = append(own, r)

		switch {
		case p.Candidates[c].Together:
		case req.Meeting != 0:
			meetings[req.Meeting] = append(meetings[req.Meeting], r)
		default:
			// The members of a panel are met at once.
			k := p.panelOf(req.Recruiter)
			if k < 0 || req.Choice > 0 || len(req.With) > 0 {
				alone = append(alone, []int{r})

				continue
			}

			panels[k] = append(panels[k], r)
		}
	}

	switch {
	case len(own) == 0:
		return nil
	case p.Candidates[c].Together:
		return [][]int{own}
	}

	for _, m := range slices.Sorted(maps.Keys(meetings)) {
		alone = append(alone, meetings[m])
	}

	for _, k := range slices.Sorted(maps.Keys(panels)) {
		alone = append(alone, panels[k])
	}

	return alone
}

// peopleDoubts reports the recruiters nobody meets, the names a letter
// apart, and a priority so far above the others that it was meant to be a
// constraint.
func (p *Problem) peopleDoubts() []Doubt {
	met := make([]bool, len(p.Recruiters))
	for r := range p.Requests {
		for _, h := range p.people(r) {
			met[h] = true
		}
	}

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		for _, h := range r.StandIns {
			met[h] = true // on a day, maybe
		}
	}

	var out []Doubt

	for h, seen := range met {
		if !seen {
			out = append(out, Doubt{
				About: p.Recruiters[h].Name,
				Text: "a recruiter no candidate meets: a name spelt differently in a meet, " +
					"or somebody left over from an earlier file",
			})
		}
	}

	names := make([]string, 0, len(p.Recruiters)+len(p.Candidates))
	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		names = append(names, r.Name)
	}

	for c := range p.Candidates {
		names = append(names, p.Candidates[c].Name)
	}

	out = append(out, nearNames("person", names)...)

	return append(out, p.priorityDoubts()...)
}

// priorityDoubts reports a priority far above every other one, which is how
// one writes a constraint with the only tool that looks like one: Required
// is the tool, and it makes the program say so rather than weigh it.
func (p *Problem) priorityDoubts() []Doubt {
	ranks := make([]int, 0, len(p.Candidates))
	for c := range p.Candidates {
		if !p.Candidates[c].Required {
			ranks = append(ranks, p.priority(c))
		}
	}

	if len(ranks) < 2 {
		return nil
	}

	slices.Sort(ranks)

	top, next := ranks[len(ranks)-1], ranks[len(ranks)-2]
	if top < outOfScale*next {
		return nil
	}

	var out []Doubt

	for c := range p.Candidates {
		if !p.Candidates[c].Required && p.priority(c) == top {
			out = append(out, Doubt{
				About: p.Candidates[c].Name,
				Text: fmt.Sprintf("priority %d, when the next one is %d: a priority buys one candidate "+
					"against others, it does not make them certain — write required: true for what the "+
					"day is built around", top, next),
			})
		}
	}

	return out
}

// nearNames reports pairs of names one letter apart, which is what the same
// name written twice looks like. Short names are left alone: Ann and Anna
// are two people.
func nearNames(kind string, names []string) []Doubt {
	var out []Doubt

	families := families(names)

	for i, a := range names {
		for _, b := range names[:i] {
			if a == b || len([]rune(a)) < shortNames || len([]rune(b)) < shortNames {
				continue
			}

			if numbered(a, b) || sameFamily(a, b, families) {
				continue
			}

			if editDistance(a, b) == 1 {
				out = append(out, Doubt{
					About: b + " and " + a,
					Text:  "two " + kind + " names one letter apart: the same one written twice?",
				})
			}
		}
	}

	return out
}

// family is how many names must share a shape before it is a series and not
// a coincidence. Two names a letter apart are a question worth asking —
// Dupond and Dupont, or one name written twice. Three are a convention.
const family = 3

// families counts, for each shape of name, how many names have it: a shape
// is a name with one of its characters blanked out, so candidate A,
// candidate B and candidate C all share the shape "candidate \x00".
//
// It catches what numbered cannot: a series lettered rather than numbered,
// which is what the examples of this very repository use. Six of the eight
// doubts on its own flagship example were candidate A against candidate B.
func families(names []string) map[string]int {
	seen := map[string]map[string]bool{}

	for _, name := range names {
		runes := []rune(name)
		for i := range runes {
			shape := string(runes[:i]) + "\x00" + string(runes[i+1:])

			if seen[shape] == nil {
				seen[shape] = map[string]bool{}
			}

			seen[shape][name] = true
		}
	}

	out := make(map[string]int, len(seen))
	for shape, names := range seen {
		out[shape] = len(names)
	}

	return out
}

// sameFamily tells whether two names of the same length differ at one place
// only, and whether enough other names share that shape to make it a
// convention rather than a slip.
func sameFamily(a, b string, families map[string]int) bool {
	x, y := []rune(a), []rune(b)
	if len(x) != len(y) {
		return false // an insertion or a deletion, not a numbering
	}

	at := -1

	for i := range x {
		if x[i] == y[i] {
			continue
		}

		if at >= 0 {
			return false // more than one place apart
		}

		at = i
	}

	if at < 0 {
		return false
	}

	return families[string(x[:at])+"\x00"+string(x[at+1:])] >= family
}

// numbered tells whether two names are one series rather than one name
// written twice: Sight 1 and Sight 2, R11 and R12, Candidate 7 and Candidate
// 8. They differ by one letter, and that letter is a digit, which is how
// every generated or templated file names its people and places. Without
// this, a file of forty numbered sights reports eight hundred misspellings
// and buries the one real doubt: a checker that cries wolf is a checker
// nobody reads.
//
// It stands beside families because it needs no third name: two numbered
// places are already a series, and "Sight 9" against "Sight 10" differ in
// length, which no shape can pair.
func numbered(a, b string) bool {
	strip := func(s string) (string, bool) {
		var out []rune

		digit := false

		for _, r := range s {
			if r >= '0' && r <= '9' {
				digit = true

				continue
			}

			out = append(out, r)
		}

		return string(out), digit
	}

	x, hasX := strip(a)
	y, hasY := strip(b)

	return x == y && (hasX || hasY)
}

// editDistance returns the number of letters to add, remove or change to
// turn a into b.
func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)

	previous := make([]int, len(y)+1)
	current := make([]int, len(y)+1)

	for j := range previous {
		previous[j] = j
	}

	for i := 1; i <= len(x); i++ {
		current[0] = i

		for j := 1; j <= len(y); j++ {
			cost := 1
			if x[i-1] == y[j-1] {
				cost = 0
			}

			current[j] = min(previous[j]+1, current[j-1]+1, previous[j-1]+cost)
		}

		previous, current = current, previous
	}

	return previous[len(y)]
}

// total returns the time the intervals cover.
func total(intervals []Interval) time.Duration {
	var covered time.Duration
	for _, iv := range intervals {
		covered += iv.End - iv.Start
	}

	return covered
}

// sum returns the total of the durations.
func sum(durations []time.Duration) time.Duration {
	var whole time.Duration
	for _, d := range durations {
		whole += d
	}

	return whole
}

// precedenceDoubts reports a precedence the availabilities cannot hold: the
// earlier candidate cannot be over in time for the later one to begin. It
// is the kind of mistake that comes out as an impossible day rather than as
// a refusal, since nothing in the file is wrong on its own.
//
// Both bounds are deliberately loose, so that a doubt is never raised on a
// file that holds. The earlier candidate cannot finish before their first
// free moment plus their longest interview — the sum of their interviews
// would be larger, but joint groups may gather some of them, so the sum is
// an upper estimate and no bound at all here. The later candidate cannot
// begin after their last free moment less their longest interview. Between
// those two the recruiters' hours and the gaps only ever push things
// further apart, which is why what is reported cannot be a false alarm.
func (p *Problem) precedenceDoubts(o Options) []Doubt {
	var out []Doubt

	for _, pr := range p.Precedences {
		before, after := p.interviews(pr.Before, o), p.interviews(pr.After, o)
		if len(before) == 0 || len(after) == 0 {
			continue
		}

		early := availability(p.Candidates[pr.Before].Availability, o)
		late := availability(p.Candidates[pr.After].Availability, o)

		if len(early) == 0 || len(late) == 0 {
			continue
		}

		soonest := early[0].Start + slices.Max(before)
		latest := late[len(late)-1].End - slices.Max(after)

		if soonest > latest {
			out = append(out, Doubt{
				About: p.Candidates[pr.Before].Name + " before " + p.Candidates[pr.After].Name,
				Text: fmt.Sprintf("%s cannot be over before %s at the earliest, and %s cannot begin after %s: "+
					"the order asked for cannot be held",
					p.Candidates[pr.Before].Name, Clock(soonest),
					p.Candidates[pr.After].Name, Clock(latest)),
			})
		}
	}

	return out
}
