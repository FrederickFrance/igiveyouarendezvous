package planning_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A pause of two minutes after interviews of ten: Search looks on the grid
// of ten minutes first, then on the grid of two from where it stopped. The
// caller sees one search: every report on the fine grid, the time and the
// moves going on, the start of the second search not reported again, and
// no proof from the coarse grid, where the pauses are longer than asked.
func TestTheTwoGridsMakeOneSearch(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, table string
		end         time.Duration
		objectives  []planning.Objective
	}{{
		// Seven candidates for three recruiters in one morning hour: with a
		// pause of ten minutes, two interviews a candidate leave little room.
		name: "a tight hour",
		table: "| | Ada | Bo | Cy |\n| Di | X | X | |\n| Ed | | X | X |\n| Flo | X | | X |\n" +
			"| Gus | X | X | |\n| Hal | | X | X |\n| Ivy | X | | X |\n| Jo | X | X | X |\n",
		end: clock(10, 0),
		objectives: []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings,
			planning.MinCandidateDayEnds, planning.MinRecruiterSpan},
	}, {
		// Forty minutes: nothing is proven when the fine grid starts where
		// the coarse one stopped, on the same scores, which are not said
		// twice.
		name: "forty minutes",
		table: "| | Ada | Bo | Cy |\n| Di | X | X | |\n| Ed | | X | X |\n| Flo | X | | X |\n" +
			"| Gus | X | X | |\n| Hal | | X | X |\n| Ivy | X | | X |\n| Jo | X | X | X |\n",
		end:        clock(9, 40),
		objectives: []planning.Objective{planning.MaxMeetings, planning.MinCandidateDayEnds},
	}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := table(t, tc.table)
			o := planning.Options{
				Day:        []planning.Interval{{Start: clock(9, 0), End: tc.end}},
				Duration:   10 * time.Minute,
				MinGap:     planning.Gap{Duration: 2 * time.Minute},
				MaxGap:     planning.Gap{Duration: planning.NoLimit},
				Objectives: tc.objectives,
			}

			var reports []planning.Progress

			// A clock read first when the coarse search starts, and then an
			// hour later: the elapsed times of the fine grid, which starts
			// afterwards, are an hour or more only if they count the coarse
			// one's too.
			var reads atomic.Int64

			start := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
			now := func() time.Time {
				n := reads.Add(1)
				if n == 1 {
					return start
				}

				return start.Add(time.Hour + time.Duration(n))
			}

			s, err := planning.Search(t.Context(), p, o, planning.WithClock(planning.SearchOptions{
				Seed:       1,
				Iterations: 400,
				Progress:   func(pr planning.Progress) { reports = append(reports, pr) },
			}, now))
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))
			require.Equal(t, 2*time.Minute, s.Step)
			require.NotEmpty(t, reports)
			require.Equal(t, values(s.Scores), values(reports[len(reports)-1].Scores), "the last report is the result")

			for i, pr := range reports {
				require.Equal(t, 2*time.Minute, pr.Schedule.Step, "report %d", i)
				require.NoError(t, planning.Check(p, o, pr.Schedule), "report %d", i)
				require.LessOrEqual(t, pr.Iterations, 400, "one budget of moves for both grids")
				require.GreaterOrEqual(t, pr.Elapsed, time.Hour, "report %d forgets the time of the coarse grid", i)

				for k, sc := range pr.Scores {
					if sc.Proven {
						require.Equal(t, s.Scores[k].Value, sc.Value, "report %d proves %v", i, sc.Objective)
					}
				}

				if i == 0 {
					continue
				}

				before := reports[i-1]
				require.Greater(t, pr.Iterations, before.Iterations, "report %d", i)
				require.GreaterOrEqual(t, pr.Elapsed, before.Elapsed, "report %d", i)
				// The last report alone may tell the schedule of the one
				// before again: with the bounds of the fine grid, which
				// those of the coarse one are not.
				if i < len(reports)-1 {
					require.NotEqual(t, proofs(before.Scores), proofs(pr.Scores), "report %d says the same again", i)
				}

				require.NotEqual(t, before.Scores, pr.Scores, "report %d says the same again", i)
				require.LessOrEqual(t, worse(t, pr.Scores, before.Scores), 0, "report %d goes back: the fine grid starts afresh", i)
			}
		})
	}
}

// proofs is the values of the scores and whether each is proven.
func proofs(scores []planning.Score) []any {
	out := make([]any, 0, 2*len(scores))
	for _, sc := range scores {
		out = append(out, sc.Value, sc.Proven)
	}

	return out
}
