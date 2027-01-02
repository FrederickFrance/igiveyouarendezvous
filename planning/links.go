package planning

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Link is a choice made once for the whole schedule: groups of recruiters,
// of which the schedule meets one at most. The morning train or the next
// one, each with what goes with it — its platform, its ride, the hours the
// town is reached at: whoever takes a step of the one takes no step of the
// other.
//
// A candidate still chooses for themselves, among the alternatives of a
// choice (see Request.Choice); the link is what makes all of them choose
// the same. A schedule that meets nobody of any group breaks nothing.
type Link struct {
	// Groups lists the groups, as indexes in Problem.Recruiters: two at
	// least, none empty. A recruiter is in one group of one link at most,
	// and holds interviews at one desk.
	Groups [][]int
}

// maxWorlds is the largest number of combinations of groups the links of
// a problem may make: Search makes a search for each.
const maxWorlds = 64

// unlinked returns p without its links: the problem every combination of
// groups is a part of, with the same recruiters, candidates and requests.
func (p *Problem) unlinked() *Problem {
	q := *p
	q.Links = nil

	return &q
}

// checkLinksGiven validates the links as they are written.
func (p *Problem) checkLinksGiven() error {
	seen := map[int]bool{}
	worlds := 1

	for _, l := range p.Links {
		if len(l.Groups) < 2 {
			return errors.New("planning: a choice made once for the whole schedule (one-of) is between two groups of recruiters or more")
		}

		if worlds *= len(l.Groups); worlds > maxWorlds {
			return fmt.Errorf("planning: the choices made once for the whole schedule (one-of) make more than %d combinations: a search is made for each", maxWorlds)
		}

		for _, group := range l.Groups {
			if len(group) == 0 {
				return errors.New("planning: a choice made once for the whole schedule (one-of) has a group of nobody")
			}

			for _, h := range group {
				switch {
				case h < 0 || h >= len(p.Recruiters):
					return fmt.Errorf("planning: a choice made once for the whole schedule (one-of) names recruiter %d, of %d", h, len(p.Recruiters))
				case seen[h]:
					return fmt.Errorf("planning: %s is named twice in the choices made once for the whole schedule (one-of): a recruiter is in one group, once", p.Recruiters[h].Name)
				case p.Recruiters[h].Desks > 1:
					return fmt.Errorf("planning: %s holds interviews at %d desks: a recruiter of a choice made once for the whole schedule (one-of) has one",
						p.Recruiters[h].Name, p.Recruiters[h].Desks)
				}

				seen[h] = true
			}
		}
	}

	return nil
}

// checkLinks verifies that the schedule meets the recruiters of one group
// at most of each link of p, which checkLinksGiven has validated.
func checkLinks(p *Problem, s *Schedule) error {
	for _, l := range p.Links {
		taken, who := -1, 0

		for g, group := range l.Groups {
			h, ok := metAmong(s, group)
			if !ok {
				continue
			}

			if taken >= 0 {
				return fmt.Errorf("%s and %s both have interviews: the schedule meets %s or %s, and not both",
					p.Recruiters[who].Name, p.Recruiters[h].Name, p.groupNames(l.Groups[taken]), p.groupNames(group))
			}

			taken, who = g, h
		}
	}

	return nil
}

// metAmong returns a recruiter of the group who has an interview in the
// schedule, the first of the group; false when none has.
func metAmong(s *Schedule, group []int) (int, bool) {
	for _, h := range group {
		if slices.ContainsFunc(s.Interviews, func(iv Interview) bool { return slices.Contains(iv.Recruiters, h) }) {
			return h, true
		}
	}

	return 0, false
}

// groupNames names the recruiters of a group.
func (p *Problem) groupNames(group []int) string {
	names := make([]string, len(group))
	for i, h := range group {
		names[i] = p.Recruiters[h].Name
	}

	return strings.Join(names, " + ")
}

// worlds lists the combinations of groups the links allow: for each, the
// recruiters left out, those of every group but the one taken of each
// link. The first takes the first group of every link.
func (p *Problem) worlds() [][]int {
	out := [][]int{nil}

	for _, l := range p.Links {
		var next [][]int

		for _, left := range out {
			for g := range l.Groups {
				world := slices.Clone(left)

				for k, group := range l.Groups {
					if k != g {
						world = append(world, group...)
					}
				}

				next = append(next, world)
			}
		}

		out = next
	}

	return out
}

// without returns p, which has no link, with the recruiters left out
// available at no time: the problem of one combination of groups, with the
// same recruiters, candidates and requests.
func (p *Problem) without(left []int) *Problem {
	q := *p
	q.Recruiters = slices.Clone(p.Recruiters)

	for _, h := range left {
		q.Recruiters[h].Availability = []Interval{}
	}

	return &q
}

