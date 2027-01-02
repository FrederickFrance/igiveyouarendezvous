package planning

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
)

// desks is how a problem with recruiters at several desks (see
// Recruiter.Desks) is searched: each desk a recruiter of its own, the
// second and later of each recruiter added after all of the problem's, and
// each request with such a recruiter an alternative among their desks, the
// alternatives of the second and later desks added after all of the
// problem's requests. Every index of the problem names the same person, or
// the same request, in the problem searched; a schedule goes from one to
// the other by the recruiters' desks and the requests' copies.
type desks struct {
	recruiters, requests int // those of the problem as given
	candidates           int

	of   []int // [recruiter searched]: the recruiter as given
	desk []int // [recruiter searched]: their desk, from 1

	origin []int   // [request searched]: the request as given
	asked  []int   // [request as given]: its recruiter
	copies [][]int // [request as given]: the request at each desk, the first its own; nil for a recruiter at one desk
}

// errDesks is the error of a schedule naming a desk its recruiter does not
// have.
var errDesks = errors.New("planning: a desk that its recruiter does not have")

// given validates p, as given, before its desks are made recruiters (see
// desks): what the problem searched would tell otherwise, of desks.
func (p *Problem) given(opts Options) error {
	o, err := p.withDefaults(opts)
	if err != nil {
		return err
	}

	return p.check(o)
}

// hasDesks tells whether some recruiter holds interviews at several desks.
func (p *Problem) hasDesks() bool {
	return slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.Desks > 1 })
}

// company returns the first desk of recruiter h, in a problem searched
// with its desks (see desks): the recruiter as given, whose meetings the
// desks share — one per candidate, within MinMeetings and MaxMeetings. It
// is h for any other recruiter, and in any other problem.
func (p *Problem) company(h int) int {
	if h < 0 || h >= len(p.lead) {
		return h
	}

	return p.lead[h]
}

// checkDesks verifies that the recruiters at several desks receive their
// candidates one at a time, alone, by requests of their own: of no joint
// group, panel or team, of no sitting, never along with another, and none
// of their meetings optional, part of a Meeting or with others; and that
// no objective shares the meetings out between recruiters, which would not
// tell a recruiter from their desks.
func (p *Problem) checkDesks(o Options) error {
	if slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.Desks < 0 }) {
		return errors.New("planning: a recruiter with a negative number of desks")
	}

	if !p.hasDesks() {
		return nil
	}

	at := func(h int) bool { return h >= 0 && h < len(p.Recruiters) && p.Recruiters[h].Desks > 1 }
	refuse := func(h int, what string) error {
		return fmt.Errorf("planning: recruiter %s holds interviews at several desks: %s", p.Recruiters[h].Name, what)
	}

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if r.Desks > 1 && r.Capacity > 1 {
			return refuse(h, "they cannot receive several candidates in one sitting too")
		}
	}

	for _, groups := range [][][]int{p.JointGroups, p.Panels, p.Teams} {
		for _, group := range groups {
			for _, h := range group {
				if at(h) {
					return refuse(h, "they cannot be of a joint group, a panel or a team")
				}
			}
		}
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		for _, h := range r.With {
			if at(h) {
				return refuse(h, "they cannot come along with another")
			}
		}

		if at(r.Recruiter) && (r.Meeting != 0 || r.Optional || r.OptionalMeeting || len(r.With) > 0 || r.Team != 0) {
			return refuse(r.Recruiter, "a meeting with them cannot be optional, part of a meeting, with others or with a team")
		}

		if at(r.Recruiter) && r.Candidate >= 0 && r.Candidate < len(p.Candidates) && p.Candidates[r.Candidate].Together {
			return refuse(r.Recruiter, p.Candidates[r.Candidate].Name+", who meets everybody together, cannot ask for them")
		}
	}

	if slices.Contains(o.Objectives, MaxRecruiterFairShare) {
		return errors.New("planning: recruiters hold interviews at several desks: " +
			MaxRecruiterFairShare.String() + " cannot share the meetings out between recruiters and desks")
	}

	return nil
}

