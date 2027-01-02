package config

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// namedDays is how many dates a doubt names before it says how many are
// left. Three is enough to see what they have in common — a weekend, a
// holiday, a week that is not the one meant — and a list of twenty dates
// says nothing more than the first three.
const namedDays = 3

// Doubts reports what looks like a mistake in the file and not in the
// problem it becomes. [planning.Problem.Doubts] is the general check and
// comes first; it works on day numbers, and by then the dates, the days of
// the week and the keys that closed them are gone. What is reported here
// needs them.
//
// dates is the period, as [Period] returns it: empty for one day without
// date, where nothing is closed and only the checks that do not look at the
// calendar have anything to say.
func (f *File) Doubts(dates []string) []planning.Doubt {
	var out []planning.Doubt

	for _, r := range f.Recruiters {
		out = append(out, daysOffDoubt(person(r.Name), r.Value.Availability)...)
		out = append(out, f.droppedDoubts(person(r.Name), r.Value.Availability, dates)...)
		out = append(out, f.droppedDoubts(wisher(r.Name), r.Value.Prefers, dates)...)
		out = append(out, f.baseDoubts(r.Name, "starts-at", r.Value.StartsAt, dates)...)
		out = append(out, f.baseDoubts(r.Name, "ends-at", r.Value.EndsAt, dates)...)
	}

	// A meeting that has times of its own (an entry of meet with an
	// availability) has them written as those of a person are, with the
	// same slips, told of who wrote the entry: the candidate, or the
	// organisation, whose line is copied to each of its delegates.
	entries := func(name string, meet Meets) {
		for _, m := range meet {
			out = append(out, daysOffDoubt(meetingWith(name, m.Recruiter), m.Availability)...)
			out = append(out, f.droppedDoubts(meetingWith(name, m.Recruiter), m.Availability, dates)...)
		}
	}

	for _, c := range f.Candidates {
		out = append(out, daysOffDoubt(person(c.Name), c.Value.Availability)...)
		out = append(out, f.droppedDoubts(person(c.Name), c.Value.Availability, dates)...)
		out = append(out, f.droppedDoubts(wisher(c.Name), c.Value.Prefers, dates)...)
		entries(c.Name, c.Value.Meet)
	}

	for _, g := range f.Organisations {
		entries(g.Name, g.Value.Meet)
	}

	// A jury met by its name sits at times of its own, written as those of
	// a person are.
	for _, panel := range f.Panels.Named {
		out = append(out, daysOffDoubt(person(panel.Name), panel.Value.Availability)...)
	}

	out = append(out, f.closedDoubt(dates)...)

	return append(out, f.deadDefaultDoubt()...)
}

// whose is what an availability by date is the availability of, with the
// words of a doubt that are not the same for a person and for a meeting: a
// person is there or away, a meeting is held or is not.
type whose struct {
	about string // what the doubt is told of
	the   string // "the availability", and of which meeting
	never string // what a file that gives no time makes of it
	there string // what the days to list are
	every string // when the key is to be left out
	free  string // what the dates read and dropped give
}

// person is whose for somebody: a recruiter, a candidate, a panel.
func person(name string) whose {
	return whose{
		about: name, the: "the availability", never: "they are never there", there: "they are there",
		every: "they are there every day", free: "free on",
	}
}

// wisher is whose for the hours somebody prefers.
func wisher(name string) whose {
	w := person(name)
	w.the, w.free = "what they prefer", "prefers hours on"

	return w
}

// meetingWith is whose for the meeting of name (a candidate, or an
// organisation) with a recruiter, that has times of its own.
func meetingWith(name, recruiter string) whose {
	recruiter = NormalizeName(recruiter)

	return whose{
		about: name, the: "the availability of the meeting with " + recruiter, never: "it is never held",
		there: "it may be held", every: "it may be held every day", free: "meets " + recruiter + " on",
	}
}

// daysOffDoubt reports an availability by date that lists days off only,
// each with none: what one writes for somebody away on those days and there
// on the others, when a person given by date is away on every date that is
// not listed, and so never there at all. The correction is to list the
// days they are there. An availability by date that lists no day at all,
// {}, is the same slip with nothing left of it, and is told too.
func daysOffDoubt(w whose, a Availability) []planning.Doubt {
	if a.Dates == nil {
		return nil
	}

	if len(a.Dates) == 0 {
		return []planning.Doubt{{
			About: w.about,
			Text: w.the + " is written by date and lists no day, so " + w.never + " — list the days " +
				w.there + ", with their hours, or leave the key out when " + w.every,
		}}
	}

	for _, hours := range a.Dates {
		if len(hours) > 0 {
			return nil
		}
	}

	return []planning.Doubt{{
		About: w.about,
		Text: w.the + " lists only days off, with none: by date, the days that are not listed are days off " +
			"too, so " + w.never + " — list the days " + w.there + ", with their hours, and leave the days off out",
	}}
}

