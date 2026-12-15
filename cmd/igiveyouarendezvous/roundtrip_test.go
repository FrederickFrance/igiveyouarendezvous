package main

import (
	"bytes"
	"cmp"
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A plan written is read back as the schedule it was written from: every
// example is planned, written in YAML and in JSON, read back with every
// candidate fixed, and cleaned as -start does; nothing is rejected or
// dropped, and the same interviews hold the same requests, at the same
// times, with the same scores. A plan that a re-run refuses is a convocation
// sent twice.
func TestEveryExampleReadsBackItsOwnPlan(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("..", "..", "example", "*.yaml"))
	require.NoError(t, err)

	fr, err := filepath.Glob(filepath.Join("..", "..", "example", "fr", "*.yaml"))
	require.NoError(t, err)

	for _, path := range append(files, fr...) {
		t.Run(path, func(t *testing.T) {
			t.Parallel()

			f, err := config.Load(path)
			require.NoError(t, err)

			from, to := string(f.From), string(f.To)
			p, o, err := f.Problem(from, to)
			require.NoError(t, err)

			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()

			s, err := planning.Search(ctx, p, o, planning.SearchOptions{Seed: 1, Iterations: 2000, Workers: 1})
			require.NoError(t, err)

			if len(f.From) > 0 {
				dates, err := config.Period(from, to)
				require.NoError(t, err)

				from, to = dates[0], dates[len(dates)-1]
			}

			for _, fm := range []config.Format{config.FormatOf("plan.yaml"), config.FormatOf("plan.json")} {
				var buf bytes.Buffer
				require.NoError(t, config.WritePlan(&buf, p, s, from, to, fm))

				plan, err := config.ReadPlan(buf.Bytes(), p, true)
				require.NoError(t, err)
				require.Empty(t, plan.Rejected, "%v", fm)
				require.Empty(t, plan.Dropped, "%v", fm)

				cleaned, err := planning.Clean(p, o, plan.Schedule)
				require.NoError(t, err)
				require.Empty(t, cleaned.Rejected, "%v", fm)
				require.Empty(t, cleaned.Dropped, "%v", fm)
				require.NoError(t, planning.Check(p, o, cleaned.Schedule), "%v", fm)
				require.Equal(t, interviews(s), interviews(cleaned.Schedule), "%v", fm)

				want, err := planning.Evaluate(p, o, s)
				require.NoError(t, err)

				got, err := planning.Evaluate(p, o, cleaned.Schedule)
				require.NoError(t, err)
				require.Equal(t, values(want), values(got), "%v", fm)
			}
		})
	}
}

// interviews returns the interviews of s as a plan holds them, by candidate
// and start: who, when, with whom, and how many requests. Which requests is
// left out: two meetings of the same people, the same length and the same
// rank are one and the same to the plan, and to the scores.
func interviews(s *planning.Schedule) []planning.Interview {
	out := make([]planning.Interview, 0, len(s.Interviews))

	for _, iv := range s.Interviews {
		iv.Fixed = false
		iv.Recruiters = slices.Sorted(slices.Values(iv.Recruiters))
		iv.Requests = make([]int, len(iv.Requests))
		out = append(out, iv)
	}

	slices.SortFunc(out, func(a, b planning.Interview) int {
		return cmp.Or(cmp.Compare(a.Candidate, b.Candidate), cmp.Compare(a.Start, b.Start), slices.Compare(a.Recruiters, b.Recruiters))
	})

	return out
}

// values returns the values of scores.
func values(scores []planning.Score) []int {
	out := make([]int, len(scores))
	for i, sc := range scores {
		out[i] = sc.Value
	}

	return out
}

