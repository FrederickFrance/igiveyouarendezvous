package main

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

// deepScript runs scripts/deep.sh in the given mode on a copy of its own,
// without touching any issue (DRY_RUN), its parts under out, with env added
// to an environment that says nothing else of a deep run — these tests are
// played in one — and, before everything else on the path, a go that prints
// goLog and exits with goStatus, whatever it is asked. It returns what the
// script printed and its exit status.
func deepScript(t *testing.T, mode, goLog string, goStatus int, out string, env ...string) (string, int) {
	t.Helper()

	if runtime.GOOS == "js" || runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}

	for _, tool := range []string{"sh", "find", "sed", "sort", "grep", "wc", "tr", "tail"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}

	root := t.TempDir()
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "deep.sh"))
	require.NoError(t, err)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "scripts"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "bin"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "scripts", "deep.sh"), script, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.log"), []byte(goLog), 0o600))

	// The go of the part: what it was asked, the log of the tests, their status.
	fake := "#!/bin/sh\necho \"asked: $DEEP_SEEDS from $DEEP_FROM within $DEEP_LIMIT, $*\"\n" +
		"cat \"" + filepath.Join(root, "go.log") + "\"\nexit " + strconv.Itoa(goStatus) + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "bin", "go"), []byte(fake), 0o700))

	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(root, "scripts", "deep.sh"), mode)

	for _, variable := range os.Environ() {
		if !strings.HasPrefix(variable, "DEEP_") {
			cmd.Env = append(cmd.Env, variable)
		}
	}

	cmd.Env = append(cmd.Env, "DRY_RUN=1", "DEEP_OUT="+out, "GITHUB_STEP_SUMMARY=",
		"PATH="+filepath.Join(root, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Env = append(cmd.Env, env...)

	text, err := cmd.CombinedOutput()

	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return string(text), exit.ExitCode()
	}

	require.NoError(t, err, "%s", text)

	return string(text), 0
}

// deepPart writes under out what a part of the deep run leaves: its
// status, how many parts there are, and the files given, a name and its
// lines each.
func deepPart(t *testing.T, out string, part int, status string, files map[string]string) {
	t.Helper()

	dir := filepath.Join(out, "part-"+strconv.Itoa(part))
	require.NoError(t, os.MkdirAll(dir, 0o750))

	all := map[string]string{
		"status": status + "\n", "parts": "4\n", "seeds": "2000\n", "from": "65000000\n", "limit": "5m\n", "timeout": "300m\n",
		"failed": "", "timedout": "", "misses": "", "toolarge": "",
	}
	maps.Copy(all, files)

	for name, text := range all {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}
}

// A part of the deep run draws its share of the seeds, the last one what a
// division leaves, and hands the limit of an exhaustive search to the
// tests; it leaves its status and the names of the tests that failed, each
// once.
func TestAPartOfTheDeepRunDrawsItsShareOfTheSeeds(t *testing.T) {
	t.Parallel()

	log := "--- FAIL: TestRules/seed_65001507 (0.01s)\n    rules_test.go:12: a rule broken\n" +
		"--- FAIL: TestRules (0.02s)\n--- FAIL: TestRules/seed_65001507 (0.01s)\nFAIL\n"

	out := t.TempDir()
	text, status := deepScript(t, "run", log, 1, out, "DEEP_SEEDS=2001", "DEEP_FROM=65000000", "DEEP_PART=3", "DEEP_PARTS=4")
	require.Equal(t, 1, status, "the status of the tests is the part's: %s", text)
	require.Contains(t, text, "Deep run, part 4 of 4: 501 problems per test, from seed 65001500 ")
	require.Contains(t, text, "asked: 501 from 65001500 within 5m, test -count=1 -timeout 300m ./...\n")
	require.Contains(t, text, "rules_test.go:12: a rule broken", "the failures are shown")

	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(out, "part-3", name))
		require.NoError(t, err)

		return string(data)
	}

	require.Equal(t, "1\n", read("status"))
	require.Equal(t, "4\n", read("parts"))
	require.Equal(t, "TestRules\nTestRules/seed_65001507\n", read("failed"))
	require.Empty(t, read("timedout"))

	// The first part of four, and a run that passes.
	text, status = deepScript(t, "run", "ok  \tplanning\t12.3s\n", 0, out, "DEEP_SEEDS=2001", "DEEP_FROM=65000000", "DEEP_PART=0", "DEEP_PARTS=4")
	require.Zero(t, status, "%s", text)
	require.Contains(t, text, "Deep run, part 1 of 4: 500 problems per test, from seed 65000000 ")
	require.Contains(t, text, "asked: 500 from 65000000 within 5m, ")
}

