package config

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
	"golang.org/x/text/unicode/norm"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// DateLayout is the format of dates: 2026-11-03.
const DateLayout = time.DateOnly

// NormalizeName trims a name, collapses its inner spaces and composes its
// accents (the form NFC of Unicode).
func NormalizeName(name string) string {
	// The composed form of Unicode (NFC): "Léa" typed with an é or with an
	// e and its accent is one name, as the two look alike and are.
	return norm.NFC.String(strings.Join(strings.Fields(name), " "))
}

// ParseDate checks a date, 2026-11-03, and returns it in DateLayout.
func ParseDate(s string) (string, error) {
	d, err := time.Parse(DateLayout, strings.TrimSpace(s))
	if err != nil {
		return "", fmt.Errorf("invalid date %q (example: 2026-11-03)", strings.TrimSpace(s))
	}

	return d.Format(DateLayout), nil
}

// Availability is the availability of a person: time spans valid every day,
// or time spans by date.
type Availability struct {
	// Daily is the availability of every day; nil when not set.
	Daily Intervals
	// Dates is the availability by date (DateLayout); nil when not set.
	Dates map[string]Intervals
}

// On returns the availability on date, and whether it is set. A person
// whose availability is given by date is not available on the other dates.
func (a Availability) On(date string) (Intervals, bool, error) {
	switch {
	case a.Dates == nil:
		return a.Daily, a.Daily != nil, nil
	case date == "":
		return nil, false, errors.New("the availability is given by date: give the period to plan")
	}

	if spans, ok := a.Dates[date]; ok {
		return spans, true, nil
	}

	return Intervals{}, true, nil
}

// IsSet tells whether the availability is given, every day or by date.
func (a Availability) IsSet() bool {
	return a.Daily != nil || a.Dates != nil
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (a *Availability) UnmarshalYAML(n *yaml.Node) error { return own(a.unmarshal(n)) }

func (a *Availability) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return a.Daily.UnmarshalYAML(n)
	}

	a.Dates = make(map[string]Intervals)

	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]

		date, err := ParseDate(key.Value)
		if err != nil {
			return fmt.Errorf("line %d: %w", key.Line, err)
		}

		if _, dup := a.Dates[date]; dup {
			return fmt.Errorf("line %d: %s is given twice", key.Line, date)
		}

		var spans Intervals
		if err := spans.UnmarshalYAML(value); err != nil {
			return err
		}

		a.Dates[date] = spans
	}

	return nil
}

// Places is where somebody is at the start, or at the end, of their days:
// one place for every day (Every), or a place by date (Dates), the dates
// that are not listed being days without one.
type Places struct {
	Every string
	Dates map[string]string
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (p *Places) UnmarshalYAML(n *yaml.Node) error { return own(p.unmarshal(n)) }

func (p *Places) unmarshal(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if p.Every = NormalizeName(n.Value); p.Every == "" {
			return fmt.Errorf("line %d: a place is expected, or a place for each date", n.Line)
		}

		return nil
	}

	if n.Kind != yaml.MappingNode || len(n.Content) == 0 {
		return fmt.Errorf("line %d: a place is expected, or a place for each date", n.Line)
	}

	p.Dates = make(map[string]string)

	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]

		date, err := ParseDate(key.Value)
		if err != nil {
			return fmt.Errorf("line %d: %w", key.Line, err)
		}

		if _, dup := p.Dates[date]; dup {
			return fmt.Errorf("line %d: %s is given twice", key.Line, date)
		}

		if value.Kind == yaml.AliasNode && value.Alias != nil { // a place written once, &hotel, and named again, *hotel
			value = value.Alias
		}

		// Nothing after the colon is no place, and neither is "~": a day
		// without one is a date left out.
		place := NormalizeName(value.Value)
		if value.Kind != yaml.ScalarNode || value.ShortTag() == "!!null" || place == "" {
			return fmt.Errorf("line %d: a place is expected: leave the date out for a day without one", key.Line)
		}

		p.Dates[date] = place
	}

	return nil
}

// byDay returns the place of each day of the period of dates, empty for a
// day without one, as planning wants it (see planning.Bases);
// nil when p is not set. A date outside the period is left out, as it is
// for an availability: the same file is planned over a part of its dates.
// Without dates, the file plans one day without date, which a place by
// date says nothing of: an error, as it is for an availability.
func (p Places) byDay(dates []string) ([]string, error) {
	if p.Every == "" && p.Dates == nil {
		return nil, nil
	}

	if len(dates) == 0 {
		if p.Dates != nil {
			return nil, errors.New("the place is given by date: give the period to plan")
		}

		return []string{p.Every}, nil
	}

	out := make([]string, len(dates))

	for d, date := range dates {
		out[d] = p.Every

		if p.Dates != nil {
			out[d] = p.Dates[date]
		}
	}

	return out, nil
}

