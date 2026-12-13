package main

import (
	"fmt"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// isLoad tells whether obj is MinRecruiterLoad, which stands for one score
// per recruiter, the most loaded first, and is shown as one.
func isLoad(obj planning.Objective) bool {
	return obj == planning.MinRecruiterLoad
}

// loadText sums up the scores of MinRecruiterLoad: how many recruiters
// spend each time in interviews, the most loaded first, those who have no
// interview left out and the rest past the first few; "none" when nobody
// has any.
func loadText(run []planning.Score) string {
	var parts []string

	for i := 0; i < len(run) && run[i].Value > 0; {
		j := i
		for j < len(run) && run[j].Value == run[i].Value {
			j++
		}

		if len(parts) == fairShown {
			parts = append(parts, "…")

			break
		}

		parts = append(parts, fmt.Sprintf("%s: %d", hours(run[i].Value), j-i))
		i = j
	}

	if len(parts) == 0 {
		return "none"
	}

	return strings.Join(parts, ", ")
}

// loadMost returns the load of the most loaded recruiter, in minutes, from
// the scores of MinRecruiterLoad: the first of them.
func loadMost(run []planning.Score) int {
	return run[0].Value
}
