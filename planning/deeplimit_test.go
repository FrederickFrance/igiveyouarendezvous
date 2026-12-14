package planning_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// manySchedules is a problem with far more schedules than a test goes
// through: three candidates who each ask for two of three recruiters, all
// free the whole morning, make hundreds of thousands of them.
func manySchedules() (*planning.Problem, planning.Options) {
	p := &planning.Problem{
		Candidates: []planning.Candidate{{Name: "A"}, {Name: "B"}, {Name: "C"}},
	}

	for _, name := range []string{"P", "Q", "R"} {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: name, Duration: 30 * time.Minute})
	}

	for c := range p.Candidates {
		p.Requests = append(p.Requests,
			planning.Request{Candidate: c, Recruiter: c}, planning.Request{Candidate: c, Recruiter: (c + 1) % 3})
	}

	return p, planning.Options{
		Day:        []planning.Interval{{Start: clock(8, 0), End: clock(11, 0)}},
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings},
	}
}

// gaveUp is what stop panics with.
type gaveUp struct{}

// stop gives a problem up as planning.DeepTooLarge does, by leaving the
// search for good, but without skipping the test, which has more to ask,
// and without a word in the report of a deep run, where problems large on
// purpose have no place.
func stop(testing.TB, time.Duration) {
	panic(gaveUp{})
}

// stopped runs search, and tells whether it was given up before it
// returned.
func stopped(search func()) (gone bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(gaveUp); !ok {
				panic(r)
			}

			gone = true
		}
	}()

	search()

	return false
}

// In a deep run, the exhaustive search of a problem that outlasts its limit
// is given up where it stands. With no limit, as in every ordinary run, or
// with one long enough, the search goes to its end and finds the same.
func TestAnExhaustiveSearchPastItsLimitIsGivenUp(t *testing.T) {
	t.Parallel()

	p, o := manySchedules()

	require.True(t, stopped(func() { bestScheduleWithin(t, p, o, time.Nanosecond, stop) }))

	// Two candidates only: schedules enough for the clock to be read, as the
	// nanosecond shows, and few enough to go through.
	p.Candidates, p.Requests = p.Candidates[:2], p.Requests[:4]

	require.True(t, stopped(func() { bestScheduleWithin(t, p, o, time.Nanosecond, stop) }), "the clock is read")

	var all, within []int

	require.False(t, stopped(func() { all = bestScheduleWithin(t, p, o, 0, stop).values }), "no limit")
	require.False(t, stopped(func() { within = bestScheduleWithin(t, p, o, time.Hour, stop).values }), "an hour for a moment's work")
	require.Equal(t, []int{4}, all, "every interview is held")
	require.Equal(t, all, within)
}

// The exhaustive search that returned is shared as it is: the test that
// asked first and the one that asks after it are handed its result, and
// neither is given up.
func TestAnExhaustiveSearchThatReturnsGivesNothingUp(t *testing.T) {
	t.Parallel()

	const seed = math.MaxUint64 - 1 // of no problem the tests draw

	p, o := manySchedules()
	p.Candidates, p.Requests = p.Candidates[:2], p.Requests[:4]

	for _, asks := range []string{"first", "after it"} {
		var best optimum

		require.False(t, stopped(func() { best = exhaustiveWithin(t, seed, p, o, 0, stop) }), asks)
		require.Equal(t, []int{4}, best.values, asks)
	}
}

// The exhaustive search that two tests share is given up for both, as a
// deep run does it: each is skipped where it stands, the second for want
// of the result the first did not leave, neither fails, and the file the
// run counts names both. Not in parallel: it sets the environment.
func TestAnExhaustiveSearchGivenUpIsGivenUpForEveryTest(t *testing.T) {
	const seed = math.MaxUint64 // of no problem the tests draw

	record := filepath.Join(t.TempDir(), "toolarge")
	t.Setenv("DEEP_TOO_LARGE", record)

	p, o := manySchedules()

	for _, name := range []string{"first", "second"} {
		returned, skipped := false, false

		passed := t.Run(name, func(t *testing.T) {
			defer func() { skipped = t.Skipped() }()

			exhaustiveWithin(t, seed, p, o, time.Nanosecond, planning.DeepTooLarge)

			returned = true
		})
		require.True(t, passed, "%s: a problem given up fails nothing", name)
		require.True(t, skipped, name)
		require.False(t, returned, "%s: the test goes on without a best schedule to compare with", name)
	}

	text, err := os.ReadFile(record)
	require.NoError(t, err)
	require.Equal(t, "TestAnExhaustiveSearchGivenUpIsGivenUpForEveryTest/first\n"+
		"TestAnExhaustiveSearchGivenUpIsGivenUpForEveryTest/second\n", string(text))
}
