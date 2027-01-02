package main

import (
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// period is the days of a run: its dates, empty for one day without date,
// the number of days with interviews and the first day of new interviews.
type period struct {
	dates     []string
	open      int
	notBefore int
	// morningEnd ends the mornings (see planning.Options.HalfDays); zero
	// means noon.
	morningEnd time.Duration
}

// when formats the day and the times of an interval: "Mon 2026-11-02
// 09:00-10:00", or "09:00-10:00" when the period is one day.
func (pe period) when(iv planning.Interval) string {
	if day := pe.day(iv.Day()); day != "" && len(pe.dates) > 1 {
		return day + " " + iv.String()
	}

	return iv.String()
}

// day formats day d of the period: "Mon 2026-11-02", or "" without dates.
func (pe period) day(d int) string {
	if d < 0 || d >= len(pe.dates) {
		return ""
	}

	date, err := time.Parse(time.DateOnly, pe.dates[d])
	if err != nil {
		return pe.dates[d]
	}

	return date.Format("Mon ") + pe.dates[d]
}

// printAlerts lists, first, the fixed plans that no longer hold, and what
// became of their candidates.
func printAlerts(w io.Writer, p *planning.Problem, s *planning.Schedule, pe period, alerts []rejected) {
	fmt.Fprintln(w, "ALERTS: fixed appointments that no longer hold; their candidates are planned again")

	for _, a := range alerts {
		fmt.Fprintf(w, "  %s: %s\n", a.Name, a.Reason)

		var now []string

		for _, iv := range s.Interviews {
			if iv.Candidate == a.Candidate && a.Candidate >= 0 {
				now = append(now, fmt.Sprintf("%s with %s", pe.when(planning.Interval{Start: iv.Start, End: iv.End}), interviewRecruiters(p, iv)))
			}
		}

		switch {
		case a.Candidate < 0:
			fmt.Fprintln(w, "    now: not in the problem file, not planned")
		case len(now) == 0:
			fmt.Fprintln(w, "    now: not planned in the period")
		default:
			fmt.Fprintln(w, "    now: "+strings.Join(now, ", "))
		}
	}

	fmt.Fprintln(w)
}

func printSchedule(w io.Writer, p *planning.Problem, s *planning.Schedule, pe period, scores bool) {
	switch n := len(pe.dates); n {
	case 0:
		fmt.Fprint(w, "Day")
	case 1:
		fmt.Fprint(w, "Day "+pe.dates[0])
	default:
		fmt.Fprintf(w, "Period %s to %s", pe.dates[0], pe.dates[n-1])
	}

	fmt.Fprint(w, " planned with the local search")

	if pe.notBefore > 0 {
		fmt.Fprint(w, ", new interviews from "+pe.day(pe.notBefore))
	}

	fmt.Fprintf(w, ", on a %s grid\n\n", hours(int(s.Step/time.Minute)))

	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)
	places := p.HasPlaces()

	header := "Time\tCandidate\tRecruiters\t"
	if places {
		header = "Time\tCandidate\tPlace\tRecruiters\t"
	}

	if scores {
		header += "Score\t"
	}

	fmt.Fprintln(tw, header)

	for _, iv := range s.Interviews {
		mark := ""
		if iv.Fixed {
			mark = "fixed"
		}

		candidate := p.Candidates[iv.Candidate].Name
		if places {
			candidate += "\t" + p.PlaceOf(iv)
		}

		if scores {
			mark = config.JoinScores(p.ScoresOf(iv)) + "\t" + mark
		}

		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n",
			pe.when(planning.Interval{Start: iv.Start, End: iv.End}), candidate, interviewRecruiters(p, iv), mark)
	}

	_ = tw.Flush() // to the terminal: nothing sensible to do on failure

	if scores {
		printRegrets(w, p, s)
	}

	fmt.Fprintln(w, "\nRecruiters")

	tw = tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		days := map[int][]planning.Interview{} // by day, in the order of time
		var order []int

		for _, iv := range s.Interviews {
			if slices.Contains(iv.Recruiters, h) {
				d := planning.Interval{Start: iv.Start, End: iv.End}.Day()
				if _, ok := days[d]; !ok {
					order = append(order, d)
				}

				days[d] = append(days[d], iv)
			}
		}

		if len(order) == 0 {
			fmt.Fprintf(tw, "  %s\tno interview\t\n", r.Name)

			continue
		}

		for i, d := range order {
			first, last := days[d][0].Start, time.Duration(0)

			agenda := make([]string, 0, len(days[d]))
			for _, iv := range days[d] {
				last = max(last, iv.End)
				agenda = append(agenda, planning.Clock(iv.Start)+" "+p.Candidates[iv.Candidate].Name)
			}

			name := r.Name
			if i > 0 {
				name = ""
			}

			fmt.Fprintf(tw, "  %s\t%s (%s)\t%s\n", name,
				pe.when(planning.Interval{Start: first, End: last}), hours(int((last-first)/time.Minute)), strings.Join(agenda, ", "))
		}
	}

	_ = tw.Flush() // to the terminal: nothing sensible to do on failure

	fmt.Fprintln(w, "\nObjectives, most important first")

	tw = tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)

	for i, line := range scoreLines(p, s, pe) {
		status := "proven optimal"
		if !line.proven {
			status = "not proven"
		}

		fmt.Fprintf(tw, "  %d. %s\t%s\t%s\n", i+1, line.label, line.text, status)
	}

	_ = tw.Flush() // to the terminal: nothing sensible to do on failure

	printShortcuts(w, p)
	printWishes(w, p, s, pe)

	printLeft(w, p, s)
}

