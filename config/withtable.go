package config

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file puts the people of a table (see Table) in a problem file.

// TableReport tells what was understood of a table, for whoever checks the
// problem file it gave.
type TableReport struct {
	// Candidates and Recruiters are the people of the table, by name, and
	// New those the problem file did not have, the recruiters the table
	// says to meet included.
	Candidates, Recruiters, New []string
	// Read and Unread are the titles of the columns.
	Read, Unread []string
	// Twice are those who answered several times: the last answer counts.
	Twice []string
	// Days are the dates of the table, in order, and Outside those out of
	// the period of the file, where nothing is planned.
	Days, Outside []string
	// IfNeedBe is how many answers were neither a yes nor a no: they count
	// as a yes.
	IfNeedBe int
	// MeetAll tells that nothing said whom the new candidates meet: every
	// recruiter.
	MeetAll bool
}

// answer is what the table says of one person.
type answer struct {
	name, key string // the name as the problem file writes it, "candidates" or "recruiters"
	line      int
	meet      []string
	settings  map[string]string
	daily     Intervals            // nil for none
	dates     map[string]Intervals // nil for none
	at        string               // when it was given, "" for a table that does not say
}

// ParseSettings reads a problem file that may have no recruiters nor
// candidates yet, or nothing at all, for WithTable to add them. Without
// anything, the day is from nine to five.
func ParseSettings(data []byte) (*File, error) {
	doc, err := parse(data)
	if err != nil {
		return nil, err
	}

	bare := false

	if root := doc.Content[0]; root.Kind == yaml.MappingNode {
		// The default day of the program is a morning, and people who answer
		// "Monday" mean its afternoon too: the file says which day it is.
		bare = len(root.Content) == 0
		if bare {
			root.Content = append(root.Content, scalar("day"), plain("09:00-17:00"))
		}

		for _, key := range []string{"recruiters", "candidates"} {
			if n := value(root, key); n == nil || n.ShortTag() == "!!null" {
				section(root, key)
			}
		}
	}

	f, err := decode(doc)
	if err != nil {
		return nil, err
	}

	f.bare = bare

	return f, nil
}

// WithTable returns the problem file with the people of table t: those it
// has already, whatever the case and the accents of their names, take the
// times and the settings of the table, their times on other dates staying as
// they are; the others are added to the
// candidates, or to the recruiters when the table names recruiters. The
// rest is kept as it is, comments included in YAML. The period, when the
// file has none, is that of the dates of the table.
func (f *File) WithTable(t *Table) (*File, *TableReport, error) {
	if f.doc == nil {
		return nil, nil, errors.New("config: WithTable needs a file read by ParseSettings or Parse")
	}

	report := &TableReport{}

	for _, c := range t.columns {
		switch {
		case c.title == "":
		case c.kind == unread:
			report.Unread = append(report.Unread, c.title)
		default:
			report.Read = append(report.Read, c.title)
		}
	}

	people, err := f.answers(t, report)
	if err != nil {
		return nil, nil, err
	}

	doc := clone(f.doc)
	root := doc.Content[0]
	unshared(root)

	f.addDays(root, t, people, report)

	known := f.namesToMeet()

	for _, a := range people {
		for i, name := range a.meet {
			as, err := called(name, known)
			if err != nil {
				return nil, nil, fmt.Errorf("line %d: %w", a.line, err)
			}

			if as != "" {
				a.meet[i] = as

				continue
			}

			known = append(known, name)
			report.New = append(report.New, name)
			set(section(root, "recruiters"), name, null())
		}
	}

	all := f.everyRecruiter(people)

	for _, a := range people {
		if err := f.add(root, a, all, report); err != nil {
			return nil, nil, err
		}
	}

	out, err := decode(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("the table gives a problem file that does not hold: %w", err)
	}

	return out, report, nil
}