// named lists the places of p, each once.
func (p Places) named() []string {
	var out []string

	if p.Every != "" {
		out = append(out, p.Every)
	}

	for _, date := range slices.Sorted(maps.Keys(p.Dates)) {
		if place := p.Dates[date]; !slices.Contains(out, place) {
			out = append(out, place)
		}
	}

	return out
}

// OneOf is the key one-of: the choices made once for the whole schedule
// (see planning.Link). It is a list of them, and each is a list of groups
// of recruiters, of which the schedule meets one at most; a group is a
// name, or a list of names:
//
//	one-of:
//	  - [Early train, Late train]
//	  - [[Bus, Stop A], [Tram, Stop B]]
//
// The names are normalised (see NormalizeName).
type OneOf [][][]string

// UnmarshalYAML implements yaml.Unmarshaler.
func (o *OneOf) UnmarshalYAML(n *yaml.Node) error { return own(o.unmarshal(n)) }

func (o *OneOf) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.SequenceNode {
		return fmt.Errorf("line %d: one-of is a list of choices, each a list of recruiters of whom one is met, "+
			"such as - [Early train, Late train]", n.Line)
	}

	out := OneOf{}

	for _, link := range n.Content {
		if link.Kind != yaml.SequenceNode {
			return fmt.Errorf("line %d: one-of is a list of choices: write - [Early train, Late train], "+
				"each choice on its own line", link.Line)
		}

		if len(link.Content) < 2 {
			return fmt.Errorf("line %d: one-of: a choice is between two recruiters, or groups of recruiters, or more", link.Line)
		}

		var groups [][]string

		for _, group := range link.Content {
			names, err := readGroup(group)
			if err != nil {
				return err
			}

			groups = append(groups, names)
		}

		out = append(out, groups)
	}

	*o = out

	return nil
}

// readGroup reads a group of a choice of one-of: the name of a recruiter,
// or a list of names.
func readGroup(n *yaml.Node) ([]string, error) {
	items := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		items = n.Content
	}

	names := make([]string, 0, len(items))

	for _, item := range items {
		name := NormalizeName(item.Value)
		if item.Kind != yaml.ScalarNode || item.ShortTag() == "!!null" || name == "" {
			return nil, fmt.Errorf("line %d: one-of: a recruiter, or a list of recruiters met together, is expected", item.Line)
		}

		names = append(names, name)
	}

	if len(names) == 0 {
		return nil, fmt.Errorf("line %d: one-of: a group of nobody", n.Line)
	}

	return names, nil
}

// Duration is a length of time: "45m", "1h30", "1h30m" or a number of
// minutes.
type Duration time.Duration

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error { return own(d.unmarshal(n)) }

func (d *Duration) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: a duration is expected", n.Line)
	}

	v, err := ParseDuration(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}

	*d = Duration(v)

	return nil
}

// Length is the duration of an interview, given or not: when given, more
// than nothing. Zero, not given, means a default, and "duration: 0" saying
// it is no length at all, not the default.
type Length Duration

// UnmarshalYAML implements yaml.Unmarshaler.
func (l *Length) UnmarshalYAML(n *yaml.Node) error {
	var d Duration
	if err := d.UnmarshalYAML(n); err != nil {
		return err
	}

	if d <= 0 {
		return own(fmt.Errorf("line %d: a duration of %s: give the length of the interviews, or leave duration out for the default", n.Line, n.Value))
	}

	*l = Length(d)

	return nil
}

// String writes the duration as it is read: "45m", "1h", "1h30".
func (d Duration) String() string {
	minutes := int(time.Duration(d) / time.Minute)

	switch {
	case minutes < 60:
		return fmt.Sprintf("%dm", minutes)
	case minutes%60 == 0:
		return fmt.Sprintf("%dh", minutes/60)
	default:
		return fmt.Sprintf("%dh%02d", minutes/60, minutes%60)
	}
}

var hourMinutes = regexp.MustCompile(`^\d+h\d+$`)