// searchLinked is Search for a problem with links: a search for each
// combination of groups, on the problem where the recruiters of the other
// groups are away, and the best of their schedules, compared on the
// problem as it is. The budget, moves or time, is shared equally between
// the combinations; the progress told goes one way across them, with the
// time and the moves of the combinations before, and ends on the schedule
// returned; the moves are counted once, for all of them.
//
// A schedule to start from is taken as Clean leaves it, with the
// interviews of one group at most of each link: what Clean says it keeps
// is what the search starts from. What is fixed is kept, as without
// links: no combination is searched that would leave out the recruiter of
// a fixed interview Clean keeps. The interviews that are not fixed leave
// the choice open: the other combinations are searched too, from those of
// these interviews they can hold.
//
// The schedule comes with the scores of the problem without its links,
// and with the bounds and the proofs Clean gives for that problem: they
// hold with the links, which only forbid schedules. What a search proves
// on its way holds for its combination alone, and is not kept.
func searchLinked(ctx context.Context, p *Problem, o Options, so SearchOptions) (*Schedule, error) {
	if err := p.given(o); err != nil {
		return nil, err
	}

	var (
		base    = p.unlinked()
		worlds  = p.worlds()
		tell    = so.Progress
		count   = so.Moves
		best    *Schedule
		told    *Schedule
		failure error
		elapsed time.Duration // of the combinations searched before
		made    int           // their moves, those of the worker that made the most
		counts  []MoveCount
	)

	if so.Start != nil {
		cleaned, err := cleanLinked(p, o, so.Start)
		if err != nil {
			return nil, err
		}

		so.Start = cleaned.Schedule
		worlds = slices.DeleteFunc(worlds, func(left []int) bool { return fixedWith(cleaned.Schedule, left) })
	}

	// A schedule is described for the problem as it is: its scores, and
	// who is away or out of reach, are not those of a combination where
	// half of the recruiters are away.
	whole := func(s *Schedule) (*Schedule, bool) {
		cleaned, err := Clean(base, o, s)
		if err != nil || len(cleaned.Dropped)+len(cleaned.Rejected) > 0 {
			return nil, false
		}

		return cleaned.Schedule, true
	}

	better := func(a, b *Schedule) bool { // the cap on those called back comes before the objectives
		if over := pastTheCap(p, o, a) - pastTheCap(p, o, b); over != 0 {
			return over < 0
		}

		return compareScores(a.Scores, b.Scores) < 0
	}

	if tell != nil {
		so.Progress = func(pr Progress) {
			sched, ok := whole(pr.Schedule)
			if !ok || told != nil && !better(sched, told) {
				return
			}

			told = sched
			pr.Schedule, pr.Scores = sched, sched.Scores
			pr.Elapsed += elapsed
			pr.Iterations += made

			tell(pr)
		}
	}

	// The time of a history made again is that of the whole search too,
	// the combinations before counted; its moves are those of the
	// combination, which its length was counted from.
	if changed := so.HistoryChanged; changed != nil {
		so.HistoryChanged = func(h HistoryChange) {
			h.Elapsed += elapsed

			changed(h)
		}
	}

	if count != nil {
		so.Moves = func(c []MoveCount) {
			if counts == nil {
				counts = slices.Clone(c)

				return
			}

			for i := range c {
				counts[i].Tried += c[i].Tried
				counts[i].Made += c[i].Made
				counts[i].Kept += c[i].Kept
				counts[i].Better += c[i].Better
				counts[i].Best += c[i].Best
			}
		}
	}

	moves := so.Iterations

	for i, left := range worlds {
		sub, cancel := ctx, context.CancelFunc(func() {})

		if deadline, ok := ctx.Deadline(); ok {
			share := time.Until(deadline) / time.Duration(len(worlds)-i)
			sub, cancel = context.WithTimeout(ctx, share)
		}

		if moves > 0 {
			so.Iterations = max(moves/len(worlds), 1)
		}

		began, moved := time.Now(), 0
		so.spent = func(n int) { moved = n }

		s, err := Search(sub, base.without(left), o, so)

		cancel()

		elapsed += time.Since(began)
		made += moved

		if err != nil {
			if failure == nil {
				failure = err
			}

			continue
		}

		if sched, ok := whole(s); ok && (best == nil || better(sched, best)) {
			best = sched
		}
	}

	if count != nil && counts != nil { // whenever a search ran, even when no schedule is returned
		count(counts)
	}

	if best == nil {
		if failure == nil {
			failure = errors.New("planning: no combination of the choices made once for the whole schedule (one-of) gave a schedule")
		}

		return nil, failure
	}

	if tell != nil && (told == nil || !sameInterviews(told.Interviews, best.Interviews)) {
		tell(Progress{Elapsed: elapsed, Iterations: made, Scores: best.Scores, Schedule: best.clone()})
	}

	return best, nil
}

