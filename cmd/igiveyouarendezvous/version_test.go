package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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

// Each release has a name of its own: a name already used by an earlier
// release is not given again, but for a patch of that release (v0.4.1 is
// still "Cinderella").
func TestEveryReleaseHasItsOwnName(t *testing.T) {
	t.Parallel()

	text, err := os.ReadFile("../../CHANGELOG.md")
	require.NoError(t, err)

	require.NotEmpty(t, heading.FindAllString(string(text), -1))
	require.Empty(t, namesGivenAgain(string(text)))
}

// namesGivenAgain returns, for the headings of a changelog, the releases
// given a name another one had, but a patch and the release it patches,
// x.y.z and x.y.0.
func namesGivenAgain(changelog string) []string {
	var again []string

	minorOf := map[string]string{} // name: the x.y of the release that took it

	for _, h := range heading.FindAllStringSubmatch(changelog, -1) {
		minor := h[1][:strings.LastIndex(h[1], ".")]
		if first, used := minorOf[h[2]]; used && first != minor {
			again = append(again, fmt.Sprintf("v%s %q, the name of v%s.x", h[1], h[2], first))

			continue
		}

		minorOf[h[2]] = minor
	}

	return again
}

// A name given again to another release is found, wherever it is; a
// patch keeps the name of its release.
func TestANameGivenAgainIsFound(t *testing.T) {
	t.Parallel()

	ok := "## [0.5.0] - 2026-11-09 \"Phileas Fogg\" 🎈\n\n" +
		"## [0.4.1] - 2026-11-08 \"Cinderella\" 👠\n\n" +
		"## [0.4.0] - 2026-11-06 \"Cinderella\" 👠\n"
	require.Empty(t, namesGivenAgain(ok))

	require.Equal(t, []string{`v0.4.1 "Cinderella", the name of v0.6.x`, `v0.4.0 "Cinderella", the name of v0.6.x`},
		namesGivenAgain("## [0.6.0] - 2026-11-10 \"Cinderella\" 👠\n\n"+ok))
	require.Equal(t, []string{`v0.4.0 "Phileas Fogg", the name of v0.5.x`},
		namesGivenAgain(strings.Replace(ok, "[0.4.0] - 2026-11-06 \"Cinderella\"", "[0.4.0] - 2026-11-06 \"Phileas Fogg\"", 1)))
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
