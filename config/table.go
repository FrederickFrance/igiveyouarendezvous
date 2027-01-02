package config

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

// This file reads a table of people, as a spreadsheet, a form or a poll of
// dates writes it, for File.WithTable to put them in a problem file.

// Table is a table of people: one line each, or several for the one person.
type Table struct {
	columns []column
	rows    []tableRow
	// recruiters tells that the first column names recruiters.
	recruiters bool
	dates      *dateReader
}

type tableRow struct {
	line  int // in the file, for the errors
	cells []string
}

// kind is what a column of a table tells of a person.
type kind int

const (
	unread kind = iota
	fullName
	firstName
	lastName
	answered // when the line was written
	meetList
	available // the times of the person, every day or by date
	slotTimes // the times of the person on the date, or in the span, of the header
	setting   // a key of the problem file, as it is
)

type column struct {
	title string
	kind  kind
	key   string // for a setting
	slot  slot   // for slotTimes
}

// headers are the titles of the columns that are read, in lower case and
// without accents, in English and in French.
var headers = map[string]column{
	"name": {kind: fullName}, "full name": {kind: fullName}, "your name": {kind: fullName}, "participant": {kind: fullName},
	"candidate": {kind: fullName, key: "candidates"}, "candidate name": {kind: fullName, key: "candidates"},
	"nom": {kind: fullName}, "nom complet": {kind: fullName}, "votre nom": {kind: fullName}, "nom et prenom": {kind: fullName},
	"prenom et nom": {kind: fullName}, "nom prenom": {kind: fullName}, "prenom nom": {kind: fullName},
	"candidat": {kind: fullName, key: "candidates"}, "nom du candidat": {kind: fullName, key: "candidates"},
	"recruiter": {kind: fullName, key: "recruiters"}, "interviewer": {kind: fullName, key: "recruiters"}, "recruiter name": {kind: fullName, key: "recruiters"},
	"recruteur": {kind: fullName, key: "recruiters"}, "nom du recruteur": {kind: fullName, key: "recruiters"}, "jure": {kind: fullName, key: "recruiters"},
	"first name": {kind: firstName}, "prenom": {kind: firstName}, "last name": {kind: lastName}, "surname": {kind: lastName}, "nom de famille": {kind: lastName},
	"timestamp": {kind: answered}, "horodateur": {kind: answered}, "completion time": {kind: answered}, "heure de fin": {kind: answered},
	"submitted at": {kind: answered}, "date de soumission": {kind: answered},
	"meet": {kind: meetList}, "meets": {kind: meetList}, "to meet": {kind: meetList}, "recruiters": {kind: meetList}, "with": {kind: meetList},
	"recruteurs": {kind: meetList}, "rencontre": {kind: meetList}, "rencontrer": {kind: meetList}, "a rencontrer": {kind: meetList}, "avec": {kind: meetList},
	"availability": {kind: available}, "availabilities": {kind: available}, "available": {kind: available},
	"disponibilite": {kind: available}, "disponibilites": {kind: available}, "disponible": {kind: available},
	"priority": {kind: setting, key: "priority"}, "priorite": {kind: setting, key: "priority"},
	"duration": {kind: setting, key: "duration"}, "duree": {kind: setting, key: "duration"},
	"place": {kind: setting, key: "place"}, "lieu": {kind: setting, key: "place"},
	"track": {kind: setting, key: "track"}, "poste": {kind: setting, key: "track"}, "job": {kind: setting, key: "track"},
	"seats": {kind: setting, key: "seats"}, "places": {kind: setting, key: "seats"},
}

