package planning

import (
	"slices"
	"time"
)

// blockSide is what a block takes with the interview it grows from: what
// touches it on both sides, or the interviews of one side only.
type blockSide int

// The sides of a block, one drawn for each move.
const (
	blockWhole  blockSide = iota // the interviews that touch, before and after
	blockAfter                   // those that follow only
	blockBefore                  // those that come before only
	blockSides
)

// piece is an interview of a block: where it is in the plans, and what it
// is there.
type piece struct {
	candidate, index int
	pl               placed
	in               bool
}

// shiftBlock is the block move (see Profile.Block): interviews that touch,
// each beginning when the one before it ends for somebody they share, move
// together, earlier or later by the same time. It draws an interview,
// grows its block (see growBlock) and tries every other time of the day
// for it, keeping the one that leaves the best schedule, a draw among the
// best. It tells whether it changed anything; when not, nothing changed.
//
// A block without a wait inside is what the other moves build and cannot
// move: whichever of its interviews goes first opens a wait for somebody,
// and with the waits above the rest among the objectives no schedule on
// the way is as good as the one left. Moved whole, it keeps its waits as
// they are.
func (s *searcher) shiftBlock() bool {
	if len(s.plans) == 0 {
		return false
	}

	// A few draws find a candidate with an interview, and cost nothing
	// like a pass over them all.
	for range 8 {
		c := s.rnd.IntN(len(s.plans))
		if len(s.plans[c]) == 0 {
			continue
		}

		i := s.rnd.IntN(len(s.plans[c]))

		return s.shiftBest(s.growBlock(c, i, blockSide(s.rnd.IntN(int(blockSides)))))
	}

	return false
}

// growBlock returns the interviews of the block that grows from interview
// i of candidate c, in the order of the plans: from one to the next, those
// of the same day that share somebody with it, recruiter or candidate, and
// touch it (see touch) on the side asked for. Several candidates received
// at once by a recruiter are always together, whatever the side.
func (s *searcher) growBlock(c, i int, side blockSide) []piece {
	day := s.in.day[s.plans[c][i].start]
	recruiters := len(s.in.p.Recruiters)

	if s.blockHolding == nil {
		s.blockHolding = make([][]int, recruiters+len(s.plans))
	}

	for _, who := range s.blockHeld {
		s.blockHolding[who] = s.blockHolding[who][:0]
	}

	s.blockPieces, s.blockHeld = s.blockPieces[:0], s.blockHeld[:0]

	hold := func(who, k int) {
		if len(s.blockHolding[who]) == 0 {
			s.blockHeld = append(s.blockHeld, who)
		}

		s.blockHolding[who] = append(s.blockHolding[who], k)
	}

	first := -1

	for a, plan := range s.plans {
		for j, pl := range plan {
			if s.in.day[pl.start] != day {
				continue
			}

			k := len(s.blockPieces)
			if a == c && j == i {
				first = k
			}

			s.blockPieces = append(s.blockPieces, piece{candidate: a, index: j, pl: pl})
			hold(recruiters+a, k)

			for _, h := range s.in.options[pl.option].recruiters {
				hold(h, k)
			}
		}
	}

	s.blockPieces[first].in = true
	s.blockTodo = append(s.blockTodo[:0], first)

	for len(s.blockTodo) > 0 {
		k := s.blockTodo[len(s.blockTodo)-1]
		s.blockTodo = s.blockTodo[:len(s.blockTodo)-1]
		from := s.blockPieces[k]

		reach := func(who, gap int) {
			for _, j := range s.blockHolding[who] {
				if to := &s.blockPieces[j]; !to.in && s.touch(from.pl, to.pl, gap, side) {
					to.in = true
					s.blockTodo = append(s.blockTodo, j)
				}
			}
		}

		reach(recruiters+from.candidate, minutesOf(s.in.o.MinGap.Duration))

		for _, h := range s.in.options[from.pl.option].recruiters {
			reach(h, minutesOf(s.in.p.Recruiters[h].MinGap))
		}
	}

	return slices.DeleteFunc(slices.Clone(s.blockPieces), func(q piece) bool { return !q.in })
}

