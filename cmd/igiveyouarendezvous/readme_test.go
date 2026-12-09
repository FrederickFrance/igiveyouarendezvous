package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// readmes returns the READMEs of the repository, in every language, by name.
func readmes(t *testing.T) map[string]string {
	t.Helper()

	names, err := filepath.Glob(filepath.Join("..", "..", "README*.md"))
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(names), 7, "English, French and the five short ones")

	texts := map[string]string{}

	for _, name := range names {
		data, err := os.ReadFile(name)
		require.NoError(t, err)

		texts[filepath.Base(name)] = string(data)
	}

	return texts
}

// A README that names a version of Go names the one the module asks for:
// the short ones still said 1.27.3 when go.mod had moved on.
func TestTheReadmesAskForTheGoOfTheModule(t *testing.T) {
	t.Parallel()

	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	require.NoError(t, err)

	found := regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)$`).FindStringSubmatch(string(mod))
	require.Len(t, found, 2, "the go line of go.mod")

	asked := regexp.MustCompile(`\bGo (\d+\.\d+\.\d+)`)
	named := 0

	for name, text := range readmes(t) {
		for _, version := range asked.FindAllStringSubmatch(text, -1) {
			require.Equal(t, found[1], version[1], name)

			named++
		}
	}

	require.GreaterOrEqual(t, named, 5, "English, French, German, Italian and Thai name it")
}

// The links of a README lead somewhere: a file of the repository, and for
// the English README, which the short ones point into, a section it has.
func TestTheLinksOfTheReadmesLeadSomewhere(t *testing.T) {
	t.Parallel()

	texts := readmes(t)
	link := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading := regexp.MustCompile(`(?m)^#+ (.+)$`)
	kept := regexp.MustCompile(`[^\p{L}\p{N} -]`)

	sections := map[string]map[string]bool{}

	for name, text := range texts {
		sections[name] = map[string]bool{}

		for _, title := range heading.FindAllStringSubmatch(text, -1) {
			anchor := strings.ReplaceAll(kept.ReplaceAllString(strings.ToLower(title[1]), ""), " ", "-")
			sections[name][anchor] = true
		}
	}

	checked := 0

	for name, text := range texts {
		for _, found := range link.FindAllStringSubmatch(text, -1) {
			target := found[1]
			if strings.Contains(target, "://") {
				continue
			}

			file, anchor, _ := strings.Cut(target, "#")
			if file == "" {
				file = name
			}

			_, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(file)))
			require.NoError(t, err, "%s links to %s", name, target)

			if anchor != "" && sections[file] != nil {
				require.True(t, sections[file][anchor], "%s links to %s: no such section", name, target)
			}

			checked++
		}
	}

	require.Greater(t, checked, 100)
}