// closedDoubt reports the dates of the period that closed lists and that
// were closed anyway, a day of the week weekdays leaves out: a holiday on
// a Saturday changes nothing, and is more often the date of another day
// mistyped, the Friday that stays open. The dates of closed outside the
// period are left alone: a file lists the holidays of the year, and plans
// a week of it.
func (f *File) closedDoubt(dates []string) []planning.Doubt {
	var idle []string

	for _, d := range f.Closed {
		date := string(d)
		if !slices.Contains(dates, date) {
			continue
		}

		if !f.weekday(date) {
			idle = append(idle, dayName(date))
		}
	}

	if len(idle) == 0 {
		return nil
	}

	return []planning.Doubt{{
		About: "closed",
		Text: fmt.Sprintf("%s, closed already: %s — closed changes nothing there; is it the date of another day?",
			listDays(idle), f.whyClosed()),
	}}
}

// deadDefaultDoubt reports a travel.default that no pair of places can ever
// reach, because every pair has a journey of its own. It costs nothing and
// changes nothing, which is the whole trouble with it: a reader who sees a
// default assumes the list below is partial, and adds a place without
// adding its journeys, trusting a value that will not be consulted. Worse,
// a default is the one way a journey can be shortened behind the author's
// back, so the one left in the file reads as a safety net and is not one.
//
// Only the file can see this. [planning.Travel] holds a duration, where a
// default of zero and no default at all are the same thing; here it is a
// pointer, and a default of zero — a free link between every pair of places
// — is just as dead beside a complete matrix, and just as misleading.
func (f *File) deadDefaultDoubt() []planning.Doubt {
	if f.Travel.Default == nil || len(f.Travel.Journeys) == 0 {
		return nil
	}

	places := f.places()
	if len(places) < 2 {
		return nil
	}

	for i, a := range places {
		for _, b := range places[:i] {
			if !slices.ContainsFunc(f.Travel.Journeys, func(j Journey) bool {
				return (j.From == a && j.To == b) || (j.From == b && j.To == a)
			}) {
				return nil // the default still answers for this pair
			}
		}
	}

	return []planning.Doubt{{
		About: "travel.default",
		Text: fmt.Sprintf("%s, and every one of the %d pairs of places has a journey of its own: "+
			"the default is never consulted — take it out, so that a place added without its "+
			"journeys is refused instead of quietly taking the default",
			*f.Travel.Default, len(places)*(len(places)-1)/2),
	}}
}

// places lists the places the file knows, those somebody is at first (see
// visited) and then those only the journeys name, each once. A journey may
// name a place nobody is at, a way through, and the default answers for
// its pairs too.
func (f *File) places() []string {
	out := f.visited()

	for _, j := range f.Travel.Journeys {
		for _, place := range []string{j.From, j.To} {
			if !slices.Contains(out, place) {
				out = append(out, place)
			}
		}
	}

	return out
}

// droppedDoubts reports the dated availabilities of one person, or of one
// meeting that has times of its own, that the
// program never sees: the hours are read, found to be on a day that has no
// interviews, and dropped. The file then says something that has no effect,
// which is a slip of the pen in one direction or the other — the hours are
// on the wrong date, or the day should be open.
//
// Only a dated availability is reported. One given without a date is a
// pattern for every day, and it is no mistake for a pattern not to apply on
// a day the file closes.
//
// The three causes are kept apart because the correction differs: a day of
// the week that weekdays does not list, a date listed in closed, and a date
// outside the period altogether.
func (f *File) droppedDoubts(w whose, a Availability, dates []string) []planning.Doubt {
	if a.Dates == nil || len(dates) == 0 {
		return nil
	}

	var weekday, closed, outside []string

	for _, date := range slices.Sorted(maps.Keys(a.Dates)) {
		switch {
		case len(a.Dates[date]) == 0: // explicitly never free: nothing is lost
		case !slices.Contains(dates, date):
			outside = append(outside, dayName(date))
		case f.working(date): // an open day, nothing to report
		case slices.Contains(f.Closed, Date(date)):
			closed = append(closed, dayName(date))
		default:
			weekday = append(weekday, dayName(date))
		}
	}

	var out []planning.Doubt

	if len(weekday) > 0 {
		out = append(out, planning.Doubt{
			About: w.about,
			Text: fmt.Sprintf("%s %s, %s: %s — %s, or move the hours to an open day",
				w.free, listDays(weekday), noInterviews(len(weekday)), f.whyClosed(), howToOpen(weekday)),
		})
	}

	if len(closed) > 0 {
		out = append(out, planning.Doubt{
			About: w.about,
			Text: fmt.Sprintf("%s %s, %s: closed lists the date — take it out of closed, "+
				"or move the hours to an open day", w.free, listDays(closed), noInterviews(len(closed))),
		})
	}

	if len(outside) > 0 {
		out = append(out, planning.Doubt{
			About: w.about,
			Text: fmt.Sprintf("%s %s, outside the period %s to %s: the hours are read and dropped — "+
				"correct the date, or widen from and to", w.free, listDays(outside), dates[0], dates[len(dates)-1]),
		})
	}

	return out
}

