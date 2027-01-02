package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file is -why: what keeps a candidate out of the schedule, and what
// would be enough to receive them.

// whyPatience is how long the search of whom to call back goes on without
// improvement, when -patience does not say.
const whyPatience = 3 * time.Second

// checkWhy refuses flags that an explanation has no use for.
func (o *options) checkWhy() error {
	switch {
	case len(o.why) == 0:
		return nil
	case slices.ContainsFunc(o.why, func(name string) bool { return config.NormalizeName(name) == "" }):
		return errors.New("-why: who is not received? a candidate")
	case o.startPath == "":
		return errors.New("-why is about a schedule: give it with -start")
	case o.late.given || o.callBack.given || o.different > 0 || o.restPath != "" || len(o.away.who) > 0 || o.away.what:
		return errors.New("-why only explains: neither -late, -away, -if-away, -call-back, -different nor -rest with it")
	case len(o.why) > 1 && (o.outPath != "" || o.csvPath != "" || o.page.path != "" || o.ics.path != ""):
		return errors.New("-why writes the schedule that receives one candidate: ask for one at a time")
	}

	return nil
}

// runWhy explains, for each candidate asked for, why they are not received.
func (o *options) runWhy(ctx context.Context, stdout, stderr io.Writer, p *planning.Problem, opts planning.Options, pe period) error {
	start, _, _, err := loadStart(o, p, opts, pe, stderr)
	if err != nil {
		return err
	}

	so := searchOptions(o, nil, stderr)
	so.Progress = nil

	if !o.set["patience"] {
		so.Patience = whyPatience
	}

	ctx, cancel := context.WithTimeout(ctx, o.timeout)
	defer cancel()

	for i, text := range o.why {
		name := config.NormalizeName(text)

		c := slices.IndexFunc(p.Candidates, func(cand planning.Candidate) bool { return cand.Name == name })
		if c < 0 {
			if slices.ContainsFunc(p.Recruiters, func(r planning.Recruiter) bool { return r.Name == name }) {
				return fmt.Errorf("-why: %s is a recruiter: ask for a candidate", name)
			}

			return fmt.Errorf("-why: no candidate is called %s", name)
		}

		// Each one has an equal share of the time that is left.
		own, cancel := ctx, context.CancelFunc(func() {})
		if deadline, timed := ctx.Deadline(); timed {
			own, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/time.Duration(len(o.why)-i)))
		}

		e, err := planning.Explain(own, p, opts, so, start, c)

		cancel()

		if err != nil {
			return err
		}

		if i > 0 {
			fmt.Fprintln(stdout)
		}

		printWhy(stdout, p, opts, start, e, pe)

		switch {
		case e.Cut && errors.Is(ctx.Err(), context.Canceled):
			fmt.Fprintln(stdout, "\nStopped before everything was looked for.")
		case e.Cut:
			fmt.Fprintln(stdout, "\nThe time ran out before everything was looked for: a longer -timeout may find more, or fewer people to call back.")
		}

		if err := o.writeWay(p, e, pe, stderr); err != nil {
			return err
		}
	}

	return nil
}

// writeWay writes, with -out and the like, the schedule that receives the
// candidate by moving the others at most: the other ways change the problem.
func (o *options) writeWay(p *planning.Problem, e *planning.Explanation, pe period, stderr io.Writer) error {
	if o.outPath == "" && o.csvPath == "" && o.page.path == "" && o.ics.path == "" {
		return nil
	}

	if len(e.Ways) == 0 || len(e.Ways[0].LeftOut) > 0 || e.Ways[0].Kind != planning.PlaceLeft && e.Ways[0].Kind != planning.CallingBack {
		fmt.Fprintln(stderr, "note: nothing is written: no schedule was found that receives them, and everybody else still, without changing the problem file")

		return nil
	}

	return o.writeFiles(nil, p, e.Ways[0].Schedule, pe, stderr)
}