// ReadTable reads a table, a CSV file as a spreadsheet writes it: its
// separator, a comma, a semicolon or a tabulation, is found, and so are its
// letters, UTF-8, UTF-16 or those of Windows. Two shapes are known: one line
// of titles, then a line for each person; and the poll of dates that
// Framadate writes, a line of dates, one of times, then the answers. order
// says how the dates written with numbers alone read, when the table does
// not say it itself (see DateOrder); a date without its year is the first
// one from the day from on, "" for a table that writes them.
func ReadTable(data []byte, order DateOrder, from string) (*Table, error) {
	text, err := tableText(data)
	if err != nil {
		return nil, err
	}

	r := csv.NewReader(strings.NewReader(text))
	r.Comma = separatorOf(text)
	r.FieldsPerRecord = -1
	r.LazyQuotes = true

	var rows []tableRow

	for {
		cells, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, err
		}

		if !slices.ContainsFunc(cells, func(c string) bool { return strings.TrimSpace(c) != "" }) {
			continue
		}

		line, _ := r.FieldPos(0)
		rows = append(rows, tableRow{line, cells})
	}

	if len(rows) < 2 { //nolint:mnd // the titles, and somebody
		return nil, errors.New("the table has nobody: a line of titles is expected, then a line for each person")
	}

	t := &Table{dates: &dateReader{order: order, from: from}}
	t.dates.learn(datesOf(rows), inFrench(rows))

	if isPoll(rows) {
		err = t.poll(rows)
	} else {
		err = t.titled(rows)
	}

	if err != nil {
		return nil, err
	}

	return t, nil
}

// datesOf returns the texts of the table that may hold its dates: the
// titles, the availabilities and when the answers came. The rest, a phone
// number for instance, has no word to say on how the dates are written.
func datesOf(rows []tableRow) []string {
	out := slices.Clone(rows[0].cells)

	for i, title := range rows[0].cells {
		if k := columnOf(title).kind; k != available && k != answered {
			continue
		}

		for _, row := range rows[1:] {
			if i < len(row.cells) {
				out = append(out, row.cells[i])
			}
		}
	}

	return out
}

// columnOf returns the column a title names, unread for none.
func columnOf(title string) column {
	title = strings.Join(strings.Fields(title), " ")
	col := headers[folded(strings.TrimRight(title, " *:?"))]
	col.title = title

	return col
}

// tableText is the text of a file, whatever wrote it.
func tableText(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")), bytes.HasPrefix(data, []byte("\xd0\xcf\x11\xe0")):
		return "", errors.New("this is a workbook, not a table: open it, then save it as CSV")
	case bytes.HasPrefix(data, []byte("\xff\xfe")), bytes.HasPrefix(data, []byte("\xfe\xff")):
		units := make([]uint16, 0, len(data)/2)

		for i := 2; i+1 < len(data); i += 2 {
			a, b := uint16(data[i]), uint16(data[i+1])
			if data[0] == 0xff { //nolint:mnd // the byte order mark
				a, b = b, a
			}

			units = append(units, a<<8|b)
		}

		return string(utf16.Decode(units)), nil
	}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if utf8.Valid(data) {
		return string(data), nil
	}

	// What Excel writes on Windows when it is not asked for UTF-8.
	text, err := charmap.Windows1252.NewDecoder().Bytes(data)

	return string(text), err
}

// separatorOf is the separator of the columns: the one the first line has
// the most of, between quotes apart.
func separatorOf(text string) rune {
	count := map[rune]int{}
	quoted := false

	for _, c := range strings.TrimLeft(text, "\r\n") {
		switch {
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '\n':
			return most(count)
		default:
			count[c]++
		}
	}

	return most(count)
}

func most(count map[rune]int) rune {
	return slices.MaxFunc([]rune{'\t', ';', ','}, func(a, b rune) int { return cmp.Compare(count[a], count[b]) })
}

// folded is a text as titles, names and answers are compared: without
// accents, in lower case, on one line.
func folded(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}

		return unicode.ToLower(r)
	}, norm.NFD.String(s))

	return strings.Join(strings.Fields(s), " ")
}

// isPoll tells the poll of dates of Framadate: nothing, then a date for each
// column; nothing, then its time; then the answers.
func isPoll(rows []tableRow) bool {
	return strings.TrimSpace(rows[0].cells[0]) == "" && strings.TrimSpace(rows[1].cells[0]) == ""
}