// baseDoubts reports what a place a recruiter starts their days from, or
// ends them at (key starts-at or ends-at), says for nothing. A date the
// program plans nothing on: the place is read and dropped, as the hours of
// an availability are (see droppedDoubts). And any place at all when no
// candidate is met at one: the journey counted is the one to the place of
// a meeting, and there is none.
func (f *File) baseDoubts(name, key string, p Places, dates []string) []planning.Doubt {
	if len(p.named()) == 0 {
		return nil
	}

	if len(f.met()) == 0 {
		return []planning.Doubt{{
			About: name,
			Text: fmt.Sprintf("%s names %s, and no candidate is met at a place (key place): there is no journey "+
				"to count, and the line changes nothing — give the candidates their places, or take it out",
				key, strings.Join(p.named(), ", ")),
		}}
	}

	if len(dates) == 0 {
		return nil
	}

	var closed, outside []string

	for _, date := range slices.Sorted(maps.Keys(p.Dates)) {
		switch {
		case !slices.Contains(dates, date):
			outside = append(outside, dayName(date))
		case !f.working(date):
			closed = append(closed, dayName(date))
		}
	}

	var out []planning.Doubt

	if len(closed) > 0 {
		out = append(out, planning.Doubt{
			About: name,
			Text: fmt.Sprintf("%s gives a place on %s, %s: the place is read and dropped — correct the date, "+
				"or open the day", key, listDays(closed), noInterviews(len(closed))),
		})
	}

	if len(outside) > 0 {
		out = append(out, planning.Doubt{
			About: name,
			Text: fmt.Sprintf("%s gives a place on %s, outside the period %s to %s: the place is read and dropped — "+
				"correct the date, or widen from and to", key, listDays(outside), dates[0], dates[len(dates)-1]),
		})
	}

	return out
}

// noInterviews names what the dates are, singular or plural.
func noInterviews(n int) string {
	if n == 1 {
		return "a day with no interviews"
	}

	return "days with no interviews"
}

// whyClosed says what makes a day of the week have no interviews, which is
// not the same sentence when weekdays is given and when it is not: a file
// that never mentions weekdays closes the weekend without a word about it,
// and that is worth saying rather than leaving the reader to find it.
func (f *File) whyClosed() string {
	if f.Weekdays == nil {
		return "weekdays is not given, so only Monday to Friday are open"
	}

	return "weekdays does not list that day of the week"
}

// howToOpen names the correction: the days of the week to add to weekdays.
func howToOpen(days []string) string {
	var tokens []string

	for _, d := range days {
		if token := strings.ToLower(d[:3]); !slices.Contains(tokens, token) {
			tokens = append(tokens, token)
		}
	}

	slices.Sort(tokens)

	return "list " + strings.Join(tokens, " and ") + " in weekdays"
}

// listDays writes the days as "Sat 2026-12-19 and Sun 2026-12-20", or the
// first namedDays of them and how many are left.
func listDays(days []string) string {
	if len(days) > namedDays {
		return fmt.Sprintf("%s and %d other dates", strings.Join(days[:namedDays], ", "), len(days)-namedDays)
	}

	if len(days) > 1 {
		return strings.Join(days[:len(days)-1], ", ") + " and " + days[len(days)-1]
	}

	return days[0]
}

// dayName writes a date with its day of the week: "Sat 2026-12-19". It
// returns the date alone when it cannot be read, which Period has already
// refused by then.
func dayName(date string) string {
	d, err := time.Parse(DateLayout, date)
	if err != nil {
		return date
	}

	return d.Format("Mon ") + date
}
