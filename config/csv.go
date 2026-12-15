package config

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// CSVHeader names the columns of WriteCSV; a column "place" follows
// "candidate" when some candidate has a place.
var CSVHeader = []string{"date", "start", "end", "candidate", "recruiters", "fixed"}

// ParseSeparator reads the separator of a CSV file: a comma (the default of
// most programs), a semicolon (what Excel expects in French, among
// others), or "tab".
func ParseSeparator(s string) (rune, error) {
	switch s {
	case "tab", `\t`, "\t":
		return '\t', nil
	case ",", ";":
		r, _ := utf8.DecodeRuneInString(s)

		return r, nil
	default:
		return 0, fmt.Errorf(`invalid separator %q: a comma, a semicolon or "tab"`, s)
	}
}

// WriteCSV writes schedule s as a table, one row per interview in the order
// of time: its date (empty without a period, from, to plan), times,
// candidate, their place when some candidate has one, recruiters (joined by
// " + ") and whether it is fixed. The file
// starts with a byte order mark, so that Excel reads the accents, and
// separates the columns with sep.
func WriteCSV(w io.Writer, p *planning.Problem, s *planning.Schedule, from string, sep rune) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}

	cw := csv.NewWriter(w)
	cw.Comma = sep
	places := p.HasPlaces()

	header := CSVHeader
	if places {
		header = slices.Insert(slices.Clone(CSVHeader), 4, "place")
	}

	if err := cw.Write(header); err != nil {
		return err
	}

	for _, iv := range s.Interviews {
		names := make([]string, len(iv.Recruiters))
		for i, h := range iv.Recruiters {
			names[i] = p.Recruiters[h].Name
		}

		when := planning.Interval{Start: iv.Start, End: iv.End}

		date := ""
		if from != "" {
			date = DateOf(from, when.Day())
		}

		fixed := "no"
		if iv.Fixed {
			fixed = "yes"
		}

		row := []string{
			// The end is a time of the day of the start: midnight, the end
			// of the day, is 24:00, as in the plan, and not 00:00 of the
			// same date, before the start.
			date, planning.Clock(iv.Start), strings.SplitN(when.String(), "-", 2)[1],
			cell(p.Candidates[iv.Candidate].Name), cell(strings.Join(names, " + ")), fixed,
		}
		if places {
			row = slices.Insert(row, 4, cell(p.PlaceOf(iv)))
		}

		if err := cw.Write(row); err != nil {
			return err
		}
	}

	cw.Flush()

	return cw.Error()
}

// cell protects a name for a spreadsheet: a cell that starts with =, +, -,
// @ or a control character would be read as a formula, which a shared
// problem file could abuse; a leading quote keeps it as text.
func cell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}

	return s
}
