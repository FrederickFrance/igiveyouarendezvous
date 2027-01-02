package main

import (
	"cmp"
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

// This file is -away and -if-away: somebody does not come, and those who may
// stand in for them hold their appointments, at the times told.

// awayOptions is what the flags of an absence ask for.
type awayOptions struct {
	who     []string // who is away
	on      string   // "2026-11-03", "10:20-18:00" or both, or "" for the whole period
	what    bool     // -if-away: what each absence would do
	onGiven bool
}

// checkAway refuses flags that ask for nothing, and what an absence cannot give.
func (o *options) checkAway() error {
	a := &o.away

	switch {
	case a.onGiven && len(a.who) == 0:
		return errors.New("-away-on is when those of -away are away, which is not given: -away NAME")
	case len(a.who) == 0 && !a.what:
		return nil
	case len(a.who) > 0 && a.what:
		return errors.New("-if-away tells what each absence would do, and -away is one: choose one")
	}

	flag := "-away"
	if a.what {
		flag = "-if-away"
	}

	switch {
	case slices.ContainsFunc(a.who, func(name string) bool { return config.NormalizeName(name) == "" }):
		return errors.New("-away: who is away? a recruiter")
	case o.startPath == "":
		return errors.New(flag + " is about a schedule: give it with -start")
	case o.late.given || o.callBack.given || o.different > 0 || o.restPath != "":
		return errors.New(flag + " keeps the times told and plans nothing: neither -late, -call-back, -different nor -rest with it")
	case a.what && (o.outPath != "" || o.csvPath != "" || o.page.path != "" || o.ics.path != ""):
		return errors.New("-if-away only tells, and has no schedule to write")
	}

	return nil
}

// times reads when they are away, in the period; nil for all of it.
func (a awayOptions) times(pe period) ([]planning.Interval, error) {
	date, hours, both := strings.Cut(strings.TrimSpace(a.on), " ")
	if !both && strings.Contains(date, ":") {
		date, hours = "", date
	}

	day := 0

	switch {
	case !a.onGiven:
		return nil, nil
	case date == "" && hours == "":
		return nil, errors.New(`-away-on: when? "2026-11-03", "2026-11-03 10:20-18:00"`)
	case date != "":
		given, err := config.ParseDate(date)
		if err != nil {
			return nil, fmt.Errorf("-away-on: %w", err)
		}

		if day = slices.Index(pe.dates, given); day < 0 {
			return nil, fmt.Errorf("-away-on: %s is no day of the schedule", given)
		}
	case len(pe.dates) > 1:
		return nil, fmt.Errorf("-away-on: of which day? -away-on %q", pe.dates[0]+" "+hours)
	}

	span := planning.Interval{End: planning.DayLength}

	if hours != "" {
		var err error
		if span, err = config.ParseInterval(hours); err != nil {
			return nil, fmt.Errorf("-away-on: %w", err)
		}
	}

	shift := time.Duration(day) * planning.DayLength

	return []planning.Interval{{Start: span.Start + shift, End: span.End + shift}}, nil
}

// aboutStart returns what is asked of the schedule given: to set it again on
// the day itself, after a delay or an absence, or to explain it; nil when it is
// to plan.
func (o *options) aboutStart() func(ctx context.Context, stdout, stderr io.Writer, p *planning.Problem, opts planning.Options, pe period) error {
	switch {
	case o.late.given:
		return o.runLate
	case len(o.away.who) > 0 || o.away.what:
		return o.runAway
	case len(o.why) > 0:
		return o.runWhy
	}

	return nil
}

// runAway gives the appointments of those who are away to their stand-ins, and
// says who holds what.
func (o *options) runAway(_ context.Context, stdout, stderr io.Writer, p *planning.Problem, opts planning.Options, pe period) error {
	plan, err := o.readPlan(p)
	if err != nil {
		return err
	}

	planNotes(stderr, plan)

	if o.away.what {
		return printIfAway(stdout, p, opts, plan.Schedule)
	}

	a := planning.Absence{}
	if a.Times, err = o.away.times(pe); err != nil {
		return err
	}

	for _, text := range o.away.who {
		name := config.NormalizeName(text)

		h := slices.IndexFunc(p.Recruiters, func(r planning.Recruiter) bool { return r.Name == name })
		if h < 0 {
			return fmt.Errorf("-away: no recruiter is called %s", name)
		}

		if !slices.Contains(a.Recruiters, h) {
			a.Recruiters = append(a.Recruiters, h)
		}
	}

	day, err := planning.Replace(p, opts, plan.Schedule, a)
	if err != nil {
		return err
	}

	printAway(stdout, p, day, pe, a)

	if !day.Proven {
		fmt.Fprintln(stderr, "note: there are too many ways to share these appointments out to try them all: another might hold more")
	}

	if err := o.writeFiles(nil, day.Problem, day.Schedule, pe, stderr); err != nil {
		return err
	}

	if len(day.Out) > 0 {
		return errAlerts
	}

	return nil
}

// planNotes tells what the plan no longer says as it did.
func planNotes(w io.Writer, plan *config.Plan) {
	for _, gone := range plan.Dropped {
		fmt.Fprintln(w, "note: "+gone)
	}

	for _, gone := range plan.Rejected {
		fmt.Fprintf(w, "note: %s: %s\n", gone.Name, gone.Reason)
	}

	for _, told := range slices.Concat(plan.Rehoused, plan.StandIns) {
		fmt.Fprintln(w, "note: "+told)
	}
}

// printAway says who stands in, and which appointments nobody can hold.
func printAway(w io.Writer, p *planning.Problem, day *planning.Replaced, pe period, a planning.Absence) {
	names := make([]string, 0, len(a.Recruiters))
	for _, h := range a.Recruiters {
		names = append(names, p.Recruiters[h].Name)
	}

	when := ""
	if a.Times != nil {
		if when = " " + pe.when(a.Times[0]); a.Times[0].End-a.Times[0].Start == planning.DayLength {
			when = " " + pe.day(a.Times[0].Day()) // all day
		}
	}

	fmt.Fprintf(w, "Away%s: %s\n", when, strings.Join(names, ", "))

	if len(day.Given)+len(day.Without)+len(day.Out) == 0 {
		fmt.Fprintln(w, "\nNo appointment then: nothing changes.")

		return
	}

	line := func(iv planning.Interview, text string) {
		fmt.Fprintf(w, "  %s %s with %s%s\n", pe.when(planning.Interval{Start: iv.Start, End: iv.End}), p.Candidates[iv.Candidate].Name, interviewRecruiters(p, iv), text)
	}

	now := func(was planning.Interview) planning.Interview {
		k := slices.IndexFunc(day.Schedule.Interviews, func(iv planning.Interview) bool { return iv.Candidate == was.Candidate && iv.Start == was.Start })

		return day.Schedule.Interviews[k]
	}

	if len(day.Given) > 0 {
		fmt.Fprintln(w, "\nAt the times told, with a stand-in:")
	}

	for i, iv := range day.Given {
		places := make([]string, 0, len(day.By[i]))

		for _, sub := range day.By[i] {
			text := "in place of " + p.Recruiters[sub.Away].Name
			if len(iv.Recruiters) > 1 {
				text = p.Recruiters[sub.By].Name + " " + text
			}

			if _, those := p.Unpreferred(now(iv)); slices.Contains(those, sub.By) {
				text += ", at hours they would rather not"
			}

			places = append(places, text)
		}

		line(now(iv), ", "+strings.Join(places, ", "))
	}

	if len(day.Without) > 0 {
		fmt.Fprintln(w, "\nAt the times told, without them:")
	}

	for _, iv := range day.Without {
		line(now(iv), "")
	}

	if len(day.Out) > 0 {
		fmt.Fprintln(w, "\nNobody can hold, to call:")
	}

	for i, iv := range day.Out {
		line(iv, ": "+day.Why[i])
	}
}

// printIfAway says of each recruiter of the schedule what would happen to their
// appointments if they did not come: the ones who would leave the most
// candidates to call first.
func printIfAway(w io.Writer, p *planning.Problem, opts planning.Options, s *planning.Schedule) error {
	type absence struct {
		name     string
		out, all int
		by       []string
	}

	var rows []absence

	for h := range p.Recruiters {
		r := &p.Recruiters[h]

		day, err := planning.Replace(p, opts, s, planning.Absence{Recruiters: []int{h}})
		if err != nil {
			return err
		}

		row := absence{name: r.Name, out: len(day.Out), all: len(day.Given) + len(day.Without) + len(day.Out)}
		if row.all == 0 {
			continue
		}

		held := make([]int, len(p.Recruiters))
		for _, by := range day.By {
			held[by[0].By]++
		}

		for by, n := range held {
			if n > 0 {
				row.by = append(row.by, fmt.Sprintf("%s %d", p.Recruiters[by].Name, n))
			}
		}

		if n := len(day.Without); n > 0 {
			row.by = append(row.by, fmt.Sprintf("without them %d", n))
		}

		switch {
		case len(row.by) > 0:
		case len(r.StandIns) == 0:
			row.by = []string{"nobody stands in for them"}
		default:
			row.by = []string{"none of their stand-ins can, then"}
		}

		rows = append(rows, row)
	}

	slices.SortStableFunc(rows, func(a, b absence) int { return cmp.Compare(b.out, a.out) })

	width := 0
	for _, row := range rows {
		width = max(width, len([]rune(row.name)))
	}

	fmt.Fprintln(w, "If one of them did not come, appointments held all the same, at the times told:")

	for _, row := range rows {
		fmt.Fprintf(w, "  %s%s  %d of %d", row.name, strings.Repeat(" ", width-len([]rune(row.name))), row.all-row.out, row.all)

		if len(row.by) > 0 {
			fmt.Fprintf(w, "  (%s)", strings.Join(row.by, ", "))
		}

		fmt.Fprintln(w)
	}

	return nil
}
