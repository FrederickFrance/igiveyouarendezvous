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

// teamServed are the objectives of the tests of the optional teams: the
// candidates served, then the meetings, then the members of the teams.
func teamServed() planning.Options {
	return planning.Options{Day: teamMorning, Objectives: []planning.Objective{
		planning.MaxCompleteCandidates, planning.MaxMeetings, planning.MaxTeamMembers,
	}}
}

// optionalTeam is teamProblem with the meeting with the team made optional
// (see Request.OptionalMeeting), and an interview Zoé needs with Solo, free
// all morning.
func optionalTeam(required []int, free [3][]planning.Interval) *planning.Problem {
	p := teamProblem(required, free)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Solo", Availability: teamMorning})

	for i := range p.Requests {
		p.Requests[i].OptionalMeeting = true
	}

	p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: 3})

	return p
}

// teamAt is an interview of Zoé at start with the members of the team among
// the first three requests of optionalTeam.
func teamAt(start time.Duration, members ...int) planning.Interview {
	return planning.Interview{Candidate: 0, Recruiters: members, Requests: members, Start: start, End: start + time.Hour}
}

// soloAt is the interview of Zoé with Solo, the fourth request of
// optionalTeam, at start.
func soloAt(start time.Duration) planning.Interview {
	return planning.Interview{Candidate: 0, Recruiters: []int{3}, Requests: []int{3}, Start: start, End: start + time.Hour}
}

// An optional meeting with a team takes place when the members it cannot
// do without are free, with those of the others who are too, and counts
// one meeting more: Zoé meets Solo, and the team on top.
func TestAnOptionalTeamIsMetWhenItCan(t *testing.T) {
	t.Parallel()

	p := optionalTeam([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, {}})
	o := teamServed()

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 2)
	require.Equal(t, 2, scoreOf(t, s, planning.MaxMeetings), "Solo, and the team as one")
	require.Equal(t, 2, scoreOf(t, s, planning.MaxTeamMembers), "the manager and Ana; Ben is away")
	require.Equal(t, 1, scoreOf(t, s, planning.MaxCompleteCandidates))
	require.Equal(t, []int{2}, s.Unscheduled, "only Ben")
}

// Without the manager, whom it cannot do without, the team is not met at
// all, though Ana is free: an optional meeting is held whole, or not. Zoé
// is served all the same, by Solo.
func TestAnOptionalTeamWithoutItsRequiredMemberIsNotMet(t *testing.T) {
	t.Parallel()

	p := optionalTeam([]int{0}, [3][]planning.Interval{{}, teamMorning, teamMorning})
	o := teamServed()

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 1)
	require.Equal(t, []int{3}, s.Interviews[0].Recruiters, "Solo alone, without Ana and Ben")
	require.Equal(t, 1, scoreOf(t, s, planning.MaxCompleteCandidates), "the team was not needed")
	require.Equal(t, 0, scoreOf(t, s, planning.MaxTeamMembers))
	require.Equal(t, []int{0, 1, 2}, s.Unscheduled)

	// Check holds the same line on its own: the team without its manager is
	// no meeting with it, and without the team Zoé is complete.
	require.ErrorContains(t, planning.Check(p, o, &planning.Schedule{
		Interviews: []planning.Interview{teamAt(clock(9, 0), 1, 2), soloAt(clock(10, 0))}, Unscheduled: []int{0},
	}), "Zoé meets Manager in one interview")
	require.NoError(t, planning.Check(p, o, &planning.Schedule{
		Interviews: []planning.Interview{soloAt(clock(10, 0))}, Unscheduled: []int{0, 1, 2},
	}))
}

// Not needed is not free: Zoé still has to meet Solo, without whom she is
// not served at all, and the team is never held for her on its own then.
func TestAnOptionalTeamDoesNotServeTheCandidate(t *testing.T) {
	t.Parallel()

	p := optionalTeam([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})
	p.Recruiters[3].Availability = []planning.Interval{}
	o := teamServed()

	s := searchPeriod(t, p, o)
	require.Empty(t, s.Interviews, "all or nothing: Solo is needed")

	require.ErrorContains(t, planning.Check(p, o, &planning.Schedule{
		Interviews: []planning.Interview{teamAt(clock(9, 0), 0, 1, 2)}, Unscheduled: []int{3},
	}), "Zoé is only partly served")
}

// A team met by any one of its members may be optional as well: whoever is
// free comes, and the meeting is not needed.
func TestAnOptionalTeamMetByAnyOne(t *testing.T) {
	t.Parallel()

	o := teamServed()

	s := searchPeriod(t, optionalTeam(nil, [3][]planning.Interval{{}, {}, teamMorning}), o)
	require.Len(t, s.Interviews, 2)
	require.Equal(t, 1, scoreOf(t, s, planning.MaxTeamMembers), "Ben alone is enough")

	s = searchPeriod(t, optionalTeam(nil, [3][]planning.Interval{{}, {}, {}}), o)
	require.Len(t, s.Interviews, 1, "nobody of the team: Solo all the same")
	require.Equal(t, 1, scoreOf(t, s, planning.MaxCompleteCandidates))
}

// A candidate whose only meeting is an optional team needs nothing: the
// team is a bonus, counted among the meetings and never as a candidate
// served, and such a candidate cannot be required.
func TestACandidateWithOnlyAnOptionalTeamNeedsNothing(t *testing.T) {
	t.Parallel()

	p := optionalTeam([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})
	p.Requests = p.Requests[:3]
	o := teamServed()

	s := searchPeriod(t, p, o)
	require.Len(t, s.Interviews, 1)
	require.Equal(t, 1, scoreOf(t, s, planning.MaxMeetings))
	require.Equal(t, 0, scoreOf(t, s, planning.MaxCompleteCandidates), "a bonus, not a candidate served")

	p.Candidates[0].Required = true
	require.EqualError(t, p.Validate(o), "planning: Zoé is required, and every one of their meetings is optional")
}

