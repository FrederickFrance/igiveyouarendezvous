package planning

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Of workers that end on the same score, the first wins, whichever
// finished first. A better worker wins wherever it is. The race of the
// workers decides nothing here: one processor or several.
func TestTheWinnerOfTheWorkersIsTheFirstOfTheBest(t *testing.T) {
	t.Parallel()

	worker := func(score ...int) *searcher { return &searcher{best: solution{score: score}} }
	a, b, c := worker(1, 5), worker(1, 5), worker(1, 5)

	require.Same(t, a, winner([]*searcher{a, b, c}), "the first of a tie")
	require.Same(t, b, winner([]*searcher{b, c, a}), "the first of a tie")

	worse, better := worker(2, 0), worker(0, 9) // lower is better: the first objective first
	require.Same(t, better, winner([]*searcher{a, worse, better}), "a better worker wins wherever it is")
	require.Same(t, better, winner([]*searcher{better, a, worse}))
}
