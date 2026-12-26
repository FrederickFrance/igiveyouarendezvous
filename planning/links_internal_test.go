package planning

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The moves a search hands to the progress of the next combination of
// groups are those of the worker that made the most, over its phases: the
// fifty of a search of two phases of twenty-five, and not the twenty-five
// of the last.
func TestTheMovesOfASearchAreThoseOfItsBusiestWorkerOverItsPhases(t *testing.T) {
	t.Parallel()

	require.Equal(t, 50, phase{moves: []int{25, 30}}.most(phase{moves: []int{25, 10}}))
	require.Equal(t, 7, phase{moves: []int{5, 7}}.most(phase{}), "one phase")
	require.Equal(t, 9, phase{moves: []int{5, 9}}.most(phase{moves: []int{3}}), "a worker the phase before did not have")
	require.Zero(t, phase{}.most(phase{moves: []int{3}}))
}