// scoreLine is what a schedule reaches on an objective.
type scoreLine struct {
	label, text string
	proven      bool
}

// scoreLines tells what schedule s reaches, one line for each objective: the
// shares of a share objective make one, and so do the loads of the recruiters
// and the regrets.
func scoreLines(p *planning.Problem, s *planning.Schedule, pe period) []scoreLine {
	var out []scoreLine

	for i := 0; i < len(s.Scores); i++ {
		sc := s.Scores[i]
		line := scoreLine{label(sc), scoreText(p, s, pe, sc), sc.Proven}

		switch j := fairRun(s.Scores, i); {
		case isShare(sc.Objective):
			line.text, line.proven = fairText(p, s.Scores[i:j]), fairProven(s.Scores[i:j])
			i = j - 1
		case isLoad(sc.Objective):
			line.text, line.proven = loadText(s.Scores[i:j]), fairProven(s.Scores[i:j])
			i = j - 1
		case isRegret(sc.Objective):
			line.text, line.proven = regretText(s.Scores[i:j]), fairProven(s.Scores[i:j])
			i = j - 1
		}

		out = append(out, line)
	}

	return out
}

// printLeft says what the schedule leaves: the meetings still to hold, for
// another period, and apart from them the guests who are not there and the
// optional meetings with a team that did not take place. A guest (optional:
// true) who missed an interview that took place is not to plan later: the
// interview is over, and the candidate served; so is a candidate served
// without their optional meeting with a team.
func printLeft(w io.Writer, p *planning.Problem, s *planning.Schedule) {
	if len(s.Unscheduled) == 0 {
		fmt.Fprintln(w, "\nAll meetings are planned.")

		return
	}

	l := leftOf(p, s)

	// A team is one meeting, held whoever came: the members who did not
	// are said apart, and take nothing from the meetings planned.
	switch {
	case len(l.later) == 0 && len(l.guests) == 0 && len(l.teams) == 0: // only the alternatives passed over, or members of teams
		fmt.Fprintln(w, "\nAll meetings are planned.")
	case len(l.later) == 0:
		fmt.Fprintln(w, "\nAll the meetings that were needed are planned.")
	default:
		fmt.Fprintf(w, "\nTo plan later: %s\n", byCandidate(p, l.later))
	}

	if len(l.guests) > 0 {
		fmt.Fprintf(w, "Guests who are not there: %s\n", byCandidate(p, l.guests))
	}

	if len(l.teams) > 0 {
		fmt.Fprintf(w, "Optional meetings with a team, not held: %s\n", byCandidate(p, l.teams))
	}

	if len(l.members) > 0 {
		fmt.Fprintf(w, "Team members who are not there: %s\n", byCandidate(p, l.members))
	}

	printImpossible(w, p, s)
}

