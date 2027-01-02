package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The program tells when a search makes its history again, shorter, for a
// profile that has a share of the moves: a line with the progress as it
// comes, in words with -progress and as an object of its own with
// -progress-json, and a line under the table of the moves with -moves,
// whatever else is asked with it. The default profile has a share; without
// one, nothing is told.
func TestTheProgramTellsAHistoryMadeAgain(t *testing.T) {
	t.Parallel()

	short := filepath.Join(t.TempDir(), "short.yaml")
	require.NoError(t, os.WriteFile(short, []byte("history-share: 0.0001\n"), 0o600))

	problem := filepath.Join("..", "..", "example", "colloquium.yaml")
	told := regexp.MustCompile(`history 1000 -> 100 moves \(worker 0\): \d+ moves made, some \d+ expected at that pace`)

	// A pause of the candidates that makes the grid finer: two searches,
	// the coarser grid then the finer one, and each tells.
	grids := filepath.Join(t.TempDir(), "grids.yaml")
	require.NoError(t, os.WriteFile(grids, []byte(`day: 09:00-17:00
duration: 30m
max-gap: unlimited
min-gap: 2m
objectives: [meetings, earliest]
recruiters: {R1: , R2: , R3: , R4: }
candidates:
  C00: {meet: [R1, R3, R4]}
  C01: {meet: [R2, R4, R1]}
  C02: {meet: [R1, R2, R3]}
  C03: {meet: [R2, R3, R4]}
  C04: {meet: [R1, R3, R2]}
  C05: {meet: [R2, R4, R3]}
  C06: {meet: [R1, R4, R3]}
  C07: {meet: [R2, R1, R4]}
  C08: {meet: [R1, R3, R4]}
  C09: {meet: [R2, R4, R3]}
`), 0o600))

	searchOf := func(file, limit string, args ...string) string {
		var errs bytes.Buffer

		args = append([]string{"-workers", "1", "-timeout", limit, "-patience", "0", "-seed", "1"}, args...)
		require.NoError(t, run(t.Context(), append(args, file), nil, &bytes.Buffer{}, &errs))

		return errs.String()
	}

	search := func(limit string, args ...string) string { return searchOf(problem, limit, args...) }

	// One second was not enough for twenty moves on a slow machine with the race
	// detector: the search ended without telling anything.
	const limit = "3s"

	// under returns the lines that come after the table of the moves.
	under := func(out string) []string {
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		head := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "move ") && strings.Contains(l, "tried") })
		require.GreaterOrEqual(t, head, 0, out)

		rows := head + 1
		for rows < len(lines) && len(strings.Fields(lines[rows])) == 6 && !strings.HasPrefix(lines[rows], "history") {
			rows++
		}

		return lines[rows:]
	}

	// In words, with its time, among the lines of the progress: a
	// twentieth of two seconds in, a tenth of a second at least.
	words := search("2s", "-progress", "-move-profile-file", short)
	at := regexp.MustCompile(`(?m)^ +(\d+\.\d) s  `+told.String()+`$`).FindAllStringSubmatch(words, -1)
	require.Len(t, at, 1, "one search, told once: %s", words)

	seconds, err := strconv.ParseFloat(at[0][1], 64)
	require.NoError(t, err)
	require.Positive(t, seconds, "the time of the line is that of the search")
	require.Less(t, seconds, 4.0)

	// As an object of its own: it has no scores, and the reports of the
	// progress have no history.
	objects := func(out string) (histories, reports int) {
		for line := range strings.Lines(out) {
			if !strings.HasPrefix(line, "{") {
				continue
			}

			var fields map[string]json.RawMessage
			require.NoError(t, json.Unmarshal([]byte(line), &fields), line)

			if _, ok := fields["history"]; !ok {
				require.Contains(t, fields, "scores", line)

				reports++

				continue
			}

			require.NotContains(t, fields, "scores", line)

			var h historyLine
			require.NoError(t, json.Unmarshal([]byte(line), &h), line)
			require.Equal(t, 1000, h.History.From, line)
			require.Equal(t, 100, h.History.To, line)
			require.GreaterOrEqual(t, h.History.Made, 20, line) // twenty moves at least: all of them on a slow machine
			require.False(t, h.History.Given, line)
			require.NotContains(t, line, "given", "no key that says nothing")
			require.GreaterOrEqual(t, h.History.Expected, h.History.Made, line)
			require.Zero(t, h.History.Worker, line)
			require.Positive(t, h.Seconds, line)

			histories++
		}

		return histories, reports
	}

	histories, reports := objects(search(limit, "-progress-json", "-move-profile-file", short))
	require.Equal(t, 1, histories)
	require.Positive(t, reports)

	// Under the table of the moves, without the time, and nothing else.
	moves := under(search(limit, "-moves", "-move-profile-file", short))
	require.Len(t, moves, 1, "%q", moves)
	require.Regexp(t, `^`+told.String()+`$`, moves[0])

	// With the progress too, in words or as objects: as it comes, and
	// under the table.
	both := search(limit, "-moves", "-progress", "-move-profile-file", short)
	require.Len(t, told.FindAllString(both, -1), 2)
	require.Len(t, under(both), 1)

	// Two searches, each told: both as they come, and both under the
	// table, in the order they came.
	both = searchOf(grids, "6s", "-moves", "-progress-json", "-move-profile-file", short)
	histories, _ = objects(both)
	require.Equal(t, 2, histories, "as they come: the coarser grid, then the finer one")

	lines := under(both)
	require.Len(t, lines, 2, "and under the table: %q", lines)

	for _, line := range lines {
		require.Regexp(t, `^`+told.String()+`$`, line)
	}

	require.NotEqual(t, lines[0], lines[1], "each search tells its own moves")

	// Given its moves, the search knows them from the start: it tells
	// the moves it was given, before its first move, and nothing of a
	// pace.
	given := regexp.MustCompile(`history 1000 -> 100 moves \(worker 0\): 2000 moves given`)

	counted := search("1m", "-iterations", "2000", "-moves", "-progress", "-move-profile-file", short)
	require.Len(t, given.FindAllString(counted, -1), 2, "as it comes, and under the table: %s", counted)
	require.NotContains(t, counted, "at that pace")
	require.Equal(t, []string{given.FindString(counted)}, under(counted))

	var first historyLine

	for line := range strings.Lines(search("1m", "-iterations", "2000", "-progress-json", "-move-profile-file", short)) {
		if strings.Contains(line, `"history"`) {
			require.Zero(t, first.History.To, "told once")
			require.NoError(t, json.Unmarshal([]byte(line), &first), line)
		}
	}

	require.Equal(t, historyChanged{From: 1000, To: 100, Made: 0, Expected: 2000, Worker: 0, Given: true}, first.History)

	// The share of the default profile is three hundredths: a hundred moves
	// at least.
	require.Contains(t, search("1m", "-iterations", "2000", "-progress"), "history 1000 -> 100 moves (worker 0): 2000 moves given")
	require.Contains(t, search("1m", "-iterations", "5000", "-progress"), "history 1000 -> 150 moves (worker 0): 5000 moves given")

	// Without a share nothing is made again, and nothing told.
	whole := filepath.Join(t.TempDir(), "whole.yaml")
	require.NoError(t, os.WriteFile(whole, []byte("history-share: 0\n"), 0o600))

	none := search(limit, "-moves", "-progress", "-move-profile-file", whole)
	require.NotContains(t, none, "history")
	require.Empty(t, under(none))

	none = search("1m", "-iterations", "2000", "-moves", "-progress", "-move-profile-file", whole)
	require.NotContains(t, none, "history")
}