// withDesks returns the problem to search for p, each desk a recruiter
// (see desks), and how to go from one to the other; p itself, and nil,
// when no recruiter has several desks, or a request names someone who is
// not there, which the checks of p tell.
func (p *Problem) withDesks() (*Problem, *desks) {
	if !p.hasDesks() || p.lead != nil { // none, or searched already
		return p, nil
	}

	for i := range p.Requests {
		if r := &p.Requests[i]; r.Candidate < 0 || r.Candidate >= len(p.Candidates) || r.Recruiter < 0 || r.Recruiter >= len(p.Recruiters) {
			return p, nil
		}
	}

	q := *p
	q.Recruiters = slices.Clone(p.Recruiters)
	q.Requests = slices.Clone(p.Requests)
	q.lead = make([]int, len(p.Recruiters))

	d := &desks{recruiters: len(p.Recruiters), requests: len(p.Requests), candidates: len(p.Candidates)}
	first := make([]int, len(p.Recruiters)) // [recruiter as given]: the index of their second desk

	for h := range p.Recruiters {
		q.lead[h] = h
		d.of = append(d.of, h)
		d.desk = append(d.desk, 1)
	}

	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		first[h] = len(q.Recruiters)

		for k := 2; k <= r.Desks; k++ {
			clone := *r
			clone.MinMeetings, clone.MaxMeetings = 0, 0 // the first desk counts the meetings of all
			q.Recruiters = append(q.Recruiters, clone)
			q.lead = append(q.lead, h)
			d.of = append(d.of, h)
			d.desk = append(d.desk, k)
		}
	}

	next := make([]int, len(p.Candidates)) // [candidate]: a choice of theirs still free
	for i := range p.Requests {
		next[p.Requests[i].Candidate] = max(next[p.Requests[i].Candidate], p.Requests[i].Choice+1)
	}

	d.origin = make([]int, len(p.Requests), len(p.Requests)*2)
	for i := range d.origin {
		d.origin[i] = i
	}

	d.copies = make([][]int, len(p.Requests))
	d.asked = make([]int, len(p.Requests))

	for i := range p.Requests {
		r := &p.Requests[i]
		d.asked[i] = r.Recruiter

		n := p.Recruiters[r.Recruiter].Desks
		if n <= 1 {
			continue
		}

		if r.Choice == 0 { // a meeting asked of the recruiter: one of their desks
			q.Requests[i].Choice = next[r.Candidate]
			next[r.Candidate]++
		}

		d.copies[i] = append(d.copies[i], i)

		for k := 2; k <= n; k++ {
			alt := q.Requests[i]
			alt.Recruiter = first[r.Recruiter] + k - 2
			d.copies[i] = append(d.copies[i], len(q.Requests))
			q.Requests = append(q.Requests, alt)
			d.origin = append(d.origin, i)
		}
	}

	return &q, d
}

// inner returns the recruiter searched for desk k of recruiter h as given,
// k from 1; -1 for a desk they do not have.
func (d *desks) inner(h, k int) int {
	if k == 1 {
		return h
	}

	for i := d.recruiters; i < len(d.of); i++ {
		if d.of[i] == h && d.desk[i] == k {
			return i
		}
	}

	return -1
}

// out returns schedule s of the problem searched as a schedule of the
// problem as given: each interview with the recruiter as given, at their
// desk, and its requests as given; the unscheduled requests as given, each
// once. The desks of a recruiter are numbered in the order of their first
// interviews, but for those of a fixed interview, which keep theirs.
func (d *desks) out(s *Schedule) *Schedule {
	if d == nil || s == nil {
		return s
	}

	return d.outAt(s, d.renumbering(s))
}

// outAt is out, each recruiter searched h at desk shown[h] of theirs.
func (d *desks) outAt(s *Schedule, shown []int) *Schedule {
	if d == nil || s == nil {
		return s
	}

	o := *s
	o.Interviews = make([]Interview, len(s.Interviews))

	for i, iv := range s.Interviews {
		o.Interviews[i] = d.outInterview(iv, shown)
	}

	held := map[int]bool{} // [request as given]: held at one of the desks
	for _, iv := range o.Interviews {
		for _, r := range iv.Requests {
			held[r] = true
		}
	}

	o.Unscheduled = d.outRequests(s.Unscheduled, held)
	o.Impossible = d.outRequests(s.Impossible, held)
	o.OutOfReach = d.outRequests(s.OutOfReach, held)
	o.NoRoom = d.outRequests(s.NoRoom, held)
	o.Absent.Recruiters = nil

	for _, h := range s.Absent.Recruiters {
		if !slices.Contains(o.Absent.Recruiters, d.of[h]) {
			o.Absent.Recruiters = append(o.Absent.Recruiters, d.of[h])
		}
	}

	slices.Sort(o.Absent.Recruiters)

	return &o
}

