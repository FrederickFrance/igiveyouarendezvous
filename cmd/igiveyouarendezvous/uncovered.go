package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// placesToCover counts the places of a schedule that somebody may be asked to
// take, and names the recruiters who have interviews and nobody to ask.
func placesToCover(p *planning.Problem, s *planning.Schedule) (n int, nobody []string) {
	for h := range p.Recruiters {
		k := len(p.ToCover(s, h))
		n += k

		r := &p.Recruiters[h]
		if k == 0 && len(r.StandIns) == 0 && slices.ContainsFunc(s.Interviews, func(iv planning.Interview) bool { return slices.Contains(iv.Recruiters, h) }) {
			nobody = append(nobody, r.Name)
		}
	}

	return n, nobody
}

// printUncovered lists the interviews where nobody could stand in for the
// recruiter, when the objective asks for the fewest.
func printUncovered(w io.Writer, p *planning.Problem, opts planning.Options, s *planning.Schedule, pe period) {
	if !slices.Contains(opts.Objectives, planning.MinUncovered) {
		return
	}

	bare, _ := p.Uncovered(opts, s) // searched with these options: valid

	of := make([]timesWith, len(p.Recruiters))

	for _, b := range bare {
		iv := s.Interviews[b.Interview]
		of[b.Recruiter].add(pe.when(planning.Interval{Start: iv.Start, End: iv.End}), p.Candidates[iv.Candidate].Name)
	}

	title := "\nNobody could stand in, should they not come:\n"

	for h := range of {
		if len(of[h].times) > 0 {
			fmt.Fprintf(w, "%s  %s: %s\n", title, p.Recruiters[h].Name, of[h])
			title = ""
		}
	}

	if _, nobody := placesToCover(p, s); len(nobody) > 0 {
		fmt.Fprintf(w, "\nNobody is written to stand in for them (stand-ins), and their interviews are not counted: %s\n", strings.Join(nobody, ", "))
	}
}
