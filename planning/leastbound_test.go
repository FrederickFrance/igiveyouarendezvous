package planning_test

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// requireUseBounds requires the bounds of the time, the days and the runs
// of the recruiters, and of the interviews, which hold while the objectives
// before them are at their bounds, to be beaten by no schedule: as long as
// the best schedule there is, the oracle, is at the bounds of the
// objectives before one, it is no better than the bound of that one. A
// bound that it beats is wrong, and may prove a worse schedule the best.
func requireUseBounds(t testing.TB, p *planning.Problem, o planning.Options, oracle optimum, format string, args ...any) {
	t.Helper()

	bounds, err := planning.InternalBounds(p, o)
	require.NoError(t, err)

	step, _, err := planning.GridOf(p, o, &planning.Schedule{})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(bounds), len(oracle.values))

	scores, err := planning.Evaluate(p, o, &planning.Schedule{Unscheduled: all(len(p.Requests))})
	require.NoError(t, err)

	for i, sc := range scores {
		best := oracle.values[i]

		switch {
		case sc.Objective.Maximised() && sc.Objective != planning.MaxFairShare && sc.Objective != planning.MaxRecruiterFairShare:
			best = -best // the maxima are counted downwards inside
		case sc.Objective == planning.MinRecruiterSpan: // in slots inside
			best /= int(step / time.Minute)
		}

		require.LessOrEqual(t, bounds[i], best, append([]any{"%v: the bound %d beats the best schedule, %d; " + format, sc.Objective, bounds[i], best}, args...)...)

		if bounds[i] != best {
			return // what comes after holds at the bound of this one only
		}
	}
}

// all are the numbers from 0 to n, n left out.
func all(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}

	return out
}

// The bounds against every schedule there is, whatever the search finds:
// on the problems of TestAgainstBruteForce, and on days with a break, with
// the objectives the bounds are for after what holds the meetings.
func TestTheLeastTimesAgainstBruteForce(t *testing.T) {
	t.Parallel()

	if testing.Short() {
		t.Skip("exhaustive search")
	}

	for seed := range planning.DeepSeeds(t, 60) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()

			p, o := randomProblem(rand.New(rand.NewPCG(seed, 79)))

			after := []planning.Objective{
				planning.MinInterviews, planning.MinRecruiterSpan, planning.MinRecruiters, planning.MinRecruiterHalfDays, planning.MinRecruiterPlaces,
				planning.MinRecruiterVisits, planning.MinRecruiterBreaks, planning.MinDayEnds, planning.MinSpan,
			}
			rand.New(rand.NewPCG(seed, 80)).Shuffle(len(after), func(i, j int) { after[i], after[j] = after[j], after[i] })
			o.Objectives = append([]planning.Objective{o.Objectives[0]}, after[:4]...)

			best := bestScheduleWithin(t, p, o, planning.DeepLimit(t), planning.DeepTooLarge)
			requireUseBounds(t, p, o, best, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)

			s, err := search(t.Context(), p, o)
			require.NoError(t, err)
			requireBest(t, best, s.Scores, "seed %d, objectives %v, options %+v", seed, o.Objectives, o)
		})
	}
}

// provenAt searches p and returns the score of obj, which must come out
// proven.
func provenAt(t *testing.T, p *planning.Problem, o planning.Options, obj planning.Objective, from *planning.Schedule) int {
	t.Helper()

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 3000, Start: from})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	for _, sc := range s.Scores {
		if sc.Objective == obj {
			require.True(t, sc.Proven, "%v at %d is not proven", obj, sc.Value)
			require.Zero(t, sc.Bound, "%v: a bound that holds only behind the others is told to nobody", obj)

			return sc.Value
		}
	}

	t.Fatalf("no score of %v", obj)

	return 0
}

// queue is a recruiter whom n candidates meet, an hour each.
func queue(n int) *planning.Problem {
	p := &planning.Problem{Recruiters: []planning.Recruiter{{Name: "Ada"}}}

	for c := range n {
		p.Candidates = append(p.Candidates, planning.Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, planning.Request{Candidate: c, Recruiter: 0})
	}

	return p
}