// ParseDuration reads "45m", "1h30", "1h30m" or a number of minutes.
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)

	// Longer than the longest period, a duration means nothing, and a
	// number of minutes large enough would not even be one: it would go
	// round to a negative duration.
	longest := time.Duration(planning.MaxDays) * planning.DayLength
	tooLong := fmt.Errorf("the duration %q is longer than the longest period, %d days", s, planning.MaxDays)

	if n, err := strconv.Atoi(s); err == nil && n >= 0 {
		if n > int(longest/time.Minute) {
			return 0, tooLong
		}

		return time.Duration(n) * time.Minute, nil
	}

	if hourMinutes.MatchString(s) {
		s += "m"
	}

	d, err := time.ParseDuration(s)

	switch {
	case err != nil || d < 0:
		return 0, fmt.Errorf("invalid duration %q (examples: 45m, 1h30, 90)", s)
	case d > longest:
		return 0, tooLong
	}

	return d, nil
}

// Gap is the time between two interviews of a candidate: a Duration, a
// number of calendar days ("3d", "3 days"), or "unlimited".
type Gap planning.Gap

var daysPattern = regexp.MustCompile(`^(\d+)\s*(?:d|days?)$`)

// UnmarshalYAML implements yaml.Unmarshaler.
func (g *Gap) UnmarshalYAML(n *yaml.Node) error { return own(g.unmarshal(n)) }

func (g *Gap) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: a gap is expected, such as 0, 30m or 3d", n.Line)
	}

	v := strings.ToLower(strings.TrimSpace(n.Value))

	if v == "unlimited" {
		*g = Gap{Duration: planning.NoLimit}

		return nil
	}

	if m := daysPattern.FindStringSubmatch(v); m != nil {
		days, err := strconv.Atoi(m[1])
		if err != nil {
			return fmt.Errorf("line %d: invalid number of days %q", n.Line, m[1])
		}

		*g = Gap{Days: days}

		return nil
	}

	d, err := ParseDuration(v)
	if err != nil {
		return fmt.Errorf("line %d: invalid gap %q (examples: 0, 30m, 1h30, 3d, unlimited)", n.Line, n.Value)
	}

	*g = Gap{Duration: d}

	return nil
}

// String writes the gap as it is read.
func (g Gap) String() string {
	switch {
	case g.Days > 0:
		return fmt.Sprintf("%dd", g.Days)
	case g.Duration == planning.NoLimit:
		return "unlimited"
	default:
		return Duration(g.Duration).String()
	}
}

// Meet is a recruiter a candidate must meet, with the rank and the length
// of the meeting (see planning.Request).
type Meet struct {
	Recruiter string
	Rank      int
	Duration  time.Duration
	// Optional invites the recruiter without needing them (see
	// planning.Request): the guest who comes along if they can.
	Optional bool
	// Choice names the choice the recruiter is one alternative of (see
	// planning.Request.Choice): the candidate meets one of the recruiters
	// with the same Choice. Empty for a recruiter to meet in any case.
	Choice string
	// Place, for one of a choice, is where the candidate is met when this
	// recruiter is the one chosen (see planning.Request.Place).
	Place string
	// Availability, when set, is the only times this meeting may be held,
	// every day or by date, on top of those of the candidate and of the
	// recruiter (see planning.Request.Availability): the hours of one
	// train among two, a visit that this guide gives in the morning only.
	Availability Availability
}

// Meets lists the recruiters to meet: a list, in any order, or a mapping of
// the recruiters to their ranks, 1, 2..., or X for any time, to the length
// of the meeting, or to both:
//
//	meet: [recruiter 1, recruiter 2]
//	meet: {recruiter 1: 1, recruiter 2: X, recruiter 3: 2}
//	meet: {recruiter 1: 15m, recruiter 2: {rank: 1, duration: 1h}}
//
// A bare number is a rank: a duration needs its unit. One recruiter among
// several is a list within the list, or the same choice in the mapping:
//
//	meet: [recruiter 1, [assessor 1, assessor 2, assessor 3]]
//	meet: {recruiter 1: 1, assessor 1: {rank: 2, choice: assessor}, assessor 2: {rank: 2, choice: assessor}}
//
// Each of a choice may say where the candidate is met when it is the one
// chosen, for the journeys:
//
//	meet: {Us: {}, Bistro: {choice: lunch, place: Old town}, Market: {choice: lunch, place: Market square}}
type Meets []Meet

// UnmarshalYAML implements yaml.Unmarshaler.
func (m *Meets) UnmarshalYAML(n *yaml.Node) error { return own(m.unmarshal(n)) }

