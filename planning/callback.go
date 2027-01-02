package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
)

// A schedule announced is a promise: changing it means calling people back.
// Once somebody withdraws, the best schedule may call back everybody for a
// little less waiting, and the schedule as it is leaves a hole. In between,
// Options.MostCalled caps the candidates to call back, and CallBacks gives
// the best schedule found for nobody, one of them, two of them: the choice
// is left to whoever makes the calls.
//
// The cap is a criterion of the search's own, before every objective: how
// many candidates more than the cap are called back. So the search may pass
// through schedules that call back more, and never prefers one.
//
// The same trade, changes against quality, is made for university timetables
// by Lindahl et al. (2019).
//
// Reference:
//   - Lindahl, M., Stidsen, T., & Sørensen, M. (2019). Quality recovering of
//     university timetables. European Journal of Operational Research,
//     276(2), 422–435. https://doi.org/10.1016/j.ejor.2019.01.026

// called returns the candidates of p to call back when schedule s replaces
// previous: those who had interviews in previous and no longer have just
// those, by index.
func called(p *Problem, previous, s *Schedule) []int {
	if previous == nil {
		return nil
	}

	before, now := make([][]string, len(p.Candidates)), make([][]string, len(p.Candidates))

	for _, sched := range []struct {
		interviews []Interview
		of         [][]string
	}{{previous.Interviews, before}, {s.Interviews, now}} {
		for _, iv := range sched.interviews {
			if iv.Candidate >= 0 && iv.Candidate < len(p.Candidates) {
				sched.of[iv.Candidate] = append(sched.of[iv.Candidate], asBefore(p, iv))
			}
		}
	}

	var out []int

	for c := range before {
		slices.Sort(before[c])
		slices.Sort(now[c])

		if len(before[c]) > 0 && !slices.Equal(before[c], now[c]) {
			out = append(out, c)
		}
	}

	return out
}

// Called returns the candidates, by index, whom replacing previous by s
// calls back: those who had interviews in previous and no longer have just
// those, at the same times with the same recruiters. The candidates who had
// none are told of theirs, and not counted.
func (p *Problem) Called(previous, s *Schedule) []int { return called(p, previous, s) }

// checkMostCalled verifies Options.MostCalled.
func (o Options) checkMostCalled() error {
	switch {
	case o.MostCalled == nil:
		return nil
	case *o.MostCalled < 0:
		return errors.New("planning: a negative number of candidates to call back")
	case o.Previous == nil:
		return errors.New("planning: candidates to call back need a schedule they were told (Options.Previous)")
	}

	return nil
}

// indexCalled prepares the count of the candidates called back: all of
// those of Options.Previous from the start, and each plan that is what it
// was takes one off (see ownValue).
func (s *searcher) indexCalled(before [][]Interview) {
	if s.calledAt < 0 {
		return
	}

	s.told = make([]int, len(before))

	for c, ivs := range before {
		if s.told[c] = len(ivs); len(ivs) > 0 {
			s.total[s.calledAt]++
		}
	}
}

// callFixed counts the fixed interviews among the candidates called back,
// once for all: they are the same in every schedule.
func (s *searcher) callFixed(fixed []Interview) {
	if s.calledAt < 0 {
		return
	}

	back := map[int]bool{}
	for _, c := range called(s.in.p, s.in.o.Previous, &Schedule{Interviews: fixed}) {
		back[c] = true
	}

	same := 0

	for c, pinned := range s.pinned {
		if pinned && s.told[c] > 0 && !back[c] {
			same++
		}
	}

	s.total[s.calledAt] += s.sameFixed - same
	s.sameFixed = same
}

// asTold tells whether the plan of node n is what candidate c was told.
func (s *searcher) asTold(c int, n *node) bool {
	told := s.told[c]

	return told > 0 && n.kept == told && n.blocks == told
}

// freeToMove takes off vec, what a plan is worth, its being what the
// candidate was told, when the cap leaves room to call them back: the plan
// is then weighed on the objectives alone.
func (s *searcher) freeToMove(vec []int) {
	if s.calledAt >= 0 && s.overCalled(s.total[s.calledAt]) == 0 {
		vec[s.calledAt] = 0
	}
}

// pastTheCap returns how many candidates more than Options.MostCalled
// schedule s calls back; nought without a cap.
func pastTheCap(p *Problem, o Options, s *Schedule) int {
	if o.MostCalled == nil {
		return 0
	}

	return max(0, len(called(p, o.Previous, s))-*o.MostCalled)
}

// overCalled returns how many candidates more than the cap are called back,
// n of them being.
func (s *searcher) overCalled(n int) int {
	return max(0, n-*s.in.o.MostCalled)
}