// Only a meeting with a team is optional as a whole, and the whole of it.
func TestOptionalTeamsAreChecked(t *testing.T) {
	t.Parallel()

	o := planning.Options{Day: teamMorning}
	free := [3][]planning.Interval{teamMorning, teamMorning, teamMorning}

	p := optionalTeam([]int{0}, free)
	require.NoError(t, p.Validate(o))

	p.Requests[3].OptionalMeeting = true
	require.EqualError(t, p.Validate(o), "planning: Zoé: only a meeting with a team is optional as a whole: for Solo, Optional says it")

	p = optionalTeam([]int{0}, free)
	p.Requests[1].OptionalMeeting = false
	require.EqualError(t, p.Validate(o), "planning: Zoé meets the team Manager, Ana and Ben: the meeting is optional for "+
		"some members and not for others: it is optional as a whole, or not at all")
}

// Only the meetings, the members of the teams and the fair shares count an
// optional team: without any of them among the objectives, it never takes
// place, and that is said.
func TestAnOptionalTeamWithoutItsObjectivesIsADoubt(t *testing.T) {
	t.Parallel()

	p := optionalTeam([]int{0, 1, 2}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})

	require.Empty(t, p.Doubts(planning.Options{Day: teamMorning}), "both are there by default")
	require.Empty(t, p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxMeetings}}))
	require.Empty(t, p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxTeamMembers}}))

	// fair-share counts a meeting with a team as one asked for, and holds it.
	fair := planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxFairShare}}
	require.Empty(t, p.Doubts(fair))

	s, err := planning.Search(t.Context(), p, fair, planning.SearchOptions{Seed: 1, Iterations: 300})
	require.NoError(t, err)
	require.NotEmpty(t, s.Interviews, "the team is met for fair-share")

	doubts := p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxCompleteCandidates}})
	require.Len(t, doubts, 1)
	require.Equal(t, `objectives: 1 optional meeting with a team (the first: Zoé with the team Manager, Ana and Ben) and `+
		`nothing to hold them for: a team costs the time of its members like anybody, and only "meetings", `+
		`"team-members" and "fair-share" count such a meeting — add one of them to the objectives, before those on the recruiters' `+
		`time, or these meetings never take place`, doubts[0].String())

	p.Candidates = append(p.Candidates, planning.Candidate{Name: "Yves"})
	for h := range 3 {
		p.Requests = append(p.Requests, planning.Request{Candidate: 1, Recruiter: h, Meeting: 1, Team: 1, OptionalMeeting: true})
	}

	doubts = p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxCompleteCandidates}})
	require.Len(t, doubts, 1)
	require.Contains(t, doubts[0].String(), "2 optional meetings with teams (the first: Zoé")

	// A team that is needed, whole, takes place for the candidates served:
	// nothing to say.
	p = teamProblem([]int{0, 1, 2}, [3][]planning.Interval{teamMorning, teamMorning, teamMorning})
	require.Empty(t, p.Doubts(planning.Options{Day: teamMorning, Objectives: []planning.Objective{planning.MaxCompleteCandidates}}))
}

// What is left to plan drops the optional team of a candidate served
// without it, keeps the whole of it for a candidate not served, and never
// asks again a member who missed a meeting with the team that took place,
// though the candidate, who needs nothing, is not complete: the meeting is
// over, and a member on their own would be no team.
func TestTheRemainingProblemOfOptionalTeams(t *testing.T) {
	t.Parallel()

	o := teamServed()

	p := optionalTeam([]int{0}, [3][]planning.Interval{{}, teamMorning, teamMorning})
	s := &planning.Schedule{Interviews: []planning.Interview{soloAt(clock(9, 0))}, Unscheduled: []int{0, 1, 2}}
	require.NoError(t, planning.Check(p, o, s))
	require.Empty(t, s.Remaining(p).Requests, "served without the team")

	s = &planning.Schedule{Unscheduled: []int{0, 1, 2, 3}}
	require.Len(t, s.Remaining(p).Requests, 4, "not served: the team with the rest")

	p = optionalTeam([]int{0}, [3][]planning.Interval{teamMorning, teamMorning, {}})
	p.Requests = p.Requests[:3]
	s = &planning.Schedule{Interviews: []planning.Interview{teamAt(clock(9, 0), 0, 1)}, Unscheduled: []int{2}}
	require.NoError(t, planning.Check(p, o, s))

	next := s.Remaining(p)
	require.Empty(t, next.Requests, "Ben is not asked again on his own")
	require.NoError(t, next.Validate(o))
}

// The search against every schedule there is, as for the teams, with the
// meeting with the team optional for some of the candidates, drawn apart
// so that the problems of TestTeamsAgainstBruteForce stay as they are.
func TestOptionalTeamsAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 30) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomTeam(rand.New(rand.NewPCG(seed, 47)))

			rnd := rand.New(rand.NewPCG(seed, 53))
			optional := make([]bool, len(p.Candidates))

			for c := range optional {
				optional[c] = rnd.IntN(2) == 0
			}

			for i := range p.Requests {
				if r := &p.Requests[i]; r.Team > 0 {
					r.OptionalMeeting = optional[r.Candidate]
				}
			}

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
