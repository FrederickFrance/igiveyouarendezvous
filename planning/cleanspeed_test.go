package planning_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Two hundred candidates, each with ten meetings of their own two
// recruiters, all fixed: the plan to start from is cleaned in a second or
// so. Each interview was checked again with what each request stands for
// counted afresh (Problem.units), for every candidate added: some ten
// seconds. The test runs on its own, not beside the others, and not in a
// deep run, whose thousands of problems take the machine.
func TestAFixedPlanOfHundredsOfCandidatesIsCleanedQuickly(t *testing.T) { //nolint:paralleltest // a time, measured alone
	if testing.Short() || os.Getenv("DEEP_SEEDS") != "" {
		t.Skip("a time, which the race detector and a deep run make no sense of")
	}

	const candidates, meetings = 200, 10

	p := &planning.Problem{}
	s := &planning.Schedule{}

	for c := range candidates {
		a, b := len(p.Recruiters), len(p.Recruiters)+1
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("A", c)}, planning.Recruiter{Name: fmt.Sprint("B", c)})
		p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprint("K", c)})

		for m := range meetings {
			r := len(p.Requests)
			p.Requests = append(p.Requests,
				planning.Request{Candidate: c, Recruiter: a, Meeting: m + 1},
				planning.Request{Candidate: c, Recruiter: b, Meeting: m + 1})
			start := 9*time.Hour + time.Duration(m)*30*time.Minute
			s.Interviews = append(s.Interviews, planning.Interview{
				Candidate: c, Recruiters: []int{a, b}, Requests: []int{r, r + 1}, Start: start, End: start + 30*time.Minute, Fixed: true,
			})
		}
	}

	o := planning.Options{Day: []planning.Interval{{Start: 8 * time.Hour, End: 18 * time.Hour}}, Duration: 30 * time.Minute, MaxGap: planning.Gap{Duration: planning.NoLimit}}

	start := time.Now()
	cleaned, err := planning.Clean(p, o, s)
	took := time.Since(start)

	require.NoError(t, err)
	require.Empty(t, cleaned.Rejected)
	require.Len(t, cleaned.Schedule.Interviews, candidates*meetings)
	require.Less(t, took, 4*time.Second, "cleaned in %v", took)
}
