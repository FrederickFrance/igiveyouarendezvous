package config

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The fuzz targets follow a file from the hands of whoever wrote it, often
// a language model, to the schedule: whatever the bytes, reading them gives
// an answer or an error, never a crash nor a file that cannot be read back.
// Run one with, for instance:
//
//	go test ./config -run '^$' -fuzz '^FuzzProblemFile$' -fuzztime 10m
//
// A crash found is kept in testdata/fuzz and replayed by go test.

// fuzzBudget bounds the search of a fuzzed problem: the target is the
// reading of the file and what follows it, not the quality of the search.
const fuzzBudget = 50

// examples are the problem files of the repository, the seeds of the fuzz.
func examples(f *testing.F) [][]byte {
	f.Helper()

	var all [][]byte

	for _, pattern := range []string{"*.yaml", "*.json", "fr/*.yaml"} {
		names, err := filepath.Glob(filepath.Join("..", "example", pattern))
		require.NoError(f, err)

		for _, name := range names {
			data, err := os.ReadFile(name)
			require.NoError(f, err)

			all = append(all, data)
		}
	}

	require.NotEmpty(f, all)

	return all
}

// FuzzProblemFile reads a problem file as the command does: the period, the
// problem, the checks of -check, a short search, the file of the rest
// (-rest); and a file it writes must read back, and write the same again.
func FuzzProblemFile(f *testing.F) {
	for _, data := range examples(f) {
		f.Add(data)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		file, err := Parse(data)
		if err != nil {
			return
		}

		rewritten(t, file)

		dates, err := Period(string(file.From), string(file.To))
		if err != nil {
			return
		}

		p, o, err := file.Problem(string(file.From), string(file.To))
		if err != nil {
			return
		}

		_ = append(p.Doubts(o), file.Doubts(dates)...)
		_ = file.WithoutAvailability()
		_ = file.PlacesWithoutJourney()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: fuzzBudget, Workers: 1})
		if err != nil {
			return
		}

		require.NoError(t, planning.Check(p, o, s))

		next, err := file.Next(p, s)
		require.NoError(t, err)
		rewritten(t, next)
	})
}

// rewritten writes file in both formats and reads it back: it must read,
// and write the same values again. The layout may move: in JSON, a mapping
// written on one line in the YAML it came from stays on one line, and is
// laid out on several once read back from JSON; in YAML, the reader may
// move a blank line around the comments of an odd file. Both are compared
// as values (TestWriteKeepsYAMLComments keeps the layout of a plain file).
func rewritten(t *testing.T, file *File) {
	t.Helper()

	for _, fm := range []Format{YAML, JSON} {
		var first bytes.Buffer
		require.NoError(t, file.Write(&first, fm))

		again, err := Parse(first.Bytes())
		require.NoError(t, err, "the file written does not read back:\n%s", first.String())

		var second bytes.Buffer
		require.NoError(t, again.Write(&second, fm))

		var one, two any
		require.NoError(t, yaml.Unmarshal(first.Bytes(), &one), first.String())
		require.NoError(t, yaml.Unmarshal(second.Bytes(), &two), second.String())
		require.Equal(t, one, two, "written twice, the values changed:\n%s\n%s", first.String(), second.String())
	}
}

// FuzzPlanFile reads a plan file (-start) against the small problem, as the
// command does: the plan, then what still fits of it, then a search that
// starts from it, whose schedule must keep every rule.
func FuzzPlanFile(f *testing.F) {
	file, err := Parse([]byte(small))
	require.NoError(f, err)

	p, _, err := file.Problem("2026-11-03", "")
	require.NoError(f, err)

	for _, fm := range []Format{YAML, JSON} {
		var b bytes.Buffer
		require.NoError(f, WritePlan(&b, p, smallSchedule(), "2026-11-03", "2026-11-03", fm))
		f.Add(b.Bytes(), false)
		f.Add(b.Bytes(), true)
	}

	f.Fuzz(func(t *testing.T, data []byte, fixAll bool) {
		_, p, o := smallProblem(t, "2026-11-03")

		plan, err := ReadPlan(data, p, fixAll)
		if err != nil {
			return
		}

		cleaned, err := planning.Clean(p, o, plan.Schedule)
		if err != nil {
			return
		}

		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{
			Seed: 1, Iterations: fuzzBudget, Workers: 1, Start: cleaned.Schedule,
		})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
	})
}

// FuzzValues reads one value of every kind a problem file holds, on its
// own: a date, a time of day, a duration, a time span, a weekday, a CSV
// separator. None may crash, whatever the text.
func FuzzValues(f *testing.F) {
	for _, seed := range []string{
		"2026-11-03", "09:00", "9h", "1h30", "45m", "2d", "09:00-12:00", "13:30-17:00",
		"mon", "monday", ";", "\\t", "tab", "", "24:00", "00:00-24:00", "-1h", "2026-02-30",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(_ *testing.T, s string) {
		_, _ = ParseDate(s)
		_, _ = ParseClock(s)
		_, _ = ParseDuration(s)
		_, _ = ParseInterval(s)
		_, _ = ParseWeekday(s)
		_, _ = ParseSeparator(s)
		_ = NormalizeName(s)
	})
}
