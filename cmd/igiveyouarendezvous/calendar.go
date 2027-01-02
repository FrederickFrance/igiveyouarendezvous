package main

import (
	"bufio"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// This file writes the calendars of -ics: the appointments as the calendar
// programs read them (iCalendar, RFC 5545). The one of a person holds their
// own appointments and nothing of the others: it may be sent to them.

// icsOptions is what the flags of the calendars ask for.
type icsOptions struct {
	path string // a directory, or a file for everybody; "" for none
}

// single tells that everybody's appointments go in one file.
func (o icsOptions) single() bool { return strings.EqualFold(filepath.Ext(o.path), ".ics") }

// dated refuses the calendars of a day without date: a calendar has no
// place for it.
func (o icsOptions) dated(pe period) error {
	if o.path != "" && len(pe.dates) == 0 {
		return errors.New("-ics: a calendar needs dates: give the day with -date, or from and to in the file")
	}

	return nil
}

// makeFolder makes the directory of the calendars, and returns the names of
// those it holds already.
func makeFolder(path string) ([]string, error) {
	if err := os.MkdirAll(path, 0o755); err != nil { //nolint:gosec,mnd // to be sent, not hidden
		return nil, err
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, e := range entries {
		if strings.EqualFold(filepath.Ext(e.Name()), ".ics") {
			out = append(out, e.Name())
		}
	}

	return out, nil
}

// event is an appointment of a calendar. Those a recruiter holds at the same
// time, a sitting, are one event with everybody's names.
type event struct {
	id         string // the same from one schedule to the next
	start, end string
	names      []string
	place      string
	desk       int // from 1, 0 for a recruiter who has none
}

// writeCalendars writes the files of -ics.
func (o *options) writeCalendars(p *planning.Problem, s *planning.Schedule, pe period, stderr io.Writer) error {
	now := time.Now()

	if o.ics.single() {
		return o.files.write(o.ics.path, func(w io.Writer) error {
			return writeCalendar(w, eventsOf(p, s, pe, view{recruiter: -1, candidate: -1}), now)
		})
	}

	var before []string

	if o.files.folder != nil {
		var err error
		if before, err = o.files.folder(o.ics.path); err != nil {
			return err
		}
	}

	taken := map[string]bool{}

	for _, v := range viewsOf(p) {
		events := eventsOf(p, s, pe, v)
		if len(events) == 0 { // nothing to send
			continue
		}

		if err := o.files.write(filepath.Join(o.ics.path, fileOf(v.name, taken)), func(w io.Writer) error {
			return writeCalendar(w, events, now)
		}); err != nil {
			return err
		}
	}

	// Somebody who has no appointment any more has no new file, and the old
	// one is not to be sent.
	before = slices.DeleteFunc(before, func(file string) bool { return taken[strings.ToLower(file)] })
	if len(before) > 0 {
		fmt.Fprintf(stderr, "warning: %s holds calendars this schedule did not write, of another one: %s\n", o.ics.path, abbreviate(before))
	}

	return nil
}

// eventsOf lists the appointments of v, in the order of time. An appointment
// keeps its id when it moves, so that a calendar that takes the file again
// moves it too: the id is who meets whom, not when.
func eventsOf(p *planning.Problem, s *planning.Schedule, pe period, v view) []event {
	var out []event

	of := map[string]int{}    // the event of a sitting, by its times
	times := map[string]int{} // how many of the same people there were before

	ivs := slices.Clone(s.Interviews)
	slices.SortStableFunc(ivs, func(a, b planning.Interview) int { return cmp.Compare(a.Start, b.Start) })

	for _, iv := range ivs {
		if !v.of(iv) {
			continue
		}

		whom := make([]string, 0, len(iv.Recruiters))

		for _, h := range iv.Recruiters {
			if h != v.recruiter {
				whom = append(whom, p.Recruiters[h].Name)
			}
		}

		names := whom
		if iv.Candidate != v.candidate {
			names = append([]string{p.Candidates[iv.Candidate].Name}, whom...)
		}

		e := event{
			start: moment(pe, iv.Start), end: moment(pe, iv.End),
			names: names, place: whereIs(p, iv), desk: iv.Desk,
		}

		sitting := v.recruiter >= 0 && iv.Candidate != v.candidate && p.Recruiters[v.recruiter].Capacity > 1
		if sitting {
			key := e.start + e.end + e.place
			if i, sits := of[key]; sits {
				for _, name := range names {
					if !slices.Contains(out[i].names, name) {
						out[i].names = append(out[i].names, name)
					}
				}

				continue
			}

			of[key] = len(out)
		}

		// Of this period: the same people may meet again in another one.
		who := []string{pe.dates[0], p.Candidates[iv.Candidate].Name}
		if sitting { // whoever comes to it
			who[1] = ""
		}

		for _, h := range slices.Sorted(slices.Values(iv.Recruiters)) {
			who = append(who, p.Recruiters[h].Name)
		}

		people := strings.Join(who, "\x00")
		times[people]++
		sum := sha256.Sum256([]byte(people + "\x00" + strconv.Itoa(times[people])))
		e.id = hex.EncodeToString(sum[:16]) + "@igiveyouarendezvous"
		out = append(out, e)
	}

	return out
}

// moment writes a time of the schedule: the hour on the wall there, without
// a time zone, as the problem file gives it.
func moment(pe period, at time.Duration) string {
	first, err := time.Parse(time.DateOnly, pe.dates[0])
	if err != nil { // read before
		return ""
	}

	return first.Add(at).Format("20060102T150405")
}

// whereIs is the place of an interview, and its room.
func whereIs(p *planning.Problem, iv planning.Interview) string {
	place := p.PlaceOf(iv)

	if iv.Room > 0 && iv.Room <= len(p.Rooms) {
		if place != "" {
			place += ", "
		}

		place += p.Rooms[iv.Room-1].Name
	}

	return place
}

// writeCalendar writes one calendar, made now.
func writeCalendar(w io.Writer, events []event, now time.Time) error {
	b := bufio.NewWriter(w)

	line := func(name, text string) { _, _ = b.WriteString(foldLine(name + ":" + text)) } // told by Flush

	line("BEGIN", "VCALENDAR")
	line("VERSION", "2.0")
	line("PRODID", "-//igiveyouarendezvous//"+escaped(release())+"//EN")

	for _, e := range events {
		line("BEGIN", "VEVENT")
		line("UID", e.id)
		line("DTSTAMP", now.UTC().Format("20060102T150405Z"))
		// A later file has a later number: the calendar takes it for the news.
		line("SEQUENCE", strconv.FormatInt(now.Unix()/60, 10)) //nolint:mnd // minutes
		line("DTSTART", e.start)
		line("DTEND", e.end)
		line("SUMMARY", escaped(strings.Join(e.names, ", ")))

		place := e.place
		if e.desk > 0 {
			place = strings.TrimPrefix(place+", desk "+strconv.Itoa(e.desk), ", ")
		}

		if place != "" {
			line("LOCATION", escaped(place))
		}

		line("END", "VEVENT")
	}

	line("END", "VCALENDAR")

	return b.Flush()
}

// escaped writes a text of a calendar.
func escaped(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`).Replace(s)
}

// foldLine ends a line of a calendar, cut every 75 bytes, never within a
// letter; the lines that go on start with a space.
func foldLine(s string) string {
	const longest = 75

	var b strings.Builder

	room := longest

	for _, r := range s {
		if n := utf8.RuneLen(r); n > room {
			b.WriteString("\r\n ")

			room = longest - 1
		}

		b.WriteRune(r)
		room -= utf8.RuneLen(r)
	}

	b.WriteString("\r\n")

	return b.String()
}

// fileOf names the file of a person, with letters every system takes, and
// never the one of somebody else.
func fileOf(name string, taken map[string]bool) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || unicode.IsControl(r) {
			return '_'
		}

		return r
	}, name)
	name = strings.TrimRight(strings.TrimLeft(name, " ."), " .")

	// Windows has names of its own, whatever follows them.
	if device := strings.ToUpper(strings.SplitN(name, ".", 2)[0]); name == "" || slices.Contains([]string{"CON", "PRN", "AUX", "NUL"}, device) ||
		len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) {
		name = "_" + name
	}

	if most := 200; len(name) > most { // of the 255 bytes a file may have
		for name = name[:most]; !utf8.ValidString(name); {
			name = name[:len(name)-1]
		}
	}

	file := name + ".ics"
	for n := 2; taken[strings.ToLower(file)]; n++ {
		file = fmt.Sprintf("%s (%d).ics", name, n)
	}

	taken[strings.ToLower(file)] = true

	return file
}