func (m *Meets) unmarshal(n *yaml.Node) error {
	out := Meets{}

	switch n.Kind {
	case yaml.SequenceNode:
		for i, item := range n.Content {
			if item.Kind == yaml.ScalarNode {
				out = append(out, Meet{Recruiter: item.Value})

				continue
			}

			names, err := readChoice(item)
			if err != nil {
				return err
			}

			for _, name := range names { // a choice named by its place in the list
				out = append(out, Meet{Recruiter: name, Choice: fmt.Sprintf("#%d", i+1)})
			}
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			meet, err := readMeet(n.Content[i], n.Content[i+1])
			if err != nil {
				return err
			}

			out = append(out, meet)
		}
	default:
		return fmt.Errorf("line %d: the recruiters to meet are expected, such as [recruiter 1, recruiter 2]", n.Line)
	}

	*m = out

	return nil
}

// errMeetValue is a rank or a duration of an entry of meet that is none:
// readMeet says what an entry may be.
var errMeetValue = errors.New("neither a rank nor a duration")

// set reads key k of the mapping of an entry of meet, with its value v. A
// rank or a duration that is none is errMeetValue; the other errors say
// their line and the recruiter.
func (m *Meet) set(k, v *yaml.Node) error {
	var err error

	// An anchor is how a file writes a value once: its alias is read as
	// the value, as it is for a person. An error is told at the line of
	// the entry, where the alias is, and not at that of the anchor.
	line, alias := v.Line, 0
	if v.Kind == yaml.AliasNode && v.Alias != nil {
		v, alias = v.Alias, v.Line
	}

	switch k.Value {
	case "rank":
		m.Rank, err = readRank(v)
	case "duration":
		m.Duration, err = readMeetDuration(v)
	case "optional":
		if m.Optional, err = readBool(v); err != nil {
			return fmt.Errorf("line %d: %s: optional is true or false", line, m.Recruiter)
		}
	case "choice":
		if m.Choice = NormalizeName(v.Value); v.Kind != yaml.ScalarNode || v.ShortTag() == "!!null" || m.Choice == "" {
			return fmt.Errorf("line %d: %s: choice names the choice, the same for the recruiters of whom the candidate meets one", line, m.Recruiter)
		}
	case "place":
		if m.Place = NormalizeName(v.Value); v.Kind != yaml.ScalarNode || v.ShortTag() == "!!null" || m.Place == "" {
			return fmt.Errorf("line %d: %s: place names where the candidate is met with this one of a choice, such as Old town", line, m.Recruiter)
		}
	case "availability":
		if v.ShortTag() == "!!null" {
			return fmt.Errorf("line %d: %s: availability is when this meeting may be held, such as 08:30-08:40, or by date", line, m.Recruiter)
		}

		return after(m.Availability.unmarshal(v), m.Recruiter, alias) // the errors of the times say their own line
	default:
		// Two spans between braces: the comma ends the value, and the
		// second span is read as a key.
		hint := ""
		if _, err := ParseInterval(k.Value); err == nil {
			hint = `; between braces, write the time spans between quotes: "09:00-12:00, 14:00-16:00"`
		}

		return fmt.Errorf("line %d: %s: unknown key %q (known: availability, choice, duration, rank, optional, place)%s",
			k.Line, m.Recruiter, k.Value, hint)
	}

	if err != nil {
		return errMeetValue
	}

	return nil
}

// after names whom an error that starts with its line is about, after the
// line: "line 5: invalid time span" is "line 5: Guide: invalid time span",
// as the other errors of an entry of meet read. The line is that of the
// error, or the one given when there is one: that of an alias, for a value
// whose own lines are those of its anchor.
func after(err error, name string, at int) error {
	if err == nil {
		return nil
	}

	if rest, ok := strings.CutPrefix(err.Error(), "line "); ok {
		if line, text, ok := strings.Cut(rest, ": "); ok {
			if at > 0 {
				line = strconv.Itoa(at)
			}

			return fmt.Errorf("line %s: %s: %s", line, name, text)
		}
	}

	return fmt.Errorf("%s: %w", name, err)
}

// readMeet reads one recruiter of a mapping of meet: its value is a rank, a
// duration, or both in a mapping {rank: 1, duration: 15m}.
func readMeet(key, value *yaml.Node) (Meet, error) {
	switch {
	case key.Kind != yaml.ScalarNode: // {[Ada]: 1} or {{}: 1}, which would name nobody
		return Meet{}, fmt.Errorf("line %d: the name of a recruiter is expected before the colon, such as {Ada: 1}", key.Line)
	case NormalizeName(key.Value) == "":
		return Meet{}, fmt.Errorf("line %d: an empty name", key.Line)
	}

	meet := Meet{Recruiter: key.Value}
	wrong := fmt.Errorf("line %d: %s: a rank is expected, 1, 2... or X for any time, a duration such as 15m, or both, {rank: 1, duration: 15m}", value.Line, key.Value)

	// An anchor is how a file writes a value once: its alias is read as
	// the value, here as inside the entry (see Meet.set).
	if value.Kind == yaml.AliasNode && value.Alias != nil {
		value = value.Alias
	}

	if value.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(value.Content); i += 2 {
			if err := meet.set(value.Content[i], value.Content[i+1]); errors.Is(err, errMeetValue) {
				return meet, wrong
			} else if err != nil {
				return meet, err
			}
		}

		return meet, nil
	}

	if value.Kind != yaml.ScalarNode {
		return meet, wrong
	}

	if rank, err := readRank(value); err == nil {
		meet.Rank = rank

		return meet, nil
	}

	d, err := readMeetDuration(value)
	if err != nil {
		return meet, wrong
	}

	meet.Duration = d

	return meet, nil
}