// outInterview returns interview iv of the problem searched as one of the
// problem as given, at desk shown[h] of its recruiter h.
func (d *desks) outInterview(iv Interview, shown []int) Interview {
	iv.Recruiters = slices.Clone(iv.Recruiters)
	iv.Requests = slices.Clone(iv.Requests)

	wrong := iv.Desk != 0 || !d.wellFormedSearched(iv) // an interview refused as given (see in)

	for j, h := range iv.Recruiters {
		if h < 0 || h >= len(d.of) {
			if h >= len(d.of) {
				iv.Recruiters[j] = h - len(d.of) + d.recruiters
			}

			continue
		}

		if d.has(d.of[h]) && !wrong {
			iv.Desk = shown[h]
		}

		iv.Recruiters[j] = d.of[h]
	}

	for j, r := range iv.Requests {
		iv.Requests[j] = d.outRequest(r)
	}

	slices.Sort(iv.Recruiters)

	return iv
}

// has tells whether recruiter h as given has several desks.
func (d *desks) has(h int) bool {
	return slices.Contains(d.of[d.recruiters:], h)
}

// renumbering returns the desk each recruiter searched is shown at in s:
// the desks of a recruiter in the order of their first interviews, those
// of a fixed interview keeping their own number.
func (d *desks) renumbering(s *Schedule) []int {
	first := make([]int, len(d.of)) // [recruiter searched]: their first start, or -1
	fixed := make([]bool, len(d.of))

	for h := range first {
		first[h] = -1
	}

	for _, iv := range s.Interviews {
		for _, h := range iv.Recruiters {
			if first[h] < 0 || int(iv.Start) < first[h] {
				first[h] = int(iv.Start)
			}

			fixed[h] = fixed[h] || iv.Fixed
		}
	}

	shown := slices.Clone(d.desk)

	for h := range d.recruiters {
		if !d.has(h) {
			continue
		}

		var free []int // the desks of h with no fixed interview, by their own number
		var used []int // the same desks, in the order of their first interviews; unused last

		for i, of := range d.of {
			if of == h && !fixed[i] {
				free = append(free, d.desk[i])
				used = append(used, i)
			}
		}

		slices.SortStableFunc(used, func(a, b int) int {
			switch {
			case first[a] < 0 || first[b] < 0:
				return cmp.Compare(-first[a], -first[b]) // the unused after the used, among themselves by desk
			default:
				return cmp.Compare(first[a], first[b])
			}
		})

		for j, i := range used {
			shown[i] = free[j]
		}
	}

	return shown
}

// outRequests returns requests searched as requests as given, each once,
// sorted, but for those held: one held at a desk is held, whatever the
// copies of the others.
func (d *desks) outRequests(rs []int, held map[int]bool) []int {
	if rs == nil {
		return nil
	}

	out := make([]int, 0, len(rs))

	for _, r := range rs {
		o := d.outRequest(r)
		if r >= 0 && r < len(d.origin) && held[o] || slices.Contains(out, o) {
			continue
		}

		out = append(out, o)
	}

	slices.Sort(out)

	return out
}

// in returns schedule s of p, as given, as a schedule of the problem
// searched: each interview at the recruiter searched for its desk, and its
// requests those of that desk. An interview without a desk, with a
// recruiter who has several, takes the first of their desks free for it
// once those given are placed, in the order of the interviews: free of
// another interview, and of the recruiter's gap and journeys to it; desk 1
// is the only desk of a recruiter who has one. An interview at a desk its
// recruiter does not have, or naming someone or a request that is not
// there, is left so that the checks of the problem searched refuse it, as
// they would without desks: the desk kept on it (see errDesks).
func (d *desks) in(p *Problem, s *Schedule) *Schedule {
	if d == nil || s == nil {
		return s
	}

	o := *s
	o.Interviews = make([]Interview, len(s.Interviews))
	desk := d.desksOf(p, s)

	for i, iv := range s.Interviews {
		o.Interviews[i] = d.inInterview(iv, desk[i])
	}

	o.Unscheduled = d.inRequests(s.Unscheduled)
	o.Impossible = d.inRequests(s.Impossible)
	o.OutOfReach = d.inRequests(s.OutOfReach)
	o.NoRoom = d.inRequests(s.NoRoom)

	for _, iv := range o.Interviews { // a request held at a desk is not at the others
		for _, r := range iv.Requests {
			if r < 0 || r >= len(d.origin) {
				continue // not there (see wellFormed)
			}

			for _, c := range d.copies[d.origin[r]] {
				if c != r && !slices.Contains(o.Unscheduled, c) {
					o.Unscheduled = append(o.Unscheduled, c)
				}
			}
		}
	}

	slices.Sort(o.Unscheduled)

	return &o
}

