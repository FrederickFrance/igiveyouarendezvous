// Package config reads and writes the files of the igiveyouarendezvous
// command, in YAML or JSON: the problem file, which describes everything to
// plan, and the plan file, a schedule to resume from.
//
// The problem file, in YAML, every key being optional but recruiters and
// candidates:
//
//	from: 2026-11-02          # the period to plan, both days included
//	to: 2026-11-06
//	not-before: 2026-11-04    # to plan again in the middle: no new interview before
//	weekdays: [mon, tue, wed, thu, fri]   # the days of the week with interviews (the default)
//	closed: [2026-11-11]      # holidays
//	day: 08:00-17:00          # default availability of everybody, every day
//	breaks: 12:00-13:30       # no interview then; a candidate's interviews never span a break on a day
//	duration: 1h              # default interview length
//	step: 15m                 # time grid (automatic by default)
//	min-gap: 0                # between two interviews of a candidate: at least...
//	max-gap: 0                # ...and at most (0 and 0: back to back; 3d: three days; unlimited)
//	joint-groups:             # recruiters who may interview together (none by default)
//	  - [recruiter 1, recruiter 2, recruiter 3]
//	one-of:                   # choices made once for the whole schedule: one of the groups at most
//	  - [early train, late train]
//	panels:                   # recruiters who always interview together, such as a jury
//	  - [recruiter 4, recruiter 5]
//	                          # or juries by name, met by name in meet (see Panels):
//	                          #   jury 1: {members: [recruiter 4, recruiter 5], availability: 14:00-17:00, place: room A}
//	teams:                    # recruiters met as one, by name in meet, with whoever can come (see Team)
//	  team 1: {members: [recruiter 1, recruiter 2, recruiter 3], required: [recruiter 1]}
//	max-joint-size: 0         # most meetings in a joint interview, a jury counting for one (0: no limit)
//	rooms: 0                  # interviews that can be held at once (0: no limit)
//	                          # or the rooms by name, with how many people they hold, the recruiters included:
//	                          #   rooms: {Hopper: 4, Monet: {seats: 2, availability: 09:00-12:00}}
//	useful-break: 1h          # the shortest wait a recruiter can use (objective recruiter-crumbs)
//	break-spread:             # how far the recruiters' break counts may differ (none: no limit)
//	objectives: [priorities, meetings, recruiters, recruiter-half-days, interviews, recruiter-span]
//	recruiters:
//	  recruiter 1:
//	    duration: 30m
//	    availability: 09:00-11:00            # every day
//	  recruiter 2:                           # the defaults
//	  recruiter 3:
//	candidates:
//	  candidate A:
//	    meet: [recruiter 1, recruiter 2, recruiter 3]
//	    priority: 2                          # outranks any number of candidates of priority 1
//	    availability:                        # by date
//	      2026-11-03: 10:00-12:00, 14:00-16:00
//	      2026-11-05: 08:00-12:00
//	  candidate B:
//	    meet: {recruiter 1: 1, recruiter 2: X, recruiter 3: 2}   # recruiter 1, then 3; 2 any time
//	    duration: 45m                        # in place of the recruiters' durations
//	  candidate C:
//	    meet: [recruiter 1, [recruiter 2, recruiter 3]]   # recruiter 1, and one of 2 or 3
//	  a meeting:
//	    meet: [recruiter 1, recruiter 2]
//	    together: true                       # everybody at once, or not at all
//	  an episode:                            # meetings, each as given
//	    place: Lille                         # the recruiters travel (key travel)
//	    meetings:
//	      - {with: [recruiter 1, recruiter 2], duration: 1h, times: 2}
//	      - {with: [recruiter 1, recruiter 3], duration: 2h, name: shoot}   # tells it apart in a plan
//
// The same in JSON, with the same keys, is read the same way; the schemas of
// both files are in the schema directory of the module, for editors. A
// person whose availability is given by date is not available on the other
// dates. Without a period, the file plans one day, without dates. Unknown
// keys are errors, to catch typos.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// File is the problem file.
type File struct {
	// From and To are the period to plan, both included; the command may
	// give another one.
	From, To Date
	// NotBefore is the first date of new interviews, in the period, to plan
	// again in its middle: the fixed interviews of a plan may come before.
	NotBefore Date `yaml:"not-before"`
	// Weekdays are the days of the week with interviews ("mon", "tuesday"...);
	// nil means Monday to Friday.
	Weekdays []Weekday `yaml:"weekdays"`
	// Closed are dates without interviews, such as holidays.
	Closed   []Date    `yaml:"closed"`
	Day      Intervals `yaml:"day"`
	Breaks   Intervals `yaml:"breaks"`
	Duration Length    `yaml:"duration"`
	Step     Duration  `yaml:"step"`
	MinGap   Gap       `yaml:"min-gap"`
	MaxGap   Gap       `yaml:"max-gap"`
	// RecruiterMinGap is the gap of every recruiter without one of their
	// own (see Recruiter.MinGap).
	RecruiterMinGap Duration   `yaml:"recruiter-min-gap"`
	JointGroups     [][]string `yaml:"joint-groups"`
	Panels          Panels     `yaml:"panels"`
	// OneOf lists the choices made once for the whole schedule: groups of
	// recruiters of which it meets one at most (see planning.Link).
	OneOf OneOf `yaml:"one-of"`
	// Teams are recruiters met as one, by naming the team in a
	// candidate's meet, with the members the search brings along.
	Teams Named[Team] `yaml:"teams"`
	// Organisations are groups of candidates, their delegates, who share
	// the meetings of the organisation: any one of them may hold each.
	Organisations Named[Organisation] `yaml:"organisations"`
	MaxJointSize  int                 `yaml:"max-joint-size"`
	// Rooms is how many interviews can be held at once, or the rooms.
	Rooms Rooms `yaml:"rooms"`
	// Precedences order candidates against each other, as pairs of their
	// names: [a, b] asks for a to be over before b begins.
	Precedences [][]string `yaml:"precedences"`
	// Apart lists candidates no two of whom ever sit together, with a
	// recruiter who receives several at once (see planning.Problem.Apart).
	Apart       [][]string `yaml:"apart"`
	BreakSpread *int       `yaml:"break-spread"`
	// UsefulBreak is the shortest wait a recruiter can use for something else,
	// for recruiter-crumbs; nought for the default, an hour.
	UsefulBreak Duration         `yaml:"useful-break"`
	Objectives  []string         `yaml:"objectives"`
	Recruiters  Named[Recruiter] `yaml:"recruiters"`
	Candidates  Named[Candidate] `yaml:"candidates"`
	// Travel gives the journeys between the places of the candidates.
	Travel Travel `yaml:"travel"`
	// Schema is the JSON schema of the file, for editors; it is ignored.
	Schema string `yaml:"$schema"`

	doc  *yaml.Node // the text read, to write it back with its comments
	bare bool       // the text was empty (see ParseSettings)
}