// add puts one person in the document.
func (f *File) add(root *yaml.Node, a *answer, all []string, report *TableReport) error {
	people := section(root, a.key)

	person := personOf(people, a.name)
	known := person != nil

	if !known || person.Kind != yaml.MappingNode {
		if !known {
			report.New = append(report.New, a.name)
		}

		// What is said beside "Ada: ~" goes beside her name: beside a mapping,
		// the file would not read back.
		if known {
			for i := 0; i+1 < len(people.Content); i += 2 {
				if key := people.Content[i]; people.Content[i+1] == person {
					key.HeadComment = cmp.Or(key.HeadComment, person.HeadComment)
					key.LineComment = cmp.Or(key.LineComment, person.LineComment)
					key.FootComment = cmp.Or(key.FootComment, person.FootComment)
				}
			}
		}

		person = mapping()
	}

	if a.key == "recruiters" {
		report.Recruiters = append(report.Recruiters, a.name)

		if len(a.meet) > 0 {
			return fmt.Errorf("line %d: %s is a recruiter: the candidates say whom they meet", a.line, a.name)
		}
	} else {
		report.Candidates = append(report.Candidates, a.name)

		switch {
		case len(a.meet) > 0 && f.alreadyMeets(a): // the ranks and the durations of the file stay
		case len(a.meet) > 0:
			set(person, "meet", names(a.meet))
		case known: // whom they meet, or the delegate of an organisation who meets nobody of their own
		default:
			if len(all) == 0 {
				return fmt.Errorf("line %d: whom does %s meet? add a column meet, or give a problem file with the recruiters", a.line, a.name)
			}

			report.MeetAll = true

			set(person, "meet", names(all))
		}
	}

	for _, key := range slices.Sorted(maps.Keys(a.settings)) {
		v := a.settings[key]

		// A number is one in JSON too; a place called "null" is a name.
		if n, err := strconv.Atoi(v); err == nil && (key == "priority" || key == "seats") {
			set(person, key, number(n))
		} else {
			set(person, key, scalar(v))
		}
	}

	switch {
	case a.dates != nil:
		days := value(person, "availability") // by date already: the others stay
		if days == nil || days.Kind != yaml.MappingNode {
			days = mapping()
			set(person, "availability", days)
		}

		for _, date := range slices.Sorted(maps.Keys(a.dates)) {
			setDate(days, date, plain(a.dates[date].String()))
		}
	case a.daily != nil:
		set(person, "availability", plain(a.daily.String()))
	}

	if len(person.Content) == 0 { // a recruiter with nothing said of them
		person = null()
	}

	set(people, a.name, person)

	return nil
}

// personOf returns the value of the person called name, however the file writes
// the name; nil for nobody.
func personOf(people *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(people.Content); i += 2 {
		if NormalizeName(people.Content[i].Value) == name {
			return people.Content[i+1]
		}
	}

	return nil
}

// unshared gives each a copy of what several people share in the file,
// written once and named again ("Ada: &morning ...", "Bob: *morning"): what
// the table says of one is not said of the others.
func unshared(n *yaml.Node) {
	for i, c := range n.Content {
		if c.Kind == yaml.AliasNode && c.Alias != nil {
			own := clone(c.Alias)
			own.Anchor = ""
			n.Content[i], c = own, own
		}

		unshared(c)
	}
}

func null() *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"} }

// section returns the mapping of the document under key, added when it is
// not there.
func section(root *yaml.Node, key string) *yaml.Node {
	if n := value(root, key); n != nil && n.Kind == yaml.MappingNode {
		return n
	}

	n := mapping()
	set(root, key, n)

	return n
}

// set gives key its value in mapping m, in its place when it is there.
func set(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if NormalizeName(m.Content[i].Value) == key {
			m.Content[i+1] = v

			return
		}
	}

	if len(m.Content) == 0 { // "{}" is on one line, and what goes in it is not
		m.Style &^= yaml.FlowStyle
	}

	m.Content = append(m.Content, scalar(key), v)
}

// setDate gives a date its times, among the others in their order.
func setDate(days *yaml.Node, date string, v *yaml.Node) {
	for i := 0; i+1 < len(days.Content); i += 2 {
		switch at := strings.Compare(strings.TrimSpace(days.Content[i].Value), date); {
		case at == 0:
			days.Content[i+1] = v

			return
		case at > 0:
			days.Content = slices.Insert(days.Content, i, plain(date), v)

			return
		}
	}

	days.Content = append(days.Content, plain(date), v)
}

// alreadyMeets tells whether the file says that the person meets those of
// the table, and nobody else.
func (f *File) alreadyMeets(a *answer) bool {
	i := slices.IndexFunc(f.Candidates, func(e Entry[Candidate]) bool { return e.Name == a.name })
	if i < 0 {
		return false
	}

	var met []string
	for _, m := range f.Candidates[i].Value.Meet {
		met = append(met, m.Recruiter)
	}

	return slices.Equal(slices.Sorted(slices.Values(met)), slices.Sorted(slices.Values(a.meet)))
}

