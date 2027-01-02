package config_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The most interviews in a day, of each.
func TestTheMostInADayOfTheFile(t *testing.T) {
	t.Parallel()

	f, err := config.Parse([]byte("recruiters: {Ada: {max-per-day: 4}, Bob: }\ncandidates: {Zoe: {meet: [Ada], max-per-day: 1}, Yan: {meet: [Bob]}}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []int{4, 0}, []int{p.Recruiters[0].MaxPerDay, p.Recruiters[1].MaxPerDay})
	require.Equal(t, []int{1, 0}, []int{p.Candidates[0].MaxPerDay, p.Candidates[1].MaxPerDay})
}

// perDayFile reads a file over some days, for the searches and the doubts below.
func perDayFile(t *testing.T, content string) (*planning.Problem, planning.Options) {
	t.Helper()

	f, err := config.Parse([]byte(content))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	return p, o
}

// Somebody met twice by the same candidate, alone then with a team, holds one
// interview a day all the same.
func TestTheMostInADayOfSomebodyMetTwice(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, to string
		held     int
	}{{"days apart", "2026-11-03", 3}, {"one day", "2026-11-02", 1}} {
		p, o := perDayFile(t, `
from: 2026-11-02
to: `+tt.to+`
day: 09:00-12:00
duration: 1h
max-gap: unlimited
objectives: [meetings]
teams: {Tech: {members: [Ada, Bob]}}
recruiters: {Ada: {max-per-day: 1}, Bob: }
candidates: {Zoe: {meet: [Ada, Tech]}, Yan: {meet: [Bob]}}
`)

		for seed := range uint64(4) {
			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
			require.NoError(t, err, tt.name)
			require.NoError(t, planning.Check(p, o, s))
			require.Len(t, s.Interviews, tt.held, tt.name)
		}
	}
}

// What is left out of a schedule to start from is told why.
func TestTheMostInADayIsWhyAnInterviewIsDropped(t *testing.T) {
	t.Parallel()

	p, o := perDayFile(t, `
from: 2026-11-02
to: 2026-11-03
recruiters: {Ada: {max-per-day: 1}, Bob: }
candidates: {Ann: {meet: [Ada]}, Max: {meet: [Ada]}, Zoe: {meet: [Ada, Bob], max-per-day: 1}}
`)

	hour := func(c, h, r, from int) planning.Interview {
		return planning.Interview{
			Candidate: c, Recruiters: []int{h}, Requests: []int{r},
			Start: time.Duration(from) * time.Hour, End: time.Duration(from+1) * time.Hour,
		}
	}

	cleaned, err := planning.Clean(p, o, &planning.Schedule{Interviews: []planning.Interview{hour(0, 0, 0, 9), hour(1, 0, 1, 10)}})
	require.NoError(t, err)
	require.Len(t, cleaned.Dropped, 1)
	require.Equal(t, "Ada has 1 interview a day at most", cleaned.Dropped[0].Reason)

	cleaned, err = planning.Clean(p, o, &planning.Schedule{Interviews: []planning.Interview{hour(2, 0, 2, 33), hour(2, 1, 3, 34)}})
	require.NoError(t, err)
	require.NotEmpty(t, cleaned.Dropped)
	require.Equal(t, "Zoe has 1 interview a day at most", cleaned.Dropped[0].Reason)
}

// A rule that leaves no place to all the interviews of somebody is told before
// the search.
func TestTheDoubtsOfTheMostInADay(t *testing.T) {
	t.Parallel()

	const three = "recruiters: {Ada: , Bob: , Cid: }\ncandidates: {Zoe: {meet: [Ada, Bob, Cid], max-per-day: 1%s}}\n"

	for _, tt := range []struct{ name, head, more, about, want string }{
		{"back to back", "from: 2026-11-02\nto: 2026-11-06", "", "Zoe", "max-gap keeps their interviews on one day: they cannot be served at all"},
		{"two hours apart", "from: 2026-11-02\nto: 2026-11-06\nmax-gap: 2h", "", "Zoe", "on one day"},
		{"a night apart", "from: 2026-11-02\nto: 2026-11-06\nmax-gap: 23h", "", "", ""},
		{"a day apart", "from: 2026-11-02\nto: 2026-11-06\nmax-gap: 1d", "", "", ""},
		{"enough days", "from: 2026-11-02\nto: 2026-11-04\nmax-gap: unlimited", "", "", ""},
		{"too few days", "from: 2026-11-02\nto: 2026-11-03\nmax-gap: unlimited", "", "Zoe", "asked to attend 3 interviews, has 1 interview a day at most, and is free on 2 days"},
		{"a day closed", "from: 2026-11-02\nto: 2026-11-04\nmax-gap: unlimited\nclosed: [2026-11-03]", "", "Zoe", "free on 2 days"},
		{"days away", "from: 2026-11-02\nto: 2026-11-06\nmax-gap: unlimited", ", availability: {2026-11-03: 09:00-12:00}", "Zoe", "free on 1 day:"},
		{"all at once", "from: 2026-11-02\nto: 2026-11-06", ", together: true", "", ""},
		{"gathered perhaps", "from: 2026-11-02\nto: 2026-11-06\njoint-groups: [[Ada, Bob, Cid]]", "", "", ""},
		{"one day to spread over", "objectives: [meetings, busiest-day]", ", together: true", "objectives", "it only counts the interviews"},
		{"two days to spread over", "from: 2026-11-02\nto: 2026-11-03\nobjectives: [meetings, busiest-day]", ", together: true", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o := perDayFile(t, tt.head+"\n"+fmt.Sprintf(three, tt.more))

			var told []planning.Doubt

			for _, d := range p.Doubts(o) {
				if strings.Contains(d.Text, "a day at most") || strings.Contains(d.Text, "between the days") {
					told = append(told, d)
				}
			}

			if tt.want == "" {
				require.Empty(t, told)

				return
			}

			require.Len(t, told, 1)
			require.Equal(t, tt.about, told[0].About)
			require.Contains(t, told[0].Text, tt.want)
		})
	}
}
