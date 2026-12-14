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

// teamProblem is a hiring team of three, Manager, Ana and Ben, met by one
// candidate; required lists the members the team cannot do without, nil
// for none: then any one of them is enough.
func teamProblem(required []int, free [3][]planning.Interval) *planning.Problem {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Manager", Availability: free[0]},
			{Name: "Ana", Availability: free[1]},
			{Name: "Ben", Availability: free[2]},
		},
		Candidates: []planning.Candidate{{Name: "Zoé"}},
		Teams:      [][]int{{0, 1, 2}},
	}

	for h := range 3 {
		optional := true

		for _, k := range required {
			optional = optional && k != h
		}

		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h, Meeting: 1, Team: 1, Optional: optional})
	}

	return p
}

// teamMorning is 9:00 to 12:00 of the first day.
var teamMorning = []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}

// scoreOf returns the value reached on objective obj.
func scoreOf(t *testing.T, s *planning.Schedule, obj planning.Objective) int {
	t.Helper()

	for _, sc := range s.Scores {
		if sc.Objective == obj {
			return sc.Value
		}
	}

	require.Failf(t, "no score", "%s is not among the objectives", obj)

	return 0
}

// The manager must be there; Ana comes since she is free, Ben does not since
// he is away all day. The team counts as one meeting, whatever its size, and
// team-members counts the two who came.
func TestATeamBringsAlongTheMembersWhoAreFree(t *testing.T) {
	t.Parallel()

	p := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, {}})
	o := planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxMeetings, planning.MaxTeamMembers}}

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 1)
	require.Equal(t, []int{0, 1}, s.Interviews[0].Recruiters, "the manager and Ana")
	require.Equal(t, 1, scoreOf(t, s, planning.MaxMeetings), "a team is one meeting")
	require.Equal(t, 2, scoreOf(t, s, planning.MaxTeamMembers))

	scores, err := planning.Evaluate(p, o, s)
	require.NoError(t, err)
	require.Equal(t, valuesOf(s.Scores), valuesOf(scores), "the search counts as Evaluate does")

	s = searchPeriod(t, p, planning.Options{Day: teamMorning})
	require.Equal(t, planning.MaxTeamMembers, s.Scores[len(s.Scores)-1].Objective, "last by default when a team is met")
}

// valuesOf returns the values of the scores.
func valuesOf(scores []planning.Score) []int {
	out := make([]int, len(scores))
	for i, sc := range scores {
		out[i] = sc.Value
	}

	return out
}

// Without the manager, who is away, a team that needs him is not met at all;
// a team that needs nobody in particular is met by whoever is free.
func TestATeamWithoutRequiredMembersIsMetByAnyOne(t *testing.T) {
	t.Parallel()

	away := [3][]planning.Interval{{}, {}, teamMorning} // only Ben is there

	s := searchPeriod(t, teamProblem([]int{0}, away), planning.Options{Day: teamMorning})
	require.Empty(t, s.Interviews, "the manager is needed")

	s = searchPeriod(t, teamProblem(nil, away), planning.Options{Day: teamMorning})
	require.Len(t, s.Interviews, 1)
	require.Equal(t, []int{2}, s.Interviews[0].Recruiters, "Ben alone is enough")
	require.Equal(t, 1, scoreOf(t, s, planning.MaxTeamMembers))

	s = searchPeriod(t, teamProblem(nil, [3][]planning.Interval{{}, {}, {}}), planning.Options{Day: teamMorning})
	require.Empty(t, s.Interviews, "nobody: the team is not met")
	require.Len(t, s.Unscheduled, 3)
}