// leftover is what a schedule leaves of the meetings asked, by what it
// means: the meetings to plan later, the guests who are not there, the
// members of the teams who are not, and the optional meetings with a team
// that did not take place.
type leftover struct{ later, guests, members, teams []planning.Request }

// leftOf sorts the requests schedule s does not hold.
func leftOf(p *planning.Problem, s *planning.Schedule) leftover {
	// The requests left are those of the problem that remains, in the same
	// order. Of the others, the guests are those of a choice nobody made:
	// an alternative passed over for another one (see Request.Choice) was
	// not invited, and is nobody missing.
	rest := s.Remaining(p).Requests

	made := map[choiceOf]bool{} // the choices made, and the meetings with a team held

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			made[choiceOfRequest(p, r)] = true
		}
	}

	var l leftover

	for _, r := range s.Unscheduled {
		switch req := p.Requests[r]; {
		case len(rest) > 0 && reflect.DeepEqual(rest[0], req):
			l.later, rest = append(l.later, req), rest[1:]
		case req.Shared > 0: // a meeting of an organisation another delegate held: nobody is missing
		case req.Choice > 0 && made[choiceOfRequest(p, r)]:
		case req.Team > 0 && req.OptionalMeeting && !made[choiceOfRequest(p, r)]:
			l.teams = append(l.teams, req)
		case req.Team > 0:
			l.members = append(l.members, req)
		default:
			l.guests = append(l.guests, req)
		}
	}

	return l
}

// meetingsAsked returns the number of meetings problem p asks for: one per
// request, a choice counting once, whoever holds it, and so does a team,
// whoever comes.
func meetingsAsked(p *planning.Problem) int {
	asked := map[choiceOf]bool{}

	for r := range p.Requests {
		asked[choiceOfRequest(p, r)] = true
	}

	return len(asked)
}

// choiceOf is what a request stands for in a count of meetings: itself, the
// choice it is one alternative of (see planning.Request.Choice), or the team
// it is a member of (see planning.Request.Team).
type choiceOf struct{ candidate, meeting, choice, request int }

func choiceOfRequest(p *planning.Problem, r int) choiceOf {
	// A meeting of an organisation is one, whichever delegate holds it: the
	// copies of each delegate stand for the same (see planning.Request.Shared).
	if req := p.Requests[r]; req.Shared > 0 {
		k := choiceOf{-1 - req.Shared, req.Meeting, req.Choice, -2 - req.Recruiter}
		if req.Choice > 0 || req.Team > 0 {
			k.request = -1
		}

		return k
	}

	if req := p.Requests[r]; req.Choice > 0 {
		return choiceOf{req.Candidate, req.Meeting, req.Choice, -1}
	} else if req.Team > 0 {
		return choiceOf{req.Candidate, req.Meeting, 0, -1}
	}

	return choiceOf{p.Requests[r].Candidate, p.Requests[r].Meeting, 0, r}
}

// byCandidate lists requests as their candidates, in the order they first
// appear, each with its recruiters, the alternatives of a choice together:
// "A (R1, R2), B (R1, one of R2 or R3)".
func byCandidate(p *planning.Problem, requests []planning.Request) string {
	lines := grouped(p, requests, "one of", "or")
	parts := make([]string, len(lines))

	for i, line := range lines {
		parts[i] = fmt.Sprintf("%s (%s)", line.who, strings.Join(line.with, ", "))
	}

	return strings.Join(parts, ", ")
}

