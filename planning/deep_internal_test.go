package planning

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A deep run keeps a line for each problem it has something to say of, in
// the file it named: the best schedules missed, the problems given up.
// Without a file, nothing is kept.
func TestADeepRunRecordsALinePerProblem(t *testing.T) {
	t.Parallel()

	name := filepath.Join(t.TempDir(), "misses")

	deepRecord(t, "DEEP_MISSES", name, "TestOne/seed 1: missed")
	deepRecord(t, "DEEP_MISSES", name, "TestTwo/seed 2: missed")
	deepRecord(t, "DEEP_MISSES", "", "kept nowhere")

	text, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Equal(t, "TestOne/seed 1: missed\nTestTwo/seed 2: missed\n", string(text))
}

// A best schedule missed in a deep run is a line of the file the run
// counts, and fails nothing: the test goes on. Not in parallel: it sets the
// environment.
func TestABestScheduleMissedIsRecordedAndFailsNothing(t *testing.T) {
	name := filepath.Join(t.TempDir(), "misses")
	t.Setenv("DEEP_MISSES", name)
	t.Setenv("DEEP_TOO_LARGE", filepath.Join(t.TempDir(), "toolarge"))

	returned := false

	passed := t.Run("seed 7", func(t *testing.T) {
		deepMissed(t, "%v instead of %v", []int{2}, []int{3})

		returned = true
	})
	require.True(t, passed)
	require.True(t, returned)

	text, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Equal(t, "TestABestScheduleMissedIsRecordedAndFailsNothing/seed_7: [2] instead of [3]\n", string(text))
}

// A problem given up in a deep run is skipped, and named in the file the
// run counts: the test stops there, and nothing fails. Not in parallel: it
// sets the environment.
func TestAProblemTooLargeIsRecordedAndSkipped(t *testing.T) {
	name := filepath.Join(t.TempDir(), "toolarge")
	t.Setenv("DEEP_TOO_LARGE", name)

	returned := false

	passed := t.Run("seed 7", func(t *testing.T) {
		deepTooLarge(t, 5*time.Minute)

		returned = true
	})
	require.True(t, passed)
	require.False(t, returned, "the test goes on after it gave the problem up")

	text, err := os.ReadFile(name)
	require.NoError(t, err)
	require.Equal(t, "TestAProblemTooLargeIsRecordedAndSkipped/seed_7\n", string(text))
}

// The limit of an exhaustive search is the duration DEEP_LIMIT gives, and
// none without it. Not in parallel: it sets the environment.
func TestTheLimitOfADeepRunIsADuration(t *testing.T) {
	t.Setenv("DEEP_LIMIT", "")
	require.Zero(t, deepLimit(t), "no limit outside a deep run")

	t.Setenv("DEEP_LIMIT", "5m")
	require.Equal(t, 5*time.Minute, deepLimit(t))

	t.Setenv("DEEP_LIMIT", "90s")
	require.Equal(t, 90*time.Second, deepLimit(t))
}
