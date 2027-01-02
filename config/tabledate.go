package config

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// DateOrder says how a date written with numbers alone reads.
type DateOrder string

const (
	// FoundOrder takes the only order the dates of the table allow, 13/11/2026
	// for instance having no thirteenth month, or the day first in a table in
	// French; when both are possible, the table is refused.
	FoundOrder DateOrder = ""
	// DayFirst reads 02/11/2026 as the 2nd of November.
	DayFirst DateOrder = "dmy"
	// MonthFirst reads 02/11/2026 as February the 11th.
	MonthFirst DateOrder = "mdy"
)

// slot is what the title of a column stands for: a date, and the times of
// its day when it gives some, as written ("9h-10h", "morning").
type slot struct {
	date, times string
}

// span is a time span, or one end of it alone.
type span struct {
	planning.Interval

	// open is a start alone, "9:00": an interview's length, then. toEnd and
	// fromStart are "from 9:00" and "until noon".
	open, toEnd, fromStart bool
}

// dateReader reads the dates people write.
type dateReader struct {
	order DateOrder
	// from completes the dates written without their year: they are of that
	// day or after it; "" for none.
	from string
}

var (
	numbersDate = regexp.MustCompile(`\b(\d{1,2})[/.](\d{1,2})[/.](\d{4}|\d{2})\b`)
	isoDate     = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	dayMonth    = regexp.MustCompile(`\b(\d{1,2})(?:er|st|nd|rd|th)? ([a-z]+)\.?,?(?: (\d{4})\b)?`)
	monthDay    = regexp.MustCompile(`\b([a-z]+)\.? (\d{1,2})(?:st|nd|rd|th)?(?:$|[ ,)])(?: ?(\d{4})\b)?`)
)

