package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Acme, at two desks, receives Ada and Ben in the one hour there is: the
// output tells the desk of each interview.
func TestTheOutputTellsTheDesks(t *testing.T) {
	t.Parallel()

	const fair = `day: 09:00-10:00
duration: 1h
recruiters: {Acme: {desks: 2}}
candidates:
  Ada: {meet: [Acme]}
  Ben: {meet: [Acme]}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-iterations", "500"}, strings.NewReader(fair), &out, &out))
	require.Contains(t, out.String(), "Acme (desk 1)")
	require.Contains(t, out.String(), "Acme (desk 2)")
}