// Whoever must hold five hours of interviews in a day of twice four, with
// an hour of lunch between, is there six hours: the lunch break is part of
// their day, whatever the order. Four hours fit on one side of it.
func TestTheLunchBreakIsPartOfADayThatDoesNotFitBeforeIt(t *testing.T) {
	t.Parallel()

	day := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Breaks: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}},
		Duration: time.Hour,
	}

	for n, want := range map[int]map[planning.Objective]int{
		4: {
			planning.MinRecruiterSpan: 240, planning.MinRecruiterBreaks: 0, planning.MinRecruiterVisits: 1, planning.MinRecruiterHalfDays: 1,
			planning.MinSpan: 240, planning.MinDayEnds: 12 * 60, planning.MinRecruiters: 1, planning.MinInterviews: 4,
		},
		5: {
			planning.MinRecruiterSpan: 360, planning.MinRecruiterBreaks: 1, planning.MinRecruiterVisits: 2, planning.MinRecruiterHalfDays: 2,
			planning.MinSpan: 360, planning.MinDayEnds: 14 * 60, planning.MinRecruiters: 1, planning.MinInterviews: 5,
		},
	} {
		for obj, value := range want {
			o := day
			o.Objectives = []planning.Objective{planning.MaxMeetings, obj}
			require.Equal(t, value, provenAt(t, queue(n), o, obj, nil), "%d candidates, %v", n, obj)
		}
	}
}

// Whoever comes an hour before lunch and four after may leave the morning
// alone: four hours of interviews take four, on the longer side of the
// break, and the five that the first free hours would take are not told as
// the least.
func TestTheLongerSideOfTheLunchBreakIsEnough(t *testing.T) {
	t.Parallel()

	p := queue(4)
	p.Recruiters[0].Availability = []planning.Interval{{Start: clock(11, 0), End: clock(17, 0)}}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Breaks: []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}},
		Duration: time.Hour, Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	}

	require.Equal(t, 240, provenAt(t, p, o, planning.MinRecruiterSpan, nil))
}

// Ten hours of interviews in days of four take three days, and the longest
// days come first in the count: with a first day of one hour, four.
func TestTheDaysARecruiterMustCome(t *testing.T) {
	t.Parallel()

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Duration: time.Hour, Days: 5,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiters},
	}

	require.Equal(t, 3, provenAt(t, queue(10), o, planning.MinRecruiters, nil))

	p := queue(10)
	for d, hours := range []int{1, 4, 2, 3, 2} {
		at := time.Duration(d) * planning.DayLength
		p.Recruiters[0].Availability = append(p.Recruiters[0].Availability, planning.Interval{Start: at + clock(8, 0), End: at + clock(8+hours, 0)})
	}

	require.Equal(t, 4, provenAt(t, p, o, planning.MinRecruiters, nil))
}

// The night parts two days: five hours over two mornings of four have no
// break between them, and whoever is there day and night comes once each
// day, the hours before midnight and those after being two visits.
func TestTheNightPartsTheDays(t *testing.T) {
	t.Parallel()

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Duration: time.Hour, Days: 2,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterBreaks},
	}

	require.Zero(t, provenAt(t, queue(5), o, planning.MinRecruiterBreaks, nil))

	o.Day = []planning.Interval{{Start: 0, End: planning.DayLength}}
	o.Duration = 2 * time.Hour
	o.Objectives = []planning.Objective{planning.MaxMeetings, planning.MinRecruiterVisits}

	require.Equal(t, 2, provenAt(t, queue(13), o, planning.MinRecruiterVisits, nil))
}