// addDays gives the document the period of the dates of the table, when it
// has none, and the weekends among them; and, when the table is all there
// is, a day that holds its times.
func (f *File) addDays(root *yaml.Node, t *Table, people []*answer, report *TableReport) {
	var dates []string

	for _, c := range t.columns {
		if c.kind == slotTimes {
			dates = append(dates, c.slot.date)
		}
	}

	day := f.dayOf()[0]

	for _, a := range people {
		spans := slices.Clone(a.daily)

		for date, on := range a.dates {
			dates = append(dates, date)
			spans = append(spans, on...)
		}

		for _, iv := range spans {
			day.Start = min(day.Start, iv.Start.Truncate(time.Hour))
			day.End = max(day.End, (iv.End + time.Hour - time.Minute).Truncate(time.Hour))
		}
	}

	if f.bare {
		set(root, "day", plain(Intervals{day}.String()))
	}

	slices.Sort(dates)
	report.Days = slices.Compact(dates)

	if len(dates) == 0 || f.From != "" || f.To != "" {
		report.Outside = slices.DeleteFunc(slices.Clone(report.Days), func(d string) bool {
			return d >= string(f.From) && d <= string(cmp.Or(f.To, f.From, "9999"))
		})

		return
	}

	dates = report.Days

	head := []*yaml.Node{scalar("from"), plain(dates[0]), scalar("to"), plain(dates[len(dates)-1])}

	if f.Weekdays == nil && slices.ContainsFunc(dates, func(d string) bool { return !f.weekday(d) }) {
		held := map[time.Weekday]bool{time.Monday: true, time.Tuesday: true, time.Wednesday: true, time.Thursday: true, time.Friday: true}

		for _, date := range dates {
			if d, err := time.Parse(DateLayout, date); err == nil {
				held[d.Weekday()] = true
			}
		}

		var week []string

		for i := range 7 {
			if d := time.Weekday((i + 1) % 7); held[d] { //nolint:mnd // from Monday to Sunday
				week = append(week, strings.ToLower(d.String()[:3]))
			}
		}

		head = append(head, scalar("weekdays"), names(week))
	}

	root.Content = append(head, root.Content...)
}

// namesToMeet returns the names the candidates may meet, the recruiters,
// the panels and the teams of the file.
func (f *File) namesToMeet() []string {
	return slices.Concat(namesOf(f.Recruiters), namesOf(f.Panels.Named), namesOf(f.Teams))
}

func namesOf[T any](entries Named[T]) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name
	}

	return out
}

// called finds whom of known a name of the table is: the one written the
// same, or else the only one that differs by its capitals and its accents;
// "" for nobody.
func called(name string, known []string) (string, error) {
	if slices.Contains(known, name) {
		return name, nil
	}

	found := ""

	for _, k := range known {
		if folded(k) != folded(name) {
			continue
		}

		if found != "" {
			return "", fmt.Errorf("%s: is it %s or %s? write the name as in the problem file", name, found, k)
		}

		found = k
	}

	return found, nil
}

// everyRecruiter lists the recruiters of the file, then those of the table.
func (f *File) everyRecruiter(people []*answer) []string {
	var out []string

	for _, e := range f.Recruiters {
		out = append(out, e.Name)
	}

	for _, a := range people {
		names := a.meet
		if a.key == "recruiters" {
			names = []string{a.name}
		}

		for _, name := range names {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}

	return out
}

// answers reads the lines of the table, one answer for each person.
func (f *File) answers(t *Table, report *TableReport) ([]*answer, error) {
	var (
		out []*answer
		at  = map[string]int{}
	)

	for _, row := range t.rows {
		a, id, err := f.whose(t, row)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", row.line, err)
		}

		if err := f.read(a, t, row, report); err != nil {
			return nil, err
		}

		i, again := at[id]

		switch {
		case !again:
			at[id] = len(out)
			out = append(out, a)
		case t.column(answered) >= 0 || t.titleless():
			later, known := t.dates.later(out[i].at, a.at)
			if !known {
				return nil, fmt.Errorf("lines %d and %d: which answer of %s is the last? say how the dates are written, day first (dmy) or month first (mdy)", out[i].line, a.line, a.name)
			}

			if later {
				out[i] = a
			}

			if !slices.Contains(report.Twice, a.name) {
				report.Twice = append(report.Twice, a.name)
			}
		default:
			if err := out[i].join(a); err != nil {
				return nil, err
			}
		}
	}

	return out, nil
}