// fixedWith tells whether the schedule holds a fixed interview with one
// of the recruiters.
func fixedWith(s *Schedule, recruiters []int) bool {
	return slices.ContainsFunc(s.Interviews, func(iv Interview) bool {
		return iv.Fixed && slices.ContainsFunc(recruiters, func(h int) bool { return slices.Contains(iv.Recruiters, h) })
	})
}

// cleanLinked is Clean for a problem with links: of a schedule that meets
// two groups of a link, it keeps the interviews of one, the group with the
// most fixed interviews, then with the most interviews, then the first.
// The plans that hold an interview of another group are left out as Clean
// leaves out what no longer holds, a fixed plan whole, and the reason
// given is the link — for what the link alone leaves out: an interview
// that no longer fits anyway keeps the reason it has without the links.
// The schedule kept is described for the problem as it is, where nobody
// is away: its scores, its bounds, and what is impossible.
func cleanLinked(p *Problem, o Options, start *Schedule) (*Cleaned, error) {
	if err := p.given(o); err != nil {
		return nil, err
	}

	base := p.unlinked()

	cleaned, err := Clean(base, o, start)
	if err != nil || checkLinks(p, cleaned.Schedule) == nil {
		return cleaned, err
	}

	left, why := p.groupsLeft(cleaned.Schedule)

	kept, err := Clean(base.without(left), o, start)
	if err != nil {
		return nil, err
	}

	// What the problem without its links leaves out already is left out
	// for the reason it gives; the link is the reason of the rest, and not
	// the hours of a recruiter who is there.
	for i := range kept.Dropped {
		d := &kept.Dropped[i]

		if k := slices.IndexFunc(cleaned.Dropped, func(x Dropped) bool { return sameInterview(x.Interview, d.Interview) }); k >= 0 {
			d.Reason = cleaned.Dropped[k].Reason
		} else if h, ok := firstAmong(d.Interview.Recruiters, left); ok {
			d.Reason = why[h]
		}
	}

	for i := range kept.Rejected {
		r := &kept.Rejected[i]

		if k := slices.IndexFunc(cleaned.Rejected, func(x Rejected) bool { return x.Candidate == r.Candidate }); k >= 0 {
			r.Reason = cleaned.Rejected[k].Reason

			continue
		}

		for _, iv := range r.Interviews {
			if h, ok := firstAmong(iv.Recruiters, left); ok {
				r.Reason = why[h]

				break
			}
		}
	}

	if whole, err := Clean(base, o, kept.Schedule); err == nil && len(whole.Dropped)+len(whole.Rejected) == 0 {
		kept.Schedule = whole.Schedule
	}

	return kept, nil
}

// groupsLeft chooses, for each link, the group a schedule that meets
// several of them keeps: the one with the most fixed interviews, then
// with the most interviews, then the first. It returns the recruiters of
// the other groups, and for each of them what says why their interviews
// are left out: the schedule keeps the group whose interviews are fixed,
// and starts from it otherwise, the search being free to leave it.
func (p *Problem) groupsLeft(s *Schedule) (left []int, why map[int]string) {
	why = map[int]string{}

	for _, l := range p.Links {
		taken, most := 0, [2]int{-1, -1}

		for g, group := range l.Groups {
			n := [2]int{} // the fixed interviews of the group, then all of them

			for _, iv := range s.Interviews {
				if slices.ContainsFunc(group, func(h int) bool { return slices.Contains(iv.Recruiters, h) }) {
					n[1]++

					if iv.Fixed {
						n[0]++
					}
				}
			}

			if n[0] > most[0] || n[0] == most[0] && n[1] > most[1] {
				taken, most = g, n
			}
		}

		does := "starts from"
		if most[0] > 0 {
			does = "keeps"
		}

		for g, group := range l.Groups {
			if g == taken {
				continue
			}

			left = append(left, group...)

			for _, h := range group {
				why[h] = fmt.Sprintf("held with %s: the schedule meets %s or %s, and not both, and it %s %s",
					p.Recruiters[h].Name, p.groupNames(l.Groups[taken]), p.groupNames(group), does, p.groupNames(l.Groups[taken]))
			}
		}
	}

	return left, why
}

// sameInterview tells whether two interviews are one: the same candidate
// with the same recruiters at the same time.
func sameInterview(a, b Interview) bool {
	return a.Candidate == b.Candidate && a.Start == b.Start && a.End == b.End && slices.Equal(a.Recruiters, b.Recruiters)
}

// firstAmong returns the first of the recruiters that is one of those
// named; false when none is.
func firstAmong(recruiters, named []int) (int, bool) {
	for _, h := range recruiters {
		if slices.Contains(named, h) {
			return h, true
		}
	}

	return 0, false
}
