package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The session by half-days is planned, then Hippolyte can only come at
// half past nine: his five candidates of the morning now fill his every
// minute, and holding all 28 meetings takes moving a dozen interviews.
// With the meetings first and the changes second, every seed holds them
// all, and says how many interviews moved; with the changes first, the
// interviews stay where they can, and some meetings are lost.
func TestRunReplansMovingAsLittleAsPossible(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	plan := filepath.Join(dir, "plan.yaml")
	session := filepath.Join("..", "..", "example", "session.yaml")

	require.NoError(t, run(t.Context(), []string{"-iterations", "3000", "-workers", "1", "-out", plan, session}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	data, err := os.ReadFile(session)
	require.NoError(t, err)

	later := strings.Replace(string(data), "  Hippolyte (team lead):\n    availability: 08:30-12:00", "  Hippolyte (team lead):\n    availability: 09:30-12:00", 1)
	require.NotEqual(t, string(data), later)

	changed := filepath.Join(dir, "session.yaml")
	require.NoError(t, os.WriteFile(changed, []byte(later), 0o600))

	replan := func(seed, objectives string) string {
		var out bytes.Buffer

		require.NoError(t, run(t.Context(), []string{"-iterations", "20000", "-workers", "1", "-seed", seed, "-start", plan, "-objectives", objectives, changed}, nil, &out, &out))

		return strings.Join(strings.Fields(out.String()), " ")
	}

	for _, seed := range []string{"1", "3"} {
		text := replan(seed, "meetings,changes,candidate-day-end,recruiter-span")
		require.Contains(t, text, "1. meetings 28/28 proven optimal", "seed %s", seed)
		require.Regexp(t, `2\. changes 1[0-9] moved or cancelled, at least 2 not proven`, text, "seed %s", seed)
	}

	text := replan("1", "changes,meetings")
	require.Contains(t, text, "1. changes 4 moved or cancelled, at least 2", "the four dropped by the change only")
	require.Contains(t, text, "2. meetings 26/28")

	// The people to tell, after the meetings: Hippolyte and his candidates
	// of the morning at least, the others when their interviews move too.
	text = replan("1", "meetings,changed-agendas")
	require.Contains(t, text, "1. meetings 28/28 proven optimal")
	require.Regexp(t, `2\. changed-agendas [0-9]+ people to tell, at least [0-9]+ not proven`, text)
}

// Without a schedule to start from, the changes count nothing, and the
// command says so before planning.
func TestRunSaysTheChangesNeedAStart(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	require.NoError(t, run(t.Context(), []string{"-iterations", "100", "-workers", "1", "-objectives", "meetings,changes", simple}, nil, &out, &errs))
	require.Contains(t, errs.String(), "note: changes keeps the interviews of the -start schedule where they were, and none is given: it counts nothing")
	require.Contains(t, strings.Join(strings.Fields(out.String()), " "), "2. changes 0 moved or cancelled proven optimal")

	errs.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "100", "-workers", "1", simple}, nil, &out, &errs))
	require.NotContains(t, errs.String(), "changes")
}

// Without a schedule to start from, the changed agendas count nothing, and
// the command says so before planning; with one, it says that listed before
// an objective that adds interviews, they hold as few as they can.
func TestRunSaysWhereTheChangedAgendasGo(t *testing.T) {
	t.Parallel()

	simple := filepath.Join("..", "..", "example", "simple.yaml")
	plan := filepath.Join(t.TempDir(), "plan.yaml")
	require.NoError(t, run(t.Context(), []string{"-iterations", "100", "-workers", "1", "-out", plan, simple}, nil, &bytes.Buffer{}, &bytes.Buffer{}))

	note := func(args ...string) string {
		var out, errs bytes.Buffer

		require.NoError(t, run(t.Context(), append([]string{"-iterations", "100", "-workers", "1"}, append(args, simple)...), nil, &out, &errs))

		return errs.String()
	}

	require.Contains(t, note("-objectives", "meetings,changed-agendas"),
		"note: changed-agendas counts the people whose agenda differs from the -start schedule, and none is given: it counts nothing")
	require.Contains(t, note("-start", plan, "-objectives", "changed-agendas,meetings"),
		"note: changed-agendas counts the interviews added too: before meetings, it holds as few as it can; list it after")
	require.NotContains(t, note("-start", plan, "-objectives", "meetings,changed-agendas,recruiter-span"), "changed-agendas")
	require.NotContains(t, note("-start", plan, "-objectives", "complete-candidates,changes"), "note")
}