// desksOf returns the desk of each recruiter of each interview of s (see
// in): -1 for a desk they do not have, or someone who is not there.
func (d *desks) desksOf(p *Problem, s *Schedule) [][]int {
	taken := map[int][]Interview{} // [recruiter searched]: their interviews placed so far
	desk := make([][]int, len(s.Interviews))

	for i, iv := range s.Interviews { // the desks given first, then those to take
		desk[i] = make([]int, len(iv.Recruiters))

		if !d.wellFormed(iv) { // left as it is, out of the problem searched as of the problem given
			for j := range desk[i] {
				desk[i][j] = -1
			}

			continue
		}

		for j, h := range iv.Recruiters {
			k := iv.Desk

			switch {
			case k < 0:
				k = -1 // left as it is
			case !d.has(h) && k <= 1:
				k = 1
			case k > 0 && d.inner(h, k) < 0:
				k = -1
			}

			desk[i][j] = k
			if k > 0 {
				taken[d.inner(h, k)] = append(taken[d.inner(h, k)], iv)
			}
		}
	}

	j := p.journeys()

	for i, iv := range s.Interviews {
		for x, h := range iv.Recruiters {
			if desk[i][x] == 0 {
				desk[i][x] = d.firstFree(p, &j, h, iv, taken)
				taken[d.inner(h, desk[i][x])] = append(taken[d.inner(h, desk[i][x])], iv)
			}
		}
	}

	return desk
}

// inInterview returns interview iv, as given, at desk[x] of each of its
// recruiters x, as an interview of the problem searched (see in).
func (d *desks) inInterview(iv Interview, desk []int) Interview {
	iv.Recruiters = slices.Clone(iv.Recruiters)
	iv.Requests = slices.Clone(iv.Requests)
	wrong := slices.Contains(desk, -1)

	for x, h := range iv.Recruiters {
		if desk[x] >= 0 {
			iv.Recruiters[x] = d.inner(h, desk[x])
		} else if h >= d.recruiters {
			iv.Recruiters[x] = h + len(d.of) - d.recruiters // not there either
		}
	}

	for x, r := range iv.Requests {
		iv.Requests[x] = d.inRequest(r)

		// A recruiter at several desks meets alone, at the copy of the
		// request for their desk; a request of another recruiter is left
		// as it is, for the checks to tell.
		if r < 0 || r >= d.requests || wrong || len(iv.Recruiters) != 1 {
			continue
		}

		if cs := d.copies[r]; cs != nil && d.of[iv.Recruiters[0]] == d.asked[r] {
			iv.Requests[x] = cs[d.desk[iv.Recruiters[0]]-1]
		}
	}

	if !wrong {
		iv.Desk = 0 // otherwise kept, for the checks to refuse
	}

	slices.Sort(iv.Recruiters)

	return iv
}

// firstFree returns the first desk of recruiter h of p, as given, that
// holds nothing too close to iv: no interview at its time, nor within the
// recruiter's gap and the journey between the two; the last when none is,
// for the checks to tell.
func (d *desks) firstFree(p *Problem, j *journeys, h int, iv Interview, taken map[int][]Interview) int {
	gap := p.Recruiters[h].MinGap
	clash := func(a, b Interview) bool { // b starts too soon after a ends
		return b.Start >= a.Start && b.Start < a.End+gap+j.apart(j.placeOfInterview(p, a), j.placeOfInterview(p, b))
	}

	k := 1

	for ; d.inner(h, k) >= 0; k++ {
		if !slices.ContainsFunc(taken[d.inner(h, k)], func(o Interview) bool { return clash(o, iv) || clash(iv, o) }) {
			return k
		}
	}

	return k - 1
}

// inRequests returns requests as given as requests searched: a request at
// several desks names all of them.
func (d *desks) inRequests(rs []int) []int {
	if rs == nil {
		return nil
	}

	var out []int

	for _, r := range rs {
		if r >= 0 && r < d.requests && d.copies[r] != nil {
			out = append(out, d.copies[r]...)
		} else {
			out = append(out, d.inRequest(r))
		}
	}

	slices.Sort(out)

	return out
}