// The hour a day ends is proven over one day only: a recruiter who comes
// late the first day and early the second ends sooner by the second alone,
// though the first free hours are those of the first.
func TestTheHourOfAnotherDayIsNoBound(t *testing.T) {
	t.Parallel()

	p := queue(2)
	p.Recruiters[0].Availability = []planning.Interval{
		{Start: clock(15, 0), End: clock(17, 0)}, {Start: planning.DayLength + clock(8, 0), End: planning.DayLength + clock(12, 0)},
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Duration: time.Hour, Days: 2,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinDayEnds},
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 1000})
	require.NoError(t, err)
	require.Equal(t, 10*60, s.Scores[1].Value, "at ten, the second day")
	require.False(t, s.Scores[1].Proven)
}

// Those a recruiter receives at once take one hour of theirs together: six
// candidates by three are two hours, and not six.
func TestThoseReceivedAtOnceTakeOneHour(t *testing.T) {
	t.Parallel()

	p := queue(6)
	p.Recruiters[0].Capacity = 3

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	}

	require.Equal(t, 120, provenAt(t, p, o, planning.MinRecruiterSpan, nil))
}

// An interview kept as it is takes its hour too: with it, whoever holds
// another is there two hours at least.
func TestAnInterviewKeptIsTimeTaken(t *testing.T) {
	t.Parallel()

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterSpan},
	}
	from := &planning.Schedule{Step: time.Hour, Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(10, 0), End: clock(11, 0), Fixed: true,
	}}}

	require.Equal(t, 120, provenAt(t, queue(2), o, planning.MinRecruiterSpan, from))

	// One who could see either of two recruiters was told the second: with
	// the other candidate, who asks for the first, both must come.
	p := queue(2)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Bob"})
	p.Requests = []planning.Request{{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1}, {Candidate: 1, Recruiter: 0}}
	from.Interviews[0].Recruiters, from.Interviews[0].Requests = []int{1}, []int{1}
	o.Objectives[1] = planning.MinRecruiters
	require.Equal(t, 2, provenAt(t, p, o, planning.MinRecruiters, from))
}

// A sitting that is kept has its other seats left: of three who ask for
// Ada, who receives three at once and has one hour, one was told it, and
// the two others join them.
func TestTheSeatsLeftAtASittingKeptAreCounted(t *testing.T) {
	t.Parallel()

	p := queue(3)
	p.Recruiters[0].Capacity = 3

	kept := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(8, 0), End: clock(9, 0), Fixed: true,
	}}}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(9, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxRecruiterFairShare},
	}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 1000, Start: kept})
	require.NoError(t, err)
	require.Len(t, s.Interviews, 3)

	for _, sc := range s.Scores {
		require.True(t, sc.Proven, "%d/%d", sc.Held, sc.Asked)
	}
}

// What is kept bounds what is left: one who could see Bob was told Ada, who
// has two hours, and one of the two others who ask for her has nobody.
// Without the interview kept, everybody would have somebody.
func TestTheSharesLeftByAnInterviewKept(t *testing.T) {
	t.Parallel()

	p := queue(3)
	p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: "Bob"})
	p.Requests = []planning.Request{
		{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxFairShare},
	}

	require.Zero(t, provenAt(t, p, o, planning.MaxFairShare, nil), "nobody is left out")

	kept := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(8, 0), End: clock(9, 0), Fixed: true,
	}}}
	require.Equal(t, 1, provenAt(t, p, o, planning.MaxFairShare, kept))
}

// The hours a candidate needs count as those of a recruiter do: one who
// sees three people for an hour each is there until eleven, though each of
// the three could leave at nine.
func TestTheDayEndsNoSoonerThanACandidatesMeetings(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{Candidates: []planning.Candidate{{Name: "Zoe"}}}
	for h, name := range []string{"Ada", "Bob", "Cy"} {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: name})
		p.Requests = append(p.Requests, planning.Request{Candidate: 0, Recruiter: h})
	}

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(17, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinDayEnds},
	}

	require.Equal(t, 11*60, provenAt(t, p, o, planning.MinDayEnds, nil))
}

