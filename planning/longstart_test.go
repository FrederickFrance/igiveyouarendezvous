package planning_test

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// longProfile is the default profile with the long start.
func longProfile() *planning.Profile {
	pr := planning.DefaultProfile()
	pr.LongStart = true

	return &pr
}

// The default profile has no long start, and no profile built in has one.
func TestTheLongStartIsOffByDefault(t *testing.T) {
	t.Parallel()

	for _, pr := range planning.Profiles() {
		require.False(t, pr.LongStart, pr.Name)
	}
}

// When every meeting lasts the same, the long start is the usual one: the
// same schedule, and the same moves tried, made and kept, on one grid or
// two, with one worker or several.
func TestTheLongStartChangesNothingWhenEveryMeetingLastsTheSame(t *testing.T) {
	t.Parallel()

	for _, paused := range []bool{false, true} {
		for _, workers := range []int{1, 2} {
			for seed := range uint64(4) {
				p, o := tightHour(t, paused)
				so := planning.SearchOptions{Seed: seed, Iterations: 400, Workers: workers}
				usual := profileSearched(t, p, o, so)
				counts := moved(t, p, o, so)

				so.Profile = longProfile()
				long := profileSearched(t, p, o, so)

				require.Equal(t, usual.Interviews, long.Interviews, "paused %v, %d workers, seed %d", paused, workers, seed)
				require.Equal(t, usual.Scores, long.Scores)
				require.Equal(t, counts, moved(t, p, o, so), "paused %v, %d workers, seed %d: move for move", paused, workers, seed)
			}
		}
	}
}

// The long start is for an empty schedule: a search that resumes from a
// schedule, or that holds a fixed interview, starts as it does without it,
// move for move.
func TestTheLongStartIsOnlyForAnEmptySchedule(t *testing.T) {
	t.Parallel()

	for seed := range uint64(8) {
		p, o := planning.MixedLengths(rand.New(rand.NewPCG(seed, 64)), planning.Gap{Duration: planning.NoLimit})

		first, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: seed, Iterations: 30, Workers: 1})
		require.NoError(t, err)
		require.NotEmpty(t, first.Interviews)

		// The whole plan of one candidate, fixed: a part of it would be refused.
		one := &planning.Schedule{}

		for _, iv := range first.Interviews {
			if iv.Candidate == first.Interviews[0].Candidate {
				iv.Fixed = true
				one.Interviews = append(one.Interviews, iv)
			}
		}

		for name, start := range map[string]*planning.Schedule{"resumed": first, "fixed": one} {
			so := planning.SearchOptions{Seed: seed, Iterations: 200, Workers: 1, Start: start}
			usual := profileSearched(t, p, o, so)
			counts := moved(t, p, o, so)

			so.Profile = longProfile()
			long := profileSearched(t, p, o, so)

			require.Equal(t, usual.Interviews, long.Interviews, "%s, seed %d", name, seed)
			require.Equal(t, counts, moved(t, p, o, so), "%s, seed %d: move for move", name, seed)
		}
	}
}

// A schedule to start from of which the search keeps nothing is an empty
// one: the long start is made, as without it.
func TestTheLongStartIsMadeFromAScheduleOfWhichNothingIsKept(t *testing.T) {
	t.Parallel()

	for seed := range uint64(6) {
		p, o := planning.MixedLengths(rand.New(rand.NewPCG(seed, 64)), planning.Gap{Duration: planning.NoLimit})
		so := planning.SearchOptions{Seed: seed, Iterations: 100, Workers: 1, Profile: longProfile()}
		from := profileSearched(t, p, o, so)

		so.Start = &planning.Schedule{}
		require.Equal(t, from.Interviews, profileSearched(t, p, o, so).Interviews, "seed %d", seed)
	}
}

