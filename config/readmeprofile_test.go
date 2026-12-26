package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Both readmes show a profile file, and it is the only place where the
// whole set of its keys is written out. The file they show is read by the
// program as it is written there, and it holds every key a profile file
// may have: a key the program reads and the readmes do not show is a
// setting nobody reading the documentation can find.
func TestTheReadmesShowEveryKeyOfAProfileFile(t *testing.T) {
	t.Parallel()

	for _, readme := range []string{"README.md", "README.fr.md"} {
		data, err := os.ReadFile(filepath.Join("..", readme))
		require.NoError(t, err)

		const open, end = "  ```yaml\n  base: default\n", "  ```\n"

		text := string(data)

		from := strings.Index(text, open)
		require.GreaterOrEqual(t, from, 0, "%s shows no profile file", readme)

		block := text[from+len("  ```yaml\n"):]

		to := strings.Index(block, end)
		require.GreaterOrEqual(t, to, 0, "%s: the profile file it shows has no end", readme)

		var file strings.Builder

		shown := map[string]bool{}

		for line := range strings.SplitSeq(block[:to], "\n") {
			line = strings.TrimPrefix(line, "  ")
			file.WriteString(line + "\n")

			if key, _, found := strings.Cut(line, ":"); found {
				shown[key] = true
			}
		}

		pr, err := ReadProfile([]byte(file.String()), "readme")
		require.NoError(t, err, "%s: the profile file it shows is not read", readme)
		require.Equal(t, "steady", pr.Name, readme)

		for key := range profileKeys {
			require.True(t, shown[key], "%s: the profile file it shows has no %s", readme, key)
		}

		for key := range shown {
			require.Contains(t, profileKeys, key, "%s: the profile file it shows has a key the program does not read", readme)
		}
	}
}
