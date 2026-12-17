package planning

import (
	"slices"
	"testing"
)

// DEEP_FEW=3 keeps the first third of the seeds of a test, one at least of
// one or more, none of none; DEEP_SEEDS, given, has the last word. A run of
// a third is no usual run: what a test knows of the usual problems does not
// hold for it.
func TestAThirdOfTheSeeds(t *testing.T) { // not parallel: the environment of the process
	t.Setenv("DEEP_SEEDS", "")
	t.Setenv("DEEP_FROM", "")
	t.Setenv("DEEP_FEW", "")
	require := func(want []uint64, n int) {
		t.Helper()

		if got := slices.Collect(deepSeeds(t, n)); !slices.Equal(got, want) {
			t.Fatalf("%d seeds: %v, not %v", n, got, want)
		}
	}

	require([]uint64{0, 1, 2, 3}, 4)

	if !usualSeeds() {
		t.Fatal("the usual seeds")
	}

	t.Setenv("DEEP_FEW", "3")
	require(nil, 0)
	require([]uint64{0}, 1)
	require([]uint64{0}, 2)
	require([]uint64{0, 1}, 4)
	require([]uint64{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, 30)

	if usualSeeds() {
		t.Fatal("a third is no usual run")
	}

	t.Setenv("DEEP_SEEDS", "5")
	require([]uint64{0, 1, 2, 3, 4}, 30)
}
