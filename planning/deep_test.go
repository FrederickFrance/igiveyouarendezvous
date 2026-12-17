package planning

import (
	"fmt"
	"iter"
	"os"
	"strconv"
	"testing"
	"time"
)

// deepSeeds returns the seeds of a test that draws random problems: the
// first n, as every run of the tests uses, so that a failure of the CI is a
// failure everywhere.
//
// The weekly deep run (scripts/deep.sh) asks for more of them and for other
// ones, with two variables of the environment: DEEP_SEEDS, how many
// problems each such test draws, and DEEP_FROM, the first seed. A defect
// that one problem in a thousand shows is not found by eighty problems,
// and not by the same eighty every day either. A test that fails names its
// seed, and
//
//	DEEP_FROM=<seed> DEEP_SEEDS=1 go test -run <the test> ./planning/
//
// plays that problem again. DEEP_FEW=3, which the CI gives a pull request,
// keeps the first third of the problems of each test, one at least: the
// pushes on the branches, the weekly run and the deep run play them all.
func deepSeeds(t testing.TB, n int) iter.Seq[uint64] {
	t.Helper()

	from, count, few := uint64(0), uint64(n), uint64(1)

	for name, value := range map[string]*uint64{"DEEP_FROM": &from, "DEEP_SEEDS": &count, "DEEP_FEW": &few} {
		text := os.Getenv(name)
		if text == "" {
			continue
		}

		v, err := strconv.ParseUint(text, 10, 64)
		if err != nil {
			t.Fatalf("%s=%q: a whole number, such as 2000", name, text)
		}

		*value = v
	}

	if few > 1 && os.Getenv("DEEP_SEEDS") == "" {
		count = (count + few - 1) / few // one at least, of one or more
	}

	return func(yield func(uint64) bool) {
		for seed := from; seed < from+count; seed++ {
			if !yield(seed) {
				return
			}
		}
	}
}

// deepMissed records, in a deep run, a schedule that is valid and not the
// best there is: a line of the file named by DEEP_MISSES, which the deep run
// counts and reports. The search is a heuristic, and on thousands of
// problems it misses a few optima; that is a measure to follow from week to
// week, not a defect, and a deep run that failed on it would fail every
// week. Without DEEP_MISSES, the line is only logged.
func deepMissed(t testing.TB, format string, args ...any) {
	t.Helper()

	line := fmt.Sprintf("%s: %s", t.Name(), fmt.Sprintf(format, args...))
	t.Log("missed the best schedule: " + line)
	deepRecord(t, "DEEP_MISSES", os.Getenv("DEEP_MISSES"), line)
}

// deepLimit returns how long the exhaustive search of one problem may take
// in a deep run: DEEP_LIMIT, a duration such as 5m, which the deep run
// sets. Nought, without it, is no limit: the problems the tests always
// draw are searched to the end, as they always were.
//
// The schedules of a small problem are counted in thousands, and those of
// one problem in a thousand, with a few requests more that nothing
// constrains, in thousands of millions: the exhaustive search of one such
// problem lasted the best part of an hour, and a deep run stopped by the
// clock says nothing of the thousands of problems it went through.
func deepLimit(t testing.TB) time.Duration {
	t.Helper()

	text := os.Getenv("DEEP_LIMIT")
	if text == "" {
		return 0
	}

	limit, err := time.ParseDuration(text)
	if err != nil || limit <= 0 {
		t.Fatalf("DEEP_LIMIT=%q: a duration, such as 5m", text)
	}

	return limit
}

// deepTooLarge gives up a problem whose exhaustive search takes longer than
// limit (see deepLimit): it records it, a line of the file named by
// DEEP_TOO_LARGE, which the deep run counts and reports, and skips the
// test. Nothing was learnt of the search on that problem, and nothing
// failed: its best schedule is not known.
func deepTooLarge(t testing.TB, limit time.Duration) {
	t.Helper()

	deepRecord(t, "DEEP_TOO_LARGE", os.Getenv("DEEP_TOO_LARGE"), t.Name())
	t.Skipf("too large for the exhaustive search: given up after %v", limit)
}

// deepRecord adds line to the file name, which the variable of the
// environment called variable gave; without a name, it does nothing.
func deepRecord(t testing.TB, variable, name, line string) {
	t.Helper()

	if name == "" {
		return
	}

	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("%s: %v", variable, err)
	}

	_, err = fmt.Fprintln(f, line)
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err != nil {
		t.Fatalf("%s: %v", variable, err)
	}
}

// usualSeeds tells whether the tests draw the problems they always draw:
// what a test knows of those, such as how many days of them a move can work
// on, says nothing of the problems a deep run draws.
func usualSeeds() bool {
	few := os.Getenv("DEEP_FEW")

	return os.Getenv("DEEP_FROM") == "" && os.Getenv("DEEP_SEEDS") == "" && (few == "" || few == "1")
}
