package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file is -different: several schedules as good, and really different,
// side by side, for somebody to choose one.

// mostDifferent is the most schedules -different makes: nobody compares
// more, and they would not fit side by side.
const mostDifferent = 6

// checkDifferent refuses what -different cannot do.
func (o *options) checkDifferent() error {
	switch {
	case !o.set["different"]:
		return nil
	case o.different < 2 || o.different > mostDifferent:
		return fmt.Errorf("-different: from 2 schedules to %d", mostDifferent)
	case o.callBack.given || o.late.given:
		return errors.New("-different makes schedules to choose from, before they are announced: neither -call-back nor -late with it")
	case o.csvPath != "" || o.page.path != "" || o.ics.path != "" || o.restPath != "":
		return errors.New("-different writes the plans only (-out): choose one, then make its table, its page, its calendars or the rest from it, with -start")
	}

	return nil
}

// runDifferent prints the schedules side by side, and writes the plan of
// each with -out.
func (o *options) runDifferent(ctx context.Context, w io.Writer, p *planning.Problem, opts planning.Options, so planning.SearchOptions, pe period) error {
	list, err := planning.Differents(ctx, p, opts, so, o.different)
	if err != nil {
		return err
	}

	printDifferent(w, p, list, pe)

	if len(list) < o.different {
		fmt.Fprintln(w, "\nIn the time given, no other one was found that serves as well and is really different.")
	}

	if o.outPath == "" {
		fmt.Fprintln(w, "\nTo keep one of them, give -out plan.yaml: one plan is written for each.")

		return nil
	}

	fmt.Fprintln(w)

	for k, d := range list {
		path := planOf(o.outPath, k+1)
		if err := o.files.write(path, func(w io.Writer) error {
			return config.WritePlan(w, p, d.Schedule, o.from, o.to, config.FormatOf(path))
		}); err != nil {
			return err
		}

		fmt.Fprintf(w, "Schedule %d: %s\n", k+1, path)
	}

	// A plan that an earlier run wrote is none of these.
	for k := len(list) + 1; k <= mostDifferent; k++ {
		if path := planOf(o.outPath, k); o.exists(path) {
			fmt.Fprintf(w, "warning: %s is of another run\n", path)
		}
	}

	return nil
}

// exists tells whether a file is there.
func (o *options) exists(path string) bool {
	_, err := o.files.read(path)

	return err == nil
}

// printDifferent prints when each candidate is received in each schedule,
// then what each reaches on the objectives.
func printDifferent(w io.Writer, p *planning.Problem, list []planning.Different, pe period) {
	tw := tabwriter.NewWriter(w, 0, 0, 3, ' ', 0)

	head := func(title string) {
		fmt.Fprint(tw, title)

		for k := range list {
			fmt.Fprintf(tw, "\tSchedule %d", k+1)
		}

		fmt.Fprintln(tw)
	}

	head("Candidate")

	for c := range p.Candidates {
		cand := &p.Candidates[c]

		cells := make([]string, len(list))
		for k, d := range list {
			cells[k] = timesOf(d.Schedule, c, pe)
		}

		if slices.ContainsFunc(cells, func(s string) bool { return s != "-" }) {
			fmt.Fprintf(tw, "%s\t%s\n", cand.Name, strings.Join(cells, "\t"))
		}
	}

	fmt.Fprintln(tw)
	head("Objective")

	lines := make([][]scoreLine, len(list))
	for k, d := range list {
		lines[k] = scoreLines(p, d.Schedule, pe)
	}

	for i, line := range lines[0] { // the same objectives in all
		fmt.Fprint(tw, line.label)

		for k := range lines {
			fmt.Fprint(tw, "\t"+lines[k][i].text)
		}

		fmt.Fprintln(tw)
	}

	_ = tw.Flush()

	for k, d := range list {
		if k == 0 {
			continue
		}

		than := "schedule 1"
		if k > 1 {
			than = "those before"
		}

		fmt.Fprintf(w, "\nSchedule %d receives %s of %d at none of the times of %s.", k+1,
			count(len(d.Elsewhere), "candidate"), receivedIn(p, d.Schedule), than)
	}

	if len(list) > 1 {
		fmt.Fprintln(w)
	}
}

// timesOf is when a schedule receives a candidate: from the start of their
// first interview to the end of the last of each day, or "-".
func timesOf(s *planning.Schedule, c int, pe period) string {
	var days []planning.Interval

	for _, iv := range s.Interviews {
		if iv.Candidate != c {
			continue
		}

		at := planning.Interval{Start: iv.Start, End: iv.End}

		if i := slices.IndexFunc(days, func(d planning.Interval) bool { return d.Day() == at.Day() }); i >= 0 {
			days[i] = planning.Interval{Start: min(days[i].Start, at.Start), End: max(days[i].End, at.End)}
		} else {
			days = append(days, at)
		}
	}

	if len(days) == 0 {
		return "-"
	}

	out := make([]string, len(days))
	for i, d := range days {
		out[i] = pe.when(d)
	}

	return strings.Join(out, ", ")
}

func receivedIn(p *planning.Problem, s *planning.Schedule) int {
	n := 0

	for c := range p.Candidates {
		if slices.ContainsFunc(s.Interviews, func(iv planning.Interview) bool { return iv.Candidate == c }) {
			n++
		}
	}

	return n
}