// The line of the changed agendas says how many people to tell, and how
// few at least when that is known and not reached.
func TestTheChangedAgendasAreWrittenOut(t *testing.T) {
	t.Parallel()

	p, s := &planning.Problem{}, &planning.Schedule{}

	for _, tc := range []struct {
		score planning.Score
		want  string
	}{
		{planning.Score{Objective: planning.MinChangedAgendas, Value: 7, Bound: 3}, "7 people to tell, at least 3"},
		{planning.Score{Objective: planning.MinChangedAgendas, Value: 3, Bound: 1}, "3 people to tell, at least 1"},
		{planning.Score{Objective: planning.MinChangedAgendas, Value: 1, Bound: 1, Proven: true}, "1 person to tell"},
		{planning.Score{Objective: planning.MinChangedAgendas, Value: 2, Bound: 2}, "2 people to tell"}, // at its bound, an objective before it not proven
		{planning.Score{Objective: planning.MinChangedAgendas, Value: 0, Proven: true}, "0 people to tell"},
	} {
		require.Equal(t, tc.want, scoreText(p, s, period{}, tc.score))
	}

	require.Equal(t, "changed-agendas 7", progressText([]planning.Score{{Objective: planning.MinChangedAgendas, Value: 7}}))
}

// The line of the changes says how many moved or were cancelled, and how
// few at least when that is known and not reached; the progress counts
// them, the fewer the better.
func TestTheChangesAreWrittenOut(t *testing.T) {
	t.Parallel()

	p, s := &planning.Problem{}, &planning.Schedule{}

	for _, tc := range []struct {
		score planning.Score
		want  string
	}{
		{planning.Score{Objective: planning.MinChanges, Value: 13, Bound: 2}, "13 moved or cancelled, at least 2"},
		{planning.Score{Objective: planning.MinChanges, Value: 2, Bound: 2, Proven: true}, "2 moved or cancelled"},
		{planning.Score{Objective: planning.MinChanges, Value: 2, Bound: 2}, "2 moved or cancelled"}, // at its bound, an objective before it not proven
		{planning.Score{Objective: planning.MinChanges, Value: 5}, "5 moved or cancelled"},
		{planning.Score{Objective: planning.MinChanges, Value: 0, Proven: true}, "0 moved or cancelled"},
	} {
		require.Equal(t, tc.want, scoreText(p, s, period{}, tc.score))
	}

	require.Equal(t, "changes 13", progressText([]planning.Score{{Objective: planning.MinChanges, Value: 13}}))

	line, err := progressJSON(planning.Progress{Scores: []planning.Score{{Objective: planning.MinChanges, Value: 13}}})
	require.NoError(t, err)

	var got struct {
		Scores []struct {
			Objective string `json:"objective"`
			Value     int    `json:"value"`
			Unit      string `json:"unit"`
			Direction string `json:"direction"`
		} `json:"scores"`
	}

	require.NoError(t, json.Unmarshal([]byte(line), &got))
	require.Len(t, got.Scores, 1)
	require.Equal(t, "changes", got.Scores[0].Objective)
	require.Equal(t, 13, got.Scores[0].Value)
	require.Equal(t, "count", got.Scores[0].Unit)
	require.Equal(t, "min", got.Scores[0].Direction)
}