// minutesOf is a time in whole minutes.
func minutesOf(d time.Duration) int { return int(d / time.Minute) }

// touch tells whether interview b, of somebody interview a holds too,
// touches it on the side asked for: it begins when a ends or, with a pause
// of gap minutes to keep between the two, no later than that pause asks; a
// begins so after b, for the other side. Two that overlap are held at once
// by a recruiter who receives several candidates: they touch on any side.
func (s *searcher) touch(a, b placed, gap int, side blockSide) bool {
	la, lb := s.in.options[a.option].length, s.in.options[b.option].length
	if a.start < b.start+lb && b.start < a.start+la {
		return true
	}

	step := minutesOf(s.in.g.step)

	if b.start > a.start {
		return side != blockBefore && s.in.minute[b.start]-s.endMinutes(a.start, la) < gap+step
	}

	return side != blockAfter && s.in.minute[a.start]-s.endMinutes(b.start, lb) < gap+step
}

// shiftBest moves a block by every number of slots that keeps it in its
// day, and keeps the one that leaves the best schedule, a draw among the
// best. It tells whether it changed anything. Each is tried and undone, so
// the log must hold nothing else: it is the first change of a move.
func (s *searcher) shiftBest(block []piece) bool {
	perDay := s.perDay
	low, high := perDay, 0

	for _, q := range block {
		at := q.pl.start % perDay
		low = min(low, at)
		high = max(high, at+s.in.options[q.pl.option].length)
	}

	// Everybody of the block out once: what is left is the others, whom
	// each time tried is held against before anything is put back.
	for k, q := range block {
		if k == 0 || block[k-1].candidate != q.candidate {
			s.set(q.candidate, nil)
		}
	}

	was := s.blockPlans(block)
	mark := len(s.log)
	best, ties := 0, 0

	for by := -low; by <= perDay-high; by++ {
		if by == 0 || !s.blockAt(block, was, by) {
			continue
		}

		score := s.score()
		s.undoTo(mark)

		switch k := compare(score, s.blockTop); {
		case best == 0 || k < 0:
			best, ties = by, 1
			s.blockTop = append(s.blockTop[:0], score...)
		case k == 0:
			ties++
			if s.rnd.IntN(ties) == 0 {
				best = by
			}
		}
	}

	if best == 0 || !s.blockAt(block, was, best) {
		s.undo()

		return false
	}

	return true
}

// blockPlans returns the plans the candidates of a block had before the
// block was taken out, one for each run of its pieces of one candidate.
func (s *searcher) blockPlans(block []piece) [][]placed {
	var plans [][]placed

	for k, q := range block {
		if k == 0 || block[k-1].candidate != q.candidate {
			plans = append(plans, s.log[len(plans)].plan)
		}
	}

	return plans
}

// blockAt puts the candidates of a block, out of the schedule, back with
// its interviews moved by that many slots and the others where they were,
// in was. It tells whether every rule holds; when not, nothing changed.
func (s *searcher) blockAt(block []piece, was [][]placed, by int) bool {
	for _, q := range block { // what fails most, and costs least, first
		opt := &s.in.options[q.pl.option]
		if _, open := slices.BinarySearch(opt.starts, q.pl.start+by); !open || !s.free(q.pl.option, q.pl.start+by) {
			return false
		}
	}

	mark, n := len(s.log), 0

	for k := 0; k < len(block); n++ {
		c := block[k].candidate
		plan := slices.Clone(was[n])

		for ; k < len(block) && block[k].candidate == c; k++ {
			plan[block[k].index].start += by
		}

		slices.SortFunc(plan, func(x, y placed) int { return x.start - y.start })

		if !s.fit(c, plan) {
			s.undoTo(mark)

			return false
		}

		s.set(c, plan)
	}

	return true
}
