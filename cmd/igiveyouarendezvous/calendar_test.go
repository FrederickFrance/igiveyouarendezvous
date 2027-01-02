package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const calendarDay = `from: 2026-11-02
to: 2026-11-03
day: 08:00-24:00
duration: 1h
joint-groups: [[Ada, Bob]]
rooms: {Hopper: 4}
recruiters:
  Ada:
  Bob:
candidates:
  Cy: {meet: [Ada, Bob], place: "Lille; north", availability: {2026-11-02: 09:00-10:00}}
  Di: {meet: [Ada], availability: {2026-11-03: 23:00-24:00}}
`

// calendars plans a problem and returns the files of -ics, by name.
func calendars(t *testing.T, dir, problem string) (map[string]string, string) {
	t.Helper()

	folder := filepath.Join(dir, "calendars")

	var out, stderr bytes.Buffer

	args := []string{"-iterations", "300", "-workers", "1", "-ics", folder, "-"}
	require.NoError(t, run(t.Context(), args, strings.NewReader(problem), &out, &stderr))

	entries, err := os.ReadDir(folder)
	require.NoError(t, err)

	files := map[string]string{}

	for _, e := range entries {
		text, err := os.ReadFile(filepath.Join(folder, e.Name()))
		require.NoError(t, err)

		files[e.Name()] = string(text)
	}

	return files, stderr.String()
}

// told is what a calendar says of its appointments: whom, when and where.
func told(calendar string) []string {
	var out []string

	calendar = strings.ReplaceAll(calendar, "\r\n ", "")

	for event := range strings.SplitSeq(calendar, "BEGIN:VEVENT") {
		var line []string

		for _, key := range []string{"DTSTART", "DTEND", "SUMMARY", "LOCATION"} {
			if m := regexp.MustCompile(key + ":(.*)\r\n").FindStringSubmatch(event); m != nil {
				line = append(line, m[1])
			}
		}

		if len(line) > 0 {
			out = append(out, strings.Join(line, " | "))
		}
	}

	return out
}

func ids(calendar string) []string {
	return regexp.MustCompile(`UID:.*`).FindAllString(calendar, -1)
}

// Each person has a calendar of their own, which names whom they meet and
// nobody else.
func TestTheCalendarOfEachPerson(t *testing.T) {
	t.Parallel()

	files, _ := calendars(t, t.TempDir(), calendarDay)
	require.Len(t, files, 4)
	require.Equal(t, []string{`20261102T090000 | 20261102T100000 | Ada\, Bob | Lille\; north\, Hopper`}, told(files["Cy.ics"]))
	require.Equal(t, []string{"20261103T230000 | 20261104T000000 | Ada | Hopper"}, told(files["Di.ics"]), "midnight is of the day after")
	require.Equal(t, []string{
		`20261102T090000 | 20261102T100000 | Cy\, Bob | Lille\; north\, Hopper`,
		"20261103T230000 | 20261104T000000 | Di | Hopper",
	}, told(files["Ada.ics"]))
	require.Equal(t, []string{`20261102T090000 | 20261102T100000 | Cy\, Ada | Lille\; north\, Hopper`}, told(files["Bob.ics"]))
	require.NotContains(t, files["Di.ics"], "Cy")

	require.True(t, strings.HasPrefix(files["Di.ics"], "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//igiveyouarendezvous//"))
	require.True(t, strings.HasSuffix(files["Di.ics"], "END:VEVENT\r\nEND:VCALENDAR\r\n"))
	require.Regexp(t, `DTSTAMP:\d{8}T\d{6}Z\r\nSEQUENCE:\d+\r\n`, files["Di.ics"])
	require.Equal(t, ids(files["Cy.ics"]), ids(files["Bob.ics"]), "one appointment, one id")
}

// An appointment that moves keeps its id: the calendar that takes the new
// file moves it. Two of the same people are two.
func TestAnAppointmentThatMovesKeepsItsId(t *testing.T) {
	t.Parallel()

	const before = `{"from": "2026-11-02", "objectives": ["meetings"], "recruiters": {"Ada": null}, "candidates": {"Cy": {"meetings": [
		{"with": ["Ada"], "duration": "1h", "times": 2}], "availability": "09:00-11:00"}}}`

	first, _ := calendars(t, t.TempDir(), before)
	second, _ := calendars(t, t.TempDir(), strings.ReplaceAll(before, "09:00-11:00", "08:00-10:00"))
	require.NotEqual(t, told(first["Cy.ics"]), told(second["Cy.ics"]))
	require.Equal(t, ids(first["Cy.ics"]), ids(second["Cy.ics"]))
	require.Len(t, ids(first["Cy.ics"]), 2)

	// The same people, in another period, have other appointments.
	third, _ := calendars(t, t.TempDir(), strings.ReplaceAll(before, "2026-11-02", "2027-03-01"))
	require.NotEqual(t, ids(first["Cy.ics"]), ids(third["Cy.ics"]))
	require.NotEqual(t, ids(first["Cy.ics"])[0], ids(first["Cy.ics"])[1])
}

