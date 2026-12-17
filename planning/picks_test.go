package planning_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// among returns the requests of candidate c for n choices, numbered from
// first, among the same recruiters: n interviews among them, each recruiter
// met once at most.
func among(c, first, n int, recruiters ...int) []planning.Request {
	var out []planning.Request

	for k := range n {
		for _, h := range recruiters {
			out = append(out, planning.Request{Candidate: c, Recruiter: h, Choice: first + k})
		}
	}

	return out
}

// companies returns a problem of n recruiters, Company 1 and so on, free all
// day, and no candidate.
func companies(n int) *planning.Problem {
	p := &planning.Problem{}
	for h := range n {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("Company ", h+1)})
	}

	return p
}

func TestChoicesMayShareRecruiters(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 2, 0, 1, 2)

	require.NoError(t, p.Validate(dayOptions()))
}

func TestAChoiceNamesARecruiterOnce(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = append(among(0, 1, 2, 0, 1), planning.Request{Candidate: 0, Recruiter: 1, Choice: 2})

	require.EqualError(t, p.Validate(dayOptions()), "planning: Ada names Company 2 twice in one choice")
}

func TestARecruiterOfAChoiceIsNotMetOnTheirOwnAccountToo(t *testing.T) {
	t.Parallel()

	for name, requests := range map[string][]planning.Request{
		"after":  append(among(0, 1, 1, 0, 1), planning.Request{Candidate: 0, Recruiter: 1}),
		"before": append([]planning.Request{{Candidate: 0, Recruiter: 1}}, among(0, 1, 1, 0, 1)...),
	} {
		p := companies(2)
		p.Candidates = []planning.Candidate{{Name: "Ada"}}
		p.Requests = requests

		require.EqualError(t, p.Validate(dayOptions()), "planning: Ada must meet Company 2 twice outside meetings", name)
	}
}

func TestChoicesThatShareRecruitersAreSimple(t *testing.T) {
	t.Parallel()

	for want, change := range map[string]func(p *planning.Problem){
		"planning: Ada meets everybody together: no two choices of the same recruiters": func(p *planning.Problem) {
			p.Candidates[0].Together = true
		},
		"planning: Ada: a choice that shares recruiters with another is not optional": func(p *planning.Problem) {
			for i := range p.Requests {
				p.Requests[i].Optional = true
			}
		},
		"planning: Ada: a choice that shares recruiters with another brings nobody along, has no place and is the candidate's own": func(p *planning.Problem) {
			p.Requests[0].Place = "Lyon"
		},
	} {
		p := companies(3)
		p.Candidates = []planning.Candidate{{Name: "Ada"}}
		p.Requests = among(0, 1, 2, 0, 1, 2)
		change(p)

		require.EqualError(t, p.Validate(dayOptions()), want)
	}
}

// Two interviews among three companies: two different ones, whichever.
func TestTwoInterviewsAmongThreeCompanies(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Candidates = []planning.Candidate{{Name: "Ada"}, {Name: "Ben"}}
	p.Requests = append(among(0, 1, 2, 0, 1, 2), among(1, 1, 2, 0, 1, 2)...)
	o := dayOptions()

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 4)

	for c := range p.Candidates {
		met := map[int]bool{}

		for _, iv := range s.Interviews {
			if iv.Candidate == c {
				require.Len(t, iv.Recruiters, 1)
				require.False(t, met[iv.Recruiters[0]], "%s meets a company twice", p.Candidates[c].Name)
				met[iv.Recruiters[0]] = true
			}
		}

		require.Len(t, met, 2)
	}
}

// Three companies to meet among three: all of them, once each.
func TestEveryCompanyOfTheChoices(t *testing.T) {
	t.Parallel()

	p := companies(3)
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 3, 0, 1, 2)
	o := dayOptions()

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 3)
}

func TestTheSameCompanyForTwoChoicesIsRefused(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Candidates = []planning.Candidate{{Name: "Ada"}}
	p.Requests = among(0, 1, 2, 0, 1) // requests 0, 1 for the first choice, 2, 3 for the second
	o := dayOptions()

	s := &planning.Schedule{
		Interviews: []planning.Interview{
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0)},
			{Candidate: 0, Recruiters: []int{0}, Requests: []int{2}, Start: clock(10, 0), End: clock(11, 0)},
		},
		Unscheduled: []int{1, 3},
	}

	require.ErrorContains(t, planning.Check(p, o, s), "Ada meets Company 1 for two choices")

	s.Interviews[1].Recruiters, s.Interviews[1].Requests = []int{1}, []int{3}
	s.Unscheduled = []int{1, 2}

	require.NoError(t, planning.Check(p, o, s))
}