// A member the team can do without comes only where nothing that comes
// before team-members is the worse for it: Ana, who has no other interview,
// would make one more recruiter come in, and recruiters comes first by
// default. Put team-members before it, and she comes.
func TestATeamMemberNeverCostsWhatComesFirst(t *testing.T) {
	t.Parallel()

	p := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, {}})

	s := searchPeriod(t, p, planning.Options{Day: teamMorning, Objectives: []planning.Objective{
		planning.MaxMeetings, planning.MinRecruiters, planning.MaxTeamMembers,
	}})
	require.Equal(t, []int{0}, s.Interviews[0].Recruiters, "Ana stays away: one recruiter less")

	s = searchPeriod(t, p, planning.Options{Day: teamMorning, Objectives: []planning.Objective{
		planning.MaxMeetings, planning.MaxTeamMembers, planning.MinRecruiters,
	}})
	require.Equal(t, []int{0, 1}, s.Interviews[0].Recruiters, "team-members first: Ana comes")
}

// The teams and the requests to meet them are checked before anything is
// planned.
func TestTeamsAreChecked(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: teamMorning}

	for name, tc := range map[string]struct {
		change func(*planning.Problem)
		msg    string
	}{
		"empty team": {func(p *planning.Problem) { p.Teams = append(p.Teams, nil) }, "planning: team 2 has no members"},
		"repeated member": {func(p *planning.Problem) { p.Teams[0] = []int{0, 1, 1} },
			"planning: team 1: unknown or repeated recruiter"},
		"unknown team": {func(p *planning.Problem) { p.Requests[0].Team = 3 }, "planning: request 0: unknown team 3"},
		"not a member": {func(p *planning.Problem) { p.Teams[0] = []int{1, 2} },
			"planning: Zoé: Manager is not a member of the team Ana and Ben"},
		"outside a meeting": {func(p *planning.Problem) { p.Requests[0].Meeting = 0 },
			"planning: Zoé meets the team Manager, Ana and Ben outside a meeting: a team is met as one"},
		"with a choice": {func(p *planning.Problem) { p.Requests[1].Choice = 1 },
			"planning: Zoé: a team takes no choice, nobody along and no place of its own"},
		"met together": {func(p *planning.Problem) { p.Candidates[0].Together = true },
			"planning: Zoé meets everybody together, and cannot meet a team"},
		"a member missing": {func(p *planning.Problem) { p.Requests = p.Requests[:2] },
			"planning: Zoé meets the team Manager, Ana and Ben: one request for each member, no more, no less"},
		"somebody else in the meeting": {func(p *planning.Problem) {
			p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Chloé"})
			p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 3, Meeting: 1})
		}, "planning: Zoé: a meeting with a team holds its members and nobody else, not Chloé"},
		"two teams in one meeting": {func(p *planning.Problem) {
			p.Teams = append(p.Teams, []int{0, 1, 2})
			p.Requests[2].Team = 2
		}, "planning: Zoé meets two teams in one meeting"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})
			tc.change(p)
			require.EqualError(t, p.Validate(o), tc.msg)
		})
	}
}

// Without team-members among the objectives, the members a team can do
// without never come: that is said, as it is for the guests.
func TestATeamWithoutItsObjectiveIsADoubt(t *testing.T) {
	t.Parallel()

	p := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})

	require.Empty(t, p.Doubts(planning.Options{Day: teamMorning}), "team-members is there by default")

	doubts := p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxMeetings}})
	require.Len(t, doubts, 1)
	require.Contains(t, doubts[0].String(), `the first: Zoé with Ana`)
	require.Contains(t, doubts[0].String(), `only "team-members" counts them`)
}

// What is left to plan keeps the teams, and drops the members who missed a
// team met: the meeting took place.
func TestTheRemainingProblemKeepsTheTeams(t *testing.T) {
	t.Parallel()

	p := teamProblem([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, {}})
	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Yves", Duration: 2 * time.Hour})

	for h := range 3 {
		p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: h, Meeting: 1, Team: 1, Optional: h != 0})
	}

	o := planning.Options{Day: teamMorning, Duration: 2 * time.Hour}
	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 1, "the manager has room for one of them")

	next := s.Remaining(p)
	require.Equal(t, p.Teams, next.Teams)
	require.Len(t, next.Requests, 3, "the team of the one not met, and nothing of the one met")
	require.NoError(t, next.Validate(o))
}

