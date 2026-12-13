package main

import (
	"fmt"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// isShare tells whether obj stands for one score per share: MaxFairShare
// and MaxRecruiterFairShare.
func isShare(obj planning.Objective) bool {
	return obj == planning.MaxFairShare || obj == planning.MaxRecruiterFairShare
}

// fairRun returns the end of the run of scores of the objective that starts
// at i: a share objective stands for one score per share a candidate, or a
// recruiter, may get, which may be dozens in a forum, and MinRecruiterLoad
// for one per recruiter; each is shown as one.
func fairRun(scores []planning.Score, i int) int {
	j := i
	for j < len(scores) && scores[j].Objective == scores[i].Objective {
		j++
	}

	return j
}

// fairShown is how many shares fairText writes out at most: a forum may
// leave its candidates at dozens of different shares, and the least are
// what the objective is about.
const fairShown = 3

// fairText sums up the scores of a share objective: how many candidates,
// or recruiters, got each share, the least first, those nobody got left out
// and the rest past the first few, then how many got all they asked for, or
// all that was asked of them.
func fairText(p *planning.Problem, run []planning.Score) string {
	whole := p.Sharing(run[0].Objective)

	var parts []string

	for _, sc := range run {
		if sc.Value == 0 {
			continue
		}

		whole -= sc.Value

		switch {
		case len(parts) < fairShown:
			parts = append(parts, fmt.Sprintf("%s: %d", shareText(sc.Held, sc.Asked), sc.Value))
		case len(parts) == fairShown:
			parts = append(parts, "…")
		}
	}

	return strings.Join(append(parts, fmt.Sprintf("all: %d", whole)), ", ")
}

// shareText writes a share: "none", or held/asked.
func shareText(held, asked int) string {
	if held == 0 {
		return "none"
	}

	return fmt.Sprintf("%d/%d", held, asked)
}

// fairLeast returns the least share some candidate, or recruiter, got,
// from the scores of a share objective: 1/1 when everybody got all of
// theirs.
func fairLeast(run []planning.Score) (held, asked int) {
	for _, sc := range run {
		if sc.Value > 0 {
			return sc.Held, sc.Asked
		}
	}

	return 1, 1
}

// fairProven tells whether every score of the run is proven.
func fairProven(run []planning.Score) bool {
	for _, sc := range run {
		if !sc.Proven {
			return false
		}
	}

	return true
}
