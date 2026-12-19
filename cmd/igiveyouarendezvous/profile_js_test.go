//go:build js && wasm

package main

import (
	"io"
	"testing"

	"github.com/stretchr/testify/require"
)

// The demo has no disk to write profiles to, and no flag for them.
func TestTheDemoHasNoProfiles(t *testing.T) {
	t.Parallel()

	_, err := parseFlags([]string{"-cpuprofile", "cpu.prof"}, io.Discard)
	require.ErrorContains(t, err, "flag provided but not defined: -cpuprofile")
}
