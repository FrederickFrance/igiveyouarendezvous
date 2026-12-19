package main

import (
	"fmt"
	"io"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// printMoves prints what each kind of move tried did, one line per kind,
// for -moves: how many were tried, made (they changed the schedule), kept by
// the search, kept and better than the schedule before, and how many gave a
// new best schedule.
func printMoves(w io.Writer, counts []planning.MoveCount) {
	fmt.Fprintf(w, "%-10s %10s %10s %10s %10s %10s\n", "move", "tried", "made", "kept", "better", "best")

	for _, c := range counts {
		if c.Tried == 0 {
			continue
		}

		fmt.Fprintf(w, "%-10s %10d %10d %10d %10d %10d\n", c.Move, c.Tried, c.Made, c.Kept, c.Better, c.Best)
	}
}