// asked is a candidate, or an organisation, and whom they ask to meet, the
// alternatives of a choice as one.
type asked struct {
	who  string
	with []string
}

// grouped lists requests as byCandidate writes them, oneOf and or being the
// words of a choice: "one of R2 or R3".
func grouped(p *planning.Problem, requests []planning.Request, oneOf, or string) []asked {
	type group struct {
		choice int // with the meeting, 0 for a recruiter alone
		names  []string
	}

	groups := map[int][]group{}

	var order []int

	// The meetings of an organisation are listed once, under its name, as
	// the first delegate whose copies come has them (see
	// planning.Request.Shared): below zero, who is an organisation.
	org := organisations(p)
	listed := map[int]int{} // the delegate whose copies of each shared meeting are listed

	for i := range requests {
		req := &requests[i]
		who := req.Candidate

		if req.Shared > 0 {
			if d, ok := listed[req.Shared]; ok && d != req.Candidate {
				continue
			}

			listed[req.Shared] = req.Candidate
			who = -1 - org[req.Candidate]
		}

		if _, ok := groups[who]; !ok {
			order = append(order, who)
		}

		name := requestName(p, *req)

		key := req.Choice*1000 + req.Meeting // a choice of a meeting is not one outside it

		if k := slices.IndexFunc(groups[who], func(g group) bool { return req.Choice > 0 && g.choice == key }); k >= 0 {
			groups[who][k].names = append(groups[who][k].names, name)

			continue
		}

		g := group{names: []string{name}}
		if req.Choice > 0 {
			g.choice = key
		}

		groups[who] = append(groups[who], g)
	}

	lines := make([]asked, len(order))

	for i, c := range order {
		var names []string

		for _, g := range groups[c] {
			if n := len(g.names); n == 1 {
				names = append(names, g.names[0])
			} else {
				names = append(names, oneOf+" "+strings.Join(g.names[:n-1], ", ")+" "+or+" "+g.names[n-1])
			}
		}

		var name string
		if c < 0 {
			name = p.Organisations[-1-c].Name
		} else {
			name = p.Candidates[c].Name
		}

		lines[i] = asked{name, names}
	}

	return lines
}

// printShortcuts warns about the journeys that a way through other places
// makes shorter than the file says: the time given for them does not hold,
// and one given to forbid a link does not forbid it.
func printShortcuts(w io.Writer, p *planning.Problem) {
	cuts := p.Shortcuts()
	if len(cuts) == 0 {
		return
	}

	fmt.Fprintln(w)

	for _, cut := range cuts {
		fmt.Fprintf(w, "Journey shortened by a way through other places: %s to %s, %s given, %s through other places.\n",
			cut.From, cut.To, hours(int(cut.Given/time.Minute)), hours(int(cut.Through/time.Minute)))
	}
}

