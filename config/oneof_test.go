package config

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// twoTrains is a morning with two trains to the next town, written with
// the hours on the trains: each step of a train is a candidate that meets
// one train of the two, at the hours of that train, and the visit meets
// the town at the hours one of them gets there. (The README now writes the
// hour of a step on the step: see meettimes_test.go.)
const twoTrains = `
from: 2027-12-14
day: 08:00-19:00
max-gap: unlimited
objectives: [priorities, recruiter-span]

one-of:
  - [[Train of 09:20, In the next town from 10:20], [Train of 10:20, In the next town from 11:20]]

recruiters:
  Us:
    min-gap: 5m
  Train of 09:20:
    availability: 09:05-09:15, 09:20-10:15, 10:20-10:25
  Train of 10:20:
    availability: 10:05-10:15, 10:20-11:15, 11:20-11:25
  In the next town from 10:20:
    availability: 10:20-16:55
  In the next town from 11:20:
    availability: 11:20-16:55
  Market:
    availability: 11:00-18:00

candidates:
  On the platform:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 10m
    required: true
    availability: 09:05-09:15, 10:05-10:15
  The ride:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 55m
    required: true
    availability: 09:20-10:15, 10:20-11:15
  Off the train:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 5m
    required: true
    availability: 10:20-10:25, 11:20-11:25
  The market:
    meet: {Us: {}, In the next town from 10:20: {choice: there}, In the next town from 11:20: {choice: there}, Market: {}}
    together: true
    duration: 2h
`

// one-of is a choice made once for the whole schedule: the steps of the
// train and the visit of the town are all of the same train, whatever the
// seed, where each of them chose for itself. A schedule that takes the
// platform of one train and the ride of the other is refused with the
// key, and accepted without it.
func TestOneOfIsOneChoiceForTheWholeSchedule(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(twoTrains))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, []planning.Link{{Groups: [][]int{{1, 3}, {2, 4}}}}, p.Links)

	for seed := range uint64(6) {
		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Workers: 1, Iterations: 4000})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Len(t, s.Interviews, 4, "seed %d: the three steps and the visit", seed)

		var early, late bool

		for _, iv := range s.Interviews {
			early = early || slices.Contains(iv.Recruiters, 1) || slices.Contains(iv.Recruiters, 3)
			late = late || slices.Contains(iv.Recruiters, 2) || slices.Contains(iv.Recruiters, 4)
		}

		require.NotEqual(t, early, late, "seed %d: one train, and the town at its hours", seed)
	}

	// The platform of the first train, then the ride and the arrival of
	// the second: each step is where and when its train is.
	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 4000})
	require.NoError(t, err)

	mixed := *s
	mixed.Interviews = slices.Clone(s.Interviews)
	mixed.Unscheduled = nil

	at := func(h, m int) int { return h*60 + m }

	for i, iv := range mixed.Interviews {
		name, train := p.Candidates[iv.Candidate].Name, 2
		start := map[string]int{"On the platform": at(9, 5), "The ride": at(10, 20), "Off the train": at(11, 20), "The market": at(12, 0)}[name]

		if name == "On the platform" {
			train = 1
		}

		if name == "The market" {
			train = 4
		}

		mixed.Interviews[i] = interviewWith(p, iv.Candidate, train, start, int((iv.End-iv.Start)/time.Minute))
	}

	slices.SortFunc(mixed.Interviews, func(a, b planning.Interview) int { return int(a.Start - b.Start) })

	for r := range p.Requests {
		if !slices.ContainsFunc(mixed.Interviews, func(iv planning.Interview) bool { return slices.Contains(iv.Requests, r) }) {
			mixed.Unscheduled = append(mixed.Unscheduled, r)
		}
	}

	require.ErrorContains(t, planning.Check(p, o, &mixed), "both have interviews: the schedule meets")

	alone := *p
	alone.Links = nil
	require.NoError(t, planning.Check(&alone, o, &mixed), "each step for itself, without the key")
}

// interviewWith is the meeting of candidate c with the group and
// alternative recruiter alt, from the minute start for minutes.
func interviewWith(p *planning.Problem, c, alt, start, minutes int) planning.Interview {
	iv := planning.Interview{
		Candidate: c, Start: time.Duration(start) * time.Minute, End: time.Duration(start+minutes) * time.Minute,
	}

	for r := range p.Requests {
		if req := &p.Requests[r]; req.Candidate == c && (req.Choice == 0 || req.Recruiter == alt) {
			iv.Requests = append(iv.Requests, r)
			iv.Recruiters = append(iv.Recruiters, req.Recruiter)
		}
	}

	slices.Sort(iv.Recruiters)

	return iv
}

