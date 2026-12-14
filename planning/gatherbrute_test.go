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

// TestJuriesAgainstBruteForce compares Search with an exhaustive search on
// small random problems where the candidates choose among juries that sit
// in different rooms, and the places count: the problems where the search
// first sends each candidate to a room, and keeps them there for a while.
//
// A room chosen badly, or kept for too long, shows here as a schedule that
// is not the best; a candidate sent to a room for an interview that was
// never a choice, as one who is left out.
//
// These problems are the longest to search exhaustively, so an ordinary run
// plays few of them, and the deep run the many.
func TestJuriesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 10) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomJuries(rand.New(rand.NewPCG(seed, 29)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			best := bestSchedule(t, p, o)

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
				}
			}
		})
	}
}

// randomJuries draws a morning of defences: two or three juries, each in
// its room, some of two members, and three candidates, one or two of them
// with a supervisor. Most candidates choose their jury; some are heard by
// everybody at once, some meet their supervisor apart, at the office or
// anywhere; one, now and then, has no choice of jury, and a supervisor, now
// and then, sits in a jury too. It is kept small for the exhaustive search:
// seven requests at most, four starts.
func randomJuries(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	rooms := []string{"A", "B", "C"}[:2+rnd.IntN(2)]

	p := &planning.Problem{
		Travel: planning.Travel{
			Default:  new([]time.Duration{0, 30 * time.Minute, time.Hour}[rnd.IntN(3)]),
			Journeys: []planning.Journey{{From: "A", To: "B", Duration: 30 * time.Minute}},
		},
	}

	sitting := func() []planning.Interval {
		from := rnd.IntN(2)

		return []planning.Interval{{Start: clock(8, 0) + time.Duration(from)*30*time.Minute, End: clock(8, 0) + time.Duration(from+2+rnd.IntN(2))*30*time.Minute}}
	}

	juries := make([]planning.Request, len(rooms)) // what a candidate asks of each jury
	for j, room := range rooms {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Jury " + room})
		juries[j] = planning.Request{Recruiter: len(p.Recruiters) - 1, Choice: 1, Place: room, Availability: sitting()}

		if rnd.IntN(3) == 0 { // a second member
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Member " + room})
			juries[j].With = []int{len(p.Recruiters) - 1}
		}
	}

	supervisors := len(p.Recruiters)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Sup 1"}, planning.Recruiter{Name: "Sup 2"})

	supervised := 0

	for c := range 3 {
		cand := planning.Candidate{Name: fmt.Sprint("Student ", c+1), Duration: 30 * time.Minute, Together: rnd.IntN(2) == 0}
		if !cand.Together && rnd.IntN(3) == 0 {
			cand.Place = "office"
		}

		if supervised < 1 || supervised < 2 && rnd.IntN(3) == 0 { // the first always: somebody to gather for
			supervised++

			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: supervisors + rnd.IntN(2)})
		}

		asked := rnd.Perm(len(rooms))[:2]
		if rnd.IntN(6) == 0 { // no choice of jury
			asked = asked[:1]
		}

		for _, j := range asked {
			req := juries[j]
			req.Candidate = c
			p.Requests = append(p.Requests, req)
		}

		p.Candidates = append(p.Candidates, cand)
	}

	// The candidates served first, then the places, among one or two of
	// the objectives that a change of room in the day harms, in any order.
	after := []planning.Objective{planning.MinRecruiterPlaces}
	harmed := []planning.Objective{planning.MinRecruiterVisits, planning.MinRecruiterBreaks, planning.MinRecruiterIdle, planning.MinRecruiterSpan}

	rnd.Shuffle(len(harmed), func(i, j int) { harmed[i], harmed[j] = harmed[j], harmed[i] })
	after = append(after, harmed[:rnd.IntN(3)]...)
	rnd.Shuffle(len(after), func(i, j int) { after[i], after[j] = after[j], after[i] })

	first := []planning.Objective{planning.MaxCompleteCandidates, planning.MaxMeetings}[rnd.IntN(2)]

	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, planning.NoLimit, planning.NoLimit}[rnd.IntN(3)]},
		Objectives: append([]planning.Objective{first}, after...),
	}

	// Now and then, a supervisor sits in one of the juries as well: met on
	// their own and in the jury, in one interview for a candidate heard by
	// everybody at once. Drawn last, so that the rest of the problem is the
	// one the seed always drew.
	var members []int

	for j := range juries {
		members = append(members, juries[j].With...)
	}

	if len(members) > 0 && rnd.IntN(3) == 0 {
		for r := range p.Requests {
			if p.Requests[r].Recruiter >= supervisors {
				p.Requests[r].Recruiter = members[rnd.IntN(len(members))]

				break
			}
		}
	}

	return p, o
}
