package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// The command is built with default.pgo (profile-guided optimisation, go
// build picks it up by itself): it must be there, a CPU profile, and one of
// the search, whose functions the compiler then optimises. It is written
// by scripts/pgo.go.
func TestTheCommandHasAProfileOfTheSearch(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("default.pgo")
	require.NoError(t, err, "go run scripts/pgo.go . cmd/igiveyouarendezvous/default.pgo")

	r, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err, "a CPU profile is compressed")

	raw, err := io.ReadAll(r)
	require.NoError(t, err)

	for _, function := range []string{"planning.(*searcher).move", "planning.(*searcher).bestPlacement"} {
		require.Contains(t, string(raw), function, "the profile is one of the search")
	}
}