// readRank reads a rank of meet: 1, 2..., or X, any or nothing for any
// time (0).
func readRank(n *yaml.Node) (int, error) {
	v := strings.TrimSpace(n.Value)

	switch {
	case n.Kind != yaml.ScalarNode:
		return 0, errors.New("a rank is expected")
	case n.ShortTag() == "!!null", strings.EqualFold(v, "x"), strings.EqualFold(v, "any"):
		return 0, nil
	}

	rank, err := strconv.Atoi(v)
	if err != nil || rank < 1 {
		return 0, errors.New("a rank is expected")
	}

	return rank, nil
}

// readMeetDuration reads the length of a meeting, which needs its unit: a
// bare number is a rank.
func readMeetDuration(n *yaml.Node) (time.Duration, error) {
	v := strings.TrimSpace(n.Value)
	if _, err := strconv.Atoi(v); err == nil || n.Kind != yaml.ScalarNode {
		return 0, errors.New("a duration with its unit is expected")
	}

	d, err := ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, errors.New("a positive duration is expected")
	}

	return d, nil
}

// weekdayNames are the names of the days of the week, as written in the
// file.
var weekdayNames = map[string]time.Weekday{
	"mon": time.Monday, "monday": time.Monday, "tue": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday, "thu": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday, "sat": time.Saturday, "saturday": time.Saturday,
	"sun": time.Sunday, "sunday": time.Sunday,
}

// Weekday is a day of the week: "mon" or "monday", and so on.
type Weekday time.Weekday

// UnmarshalYAML implements yaml.Unmarshaler.
func (wd *Weekday) UnmarshalYAML(n *yaml.Node) error { return own(wd.unmarshal(n)) }

func (wd *Weekday) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: a day of the week is expected", n.Line)
	}

	d, err := ParseWeekday(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}

	*wd = Weekday(d)

	return nil
}

// Date is a date, read with ParseDate and kept in DateLayout.
type Date string

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Date) UnmarshalYAML(n *yaml.Node) error { return own(d.unmarshal(n)) }

func (d *Date) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: a date is expected", n.Line)
	}

	s, err := ParseDate(n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}

	*d = Date(s)

	return nil
}

// ParseWeekday reads a day of the week: "mon" or "monday", and so on.
func ParseWeekday(s string) (time.Weekday, error) {
	if d, ok := weekdayNames[strings.ToLower(strings.TrimSpace(s))]; ok {
		return d, nil
	}

	return 0, fmt.Errorf("invalid day of the week %q (examples: mon, tuesday)", strings.TrimSpace(s))
}

// DateOf returns the date day days after from (DateLayout).
func DateOf(from string, day int) string {
	d, err := time.Parse(DateLayout, from)
	if err != nil {
		return ""
	}

	return d.AddDate(0, 0, day).Format(DateLayout)
}

// Intervals is a list of time spans: "08:00-12:00, 14:00-17:00", or a list
// of spans. "none" means never (available).
type Intervals []planning.Interval

// UnmarshalYAML implements yaml.Unmarshaler.
func (iv *Intervals) UnmarshalYAML(n *yaml.Node) error { return own(iv.unmarshal(n)) }

func (iv *Intervals) unmarshal(n *yaml.Node) error {
	var parts []string

	switch n.Kind {
	case yaml.ScalarNode:
		if strings.EqualFold(strings.TrimSpace(n.Value), "none") {
			*iv = Intervals{}

			return nil
		}

		parts = strings.Split(n.Value, ",")
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if item.Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: a time span is expected", item.Line)
			}

			parts = append(parts, strings.Split(item.Value, ",")...)
		}
	default:
		return fmt.Errorf("line %d: time spans are expected, such as 08:00-12:00, 14:00-17:00", n.Line)
	}

	out := Intervals{}

	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			continue
		}

		interval, err := ParseInterval(part)
		if err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}

		out = append(out, interval)
	}

	if len(out) == 0 {
		return fmt.Errorf(`line %d: no time span (write "none" for somebody never available)`, n.Line)
	}

	*iv = out

	return nil
}