// Recruiter is a recruiter of the problem file.
type Recruiter struct {
	// Duration of an interview with them; zero, not given, means the
	// duration of the file.
	Duration     Length       `yaml:"duration"`
	Availability Availability `yaml:"availability"`
	// MinGap is the shortest time between two of their interviews, nights
	// included (see planning.Recruiter.MinGap); nil means the gap of the
	// file, recruiter-min-gap.
	MinGap *Duration `yaml:"min-gap"`
	// Continuous, for a guest, forbids that they leave the visits of a day
	// and come back to a later one (see planning.Recruiter.Continuous).
	Continuous bool `yaml:"continuous"`
	// Capacity is how many candidates they receive at once, in one sitting
	// (see planning.Recruiter.Capacity); nought or one, one at a time.
	Capacity int `yaml:"capacity"`
	// MinCapacity is the fewest seats a sitting with them is held with (see
	// planning.Recruiter.MinCapacity); nought or one, any number.
	MinCapacity int `yaml:"min-capacity"`
	// MinMeetings and MaxMeetings are the fewest meetings held with them
	// that the objective recruiter-shortfall asks for, and the most the
	// schedule holds (see planning.Recruiter.MinMeetings and MaxMeetings):
	// the interviews a company wants at a job fair. Nought: none asked,
	// and no limit.
	MinMeetings int `yaml:"min-meetings"`
	MaxMeetings int `yaml:"max-meetings"`
	// MaxPerDay is the most interviews they hold in a day (see
	// planning.Recruiter.MaxPerDay); nought, no limit.
	MaxPerDay int `yaml:"max-per-day"`
	// StartsAt and EndsAt are where they are at the start and at the end
	// of their days: a place for every day, or a place by date (see
	// planning.Bases).
	StartsAt Places `yaml:"starts-at"`
	EndsAt   Places `yaml:"ends-at"`
	// Desks is how many interviews they hold at once, each at a desk of
	// its own (see planning.Recruiter.Desks); nought or one, one at a time.
	Desks int `yaml:"desks"`
	// StandIns are the recruiters who may hold their interviews on a day
	// they do not come, the first ones first (see planning.Recruiter.StandIns).
	StandIns []string `yaml:"stand-ins"`
	// Prefers is when they would rather hold interviews, written as an
	// availability is: a wish (objective preferred-hours).
	Prefers Availability `yaml:"prefers"`
}

// Candidate is a candidate of the problem file.
type Candidate struct {
	// Meet lists the recruiters to meet, one interview each (mandatory
	// without Meetings, may be empty).
	Meet Meets
	// Meetings lists the meetings with several recruiters at once, held as
	// given: a candidate may meet a recruiter in several of them.
	Meetings []Meeting
	// Choose lists the interviews to choose among recruiters, with the
	// scores the candidate gives them (see Choose).
	Choose Chooses
	// Priority ranks the candidate (objective "priorities"): one candidate
	// outranks any number of candidates of lower priority. 1 by default.
	Priority     int
	Availability Availability
	// MaxPerDay is the most interviews they have in a day (see
	// planning.Candidate.MaxPerDay); nought, no limit.
	MaxPerDay int
	// Prefers is when they would rather come, written as an availability is:
	// a wish (objective preferred-hours).
	Prefers Availability
	// Duration is the length of the interviews of the candidate, in place of
	// those of the recruiters.
	Duration Duration
	// Together makes a meeting: the candidate meets all their recruiters in
	// one single interview, whatever the joint groups, or not at all.
	Together bool
	// Place is where the candidate is met, such as the city of a shoot
	// (see Travel); normalised (see NormalizeName).
	Place string
	// Track names what the candidate comes for, such as the job: only
	// candidates of the same track sit together with a recruiter who
	// receives several at once (see planning.Candidate.Track).
	Track string
	// Seats is how many seats they take with a recruiter who receives
	// several at once: two for a couple (see planning.Candidate.Seats);
	// one when it is not given.
	Seats int
	// Required makes the candidate a constraint: the program refuses to
	// return a schedule without them, and names them instead.
	Required bool

	// missing is the line of a candidate written without meet nor
	// meetings: Parse refuses them, unless they are the delegate of an
	// organisation, whose meetings they may hold and nothing else.
	missing int
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (c *Candidate) UnmarshalYAML(n *yaml.Node) error { return own(c.unmarshal(n)) }

func (c *Candidate) unmarshal(n *yaml.Node) error {
	var raw struct {
		Meet         *Meets       `yaml:"meet"`
		Meetings     []Meeting    `yaml:"meetings"`
		Choose       Chooses      `yaml:"choose"`
		Priority     *int         `yaml:"priority"`
		Availability Availability `yaml:"availability"`
		Prefers      Availability `yaml:"prefers"`
		MaxPerDay    int          `yaml:"max-per-day"`
		Duration     Length       `yaml:"duration"`
		Together     bool         `yaml:"together"`
		Place        string       `yaml:"place"`
		Track        string       `yaml:"track"`
		Seats        *int         `yaml:"seats"`
		Required     bool         `yaml:"required"`
	}

	if err := n.Decode(&raw); err != nil {
		return err
	}

	missing := 0

	if raw.Meet == nil {
		if raw.Meetings == nil && raw.Choose == nil {
			missing = n.Line
		}

		raw.Meet = &Meets{}
	}

	switch {
	case raw.Together && len(raw.Meetings) > 0:
		return fmt.Errorf("line %d: together makes one meeting of meet: write it in meetings instead", n.Line)
	case raw.Together && len(raw.Choose) > 0:
		return fmt.Errorf("line %d: together makes one meeting of meet: no interviews to choose besides", n.Line)
	case raw.Priority != nil && *raw.Priority < 1:
		return fmt.Errorf("line %d: the priority is 1 or more", n.Line)
	case raw.Seats != nil && *raw.Seats < 1:
		return fmt.Errorf("line %d: the seats a candidate takes are 1 or more", n.Line)
	case raw.Together && slices.ContainsFunc(*raw.Meet, func(m Meet) bool { return m.Rank > 0 }):
		return fmt.Errorf("line %d: together, everybody meets at once: no ranks in meet", n.Line)
	case raw.Together && slices.ContainsFunc(*raw.Meet, func(m Meet) bool { return m.Duration > 0 && !m.Optional && m.Choice == "" }):
		return fmt.Errorf("line %d: together, everybody meets at once: no durations in meet but for a guest (optional) or one of a choice, give the candidate's duration", n.Line)
	}

	*c = Candidate{
		Meet: *raw.Meet, Meetings: raw.Meetings, Choose: raw.Choose, Availability: raw.Availability, Prefers: raw.Prefers, MaxPerDay: raw.MaxPerDay, Duration: Duration(raw.Duration),
		Together: raw.Together, Place: NormalizeName(raw.Place), Track: NormalizeName(raw.Track), Required: raw.Required,
		missing: missing,
	}
	if raw.Priority != nil {
		c.Priority = *raw.Priority
	}

	if raw.Seats != nil {
		c.Seats = *raw.Seats
	}

	return nil
}

// Named is a list of named values, in the order of the file: a mapping from
// names to values in the file.
type Named[T any] []Entry[T]

// Entry is an element of Named.
type Entry[T any] struct {
	Name  string // normalised (see NormalizeName)
	Value T
	Line  int // in the file, 0 when unknown
}

// UnmarshalYAML implements yaml.Unmarshaler. A name without value takes the
// default values.
func (nm *Named[T]) UnmarshalYAML(n *yaml.Node) error { return own(nm.unmarshal(n)) }

func (nm *Named[T]) unmarshal(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: names are expected, each followed by a colon", n.Line)
	}

	out := make(Named[T], 0, len(n.Content)/2)
	seen := map[string]int{}

	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		name := NormalizeName(key.Value)

		switch {
		case name == "":
			return fmt.Errorf("line %d: an empty name", key.Line)
		case seen[name] > 0:
			return fmt.Errorf("line %d: %q is already given line %d", key.Line, name, seen[name])
		}

		seen[name] = key.Line
		e := Entry[T]{Name: name, Line: key.Line}

		if value.ShortTag() != "!!null" {
			if err := value.Decode(&e.Value); err != nil {
				return fmt.Errorf("%s: %w", name, typeError(err))
			}
		}

		out = append(out, e)
	}

	*nm = out

	return nil
}

