package planning

import (
	"errors"
	"fmt"
	"slices"
)

// A thousand and one tales, and one a night. Over several days, a schedule packs
// whoever it can: nothing keeps it from giving a recruiter eight interviews on
// the Monday and none on the Thursday, or a candidate all theirs on one day.
// MaxPerDay is the most somebody has in a day, and a rule; MinBusiestDays evens
// the days of the recruiters out, as far as the objectives before it allow.
// Spreading the lectures of a course over enough days, or the examinations of a
// student, is the same wish in timetabling (Bonutti et al., 2012; Carter et al.,
// 1996).
//
// References:
//   - Bonutti, A., De Cesco, F., Di Gaspero, L., & Schaerf, A. (2012).
//     Benchmarking curriculum-based course timetabling: Formulations, data
//     formats, instances, validation, visualization, and results. Annals of
//     Operations Research, 194(1), 59–70.
//     https://doi.org/10.1007/s10479-010-0707-0
//   - Carter, M. W., Laporte, G., & Lee, S. Y. (1996). Examination timetabling:
//     Algorithmic strategies and applications. Journal of the Operational
//     Research Society, 47(3), 373–383. https://doi.org/10.2307/3010580

// checkPerDay verifies that nobody has more interviews in a day than they take
// (Recruiter.MaxPerDay, Candidate.MaxPerDay).
func checkPerDay(p *Problem, s *Schedule) error {
	for h := range p.Recruiters {
		if most := p.Recruiters[h].MaxPerDay; most > 0 {
			for _, n := range daysHeld(s, h) {
				if n > most {
					return errors.New(atMostPerDay(p.Recruiters[h].Name, most))
				}
			}
		}
	}

	held := map[[2]int]int{} // [candidate, day]

	for _, iv := range s.Interviews {
		at := [2]int{iv.Candidate, dayOf(iv.Start)}
		held[at]++

		if most := p.Candidates[iv.Candidate].MaxPerDay; most > 0 && held[at] > most {
			return errors.New(atMostPerDay(p.Candidates[iv.Candidate].Name, most))
		}
	}

	return nil
}

// atMostPerDay is the rule of name, who has or would have more interviews in a
// day than they take: it holds whether the last of them is theirs already or
// one they would be given (see Replace).
func atMostPerDay(name string, most int) string {
	return fmt.Sprintf("%s has %s a day at most", name, plural(most, "interview"))
}

// daysHeld counts the interviews of recruiter h, by day: a sitting is one.
func daysHeld(s *Schedule, h int) map[int]int {
	out := map[int]int{}
	seen := map[Interval]bool{}

	for _, iv := range s.Interviews {
		if at := (Interval{iv.Start, iv.End}); slices.Contains(iv.Recruiters, h) && !seen[at] {
			seen[at] = true
			out[dayOf(iv.Start)]++
		}
	}

	return out
}

// busiestDays is the value of MinBusiestDays.
func busiestDays(p *Problem, s *Schedule) int {
	total := 0

	for h := range p.Recruiters {
		most := 0
		for _, n := range daysHeld(s, h) {
			most = max(most, n)
		}

		total += most
	}

	return total
}

// checkMostPerDay validates the most interviews a day.
func (p *Problem) checkMostPerDay() error {
	for h := range p.Recruiters {
		switch r := &p.Recruiters[h]; {
		case r.MaxPerDay < 0:
			return fmt.Errorf("planning: recruiter %s: a negative number of interviews a day", r.Name)
		case r.MaxPerDay > 0 && r.Desks > 1:
			return fmt.Errorf("planning: recruiter %s holds interviews at several desks: the most in a day is not counted over them", r.Name)
		}
	}

	for c := range p.Candidates {
		if p.Candidates[c].MaxPerDay < 0 {
			return errors.New("planning: candidate " + p.Candidates[c].Name + ": a negative number of interviews a day")
		}
	}

	return nil
}

// indexPerDay prepares the rules of MaxPerDay: nil when nobody has one.
func (s *searcher) indexPerDay() {
	p := s.in.p

	for h := range p.Recruiters {
		if most := p.Recruiters[h].MaxPerDay; most > 0 {
			if s.dayMostR == nil {
				s.dayMostR = make([]int, len(p.Recruiters))
			}

			s.dayMostR[h] = most
		}
	}

	for c := range p.Candidates {
		if most := p.Candidates[c].MaxPerDay; most > 0 {
			if s.dayMostC == nil {
				s.dayMostC = make([]int, len(p.Candidates))
			}

			s.dayMostC[c] = most
		}
	}
}

// dayLeft tells whether the recruiters of option opt, who may hold only so many
// interviews a day, have one left on the day of slot t, the others being held;
// and, given plan, the interviews of the same candidate placed so far, whether
// the candidate has one left too.
func (s *searcher) dayLeft(opt *option, t int, plan []placed) bool {
	d := s.in.day[t]

	if len(s.dayMostC) > 0 && s.dayMostC[opt.candidate] > 0 {
		n := 0
		for _, pl := range plan {
			if s.in.day[pl.start] == d {
				n++
			}
		}

		if n >= s.dayMostC[opt.candidate] {
			return false
		}
	}

	if s.dayMostR == nil {
		return true
	}

	if joined, _ := s.seatAt(opt, t); joined {
		return true // the sitting is counted already
	}

	return s.dayLeftOf(opt, t, plan)
}