// Out of time, go test names the tests that were still running: the part
// keeps them, where it kept no test at all.
func TestAPartOutOfTimeKeepsTheTestsStillRunning(t *testing.T) {
	t.Parallel()

	log := "ok  \tconfig\t3.8s\npanic: test timed out after 5h0m0s\n\trunning tests:\n" +
		"\t\tTestOrganisationsAgainstBruteForce/seed_65000171 (6m25s)\n" +
		"\t\tTestOrganisationsAgainstBruteForce/seed_65000864 (49m21s)\n\n" +
		"goroutine 103746 [running]:\ntesting.(*M).startAlarm.func1()\n\t/go/src/testing/testing.go:2961 +0x34a\n\n" +
		"goroutine 1 [chan receive]:\ntesting.tRunner.func1()\n\nFAIL\tplanning\t18000.090s\nFAIL\n"

	out := t.TempDir()
	text, status := deepScript(t, "run", log, 1, out)
	require.Equal(t, 1, status, "%s", text)

	kept, err := os.ReadFile(filepath.Join(out, "part-0", "timedout"))
	require.NoError(t, err)
	require.Equal(t, "panic: test timed out after 5h0m0s\n"+
		"TestOrganisationsAgainstBruteForce/seed_65000171 (6m25s)\n"+
		"TestOrganisationsAgainstBruteForce/seed_65000864 (49m21s)\n", string(kept))

	failed, err := os.ReadFile(filepath.Join(out, "part-0", "failed"))
	require.NoError(t, err)
	require.Empty(t, failed, "no test failed")

	// And the report says what stopped the run.
	text, status = deepScript(t, "report", "", 0, out)
	require.Equal(t, 1, status, "%s", text)
	require.Contains(t, text, "would run: gh issue create --title Deep tests failed")
	require.Contains(t, text, "Out of time: go test stops a part after 300m, and these tests were still running.\n\n```\n"+
		"TestOrganisationsAgainstBruteForce/seed_65000171 (6m25s)\nTestOrganisationsAgainstBruteForce/seed_65000864 (49m21s)\n```\n")
	require.NotContains(t, text, "Failing:")
	require.NotContains(t, text, "did not report")
}

// The report of the deep run reads its parts together: the best schedules
// missed and the problems given up are counted over them all, and fail
// nothing.
func TestTheDeepRunReportsItsPartsTogether(t *testing.T) {
	t.Parallel()

	out := t.TempDir()
	deepPart(t, out, 0, "0", map[string]string{"misses": "TestA/seed_1: [2] instead of [3]\n"})
	deepPart(t, out, 1, "0", map[string]string{"toolarge": "TestOrganisations/seed_864\nTestOrganisations/seed_171\n"})
	deepPart(t, out, 2, "0", map[string]string{"misses": "TestB/seed_7: [4] instead of [5]\nTestA/seed_9: [0] instead of [1]\n"})
	deepPart(t, out, 3, "0", nil)

	text, status := deepScript(t, "report", "", 0, out)
	require.Zero(t, status, "%s", text)
	require.Contains(t, text, "Best schedules missed by the search: 3, out of 2000 problems per comparison with an exhaustive search. "+
		"Problems too large for the exhaustive search, given up after 5m each: 2.\n")
	require.Contains(t, text, "TestA/seed_1: [2] instead of [3]\nTestA/seed_9: [0] instead of [1]\nTestB/seed_7: [4] instead of [5]\n")
	require.Contains(t, text, "TestOrganisations/seed_171\nTestOrganisations/seed_864\n")
	require.Contains(t, text, "Deep run passed.\n")
	require.NotContains(t, text, "would run")

	// Nothing given up: nothing is said of it.
	require.NoError(t, os.WriteFile(filepath.Join(out, "part-1", "toolarge"), nil, 0o600))

	text, status = deepScript(t, "report", "", 0, out)
	require.Zero(t, status, "%s", text)
	require.Contains(t, text, "comparison with an exhaustive search.\n")
	require.NotContains(t, text, "too large")
}