// wellFormed tells whether interview iv, as given, names a candidate, its
// recruiters and its requests among those of the problem. Another is left
// out of the desks: each index not there is one not there in the problem
// searched either (see inRequest), so that its checks refuse it as they
// would without desks.
func (d *desks) wellFormed(iv Interview) bool {
	in := func(i, n int) bool { return i >= 0 && i < n }

	return in(iv.Candidate, d.candidates) &&
		!slices.ContainsFunc(iv.Recruiters, func(h int) bool { return !in(h, d.recruiters) }) &&
		!slices.ContainsFunc(iv.Requests, func(r int) bool { return !in(r, d.requests) })
}

// wellFormedSearched is wellFormed for an interview of the problem searched.
func (d *desks) wellFormedSearched(iv Interview) bool {
	in := func(i, n int) bool { return i >= 0 && i < n }

	return in(iv.Candidate, d.candidates) &&
		!slices.ContainsFunc(iv.Recruiters, func(h int) bool { return !in(h, len(d.of)) }) &&
		!slices.ContainsFunc(iv.Requests, func(r int) bool { return !in(r, len(d.origin)) })
}

// inRequest returns request r as given as a request searched, but for the
// copies at the desks: past the requests of the problem, past those
// searched too.
func (d *desks) inRequest(r int) int {
	if r >= d.requests {
		return r + len(d.origin) - d.requests
	}

	return r
}

// outRequest returns request r searched as given: inRequest the other way.
func (d *desks) outRequest(r int) int {
	switch {
	case r >= len(d.origin):
		return r - len(d.origin) + d.requests
	case r >= 0:
		return d.origin[r]
	default:
		return r
	}
}

// searchDesks searches p, whose recruiters hold interviews at several
// desks, as q, each desk a recruiter (see desks): the schedule to start
// from, and those told along the way and in the end, go from one to the
// other.
func searchDesks(ctx context.Context, p, q *Problem, d *desks, o Options, so SearchOptions) (*Schedule, error) {
	if err := p.given(o); err != nil { // the problem as given, before any desk
		return nil, err
	}

	so.Start, o.Previous = d.in(p, so.Start), d.past(o.Previous)

	if tell := so.Progress; tell != nil {
		so.Progress = func(pr Progress) {
			pr.Schedule = d.out(pr.Schedule)
			tell(pr)
		}
	}

	s, err := Search(ctx, q, o, so)

	return d.out(s), err
}

// checkWithDesks is Check for p, whose recruiters hold interviews at several
// desks, searched as q (see desks).
func checkWithDesks(p, q *Problem, d *desks, o Options, s *Schedule) error {
	if err := p.given(o); err != nil {
		return err
	}

	return Check(q, o, d.in(p, s))
}

// evaluateWithDesks is Evaluate for p, whose recruiters hold interviews at
// several desks, searched as q (see desks).
func evaluateWithDesks(p, q *Problem, d *desks, o Options, s *Schedule) ([]Score, error) {
	if err := p.given(o); err != nil {
		return nil, err
	}

	o.Previous = d.past(o.Previous)

	return Evaluate(q, o, d.in(p, s))
}

// cleanWithDesks is Clean for p, whose recruiters hold interviews at
// several desks, searched as q (see desks).
func cleanWithDesks(p, q *Problem, d *desks, o Options, start *Schedule) (*Cleaned, error) {
	if err := p.given(o); err != nil {
		return nil, err
	}

	o.Previous = d.past(o.Previous)

	c, err := Clean(q, o, d.in(p, start))
	if err != nil {
		return nil, err
	}

	out := &Cleaned{Schedule: d.outAt(c.Schedule, d.desk)} // the desks as given, kept or not

	for _, r := range c.Rejected {
		r.Interviews = slices.Clone(r.Interviews)
		for i, iv := range r.Interviews {
			r.Interviews[i] = d.outInterview(iv, d.desk)
		}

		out.Rejected = append(out.Rejected, r)
	}

	for _, dr := range c.Dropped {
		dr.Interview = d.outInterview(dr.Interview, d.desk)
		out.Dropped = append(out.Dropped, dr)
	}

	return out, nil
}

// past returns schedule s, as given, with the recruiters who are not in the
// problem numbered past the desks: they are nobody's second desk.
func (d *desks) past(s *Schedule) *Schedule {
	if s == nil {
		return nil
	}

	o := *s
	o.Interviews = slices.Clone(s.Interviews)

	for i := range o.Interviews {
		hs := slices.Clone(o.Interviews[i].Recruiters)
		for j, h := range hs {
			if h >= d.recruiters {
				hs[j] = h + len(d.of) - d.recruiters
			}
		}

		o.Interviews[i].Recruiters = hs
	}

	return &o
}