// sittingTeam is a team of Ana, who receives three candidates at once, and
// Ben, who receives two: together, they have room for two. Ana is needed;
// Ben comes when he can. n candidates of one track meet the team.
func sittingTeam(n int) *planning.Problem {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana", Capacity: 3}, {Name: "Ben", Capacity: 2}},
		Teams:      [][]int{{0, 1}},
	}

	for c := range n {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('A' + c))})
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: 0, Meeting: 1, Team: 1},
			planning.Request{Candidate: c, Recruiter: 1, Meeting: 1, Team: 1, Optional: true})
	}

	return p
}

// sittingsOf groups the interviews of a schedule by start and recruiters.
func sittingsOf(s *planning.Schedule) map[string][]int {
	out := map[string][]int{}

	for _, iv := range s.Interviews {
		k := fmt.Sprint(iv.Start, iv.Recruiters)
		out[k] = append(out[k], iv.Candidate)
	}

	return out
}

// A team seats as many candidates as all its members present can receive:
// with Ben, two at most; without him, as many as Ana, three. The recruiters'
// time first: Ana receives the three alone, in one sitting. The members
// first: Ben comes to both sittings, of two and of one.
func TestATeamSeatsWhatItsMembersCanAllReceive(t *testing.T) {
	t.Parallel()

	p := sittingTeam(3)
	day := []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}

	s := searchPeriod(t, p, planning.Options{Day: day, Objectives: []planning.Objective{
		planning.MaxMeetings, planning.MinRecruiterSpan, planning.MaxTeamMembers,
	}})
	require.Len(t, sittingsOf(s), 1, "one sitting: %v", sittingsOf(s))

	for k, seated := range sittingsOf(s) {
		require.Len(t, seated, 3, k)
		require.Contains(t, k, "[0]", "Ana alone has room for three")
	}

	s = searchPeriod(t, p, planning.Options{Day: day, Objectives: []planning.Objective{
		planning.MaxMeetings, planning.MaxTeamMembers, planning.MinRecruiterSpan,
	}})
	require.Equal(t, 6, scoreOf(t, s, planning.MaxTeamMembers), "Ben meets everybody")
	require.Len(t, sittingsOf(s), 2, "two sittings with Ben: %v", sittingsOf(s))

	for k, seated := range sittingsOf(s) {
		require.LessOrEqual(t, len(seated), 2, k)
		require.Contains(t, k, "[0 1]")
	}
}

// The check counts the seats of a team: what both members present can
// receive, and only the same members of the same team sit together.
func TestCheckCountsTheSeatsOfATeam(t *testing.T) {
	t.Parallel()

	p := sittingTeam(3)
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}}}

	at := func(c int, recruiters ...int) planning.Interview {
		requests := []int{2 * c}
		if len(recruiters) > 1 {
			requests = append(requests, 2*c+1)
		}

		return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: clock(9, 0), End: clock(10, 0)}
	}

	s := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, 1), at(1, 0, 1), at(2, 0, 1)}}
	require.EqualError(t, planning.Check(p, o, s), "Ana and Ben receive 3 candidates at 09:00, and have room for 2 together")

	// Four are more than either can receive: the room of the team is still
	// two, whichever member is looked at first.
	s = &planning.Schedule{Interviews: []planning.Interview{at(0, 0, 1), at(1, 0, 1), at(2, 0, 1), at(3, 0, 1)}}
	require.EqualError(t, planning.Check(sittingTeam(4), o, s), "Ana and Ben receive 4 candidates at 09:00, and have room for 2 together")

	s = &planning.Schedule{Interviews: []planning.Interview{at(0, 0, 1), at(1, 0), at(2, 0)}, Unscheduled: []int{3, 5}}
	require.EqualError(t, planning.Check(p, o, s), "Ana receives A and B at once, with others each time")

	s = &planning.Schedule{Interviews: []planning.Interview{at(0, 0), at(1, 0), at(2, 0)}, Unscheduled: []int{1, 3, 5}}
	require.NoError(t, planning.Check(p, o, s), "Ana alone has room for three")
}

