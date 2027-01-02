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
		planning.MinRecruiterIdle, planning.MinRecruiterIdleSpread, planning.MinRecruiterIdleMax, planning.MinRecruiterCrumbs,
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

// historyLine is a history made again, shorter, as read by a program: a
// line of its own among those of the progress, told apart by its key (it
// has no scores).
type historyLine struct {
	Seconds float64        `json:"seconds"`
	History historyChanged `json:"history"`
}

// historyChanged is what changed: the lengths before and after, the moves
// the search of the worker had made and those it then expected to make in
// all — the search that shortens, a phase or a combination counting for
// itself.
type historyChanged struct {
	From     int  `json:"from"`
	To       int  `json:"to"`
	Made     int  `json:"made"`
	Expected int  `json:"expected"`
	Worker   int  `json:"worker"`
	Given    bool `json:"given,omitempty"` // the moves expected are those the search was given
}

// historyJSON returns the JSON line of a history made again.
func historyJSON(h planning.HistoryChange) (string, error) {
	data, err := json.Marshal(historyLine{
		Seconds: h.Elapsed.Seconds(),
		History: historyChanged{From: h.From, To: h.To, Made: h.Made, Expected: h.Expected, Worker: h.Worker, Given: h.Given},
	})
	if err != nil {
		return "", fmt.Errorf("the history could not be written as JSON: %w", err)
	}

	return string(data), nil
}

// historyText tells a history made again in a line: the length it had and
// its new one, whose search it is, and what made the search shorten it —
// the moves it was given, known from the start, or those it expects at
// the pace of the moves it made.
func historyText(h planning.HistoryChange) string {
	if h.Given {
		moves := "moves"
		if h.Expected == 1 {
			moves = "move"
		}

		return fmt.Sprintf("history %d -> %d moves (worker %d): %d %s given", h.From, h.To, h.Worker, h.Expected, moves)
	}

	return fmt.Sprintf("history %d -> %d moves (worker %d): %d moves made, some %d expected at that pace", h.From, h.To, h.Worker, h.Made, h.Expected)
}
