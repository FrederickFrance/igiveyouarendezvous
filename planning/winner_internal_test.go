package planning

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Of workers that end on the same score, the first wins, whichever was told
// last; the result is then told again, unless the one told last is the
// winner, or holds a worse score. A better worker wins wherever it is.
// The race of the workers decides nothing here: one processor or several.
func TestTheWinnerOfTheWorkersIsTheFirstOfTheBest(t *testing.T) {
	t.Parallel()

	worker := func(score ...int) *searcher { return &searcher{best: solution{score: score}} }
	a, b, c := worker(1, 5), worker(1, 5), worker(1, 5)

	s, again := winner([]*searcher{a, b, c}, c)
	require.Same(t, a, s, "the first of a tie, though c was told last")
	require.True(t, again, "the end of the progress is the result")

	s, again = winner([]*searcher{a, b, c}, a)
	require.Same(t, a, s)
	require.False(t, again, "told last already")

	s, again = winner([]*searcher{a, b, c}, nil)
	require.Same(t, a, s)
	require.False(t, again, "nothing told")

	worse, better := worker(2, 0), worker(0, 9) // lower is better: the first objective first
	s, again = winner([]*searcher{a, worse, better}, worse)
	require.Same(t, better, s, "a better worker wins wherever it is")
	require.False(t, again, "the one told last holds a worse score: it was told before the better")
}