// A team sitting kept from a schedule announced may be joined, with its
// members and no others, and as far as they can all receive: in the only
// hour there is, A announced to Ana and Ben is joined by one more, Ben
// having room for two; announced to Ana alone, by both others, without Ben.
func TestAFixedTeamSittingMayBeJoined(t *testing.T) {
	t.Parallel()

	p := sittingTeam(3)
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 0)}}}

	for _, c := range []struct {
		recruiters []int
		seated     int
	}{{[]int{0, 1}, 2}, {[]int{0}, 3}} {
		requests := []int{0, 1}[:len(c.recruiters)]
		start := &planning.Schedule{Interviews: []planning.Interview{{
			Candidate: 0, Recruiters: c.recruiters, Requests: requests, Start: clock(9, 0), End: clock(10, 0), Fixed: true,
		}}}

		for seed := range uint64(3) {
			s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 500, Workers: 1, Start: start})
			require.NoError(t, err)
			require.NoError(t, planning.Check(p, o, s))
			require.Len(t, s.Interviews, c.seated, "seed %d, A with %v: %v", seed, c.recruiters, sittingsOf(s))
			require.Len(t, sittingsOf(s), 1, "seed %d: one sitting, A's", seed)
			require.Contains(t, sittingsOf(s), fmt.Sprint(clock(9, 0), c.recruiters), "seed %d", seed)
		}
	}
}

// TestTeamsAgainstBruteForce draws small mornings where two or three
// candidates meet a team of Ana and Ben, each of whom receives one to three
// at once, the team needing Ana, Ben, both or any of them; and compares
// the search with every schedule there is, on objectives drawn with the
// meetings first and the members of the teams among the others.
func TestTeamsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomTeam(rand.New(rand.NewPCG(seed, 47)))
			require.NoError(t, p.Validate(o), "seed %d", seed)

			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // generous: the race detector is slow
			s, err := search(ctx, p, o)

			cancel()

			require.NoError(t, err, "seed %d, options %+v, problem %+v", seed, o, p)
			require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

			best := bestSchedule(t, p, o)
			requireBest(t, best, s.Scores, "seed %d, options %+v, problem %+v", seed, o, p)

			for i, sc := range s.Scores {
				if sc.Bound != 0 {
					require.LessOrEqual(t, best.values[i], sc.Bound, "seed %d, %v: the best schedule beats the bound", seed, sc.Objective)
				}
			}
		})
	}
}

// randomTeam draws a morning of half hours where a team of Ana and Ben
// receives two or three candidates of two tracks, Ana and Ben each seating
// one to three at once; the team needs Ana, Ben, both, or any one of
// them. A candidate in two also meets Solo, alone, while the requests stay
// few enough for the exhaustive search. The meetings come first among the
// objectives, then any order, the members of the teams included.
func randomTeam(rnd *rand.Rand) (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Recruiters: []planning.Recruiter{
			{Name: "Ana", Duration: 30 * time.Minute, Capacity: 1 + rnd.IntN(3)},
			{Name: "Ben", Duration: 30 * time.Minute, Capacity: 1 + rnd.IntN(3)},
			{Name: "Solo", Duration: 30 * time.Minute},
		},
		Teams: [][]int{{0, 1}},
	}

	needs := [][]bool{{true, false}, {false, true}, {true, true}, {false, false}}[rnd.IntN(4)]

	for c := range 2 + rnd.IntN(2) {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c)), Track: []string{"", "other"}[rnd.IntN(2)]})

		for h := range 2 {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Meeting: 1, Team: 1, Optional: !needs[h]})
		}

		if rnd.IntN(2) == 0 && len(p.Requests) < 6 { // six requests keep the exhaustive search short
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 2})
		}
	}

	all := withoutLater(planning.AllObjectives())
	rnd.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })

	for i, obj := range all {
		if obj == planning.MaxMeetings {
			all[0], all[i] = all[i], all[0]

			break
		}
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(10+rnd.IntN(2), 30)}},
		MaxGap:     planning.Gap{Duration: []time.Duration{0, 30 * time.Minute, planning.NoLimit}[rnd.IntN(3)]},
		Rooms:      rnd.IntN(3),
		Objectives: all[:2+rnd.IntN(5)],
	}
}