// Several candidates received at once are one appointment of the recruiter,
// and one each for them.
func TestASittingIsOneAppointment(t *testing.T) {
	t.Parallel()

	files, _ := calendars(t, t.TempDir(), `from: 2026-11-02
duration: 1h
recruiters: {Ada: {capacity: 3, availability: 09:00-10:00}}
candidates: {Cy: {meet: [Ada]}, Di: {meet: [Ada]}, Ed: {meet: [Ada]}}
`)
	require.Equal(t, []string{`20261102T090000 | 20261102T100000 | Cy\, Di\, Ed`}, told(files["Ada.ics"]))
	require.Equal(t, []string{"20261102T090000 | 20261102T100000 | Ada"}, told(files["Di.ics"]))
}

// The calendar of somebody who has no appointment any more stays in the
// directory: it is told, not taken away.
func TestTheCalendarsOfAnotherScheduleAreTold(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	_, stderr := calendars(t, dir, calendarDay)
	require.NotContains(t, stderr, "calendars")

	files, stderr := calendars(t, dir, strings.Replace(calendarDay, "2026-11-03: 23:00-24:00", "2026-11-03: none", 1))
	require.Contains(t, files, "Di.ics")
	require.Contains(t, stderr, "holds calendars this schedule did not write, of another one: Di.ics\n")
}

// A name in .ics is one calendar with everything.
func TestOneCalendarForAll(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "all.ICS")

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-iterations", "300", "-ics", path}, strings.NewReader(calendarDay), &out, &out))

	text, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, []string{
		`20261102T090000 | 20261102T100000 | Cy\, Ada\, Bob | Lille\; north\, Hopper`,
		`20261103T230000 | 20261104T000000 | Di\, Ada | Hopper`,
	}, told(string(text)))
}

// A calendar needs dates. The command says so before it searches; the demo,
// which always asks for one, gives none.
func TestACalendarNeedsDates(t *testing.T) {
	t.Parallel()

	const day = "recruiters: {Ada: }\ncandidates: {Cy: {meet: [Ada]}}\n"

	dir := filepath.Join(t.TempDir(), "calendars")

	var out bytes.Buffer

	err := run(t.Context(), []string{"-ics", dir}, strings.NewReader(day), &out, &out)
	require.EqualError(t, err, "-ics: a calendar needs dates: give the day with -date, or from and to in the file")
	require.NoDirExists(t, dir)

	for flags, want := range map[string]int{"": 0, "2026-11-02": 1} {
		args := []string{"-iterations", "50", "-ics", "schedule.ics"}
		if flags != "" {
			args = append(args, "-date", flags)
		}

		_, files, err := runInMemory(t.Context(), args, day, nil, &out, nil)
		require.NoError(t, err)
		require.Len(t, files, want)
	}
}

// The lines are cut at 75 bytes, between two letters, and read back whole.
func TestTheLinesOfACalendar(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("Zoé ", 40)
	cut := foldLine("SUMMARY:" + name)

	for line := range strings.SplitSeq(strings.TrimSuffix(cut, "\r\n"), "\r\n") {
		require.LessOrEqual(t, len(line), 75)
		require.True(t, bytes.ContainsAny([]byte(line), "Zoé"))
		require.NotContains(t, line, "\ufffd")
	}

	require.Equal(t, "SUMMARY:"+name+"\r\n", strings.ReplaceAll(cut, "\r\n ", ""))
	require.Equal(t, strings.Repeat("a", 75)+"\r\n", foldLine(strings.Repeat("a", 75)))
	require.Equal(t, `a\\b\;c\,d\ne`, escaped("a\\b;c,d\ne"))

	var b strings.Builder

	require.NoError(t, writeCalendar(&b, []event{{id: "x", start: "1", end: "2", names: []string{"A"}}}, time.Unix(1767225600, 0)))
	require.Contains(t, b.String(), "DTSTAMP:20260101T000000Z\r\nSEQUENCE:29453760\r\n")
	require.NotContains(t, b.String(), "LOCATION")
}

// Two people never share a file, and every system takes its name.
func TestTheNamesOfTheCalendars(t *testing.T) {
	t.Parallel()

	taken := map[string]bool{}

	for _, c := range [][2]string{
		{"Ann", "Ann.ics"}, {"ann", "ann (2).ics"}, {"ANN", "ANN (3).ics"}, {"a/b", "a_b.ics"}, {`a\b`, "a_b (2).ics"},
		{"../x", "_x.ics"}, {"...", "_.ics"}, {"Con", "_Con.ics"}, {"nul.x", "_nul.x.ics"}, {"COM1", "_COM1.ics"}, {"Comte", "Comte.ics"},
		{strings.Repeat("é", 150), strings.Repeat("é", 100) + ".ics"}, {"a" + strings.Repeat("é", 150), "a" + strings.Repeat("é", 99) + ".ics"},
	} {
		require.Equal(t, c[1], fileOf(c[0], taken), c[0])
	}
}

// Somebody who holds several interviews at once has a desk for each.
func TestTheDeskOfAnAppointment(t *testing.T) {
	t.Parallel()

	files, _ := calendars(t, t.TempDir(), `from: 2026-11-02
duration: 1h
recruiters: {Ada: {desks: 2, availability: 09:00-10:00}}
candidates: {Cy: {meet: [Ada], place: Lille}, Di: {meet: [Ada]}}
`)
	require.ElementsMatch(t, []string{`20261102T090000 | 20261102T100000 | Cy | Lille\, desk 2`, "20261102T090000 | 20261102T100000 | Di | desk 1"}, told(files["Ada.ics"]))
}
