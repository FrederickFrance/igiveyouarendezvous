package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// scored returns a problem where each candidate has one interview among
// the companies, with the scores of their row; every company has one hour,
// the only one of the day.
func scored(names []string, scores [][]int) (*planning.Problem, planning.Options) {
	p := companies(len(scores[0]))
	for c, row := range scores {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: names[c]})

		for h, sc := range row {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Choice: 1, Score: sc})
		}
	}

	o := dayOptions()
	o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}

	return p, o
}

// companyOf returns the company each candidate meets, -1 for none.
func companyOf(p *planning.Problem, s *planning.Schedule) []int {
	out := make([]int, len(p.Candidates))
	for c := range out {
		out[c] = -1
	}

	for _, iv := range s.Interviews {
		out[iv.Candidate] = iv.Recruiters[0]
	}

	return out
}

var (
	trio       = []string{"Ada", "Ben", "Cleo"}
	trioScores = [][]int{{3, 4, 1}, {5, 1, 3}, {4, 1, 4}}
)

func TestTheBestScoresAltogether(t *testing.T) {
	t.Parallel()

	p, o := scored(trio, trioScores)
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinPreferences, planning.MinRegret}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{2, 1, 0}, companyOf(p, s)) // 1 + 1 + 4: Cleo gets what she likes least

	require.Equal(t, planning.Score{Objective: planning.MinPreferences, Value: 6, Bound: 3}, s.Scores[1])

	// The regrets of 4 (Ben could get his worst score, 5) down to 1: Cleo
	// alone, with 3.
	require.Equal(t, []planning.Score{
		{Objective: planning.MinRegret, Regret: 4, Value: 0},
		{Objective: planning.MinRegret, Regret: 3, Value: 1},
		{Objective: planning.MinRegret, Regret: 2, Value: 0},
		{Objective: planning.MinRegret, Regret: 1, Value: 0},
	}, clearProofs(s.Scores[2:6]))
}

func TestTheLeastRegretFirst(t *testing.T) {
	t.Parallel()

	p, o := scored(trio, trioScores)
	o.Objectives = []planning.Objective{planning.MaxCompleteCandidates, planning.MinRegret, planning.MinPreferences}

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Equal(t, []int{0, 2, 1}, companyOf(p, s)) // Ada and Ben 2 each above their best, rather than Cleo 3

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, 7, scores[len(scores)-1].Value)
}

// Nothing held counts the worst scores: a candidate is better served by
// what they like least than by nothing.
func TestAnUnservedCandidateCountsTheWorstScores(t *testing.T) {
	t.Parallel()

	p, o := scored([]string{"Ada"}, [][]int{{5, 4}})
	o.Objectives = []planning.Objective{planning.MinPreferences}

	s, err := planning.Evaluate(p, o, &planning.Schedule{Unscheduled: []int{0, 1}})
	require.NoError(t, err)
	require.Equal(t, 5, s[0].Value)

	sched, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.Equal(t, []int{1}, companyOf(p, sched))
	require.Equal(t, 4, sched.Scores[0].Value)
	require.True(t, sched.Scores[0].Proven, "4 is Ada's best")
}

func TestTheScoresOfAChoice(t *testing.T) {
	t.Parallel()

	for want, change := range map[string]func(p *planning.Problem){
		"planning: Ada gives Company 1 the score 100: from 1, the best, to 99": func(p *planning.Problem) {
			p.Requests[0].Score = 100
		},
		"planning: Ada gives Company 1 the score -1: from 1, the best, to 99": func(p *planning.Problem) {
			p.Requests[0].Score = -1
		},
		"planning: Ada: Company 2 has a score in a choice where Company 1 has none: all of them, or none": func(p *planning.Problem) {
			p.Requests[0].Score = 0
		},
		"planning: Ada gives Company 1 a score outside a choice: scores tell the alternatives of a choice apart": func(p *planning.Problem) {
			p.Requests = p.Requests[:1]
			p.Requests[0].Choice = 0
		},
		"planning: Ada gives Company 1 a score in a choice that is optional or of an organisation: a choice with scores is the candidate's own, and needed": func(p *planning.Problem) {
			p.Requests[0].Optional, p.Requests[1].Optional = true, true
		},
	} {
		p, o := scored([]string{"Ada"}, [][]int{{2, 3}})
		change(p)

		require.EqualError(t, p.Validate(o), want)
	}
}

// clearProofs returns scores without what says whether they are proven.
func clearProofs(scores []planning.Score) []planning.Score {
	out := make([]planning.Score, len(scores))
	for i, sc := range scores {
		sc.Proven = false
		out[i] = sc
	}

	return out
}

// MinRegret stands for a level per regret: scores up to 99 may make more
// than it takes, and the error says so.
func TestTheRegretsHaveTheirLevels(t *testing.T) {
	t.Parallel()

	p := companies(5)
	p.Candidates = []planning.Candidate{{Name: "Ada"}}

	for ch := 1; ch <= 4; ch++ { // four of five: at worst 4 × 99, at best 4 × 1
		for h, sc := range []int{1, 1, 1, 1, 99} {
			p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h, Choice: ch, Score: sc})
		}
	}

	o := dayOptions()
	o.Objectives = []planning.Objective{planning.MinRegret}

	require.EqualError(t, p.Validate(o), "planning: a candidate may have a regret of 392, which makes regret stand for "+
		"as many levels, 256 at most: give lower scores")

	o.Objectives = []planning.Objective{planning.MinPreferences}
	require.NoError(t, p.Validate(o), "the sum has no levels")
}