// What one-of takes, and what it refuses, with the line.
func TestOneOfIsReadAsItIsWritten(t *testing.T) {
	t.Parallel()

	const file = "recruiters: {A: , B: , C: , D: }\ncandidates:\n  X: {meet: [A]}\n"

	for text, want := range map[string]any{
		"one-of: [[A, B]]":             []planning.Link{{Groups: [][]int{{0}, {1}}}},
		"one-of: [[A, B], [C, D]]":     []planning.Link{{Groups: [][]int{{0}, {1}}}, {Groups: [][]int{{2}, {3}}}},
		"one-of: [[[A, C], [B, D]]]":   []planning.Link{{Groups: [][]int{{0, 2}, {1, 3}}}},
		"one-of: [[' a ', [B, D], C]]": "one-of: \"a\" is not a recruiter of the file",
		"one-of: [[A, [B, D], C]]":     []planning.Link{{Groups: [][]int{{0}, {1, 3}, {2}}}},
		"one-of: [A, B]":               "line 4: one-of is a list of choices: write - [Early train, Late train], each choice on its own line",
		"one-of: A":                    "line 4: one-of is a list of choices, each a list of recruiters of whom one is met",
		"one-of: [[A]]":                "line 4: one-of: a choice is between two recruiters, or groups of recruiters, or more",
		"one-of: [[A, []]]":            "line 4: one-of: a group of nobody",
		"one-of: [[A, ~]]":             "line 4: one-of: a recruiter, or a list of recruiters met together, is expected",
		"one-of: [[A, [B, [C]]]]":      "line 4: one-of: a recruiter, or a list of recruiters met together, is expected",
		"one-of: [[A, Nobody]]":        "one-of: \"Nobody\" is not a recruiter of the file",
		"one-of: [[A, B], [B, C]]":     "planning: B is named twice in the choices made once for the whole schedule (one-of): a recruiter is in one group, once",
		"one-of: [[A, [B, A]]]":        "planning: A is named twice in the choices made once for the whole schedule (one-of): a recruiter is in one group, once",
	} {
		f, err := Parse([]byte(file + text + "\n"))

		var p *planning.Problem

		if err == nil {
			var o planning.Options

			if p, o, err = f.Problem("", ""); err == nil {
				err = p.Validate(o)
			}
		}

		if msg, bad := want.(string); bad {
			require.ErrorContains(t, err, msg, text)

			continue
		}

		require.NoError(t, err, text)
		require.Equal(t, want, p.Links, text)
	}

	require.NotContains(t, strings.ToLower(file), "one-of")
}

// The prompts for an AI write the choice between two trains as the
// program reads it: the line they give, in a file with its recruiters, is
// one choice between two groups of two.
func TestThePromptsWriteOneOfAsItIsRead(t *testing.T) {
	t.Parallel()

	line := regexp.MustCompile("`(one-of: \\[{3}[^`]*\\]{3})`")
	space := regexp.MustCompile(`\s+`)

	for _, name := range []string{"en.md", "fr.md"} {
		raw, err := os.ReadFile(filepath.Join("..", "prompt", name))
		require.NoError(t, err)

		m := line.FindStringSubmatch(string(raw))
		require.NotNil(t, m, "%s: the line of one-of", name)

		snippet := space.ReplaceAllString(m[1], " ")
		names := strings.FieldsFunc(strings.TrimPrefix(snippet, "one-of: "), func(r rune) bool { return r == '[' || r == ']' || r == ',' })

		var file strings.Builder

		file.WriteString("recruiters:\n")

		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" {
				file.WriteString("  " + n + ":\n")
			}
		}

		f, err := Parse([]byte(file.String() + "candidates:\n  X: {meet: [" + strings.TrimSpace(names[0]) + "]}\n" + snippet + "\n"))
		require.NoError(t, err, "%s: %s", name, snippet)

		p, o, err := f.Problem("", "")
		require.NoError(t, err, name)
		require.NoError(t, p.Validate(o), name)
		require.Equal(t, []planning.Link{{Groups: [][]int{{0, 1}, {2, 3}}}}, p.Links, "%s: %s", name, snippet)
	}
}
