package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// watchVersions runs scripts/versions.sh, without the network and without
// touching any issue (DRY_RUN), on a copy of the repository that holds goMod
// as its go.mod, against a module proxy that lists the versions of lists,
// by module path as the proxy writes it. Go and golangci-lint are up to
// date, so that only the modules are news.
func watchVersions(t *testing.T, goMod string, lists map[string]string) string {
	t.Helper()

	if runtime.GOOS == "js" || runtime.GOOS == "windows" {
		t.Skip("a shell script")
	}

	for _, tool := range []string{"sh", "curl", "awk", "sed", "sort"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}

	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		module, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/"), "/@v/list")
		list, known := lists[module]

		if !ok || !known {
			http.NotFound(w, r) // what the proxy answers for a module that does not exist

			return
		}

		_, _ = w.Write([]byte(list))
	}))
	t.Cleanup(proxy.Close)

	root := t.TempDir()
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "versions.sh"))
	require.NoError(t, err)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "scripts"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".github", "workflows"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "scripts", "versions.sh"), script, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.mod"), []byte(goMod), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".github", "workflows", "ci.yml"),
		[]byte("      - uses: golangci/golangci-lint-action\n        with:\n          version: v2.15.0\n"), 0o600))

	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(root, "scripts", "versions.sh"))
	cmd.Env = append(os.Environ(), "DRY_RUN=1", "GO_LATEST=1.27.4", "LINT_LATEST=v2.15.0",
		"MODULE_PROXY="+proxy.URL, "NO_PROXY=127.0.0.1,localhost", "no_proxy=127.0.0.1,localhost")

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s", out)

	return string(out)
}

// The weekly watch reports the latest major version of each module go.mod
// requires directly, when it is newer, which Dependabot never offers: a new major version is
// a module of another name. It found go.yaml.in/yaml/v4 v4.0.0 the day it
// was written, which nothing had told us about.
func TestTheVersionsWatchSeesTheNewMajorVersions(t *testing.T) {
	t.Parallel()

	goMod := `module example.com/watched

go 1.27.4

require (
	example.com/preview v1.2.3
	example.com/suffixed/v2 v2.0.0
	example.com/named/v8s v0.1.0
	example.com/Capital v1.0.0
	example.com/hidden/v2 v2.0.0 // indirect
)

require example.com/alone v1.0.0
`

	out := watchVersions(t, goMod, map[string]string{
		"example.com/preview/v2":   "v2.0.0-rc.1\n",                     // a preview is no release
		"example.com/suffixed/v3":  "v3.0.0\nv3.1.0\n",                  // the next major,
		"example.com/suffixed/v4":  "v4.0.0\nv4.1.0\nv4.10.0\nv4.2.0\n", // and the one after, v4.10.0 above v4.2.0
		"example.com/named/v8s/v2": "v2.1.0\n",                          // v8s is a name, not version 8
		"example.com/!capital/v2":  "v2.0.0\n",                          // the proxy writes capitals so
		"example.com/hidden/v3":    "v3.0.0\n",                          // indirect: not ours to raise
		"example.com/alone/v2":     "v2.0.0\n",                          // a require line of its own
	})

	require.Contains(t, out, "- example.com/suffixed/v2: v2.0.0 in go.mod, example.com/suffixed/v4 v4.10.0 released.")
	require.Contains(t, out, "- example.com/named/v8s: v0.1.0 in go.mod, example.com/named/v8s/v2 v2.1.0 released.")
	require.Contains(t, out, "- example.com/Capital: v1.0.0 in go.mod, example.com/Capital/v2 v2.0.0 released.")
	require.Contains(t, out, "- example.com/alone: v1.0.0 in go.mod, example.com/alone/v2 v2.0.0 released.")
	require.NotContains(t, out, "example.com/suffixed/v3 v3")
	require.NotContains(t, out, "example.com/preview:")
	require.NotContains(t, out, "example.com/hidden")
	require.Contains(t, out, "would run: gh issue create --title Versions to raise")
}

// Nothing new: no issue to open, and none open to close in a dry run.
func TestTheVersionsWatchIsQuietWhenAllIsUpToDate(t *testing.T) {
	t.Parallel()

	out := watchVersions(t, "module example.com/watched\n\ngo 1.27.4\n\nrequire example.com/done/v2 v2.3.0\n",
		map[string]string{"example.com/done/v3": "v3.0.0-beta.1\n"})

	require.Contains(t, out, "No new major version of the modules go.mod requires")
	require.NotContains(t, out, "would run")
}

// casePatterns returns the patterns of the case statements of a shell
// script, each the line it starts, as written: those that open a branch,
// after "in" or after the ";;" of the branch before. A case may start
// anywhere on its line, as in y=$(case $x in, and an esac may close its
// line with ;; or ). It reads the scripts as they are written, a case and
// its "in" on one line, a pattern on a line of its own; the job of the
// checks on macOS runs them all the same.
func casePatterns(script string) []string {
	var (
		patterns []string
		depth    int
		expect   bool // the next line opens a branch
	)

	opens := regexp.MustCompile(`(^|[\s;|(])case\s.*\sin$`)
	closes := regexp.MustCompile(`^esac\b`)

	for line := range strings.SplitSeq(script, "\n") {
		code := strings.TrimSpace(line)
		if strings.HasPrefix(code, "#") {
			continue
		}

		if i := strings.Index(code, " #"); i >= 0 && !strings.ContainsAny(code[:i], `"'`) {
			code = strings.TrimSpace(code[:i])
		}

		switch {
		case code == "":
			continue
		case opens.MatchString(code):
			depth++
			expect = true

			continue
		case closes.MatchString(code):
			depth--
			expect = depth > 0 && strings.HasSuffix(code, ";;")

			continue
		}

		if depth > 0 && expect {
			patterns = append(patterns, code)
		}

		expect = depth > 0 && strings.HasSuffix(code, ";;")
	}

	return patterns
}

// Every pattern of a case statement opens with its parenthesis, (v[0-9]*):
// without it, the bash 3.2 that is the sh of macOS takes the parenthesis
// that closes the pattern for the end of a $( ) around the statement, and
// cannot read the script at all. Dash and later versions of bash read both.
func TestTheScriptsOpenEveryCasePatternWithItsParenthesis(t *testing.T) {
	t.Parallel()

	scripts, err := filepath.Glob(filepath.Join("..", "..", "scripts", "*.sh"))
	require.NoError(t, err)
	require.NotEmpty(t, scripts)

	cases := 0

	for _, name := range scripts {
		data, err := os.ReadFile(name)
		require.NoError(t, err)

		for _, pattern := range casePatterns(string(data)) {
			require.True(t, strings.HasPrefix(pattern, "("), "%s: %q opens no parenthesis", filepath.Base(name), pattern)

			cases++
		}
	}

	require.Positive(t, cases, "the scripts have case statements to check")
	require.Equal(t, []string{"(a)", "(*) b ;;", "(c)"}, casePatterns("case $x in\n(a)\n  case $y in\n  (*) b ;; # note\n  esac\n  ;;\n(c)\n  d\n  ;;\nesac\n"),
		"the patterns of a nested case too, and no line of a branch")
	require.Equal(t, []string{"v[0-9]*)", "(*) b ;;", "(c) d ;;"},
		casePatterns("y=$(case $x in\n  v[0-9]*)\n    case $y in\n    (*) b ;;\n    esac ;;\n  (c) d ;;\nesac)\n"),
		"a case inside $( ), which bash 3.2 misreads, and an esac that ends a branch")
}