// problemKeys is the shape of the problem file.
var problemKeys = shape{
	"$schema": nil, "from": nil, "to": nil, "not-before": nil, "weekdays": nil, "closed": nil,
	"day": nil, "breaks": nil, "duration": nil, "step": nil, "min-gap": nil, "max-gap": nil,
	"recruiter-min-gap": nil, "joint-groups": nil, "panels": nil, "max-joint-size": nil, "objectives": nil,
	"one-of":        nil,
	"teams":         {"*": {"members": nil, "required": nil}},
	"organisations": {"*": {"members": nil, "meet": nil, "priority": nil}},
	"rooms":         {"*": {"seats": nil, "availability": nil}}, "break-spread": nil, "useful-break": nil, "precedences": nil, "apart": nil,
	"recruiters": {"*": {"duration": nil, "availability": nil, "min-gap": nil, "starts-at": nil, "ends-at": nil, "continuous": nil, "capacity": nil, "min-capacity": nil, "min-meetings": nil, "max-meetings": nil, "desks": nil, "stand-ins": nil, "prefers": nil, "max-per-day": nil}},
	"candidates": {"*": {"meet": nil, "meetings": nil, "choose": nil, "priority": nil, "availability": nil, "prefers": nil, "max-per-day": nil, "duration": nil, "together": nil, "place": nil, "track": nil, "seats": nil, "required": nil}},
	"travel":     {"default": nil, "journeys": nil},
}

// Load reads a problem file.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user names the problem file
	if err != nil {
		return nil, err
	}

	f, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return f, nil
}

// Parse reads a problem file, in YAML or JSON.
func Parse(data []byte) (*File, error) {
	doc, err := parse(data)
	if err != nil {
		return nil, err
	}

	return decode(doc)
}

func decode(doc *yaml.Node) (*File, error) {
	root := doc.Content[0]

	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: keys are expected, such as recruiters and candidates", root.Line)
	}

	for i := 0; i+1 < len(root.Content); i += 2 {
		if key := root.Content[i]; key.Value == "max-wait" {
			return nil, fmt.Errorf("line %d: max-wait is replaced by max-gap, the most time between two interviews (and min-gap, the least)", key.Line)
		}
	}

	if err := checkKeys(root, problemKeys, ""); err != nil {
		return nil, err
	}

	for _, key := range []string{"recruiters", "candidates"} {
		if value(root, key) == nil {
			return nil, fmt.Errorf("%q is missing", key)
		}
	}

	var f File
	if err := root.Decode(&f); err != nil {
		return nil, typeError(err)
	}

	// A candidate written without anything ("Alice:") is never decoded:
	// they are told the same as one written "Alice: {}", unless both are
	// the delegates of an organisation, whose meetings they hold.
	delegates := map[string]bool{}

	for _, o := range f.Organisations {
		for _, m := range o.Value.Members {
			delegates[NormalizeName(m)] = true
		}
	}

	for _, c := range f.Candidates {
		line := c.Value.missing
		if c.Value.Meet == nil && c.Value.Meetings == nil {
			line = c.Line
		}

		if line > 0 && !delegates[c.Name] {
			return nil, fmt.Errorf(`%s: line %d: "meet" is missing: the recruiters to meet (or "meetings")`, c.Name, line)
		}
	}

	f.doc = doc

	return &f, nil
}

// Dates lists, in order, the dates found in the availabilities: those of
// the people, and those of the meetings that have times of their own.
func (f *File) Dates() []string {
	people, meetings := f.datesGiven()

	dates := slices.Concat(people, meetings)
	slices.Sort(dates)

	return slices.Compact(dates)
}

// GivenByDate tells whose availabilities the file gives by date: some
// people's, and some meetings' (an entry of meet with times of its own).
// With a period that holds none of the dates, the ones are absent and the
// others are not held.
func (f *File) GivenByDate() (people, meetings bool) {
	p, m := f.datesGiven()

	return len(p) > 0, len(m) > 0
}

// datesGiven lists the dates of the availabilities of the people, and those
// of the meetings.
func (f *File) datesGiven() (people, meetings []string) {
	add := func(dates *[]string, a Availability) {
		for d := range a.Dates {
			if !slices.Contains(*dates, d) {
				*dates = append(*dates, d)
			}
		}
	}

	for _, r := range f.Recruiters {
		add(&people, r.Value.Availability)
	}

	for _, c := range f.Candidates {
		add(&people, c.Value.Availability)

		for _, m := range c.Value.Meet { // the times a meeting has of its own
			add(&meetings, m.Availability)
		}
	}

	for _, g := range f.Organisations {
		for _, m := range g.Value.Meet {
			add(&meetings, m.Availability)
		}
	}

	for _, g := range f.Panels.Named { // the sittings
		add(&meetings, g.Value.Availability)
	}

	return people, meetings
}

// Period returns the dates from from to to, both included (DateLayout):
// empty when from is, for one day without date.
func Period(from, to string) ([]string, error) {
	if from == "" {
		if to != "" {
			return nil, errors.New("the end of the period is given, not its start")
		}

		return nil, nil
	}

	start, err := ParseDate(from)
	if err != nil {
		return nil, err
	}

	end := start
	if to != "" {
		if end, err = ParseDate(to); err != nil {
			return nil, err
		}
	}

	if end < start {
		return nil, fmt.Errorf("the period ends (%s) before it starts (%s)", end, start)
	}

	// Counted before the dates are listed: a period to 9999-12-31 would
	// otherwise list millions of them, and run on past it, as the day after
	// is 10000-01-01, before it in the order of the strings.
	first, _ := time.Parse(DateLayout, start)
	last, _ := time.Parse(DateLayout, end)

	if n := int(last.Sub(first).Hours()/24) + 1; n > planning.MaxDays {
		return nil, fmt.Errorf("the period from %s to %s is %d days long: %d at most, plan it in parts", start, end, n, planning.MaxDays)
	}

	var dates []string
	for d := start; d <= end; d = DateOf(d, 1) {
		dates = append(dates, d)
	}

	return dates, nil
}

// working tells whether date (DateLayout) has interviews: a day of
// f.Weekdays (Monday to Friday by default), not closed.
func (f *File) working(date string) bool {
	return f.weekday(date) && !slices.Contains(f.Closed, Date(date))
}

// weekday tells whether date (DateLayout) is a day of f.Weekdays, Monday to
// Friday by default, closed or not.
func (f *File) weekday(date string) bool {
	d, err := time.Parse(DateLayout, date)
	if err != nil {
		return false
	}

	weekdays := f.Weekdays
	if weekdays == nil {
		weekdays = []Weekday{Weekday(time.Monday), Weekday(time.Tuesday), Weekday(time.Wednesday), Weekday(time.Thursday), Weekday(time.Friday)}
	}

	return slices.Contains(weekdays, Weekday(d.Weekday()))
}

// on returns availability a over the period of dates, as planning wants it:
// the spans of every date, shifted by the days; or false when a is not set.
// Without dates, it is the availability of one day without date.
func on(a Availability, dates []string) ([]planning.Interval, bool, error) {
	if len(dates) == 0 {
		spans, set, err := a.On("")

		return spans, set, err
	}

	if a.Dates == nil && a.Daily == nil {
		return nil, false, nil
	}

	out := []planning.Interval{}

	for d, date := range dates {
		spans, _, err := a.On(date)
		if err != nil {
			return nil, false, err
		}

		for _, iv := range spans {
			shift := time.Duration(d) * planning.DayLength
			out = append(out, planning.Interval{Start: iv.Start + shift, End: iv.End + shift})
		}
	}

	return out, true, nil
}