// A part that failed fails the run, and the issue names the tests of every
// part, each once; so does a part that left nothing, which the others
// tell is missing, and a run of which no part reported.
func TestADeepRunFailsWithItsParts(t *testing.T) {
	t.Parallel()

	out := t.TempDir()
	deepPart(t, out, 0, "0", nil)
	deepPart(t, out, 1, "1", map[string]string{"failed": "TestRules\nTestRules/seed_65000507\n"})
	deepPart(t, out, 2, "0", nil)
	deepPart(t, out, 3, "1", map[string]string{"failed": "TestRules\nTestBounds/seed_65001507\n"})

	text, status := deepScript(t, "report", "", 0, out)
	require.Equal(t, 1, status, "%s", text)
	require.Contains(t, text, "would run: gh issue create --title Deep tests failed --body "+
		"The deep run of ")
	require.Contains(t, text, " failed: 2000 problems per test, from seed 65000000, in 4 parts.\n")
	require.Contains(t, text, "Failing:\n\n```\nTestBounds/seed_65001507\nTestRules\nTestRules/seed_65000507\n```\n")
	require.NotContains(t, text, "Out of time")
	require.NotContains(t, text, "Deep run passed")

	// The fourth part left nothing: cancelled, or its machine stopped.
	require.NoError(t, os.RemoveAll(filepath.Join(out, "part-3")))
	require.NoError(t, os.WriteFile(filepath.Join(out, "part-1", "status"), []byte("0\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(out, "part-1", "failed"), nil, 0o600))

	text, status = deepScript(t, "report", "", 0, out)
	require.Equal(t, 1, status, "%s", text)
	require.Contains(t, text, "Parts of the run that did not report, cancelled or stopped by the runner: 1 of 4.\n")
	require.NotContains(t, text, "Failing:")

	// No part at all.
	text, status = deepScript(t, "report", "", 0, t.TempDir())
	require.Equal(t, 1, status, "%s", text)
	require.Contains(t, text, "No part of the run reported: cancelled, or stopped by the runner.\n")
	require.Contains(t, text, "would run: gh issue create")
}

// deepJob is a job of the Deep workflow, as far as the tests read it.
type deepJob struct {
	Needs    string `yaml:"needs"`
	If       string `yaml:"if"`
	Timeout  int    `yaml:"timeout-minutes"`
	Strategy struct {
		FailFast *bool `yaml:"fail-fast"`
		Matrix   struct {
			Part []string `yaml:"part"`
		} `yaml:"matrix"`
	} `yaml:"strategy"`
	Steps []deepStep `yaml:"steps"`
}

// deepStep is a step of such a job.
type deepStep struct {
	Uses string            `yaml:"uses"`
	Run  string            `yaml:"run"`
	If   string            `yaml:"if"`
	Env  map[string]string `yaml:"env"`
	With map[string]any    `yaml:"with"`
}

// step returns the step of the job that tells: the one that runs the
// command, or uses the action, that starts so.
func (j deepJob) step(t *testing.T, starts string) deepStep {
	t.Helper()

	for _, s := range j.Steps {
		if strings.HasPrefix(s.Run, starts) || strings.HasPrefix(s.Uses, starts) {
			return s
		}
	}

	require.Fail(t, "no step "+starts)

	return deepStep{}
}

// The Deep workflow plays the parts of scripts/deep.sh side by side: each
// job of its list is a part, told which one of how many; a part that
// failed leaves what it found like the others, where the report reads them
// all; go test stops a part before the runner would, so that it tells what
// was still running; and the report waits for the parts, and speaks after
// those that failed too.
func TestTheDeepWorkflowPlaysThePartsOfTheScript(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "deep.yml"))
	require.NoError(t, err)

	var workflow struct {
		Jobs map[string]deepJob `yaml:"jobs"`
	}

	require.NoError(t, yaml.Unmarshal(text, &workflow))

	const unlessCancelled = "${{ !cancelled() }}"

	parts := workflow.Jobs["deep"]
	require.GreaterOrEqual(t, len(parts.Strategy.Matrix.Part), 8, "four parts were not enough: one ran out of time (issue #97)")
	require.NotNil(t, parts.Strategy.FailFast)
	require.False(t, *parts.Strategy.FailFast, "a part that fails does not stop the others")

	run := parts.step(t, "sh scripts/deep.sh run")
	require.Equal(t, "${{ strategy.job-index }}", run.Env["DEEP_PART"])
	require.Equal(t, "${{ strategy.job-total }}", run.Env["DEEP_PARTS"])
	require.NotEmpty(t, run.Env["DEEP_OUT"])

	upload := parts.step(t, "actions/upload-artifact@")
	require.Equal(t, unlessCancelled, upload.If, "after a part that failed too")
	require.Equal(t, run.Env["DEEP_OUT"], upload.With["path"])
	require.Equal(t, "deep-${{ strategy.job-index }}", upload.With["name"], "a name of its own for each part")

	report := workflow.Jobs["report"]
	require.Equal(t, "deep", report.Needs)
	require.Equal(t, unlessCancelled, report.If)

	tell := report.step(t, "sh scripts/deep.sh report")
	require.Equal(t, unlessCancelled, tell.If)
	require.NotEmpty(t, tell.Env["GH_TOKEN"])

	download := report.step(t, "actions/download-artifact@")
	require.Equal(t, "deep-*", download.With["pattern"])
	require.Equal(t, tell.Env["DEEP_OUT"], download.With["path"])
	require.Equal(t, true, download.With["merge-multiple"], "the directories of the parts side by side")

	// The clock of go test before that of the runner.
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "deep.sh"))
	require.NoError(t, err)

	limit := regexp.MustCompile(`(?m)^timeout=\$\{DEEP_TIMEOUT:-(\d+)m\}$`).FindSubmatch(script)
	require.NotNil(t, limit, "the time go test is given in scripts/deep.sh")

	minutes, err := strconv.Atoi(string(limit[1]))
	require.NoError(t, err)
	require.Greater(t, parts.Timeout, minutes, "minutes for a part, against those of go test")
}

// The tests on macOS run once a week, or when asked by hand, and never hold
// a change or a release: GitHub is short of machines, and a job none takes
// is cancelled, which fails a run whose tests all pass. The other jobs run
// on every change.
func TestTheTestsOnMacOSAreWeekly(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	require.NoError(t, err)

	var workflow struct {
		On struct {
			Schedule []struct {
				Cron string `yaml:"cron"`
			} `yaml:"schedule"`
		} `yaml:"on"`
		Jobs map[string]struct {
			If string `yaml:"if"`
		} `yaml:"jobs"`
	}

	require.NoError(t, yaml.Unmarshal(text, &workflow))
	require.Len(t, workflow.On.Schedule, 1, "the weekly run")
	require.Contains(t, workflow.Jobs, "macos")
	require.Equal(t, "${{ github.event_name == 'schedule' || github.event_name == 'workflow_dispatch' }}", workflow.Jobs["macos"].If)

	for _, name := range []string{"test", "race", "wasm", "lint"} {
		require.Contains(t, workflow.Jobs, name)
		require.Empty(t, workflow.Jobs[name].If, name)
	}
}