// whose finds who a line of the table is about, and what tells that another
// is about the same person.
func (f *File) whose(t *Table, row tableRow) (*answer, string, error) {
	name := t.nameOf(row)
	if name == "" {
		return nil, "", errors.New("a line without a name")
	}

	candidate, err := called(name, namesOf(f.Candidates))
	if err != nil {
		return nil, "", err
	}

	recruiter, err := called(name, namesOf(f.Recruiters))
	if err != nil {
		return nil, "", err
	}

	a := &answer{name: name, key: "candidates", line: row.line}
	if t.recruiters {
		a.key = "recruiters"
	}

	// Somebody of the file is who they are there, unless the table says
	// otherwise: a poll answered by both sides finds each its place.
	switch {
	case recruiter != "" && (t.recruiters || candidate == "" && !t.namesCandidates()):
		a.name, a.key = recruiter, "recruiters"
	case candidate != "" && !t.recruiters:
		a.name = candidate
	default:
		return a, folded(name), nil
	}

	return a, a.key + " " + a.name, nil
}

// namesCandidates tells whether the title of the names says candidate.
func (t *Table) namesCandidates() bool {
	i := t.column(fullName)

	return i >= 0 && t.columns[i].key == "candidates"
}

// titleless tells a poll, whose names have no title.
func (t *Table) titleless() bool { return t.columns[0].kind == fullName && t.columns[0].title == "" }

// join adds to a another line of the same person, in a table of meetings,
// one line each: whom they meet on it, and what it says that no other did.
func (a *answer) join(b *answer) error {
	for _, name := range b.meet {
		if !slices.ContainsFunc(a.meet, func(m string) bool { return folded(m) == folded(name) }) {
			a.meet = append(a.meet, name)
		}
	}

	differ := func(what string) error {
		return fmt.Errorf("lines %d and %d: %s has two different values for %s", a.line, b.line, a.name, what)
	}

	for key, v := range b.settings {
		if was, ok := a.settings[key]; ok && was != v {
			return differ(key)
		}

		a.settings[key] = v
	}

	switch {
	case b.daily == nil && b.dates == nil:
	case a.daily == nil && a.dates == nil:
		a.daily, a.dates = b.daily, b.dates
	case !slices.Equal(a.daily, b.daily) || !maps.EqualFunc(a.dates, b.dates, slices.Equal[Intervals]):
		return differ("availability")
	}

	return nil
}

func (t *Table) nameOf(row tableRow) string {
	var first, last, full string

	for i, c := range t.columns {
		if i >= len(row.cells) {
			break
		}

		switch c.kind { //nolint:exhaustive // the names alone
		case firstName:
			first = row.cells[i]
		case lastName:
			last = row.cells[i]
		case fullName:
			full = row.cells[i]
		}
	}

	if full = NormalizeName(full); full != "" {
		return full
	}

	return NormalizeName(first + " " + last)
}

// read reads the cells of one line.
func (f *File) read(a *answer, t *Table, row tableRow, report *TableReport) error {
	a.settings = map[string]string{}

	for i, c := range t.columns {
		if i >= len(row.cells) && c.kind != slotTimes {
			break
		}

		cell := ""
		if i < len(row.cells) {
			cell = strings.TrimSpace(row.cells[i])
		}

		var err error

		switch c.kind { //nolint:exhaustive // the names are read already
		case meetList:
			for _, name := range strings.FieldsFunc(cell, func(r rune) bool { return strings.ContainsRune(",;+\n", r) }) {
				if name = NormalizeName(name); name != "" {
					a.meet = append(a.meet, name)
				}
			}
		case setting:
			if cell != "" {
				a.settings[c.key] = cell
			}
		case answered:
			a.at = cell
		case available:
			err = f.readAvailable(a, cell, t.dates)
		case slotTimes:
			var spans Intervals

			spans, err = f.readSlot(c.slot, cell, report)
			a.on(c.slot.date, spans)
		}

		if err != nil {
			return fmt.Errorf("line %d, %s: %w", row.line, c.title, err)
		}
	}

	for date := range a.dates {
		a.dates[date] = merged(a.dates[date])
	}

	a.daily = merged(a.daily)

	return nil
}

// on adds spans to the times of the date, which is one of those the person
// was asked about, even with no span.
func (a *answer) on(date string, spans Intervals) {
	if a.dates == nil {
		a.dates = map[string]Intervals{}
	}

	a.dates[date] = append(a.dates[date], spans...)
	if a.dates[date] == nil {
		a.dates[date] = Intervals{}
	}
}

