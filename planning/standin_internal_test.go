package planning

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

// TestReplaceAgainstEveryWay compares Replace, on days drawn at random, with
// every way to give the interviews to the stand-ins, each judged by Check in
// the problem that StandIn gives: none holds more of them.
func TestReplaceAgainstEveryWay(t *testing.T) {
	t.Parallel()

	some, none := 0, 0

	for seed := range uint64(400) {
		r := rand.New(rand.NewPCG(seed, 93))
		p, o, s := standInCase(r)

		if err := Check(p, o, s); err != nil {
			t.Fatalf("seed %d: the schedule drawn: %v", seed, err)
		}

		got, err := Replace(p, o, s, Absence{Recruiters: []int{0}})
		if err != nil {
			t.Fatal(err)
		}

		if why := slices.Index(got.Why, ""); why >= 0 {
			t.Errorf("seed %d: no reason for %v", seed, got.Out[why])
		}

		some, none = some+len(got.Given), none+len(got.Out)

		if most := mostHeld(p, o, s, 0); len(got.Given) != most {
			t.Errorf("seed %d: %d interviews held, of %d at most", seed, len(got.Given), most)
		}
	}

	if some < 400 || none < 150 {
		t.Errorf("%d interviews given and %d not: the days drawn say little", some, none)
	}
}

// standInCase draws a day where recruiter 0 holds up to four interviews, and
// three others hold some of theirs, with gaps, limits and hours of their own.
func standInCase(r *rand.Rand) (*Problem, Options, *Schedule) {
	o := Options{Day: []Interval{{8 * time.Hour, 11 * time.Hour}}, Duration: 30 * time.Minute, MaxGap: Gap{Duration: NoLimit}}
	p := &Problem{Recruiters: []Recruiter{{Name: "A"}, {Name: "B"}, {Name: "C"}, {Name: "D"}}}
	s := &Schedule{}

	for h := range p.Recruiters {
		for _, n := range r.Perm(6)[:1+r.IntN(4-min(h, 2))] {
			c := len(p.Candidates)
			p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
			p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: h})
			start := 8*time.Hour + time.Duration(n)*30*time.Minute
			s.Interviews = append(s.Interviews, Interview{Candidate: c, Recruiters: []int{h}, Requests: []int{c}, Start: start, End: start + 30*time.Minute})
		}
	}

	for h := 1; h < len(p.Recruiters); h++ {
		if r.IntN(4) > 0 {
			p.Recruiters[0].StandIns = append(p.Recruiters[0].StandIns, h)
		}

		mine := slices.DeleteFunc(slices.Clone(s.Interviews), func(iv Interview) bool { return iv.Recruiters[0] != h })

		switch r.IntN(4) {
		case 0:
			p.Recruiters[h].MaxMeetings = len(mine) + 1
		case 1:
			p.Recruiters[h].MinGap = 30 * time.Minute
			if checkRecruiterGaps(p, s) != nil {
				p.Recruiters[h].MinGap = 0
			}
		}
	}

	return p, o, s
}

// mostHeld tries every way to give the interviews of a recruiter.
func mostHeld(p *Problem, o Options, s *Schedule, away int) int {
	i := slices.IndexFunc(s.Interviews, func(iv Interview) bool { return slices.Contains(iv.Recruiters, away) })
	if i < 0 {
		return 0
	}

	// Without it, as a schedule that leaves the candidate out.
	rest := &Schedule{Interviews: slices.Delete(slices.Clone(s.Interviews), i, i+1)}
	rest.Unscheduled = append(slices.Clone(s.Unscheduled), s.Interviews[i].Requests...)
	slices.Sort(rest.Unscheduled)

	most := mostHeld(p, o, rest, away)

	for _, by := range p.Recruiters[away].StandIns {
		q, err := p.StandIn(s.Interviews[i], away, by)
		if err != nil {
			continue
		}

		with := &Schedule{Interviews: slices.Clone(s.Interviews), Unscheduled: s.Unscheduled}
		with.Interviews[i].Recruiters = []int{by}

		if Check(q, o, with) == nil {
			most = max(most, 1+mostHeld(q, o, with, away))
		}
	}

	return most
}

// Too many ways to try them all, and the program says so: twenty interviews
// for three people who may hold five each, all alike.
func TestReplaceSaysWhenItHasNotTriedAll(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "A", StandIns: []int{1, 2, 3}}, {Name: "B", MaxMeetings: 5}, {Name: "C", MaxMeetings: 5}, {Name: "D", MaxMeetings: 5}}}
	o := Options{Day: []Interval{{8 * time.Hour, 18 * time.Hour}}, Duration: 30 * time.Minute, MaxGap: Gap{Duration: NoLimit}}
	s := &Schedule{}

	for c := range 20 {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, Request{Candidate: c})
		start := 8*time.Hour + time.Duration(c)*30*time.Minute
		s.Interviews = append(s.Interviews, Interview{Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: start, End: start + 30*time.Minute})
	}

	got, err := Replace(p, o, s, Absence{Recruiters: []int{0}})
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Given) != 15 || got.Proven {
		t.Errorf("%d given, proven %v: want the fifteen they may hold, not proven", len(got.Given), got.Proven)
	}
}