// printImpossible reports the meetings that the availabilities forbid: the
// people available at no time of the period, then the candidates and
// recruiters never free together long enough, by candidate.
func printImpossible(w io.Writer, p *planning.Problem, s *planning.Schedule) {
	// Of a choice held, the alternatives that could never be held are no
	// loss.
	made := map[choiceOf]bool{}
	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			made[choiceOfRequest(p, r)] = true
		}
	}

	impossible := slices.DeleteFunc(slices.Clone(s.Impossible), func(r int) bool {
		return p.Requests[r].Choice > 0 && made[choiceOfRequest(p, r)]
	})

	if len(impossible) == 0 && len(s.Absent.Recruiters)+len(s.Absent.Candidates) == 0 {
		return
	}

	fmt.Fprintln(w)

	absentR := map[int]bool{}
	absentC := map[int]bool{}

	if len(s.Absent.Recruiters)+len(s.Absent.Candidates) > 0 {
		var names []string

		for _, h := range s.Absent.Recruiters {
			absentR[h] = true
			names = append(names, p.Recruiters[h].Name)
		}

		for _, c := range s.Absent.Candidates {
			absentC[c] = true
			names = append(names, p.Candidates[c].Name)
		}

		fmt.Fprintf(w, "Impossible, available at no time of the period: %s\n", strings.Join(names, ", "))
	}

	// A meeting may be out of reach for a journey alone, from where a
	// recruiter starts the day or to where they end it: said apart, so
	// that nobody looks for hours that do not meet when they do.
	lines := [3]struct {
		never map[int][]string
		order []int
	}{{never: map[int][]string{}}, {never: map[int][]string{}}, {never: map[int][]string{}}}

	for _, r := range impossible {
		req := p.Requests[r]
		if absentR[req.Recruiter] || absentC[req.Candidate] || withAbsent(p, req, absentR) {
			continue // explained above
		}

		line := &lines[0]
		if slices.Contains(s.OutOfReach, r) {
			line = &lines[1]
		} else if slices.Contains(s.NoRoom, r) {
			line = &lines[2]
		}

		if _, ok := line.never[req.Candidate]; !ok {
			line.order = append(line.order, req.Candidate)
		}

		if name := requestName(p, req); !slices.Contains(line.never[req.Candidate], name) { // once, whatever the meetings
			line.never[req.Candidate] = append(line.never[req.Candidate], name)
		}
	}

	for i, opening := range []string{"Impossible, never free together long enough:", impossibleFar, impossibleRoom} {
		var parts []string

		for _, c := range lines[i].order {
			parts = append(parts, fmt.Sprintf("%s (%s)", p.Candidates[c].Name, strings.Join(lines[i].never[c], ", ")))
		}

		if len(parts) > 0 {
			fmt.Fprintf(w, "%s %s\n", opening, strings.Join(parts, ", "))
		}
	}
}

// impossibleFar opens the line of the meetings out of reach for the
// journey alone. In one piece: the demo translates it, and a test looks
// for it here as it is written there.
//
//nolint:lll // one line, to be found as it is printed
const impossibleFar = "Impossible, never free together long enough once the journey from where the day starts, or to where it ends, is counted (starts-at, ends-at):"

// impossibleRoom opens the line of the meetings that no room can hold.
const impossibleRoom = "Impossible, no room holds everybody and is free when they are:"

// withAbsent tells whether meeting req is impossible because it is held
// with an absent recruiter: in a meeting of everybody at once (together),
// in one of the meetings of the candidate, or in a panel.
func withAbsent(p *planning.Problem, req planning.Request, absent map[int]bool) bool {
	for i := range p.Requests {
		q := &p.Requests[i]
		if q.Candidate != req.Candidate || !absent[q.Recruiter] {
			continue
		}

		switch {
		case p.Candidates[req.Candidate].Together, req.Meeting > 0 && q.Meeting == req.Meeting:
			return true
		case req.Meeting == 0 && q.Meeting == 0 && slices.ContainsFunc(p.Panels, func(panel []int) bool {
			return slices.Contains(panel, q.Recruiter) && slices.Contains(panel, req.Recruiter)
		}):
			return true
		}
	}

	return false
}

// label names a score: the objective, and the level for priorities and
// urgency.
func label(sc planning.Score) string {
	switch {
	case sc.Objective == planning.MaxPriorities:
		return fmt.Sprintf("priority %d", sc.Priority)
	case sc.Objective == planning.MaxUrgency && sc.DaysLeft == 1:
		return "last day"
	case sc.Objective == planning.MaxUrgency:
		return fmt.Sprintf("%d days left", sc.DaysLeft)
	default:
		return sc.Objective.String()
	}
}