func (t *Table) poll(rows []tableRow) error {
	t.columns = []column{{kind: fullName}}
	times := rows[1].cells
	date := ""

	for i := 1; i < max(len(rows[0].cells), len(times)); i++ {
		at := ""
		if i < len(times) {
			at = strings.TrimSpace(times[i])
		}

		// A spreadsheet that merged the cells of a date writes it once, over
		// the first of its times.
		if i < len(rows[0].cells) {
			date = cmp.Or(strings.TrimSpace(rows[0].cells[i]), date)
			if strings.TrimSpace(rows[0].cells[i]) == "" && at == "" { // the end of the line
				t.columns = append(t.columns, column{})

				continue
			}
		}

		title := strings.TrimSpace(date + " " + at)
		s, ok, err := t.dates.slot(title)

		switch {
		case err != nil:
			return fmt.Errorf("line %d: %w", rows[0].line, err)
		case !ok:
			return fmt.Errorf("line %d: %q is no date and time", rows[0].line, title)
		}

		t.columns = append(t.columns, column{title: title, kind: slotTimes, slot: s})
	}

	t.rows = rows[2:]

	return nil
}

// titled reads a table with a line of titles.
func (t *Table) titled(rows []tableRow) error {
	t.rows = rows[1:]

	for i, title := range rows[0].cells {
		col := columnOf(title)

		if col.kind == unread {
			s, ok, err := t.dates.slot(bracketed(col.title))
			if err != nil {
				return fmt.Errorf("line %d: %w", rows[0].line, err)
			}

			if ok {
				col.kind, col.slot = slotTimes, s
			}
		}

		// "Heure de fin" is when a form was sent, or when somebody leaves.
		if col.kind == answered && slices.ContainsFunc(t.rows, func(row tableRow) bool { return i < len(row.cells) && !dated(row.cells[i]) }) {
			col.kind = unread
		}

		t.columns = append(t.columns, col)
	}

	t.pair()

	// Two columns that say one thing of a person: which one is right?
	seen := map[string]string{}

	for _, col := range t.columns {
		if col.kind == unread || col.kind == slotTimes || col.kind == answered {
			continue
		}

		what := strconv.Itoa(int(col.kind))
		if col.kind == setting {
			what = col.key
		}

		if first, twice := seen[what]; twice {
			return fmt.Errorf("line %d: the columns %q and %q say the same thing: keep one", rows[0].line, first, col.title)
		}

		seen[what] = col.title
	}

	i := t.column(fullName)
	if i < 0 && t.column(firstName) < 0 && t.column(lastName) < 0 {
		return fmt.Errorf("line %d: no column gives the names: title it name, candidate or recruiter", rows[0].line)
	}

	t.recruiters = i >= 0 && t.columns[i].key == "recruiters"

	return nil
}

// pair reads the titles that say one thing alone and another beside others.
func (t *Table) pair() {
	// "Nom" beside "Prénom" is the family name.
	if t.column(firstName) >= 0 && t.column(lastName) < 0 {
		if i := slices.IndexFunc(t.columns, func(c column) bool { return c.kind == fullName && c.key == "" }); i >= 0 {
			t.columns[i].kind = lastName
		}
	}

	// "Recruiter" beside the name of somebody is whom they meet, a line for
	// each meeting.
	named := func(c column) bool { return c.kind == fullName || c.kind == firstName || c.kind == lastName }
	i := slices.IndexFunc(t.columns, func(c column) bool { return c.kind == fullName && c.key == "recruiters" })

	if i >= 0 && slices.ContainsFunc(t.columns, func(c column) bool { return named(c) && c.key != "recruiters" }) {
		t.columns[i].kind = meetList
	}
}

func (t *Table) column(k kind) int {
	return slices.IndexFunc(t.columns, func(c column) bool { return c.kind == k })
}

// bracketed is what a title says between brackets, as a form writes the
// lines of a grid: "Your times [Monday 2 November]"; or the title itself.
func bracketed(title string) string {
	if i := strings.LastIndex(title, "["); i >= 0 && strings.HasSuffix(title, "]") {
		return title[i+1 : len(title)-1]
	}

	return title
}
