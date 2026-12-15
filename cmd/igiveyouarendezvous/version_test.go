package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// heading matches the heading of a version in CHANGELOG.md, such as
//
//	## [0.11.0] - 2026-11-14 "Jack Burton" 🚚
var heading = regexp.MustCompile(`(?m)^## \[(\d+\.\d+\.\d+)\] - \S+ "([^"]+)" (\S+)$`)

// TestVersionMatchesTheChangelog is the whole point of writing the version
// in the code: without it, the demo would keep showing the version of the
// day somebody last thought about it.
func TestVersionMatchesTheChangelog(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile("../../CHANGELOG.md")
	require.NoError(t, err)

	found := heading.FindSubmatch(text)
	require.NotNil(t, found, "no version heading in CHANGELOG.md: the format is `## [1.2.3] - date \"Name\" mark`")

	require.Equal(t, version, string(found[1]), "version: the code and the first section of CHANGELOG.md disagree")
	require.Equal(t, releaseName, string(found[2]), "code name: the code and the first section of CHANGELOG.md disagree")
	require.Equal(t, releaseMark, string(found[3]), "mark: the code and the first section of CHANGELOG.md disagree")
}

// TestVersionFlagPrintsTheRelease checks what the demo shows in its footer
// and what -version prints: the same line, from the same constants.
func TestVersionFlagPrintsTheRelease(t *testing.T) {
	t.Parallel()

	require.Equal(t, `v`+version+` "`+releaseName+`" `+releaseMark, release())

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-version"}, nil, &out, &out))
	require.Equal(t, release()+"\n", out.String())
}

// The release workflow builds nothing from a tag that is not the version of
// the program, or whose version has no section in the changelog: the
// release would say another version, or notes made up from the commits.
func TestTheReleaseChecksItsTag(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}

	script := filepath.Join("..", "..", "scripts", "checkrelease.sh")

	require.NoError(t, exec.Command("sh", script, "v"+version).Run(), "the version of the program")

	out, err := exec.Command("sh", script, "v0.0.1").CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(out), "the tag v0.0.1 is not the version of the program, "+version)
}