// The plans the independent reviews of 0.50 found read back wrong. Each is
// read back whole, whatever the seed; and, its ranks taken out, as a plan of
// 0.49 is written, too — but for a team met by its lead alone beside a
// meeting with the lead, which nothing but the rank tells apart, and which
// 0.49 read wrong as well.
func TestThePlansOfTheReviewReadBack(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		name, text string
		rankless   bool
	}{
		{"a team and its lead", `from: 2026-12-10
day: 09:00-13:00
duration: 45m
objectives: [meetings, recruiter-span]
teams:
  T: {members: [Ines, Jules], required: [Ines]}
recruiters:
  Ines:
  Jules: {availability: 11:00-13:00}
candidates:
  Ana: {meet: {Ines: 1, T: 2}}
`, false},
		{"a team and one of its members", `from: 2026-12-10
day: 09:00-13:00
duration: 45m
max-gap: unlimited
objectives: [meetings, recruiter-span]
teams:
  T: {members: [Ines, Jules], required: [Ines]}
recruiters:
  Ines: {availability: 09:00-10:00}
  Jules: {availability: 11:00-13:00}
candidates:
  Ana: {meet: {T: 1, Jules: 2}}
`, false},
		{"a jury and one of its members", `from: 2026-12-10
day: 09:00-13:00
duration: 30m
panels:
  J: {members: [Ada, Bruno]}
recruiters:
  Ada: {availability: {2026-12-10: 09:00-09:30}}
  Bruno:
  Cleo:
candidates:
  Ana: {meet: [J, Bruno, Cleo]}
`, true},
		{"a jury that sits late, and a meeting of the same people", `from: 2026-12-10
day: 09:00-13:00
duration: 1h
panels:
  J: {members: [Ada, Bruno], availability: {2026-12-10: 11:00-12:00}}
recruiters: {Ada: , Bruno: }
candidates:
  Ana:
    meet: [J]
    meetings:
      - {with: [Ada, Bruno]}
`, true},
		{"two juries of the same people on two days", `from: 2026-12-10
to: 2026-12-11
day: 09:00-12:00
duration: 1h
panels:
  J1: {members: [Ada, Bruno], availability: {2026-12-10: 09:00-12:00}}
  J2: {members: [Ada, Bruno], availability: {2026-12-11: 09:00-12:00}}
recruiters: {Ada: {availability: {2026-12-11: 09:00-12:00}}, Bruno: }
candidates:
  Ana: {meet: {J1: {choice: jury}, J2: {choice: jury}}}
`, true},
		{"two meetings of the same people, one ranked", `from: 2026-12-10
day: 09:00-13:00
duration: 1h
recruiters: {Ada: , Bruno: , Cleo: }
candidates:
  Ana:
    meet: {Cleo: 2}
    meetings:
      - {with: [Ada, Bruno], rank: 1}
      - {with: [Ada, Bruno]}
`, true},
		{"a supervisor on the jury, met together", `from: 2026-12-10
day: 09:00-12:00
duration: 1h
panels:
  J1: {members: [Sup, Bea]}
  J2: {members: [Dan, Eve]}
recruiters: {Sup: , Bea: , Dan: {availability: {}}, Eve: }
candidates:
  Stu: {meet: {Sup: {}, Bea: {}, J1: {choice: jury}, J2: {choice: jury}}, together: true}
`, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			f, err := config.Parse([]byte(c.text))
			require.NoError(t, err, c.name)

			p, o, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err, c.name)

			for seed := range uint64(6) {
				s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
				require.NoError(t, err, c.name)

				var buf bytes.Buffer
				require.NoError(t, config.WritePlan(&buf, p, s, string(f.From), string(f.To), config.YAML))

				plans := map[string]string{"0.50": buf.String()}
				if c.rankless {
					plans["0.49"] = regexp.MustCompile(`(?m), rank: \d+|^\s*rank: \d+\n`).ReplaceAllString(buf.String(), "")
				}

				for by, text := range plans {
					plan, err := config.ReadPlan([]byte(text), p, true)
					require.NoError(t, err, c.name)

					cleaned, err := planning.Clean(p, o, plan.Schedule)
					require.NoError(t, err, c.name)
					require.Empty(t, cleaned.Rejected, "%s, seed %d, a plan as %s writes it:\n%s", c.name, seed, by, text)
					require.NoError(t, planning.Check(p, o, cleaned.Schedule), c.name)
					require.Len(t, cleaned.Schedule.Interviews, len(s.Interviews), c.name)
				}
			}
		})
	}
}
