package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// callBack is the flag -call-back: how many candidates, already told their
// appointments, may be called back. "2" plans with two at most; "0-3" tells
// what nobody, one, two and three calls bring.
type callBack struct {
	given bool
	list  bool // "0-3": one schedule for each
	most  int
}

// parseCallBack reads the value of -call-back.
func parseCallBack(text string) (callBack, error) {
	if text == "" {
		return callBack{}, nil
	}

	from, to, list := strings.Cut(text, "-")
	if !list {
		to = from
	}

	most, err := strconv.Atoi(to)
	if err != nil || most < 0 || list && from != "0" {
		return callBack{}, fmt.Errorf(`-call-back: %q is how many candidates at most, such as 2, or what each call brings, from nobody, such as 0-3`, text)
	}

	return callBack{given: true, list: list, most: most}, nil
}

// checkCallBack refuses what -call-back cannot do.
func (o *options) checkCallBack() error {
	switch {
	case !o.callBack.given:
		return nil
	case o.startPath == "":
		return errors.New("-call-back counts the candidates of the -start schedule who were told their appointments: give one")
	case o.callBack.list && (o.csvPath != "" || o.page.path != "" || o.ics.path != "" || o.restPath != ""):
		return errors.New("-call-back 0-N writes the plans only (-out): choose one, then make its table, its page, its calendars or the rest from it, with -start")
	}

	return nil
}

// planOf returns the file of the plan that calls back n candidates:
// plan.yaml, plan-2.yaml for two.
func planOf(path string, n int) string {
	ext := filepath.Ext(path)

	return strings.TrimSuffix(path, ext) + "-" + strconv.Itoa(n) + ext
}

// runCallBacks prints what each call back brings, and writes the plan of
// each with -out.
func (o *options) runCallBacks(ctx context.Context, w io.Writer, p *planning.Problem, opts planning.Options, so planning.SearchOptions, pe period, told *config.Written) error {
	opts.Previous = told.Schedule // what people were told, those who are gone included

	backs, err := planning.CallBacks(ctx, p, opts, so, o.callBack.most)
	if err != nil {
		return err
	}

	for i, b := range backs {
		if i > 0 {
			fmt.Fprintln(w)
		}

		printCallBack(w, p, told, b, pe)

		if o.outPath == "" {
			continue
		}

		path := planOf(o.outPath, len(b.Called))
		if err := o.files.write(path, func(w io.Writer) error {
			return config.WritePlan(w, p, b.Schedule, o.from, o.to, config.FormatOf(path))
		}); err != nil {
			return err
		}

		fmt.Fprintf(w, "  the plan: %s\n", path)
	}

	if last := backs[len(backs)-1]; len(last.Called) < len(backs[0].Called)+o.callBack.most {
		fmt.Fprintln(w, "\nNothing better was found for more calls.")
	}

	if o.outPath == "" {
		fmt.Fprintln(w, "\nTo keep one of them, give -out plan.yaml: one plan is written for each.")
	}

	return nil
}

// printCallBack prints one schedule of the list: whom it calls back, what
// it reaches, and what changes for whom.
func printCallBack(w io.Writer, p *planning.Problem, before *config.Written, b planning.CallBack, pe period) {
	switch n := len(b.Called); n {
	case 0:
		fmt.Fprintln(w, "Nobody called back")
	default:
		fmt.Fprintf(w, "%s called back\n", count(n, "candidate"))
	}

	fmt.Fprintf(w, "  %s\n", progressText(b.Schedule.Scores))
	printCalled(w, p, before, b.Schedule, b.Called, pe)
}

// printCalled prints the appointments that change from those told to s:
// those of the candidates called back, the new ones, those in another room,
// and the recruiters whose day is no longer the same.
func printCalled(w io.Writer, p *planning.Problem, told *config.Written, s *planning.Schedule, back []int, pe period) {
	text := func(sched *planning.Schedule, c int) string {
		var parts []string

		for _, iv := range sched.Interviews {
			if iv.Candidate != c {
				continue
			}

			names := make([]string, len(iv.Recruiters))
			for i, h := range iv.Recruiters {
				names[i] = told.Recruiters[h]
			}

			part := pe.when(planning.Interval{Start: iv.Start, End: iv.End}) + " with " + strings.Join(names, " + ")
			if iv.Room > 0 {
				part += ", in " + told.Rooms[iv.Room-1]
			}

			parts = append(parts, part)
		}

		if len(parts) == 0 {
			return "nothing"
		}

		return strings.Join(parts, ", ")
	}

	for _, c := range back {
		fmt.Fprintf(w, "    %s: %s, instead of %s\n", p.Candidates[c].Name, text(s, c), text(told.Schedule, c))
	}

	for c := range p.Candidates {
		had := slices.ContainsFunc(told.Schedule.Interviews, func(iv planning.Interview) bool { return iv.Candidate == c })
		has := slices.ContainsFunc(s.Interviews, func(iv planning.Interview) bool { return iv.Candidate == c })

		if has && !had {
			fmt.Fprintf(w, "    %s, new: %s\n", p.Candidates[c].Name, text(s, c))
		}
	}

	for _, line := range otherRooms(told, s, back) {
		fmt.Fprintf(w, "    %s\n", line)
	}

	if names := changedDays(told, s); len(names) > 0 {
		fmt.Fprintf(w, "    to tell too, their day changes: %s\n", strings.Join(names, ", "))
	}
}

// otherRooms tells which candidates, not called back, keep their
// appointments in another room (see planning.Problem.Rooms).
func otherRooms(told *config.Written, s *planning.Schedule, back []int) []string {
	var lines []string

	for _, was := range told.Schedule.Interviews {
		if was.Room == 0 || slices.Contains(back, was.Candidate) {
			continue
		}

		for _, iv := range s.Interviews {
			if iv.Candidate == was.Candidate && iv.Start == was.Start && iv.Room > 0 && iv.Room != was.Room {
				lines = append(lines, fmt.Sprintf("%s, same time, another room: %s, instead of %s",
					told.Candidates[iv.Candidate], told.Rooms[iv.Room-1], told.Rooms[was.Room-1]))
			}
		}
	}

	return lines
}

// changedDays returns the names of the recruiters whose interviews are not
// those they were told: somebody moved, came or withdrew. The recruiters
// who are gone too are named, those who were to meet them having to know.
func changedDays(told *config.Written, s *planning.Schedule) []string {
	days := func(sched *planning.Schedule, h int) []string {
		var out []string

		for _, iv := range sched.Interviews {
			if slices.Contains(iv.Recruiters, h) {
				out = append(out, fmt.Sprint(iv.Candidate, iv.Start, iv.End))
			}
		}

		slices.Sort(out)

		return out
	}

	var names []string

	for h, name := range told.Recruiters {
		if !slices.Equal(days(told.Schedule, h), days(s, h)) {
			names = append(names, name)
		}
	}

	return names
}