// readAvailable reads the cell of a column of availabilities: times, for
// every day, or dates with their times, one after the other.
func (f *File) readAvailable(a *answer, cell string, dates *dateReader) error {
	if cell == "" {
		return nil
	}

	for _, part := range strings.FieldsFunc(cell, func(r rune) bool { return strings.ContainsRune(",;\n", r) }) {
		date, rest, err := dates.date(folded(part))
		if err != nil {
			return err
		}

		if date != "" {
			if rest, err = withoutWeekday(rest, date); err != nil {
				return err
			}

			rest = cmp.Or(rest, wholeDays[0])
		}

		spans, err := f.readTimes(rest)

		switch {
		case err != nil:
			return err
		case date != "":
			a.on(date, spans)
		default:
			if a.daily == nil {
				a.daily = Intervals{}
			}

			a.daily = append(a.daily, spans...)
		}
	}

	if a.daily != nil && a.dates != nil {
		return errors.New("times with a date and times without one")
	}

	return nil
}

// readSlot reads the answer to a date, or to a span of it: yes or no, or the
// times of the person.
func (f *File) readSlot(s slot, cell string, report *TableReport) (Intervals, error) {
	var out Intervals

	for _, part := range strings.FieldsFunc(cell, func(r rune) bool { return strings.ContainsRune(",;\n", r) }) {
		text := folded(part)

		if slices.Contains(maybes, text) {
			report.IfNeedBe++

			text = yeses[0]
		}

		switch {
		case slices.Contains(noes, text):
		case slices.Contains(yeses, text):
			spans, err := f.readTimes(cmp.Or(s.times, wholeDays[0]))
			if err != nil {
				return nil, err
			}

			out = append(out, spans...)
		default:
			spans, err := f.readTimes(text)
			if err != nil {
				return nil, err
			}

			out = append(out, spans...)
		}
	}

	return out, nil
}

// readTimes reads times, or the name of a part of the day.
func (f *File) readTimes(text string) (Intervals, error) {
	text = folded(text)

	switch {
	case slices.Contains(noes, text):
		return Intervals{}, nil
	case slices.Contains(wholeDays, text):
		return f.dayOf(), nil
	case slices.Contains(mornings, text):
		return f.partOf(text, 0, noon)
	case slices.Contains(afternoons, text):
		return f.partOf(text, noon, planning.DayLength)
	}

	s, ok := readSpan(text)
	if !ok {
		return nil, fmt.Errorf("%q is no time, such as 9:00-12:00, and neither yes nor no", text)
	}

	day := f.dayOf()

	switch {
	case s.open: // an interview
		s.End = min(s.Start+cmp.Or(time.Duration(f.Duration), time.Hour), planning.DayLength)
	case s.toEnd:
		s.End = day[len(day)-1].End
	case s.fromStart:
		s.Start = day[0].Start
	}

	if s.Start >= s.End {
		return nil, fmt.Errorf("%q: the day of the file is %s", text, day)
	}

	return Intervals{s.Interval}, nil
}

// dayOf is the day of the file, or the one of a file that gives none.
func (f *File) dayOf() Intervals {
	if f.Day != nil {
		return f.Day
	}

	return Intervals{{Start: planning.DefaultDayStart, End: planning.DefaultDayEnd}}
}

// partOf is a part of the day of the file, which may have none.
func (f *File) partOf(name string, from, to time.Duration) (Intervals, error) {
	out := Intervals{}

	for _, iv := range f.dayOf() {
		if start, end := max(iv.Start, from), min(iv.End, to); start < end {
			out = append(out, planning.Interval{Start: start, End: end})
		}
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("%q: the day of the file is %s", name, f.dayOf())
	}

	return out, nil
}

// merged puts spans in order, those that touch in one: ten to eleven and
// eleven to noon are ten to noon, where an interview may span eleven.
func merged(spans Intervals) Intervals {
	if len(spans) == 0 {
		return spans
	}

	spans = slices.Clone(spans)
	slices.SortFunc(spans, func(a, b planning.Interval) int { return int(a.Start - b.Start) })

	out := spans[:1]

	for _, iv := range spans[1:] {
		if last := &out[len(out)-1]; iv.Start <= last.End {
			last.End = max(last.End, iv.End)
		} else {
			out = append(out, iv)
		}
	}

	return out
}