// With the long start, the search gives a schedule that holds the rules,
// the same run after run, whatever the gaps of the candidates, with one
// worker or several; it tells each score once and the result last; and
// candidates do start from the plan of the long problem.
func TestTheLongStartGivesAValidScheduleRunAfterRun(t *testing.T) {
	t.Parallel()

	for _, gap := range []time.Duration{0, 15 * time.Minute, time.Hour, planning.NoLimit} {
		kept := 0

		for _, workers := range []int{1, 3} {
			for seed := range uint64(8) {
				p, o := planning.MixedLengths(rand.New(rand.NewPCG(seed, 65)), planning.Gap{Duration: gap})
				so := planning.SearchOptions{Seed: seed, Iterations: 300, Workers: workers, Profile: longProfile()}

				reports, s := told(t, p, o, so)
				require.NoError(t, planning.Check(p, o, s), "gap %v, %d workers, seed %d", gap, workers, seed)
				requireToldOnce(t, reports, s, "gap %v, %d workers, seed %d", gap, workers, seed)

				again := profileSearched(t, p, o, so)
				require.Equal(t, s.Interviews, again.Interviews, "gap %v, %d workers, seed %d: run after run", gap, workers, seed)

				// The start: what one move leaves of it.
				so.Iterations = 1
				require.NoError(t, planning.Check(p, o, profileSearched(t, p, o, so)))

				kept += planning.LongKept(t, p, o, seed)
			}
		}

		require.Positive(t, kept, "gap %v: candidates who start from the plan of the long problem", gap)
	}
}

// Whatever the problem holds — guests, teams, juries, sittings, desks,
// choices, periods of several days — the search with the long start gives
// a schedule that holds its rules, once the meetings have two lengths: a
// recruiter's last half as long as the others', or else a candidate's.
// And the long start does act there: candidates keep the plan of the long
// problem, in every kind of problem but one, named below.
func TestTheLongStartHoldsTheRulesOfEveryKindOfProblem(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("many searches")
	}

	kinds := map[string]func(*rand.Rand) (*planning.Problem, planning.Options){
		"problem": randomProblem, "crossing": randomCrossing, "deep": randomDeep, "desks": randomDesks,
		"rooms": randomRoomsForum, "juries": randomJuries, "guests": randomGuests, "session": randomSession,
		"period": randomPeriod, "choices": randomSharedChoices, "sitting": randomSitting,
		"mixed sitting": randomMixedSitting, "team": randomTeam,
	}

	// other makes the meetings of the first recruiter, or else of the first
	// candidate, last half as long, or else the recruiter's twice as long,
	// and tells whether the problem then has two lengths and is still one
	// the search takes. Half as long, the long problem is the problem as it
	// was drawn, where everybody has their place.
	other := func(t *testing.T, p *planning.Problem, o planning.Options, so planning.SearchOptions) bool {
		t.Helper()

		whole := o.Duration
		if whole == 0 {
			whole = planning.DefaultDuration
		}

		recruiter, candidate := p.Recruiters[0].Duration, p.Candidates[0].Duration

		length := func(written time.Duration) time.Duration {
			if written > 0 {
				return written
			}

			return whole
		}

		for _, change := range []func(){
			func() { p.Recruiters[0].Duration = length(recruiter) / 2 },
			func() { p.Recruiters[0].Duration, p.Candidates[0].Duration = recruiter, length(candidate)/2 },
			func() { p.Recruiters[0].Duration, p.Candidates[0].Duration = 2*length(recruiter), candidate },
		} {
			change()

			if !planning.TwoLengths(p, o) {
				continue
			}

			if _, err := planning.Search(t.Context(), p, o, so); err == nil {
				return true
			}
		}

		return false
	}

	for name, draw := range kinds {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			searched, kept := 0, 0

			for seed := range uint64(16) {
				p, o := draw(rand.New(rand.NewPCG(seed, 66)))
				so := planning.SearchOptions{Seed: seed, Iterations: 150, Workers: 1}

				if !other(t, p, o, so) {
					continue // no longer a problem the search takes, with or without the setting
				}

				so.Profile = longProfile()

				s, err := planning.Search(t.Context(), p, o, so)
				require.NoError(t, err, "seed %d", seed)
				require.NoError(t, planning.Check(p, o, s), "seed %d", seed)

				again, err := planning.Search(t.Context(), p, o, so)
				require.NoError(t, err)
				require.Equal(t, s.Interviews, again.Interviews, "seed %d: run after run", seed)

				searched++
				kept += planning.LongKept(t, p, o, seed)
			}

			require.Positive(t, searched, "problems of two lengths that the search takes")

			// In the forum with rooms every meeting is optional: a greedy
			// places nobody there, the long one no more than the usual one,
			// and the refinement brings the guests in.
			if name == "rooms" {
				require.Zero(t, kept)
			} else {
				require.Positive(t, kept, "candidates who start from the plan of the long problem")
			}
		})
	}
}