// wanted returns the hours somebody prefers over the period (see on): nil when
// they wrote none, or only dates out of it, which say nothing of its days.
func (a Availability) wanted(dates []string) ([]planning.Interval, error) {
	spans, set, err := on(a, dates)
	if err != nil || !set || len(spans) == 0 {
		return nil, err
	}

	return spans, nil
}

// start sets the first day of new interviews in o, and returns its date, ""
// without dates.
func (f *File) start(dates []string, o *planning.Options) (string, error) {
	if f.NotBefore == "" {
		if len(dates) == 0 {
			return "", nil
		}

		return dates[0], nil
	}

	d := slices.Index(dates, string(f.NotBefore))

	switch {
	case len(dates) == 0:
		return "", fmt.Errorf("not-before: %s needs a period to plan, from and to", f.NotBefore)
	case d < 0:
		return "", fmt.Errorf("not-before: %s is out of the period, from %s to %s", f.NotBefore, dates[0], dates[len(dates)-1])
	}

	o.NotBefore = d

	return string(f.NotBefore), nil
}

// Problem returns the problem and the options of the period from from to to
// (DateLayout, both included; to may be empty for one day). Without from,
// it plans one day without date, which needs no availability by date.
// Recruiters and candidates keep the order of the file.
func (f *File) Problem(from, to string) (*planning.Problem, planning.Options, error) {
	dates, err := Period(from, to)
	if err != nil {
		return nil, planning.Options{}, err
	}

	o := planning.Options{
		Days:         max(1, len(dates)),
		Day:          f.Day,
		Breaks:       f.Breaks,
		Duration:     time.Duration(f.Duration),
		Step:         time.Duration(f.Step),
		MinGap:       planning.Gap(f.MinGap),
		MaxGap:       planning.Gap(f.MaxGap),
		MaxJointSize: f.MaxJointSize,
		Rooms:        f.Rooms.Count,
		BreakSpread:  f.BreakSpread,
		UsefulBreak:  time.Duration(f.UsefulBreak),
	}

	for d, date := range dates {
		if !f.working(date) {
			o.Closed = append(o.Closed, d)
		}
	}

	first, err := f.start(dates, &o) // the first date of new interviews
	if err != nil {
		return nil, o, err
	}

	for _, name := range f.Objectives {
		obj, err := planning.ParseObjective(name)
		if err != nil {
			return nil, o, fmt.Errorf("objectives: %w", err)
		}

		o.Objectives = append(o.Objectives, obj)
	}

	p := &planning.Problem{}
	if p.Rooms, err = f.Rooms.rooms(dates); err != nil {
		return nil, o, err
	}

	recruiters := map[string]int{}
	candidates := map[string]int{}

	for h, e := range f.Recruiters {
		spans, set, err := on(e.Value.Availability, dates)
		if err != nil {
			return nil, o, fmt.Errorf("line %d: recruiter %s: %w", e.Line, e.Name, err)
		}

		r := planning.Recruiter{
			Name: e.Name, Duration: time.Duration(e.Value.Duration), MinGap: time.Duration(f.RecruiterMinGap),
			Continuous: e.Value.Continuous, Capacity: e.Value.Capacity, MinCapacity: e.Value.MinCapacity,
			MinMeetings: e.Value.MinMeetings, MaxMeetings: e.Value.MaxMeetings, Desks: e.Value.Desks, MaxPerDay: e.Value.MaxPerDay,
		}
		if e.Value.MinGap != nil {
			r.MinGap = time.Duration(*e.Value.MinGap)
		}

		if set {
			r.Availability = spans
		}

		if err := e.Value.setTimes(&r, dates); err != nil {
			return nil, o, fmt.Errorf("line %d: recruiter %s: %w", e.Line, e.Name, err)
		}

		recruiters[e.Name] = h
		p.Recruiters = append(p.Recruiters, r)
	}

	if err := f.standIns(p, recruiters); err != nil {
		return nil, o, err
	}

	juries, err := f.Panels.juries(recruiters, dates)
	if err != nil {
		return nil, o, err
	}

	teams, all, err := crews(f.Teams, recruiters, juries)
	if err != nil {
		return nil, o, err
	}

	p.Teams = all

	for c, e := range f.Candidates {
		spans, set, err := on(e.Value.Availability, dates)
		if err != nil {
			return nil, o, fmt.Errorf("line %d: candidate %s: %w", e.Line, e.Name, err)
		}

		cand := planning.Candidate{
			Name: e.Name, Priority: e.Value.Priority, Duration: time.Duration(e.Value.Duration),
			Together: e.Value.Together, Place: e.Value.Place, Track: e.Value.Track, Seats: e.Value.Seats, Required: e.Value.Required, MaxPerDay: e.Value.MaxPerDay,
		}
		if first != "" {
			cand.DaysLeft = f.daysLeft(e.Value, first)
		}

		if set {
			cand.Availability = spans
		}

		if cand.Prefers, err = e.Value.Prefers.wanted(dates); err != nil {
			return nil, o, fmt.Errorf("line %d: candidate %s: prefers: %w", e.Line, e.Name, err)
		}

		candidates[e.Name] = c
		p.Candidates = append(p.Candidates, cand)

		var number int // the meetings made, a team being one

		if p.Requests, number, err = meets(p, c, e, recruiters, juries, teams, dates); err != nil {
			return nil, o, err
		}

		if p.Requests, err = meetings(p.Requests, c, e, recruiters, o.Duration, number); err != nil {
			return nil, o, err
		}

		if p.Requests, err = chooses(p, p.Requests, c, e, recruiters); err != nil {
			return nil, o, err
		}
	}

	if err := f.organisations(p, candidates, recruiters, juries, teams, first, dates); err != nil {
		return nil, o, err
	}

	if p.JointGroups, err = groups("joint-groups", f.JointGroups, recruiters); err != nil {
		return nil, o, err
	}

	if p.Panels, err = groups("panels", f.Panels.Unnamed, recruiters); err != nil {
		return nil, o, err
	}

	for _, link := range f.OneOf {
		gs, err := groups("one-of", link, recruiters)
		if err != nil {
			return nil, o, err
		}

		p.Links = append(p.Links, planning.Link{Groups: gs})
	}

	if err := f.betweenCandidates(p, candidates); err != nil {
		return nil, o, err
	}

	p.Travel = f.travel()

	return p, o, nil
}

// travel converts the key travel. It checks nothing of its own: a pair of
// places that no chain of journeys links is refused by planning, which has
// followed the chains and so can tell a pair that is really missing from
// one that is merely not written down.
//
// Until v0.13 this demanded a line for every two places of the candidates,
// even where the journeys already answered: a hotel twenty minutes from the
// station and a station fifty-five from the next town said what the hotel
// to the next town costs, and the file had to repeat it. Repeating it is
// how the author of example/fr/trip.yaml came to write 72h twice.
func (f *File) travel() planning.Travel {
	var t planning.Travel

	for _, j := range f.Travel.Journeys {
		t.Journeys = append(t.Journeys, planning.Journey{From: j.From, To: j.To, Duration: j.Duration})
	}

	if f.Travel.Default != nil {
		d := time.Duration(*f.Travel.Default)
		t.Default = &d
	}

	return t
}