// String writes the spans as they are read: "08:00-12:00, 14:00-17:00", or
// "none".
func (iv Intervals) String() string {
	if len(iv) == 0 {
		return "none"
	}

	parts := make([]string, len(iv))
	for i, span := range iv {
		parts[i] = span.String()
	}

	return strings.Join(parts, ", ")
}

// ParseInterval reads "08:00-12:00" (or "8h-12h").
func ParseInterval(s string) (planning.Interval, error) {
	from, to, ok := strings.Cut(s, "-")
	if !ok {
		return planning.Interval{}, fmt.Errorf("invalid time span %q (example: 08:00-12:00)", strings.TrimSpace(s))
	}

	start, err := ParseClock(from)
	if err != nil {
		return planning.Interval{}, err
	}

	end, err := ParseClock(to)
	if err != nil {
		return planning.Interval{}, err
	}

	if start >= end {
		return planning.Interval{}, fmt.Errorf("invalid time span %q: it ends before it starts", strings.TrimSpace(s))
	}

	return planning.Interval{Start: start, End: end}, nil
}

var clockPattern = regexp.MustCompile(`^(\d{1,2})(?:[:hH](\d{2})?)?$`)

// ParseClock reads a time of day: "08:30", "8:30", "8h30", "8h" or "8".
func ParseClock(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)

	m := clockPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("invalid time %q (examples: 08:30, 8h30, 14h)", s)
	}

	hours, _ := strconv.Atoi(m[1])
	minutes := 0

	if m[2] != "" {
		minutes, _ = strconv.Atoi(m[2])
	}

	if hours > 24 || minutes > 59 || hours == 24 && minutes > 0 {
		return 0, fmt.Errorf("invalid time %q", s)
	}

	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute, nil
}

// Travel is the key travel: the journeys between the places of the
// candidates (see planning.Travel).
type Travel struct {
	// Default is the journey between two places that Journeys does not
	// list; nil means none: every pair of places of the candidates is then
	// listed.
	Default *Duration `yaml:"default"`
	// Journeys are the times between pairs of places, both ways.
	Journeys []Journey `yaml:"journeys"`
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (t *Travel) UnmarshalYAML(n *yaml.Node) error { return own(t.unmarshal(n)) }

func (t *Travel) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: travel has a default and journeys, such as [Paris, Lyon, 2h]", n.Line)
	}

	var raw struct {
		Default  *Duration `yaml:"default"`
		Journeys []Journey `yaml:"journeys"`
	}

	if err := n.Decode(&raw); err != nil {
		return err
	}

	for i, j := range raw.Journeys {
		for _, k := range raw.Journeys[:i] {
			if j.From == k.From && j.To == k.To || j.From == k.To && j.To == k.From {
				return fmt.Errorf("line %d: %s to %s is already given line %d", j.Line, j.From, j.To, k.Line)
			}
		}
	}

	*t = Travel(raw)

	return nil
}

// Journey is an element of travel.journeys: [Paris, Lyon, 2h].
type Journey struct {
	From, To string // normalised (see NormalizeName)
	Duration time.Duration
	Line     int // in the file, 0 when unknown
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (j *Journey) UnmarshalYAML(n *yaml.Node) error { return own(j.unmarshal(n)) }

func (j *Journey) unmarshal(n *yaml.Node) error {
	bad := fmt.Errorf("line %d: a journey is [from, to, time], such as [Paris, Lyon, 2h]", n.Line)

	if n.Kind != yaml.SequenceNode || len(n.Content) != 3 {
		return bad
	}

	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode {
			return bad
		}
	}

	from, to, length := NormalizeName(n.Content[0].Value), NormalizeName(n.Content[1].Value), strings.TrimSpace(n.Content[2].Value)

	switch {
	case from == "" || to == "":
		return fmt.Errorf("line %d: a journey without a place", n.Line)
	case from == to:
		return fmt.Errorf("line %d: a journey from %s to itself", n.Line, from)
	}

	if _, err := strconv.Atoi(length); err == nil {
		return fmt.Errorf("line %d: %s to %s: the time of a journey has its unit, such as 2h or 90m", n.Line, from, to)
	}

	d, err := ParseDuration(length)
	if err != nil {
		return fmt.Errorf("line %d: %s to %s: %w", n.Line, from, to, err)
	}

	*j = Journey{From: from, To: to, Duration: d, Line: n.Line}

	return nil
}