// A joint interview never holds the same company for two choices.
func TestAJointInterviewHoldsACompanyOnce(t *testing.T) {
	t.Parallel()

	p := companies(2)
	p.Candidates = []planning.Candidate{{Name: "Ada", Duration: time.Hour}}
	p.Requests = among(0, 1, 2, 0, 1)
	p.JointGroups = [][]int{{0, 1}}
	o := dayOptions()
	o.Day = []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}} // one interview: joint

	s, err := search(context.Background(), p, o)
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))
	require.Len(t, s.Interviews, 1)
	require.Equal(t, []int{0, 1}, s.Interviews[0].Recruiters)
}

// TestSharedChoicesAgainstBruteForce compares the search with the
// exhaustive search on small problems where the choices of a candidate
// share recruiters.
func TestSharedChoicesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 40) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomSharedChoices(rand.New(rand.NewPCG(seed, 62)))

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, objectives %v", seed, o.Objectives)
		})
	}
}

// randomSharedChoices returns a small problem whose candidates choose
// interviews among the same recruiters, twins or not, with joint groups now
// and then.
func randomSharedChoices(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := companies(3)

	for h := range p.Recruiters {
		p.Recruiters[h].Duration = []time.Duration{30 * time.Minute, time.Hour}[rnd.IntN(2)]
		if rnd.IntN(3) == 0 {
			p.Recruiters[h].Availability = []planning.Interval{{Start: clock(8, 0), End: clock(9, 30)}}
		}
	}

	p.Candidates = []planning.Candidate{{Name: "A", Priority: rnd.IntN(2)}, {Name: "B", Priority: rnd.IntN(2)}}

	switch rnd.IntN(3) { // A, as large as the exhaustive search allows
	case 0: // twins: two among the three
		p.Requests = among(0, 1, 2, 0, 1, 2)
	case 1: // two choices that share one recruiter
		p.Requests = append(among(0, 1, 1, 0, 1), among(0, 2, 1, 1, 2)...)
	default: // twins among two: both of them, in either order
		p.Requests = among(0, 1, 2, 0, 1)
	}

	if len(p.Requests) < 6 && rnd.IntN(2) == 0 { // B: one among two, or one recruiter
		p.Requests = append(p.Requests, among(1, 1, 1, 1, 2)...)
	} else {
		p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: rnd.IntN(3)})
	}

	if rnd.IntN(3) == 0 {
		p.JointGroups = [][]int{{0, 1, 2}}
	}

	scores := rnd.IntN(3) > 0
	if scores { // each candidate scores each recruiter, in all their choices
		for c := range p.Candidates {
			score := []int{1 + rnd.IntN(5), 1 + rnd.IntN(5), 1 + rnd.IntN(5)}

			for i := range p.Requests {
				if r := &p.Requests[i]; r.Candidate == c && r.Choice > 0 {
					r.Score = score[r.Recruiter]
				}
			}
		}
	}

	all := slices.DeleteFunc(withoutLater(withoutTeams(planning.AllObjectives())), func(obj planning.Objective) bool {
		return obj == planning.MaxCompleteCandidates
	})
	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	if rnd.IntN(3) == 0 { // a recruiter with room for one meeting, or two
		p.Recruiters[rnd.IntN(3)].MaxMeetings = 1 + rnd.IntN(2)
	}

	short := rnd.IntN(4) == 0
	if short { // a recruiter who came for two meetings
		h := rnd.IntN(3)
		p.Recruiters[h].MinMeetings = 2
		p.Recruiters[h].MaxMeetings = 0
	}

	first := []planning.Objective{planning.MaxCompleteCandidates}
	if short {
		first = []planning.Objective{planning.MinShortfall, planning.MaxCompleteCandidates}
	}
	if scores && rnd.IntN(2) == 0 { // the scores next, the one or the other first
		ranked := []planning.Objective{planning.MinRegret, planning.MinPreferences}
		rnd.Shuffle(2, func(i, j int) { ranked[i], ranked[j] = ranked[j], ranked[i] })
		first = append(first, ranked...)
		all = slices.DeleteFunc(all, func(obj planning.Objective) bool { return slices.Contains(ranked, obj) })
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, planning.NoLimit}[rnd.IntN(2)]},
		Objectives: append(first, all[:2+rnd.IntN(3)]...),
	}
}

// dayOptions plans one day, from 9:00 to 17:00, one hour by interview.
func dayOptions() planning.Options {
	return planning.Options{
		Day:      []planning.Interval{{Start: clock(9, 0), End: clock(17, 0)}},
		Duration: time.Hour,
		MaxGap:   planning.Gap{Duration: planning.NoLimit},
	}
}