// setTimes gives out, over the period of dates, the hours the recruiter
// prefers, and where they start and end their days (see planning.Bases), when
// the file names a place.
func (r Recruiter) setTimes(out *planning.Recruiter, dates []string) (err error) {
	if out.Prefers, err = r.Prefers.wanted(dates); err != nil {
		return fmt.Errorf("prefers: %w", err)
	}

	starts, err := r.StartsAt.byDay(dates)
	if err != nil {
		return fmt.Errorf("starts-at: %w", err)
	}

	ends, err := r.EndsAt.byDay(dates)
	if err != nil {
		return fmt.Errorf("ends-at: %w", err)
	}

	if starts != nil || ends != nil {
		out.Bases = &planning.Bases{StartsAt: starts, EndsAt: ends}
	}

	return nil
}

// PlacesWithoutJourney lists the places somebody is at (see visited) that
// no journey of travel names, when it lists some and has a default: the
// default then applies to them, which may hide a typo.
func (f *File) PlacesWithoutJourney() []string {
	if len(f.Travel.Journeys) == 0 || f.Travel.Default == nil {
		return nil
	}

	var out []string

	for _, place := range f.visited() {
		if !slices.ContainsFunc(f.Travel.Journeys, func(j Journey) bool { return j.From == place || j.To == place }) {
			out = append(out, place)
		}
	}

	return out
}

// visited lists the places somebody is at, each once: where the
// candidates are met (see met), then where the recruiters start and end
// their days.
func (f *File) visited() []string {
	out := f.met()

	for _, e := range f.Recruiters {
		for _, place := range slices.Concat(e.Value.StartsAt.named(), e.Value.EndsAt.named()) {
			if !slices.Contains(out, place) {
				out = append(out, place)
			}
		}
	}

	return out
}

// met lists the places the candidates are met at, each once: their own,
// those of the alternatives of their choices and those of the panels.
func (f *File) met() []string {
	var out []string

	add := func(place string) {
		if place = NormalizeName(place); place != "" && !slices.Contains(out, place) {
			out = append(out, place)
		}
	}

	for _, e := range f.Candidates {
		add(e.Value.Place)

		for _, m := range e.Value.Meet {
			add(m.Place)
		}
	}

	for _, e := range f.Panels.Named {
		add(e.Value.Place)
	}

	return out
}

// WithoutAvailability lists the people, recruiters then candidates, who
// have no availability when most of the others have one: they are
// available whenever the day (key day) allows, which may then be an
// oversight. It is nil when they are as many as those with one, or more: the
// day is then the rule, on purpose. A meeting (together: true) is not a
// person: it is left out. So is a recruiter whose every meeting gives its
// own times (an entry of meet with an availability): a train whose steps
// each say their hour has hours enough.
func (f *File) WithoutAvailability() []string {
	var without []string

	given := 0
	timed := f.timedByTheirMeetings()

	for _, e := range f.Recruiters {
		switch {
		case e.Value.Availability.IsSet():
			given++
		case !timed[e.Name]:
			without = append(without, e.Name)
		}
	}

	for _, e := range f.Candidates {
		switch {
		case e.Value.Availability.IsSet():
			given++
		case !e.Value.Together && !f.timedByTheirEntries(e):
			without = append(without, e.Name)
		}
	}

	if len(without) >= given {
		return nil
	}

	return without
}

// timedByTheirEntries tells whether every meeting of candidate e gives its
// own times: entries of meet, each with an availability, and nothing else —
// neither meetings nor choose, nor an organisation whose meetings they may
// hold, which are held at any time the people allow.
func (f *File) timedByTheirEntries(e Entry[Candidate]) bool {
	c := e.Value
	if len(c.Meet) == 0 || len(c.Meetings) > 0 || len(c.Choose.meets()) > 0 ||
		slices.ContainsFunc(c.Meet, func(m Meet) bool { return !m.Availability.IsSet() }) {
		return false
	}

	return !slices.ContainsFunc(f.Organisations, func(g Entry[Organisation]) bool {
		return slices.ContainsFunc(g.Value.Members, func(name string) bool { return NormalizeName(name) == e.Name })
	})
}

// timedByTheirMeetings tells the recruiters whose every meeting gives its
// own times: named in an entry of meet with an availability, and nowhere
// without one — not in another entry of meet, in meetings or in choose,
// nor as a member of a team or of a panel, which are met at any time the
// people allow.
func (f *File) timedByTheirMeetings() map[string]bool {
	timed, free := map[string]bool{}, map[string]bool{}

	entries := func(meet Meets) {
		for _, m := range meet {
			if name := NormalizeName(m.Recruiter); m.Availability.IsSet() {
				timed[name] = true
			} else {
				free[name] = true
			}
		}
	}

	for _, c := range f.Candidates {
		entries(c.Value.Meet)
		entries(c.Value.Choose.meets())

		for _, m := range c.Value.Meetings {
			for _, name := range m.With {
				free[NormalizeName(name)] = true
			}
		}
	}

	for _, g := range f.Organisations {
		entries(g.Value.Meet)
	}

	for _, t := range f.Teams {
		for _, name := range t.Value.Members {
			free[NormalizeName(name)] = true
		}
	}

	for _, members := range f.Panels.Unnamed {
		for _, name := range members {
			free[NormalizeName(name)] = true
		}
	}

	for _, e := range f.Panels.Named {
		for _, name := range e.Value.Members {
			free[NormalizeName(name)] = true
		}
	}

	for name := range free {
		delete(timed, name)
	}

	return timed
}

// meets adds the requests of meet of candidate c (entry e) to those of p and
// returns them, with the number of meetings it made: the teams, met as one,
// numbered from 1 (see crew.requests); the panels by name; and the
// recruiters, each once.
func meets(p *planning.Problem, c int, e Entry[Candidate], recruiters map[string]int, juries map[string]jury,
	teams map[string]crew, dates []string,
) ([]planning.Request, int, error) {
	requests, number, _, err := meetsOf(p, c, "candidate "+e.Name, e.Line, e.Value.Meet, recruiters, juries, teams, dates)

	return requests, number, err
}

// meetsOf is meets for the list meet of who, written at line, on behalf of
// candidate c: a candidate, or an organisation whose meetings are copied to
// each of its delegates. It also returns, for each request it adds, the
// entry of meet it comes from. The times an entry gives itself are those
// of its request, over the period of dates (see on).
func meetsOf(p *planning.Problem, c int, who string, line int, meet Meets, recruiters map[string]int, juries map[string]jury,
	teams map[string]crew, dates []string,
) ([]planning.Request, int, []int, error) {
	requests := p.Requests
	met := map[int]bool{}
	choices := map[string]int{} // the number of each choice, from 1
	number := 0

	var entry []int

	from := func(j int) {
		for len(entry) < len(requests)-len(p.Requests) {
			entry = append(entry, j)
		}
	}

	for j, m := range meet {
		if k, ok := teams[NormalizeName(m.Recruiter)]; ok {
			number++

			reqs, err := k.requests(c, number, m)
			if err != nil {
				return nil, 0, nil, fmt.Errorf("line %d: %s: %w", line, who, err)
			}

			requests = append(requests, reqs...)
			from(j)

			continue
		}

		if jury, ok := juries[NormalizeName(m.Recruiter)]; ok {
			req, err := jury.request(c, m, choices)
			if err != nil {
				return nil, 0, nil, fmt.Errorf("line %d: %s: %w", line, who, err)
			}

			requests = append(requests, req)
			from(j)

			continue
		}

		h, ok := recruiters[NormalizeName(m.Recruiter)]

		switch {
		case !ok:
			return nil, 0, nil, fmt.Errorf("line %d: %s: %q is not a recruiter of the file", line, who, m.Recruiter)
		case met[h]:
			return nil, 0, nil, fmt.Errorf("line %d: %s: %s is given twice", line, who, p.Recruiters[h].Name)
		}

		met[h] = true
		req := planning.Request{
			Candidate: c, Recruiter: h, Rank: m.Rank, Duration: m.Duration, Optional: m.Optional, Place: m.Place,
		}

		req.Choice = choiceNumber(choices, m.Choice)

		spans, set, err := on(m.Availability, dates)
		if err != nil {
			return nil, 0, nil, fmt.Errorf("line %d: %s: %s: %w", line, who, p.Recruiters[h].Name, err)
		}

		if set { // given, and kept given when no time of it is in the period
			req.Availability = spans
		}

		requests = append(requests, req)
		from(j)
	}

	// The copies of an organisation's meetings come after the delegate's
	// own: numbered from 1 too, a choice or a meeting with a team would be
	// one with the delegate's own of that number. A candidate's own come
	// first, after nothing.
	choice, meeting := 0, 0

	for i := range p.Requests {
		if r := &p.Requests[i]; r.Candidate == c {
			meeting = max(meeting, r.Meeting)
			if r.Meeting == 0 {
				choice = max(choice, r.Choice)
			}
		}
	}

	for i := len(p.Requests); i < len(requests); i++ {
		switch r := &requests[i]; {
		case r.Meeting > 0:
			r.Meeting += meeting
		case r.Choice > 0:
			r.Choice += choice
		}
	}

	return requests, number, entry, nil
}

