package main

import (
	"fmt"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// fairRun returns the end of the run of MaxFairShare scores that starts at
// i: the objective stands for one score per share a candidate may get,
// which may be dozens in a forum, and is shown as one.
func fairRun(scores []planning.Score, i int) int {
	j := i
	for j < len(scores) && scores[j].Objective == planning.MaxFairShare {
		j++
	}

	return j
}

// fairShown is how many shares fairText writes out at most: a forum may
// leave its candidates at dozens of different shares, and the least are
// what the objective is about.
const fairShown = 3

// fairText sums up the scores of MaxFairShare: how many candidates got
// each share, the least first, those nobody got left out and the rest
// past the first few, then how many got all they asked for.
func fairText(p *planning.Problem, run []planning.Score) string {
	asking := map[int]bool{}
	for i := range p.Requests {
		asking[p.Requests[i].Candidate] = true
	}

	whole := len(asking)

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

// fairLeast returns the least share some candidate got, from the scores
// of MaxFairShare: 1/1 when everybody got all they asked for.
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