// The length of an interview kept as it is says nothing of the others: of
// two who ask for an hour of Ada's, who has two and gave half an hour, one
// is left out.
func TestAShortInterviewKeptDoesNotShortenTheOthers(t *testing.T) {
	t.Parallel()

	p := queue(3)
	p.Requests[0].Duration = 30 * time.Minute

	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxFairShare},
	}
	kept := &planning.Schedule{Interviews: []planning.Interview{{
		Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(8, 0), End: clock(8, 30), Fixed: true,
	}}}

	require.Equal(t, 1, provenAt(t, p, o, planning.MaxFairShare, kept))
}

// One of two recruiters must come for a choice between them, and one is
// enough: the two alternatives are not two recruiters more.
func TestOneOfAChoiceMustCome(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Ada"}, {Name: "Bob"}},
		Candidates: []planning.Candidate{{Name: "a"}, {Name: "b"}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Choice: 1}, {Candidate: 0, Recruiter: 1, Choice: 1},
			{Candidate: 1, Recruiter: 0, Choice: 1}, {Candidate: 1, Recruiter: 1, Choice: 1},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(12, 0)}}, Duration: time.Hour,
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiters},
	}

	require.Equal(t, 1, provenAt(t, p, o, planning.MinRecruiters, nil))
}

// The shares are proven with interviews kept as they are too: of the four
// who ask for Ada, there for three hours, one was told their hour, and two
// of the three others come: one of those left out, and no fewer. And so
// are the recruiters' shares: Ada holds three of four.
func TestSharesAreProvenWithInterviewsKept(t *testing.T) {
	t.Parallel()

	p := queue(4)
	o := planning.Options{Day: []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}}, Duration: time.Hour}
	kept := &planning.Schedule{
		Interviews:  []planning.Interview{{Candidate: 0, Recruiters: []int{0}, Requests: []int{0}, Start: clock(9, 0), End: clock(10, 0), Fixed: true}},
		Unscheduled: []int{1, 2, 3},
	}

	o.Objectives = []planning.Objective{planning.MaxFairShare}
	require.Equal(t, 1, provenAt(t, p, o, planning.MaxFairShare, kept))

	o.Objectives = []planning.Objective{planning.MaxRecruiterFairShare}

	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 1000, Start: kept})
	require.NoError(t, err)

	for _, sc := range s.Scores {
		require.True(t, sc.Proven, "%d/%d", sc.Held, sc.Asked)

		want := 0
		if sc.Held == 3 && sc.Asked == 4 {
			want = 1
		}

		require.Equal(t, want, sc.Value, "%d/%d", sc.Held, sc.Asked)
	}
}

// And with organisations: Ada and Bob are each asked for two meetings of
// Acme, by either of its two delegates, who have two hours each. Every
// meeting is held once, and the shares are whole, proven.
func TestTheRecruitersSharesAreProvenWithOrganisations(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters:    []planning.Recruiter{{Name: "Ada", Availability: []planning.Interval{{Start: clock(8, 0), End: clock(9, 0)}}}, {Name: "Bob"}},
		Candidates:    []planning.Candidate{{Name: "a"}, {Name: "b"}, {Name: "c"}},
		Organisations: []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}},
		Requests: []planning.Request{
			{Candidate: 0, Recruiter: 0, Shared: 1}, {Candidate: 1, Recruiter: 0, Shared: 1},
			{Candidate: 0, Recruiter: 1, Shared: 2}, {Candidate: 1, Recruiter: 1, Shared: 2},
			{Candidate: 2, Recruiter: 0},
		},
	}
	o := planning.Options{
		Day: []planning.Interval{{Start: clock(8, 0), End: clock(10, 0)}}, Duration: time.Hour, MaxGap: planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxRecruiterFairShare},
	}

	// Ada has one hour for two meetings: one of two at best.
	s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 1000})
	require.NoError(t, err)

	for _, sc := range s.Scores {
		require.True(t, sc.Proven, "%d/%d", sc.Held, sc.Asked)

		want := 0
		if sc.Held == 1 && sc.Asked == 2 {
			want = 1
		}

		require.Equal(t, want, sc.Value, "%d/%d", sc.Held, sc.Asked)
	}
}
