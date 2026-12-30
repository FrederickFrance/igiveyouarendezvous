package planning

// moveID names a move of the search in the registry (see registry).
type moveID int

// The moves of the search, the ones drawn apart first, in the order they
// are drawn (see drawnApart), then the ones the yields choose between (see
// move).
const (
	exactMove moveID = iota
	kempeMove
	recomposeMove
	swapMove
	reassignMove
	robinMove
	compoundMove
	blockMove
	retimeMove
	waveMove
	cutMove
	ruinMove
	moveIDs
)

// noMove is the move made when none was, or when it was taken back.
const noMove moveID = -1

// apartMoves is the number of moves drawn apart, first in the registry.
const apartMoves = retimeMove

// aMove is an entry of the registry: what a move is called, the problems
// it suits and, for a move drawn apart, its share and the move itself.
type aMove struct {
	name string
	// suits tells whether the problem calls for the move. Nothing is drawn
	// for a move that does not suit it, so that the moves of the other
	// problems, and their schedules for a seed, stay what they were.
	suits func(s *searcher) bool
	// drawn draws whether this move is tried now, on its share; nil for the
	// moves the yields choose between.
	drawn func(s *searcher) bool
	// try makes the move and tells whether it changed anything; nil for the
	// moves the yields choose between.
	try func(s *searcher) bool
}

// registry is the registry of the moves of the search, in the order of their
// moveID.
var registry = [moveIDs]aMove{
	exactMove: {
		name:  "exact",
		suits: func(s *searcher) bool { return s.exact > 0 }, // asked for (SearchOptions.Exact)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.exact },
		try:   (*searcher).exactDay,
	},
	kempeMove: {
		name:  "kempe",
		suits: func(s *searcher) bool { return s.kempe > 0 }, // not turned off (SearchOptions.Kempe)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.kempe },
		try:   (*searcher).kempeExchange,
	},
	recomposeMove: {
		name:  "recompose",
		suits: func(s *searcher) bool { return s.recomposing && s.prof.Recompose > 0 }, // a team interview may change its members
		drawn: func(s *searcher) bool { return s.rnd.IntN(s.prof.Recompose) == 0 },
		try:   (*searcher).recompose,
	},
	swapMove: {
		name:  "swap",
		suits: func(s *searcher) bool { return s.swapping && s.prof.Swap > 0 }, // scores, or a least or most of meetings (see indexSwaps)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.prof.Swap },
		try:   (*searcher).swapChoices,
	},
	reassignMove: {
		name:  "reassign",
		suits: func(s *searcher) bool { return s.reassigning && s.prof.Reassign > 0 }, // scores to weigh by (see indexSwaps)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.prof.Reassign },
		try:   (*searcher).reassign,
	},
	robinMove: {
		name:  "chain",
		suits: func(s *searcher) bool { return s.robbing && s.prof.Chain > 0 }, // scores and a maximum (see indexRobin)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.prof.Chain },
		try:   (*searcher).robin,
	},
	compoundMove: {
		name:  "compound",
		suits: func(s *searcher) bool { return s.compounding && s.prof.Compound > 0 }, // choices, and the setting (see Profile.Compound)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.prof.Compound },
		try:   (*searcher).compound,
	},
	blockMove: {
		name:  "block",
		suits: func(s *searcher) bool { return s.prof.Block > 0 }, // the setting (see Profile.Block)
		drawn: func(s *searcher) bool { return s.rnd.Float64() < s.prof.Block },
		try:   (*searcher).shiftBlock,
	},
	retimeMove: {name: "retime", suits: func(*searcher) bool { return true }},
	waveMove:   {name: "wave", suits: func(s *searcher) bool { return s.prof.Wave != 0 }},
	cutMove:    {name: "cut", suits: (*searcher).cuttable}, // some candidate has enough interviews
	ruinMove:   {name: "ruin", suits: func(*searcher) bool { return true }},
}

// MoveCount is what a search did with one kind of move (see
// SearchOptions.Moves).
type MoveCount struct {
	// Move names the kind: "exact" (SearchOptions.Exact), "kempe"
	// (SearchOptions.Kempe), "recompose" (the members of a team interview),
	// "swap" (two candidates exchange their choices), "reassign" (a few
	// recruiters' interviews given again at once), "chain" (a chain of
	// places), "compound" (a candidate left out comes in where another
	// meets a different recruiter of a choice), "block" (interviews that
	// touch moved together), "retime" (a day re-timed), "wave" (an
	// interview put back with its neighbours pushed apart), "cut" (a piece
	// of a plan rebuilt) or "ruin" (a few candidates taken out and put
	// back).
	Move string
	// Tried counts the moves of the kind drawn and tried; Made those that
	// changed the schedule, a ruin always, even when a rule over several
	// candidates then took the move back; Kept those the search kept,
	// within those rules; Better those kept that made the schedule better
	// than it was; Best those that gave a new best schedule, to the worker
	// that made them and in the phase of the search they were made in (the
	// coarse grid, the objectives before the changes, then all of them).
	// The moves of a shake, when the search is stuck, are tried and made,
	// and kept whatever they cost, but not counted as kept.
	Tried, Made, Kept, Better, Best int
}

// counted adds what the searcher did with each kind of move to counts.
func (s *searcher) counted(counts *[moveIDs]MoveCount) {
	for id := range moveIDs {
		c := &counts[id]
		c.Move = registry[id].name
		c.Tried += s.tried[id]
		c.Made += s.made[id]
		c.Kept += s.held[id]
		c.Better += s.better[id]
		c.Best += s.bests[id]
	}
}

// drawnApart makes one of the moves drawn on a share of their own, ahead of
// the others, and tells whether it made one: in the order of the registry,
// each move that suits the problem is drawn on its share, and the first one
// drawn that changes anything is the move. A move that breaks a rule over
// several candidates is taken back (see fair), and still counts as made.
// On the share asked for, the exact re-timing of one recruiter's day
// (SearchOptions.Exact), then two times of the schedule exchanged along a
// chain of interviews (SearchOptions.Kempe); nought draws nothing. Then a
// team interview changes its members for all its candidates at once (see
// recompose). Then, on a problem with scores, two candidates exchange their
// choices (see swapChoices), or a few recruiters' interviews are given back
// the best way at once (see reassign), or a chain of places gives a
// candidate a recruiter who is full (see robin). The move it made is in
// s.moved.
func (s *searcher) drawnApart() bool {
	for id := range apartMoves {
		m := &registry[id]
		if !m.suits(s) || !m.drawn(s) {
			continue
		}

		s.tried[id]++

		if !m.try(s) {
			continue
		}

		s.made[id]++
		s.moved = id

		if !s.fair() {
			s.undo()
			s.moved = noMove
		}

		return true
	}

	return false
}