// Meeting is an element of meetings: recruiters a candidate meets at once,
// with nobody else, such as {with: [Host, Camera], duration: 1h, times: 5}
// (see planning.Request.Meeting).
type Meeting struct {
	// Name tells the meeting apart in a plan read back (see ReadPlan), and
	// nowhere else: given, it is the candidate's only meeting of that name,
	// its copies (Times) aside; normalised (see NormalizeName).
	Name     string
	With     []string // normalised (see NormalizeName)
	Choice   []int    // of each of With: 0, or the choice it is one alternative of, from 1
	Duration time.Duration
	Times    int // how many such meetings, 1 by default
	Rank     int // 1, 2...; 0 for any time
	Line     int // in the file, 0 when unknown
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (m *Meeting) UnmarshalYAML(n *yaml.Node) error { return own(m.unmarshal(n)) }

func (m *Meeting) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a meeting is {with: [recruiters], duration: 1h}, with times or a rank if needed", n.Line)
	}

	meeting := Meeting{Times: 1, Line: n.Line}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		var err error

		switch k.Value {
		case "with":
			meeting.With, meeting.Choice, err = readWith(v)
		case "duration":
			meeting.Duration, err = readMeetDuration(v)
			if err != nil {
				return fmt.Errorf("line %d: the duration of a meeting has its unit, such as 45m or 1h", v.Line)
			}
		case "times":
			meeting.Times, err = strconv.Atoi(strings.TrimSpace(v.Value))
			if err != nil || v.Kind != yaml.ScalarNode || meeting.Times < 1 {
				return fmt.Errorf("line %d: times is the number of such meetings, 1 or more", v.Line)
			}

			// Each is a meeting of its own, and a candidate holds no more:
			// a number written too large would be expanded, in memory, before
			// anything said so.
			if meeting.Times > planning.MaxInterviews {
				return fmt.Errorf("line %d: times is %d: a candidate holds %d interviews at most", v.Line, meeting.Times, planning.MaxInterviews)
			}
		case "rank":
			meeting.Rank, err = readRank(v)
			if err != nil {
				return fmt.Errorf("line %d: the rank of a meeting is 1, 2... or X for any time", v.Line)
			}
		case "name":
			if v.Kind != yaml.ScalarNode || v.ShortTag() == "!!null" || NormalizeName(v.Value) == "" {
				return fmt.Errorf("line %d: the name of a meeting tells it apart in a plan, such as jury 2", v.Line)
			}

			meeting.Name = NormalizeName(v.Value)
		default:
			return fmt.Errorf("line %d: unknown key %q in a meeting (known: duration, name, rank, times, with)", k.Line, k.Value)
		}

		if err != nil {
			return fmt.Errorf("line %d: with lists the recruiters met at once, such as [Host, Camera], or [Host, [Camera 1, Camera 2]] for one camera of two", v.Line)
		}
	}

	if len(meeting.With) == 0 {
		return fmt.Errorf("line %d: a meeting without anybody: with lists the recruiters met at once", n.Line)
	}

	*m = meeting

	return nil
}

// readChoice reads a choice written as a list within a list: the names of
// two recruiters or more, of whom the candidate meets one.
func readChoice(n *yaml.Node) ([]string, error) {
	wrong := fmt.Errorf("line %d: a recruiter, or a list of two or more of whom one is met, such as [Ada, Ben], is expected", n.Line)
	if n.Kind != yaml.SequenceNode || len(n.Content) < 2 {
		return nil, wrong
	}

	names := make([]string, 0, len(n.Content))

	for _, item := range n.Content {
		if item.Kind != yaml.ScalarNode || NormalizeName(item.Value) == "" {
			return nil, wrong
		}

		names = append(names, item.Value)
	}

	return names, nil
}

// readWith reads the recruiters of a meeting: names, and lists of names of
// whom one comes, each list being a choice numbered from 1.
func readWith(n *yaml.Node) ([]string, []int, error) {
	if n.Kind != yaml.SequenceNode {
		return nil, nil, errors.New("a list of names is expected")
	}

	var (
		names  []string
		choice []int
		k      int
	)

	for _, item := range n.Content {
		if item.Kind == yaml.ScalarNode {
			name := NormalizeName(item.Value)
			if name == "" {
				return nil, nil, errors.New("a list of names is expected")
			}

			names, choice = append(names, name), append(choice, 0)

			continue
		}

		alternatives, err := readChoice(item)
		if err != nil {
			return nil, nil, err
		}

		k++

		for _, name := range alternatives {
			names, choice = append(names, NormalizeName(name)), append(choice, k)
		}
	}

	return names, choice, nil
}