// dayLeftOf is dayLeft for the recruiters alone, in an interview of its own.
func (s *searcher) dayLeftOf(opt *option, t int, plan []placed) bool {
	d := s.in.day[t]

	for _, h := range opt.recruiters {
		if s.dayMostR[h] == 0 {
			continue
		}

		n := 0
		if !s.ignoreBusy { // those of the others make room (see makeDayRoom)
			n = s.dayMeets[s.unit(h, t)]
		}

		for _, pl := range plan {
			if s.in.day[pl.start] == d && slices.Contains(s.in.options[pl.option].recruiters, h) {
				n++
			}
		}

		if n >= s.dayMostR[h] {
			return false
		}
	}

	return true
}

// dayFull tells who has no interview left on the day of slot t, when dayLeft
// does not hold.
func (s *searcher) dayFull(opt *option, t int, plan []placed) string {
	for _, h := range opt.recruiters {
		if len(s.dayMostR) == 0 || s.dayMostR[h] == 0 {
			continue
		}

		one := *opt
		one.recruiters = []int{h}

		if !s.dayLeftOf(&one, t, plan) {
			return atMostPerDay(s.in.p.Recruiters[h].Name, s.dayMostR[h])
		}
	}

	return atMostPerDay(s.in.p.Candidates[opt.candidate].Name, s.in.p.Candidates[opt.candidate].MaxPerDay)
}

// makeDayRoom adds to victims, the candidates of served who are in the way of
// plan, some of those who meet a recruiter on a day when plan would bring them
// past their most interviews (Recruiter.MaxPerDay), at random.
func (s *searcher) makeDayRoom(plan []placed, served, victims []int) []int {
	if s.dayMostR == nil {
		return victims
	}

	over := map[int]int{} // [unit]: the interviews to free

	count := func(plan []placed, k int) {
		for _, pl := range plan {
			for _, h := range s.in.options[pl.option].recruiters {
				if u := s.unit(h, pl.start); s.dayMostR[h] > 0 {
					over[u] += k
				}
			}
		}
	}

	count(plan, 1)

	for u := range over {
		over[u] += s.dayMeets[u] - s.dayMostR[u/s.days]
	}

	for _, c := range victims {
		count(s.plans[c], -1)
	}

	frees := func(c int) bool {
		return slices.ContainsFunc(s.plans[c], func(pl placed) bool {
			return slices.ContainsFunc(s.in.options[pl.option].recruiters, func(h int) bool { return over[s.unit(h, pl.start)] > 0 })
		})
	}

	for _, i := range s.rnd.Perm(len(served)) {
		if c := served[i]; !slices.Contains(victims, c) && frees(c) {
			victims = append(victims, c)
			count(s.plans[c], -1)
		}
	}

	return victims
}

// busiest returns the most interviews recruiter h holds in a day.
func (s *searcher) busiest(h int) int { return slices.Max(s.dayMeets[h*s.days : (h+1)*s.days]) }

// busiestBound is a value of MinBusiestDays that no schedule goes under, when it
// takes of everybody what use says at least: the interviews of a recruiter, as
// long as can be, shared out between the days they are there.
func (s *searcher) busiestBound(use leastUse) int {
	longest := make([]int, len(use.slots))

	for o := range s.in.options {
		for _, h := range s.in.options[o].recruiters {
			longest[h] = max(longest[h], s.in.options[o].length)
		}
	}

	total := 0

	for h, n := range use.slots {
		if n == 0 || longest[h] == 0 {
			continue
		}

		days := 0
		for _, piece := range s.dayPieces(h) {
			if piece > 0 {
				days++
			}
		}

		if days > 0 {
			held := (n + longest[h] - 1) / longest[h]
			total += (held + days - 1) / days
		}
	}

	return total
}

// perDayDoubts reports the candidates asked to attend more interviews than
// their MaxPerDay lets them, on the days there are or because their interviews
// are to follow each other, and MinBusiestDays over one day.
func (p *Problem) perDayDoubts(o Options) []Doubt {
	var out []Doubt

	days := 0

	for d := range o.days() {
		if o.open(d) {
			days++
		}
	}

	if slices.Contains(o.Objectives, MinBusiestDays) && days == 1 {
		out = append(out, Doubt{
			About: "objectives",
			Text:  fmt.Sprintf("%q shares the interviews out between the days, and there is one: it only counts the interviews", MinBusiestDays.String()),
		})
	}

	// A joint group may gather several meetings in one interview.
	if len(p.JointGroups) > 0 {
		return out
	}

	for c := range p.Candidates {
		most := p.Candidates[c].MaxPerDay

		asked := len(p.gatherings(c, o))
		if most == 0 || asked <= most {
			continue
		}

		there := map[int]bool{}
		for _, iv := range availability(p.Candidates[c].Availability, o) {
			there[dayOf(iv.Start)] = true
		}

		var text string

		switch {
		case o.sameDay():
			text = "and max-gap keeps their interviews on one day: they cannot be served at all — write how long may pass, such as max-gap: unlimited"
		case asked > most*len(there):
			text = fmt.Sprintf("and is free on %s: they cannot be served at all", plural(len(there), "day"))
		default:
			continue
		}

		out = append(out, Doubt{
			About: p.Candidates[c].Name,
			Text:  fmt.Sprintf("is asked to attend %d interviews, has %s a day at most, %s", asked, plural(most, "interview"), text),
		})
	}

	return out
}

// sameDay tells whether the longest gap keeps the interviews of a candidate on
// one day: it is shorter than the night.
func (o Options) sameDay() bool {
	night := DayLength
	if len(o.Day) > 0 {
		night -= o.Day[len(o.Day)-1].End - o.Day[0].Start
	}

	return o.MaxGap.Days == 0 && o.MaxGap.Duration != NoLimit && o.MaxGap.Duration < night
}