// fewestCalled returns how many candidates every schedule calls back: those
// whose interviews no longer hold, and the fixed ones whose interviews are
// no longer those they were told.
func (s *searcher) fewestCalled() int {
	n := 0

	for c, told := range s.told {
		if told > 0 && !s.pinned[c] && s.keepable[c] < told {
			n++
		}

		if told > 0 && s.pinned[c] {
			n++
		}
	}

	return n - s.sameFixed
}

// CallBack is a schedule that calls back so many candidates (see CallBacks).
type CallBack struct {
	// Most is the cap it was searched under (see Options.MostCalled).
	Most int
	// Called are the candidates it calls back, by index: as many as the
	// cap at most, but for those whose interviews no longer hold at all.
	Called   []int
	Schedule *Schedule
}

// CallBacks searches what calling candidates back is worth, once a schedule
// announced (so.Start) no longer holds whole: somebody withdrew, a recruiter
// is away, a newcomer has to be met. It returns the best schedule found that
// calls back as few as it finds, nobody when the interviews left all hold;
// then those that are better for one more, two more, up to most more: each
// better than the one before on the objectives, with more calls. The first
// is always there; a cap that brings nothing is left out. The interviews
// marked Fixed never move.
//
// Each cap has an equal share of the time and of the moves, and starts from
// the schedule of the one before.
func CallBacks(ctx context.Context, p *Problem, o Options, so SearchOptions, most int) ([]CallBack, error) {
	return callBacks(ctx, p, o, so, most, func(k int) bool { return k <= most })
}

// CallBackAtMost is the best schedule that CallBacks finds with most calls
// more than it needs, at most: the last of its list, without searching the
// others.
func CallBackAtMost(ctx context.Context, p *Problem, o Options, so SearchOptions, most int) (CallBack, error) {
	backs, err := callBacks(ctx, p, o, so, most, func(k int) bool { return k == 0 || k == most })
	if err != nil {
		return CallBack{}, err
	}

	return backs[len(backs)-1], nil
}

// callBacks searches under each cap that wanted keeps, from none more than
// needed to most more.
func callBacks(ctx context.Context, p *Problem, o Options, so SearchOptions, most int, wanted func(k int) bool) ([]CallBack, error) {
	if so.Start == nil {
		return nil, errors.New("planning: candidates to call back need the schedule they were told (SearchOptions.Start)")
	}

	if most < 0 {
		return nil, errors.New("planning: a negative number of candidates to call back")
	}

	if o.Previous == nil {
		o.Previous = so.Start
	}

	var caps []int

	for k := range most + 1 {
		if wanted(k) {
			caps = append(caps, k)
		}
	}

	var out []CallBack

	deadline, timed := ctx.Deadline()
	iterations, fewest := so.Iterations, 0

	for i, k := range caps {
		ctx1, cancel := ctx, context.CancelFunc(func() {})
		if timed {
			ctx1, cancel = context.WithDeadline(ctx, time.Now().Add(time.Until(deadline)/time.Duration(len(caps)-i)))
		}

		if iterations > 0 {
			so.Iterations = max(1, iterations/len(caps))
		}

		// The first cap is nought: the search then calls back as few as it
		// finds, and the others come on top of them.
		atMost := fewest + k
		o.MostCalled = &atMost

		s, err := Search(ctx1, p, o, so)

		cancel()

		if err != nil {
			return nil, fmt.Errorf("calling back %d: %w", atMost, err)
		}

		back := CallBack{Most: atMost, Called: called(p, o.Previous, s), Schedule: s}

		if i == 0 {
			fewest = len(back.Called)
			back.Most = fewest
		}

		out = withBetter(out, back)
		so.Start = out[len(out)-1].Schedule

		if allProven(s.Scores) {
			break // nothing better, whoever is called back
		}

		select {
		case <-ctx.Done(): // no time left
			return out, nil
		default:
		}
	}

	return out, nil
}

// withBetter adds back to out, the schedules found with fewer calls, when it
// is better than the last of them; in its place when it has no more calls.
func withBetter(out []CallBack, back CallBack) []CallBack {
	if len(out) == 0 {
		return append(out, back)
	}

	last := out[len(out)-1]

	switch {
	case compareScores(back.Schedule.Scores, last.Schedule.Scores) >= 0:
		return out
	default: // in the place of those that call back as many or more
		for len(out) > 0 && len(back.Called) <= len(out[len(out)-1].Called) {
			out = out[:len(out)-1]
		}

		return append(out, back)
	}
}

// allProven tells whether every score is proven the best there is.
func allProven(scores []Score) bool {
	return !slices.ContainsFunc(scores, func(sc Score) bool { return !sc.Proven })
}