// readBool reads true or false.
func readBool(value *yaml.Node) (bool, error) {
	switch value.Value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("line %d: true or false is expected, not %q", value.Line, value.Value)
	}
}

// Choose is a group of interviews to choose among recruiters (see
// planning.Request.Choice): Count of them, each with a recruiter of Among,
// none twice, whichever suit the schedule best, and the scores the
// candidate gives them, if any (see planning.Request.Score):
//
//	choose: {count: 3, among: [Acme, Bolt, Coil, Dyna]}
//	choose: {count: 3, among: {Acme: 1, Bolt: 3, Coil: 2, Dyna: 5}}
//
// A candidate may have several, in a list.
type Choose struct {
	Count int
	Among []Alternative
	Line  int
}

// Alternative is one recruiter of a Choose, and the score the candidate
// gives them, 0 for none.
type Alternative struct {
	Recruiter string
	Score     int
}

// Chooses lists the groups of a candidate: one mapping, or a list of them.
type Chooses []Choose

// UnmarshalYAML implements yaml.Unmarshaler.
func (cs *Chooses) UnmarshalYAML(n *yaml.Node) error { return own(cs.unmarshal(n)) }

func (cs *Chooses) unmarshal(n *yaml.Node) error {
	items := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		items = n.Content
	}

	out := Chooses{}

	for _, item := range items {
		ch, err := readChoose(item)
		if err != nil {
			return err
		}

		out = append(out, ch)
	}

	*cs = out

	return nil
}

// readChoose reads one group of choose: {count: 3, among: ...}.
func readChoose(n *yaml.Node) (Choose, error) {
	ch := Choose{Count: 1, Line: n.Line}
	if n.Kind != yaml.MappingNode {
		return ch, fmt.Errorf("line %d: choose is expected as {count: 3, among: [recruiter 1, recruiter 2, ...]}", n.Line)
	}

	var among *yaml.Node

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		switch k.Value {
		case "count":
			count, err := strconv.Atoi(strings.TrimSpace(v.Value))
			if v.Kind != yaml.ScalarNode || err != nil || count < 1 {
				return ch, fmt.Errorf("line %d: choose: count is how many to choose, 1 or more", v.Line)
			}

			ch.Count = count
		case "among":
			among = v
		default:
			return ch, fmt.Errorf("line %d: choose: unknown key %q (known: among, count)", k.Line, k.Value)
		}
	}

	if among == nil {
		return ch, fmt.Errorf("line %d: choose: among is missing, the recruiters to choose from", n.Line)
	}

	alts, err := readAmong(among)
	if err != nil {
		return ch, err
	}

	ch.Among = alts

	return ch, nil
}

// readAmong reads the recruiters of a choose: a list of names, or a
// mapping of the names to their scores.
func readAmong(n *yaml.Node) ([]Alternative, error) {
	var out []Alternative

	switch n.Kind {
	case yaml.SequenceNode:
		for _, item := range n.Content {
			if item.Kind != yaml.ScalarNode || NormalizeName(item.Value) == "" {
				return nil, fmt.Errorf("line %d: choose: among lists recruiters by name", item.Line)
			}

			out = append(out, Alternative{Recruiter: item.Value})
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind != yaml.ScalarNode || NormalizeName(k.Value) == "" {
				return nil, fmt.Errorf("line %d: choose: among gives recruiters by name", k.Line)
			}

			score, err := strconv.Atoi(strings.TrimSpace(v.Value))
			if v.Kind != yaml.ScalarNode || err != nil || score < 1 || score > planning.MaxScore {
				return nil, fmt.Errorf("line %d: choose: %s: a score is a whole number, from 1, the best, to %d", v.Line, k.Value, planning.MaxScore)
			}

			out = append(out, Alternative{Recruiter: k.Value, Score: score})
		}
	default:
		return nil, fmt.Errorf("line %d: choose: among is a list of recruiters, or a mapping of them to their scores", n.Line)
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("line %d: choose: among names nobody", n.Line)
	}

	return out, nil
}

// meets returns the groups as entries of meet, for what one of a choice
// counts the same as one of choose: Count choices of each group.
func (cs Chooses) meets() Meets {
	var out Meets

	for g, ch := range cs {
		for k := range ch.Count {
			for _, a := range ch.Among {
				out = append(out, Meet{Recruiter: a.Recruiter, Choice: fmt.Sprintf("\x00choose %d.%d", g+1, k+1)}) // a key no name of the file makes
			}
		}
	}

	return out
}
