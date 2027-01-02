package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Ada and Ben choose one company each; both would rather meet Acme, who has
// one hour.
const choosing = `day: 09:00-10:00
duration: 1h
objectives: [complete-candidates, regret, preferences]
recruiters: {Acme: , Bolt: }
candidates:
  Ada: {choose: {among: {Acme: 1, Bolt: 2}}}
  Ben: {choose: {among: {Acme: 1, Bolt: 4}}}
`

// The scores are the candidates' own: nowhere unless asked for, then on the
// screen, in the table, or both.
func TestTheScoresAreShownWhenAskedFor(t *testing.T) {
	t.Parallel()

	for _, shown := range []string{"", "screen", "csv", "both"} {
		dir := t.TempDir()
		table := filepath.Join(dir, "schedule.csv")
		args := []string{"-patience", "200ms", "-iterations", "500", "-csv", table}

		if shown != "" {
			args = append(args, "-show-scores", shown)
		}

		var out bytes.Buffer
		require.NoError(t, run(t.Context(), args, strings.NewReader(choosing), &out, &out), shown)

		data, err := os.ReadFile(table)
		require.NoError(t, err)

		screen, csv := shown == "screen" || shown == "both", shown == "csv" || shown == "both"

		require.Equal(t, screen, strings.Contains(out.String(), "Score"), "%q: the column on the screen", shown)
		require.Equal(t, screen, strings.Contains(out.String(), "Regrets, the highest first\n  Ada   1 above their best"),
			"%q: Ada meets Bolt, her second, so that Ben, who likes Bolt least, meets Acme", shown)
		require.Equal(t, csv, strings.Contains(string(data), ",score\n"), "%q: the column of the table", shown)

		if csv {
			require.Contains(t, string(data), ",Ada,Bolt,no,2\n")
		}
	}
}

func TestTheScoresGoWhereAsked(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	require.EqualError(t, run(t.Context(), []string{"-show-scores", "all"}, strings.NewReader(choosing), &out, &out),
		`-show-scores: "all" is "screen", "csv" or "both"`)
	require.EqualError(t, run(t.Context(), []string{"-show-scores", "csv"}, strings.NewReader(choosing), &out, &out),
		"-show-scores: the scores go in the table of -csv, which is not asked for")
}

// The demo, with its box ticked, has the scores in the tables it gives
// along the way too, and not only in the last one.
func TestTheDemoShowsTheScoresAlongTheWay(t *testing.T) {
	t.Parallel()

	var tables []string

	_, written, err := runInMemory(t.Context(),
		[]string{"-patience", "200ms", "-out", "plan.json", "-csv", "schedule.csv", "-show-scores", "both"},
		choosing, nil, io.Discard, func(_, _, table, _ string) { tables = append(tables, table) })
	require.NoError(t, err)
	require.NotEmpty(t, tables)

	for _, table := range tables {
		require.Contains(t, table, ",score\n")
	}

	require.Contains(t, written["schedule.csv"], ",score\n")
	require.NotContains(t, written["plan.json"], `"score"`, "the plan holds no scores of the candidates")
}

// The box of the demo asks for the scores on the screen and in the table,
// and only when it is ticked.
func TestTheBoxOfTheDemoAsksForTheScores(t *testing.T) {
	t.Parallel()

	app, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)
	require.Contains(t, string(app), `if ($("show-scores").checked && several === 1) {`)
	require.Contains(t, string(app), `args.push("-show-scores", "both");`)

	page, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	require.NoError(t, err)
	require.Contains(t, string(page), `<input type="checkbox" id="show-scores">`)
}