// printWhy prints an explanation.
func printWhy(w io.Writer, p *planning.Problem, opts planning.Options, before *planning.Schedule, e *planning.Explanation, pe period) {
	name := p.Candidates[e.Candidate].Name

	switch {
	case e.Received:
		fmt.Fprintf(w, "%s is received: %s%s\n", name, appointmentsOf(p, before, e.Candidate, pe), guestsMissing(p, before, e.Candidate))

		return
	case e.NeedsNothing:
		fmt.Fprintf(w, "%s has no meeting that needs them: only guests, or meetings of their organisation, which any of its delegates may hold. There is nothing to explain of them alone.\n", name)

		return
	}

	fmt.Fprintf(w, "Why %s is not received\n\nWho they are to meet:\n", name)

	for _, m := range e.Meetings {
		fmt.Fprintf(w, "  %s\n", meetingLine(p, m, pe))
	}

	if len(p.Rooms) > 0 || opts.Rooms > 0 {
		fmt.Fprintln(w, "  (the rooms are not counted here)")
	}

	switch {
	case e.Alone || e.Cut:
	case slices.ContainsFunc(e.Meetings, func(m planning.MeetingTimes) bool { return longest(m.Together) < m.Length }):
		fmt.Fprintln(w, "\nEven with nobody else to receive, the hours written do not allow it.")
	case len(e.Meetings) > 1:
		fmt.Fprintln(w, "\nEven with nobody else to receive, no time was found for all of them together, though each may fit alone.")
	default:
		fmt.Fprintln(w, "\nEven with nobody else to receive, no time was found.")
	}

	if len(e.Ways) == 0 {
		if !e.Cut {
			fmt.Fprintln(w, "\nNothing was found that would be enough.")
		}

		return
	}

	switch {
	case len(e.Ways) > 1:
		fmt.Fprintln(w, "\nWhat would be enough, any one of these:")
	case e.Ways[0].Kind == planning.CallingBack && len(e.Ways[0].LeftOut) > 0:
		fmt.Fprintln(w, "\nNo single change was found that would be enough. Together, these would:")
	default:
		fmt.Fprintln(w, "\nWhat would be enough:")
	}

	var instead []string

	for i := range e.Ways {
		way := &e.Ways[i]

		if way.Kind == planning.InPlaceOf {
			instead = append(instead, p.Candidates[way.LeftOut[0]].Name)

			continue
		}

		fmt.Fprintf(w, "  - %s\n", wayLine(p, before, e, *way, pe))
	}

	switch len(instead) {
	case 0:
	case 1:
		fmt.Fprintf(w, "  - %s left out, and %s in their place\n", instead[0], name)
	default:
		fmt.Fprintf(w, "  - one of these left out, and %s in their place: %s\n", name, strings.Join(instead, ", "))
	}
}

// meetingLine says when a meeting could be held, and what is left of it.
func meetingLine(p *planning.Problem, m planning.MeetingTimes, pe period) string {
	var names []string

	for _, r := range m.Requests {
		names = append(names, metWith(p, r))
	}

	who := strings.Join(names, " or ")
	line := fmt.Sprintf("%s, %s: ", who, planning.Length(m.Length))

	switch {
	case len(m.Together) == 0:
		return line + "never there at the same time"
	case longest(m.Together) < m.Length:
		return line + "there at the same time " + timesText(pe, m.Together) + ", which is too short"
	case len(m.Full) > 0:
		full := make([]string, 0, len(m.Full))
		for _, h := range m.Full {
			full = append(full, fmt.Sprintf("%s holds %s already, the most written", p.Recruiters[h].Name, count(p.Recruiters[h].MaxMeetings, "meeting")))
		}

		return line + "there at the same time " + timesText(pe, m.Together) + ", but " + strings.Join(full, ", ")
	case len(m.Free) == 0:
		return line + "there at the same time " + timesText(pe, m.Together) + ", but never free for " + planning.Length(m.Length) + " in a row"
	default:
		return line + "there at the same time " + timesText(pe, m.Together) + ", and " + who + " still free " + timesText(pe, m.Free)
	}
}

// longest returns the longest of some times.
func longest(times []planning.Interval) time.Duration {
	var most time.Duration
	for _, iv := range times {
		most = max(most, iv.End-iv.Start)
	}

	return most
}

// guestsMissing names the guests that a candidate who is received does without.
func guestsMissing(p *planning.Problem, s *planning.Schedule, c int) string {
	var names []string

	for _, r := range s.Unscheduled {
		if req := p.Requests[r]; req.Candidate == c && req.Optional && req.Team == 0 {
			names = append(names, metWith(p, r))
		}
	}

	if len(names) == 0 {
		return ""
	}

	return ", without " + strings.Join(names, ", ") + ", invited as a guest"
}

// metWith names who a request is with.
func metWith(p *planning.Problem, r int) string {
	req := p.Requests[r]
	if req.PanelName != "" {
		return req.PanelName
	}

	names := []string{p.Recruiters[req.Recruiter].Name}
	for _, h := range req.With {
		names = append(names, p.Recruiters[h].Name)
	}

	return strings.Join(names, " + ")
}

