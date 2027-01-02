package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// wishesAsked counts the wishes of a schedule, granted or not: for each
// interview, the people there who prefer some hours.
func wishesAsked(p *planning.Problem, s *planning.Schedule) int {
	n := 0

	for _, iv := range s.Interviews {
		if p.Candidates[iv.Candidate].Prefers != nil {
			n++
		}

		for _, h := range iv.Recruiters {
			if p.Recruiters[h].Prefers != nil {
				n++
			}
		}
	}

	return n
}

// printWishes lists the people who have interviews at other hours than those
// they prefer, and which: those to have a word with. It says so when nothing was
// done for them, the objective not being there.
func printWishes(w io.Writer, p *planning.Problem, s *planning.Schedule, pe period) {
	recruiters, candidates := make([]wishesOf, len(p.Recruiters)), make([]wishesOf, len(p.Candidates))

	for _, iv := range s.Interviews {
		when := pe.when(planning.Interval{Start: iv.Start, End: iv.End})

		them, those := p.Unpreferred(iv)
		if them {
			candidates[iv.Candidate].add(when, interviewRecruiters(p, iv))
		}

		for _, h := range those {
			recruiters[h].add(when, p.Candidates[iv.Candidate].Name)
		}
	}

	title := "\nNot at the hours they prefer:\n"
	if !slices.ContainsFunc(s.Scores, func(sc planning.Score) bool { return sc.Objective == planning.MinUnpreferredHours }) {
		title = fmt.Sprintf("\nNot at the hours they prefer (%s is not among the objectives: nothing was done for it):\n", planning.MinUnpreferredHours)
	}

	line := func(name string, of wishesOf) {
		if len(of.times) > 0 {
			fmt.Fprintf(w, "%s  %s: %s\n", title, name, of)
			title = ""
		}
	}

	for h, of := range recruiters {
		line(p.Recruiters[h].Name, of)
	}

	for c, of := range candidates {
		line(p.Candidates[c].Name, of)
	}
}

// wishesOf are the interviews of somebody at hours they would rather not: when,
// and with whom, those of a sitting together.
type wishesOf struct {
	times []string
	with  [][]string
}

func (o *wishesOf) add(when, who string) {
	if n := len(o.times); n > 0 && o.times[n-1] == when {
		o.with[n-1] = append(o.with[n-1], who)

		return
	}

	o.times, o.with = append(o.times, when), append(o.with, []string{who})
}

func (o wishesOf) String() string {
	parts := make([]string, len(o.times))
	for i, when := range o.times {
		parts[i] = when + " with " + strings.Join(o.with[i], ", ")
	}

	return strings.Join(parts, "; ")
}