// Two teams of the same members are two teams, met for two things: their
// candidates never sit together, of one track as they may be, though one
// sitting would spare the members an hour.
func TestTwoTeamsOfTheSameMembersSitApart(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana", Capacity: 3}, {Name: "Ben", Capacity: 3}},
		Teams:      [][]int{{0, 1}, {0, 1}},
	}

	for c, team := range []int{1, 1, 2} {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('A' + c))})

		for h := range 2 {
			p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: h, Meeting: 1, Team: team})
		}
	}

	s := searchPeriod(t, p, planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(12, 0)}},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	})
	require.Len(t, s.Interviews, 3)
	require.Len(t, sittingsOf(s), 2, "one sitting per team: %v", sittingsOf(s))
}

// A team is met in one interview, as any meeting: when every member is
// optional, any one of them is enough, but two interviews with one member
// each are the team met twice, and Check refuses them — as the search never
// makes them. It once let them through, and the exhaustive comparisons took
// such a schedule for a best the search could not reach.
func TestCheckHoldsATeamInOneInterview(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana", Duration: 30 * time.Minute}, {Name: "Ben", Duration: 30 * time.Minute}},
		Candidates: []planning.Candidate{{Name: "b"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Team: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Team: 1, Optional: true},
		},
		Teams: [][]int{{0, 1}},
	}
	o := planning.Options{Day: []planning.Interval{{Start: clock(9, 0), End: clock(10, 30)}}}

	at := func(h, r int, start time.Duration) planning.Interview {
		return planning.Interview{Candidate: 0, Recruiters: []int{h}, Requests: []int{r}, Start: start, End: start + 30*time.Minute}
	}

	both := &planning.Schedule{Interviews: []planning.Interview{{Candidate: 0, Recruiters: []int{0, 1}, Requests: []int{0, 1}, Start: clock(9, 0), End: clock(9, 30)}}}
	require.NoError(t, planning.Check(p, o, both))

	one := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, clock(9, 0))}, Unscheduled: []int{1}}
	require.NoError(t, planning.Check(p, o, one), "one member is enough")

	split := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, clock(9, 0)), at(1, 1, clock(9, 30))}}
	require.EqualError(t, planning.Check(p, o, split), "b has meeting 1 in two interviews: a meeting is held in one")
}

// A team met in two pieces, one member in each, in a schedule to start from
// is not kept, even fixed: the search holds the meeting once.
func TestATeamFixedInTwoPiecesIsPlannedAgain(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ana", Duration: 30 * time.Minute}, {Name: "Ben", Duration: 30 * time.Minute}},
		Candidates: []planning.Candidate{{Name: "b"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Meeting: 1, Team: 1, Optional: true},
			{Candidate: 0, Recruiter: 1, Meeting: 1, Team: 1, Optional: true},
		},
		Teams: [][]int{{0, 1}},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(10, 30)}},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MaxTeamMembers},
	}

	for _, fixed := range []bool{false, true} {
		at := func(h, r int, start time.Duration) planning.Interview {
			return planning.Interview{Candidate: 0, Recruiters: []int{h}, Requests: []int{r}, Start: start, End: start + 30*time.Minute, Fixed: fixed}
		}
		split := &planning.Schedule{Interviews: []planning.Interview{at(0, 0, clock(9, 0)), at(1, 1, clock(9, 30))}}

		cl, err := planning.Clean(p, o, split)
		require.NoError(t, err)
		require.Empty(t, cl.Schedule.Interviews, "fixed %v", fixed)

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 200, Start: split})
		require.NoError(t, err)
		require.NoError(t, planning.Check(p, o, s))
		require.Len(t, s.Interviews, 1, "fixed %v: the team in one interview", fixed)
		require.Equal(t, []int{0, 1}, s.Interviews[0].Recruiters, "fixed %v", fixed)
	}
}
