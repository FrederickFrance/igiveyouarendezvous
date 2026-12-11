package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Rose is there for an hour: Anne, who also asks for Victor, or Bruno, who
// asks for nobody else, meets her. The fair share gives her to Bruno.
const fairForum = `day: 09:00-11:00
duration: 1h
objectives: [fair-share, meetings]
recruiters:
  Rose: {availability: 09:00-10:00}
  Victor:
candidates:
  Anne: {meet: {Rose: {optional: true}, Victor: {optional: true}}}
  Bruno: {meet: {Rose: {optional: true}}}
`

// The shares of fair-share are one line of the objectives, the least
// first and the empty ones left out, and one curve of the progress: the
// least share, in percent.
func TestRunSumsUpTheFairShare(t *testing.T) {
	t.Parallel()

	var out, progress bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "100ms", "-progress-json"}, strings.NewReader(fairForum), &out, &progress))

	text := out.String()
	require.Contains(t, text, "Bruno")
	require.Regexp(t, `\n  1\. fair-share +1/2: 1, all: 1 +not proven\n  2\. meetings +2/3 `, text)
	require.NotContains(t, text, "none:", "nobody has none: not said")

	var last progressLine

	for line := range strings.SplitSeq(strings.TrimSpace(progress.String()), "\n") {
		if strings.HasPrefix(line, "{") {
			require.NoError(t, json.Unmarshal([]byte(line), &last))
		}
	}

	require.Len(t, last.Scores, 2, "fair-share and meetings, one score each")
	require.Equal(t, progressScore{
		Objective: "fair-share", Label: "fair-share", Value: 50, Unit: "percent", Direction: "max",
	}, last.Scores[0])
	// Past the three least shares, the others are left out: a forum may have
	// dozens.
	shares := []planning.Score{{Objective: planning.MaxFairShare, Held: 0, Asked: 1, Value: 2}}
	for k := 1; k < 5; k++ {
		shares = append(shares, planning.Score{Objective: planning.MaxFairShare, Held: k, Asked: 5, Value: 1})
	}

	seven := &planning.Problem{}
	for c := range 7 {
		seven.Requests = append(seven.Requests, planning.Request{Candidate: c})
	}

	require.Equal(t, "none: 2, 1/5: 1, 2/5: 1, …, all: 1", fairText(seven, shares))

	require.Equal(t, "fair-share least 1/2, meetings 2", progressText([]planning.Score{
		{Objective: planning.MaxFairShare, Held: 0, Asked: 1},
		{Objective: planning.MaxFairShare, Held: 1, Asked: 2, Value: 1},
		{Objective: planning.MaxMeetings, Value: 2},
	}))
	require.Equal(t, "fair-share least none", progressText([]planning.Score{
		{Objective: planning.MaxFairShare, Held: 0, Asked: 1, Value: 3},
	}))
}