// monthNames are the months, in English and in French, as folded writes
// them, by their first letters: three at least, four for "juin" and "juil".
var monthNames = map[string]time.Month{
	"jan": 1, "feb": 2, "fev": 2, "mar": 3, "apr": 4, "avr": 4, "may": 5, "mai": 5, "jun": 6, "juin": 6, "jul": 7, "juil": 7,
	"aug": 8, "aou": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

var fullMonths = []string{
	"january", "february", "march", "april", "may", "june", "july", "august", "september", "october", "november", "december",
	"janvier", "fevrier", "mars", "avril", "mai", "juin", "juillet", "aout", "septembre", "octobre", "novembre", "decembre", //nolint:misspell // French
}

// monthOf returns the month a word names, whole or shortened, or nought.
func monthOf(word string) time.Month {
	if len(word) < 3 || !slices.ContainsFunc(fullMonths, func(m string) bool { return strings.HasPrefix(m, word) }) { //nolint:mnd // "ma" is no month
		return 0
	}

	for n := 4; n >= 3; n-- { // "juin" and "juil" before "jui"
		if m, ok := monthNames[word[:min(n, len(word))]]; ok {
			return m
		}
	}

	return 0
}

// learn finds the order of the numbers in the dates of the table, written in
// texts: one date that reads in one order only settles it for all.
func (d *dateReader) learn(texts []string, french bool) {
	if d.order != FoundOrder {
		return
	}

	day, month := false, false // some date must have its day first, its month first

	for _, text := range texts {
		for _, m := range numbersDate.FindAllStringSubmatch(text, -1) {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			day = day || a > 12
			month = month || b > 12
		}
	}

	switch {
	case day && !month:
		d.order = DayFirst
	case month && !day:
		d.order = MonthFirst
	case !day && french: // nobody writes the month first in French
		d.order = DayFirst
	}
}

// inFrench tells a table in French, by its answers or its titles.
func inFrench(rows []tableRow) bool {
	french := []string{"oui", "non", "si necessaire", "horodateur", "nom", "prenom", "candidat", "recruteur"}

	return slices.ContainsFunc(rows, func(row tableRow) bool {
		return slices.ContainsFunc(row.cells, func(cell string) bool { return slices.Contains(french, folded(cell)) })
	})
}

// date reads the date in text, folded, and returns what is left of the text
// without it; "" when it holds none.
func (d *dateReader) date(text string) (date, rest string, err error) {
	if at := isoDate.FindStringSubmatchIndex(text); at != nil {
		date, err := ParseDate(text[at[0]:at[1]])

		return date, text[:at[0]] + " " + text[at[1]:], err
	}

	if at := numbersDate.FindStringSubmatchIndex(text); at != nil {
		a, _ := strconv.Atoi(text[at[2]:at[3]])
		b, _ := strconv.Atoi(text[at[4]:at[5]])

		year, _ := strconv.Atoi(text[at[6]:at[7]])
		if year < 100 { //nolint:mnd // two figures
			year += 2000
		}

		switch d.order {
		case DayFirst:
		case MonthFirst:
			a, b = b, a
		default:
			if a != b {
				return "", "", fmt.Errorf("%s: is it %s or %s? say how the dates are written, day first (dmy) or month first (mdy)",
					text[at[0]:at[1]], time.Date(year, time.Month(b), a, 0, 0, 0, 0, time.UTC).Format("2 January"),
					time.Date(year, time.Month(a), b, 0, 0, 0, 0, time.UTC).Format("2 January"))
			}
		}

		date, err := dateIn(year, b, a, text[at[0]:at[1]])

		return date, text[:at[0]] + " " + text[at[1]:], err
	}

	for _, p := range []struct {
		pattern    *regexp.Regexp
		day, month int
	}{{dayMonth, 1, 2}, {monthDay, 2, 1}} {
		for _, at := range p.pattern.FindAllStringSubmatchIndex(text, -1) {
			group := func(g int) string {
				if at[2*g] < 0 {
					return ""
				}

				return text[at[2*g]:at[2*g+1]]
			}

			month := monthOf(group(p.month))
			if month == 0 || at[0] > 0 && strings.IndexByte(":.h", text[at[0]-1]) >= 0 { // "9:30 may" is no 30th
				continue
			}

			written := strings.TrimSpace(text[at[0]:at[1]])
			day, _ := strconv.Atoi(group(p.day))
			year, _ := strconv.Atoi(group(3)) //nolint:mnd // the year, last in both

			// "mar 3" is the 3rd of March in English, and Tuesday the 3rd in
			// French.
			if year == 0 && p.month == 1 && group(p.month) == "mar" {
				return "", "", fmt.Errorf("%s: a day of March, or a Tuesday? write the month whole", written)
			}

			if year == 0 && d.from == "" {
				return "", "", fmt.Errorf("%s: of which year? write it, or give a problem file with its period, from and to", written)
			}

			if year == 0 {
				year, _ = strconv.Atoi(d.from[:4])
				if fmt.Sprintf("%02d-%02d", month, day) < d.from[5:] {
					year++
				}
			}

			date, err := dateIn(year, int(month), day, written)

			return date, text[:at[0]] + " " + text[at[1]:], err
		}
	}

	return "", text, nil
}

func dateIn(year, month, day int, written string) (string, error) {
	date, err := ParseDate(fmt.Sprintf("%04d-%02d-%02d", year, month, day))
	if err != nil {
		return "", fmt.Errorf("%s: there is no such day", written)
	}

	return date, nil
}

// slot reads a title that is a date, alone or with a time; false when it
// holds none. A date among other words is refused: is the column about that
// day, or not?
func (d *dateReader) slot(title string) (slot, bool, error) {
	date, rest, err := d.date(folded(title))
	if err != nil || date == "" {
		return slot{}, false, err
	}

	if rest, err = withoutWeekday(rest, date); err != nil {
		return slot{}, false, fmt.Errorf("%q: %w", title, err)
	}

	if _, ok := readSpan(rest); rest != "" && !ok && !slices.Contains(slices.Concat(mornings, afternoons, wholeDays), rest) {
		return slot{}, false, fmt.Errorf("%q: a date, and %q besides: a title is the date alone, or with a time such as 9:00-12:00", title, rest)
	}

	return slot{date, rest}, true, nil
}

const clockWord = `(\d{1,2})(?: ?h ?(\d{2})?|[:.](\d{2}))? ?(am|pm)?`

var (
	weekdayWord = regexp.MustCompile(`^\W*(mon|tue|tues|wed|thu|thur|thurs|fri|sat|sun|monday|tuesday|wednesday|thursday|friday|saturday|sunday|` +
		`lun|mar|mer|jeu|ven|sam|dim|lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche)\b\.?,?`)
	spanWords  = regexp.MustCompile(`^(?:from|between|de|entre)? ?` + clockWord + ` ?(?:-|–|—|to|and|a|et|until|jusqu'a) ?` + clockWord + `$`)
	startWord  = regexp.MustCompile(`^(?:at|a)? ?` + clockWord + `$`)
	fromWords  = regexp.MustCompile(`^(?:from|after|des|apres|a partir de) ` + clockWord + `$`)
	untilWords = regexp.MustCompile(`^(?:until|till|before|jusqu'a|avant) ` + clockWord + `$`)
	middays    = regexp.MustCompile(`\b(?:midi|noon)\b`)
	midnights  = regexp.MustCompile(`\b(?:minuit|midnight)\b`)
)

// weekdayLetters are the days of the week by their first three letters.
var weekdayLetters = map[string]time.Weekday{
	"mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6, "sun": 0,
	"lun": 1, "mar": 2, "mer": 3, "jeu": 4, "ven": 5, "sam": 6, "dim": 0,
}

// withoutWeekday takes the day of the week out of what is written beside a
// date, whose day it must be: one of the two would be wrong.
func withoutWeekday(s, date string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")

	if m := weekdayWord.FindStringSubmatch(s); m != nil {
		if d, err := time.Parse(DateLayout, date); err == nil && d.Weekday() != weekdayLetters[m[1][:3]] {
			return "", fmt.Errorf("%s is a %s", date, d.Weekday())
		}

		s = s[len(m[0]):]
	}

	return strings.Trim(s, " ,:()-–"), nil
}

// The parts of a day that people name rather than time.
const (
	noon = 12 * time.Hour
)

var (
	mornings   = []string{"morning", "matin", "am", "matinee"}
	afternoons = []string{"afternoon", "apres-midi", "apres midi", "pm", "aprem"}
	wholeDays  = []string{"all day", "whole day", "day", "journee", "toute la journee", "la journee", "journee entiere"}
	yeses      = []string{"yes", "oui", "y", "o", "x", "ok", "1", "true", "vrai", "available", "disponible", "✓", "✔", "✅", "☑"}
	maybes     = []string{"if need be", "ifneedbe", "(yes)", "under reserve", "maybe", "si necessaire", "peut-etre", "peut etre", "(oui)", "sous reserve", "?"}
	noes       = []string{"", "no", "non", "n", "0", "false", "faux", "-", "none", "unavailable", "indisponible", "absent", "unknown", "inconnu", "aucune", "aucun"}
)

// clock is a time of the day as clockWord finds it.
type clock struct {
	hour, minute int
	half         string // "am", "pm" or ""
	clear        bool   // that is a time, and not a number: "9h", "9:00", "14"
}

func clockFrom(m []string) clock {
	c := clock{half: m[3]}
	c.hour, _ = strconv.Atoi(m[0])
	c.minute, _ = strconv.Atoi(m[1] + m[2]) // one of them is empty
	c.clear = c.half != "" || strings.ContainsAny(m[4], "h:.") || c.hour > 12

	return c
}

// time is when it is; false for no time of a day.
func (c clock) time() (time.Duration, bool) {
	h := c.hour

	if c.half != "" {
		if h < 1 || h > 12 {
			return 0, false
		}

		h %= 12
		if c.half == "pm" {
			h += 12
		}
	}

	if h > 24 || c.minute > 59 || h == 24 && c.minute > 0 {
		return 0, false
	}

	return time.Duration(h)*time.Hour + time.Duration(c.minute)*time.Minute, true
}

// readSpan reads "9:00-10:30", "9h à midi", "2 to 3 pm", "from 9:00", "until
// noon", or a start alone, "9:00". Numbers that nothing says to be times,
// "2-4", are none: of the morning, of the afternoon, or two days?
func readSpan(text string) (span, bool) {
	text = middays.ReplaceAllString(midnights.ReplaceAllString(text, "0h"), "12h")

	if m := spanWords.FindStringSubmatchIndex(text); m != nil {
		start, end := clockAt(text, m, 1), clockAt(text, m, 5) //nolint:mnd // four groups each
		if !start.clear && !end.clear {
			return span{}, false
		}

		// "2 to 3 pm" is of the afternoon, and "11 to 1 pm" starts before it.
		if start.half == "" {
			if start.half = end.half; end.half == "pm" && start.hour < 12 && start.hour > end.hour%12 {
				start.half = "am"
			}
		}

		if end.hour == 0 && end.minute == 0 && end.half == "" { // "22h-0h"
			end.hour = 24
		}

		from, okFrom := start.time()
		to, okTo := end.time()

		return span{Start: from, End: to}, okFrom && okTo && from < to
	}

	for _, p := range []struct {
		pattern          *regexp.Regexp
		toEnd, fromStart bool
	}{{startWord, false, false}, {fromWords, true, false}, {untilWords, false, true}} {
		m := p.pattern.FindStringSubmatchIndex(text)
		if m == nil {
			continue
		}

		c := clockAt(text, m, 1)
		at, ok := c.time()

		if p.fromStart {
			return span{End: at, fromStart: true}, ok && c.clear
		}

		return span{Start: at, toEnd: p.toEnd, open: !p.toEnd}, ok && c.clear
	}

	return span{}, false
}

// clockAt reads the clock whose four groups start at the group first of a
// match.
func clockAt(text string, m []int, first int) clock {
	parts := make([]string, 4, 5) //nolint:mnd // the hour, the minutes twice, the half, and all that is written

	end := m[2*first+1]

	for i := range parts {
		if from, to := m[2*(first+i)], m[2*(first+i)+1]; from >= 0 {
			parts[i], end = text[from:to], to
		}
	}

	// The "h" of "9h" is in no group.
	if end < len(text) && strings.HasPrefix(strings.TrimLeft(text[end:], " "), "h") {
		end = len(text) - len(strings.TrimLeft(text[end:], " ")) + 1
	}

	return clockFrom(append(parts, text[m[2*first]:end]))
}

var stampClock = regexp.MustCompile(`\b(\d{1,2}):(\d{2})(?::(\d{2}))? ?(am|pm)?`)

// later tells whether an answer written at b came after one written at a;
// known is false when their dates read two ways that do not agree.
func (d *dateReader) later(a, b string) (later, known bool) {
	orders := []DateOrder{d.order}
	if d.order == FoundOrder {
		orders = []DateOrder{DayFirst, MonthFirst}
	}

	for i, order := range orders {
		after := stamp(a, order) <= stamp(b, order)
		if i > 0 && after != later {
			return false, false
		}

		later = after
	}

	return later, true
}

var yearFirst = regexp.MustCompile(`\b(\d{4})[-/](\d{1,2})[-/](\d{1,2})`)

// dated tells a cell that says when it was written.
func dated(cell string) bool { return yearFirst.MatchString(cell) || numbersDate.MatchString(cell) }

// stamp writes the time of an answer so that the later ones sort after.
func stamp(cell string, order DateOrder) string {
	cell = folded(cell)

	var year, month, day int

	if m := yearFirst.FindStringSubmatch(cell); m != nil {
		year, _ = strconv.Atoi(m[1])
		month, _ = strconv.Atoi(m[2])
		day, _ = strconv.Atoi(m[3])
	} else if m := numbersDate.FindStringSubmatch(cell); m != nil {
		day, _ = strconv.Atoi(m[1])
		month, _ = strconv.Atoi(m[2])
		year, _ = strconv.Atoi(m[3])

		if order == MonthFirst {
			day, month = month, day
		}
	}

	var c clock

	second := ""

	if m := stampClock.FindStringSubmatch(cell); m != nil {
		c = clockFrom([]string{m[1], m[2], "", m[4], m[0]})
		second = m[3]
	}

	at, _ := c.time()

	return fmt.Sprintf("%04d-%02d-%02d %04d %2s", year, month, day, at/time.Minute, second)
}
