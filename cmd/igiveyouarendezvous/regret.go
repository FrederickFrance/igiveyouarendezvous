package main

import (
	"fmt"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// isRegret tells whether obj is MinRegret, which stands for one score per
// regret, the highest first, and is shown as one.
func isRegret(obj planning.Objective) bool {
	return obj == planning.MinRegret
}

// regretText sums up the scores of MinRegret: how many candidates have
// each regret, the highest first, those nobody has left out and the rest
// past the first few; "none" when every candidate has their best.
func regretText(run []planning.Score) string {
	var parts []string

	for _, sc := range run {
		if sc.Value == 0 {
			continue
		}

		if len(parts) == fairShown {
			parts = append(parts, "…")

			break
		}

		parts = append(parts, fmt.Sprintf("%d above their best: %d", sc.Regret, sc.Value))
	}

	if len(parts) == 0 {
		return "none"
	}

	return strings.Join(parts, ", ")
}

// regretMost returns the highest regret some candidate has, from the
// scores of MinRegret: 0 when each has their best.
func regretMost(run []planning.Score) int {
	for _, sc := range run {
		if sc.Value > 0 {
			return sc.Regret
		}
	}

	return 0
}
