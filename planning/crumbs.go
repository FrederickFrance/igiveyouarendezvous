package planning

import (
	"math/bits"
	"slices"
	"time"
)

// DefaultUsefulBreak is the shortest wait a recruiter can use for something
// else, when Options.UsefulBreak is nought.
const DefaultUsefulBreak = time.Hour

// Half an hour between two interviews is lost: too short to start on
// anything. Two hours in one piece are an afternoon's work. MinRecruiterBreaks
// counts the waits and not their length, MinRecruiterIdle their length and
// not their number; neither tells two hours in one piece from an hour and
// fifty minutes with ten more elsewhere, or four waits of half an hour.
// MinRecruiterCrumbs counts the time lost in the waits too short to be of
// use, and that time alone.

// usefulBreak returns Options.UsefulBreak, or the default.
func (o Options) usefulBreak() time.Duration {
	if o.UsefulBreak == 0 {
		return DefaultUsefulBreak
	}

	return o.UsefulBreak
}

// recruiterCrumbs returns the free time of recruiter h, between their
// interviews of a day, in pieces shorter than Options.UsefulBreak. A break
// of the day is no free time, and cuts it in two: half an hour before lunch
// and half an hour after are two pieces of half an hour.
func recruiterCrumbs(o Options, s *Schedule, h int) time.Duration {
	lost, useful := time.Duration(0), o.usefulBreak()
	breaks := o.everyDay(o.Breaks)

	for _, ivs := range recruiterDays(s, h) {
		slices.SortFunc(ivs, func(a, b Interview) int { return int(a.Start - b.Start) })

		end := ivs[0].End

		for _, iv := range ivs[1:] {
			if iv.Start > end {
				for _, free := range without([]Interval{{Start: end, End: iv.Start}}, breaks) {
					if d := free.End - free.Start; d < useful {
						lost += d
					}
				}
			}

			end = max(end, iv.End)
		}
	}

	return lost
}

// indexCrumbs prepares the count of MinRecruiterCrumbs, units of days: the
// slots outside the breaks, as a set, and how many slots in a row are of
// use.
func (s *searcher) indexCrumbs(units int) {
	if s.crumbsAt < 0 {
		return
	}

	s.crumbs = make([]int, units)
	s.working = newBitset(s.in.g.slots)

	for t, session := range s.in.session {
		if session >= 0 {
			s.working.set(t, t+1, true)
		}
	}

	step := s.in.g.step
	s.usefulSlots = int((s.in.o.usefulBreak() + step - 1) / step)
}

// countCrumbs returns the free slots between first and last, outside the
// breaks, in runs too short to be of use. The slots [from, to) count as
// busy on top of the bitset, as in countGaps.
func (s *searcher) countCrumbs(busy bitset, first, last, from, to int) int {
	if first < 0 {
		return 0
	}

	lost, run := 0, 0
	end := func() {
		if run < s.usefulSlots {
			lost += run
		}

		run = 0
	}

	for i := first >> 6; i <= last>>6; i++ {
		free := wordMask(i, first, last+1) & s.working[i] &^ (busy[i] | wordMask(i, from, to))

		for at := 0; at < 64; {
			rest := free >> at

			if rest&1 == 0 {
				end()

				if rest == 0 {
					break
				}

				at += bits.TrailingZeros64(rest)

				continue
			}

			n := min(bits.TrailingZeros64(^rest), 64-at)
			run += n
			at += n
		}
	}

	return lost // the last slot is busy, and ended the last run
}

// crumbIncrease is the growth of the free time of unit u too short to be of
// use if recruiter h is busy in [t, end): below nought when the interview
// fills a short wait. It guides the placement, as gapIncrease does.
func (s *searcher) crumbIncrease(h, u, t, end int) int {
	if s.crumbsAt < 0 {
		return 0
	}

	first, last := s.first[u], s.last[u]
	if first < 0 {
		return 0 // the only interview of the day
	}

	return s.countCrumbs(s.busy[h], min(first, t), max(last, end-1), t, end) - s.crumbs[u]
}

// callsAndCrumbs writes in score the candidates called back past the cap
// (see Options.MostCalled), the time lost in the short waits and the places that
// nobody could take.
func (s *searcher) callsAndCrumbs(score []int) {
	if s.calledAt >= 0 {
		score[s.calledAt] = s.overCalled(score[s.calledAt])
	}

	if s.crumbsAt >= 0 {
		for _, lost := range s.crumbs {
			score[s.crumbsAt] += lost
		}
	}

	if s.busiestAt >= 0 {
		for h := range s.in.p.Recruiters {
			score[s.busiestAt] += s.busiest(h)
		}
	}

	if s.coverAt >= 0 {
		score[s.coverAt] += s.countUncovered()
	}
}
