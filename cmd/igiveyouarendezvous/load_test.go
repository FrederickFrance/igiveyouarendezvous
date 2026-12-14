package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Sam and Tom are there four hours: Anne, Bruno and Carla ask for either,
// and Eve for Sam. The load sends one of the three to Sam and two to Tom.
const sharedWork = `day: 09:00-13:00
duration: 1h
objectives: [meetings, recruiter-load]
recruiters:
  Sam:
  Tom:
candidates:
  Anne: {meet: [[Sam, Tom]]}
  Bruno: {meet: [[Sam, Tom]]}
  Carla: {meet: [[Sam, Tom]]}
  Eve: {meet: [Sam]}
`

// The loads of recruiter-load, one score for each recruiter, are one line
// of the objectives, the recruiters by the time they spend in interviews,
// and one curve of the progress: the time of the most loaded, in minutes.
// Four hours of interviews for two recruiters, one of them Sam's for sure:
// two hours each is the lightest there is, and the line says so.
func TestRunSumsUpTheRecruiterLoad(t *testing.T) {
	t.Parallel()

	var out, progress bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "2000", "-progress-json"}, strings.NewReader(sharedWork), &out, &progress))

	text := out.String()
	require.Regexp(t, `\n  1\. meetings +4/4 +proven optimal\n  2\. recruiter-load +2h00: 2 +proven optimal\n`, text)
	require.NotContains(t, text, "  3. ", "one line for the two recruiters")

	var last progressLine

	for line := range strings.SplitSeq(strings.TrimSpace(progress.String()), "\n") {
		if strings.HasPrefix(line, "{") {
			require.NoError(t, json.Unmarshal([]byte(line), &last))
		}
	}

	require.Len(t, last.Scores, 2, "meetings and recruiter-load, one score each")
	require.Equal(t, progressScore{
		Objective: "recruiter-load", Label: "recruiter-load", Value: 120, Unit: "minutes", Direction: "min", Proven: true,
	}, last.Scores[1])

	// The same on the lines of -progress.
	out.Reset()
	progress.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "2000", "-progress"}, strings.NewReader(sharedWork), &out, &progress))
	require.Contains(t, progress.String(), "meetings 4, recruiter-load most 2h00\n")
}

// The line of the loads groups the recruiters who spend the same time, the
// most loaded first; those without an interview are left out, and so are
// the groups past the third.
func TestTheLoadsAreSummedUpByTime(t *testing.T) {
	t.Parallel()

	loads := func(minutes ...int) []planning.Score {
		out := make([]planning.Score, len(minutes))
		for i, m := range minutes {
			out[i] = planning.Score{Objective: planning.MinRecruiterLoad, Rank: i + 1, Value: m}
		}

		return out
	}

	require.Equal(t, "3h00: 1, 2h00: 2", loadText(loads(180, 120, 120, 0)))
	require.Equal(t, "45 min: 2", loadText(loads(45, 45)))
	require.Equal(t, "none", loadText(loads(0, 0, 0)))
	require.Equal(t, "4h00: 1, 3h30: 2, 3h00: 1, …", loadText(loads(240, 210, 210, 180, 90, 60, 0)))
	require.Equal(t, "4h00: 1, 3h30: 2, 3h00: 1", loadText(loads(240, 210, 210, 180, 0)), "three groups are all of them")

	require.Equal(t, "meetings 7, recruiter-load most 4h00, span 5h00", progressText(slices.Concat(
		[]planning.Score{{Objective: planning.MaxMeetings, Value: 7}},
		loads(240, 210, 0),
		[]planning.Score{{Objective: planning.MinSpan, Value: 300}},
	)))

	// One curve, proven when every load is.
	for _, proven := range []bool{false, true} {
		scores := loads(90, 30)
		scores[0].Proven = true
		scores[1].Proven = proven

		text, err := progressJSON(planning.Progress{Scores: scores})
		require.NoError(t, err)

		var line progressLine

		require.NoError(t, json.Unmarshal([]byte(text), &line))
		require.Equal(t, []progressScore{{
			Objective: "recruiter-load", Label: "recruiter-load", Value: 90, Unit: "minutes", Direction: "min", Proven: proven,
		}}, line.Scores)
	}
}

// The example of the README: in the assessors of the examples, nine
// candidates each meet the manager and one of three assessors. With the
// load after the priorities, each assessor hears three of them, two hours
// and a quarter each, and the manager, whom everybody meets half an hour,
// four hours and a half. Everybody is served, so the manager has their
// nine half-hours and the assessors nine interviews to share: three each
// is the best there is, and it is proven.
func TestTheLoadSharesOutTheAssessorsOfTheExample(t *testing.T) {
	t.Parallel()

	const objectives = "\nobjectives: [priorities, recruiter-span, candidate-wait]\n"

	for _, name := range []string{filepath.Join("..", "..", "example", "assessors.yaml"), filepath.Join("..", "..", "example", "fr", "assessors.yaml")} {
		text, err := os.ReadFile(name)
		require.NoError(t, err)
		require.Contains(t, string(text), objectives, name)

		with := strings.Replace(string(text), objectives, "\nobjectives: [priorities, recruiter-load, recruiter-span, candidate-wait]\n", 1)

		var out, errs bytes.Buffer
		require.NoError(t, run(t.Context(), []string{"-iterations", "3000", "-seed", "1", "-workers", "1"}, strings.NewReader(with), &out, &errs), name)
		require.Regexp(t, `\n  2\. priority 1 +8/8 .*\n  3\. recruiter-load +4h30: 1, 2h15: 3 +proven optimal\n`, out.String(), name)
	}
}
