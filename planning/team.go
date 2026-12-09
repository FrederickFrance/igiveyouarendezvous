package planning

import "slices"

// recomposeEvery is one in how many moves tries to recompose a team
// interview, when there is a team to recompose (see recompose).
const recomposeEvery = 8

// recomposable tells whether a team interview may change its members: some
// candidate meets a team with a member it can do without (see Request.Team).
func (in *instance) recomposable() bool {
	return slices.ContainsFunc(in.p.Requests, func(r Request) bool { return r.Team > 0 && r.Optional })
}

// recompose changes the members of one team interview for every candidate
// who sits in it: one more member, free then, or one less of those the team
// can do without, as long as one is left. One candidate at a time could do
// neither, since a sitting has one composition: the first to move would
// find their companions in the way, and a member is worth adding to a
// sitting only for all of it at once. It tells whether it changed
// anything; the changes are in the log, for the caller to weigh or undo.
func (s *searcher) recompose() bool {
	type spot struct{ candidate, index int }

	var held []spot

	for c, plan := range s.plans {
		for i, pl := range plan {
			if s.in.options[pl.option].comp > 0 {
				held = append(held, spot{c, i})
			}
		}
	}

	if len(held) == 0 {
		return false
	}

	pick := held[s.rnd.IntN(len(held))]
	pl := s.plans[pick.candidate][pick.index]
	opt := &s.in.options[pl.option]
	first := s.in.p.Requests[opt.requests[0]]
	team := s.in.p.Teams[first.Team-1]
	h := team[s.rnd.IntN(len(team))]

	// The member comes or goes for all those seated, or for nobody.
	var seated []spot

	for c, plan := range s.plans {
		for i, q := range plan {
			if c == pick.candidate && i == pick.index || s.sameSitting(pl, opt, q, &s.in.options[q.option]) {
				seated = append(seated, spot{c, i})

				break
			}
		}
	}

	plans := make([][]placed, len(seated))

	for k, sp := range seated {
		q := s.plans[sp.candidate][sp.index]

		o, ok := s.swapMember(sp.candidate, q.option, h)
		if _, open := slices.BinarySearch(s.in.options[o].starts, q.start); !ok || !open {
			return false
		}

		plans[k] = slices.Clone(s.plans[sp.candidate])
		plans[k][sp.index].option = o
	}

	// Everybody out first, so that the old composition and the new one
	// never meet on the slots of a member; then back in, the first making
	// the new sitting and the others joining it, as long as it has room
	// for them: a newcomer with fewer seats may not.
	for _, sp := range seated {
		s.set(sp.candidate, nil)
	}

	for k, sp := range seated {
		if s.fits(sp.candidate, plans[k]) != "" {
			s.undo()

			return false
		}

		s.set(sp.candidate, plans[k])
	}

	return true
}

// swapMember returns the option of candidate c that holds what option o
// holds, with member h of its team or without them: the same length and the
// same place, among the options the search may use. It tells whether there
// is one: a member the team cannot do without never goes, nor does the
// last one, and a member nobody can meet then is no option at all.
func (s *searcher) swapMember(c, o, h int) (int, bool) {
	opt := &s.in.options[o]
	meeting := s.in.p.Requests[opt.requests[0]].Meeting

	r := slices.IndexFunc(s.in.requestsOf[c], func(r int) bool {
		req := s.in.p.Requests[r]

		return req.Meeting == meeting && req.Recruiter == h
	})
	if r < 0 {
		return 0, false
	}

	r = s.in.requestsOf[c][r]

	want := slices.Clone(opt.requests)

	if i := slices.Index(want, r); i >= 0 {
		if !s.in.p.Requests[r].Optional || len(want) == 1 {
			return 0, false
		}

		want = slices.Delete(want, i, i+1)
	} else {
		want = append(want, r)
		slices.Sort(want)
	}

	for _, o2 := range s.optionsOf[c] {
		if other := &s.in.options[o2]; other.length == opt.length && other.place == opt.place && slices.Equal(other.requests, want) {
			return o2, true
		}
	}

	return 0, false
}