// chooses adds the requests of the groups of choose of candidate c (entry
// e) to requests and returns them: Count choices of each group, numbered
// after those of meet, each among the recruiters of the group, with their
// scores. Several groups may share recruiters; a recruiter met in any case,
// alone or in a jury of meet, is not one to choose too. The members of a
// team of meet are not met in any case, but by one of them: they may be.
func chooses(p *planning.Problem, requests []planning.Request, c int, e Entry[Candidate], recruiters map[string]int) ([]planning.Request, error) {
	choice := 0
	inMeet := map[int]bool{}

	for i := range requests {
		if r := &requests[i]; r.Candidate == c && r.Meeting == 0 {
			choice = max(choice, r.Choice)
			inMeet[r.Recruiter] = true

			for _, h := range r.With { // a member of a jury of meet, met in any case too
				inMeet[h] = true
			}
		}
	}

	for _, g := range e.Value.Choose {
		seen := map[int]bool{}

		var alts []planning.Request

		for _, a := range g.Among {
			h, ok := recruiters[NormalizeName(a.Recruiter)]

			switch {
			case !ok:
				return nil, fmt.Errorf("line %d: candidate %s: %q is not a recruiter of the file: choose is among recruiters", g.Line, e.Name, a.Recruiter)
			case inMeet[h]:
				return nil, fmt.Errorf("line %d: candidate %s: %s is in meet and in choose: one to meet in any case, or one to choose", g.Line, e.Name, p.Recruiters[h].Name)
			case seen[h]:
				return nil, fmt.Errorf("line %d: candidate %s: %s is given twice in one choose", g.Line, e.Name, p.Recruiters[h].Name)
			}

			seen[h] = true
			alts = append(alts, planning.Request{Candidate: c, Recruiter: h, Score: a.Score})
		}

		if g.Count > len(alts) {
			return nil, fmt.Errorf("line %d: candidate %s: choose %d among %d", g.Line, e.Name, g.Count, len(alts))
		}

		for range g.Count {
			choice++

			for i := range alts {
				req := alts[i]
				req.Choice = choice
				requests = append(requests, req)
			}
		}
	}

	return requests, nil
}

// meetings adds the meetings of candidate c (entry e) to requests, numbered
// after number, those already made (the teams of meet): each lasts its own
// duration, or else the candidate's, or else the default of the file,
// never a recruiter's, since they are several at once.
func meetings(requests []planning.Request, c int, e Entry[Candidate], recruiters map[string]int, duration time.Duration, number int) ([]planning.Request, error) {
	named := map[string]int{} // the line of each name given

	for _, m := range e.Value.Meetings {
		if line, seen := named[m.Name]; seen && m.Name != "" {
			return nil, fmt.Errorf("line %d: candidate %s: the meeting of line %d is named %q too: a name tells one meeting apart", m.Line, e.Name, line, m.Name)
		}

		named[m.Name] = m.Line

		length := cmp.Or(m.Duration, time.Duration(e.Value.Duration), duration, planning.DefaultDuration)

		hs := make([]int, 0, len(m.With))

		for _, name := range m.With {
			h, ok := recruiters[name]

			switch {
			case !ok:
				return nil, fmt.Errorf("line %d: candidate %s: %q is not a recruiter of the file", m.Line, e.Name, name)
			case slices.Contains(hs, h):
				return nil, fmt.Errorf("line %d: candidate %s: %s is given twice in one meeting", m.Line, e.Name, name)
			}

			hs = append(hs, h)
		}

		for range m.Times {
			number++

			for i, h := range hs {
				requests = append(requests, planning.Request{
					Candidate: c, Recruiter: h, Rank: m.Rank, Duration: length, Meeting: number, Choice: m.Choice[i], MeetingName: m.Name,
				})
			}
		}
	}

	return requests, nil
}

// groups converts groups of recruiters' names (the key named key) to
// indexes.
func groups(key string, names [][]string, recruiters map[string]int) ([][]int, error) {
	var out [][]int

	for _, group := range names {
		indexes := make([]int, 0, len(group))

		for _, name := range group {
			h, ok := recruiters[NormalizeName(name)]
			if !ok {
				return nil, fmt.Errorf("%s: %q is not a recruiter of the file", key, name)
			}

			indexes = append(indexes, h)
		}

		out = append(out, indexes)
	}

	return out, nil
}

// daysLeft counts the working dates of the file, from date on, on which
// candidate c and all the recruiters they need are available, those of
// meet and those of their meetings, one of each choice being enough and a
// guest not being needed (for the objective "urgency"); 0 when none of them
// has an availability by date. A meeting that has times of its own (an
// entry of meet with an availability) is there on the dates of those times
// only: the candidate who meets somebody on one date is the one who can
// only come on that date. A choice one of whose alternatives is there every
// day limits nobody. It does not check that they are free at the same time.
func (f *File) daysLeft(c Candidate, date string) int {
	return f.daysLeftOf([]Availability{c.Availability}, c.Meet, c.Choose, c.Meetings, date)
}