func scoreText(p *planning.Problem, s *planning.Schedule, pe period, sc planning.Score) string {
	switch sc.Objective {
	case planning.MaxCompleteCandidates, planning.MaxPriorities, planning.MaxUrgency:
		return completeText(p, sc)
	case planning.MaxMeetings:
		return outOf(sc, meetingsAsked(p))
	case planning.MaxTeamMembers: // of the members of the teams asked for
		asked := 0

		for i := range p.Requests {
			req := &p.Requests[i]
			if req.Team > 0 {
				asked++
			}
		}

		return fmt.Sprintf("%d/%d", sc.Value, asked)
	case planning.MinUncovered:
		asked, _ := placesToCover(p, s)

		return fmt.Sprintf("%d/%d", sc.Value, asked)
	case planning.MinUnpreferredHours: // of the wishes of those who have an interview
		return fmt.Sprintf("%d/%d", sc.Value, wishesAsked(p, s))
	case planning.MinRecruiters: // recruiters and days
		return fmt.Sprintf("%d/%d", sc.Value, len(p.Recruiters)*max(1, pe.open))
	case planning.MinRecruiterHalfDays:
		return fmt.Sprintf("%d/%d", sc.Value, 2*len(p.Recruiters)*max(1, pe.open))
	case planning.MinRecruiterSpan, planning.MinCandidateWait, planning.MinSpan, planning.MaxGuestTime,
		planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax, planning.MinRecruiterCrumbs:
		return hours(sc.Value)
	case planning.MinEndTimes:
		if len(s.Interviews) == 0 || len(pe.dates) > 1 { // the times of several days do not average
			return strconv.Itoa(sc.Value)
		}

		return "average end " + planning.Clock(time.Duration(sc.Value/len(s.Interviews))*time.Minute)
	case planning.MinCandidateDayEnds: // the end of each candidate's day, as a time of day, summed
		days := candidateDays(s)
		if len(days) == 0 {
			return strconv.Itoa(sc.Value)
		}

		return "leave at " + planning.Clock(time.Duration(sc.Value/len(days))*time.Minute) + " on average" + pe.halves(days)
	case planning.MinCandidateStays: // each candidate's stay, day by day, summed
		days := candidateDays(s)
		if len(days) == 0 {
			return strconv.Itoa(sc.Value)
		}

		return "stay " + hours(sc.Value/len(days)) + " on average"
	case planning.MinDayEnds: // the end of each day, as a time of day, summed
		days := map[int]bool{}
		for _, iv := range s.Interviews {
			days[int(iv.Start/planning.DayLength)] = true
		}

		switch len(days) {
		case 0:
			return strconv.Itoa(sc.Value)
		case 1:
			return "ends at " + planning.Clock(time.Duration(sc.Value)*time.Minute)
		default:
			return fmt.Sprintf("average end %s, over %d days", planning.Clock(time.Duration(sc.Value/len(days))*time.Minute), len(days))
		}
	case planning.MinChanges: // the interviews of -start moved or cancelled
		return changesText(sc)
	case planning.MinChangedAgendas: // the people whose agenda differs from -start
		return agendasText(sc)
	default: // MinInterviews: a count
	}

	return strconv.Itoa(sc.Value)
}

// changesText writes the score of the changes: how many interviews of the
// -start schedule moved or were cancelled, and how few at least when that
// is known and not reached.
func changesText(sc planning.Score) string {
	if !sc.Proven && sc.Bound > 0 && sc.Bound < sc.Value {
		return fmt.Sprintf("%d moved or cancelled, at least %d", sc.Value, sc.Bound)
	}

	return fmt.Sprintf("%d moved or cancelled", sc.Value)
}

// agendasText writes the score of the changed agendas: how many people to
// tell, and how few at least when that is known and not reached.
func agendasText(sc planning.Score) string {
	people := func(n int) string {
		if n == 1 {
			return "1 person"
		}

		return strconv.Itoa(n) + " people"
	}

	if !sc.Proven && sc.Bound > 0 && sc.Bound < sc.Value {
		return fmt.Sprintf("%s to tell, at least %d", people(sc.Value), sc.Bound)
	}

	return people(sc.Value) + " to tell"
}

