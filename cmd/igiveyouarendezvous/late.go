package main

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file is -late: on the day itself, the interviews run late, and the
// rest of the day waits as little as it can.

// lateOptions is what the flags of a delay ask for.
type lateOptions struct {
	text  string // how late, as written
	by    time.Duration
	given bool
	who   string // a recruiter or a candidate, "" for everybody
	named bool
	now   string // "10:20", "2026-11-03 10:20", or "" for the clock of the computer
}

// checkLate refuses flags that ask for nothing, and what a late day cannot give.
func (o *options) checkLate() error {
	l := &o.late

	var err error
	if l.by, err = config.ParseDuration(l.text); l.given && err != nil {
		return fmt.Errorf("-late: %w", err)
	}

	switch {
	case !l.given && (l.named || l.now != ""):
		return errors.New("-late-for and -now are of the delay of -late, which is not given: -late 20m")
	case !l.given:
		return nil
	case l.by <= 0:
		return errors.New("-late: how late? -late 20m")
	case l.named && config.NormalizeName(l.who) == "":
		return errors.New("-late-for: who is late? a recruiter or a candidate")
	case o.startPath == "":
		return errors.New("-late sets the day of a schedule again: give it with -start")
	case o.callBack.given || o.restPath != "":
		return errors.New("-late keeps the order of the day and plans nothing: neither -call-back nor -rest with it")
	}

	return nil
}

// at reads the time it is, in the period; the clock of the computer when it
// is not given.
func (l lateOptions) at(pe period, clock time.Time) (time.Duration, error) {
	date, hour := "", strings.TrimSpace(l.now)

	switch {
	case hour == "" && len(pe.dates) > 0:
		date, hour = clock.Format(time.DateOnly), clock.Format("15:04")
	case hour == "":
		return clock.Sub(time.Date(clock.Year(), clock.Month(), clock.Day(), 0, 0, 0, 0, clock.Location())).Truncate(time.Minute), nil
	default:
		if before, after, ok := strings.Cut(hour, " "); ok {
			date, hour = before, after
		}
	}

	t, err := config.ParseClock(hour)
	if err != nil {
		return 0, fmt.Errorf("-now: %w", err)
	}

	d := 0

	switch {
	case date != "":
		if d = slices.Index(pe.dates, date); d < 0 && l.now == "" {
			return 0, fmt.Errorf("today, %s, is no day of the schedule: say when it is with -now", date)
		} else if d < 0 {
			return 0, fmt.Errorf("-now: %s is no day of the schedule", date)
		}
	case len(pe.dates) > 1:
		return 0, fmt.Errorf("-now: of which day? -now %q", pe.dates[0]+" "+hour)
	}

	return time.Duration(d)*planning.DayLength + t, nil
}

// runLate sets the day again and says who is to be told.
func (o *options) runLate(stdout, stderr io.Writer, p *planning.Problem, opts planning.Options, pe period) error {
	plan, err := o.readPlan(p)
	if err != nil {
		return err
	}

	late := planning.Late{By: o.late.by, Recruiter: -1, Candidate: -1}

	if late.Now, err = o.late.at(pe, time.Now()); err != nil {
		return err
	}

	if o.late.named {
		v, err := viewOf(p, o.late.who)
		if err != nil {
			return fmt.Errorf("-late-for: nobody is called %s, neither a recruiter nor a candidate", config.NormalizeName(o.late.who))
		}

		if late.Recruiter = v.recruiter; v.recruiter < 0 {
			late.Candidate = v.candidate
		}
	}

	for _, gone := range plan.Dropped {
		fmt.Fprintln(stderr, "note: "+gone)
	}

	for _, gone := range plan.Rejected {
		fmt.Fprintf(stderr, "note: %s: %s\n", gone.Name, gone.Reason)
	}

	for _, gone := range plan.Rehoused {
		fmt.Fprintln(stderr, "note: "+gone)
	}

	day, err := planning.Postpone(p, opts, plan.Schedule, late)
	if err != nil {
		return err
	}

	printLate(stdout, p, day, pe, late)

	if err := o.writeFiles(nil, p, day.Schedule, pe, stderr); err != nil {
		return err
	}

	if len(day.Out) > 0 {
		return errAlerts
	}

	return nil
}

// printLate says who has a new time, and who has none.
func printLate(w io.Writer, p *planning.Problem, day *planning.Postponed, pe period, late planning.Late) {
	who := "Everybody"

	switch {
	case late.Recruiter >= 0:
		who = p.Recruiters[late.Recruiter].Name
	case late.Candidate >= 0:
		who = p.Candidates[late.Candidate].Name
	}

	now := planning.Clock(late.Now)
	if day := pe.day(int(late.Now / planning.DayLength)); day != "" {
		now = day + " " + now
	}

	fmt.Fprintf(w, "%s: %s late at %s\n", who, config.Duration(late.By), now)

	if len(day.Moved) == 0 && len(day.Out) == 0 {
		fmt.Fprintln(w, "\nNobody to tell: the waits of the day take it in.")

		return
	}

	if day.After >= 0 {
		fmt.Fprintf(w, "\n%s goes after %s, who is received in the meantime.\n", who, p.Candidates[day.After].Name)
	}

	if len(day.Moved) > 0 {
		fmt.Fprintln(w, "\nTo tell:")
	}

	for i, iv := range day.Moved {
		fmt.Fprintf(w, "  %s with %s: %s, instead of %s\n", p.Candidates[iv.Candidate].Name, interviewRecruiters(p, iv),
			day.To[i], planning.Interval{Start: iv.Start, End: iv.End})
	}

	if len(day.Out) > 0 {
		fmt.Fprintln(w, "\nNo longer fits in the day:")
	}

	for i, iv := range day.Out {
		fmt.Fprintf(w, "  %s with %s, told %s: %s\n", p.Candidates[iv.Candidate].Name, interviewRecruiters(p, iv), planning.Interval{Start: iv.Start, End: iv.End}, day.Why[i])
	}

	if len(day.Moved) == 0 || len(day.Out) > 0 {
		return
	}

	last := slices.MaxFunc(day.Moved, func(a, b planning.Interview) int { return cmp.Compare(a.Start, b.Start) })

	moved := func(iv planning.Interview) bool {
		for i, was := range day.Moved {
			if was.Candidate == iv.Candidate && day.To[i].Start == iv.Start {
				return true
			}
		}

		return false
	}

	if slices.ContainsFunc(day.Schedule.Interviews, func(iv planning.Interview) bool {
		return iv.Start > last.Start && dayOf(iv) == dayOf(last) && !moved(iv)
	}) {
		fmt.Fprintf(w, "\nThe appointments told after %s stay as they are.\n", planning.Clock(last.Start))
	}
}