// daysLeftOf is daysLeft for whoever of people, any one of whom will do (the
// delegates of an organisation), meeting the recruiters of meet and of
// meetings, and as many of those of each choose as it asks for.
func (f *File) daysLeftOf(people []Availability, meet Meets, choose Chooses, meetings []Meeting, date string) int {
	// Each group is somebody to have: the candidate (one of the people), a
	// recruiter, or the recruiters of one choice, any of whom will do. One
	// of them is there on a date when all its availabilities give some
	// time: the recruiter's, and the times of the meeting when it has some.
	groups := [][]one{{}}
	needs := map[int]int{} // how many of a group are needed, when it is more than one
	for _, a := range people {
		groups[0] = append(groups[0], one{a})
	}

	choice := map[string]int{} // the group of each choice, by its key

	add := func(name, key string, own Availability) {
		as := f.whomIs(name)
		if len(as) == 0 {
			return
		}

		if own.IsSet() { // a recruiter: neither a panel nor a team has times of the entry
			as[0] = append(as[0], own)
		}

		if k, ok := choice[key]; ok && key != "" {
			groups[k] = append(groups[k], as...)

			return
		}

		if key != "" {
			choice[key] = len(groups)
		}

		groups = append(groups, as)
	}

	for _, m := range meet {
		key := ""
		if m.Choice != "" {
			key = "meet " + m.Choice
		}

		if !m.Optional { // a guest comes if they can: the candidate is complete without
			add(m.Recruiter, key, m.Availability)
		}
	}

	for k, c := range choose {
		for _, a := range c.Among {
			add(a.Recruiter, fmt.Sprintf("choose %d", k), Availability{})
		}

		if g, ok := choice[fmt.Sprintf("choose %d", k)]; ok {
			needs[g] = c.Count
		}
	}

	for k, m := range meetings {
		for j, name := range m.With {
			key := ""
			if m.Choice[j] > 0 {
				key = fmt.Sprintf("meeting %d choice %d", k, m.Choice[j])
			}

			add(name, key, Availability{})
		}
	}

	// Those of a group for whom f holds, and whether they are enough.
	enough := func(g int, f func(one) bool) bool {
		n := 0

		for _, a := range groups[g] {
			if f(a) {
				n++
			}
		}

		return n >= max(1, needs[g])
	}

	// A group limits the candidate when those of it who are there every day
	// are not enough: the dates of the file are then all the dates there
	// are to count. Without such a group, the candidate may come on a day
	// the file does not write, and has no last day.
	everyDay := func(a one) bool {
		return !slices.ContainsFunc(a, func(a Availability) bool { return a.Dates != nil || !f.available(a, date) })
	}

	limited := false
	for g := range groups {
		limited = limited || !enough(g, everyDay)
	}

	if date == "" || !limited {
		return 0
	}

	days := 0

	for _, d := range f.Dates() {
		there := func(a one) bool {
			return !slices.ContainsFunc(a, func(a Availability) bool { return !f.available(a, d) })
		}

		all := d >= date && f.working(d)
		for g := range groups {
			all = all && enough(g, there)
		}

		if all {
			days++
		}
	}

	return days
}

// one is somebody, or some people at once, and the availabilities that must
// all give some time for a meeting with them.
type one []Availability

// whomIs returns whom a name of meet is, and any one of whom will do: a
// recruiter; a panel, all its members and its sittings at once; a team, the
// members it cannot do without, or any one of the members of a team that
// needs none in particular.
func (f *File) whomIs(name string) []one {
	name = NormalizeName(name)

	of := func(names []string) one {
		var a one

		for _, member := range names {
			for _, e := range f.Recruiters {
				if e.Name == NormalizeName(member) {
					a = append(a, e.Value.Availability)
				}
			}
		}

		return a
	}

	for _, e := range f.Panels.Named {
		if e.Name == name {
			return []one{append(of(e.Value.Members), e.Value.Availability)}
		}
	}

	for _, e := range f.Teams {
		switch required := e.Value.Required; {
		case e.Name != name:
		case required == nil:
			return []one{of(e.Value.Members)}
		case len(*required) > 0:
			return []one{of(*required)}
		default:
			var each []one
			for _, member := range e.Value.Members {
				each = append(each, of([]string{member}))
			}

			return each
		}
	}

	if a := of([]string{name}); len(a) > 0 {
		return []one{a}
	}

	return nil
}

// available tells whether a gives some time on date.
func (f *File) available(a Availability, date string) bool {
	spans, set, _ := a.On(date) // date is given
	if !set {
		spans = f.Day
	}

	return spans == nil || len(spans) > 0 // nil: the default day of planning
}

// Next returns the problem file of what is left, after schedule s of problem
// p (from f.Problem): the candidates who met all the recruiters they need
// are gone, whether their guests came or not, the others stay, and the
// period, planned, is removed (from, to, not-before), for the next one to
// be chosen. The rest is kept as it is, comments included in YAML.
func (f *File) Next(p *planning.Problem, s *planning.Schedule) (*File, error) {
	if f.doc == nil {
		return nil, errors.New("config: Next needs a file read by Load or Parse")
	}

	// Who is still to plan: the candidates with a request left to hold
	// (planning.Schedule.Remaining), which a guest who missed an interview
	// that took place is not. A candidate is kept or dropped whole, the file
	// having no way to say half of one, so one who holds something is gone:
	// it only matters for a candidate who needs nothing, made of optional
	// meetings, and got some of them.
	//
	// Only their own requests count: a meeting held for their organisation
	// (planning.Request.Shared) is the organisation's, which is kept with
	// what it has left to hold (see restOrganisations).
	left := map[string]bool{}
	rest := s.Remaining(p).Requests
	unheld := unscheduledOf(s)

	for i := range rest {
		if req := &rest[i]; req.Shared == 0 {
			left[p.Candidates[req.Candidate].Name] = true
		}
	}

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Shared == 0 && !unheld[r] {
			delete(left, p.Candidates[req.Candidate].Name)
		}
	}

	doc := clone(f.doc)
	root := doc.Content[0]

	// The delegates of an organisation with meetings left stay, to hold
	// them, without their own meetings when they have none left.
	delegates := f.restOrganisations(root, p, s)
	bare := map[string]bool{}

	for _, name := range delegates {
		if !left[name] {
			left[name], bare[name] = true, true
		}
	}

	restPrecedences(root, func(name string) bool { return left[name] && !bare[name] })
	restApart(root, func(name string) bool { return left[name] && !bare[name] })

	var keys []*yaml.Node

	for i := 0; i+1 < len(root.Content); i += 2 {
		if key := root.Content[i].Value; key != "from" && key != "to" && key != "not-before" {
			keys = append(keys, root.Content[i], root.Content[i+1])
		}
	}

	root.Content = keys

	if cands := value(root, "candidates"); cands != nil {
		var kept []*yaml.Node

		for i := 0; i+1 < len(cands.Content); i += 2 {
			key, cand := cands.Content[i], cands.Content[i+1]

			name := NormalizeName(key.Value)
			if !left[name] {
				continue // served, or nothing to do
			}

			if bare[name] { // a delegate, and nothing more
				dropKeys(cand, "meet", "meetings", "choose")
			}

			kept = append(kept, key, cand) // all or nothing: their meetings are all left
		}

		cands.Content = kept

		if len(kept) == 0 { // "candidates: {}", with the comment of the key after it: yaml would put {} on the next line, unreadable
			cands.Style |= yaml.FlowStyle

			for i := 0; i+1 < len(root.Content); i += 2 {
				if key := root.Content[i]; key.Value == "candidates" && key.LineComment != "" {
					cands.LineComment, key.LineComment = key.LineComment, ""
				}
			}
		}
	}

	return decode(doc)
}

// unscheduledOf returns the requests schedule s leaves unscheduled, as a
// set: looked up once per request, a list would make the file of what is
// left quadratic in the requests.
func unscheduledOf(s *planning.Schedule) map[int]bool {
	out := make(map[int]bool, len(s.Unscheduled))
	for _, r := range s.Unscheduled {
		out[r] = true
	}

	return out
}

// dropKeys takes the keys out of mapping m, with their values.
func dropKeys(m *yaml.Node, keys ...string) {
	if m.Kind != yaml.MappingNode {
		return
	}

	var fields []*yaml.Node

	for j := 0; j+1 < len(m.Content); j += 2 {
		if !slices.Contains(keys, m.Content[j].Value) {
			fields = append(fields, m.Content[j], m.Content[j+1])
		}
	}

	m.Content = fields
}