// completeText writes the score of the complete candidates: how many, out
// of how many.
func completeText(p *planning.Problem, sc planning.Score) string {
	// Out of how many: those who need something. A candidate whose
	// every meeting is optional is a bonus, counted among the meetings
	// and never among the candidates served.
	asked := map[int]bool{}
	of := organisations(p)

	for i := range p.Requests {
		// A team is needed, even when any one of its members will do,
		// unless the meeting with it is optional as a whole. A meeting
		// of an organisation is the organisation's, below zero, which
		// counts as one candidate, and not its delegates'.
		req := &p.Requests[i]
		if req.Optional && req.Team == 0 || req.OptionalMeeting {
			continue
		}

		switch org := of[req.Candidate]; {
		case req.Shared > 0 && countedOrganisation(p.Organisations[org], sc):
			asked[-1-org] = true
		case req.Shared == 0 && counted(p.Candidates[req.Candidate], sc):
			asked[req.Candidate] = true
		}
	}

	return outOf(sc, len(asked))
}

// outOf writes what is held out of what is asked for. The bound says how
// much room is left above a value that is not proven: "147/200, at most 154"
// tells what "not proven" cannot.
func outOf(sc planning.Score, asked int) string {
	if !sc.Proven && sc.Bound > sc.Value && sc.Bound < asked {
		return fmt.Sprintf("%d/%d, at most %d", sc.Value, asked, sc.Bound)
	}

	return fmt.Sprintf("%d/%d", sc.Value, asked)
}

// organisations returns the organisation of each candidate, -1 for none.
func organisations(p *planning.Problem) []int {
	out := make([]int, len(p.Candidates))
	for c := range out {
		out[c] = -1
	}

	for k, org := range p.Organisations {
		for _, c := range org.Members {
			out[c] = k
		}
	}

	return out
}

// countedOrganisation tells whether score sc counts organisation org, when
// complete, as counted does a candidate.
func countedOrganisation(org planning.Organisation, sc planning.Score) bool {
	switch sc.Objective {
	case planning.MaxPriorities:
		return max(1, org.Priority) == sc.Priority
	case planning.MaxUrgency:
		return org.DaysLeft == sc.DaysLeft
	default:
		return true
	}
}

// counted tells whether score sc counts candidate c, when complete.
func counted(c planning.Candidate, sc planning.Score) bool {
	if c.Required { // a given, not an achievement: out of the tally, as in the score
		return false
	}

	switch sc.Objective {
	case planning.MaxPriorities:
		return max(1, c.Priority) == sc.Priority
	case planning.MaxUrgency:
		return c.DaysLeft == sc.DaysLeft
	default:
		return true
	}
}

// progressText summarises scores on one line.
func progressText(scores []planning.Score) string {
	parts := make([]string, 0, len(scores))

	for i := 0; i < len(scores); i++ {
		sc := scores[i]

		if isShare(sc.Objective) { // the least share, for all of them
			j := fairRun(scores, i)
			held, asked := fairLeast(scores[i:j])
			parts = append(parts, sc.Objective.String()+" least "+shareText(held, asked))
			i = j - 1

			continue
		}

		if isLoad(sc.Objective) { // the most loaded recruiter, for all of them
			j := fairRun(scores, i)
			parts = append(parts, sc.Objective.String()+" most "+hours(loadMost(scores[i:j])))
			i = j - 1

			continue
		}

		if isRegret(sc.Objective) { // the highest regret, for all of them
			j := fairRun(scores, i)
			parts = append(parts, fmt.Sprintf("%s most %d", sc.Objective, regretMost(scores[i:j])))
			i = j - 1

			continue
		}

		value := strconv.Itoa(sc.Value)
		switch {
		case sc.Objective == planning.MinRecruiterSpan || sc.Objective == planning.MinCandidateWait ||
			sc.Objective == planning.MinSpan:
			value = hours(sc.Value)
		case sc.Objective == planning.MinDayEnds && sc.Value < int(planning.DayLength/time.Minute): // one day
			value = planning.Clock(time.Duration(sc.Value) * time.Minute)
		}

		parts = append(parts, label(sc)+" "+value)
	}

	return strings.Join(parts, ", ")
}

