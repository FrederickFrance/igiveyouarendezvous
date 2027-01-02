package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
)

// This file is -import: the people of a table, from a spreadsheet, a form or
// a poll of dates, put in a problem file.

// importOptions is what the flags of -import ask for.
type importOptions struct {
	table string // the table to read; "" for none
	into  string // the problem file to write
	dates string // how its dates read (see config.DateOrder)
}

// check refuses flags that ask for nothing, or for half of it.
func (o importOptions) check() error {
	switch {
	case o.dates != "" && o.dates != string(config.DayFirst) && o.dates != string(config.MonthFirst):
		return fmt.Errorf(`-import-dates: %q is "dmy", the day first, or "mdy", the month first`, o.dates)
	case o.table == "" && (o.into != "" || o.dates != ""):
		return errors.New("-into and -import-dates are of the table of -import, which is not given")
	case o.table != "" && o.into == "":
		return errors.New("-import: which file to write? -into problem.yaml")
	}

	return nil
}

// importTable puts the people of the table in the problem file given, which
// may be missing or hold the settings alone, writes the result in a new file
// and says what it understood.
func (o *options) importTable(stdin io.Reader, stdout io.Writer) error {
	// Never over a file: somebody may have worked on it since.
	switch _, err := o.files.read(o.imported.into); {
	case err == nil:
		return fmt.Errorf("-into: %s is there already: give another name, or take it away", o.imported.into)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("-into: %w", err)
	}

	table, err := o.files.read(o.imported.table)
	if err != nil {
		return err
	}

	var settings []byte

	switch {
	case o.problem != "":
		settings, err = os.ReadFile(o.problem)
	case o.stdinGiven: // "-", or the demo: its problem is the text of the page
		settings, err = io.ReadAll(stdin)
	}

	if err != nil {
		return err
	}

	f, err := config.ParseSettings(settings)
	if err != nil {
		return err
	}

	t, err := config.ReadTable(table, config.DateOrder(o.imported.dates), string(f.From))
	if err != nil {
		return fmt.Errorf("%s: %w", o.imported.table, err)
	}

	f, report, err := f.WithTable(t)
	if err != nil {
		return fmt.Errorf("%s: %w", o.imported.table, err)
	}

	if err := o.files.write(o.imported.into, func(w io.Writer) error {
		return f.Write(w, config.FormatOf(o.imported.into))
	}); err != nil {
		return err
	}

	printImport(stdout, report, o.imported)

	return nil
}

// days writes dates with their day of the week, which shows one read wrong.
func days(dates []string) []string {
	pe := period{dates: dates}
	out := make([]string, len(dates))

	for d := range dates {
		out[d] = pe.day(d)
	}

	return out
}

// printImport says what was understood of the table, for whoever checks the
// file before it is planned.
func printImport(w io.Writer, r *config.TableReport, o importOptions) {
	who := []string{}

	for _, group := range []struct {
		names []string
		noun  string
	}{{r.Candidates, "candidate"}, {r.Recruiters, "recruiter"}} {
		if len(group.names) > 0 {
			who = append(who, count(len(group.names), group.noun))
		}
	}

	fmt.Fprintf(w, "%s: %s\n", o.table, strings.Join(who, ", "))

	for _, line := range []struct {
		names []string
		text  string
	}{
		{r.New, "new in the file"},
		{days(r.Days), "days"},
		{days(r.Outside), "out of the period of the file, where nothing is planned"},
		{r.Twice, "answered several times, the last answer kept"},
		{r.Unread, "columns not read"},
	} {
		if len(line.names) > 0 {
			fmt.Fprintf(w, "  %s: %s\n", line.text, abbreviate(line.names))
		}
	}

	if r.IfNeedBe > 0 {
		fmt.Fprintf(w, "  answers \"if need be\", taken for a yes: %d\n", r.IfNeedBe)
	}

	if r.MeetAll {
		fmt.Fprintln(w, "  nothing says whom they meet: every recruiter, for those who are new")
	}

	fmt.Fprintf(w, "\nWritten: %s. Read it over, then:\n  igiveyouarendezvous -check %s\n  igiveyouarendezvous %s\n", o.into, o.into, o.into)
}