// The lines the program writes for a history made again say what the
// search tells, and the object is the one the tests of the demo know.
func TestTheLinesOfAHistoryMadeAgain(t *testing.T) {
	t.Parallel()

	h := planning.HistoryChange{Elapsed: 1500_000_000, Worker: 2, Made: 731, Expected: 14600, From: 1000, To: 438}

	require.Equal(t, "history 1000 -> 438 moves (worker 2): 731 moves made, some 14600 expected at that pace", historyText(h))

	line, err := historyJSON(h)
	require.NoError(t, err)
	require.JSONEq(t, `{"seconds":1.5,"history":{"from":1000,"to":438,"made":731,"expected":14600,"worker":2}}`, line)
	require.NotContains(t, line, "given")

	// Given its moves, the search made none when it tells: they are given,
	// not expected at a pace, and the object says so.
	g := planning.HistoryChange{Worker: 1, Made: 0, Expected: 5000, Given: true, From: 1000, To: 150}
	require.Equal(t, "history 1000 -> 150 moves (worker 1): 5000 moves given", historyText(g))

	line, err = historyJSON(g)
	require.NoError(t, err)
	require.JSONEq(t, `{"seconds":0,"history":{"from":1000,"to":150,"made":0,"expected":5000,"worker":1,"given":true}}`, line)

	one := planning.HistoryChange{Expected: 1, Given: true, From: 1000, To: 100}
	require.Equal(t, "history 1000 -> 100 moves (worker 0): 1 move given", historyText(one))
}

// The demo draws its curves from the reports of the progress, which have
// scores: a line of another kind — a history made again — must not be
// taken for one, or the curves would have a point without values.
func TestTheDemoDrawsOnlyTheReportsWithScores(t *testing.T) {
	t.Parallel()

	demo, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	require.Regexp(t, `if \(Array\.isArray\(report\.scores\)\) \{\s+onProgress\(report\);`, string(demo))
	require.NotRegexp(t, `onProgress\(JSON\.parse\(line\)\)`, string(demo), "every object is taken for a report")
}