// interviewRecruiters names the recruiters of interview iv, with its desk
// when its recruiter holds interviews at several: "Acme (desk 2)", and its
// room when the rooms have names: "Alice + Bruno, in Hopper".
func interviewRecruiters(p *planning.Problem, iv planning.Interview) string {
	names := recruiterNames(p, iv.Recruiters)
	if iv.Desk > 0 {
		names += fmt.Sprintf(" (desk %d)", iv.Desk)
	}

	if iv.Room > 0 && iv.Room <= len(p.Rooms) {
		names += ", in " + p.Rooms[iv.Room-1].Name
	}

	return names
}

func recruiterNames(p *planning.Problem, recruiters []int) string {
	names := make([]string, len(recruiters))
	for i, h := range recruiters {
		names[i] = p.Recruiters[h].Name
	}

	return strings.Join(names, " + ")
}

// day is the first start and the last end of a candidate's interviews of one
// day, as times of day.
type day struct{ first, last time.Duration }

// candidateDays returns the days of the candidates, by candidate and day.
func candidateDays(s *planning.Schedule) map[[2]int]day {
	days := map[[2]int]day{}

	for _, iv := range s.Interviews {
		d := int(iv.Start / planning.DayLength)
		midnight := time.Duration(d) * planning.DayLength
		k := [2]int{iv.Candidate, d}

		if was, ok := days[k]; ok {
			days[k] = day{min(was.first, iv.Start-midnight), max(was.last, iv.End-midnight)}
		} else {
			days[k] = day{iv.Start - midnight, iv.End - midnight}
		}
	}

	return days
}

// halves says when the candidates of the mornings and those of the
// afternoons leave on average, when both come: " (morning 10:41, afternoon
// 15:25)". A candidate belongs to the half-day of their first interview.
func (pe period) halves(days map[[2]int]day) string {
	morningEnd := pe.morningEnd
	if morningEnd == 0 {
		morningEnd = planning.Noon
	}

	var sum, n [2]time.Duration

	for _, d := range days {
		h := 0
		if d.first >= morningEnd {
			h = 1
		}

		sum[h] += d.last
		n[h]++
	}

	if n[0] == 0 || n[1] == 0 {
		return ""
	}

	return " (morning " + planning.Clock(sum[0]/n[0]) + ", afternoon " + planning.Clock(sum[1]/n[1]) + ")"
}

// hours formats minutes as "1h30" or "45 min".
func hours(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}

	return fmt.Sprintf("%dh%02d", minutes/60, minutes%60)
}

// requestName names the recruiter of a request, with those who come along
// for a whole jury (see planning.Request.With): "Ana + Bea + Cal".
func requestName(p *planning.Problem, req planning.Request) string {
	names := []string{p.Recruiters[req.Recruiter].Name}
	for _, h := range req.With {
		names = append(names, p.Recruiters[h].Name)
	}

	return strings.Join(names, " + ")
}

// printRegrets lists the candidates who get less than the best they could,
// with how much above their best their scores add up to (see
// planning.Problem.Regrets): the regret, the highest first.
func printRegrets(w io.Writer, p *planning.Problem, s *planning.Schedule) {
	regrets := p.Regrets(s)

	var above []int

	for c, r := range regrets {
		if r > 0 {
			above = append(above, c)
		}
	}

	if len(above) == 0 {
		return
	}

	slices.SortStableFunc(above, func(a, b int) int { return regrets[b] - regrets[a] })

	fmt.Fprintln(w, "\nRegrets, the highest first")

	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)

	for _, c := range above {
		fmt.Fprintf(tw, "  %s\t%d above their best\n", p.Candidates[c].Name, regrets[c])
	}

	_ = tw.Flush() // to the terminal: nothing sensible to do on failure
}
