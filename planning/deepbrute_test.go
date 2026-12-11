package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// TestDeepAgainstBruteForce compares Search with an exhaustive search on
// small random problems made for the bound on the time left (see
// reachable): one candidate with many meetings, recruiters there for half
// of the morning, meetings back to back or not, and joint interviews that
// hold two meetings at once. A bound that cut a placement that exists shows
// here as a schedule that is not the best.
func TestDeepAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 40) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomDeep(rand.New(rand.NewPCG(seed, 31)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d", seed)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best, _ := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)
		})
	}
}

// randomDeep draws a morning from 8:00 to 11:00 with half-hour meetings (a
// length of the candidates, which the exhaustive search reads):
// five recruiters, each there all morning, until 9:30 or from 9:30; one
// candidate who meets three to five of them, and one who meets one when
// there is room, six meetings at most for the exhaustive search.
func randomDeep(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	halves := [][]planning.Interval{
		nil,
		{{Start: clock(8, 0), End: clock(9, 30)}},
		{{Start: clock(9, 30), End: clock(11, 0)}},
	}

	p := &planning.Problem{}
	for h := range 5 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("R", h+1), Availability: halves[rnd.IntN(3)]})
	}

	deep := 3 + rnd.IntN(3)
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Deep", Duration: 30 * time.Minute})

	for _, h := range rnd.Perm(5)[:deep] {
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h})
	}

	if deep < 5 || rnd.IntN(2) == 0 {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: "Other", Duration: 30 * time.Minute})
		p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: rnd.IntN(5)})
	}

	if rnd.IntN(3) == 0 { // two recruiters who may hear a candidate together
		pair := rnd.Perm(5)[:2]
		p.JointGroups = [][]int{pair}
	}

	all := withoutFairShare(withoutTeams(planning.AllObjectives()))
	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	first := []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings}[rnd.IntN(2)]
	objectives, n := []planning.Objective{first}, 2+rnd.IntN(3)

	for _, obj := range all {
		if obj != first && len(objectives) < n {
			objectives = append(objectives, obj)
		}
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, 0, 30 * time.Minute, planning.NoLimit}[rnd.IntN(4)]},
		Objectives: objectives,
	}
}