// restOrganisations takes out of root, the document of the next period,
// the meetings of the organisations that schedule s of problem p held: an
// organisation that held them all goes, and the others keep those left to
// hold. It returns the delegates of the organisations that stay, by name.
//
// The shared meetings are numbered as organisations numbers them: one per
// entry of meet, the alternatives of a choice making one, organisation
// after organisation.
func (f *File) restOrganisations(root *yaml.Node, p *planning.Problem, s *planning.Schedule) []string {
	held := map[int]bool{}
	unheld := unscheduledOf(s)

	for r := range p.Requests {
		if req := &p.Requests[r]; req.Shared > 0 && !unheld[r] {
			held[req.Shared] = true
		}
	}

	orgs := value(root, "organisations")
	if orgs == nil || orgs.Kind != yaml.MappingNode {
		return nil
	}

	var (
		delegates []string
		kept      []*yaml.Node
	)

	shared := 0

	for k := 0; 2*k+1 < len(orgs.Content) && k < len(f.Organisations); k++ {
		key, org := orgs.Content[2*k], orgs.Content[2*k+1]
		entries := f.Organisations[k].Value.Meet

		// The number of the shared meeting of each entry.
		number := make([]int, len(entries))
		seen := map[string]int{}

		for j, m := range entries {
			name := "#" + strconv.Itoa(j)
			if m.Choice != "" {
				name = "choice " + m.Choice
			}

			if seen[name] == 0 {
				shared++
				seen[name] = shared
			}

			number[j] = seen[name]
		}

		meet := value(org, "meet")
		if meet == nil || !slices.ContainsFunc(number, func(n int) bool { return !held[n] }) {
			continue // all held: the organisation goes
		}

		dropHeldEntries(meet, number, held)

		for _, name := range f.Organisations[k].Value.Members {
			delegates = append(delegates, NormalizeName(name))
		}

		kept = append(kept, key, org)
	}

	orgs.Content = kept
	if len(kept) == 0 {
		orgs.Style |= yaml.FlowStyle
	}

	return delegates
}

// dropHeldEntries takes out of meet, a list or a mapping as Meets reads it,
// the items whose shared meeting, number[entry], is held.
func dropHeldEntries(meet *yaml.Node, number []int, held map[int]bool) {
	var items []*yaml.Node

	entry := 0

	switch meet.Kind {
	case yaml.SequenceNode:
		for _, item := range meet.Content {
			n := 1
			if item.Kind == yaml.SequenceNode {
				n = len(item.Content)
			}

			if entry < len(number) && !held[number[entry]] {
				items = append(items, item)
			}

			entry += n
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(meet.Content); i += 2 {
			if entry < len(number) && !held[number[entry]] {
				items = append(items, meet.Content[i], meet.Content[i+1])
			}

			entry++
		}
	default:
		return
	}

	meet.Content = items
}

// restPrecedences takes out of root the precedences that name a candidate
// for whom staying says false: served, the order is kept or past keeping.
func restPrecedences(root *yaml.Node, staying func(string) bool) {
	pairs := value(root, "precedences")
	if pairs == nil || pairs.Kind != yaml.SequenceNode {
		return
	}

	var kept []*yaml.Node

	for _, pair := range pairs.Content {
		if pair.Kind == yaml.SequenceNode && !slices.ContainsFunc(pair.Content, func(n *yaml.Node) bool {
			return !staying(NormalizeName(n.Value))
		}) {
			kept = append(kept, pair)
		}
	}

	pairs.Content = kept
	if len(kept) == 0 {
		pairs.Style |= yaml.FlowStyle
	}
}

// restApart takes out of the groups of the key apart the candidates for whom
// staying says false, and the groups of nobody else to keep apart.
func restApart(root *yaml.Node, staying func(string) bool) {
	groups := value(root, "apart")
	if groups == nil || groups.Kind != yaml.SequenceNode {
		return
	}

	var kept []*yaml.Node

	for _, group := range groups.Content {
		if group.Kind != yaml.SequenceNode {
			continue
		}

		group.Content = slices.DeleteFunc(group.Content, func(n *yaml.Node) bool { return !staying(NormalizeName(n.Value)) })
		if len(group.Content) > 1 {
			kept = append(kept, group)
		}
	}

	groups.Content = kept
	if len(kept) == 0 {
		groups.Style |= yaml.FlowStyle
	}
}

// Write writes the file in format fm; in YAML, the comments of the file read
// are kept.
func (f *File) Write(w io.Writer, fm Format) error {
	if f.doc == nil {
		return errors.New("config: Write needs a file read by Load or Parse")
	}

	return write(w, f.doc, fm)
}

// ownError is an error of an UnmarshalYAML of this package, which names its
// line itself. yaml puts the line of the node in front of such an error, so
// that a mistake nested in two names reads "line 4: Alice: line 4: line 4:
// ..."; typeError takes it back as it was written.
type ownError struct{ error }

// own marks err as an error of this package (see ownError). The errors yaml
// returns for the nodes below, already one by one, are left as they are.
func own(err error) error {
	if err == nil {
		return nil
	}

	if _, ok := errors.AsType[*yaml.LoadErrors](err); ok {
		return err
	}

	if _, ok := errors.AsType[ownError](err); ok {
		return err
	}

	return ownError{err}
}

// typeError shortens the errors of yaml to their lines, such as
// "line 3: cannot construct !!str `maybe` into bool", and gives the errors
// of this package as they were written (see ownError).
func typeError(err error) error {
	errs, ok := errors.AsType[*yaml.LoadErrors](err)
	if !ok {
		return err
	}

	messages := make([]string, 0, len(errs.Errors))

	for _, e := range errs.Errors {
		if mine, ok := errors.AsType[ownError](e); ok {
			messages = append(messages, mine.Error())
		} else {
			messages = append(messages, fmt.Sprintf("line %d: %s", e.Mark.Line, e.Message))
		}
	}

	return errors.New(strings.Join(messages, "; "))
}

// value returns the value of key in mapping m, or nil.
func value(m *yaml.Node, key string) *yaml.Node {
	if m.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}

// clone copies a node tree.
func clone(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}

	c := *n
	c.Content = make([]*yaml.Node, len(n.Content))

	for i, item := range n.Content {
		c.Content[i] = clone(item)
	}

	c.Alias = clone(n.Alias)

	return &c
}

// betweenCandidates converts the keys that name candidates together: their
// order, and those who never sit at one table.
func (f *File) betweenCandidates(p *planning.Problem, candidates map[string]int) (err error) {
	if p.Precedences, err = precedences(f.Precedences, candidates); err != nil {
		return err
	}

	p.Apart, err = apart(f.Apart, candidates)

	return err
}

// apart converts the key apart: groups of two candidates or more, by their
// names.
func apart(names [][]string, candidates map[string]int) ([][]int, error) {
	var out [][]int

	for _, group := range names {
		if len(group) < 2 {
			return nil, fmt.Errorf("apart: %q: a group is two candidates or more, who never sit together", group)
		}

		indexes := make([]int, 0, len(group))

		for _, name := range group {
			c, ok := candidates[NormalizeName(name)]
			if !ok {
				return nil, fmt.Errorf("apart: %q is not a candidate of the file", name)
			}

			indexes = append(indexes, c)
		}

		out = append(out, indexes)
	}

	return out, nil
}

// precedences converts the key precedences: pairs of candidate names. A
// pair is two names and not more, since a chain of three written as one
// line would hide which of the two orders it asks for.
func precedences(pairs [][]string, candidates map[string]int) ([]planning.Precedence, error) {
	var out []planning.Precedence

	for _, pair := range pairs {
		if len(pair) != 2 {
			return nil, fmt.Errorf("precedences: %q: a precedence is two candidates, the first before the second", pair)
		}

		var both [2]int

		for i, name := range pair {
			c, ok := candidates[NormalizeName(name)]
			if !ok {
				return nil, fmt.Errorf("precedences: %q is not a candidate of the file", name)
			}

			both[i] = c
		}

		out = append(out, planning.Precedence{Before: both[0], After: both[1]})
	}

	return out, nil
}