// timesText lists times, the first ones when there are many.
func timesText(pe period, times []planning.Interval) string {
	const most = 4

	var parts []string

	for i, iv := range times {
		if i == most {
			parts = append(parts, fmt.Sprintf("and %d more", len(times)-most))

			break
		}

		parts = append(parts, pe.when(iv))
	}

	return strings.Join(parts, ", ")
}

// appointmentsOf lists the interviews of a candidate.
func appointmentsOf(p *planning.Problem, s *planning.Schedule, c int, pe period) string {
	var parts []string

	for _, iv := range s.Interviews {
		if iv.Candidate == c {
			parts = append(parts, pe.when(planning.Interval{Start: iv.Start, End: iv.End})+" with "+interviewRecruiters(p, iv))
		}
	}

	return strings.Join(parts, ", ")
}

// otherRoomText says who changes rooms and keeps their times.
func otherRoomText(p *planning.Problem, before *planning.Schedule, way planning.Way, pe period) string {
	out := make([]string, 0, len(way.Rehoused))
	for _, c := range way.Rehoused {
		out = append(out, fmt.Sprintf("%s, same time, another room: %s, instead of %s", p.Candidates[c].Name, appointmentsOf(p, way.Schedule, c, pe), appointmentsOf(p, before, c, pe)))
	}

	return strings.Join(out, "; ")
}

// thereText says who is there longer, and when.
func thereText(p *planning.Problem, name string, way planning.Way, pe period) string {
	there := make([]string, 0, len(way.There))

	for _, one := range way.There {
		who := name
		if one.Recruiter >= 0 {
			who = p.Recruiters[one.Recruiter].Name
		}

		there = append(there, fmt.Sprintf("%s there %s too", who, timesText(pe, one.Times)))
	}

	return strings.Join(there, ", and ")
}

// wayLine says what one change is, and when it has the candidate received.
func wayLine(p *planning.Problem, before *planning.Schedule, e *planning.Explanation, way planning.Way, pe period) string {
	name := p.Candidates[e.Candidate].Name
	then := name + " " + appointmentsOf(p, way.Schedule, e.Candidate, pe)

	if way.Kind != planning.CallingBack && len(way.Rehoused) > 0 {
		then += " (" + otherRoomText(p, before, way, pe) + ")"
	}

	switch way.Kind {
	case planning.PlaceLeft:
		return "nothing to change, there is a place: " + then
	case planning.CallingBack:
		moved := make([]string, 0, len(way.Called))
		for _, c := range way.Called {
			moved = append(moved, fmt.Sprintf("%s %s, instead of %s", p.Candidates[c].Name, appointmentsOf(p, way.Schedule, c, pe), appointmentsOf(p, before, c, pe)))
		}

		var changes []string

		if len(moved) > 0 {
			changes = append(changes, fmt.Sprintf("%s called back (%s)", count(len(moved), "candidate"), strings.Join(moved, "; ")))
		}

		if len(way.LeftOut) > 0 {
			out := make([]string, 0, len(way.LeftOut))
			for _, c := range way.LeftOut {
				out = append(out, p.Candidates[c].Name)
			}

			changes = append(changes, strings.Join(out, ", ")+" left out")
		}

		if len(way.Rehoused) > 0 {
			changes = append(changes, otherRoomText(p, before, way, pe))
		}

		return strings.Join(changes, ", and ") + ": " + then
	case planning.LongerDay:
		longer := "a longer day, " + timesText(pe, way.Times) + " too"
		if len(way.There) > 0 {
			longer += ", and " + thereText(p, name, way, pe)
		}

		return longer + ": " + then
	case planning.MoreHours:
		return thereText(p, name, way, pe) + ": " + then
	case planning.MoreMeetings:
		return fmt.Sprintf("%s holding more than %s: %s", p.Recruiters[way.Recruiter].Name, count(p.Recruiters[way.Recruiter].MaxMeetings, "meeting"), then)
	case planning.MorePerDay:
		who, most := name, p.Candidates[e.Candidate].MaxPerDay
		if way.Recruiter >= 0 {
			who, most = p.Recruiters[way.Recruiter].Name, p.Recruiters[way.Recruiter].MaxPerDay
		}

		return fmt.Sprintf("%s with more than %s in a day: %s", who, count(most, "interview"), then)
	case planning.MoreRooms:
		return "one more room: " + then
	case planning.LongerWait:
		return fmt.Sprintf("%s waiting longer than max-gap allows: %s", name, then)
	case planning.InPlaceOf:
	}

	return then
}
