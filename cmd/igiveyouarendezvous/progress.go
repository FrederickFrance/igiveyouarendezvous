package main

import (
	"encoding/json"
	"fmt"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// progressLine is one improvement of the search, as read by a program: the
// demo draws the curve of each objective from it, and a script can follow a
// long run. The format is a JSON object per line, on the standard error
// output, next to the notes.
type progressLine struct {
	Seconds    float64         `json:"seconds"`
	Iterations int             `json:"iterations"`
	Scores     []progressScore `json:"scores"`
}

// progressScore is the value of one criterion. Label is what the text
// output shows, so a reader needs no table of its own; Unit tells how to
// read Value, and Direction which way is better.
type progressScore struct {
	Objective string `json:"objective"`
	Label     string `json:"label"`
	Value     int    `json:"value"`
	Unit      string `json:"unit"`      // "count", "minutes" or "percent"
	Direction string `json:"direction"` // "max" or "min"
	Proven    bool   `json:"proven"`
	Priority  int    `json:"priority,omitempty"`
	DaysLeft  int    `json:"daysLeft,omitempty"`
}

// progressJSON returns the JSON line of a progress report.
func progressJSON(pr planning.Progress) (string, error) {
	line := progressLine{
		Seconds:    pr.Elapsed.Seconds(),
		Iterations: pr.Iterations,
		Scores:     make([]progressScore, 0, len(pr.Scores)),
	}

	for i := 0; i < len(pr.Scores); i++ {
		sc := pr.Scores[i]

		// The shares of a share objective are one curve, of the least share
		// some candidate, or recruiter, gets, in percent: one curve per
		// share, dozens in a forum, would bury the others.
		if isShare(sc.Objective) {
			j := fairRun(pr.Scores, i)
			held, asked := fairLeast(pr.Scores[i:j])
			line.Scores = append(line.Scores, progressScore{
				Objective: sc.Objective.String(),
				Label:     label(sc),
				Value:     100 * held / asked,
				Unit:      "percent",
				Direction: "max",
				Proven:    fairProven(pr.Scores[i:j]),
			})
			i = j - 1

			continue
		}

		// The regrets are one curve too: the highest.
		if isRegret(sc.Objective) {
			j := fairRun(pr.Scores, i)
			line.Scores = append(line.Scores, progressScore{
				Objective: sc.Objective.String(),
				Label:     label(sc),
				Value:     regretMost(pr.Scores[i:j]),
				Unit:      scoreUnit(sc.Objective),
				Direction: scoreDirection(sc.Objective),
				Proven:    fairProven(pr.Scores[i:j]),
			})
			i = j - 1

			continue
		}

		// The loads of the recruiters are one curve too: that of the most
		// loaded, in minutes.
		if isLoad(sc.Objective) {
			j := fairRun(pr.Scores, i)
			line.Scores = append(line.Scores, progressScore{
				Objective: sc.Objective.String(),
				Label:     label(sc),
				Value:     loadMost(pr.Scores[i:j]),
				Unit:      scoreUnit(sc.Objective),
				Direction: scoreDirection(sc.Objective),
				Proven:    fairProven(pr.Scores[i:j]),
			})
			i = j - 1

			continue
		}

		line.Scores = append(line.Scores, progressScore{
			Objective: sc.Objective.String(),
			Label:     label(sc),
			Value:     sc.Value,
			Unit:      scoreUnit(sc.Objective),
			Direction: scoreDirection(sc.Objective),
			Proven:    sc.Proven,
			Priority:  sc.Priority,
			DaysLeft:  sc.DaysLeft,
		})
	}

	text, err := json.Marshal(line)
	if err != nil {
		return "", fmt.Errorf("the progress could not be written as JSON: %w", err)
	}

	return string(text), nil
}

// scoreUnit tells what the value of an objective counts.
func scoreUnit(obj planning.Objective) string {
	switch obj {
	case planning.MinRecruiterSpan, planning.MinCandidateWait, planning.MinEndTimes, planning.MinRecruiterLoad,
		planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax,
		planning.MinDayEnds, planning.MinCandidateDayEnds, planning.MinCandidateStays, planning.MinSpan, planning.MaxGuestTime:
		return "minutes"
	default:
		return "count"
	}
}

// scoreDirection tells which way is better for an objective.
func scoreDirection(obj planning.Objective) string {
	if obj.Maximised() {
		return "max"
	}

	return "min"
}
