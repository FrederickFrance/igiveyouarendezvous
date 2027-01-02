package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
)

const tableSettings = `# the settings
day: 09:00-17:00
breaks: 12:00-13:30 # lunch
recruiters:
  Alice: # in the morning
  Bob:
`

// fromTable puts a table in the settings, and returns the file written.
func fromTable(t *testing.T, settings, table string, order config.DateOrder) (string, *config.TableReport, error) {
	t.Helper()

	f, err := config.ParseSettings([]byte(settings))
	require.NoError(t, err)

	read, err := config.ReadTable([]byte(table), order, string(f.From))
	if err != nil {
		return "", nil, err
	}

	f, report, err := f.WithTable(read)
	if err != nil {
		return "", nil, err
	}

	var b strings.Builder

	require.NoError(t, f.Write(&b, config.YAML))

	_, err = config.Parse([]byte(b.String()))
	require.NoError(t, err, "the file written reads back")

	return b.String(), report, nil
}

// The poll of Framadate, as it writes it: a line of dates, one of times, and
// the answers, with a comma at the end of each. Alice, who answered it, is
// a recruiter of the file; the others are candidates.
func TestThePollOfFramadate(t *testing.T) {
	t.Parallel()

	out, report, err := fromTable(t, tableSettings, ",02/11/2026,02/11/2026,03/11/2026,\r\n,9h-10h,10h-11h,14h,\r\n"+
		"David,Oui,Oui,Non,\r\n\"Emma \"\"Em\"\"\",Non,\"Si nécessaire\",Oui,\r\nalice,Oui,Oui,Oui,\r\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, `from: 2026-11-02
to: 2026-11-03
# the settings
day: 09:00-17:00
breaks: 12:00-13:30 # lunch
recruiters:
  Alice: # in the morning
    availability:
      2026-11-02: 09:00-11:00
      2026-11-03: 14:00-15:00
  Bob:
candidates:
  David:
    meet: [Alice, Bob]
    availability:
      2026-11-02: 09:00-11:00
      2026-11-03: none
  Emma "Em":
    meet: [Alice, Bob]
    availability:
      2026-11-02: 10:00-11:00
      2026-11-03: 14:00-15:00
`, out)
	require.Equal(t, []string{"David", `Emma "Em"`}, report.New)
	require.Equal(t, []string{"Alice"}, report.Recruiters)
	require.Equal(t, 1, report.IfNeedBe)
	require.True(t, report.MeetAll)
}

// The answers to a form: who answered twice changed their mind, a grid has a
// column for each day, and what is of no use is told.
func TestTheAnswersToAForm(t *testing.T) {
	t.Parallel()

	const answers = `Horodateur;Nom;À rencontrer;Disponibilités [lundi 2 novembre];Disponibilités [Mardi 3 nov.];Un mot ?
12/10/2026 10:02:11;David;Alice, Bob;9h-12h;matin, 14h-16h;merci
12/10/2026 11:00:00;david;Alice;après-midi;;oups
13/10/2026 09:00:00;Zoé;bob;non;toute la journée;
`

	out, report, err := fromTable(t, "from: 2026-10-26\nto: 2026-11-06\n"+tableSettings, answers, config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, `candidates:
  david:
    meet: [Alice]
    availability:
      2026-11-02: 12:00-17:00
      2026-11-03: none
  Zoé:
    meet: [Bob]
    availability:
      2026-11-02: none
      2026-11-03: 09:00-17:00
`)
	require.True(t, strings.HasPrefix(out, "from: 2026-10-26\nto: 2026-11-06\n"), "its period stays")
	require.Equal(t, []string{"david"}, report.Twice)
	require.Equal(t, []string{"Un mot ?"}, report.Unread)
	require.False(t, report.MeetAll)
}

// A table of meetings has a line for each: the lines of one person add up,
// and those that contradict each other are refused.
func TestATableOfMeetings(t *testing.T) {
	t.Parallel()

	out, report, err := fromTable(t, "", "First name,Last name,Recruiters,Priority,Duration\nAnn,Lee,Bob,2,45m\nAnn,Lee,Cid + Bob,,\nBo,Ek,Cid,,\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, `day: 09:00-17:00
recruiters:
  Bob:
  Cid:
candidates:
  Ann Lee:
    meet: [Bob, Cid]
    duration: 45m
    priority: 2
  Bo Ek:
    meet: [Cid]
`, out)
	require.Equal(t, []string{"Bob", "Cid", "Ann Lee", "Bo Ek"}, report.New)
	require.Empty(t, report.Twice)

	_, _, err = fromTable(t, "", "Name,Recruiters,Priority\nAnn,Bob,2\nAnn,Cid,3\n", config.FoundOrder)
	require.EqualError(t, err, "lines 2 and 3: Ann has two different values for priority")

	_, _, err = fromTable(t, "", "Name,Recruiters,Availability\nAnn,Bob,9h-12h\nAnn,Cid,14-16\n", config.FoundOrder)
	require.EqualError(t, err, "lines 2 and 3: Ann has two different values for availability")

	out, _, err = fromTable(t, "", "Name,Recruiters,Availability\nAnn,Bob,\nAnn,Cid,14-16\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "    meet: [Bob, Cid]\n    availability: 14:00-16:00\n")
}

// The recruiters have a table of their own, and the people the file has
// already keep what the table does not say.
func TestATableOfRecruiters(t *testing.T) {
	t.Parallel()

	const file = `recruiters:
  Léa: {desks: 2, availability: 09:00-10:00} # at the back
candidates:
  Bo:
    meet: [Léa]
    availability: 09:00-10:00
`

	out, report, err := fromTable(t, file, "Recruteur\tDisponibilité\nLEA\t2 novembre 2026 9h-12h; 3 novembre 2026\nMax\t\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, `from: 2026-11-02
to: 2026-11-03
recruiters:
  Léa: {desks: 2, availability: {2026-11-02: '09:00-12:00', 2026-11-03: '08:00-12:00'}} # at the back
  Max:
candidates:
  Bo:
    meet: [Léa]
    availability: 09:00-10:00
`, out)
	require.Equal(t, []string{"Max"}, report.New)

	_, _, err = fromTable(t, file, "Recruiter,Meet\nLéa,Bo\n", config.FoundOrder)
	require.ErrorContains(t, err, "Léa is a recruiter: the candidates say whom they meet")

	// Bo has a table's times now, and still meets Léa.
	out, _, err = fromTable(t, file, "Name,Availability\nbo,morning\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "  Bo:\n    meet: [Léa]\n    availability: 08:00-12:00\n")
}

// A Saturday of the table is a day of the period, which is Monday to Friday
// unless told otherwise.
func TestTheWeekendsOfATable(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "", "Name,Meet,2026-11-06,2026-11-07\nAnn,Bob,x,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(out, "from: 2026-11-06\nto: 2026-11-07\nweekdays: [mon, tue, wed, thu, fri, sat]\nday: 09:00-17:00\n"), out)

	out, _, err = fromTable(t, "weekdays: [fri]\n", "Name,Meet,2026-11-06,2026-11-07\nAnn,Bob,x,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.NotContains(t, out, "sat", "the file says which days")
}

// What Excel writes, whatever the letters it writes them with.
func TestTheLettersOfATable(t *testing.T) {
	t.Parallel()

	const table = "Nom;Rencontre\r\nZoé;Léa\r\n"

	units := utf16.Encode([]rune("\ufeff" + table))
	little, big := make([]byte, 0, 2*len(units)), make([]byte, 0, 2*len(units))

	for _, u := range units {
		little = append(little, byte(u), byte(u>>8))
		big = append(big, byte(u>>8), byte(u))
	}

	for name, data := range map[string]string{
		"utf-8": table, "with a mark": "\ufeff" + table, "utf-16": string(little), "utf-16, the other way": string(big),
		"windows": strings.NewReplacer("é", "\xe9").Replace(table), "tabulations": strings.ReplaceAll(table, ";", "\t"), "commas": strings.ReplaceAll(table, ";", ","),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out, _, err := fromTable(t, "", data, config.FoundOrder)
			require.NoError(t, err)
			require.Equal(t, "day: 09:00-17:00\nrecruiters:\n  Léa:\ncandidates:\n  Zoé:\n    meet: [Léa]\n", out)
		})
	}

	for _, data := range []string{"PK\x03\x04rest", "\xd0\xcf\x11\xe0rest"} {
		_, _, err := fromTable(t, "", data, config.FoundOrder)
		require.EqualError(t, err, "this is a workbook, not a table: open it, then save it as CSV")
	}
}

// The dates and the times, as people write them.
func TestTheDatesAndTimesOfATable(t *testing.T) {
	t.Parallel()

	for title, want := range map[string]string{
		"2026-11-02":                            "2026-11-02: 09:00-17:00",
		"Monday 2 November 2026":                "2026-11-02: 09:00-17:00",
		"Mon, November 2nd, 2026, 9 am to 1 pm": "2026-11-02: 09:00-13:00",
		"Nov 2, 2026 2-3 pm":                    "2026-11-02: 14:00-15:00",
		"Nov 2, 2026 11-1 pm":                   "2026-11-02: 11:00-13:00",
		"Nov 2, 2026 11-12 pm":                  "2026-11-02: 11:00-12:00",
		"lundi 2 novembre 2026 de 9h à 10h30":   "2026-11-02: 09:00-10:30",
		"1er juin 2027 9h00 – 10h00":            "2027-06-01: 09:00-10:00",
		"3 juil. 2027 14h":                      "2027-07-03: 14:00-15:00",
		"8/13/2026 9:00":                        "2026-08-13: 09:00-10:00",
		"13/8/26 9.30-10.15":                    "2026-08-13: 09:30-10:15",
		"mar. 3 mars 2026 23:30":                "2026-03-03: 23:30-24:00",
		"5 août 2026":                           "2026-08-05: 09:00-17:00",
		"Times [4 Dec. 2026, 12 am - 9 am]":     "2026-12-04: 00:00-09:00",
	} {
		out, _, err := fromTable(t, "", "Name,Meet,\""+title+"\"\nAnn,Bob,Yes\n", config.FoundOrder)
		require.NoError(t, err, title)
		require.Contains(t, out, "      "+want+"\n", title)
	}

	// Of a period that goes over the new year, each date is of its year.
	out, _, err := fromTable(t, "from: 2026-12-28\nto: 2027-01-08\nday: 09:00-17:00\n", "Name,Meet,30 December,4 January\nAnn,Bob,x,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "      2026-12-30: 09:00-17:00\n      2027-01-04: 09:00-17:00\n")

	// The answers.
	for cell, want := range map[string]string{
		"9:00-10:00, 10:00-11:30": "09:00-11:30", "14h-15h; 9h-10h": "09:00-10:00, 14:00-15:00", "9h-11h, 10h-10h30": "09:00-11:00",
		"morning": "09:00-12:00", "Après-midi": "12:00-17:00", "x": "09:00-17:00", "✓": "09:00-17:00",
		"-": "none", "": "none", "No": "none", "all day": "09:00-17:00", "10h": "10:00-11:00",
	} {
		out, _, err := fromTable(t, "", "Name,Meet,2026-11-02\nAnn,Bob,\""+cell+"\"\n", config.FoundOrder)
		require.NoError(t, err, cell)
		require.Contains(t, out, "      2026-11-02: "+want+"\n", cell)
	}

	// The length of an interview gives the end of a start alone.
	out, _, err = fromTable(t, "duration: 20m\n", "Name,Meet,2026-11-02 9h\nAnn,Bob,oui\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "2026-11-02: 09:00-09:20")
}

// A date that reads two ways is refused, unless something settles it: another
// date, the language, or whoever has the table.
func TestTheOrderOfTheDates(t *testing.T) {
	t.Parallel()

	const table = "Name,Meet,02/11/2026\nAnn,Bob,Yes\n"

	_, _, err := fromTable(t, "", table, config.FoundOrder)
	require.EqualError(t, err, "line 1: 02/11/2026: is it 2 November or 11 February? say how the dates are written, day first (dmy) or month first (mdy)")

	for _, c := range []struct {
		table string
		order config.DateOrder
		want  string
	}{
		{table, config.DayFirst, "2026-11-02"},
		{table, config.MonthFirst, "2026-02-11"},
		{"Name,Meet,02/11/2026,13/11/2026\nAnn,Bob,Yes,\n", config.FoundOrder, "2026-11-02"},
		{"Name,Meet,02/11/2026,02/13/2026\nAnn,Bob,Yes,\n", config.FoundOrder, "2026-02-11"},
		{"Nom,Meet,02/11/2026\nAnn,Bob,x\n", config.FoundOrder, "2026-11-02"},
		{"Name,Meet,02/02/2026\nAnn,Bob,x\n", config.FoundOrder, "2026-02-02"},
	} {
		out, _, err := fromTable(t, "", c.table, c.order)
		require.NoError(t, err, c.table)
		require.Contains(t, out, c.want+": 09:00-17:00\n", c.table)
	}

	// One date of each order: neither reads them all.
	_, _, err = fromTable(t, "", "Name,Meet,02/11/2026,02/13/2026,13/02/2026\nAnn,Bob,Yes,,\n", config.FoundOrder)
	require.ErrorContains(t, err, "is it 2 November or 11 February?")
}

// What a table lacks, or says wrong, is told with its line.
func TestWhatIsWrongInATable(t *testing.T) {
	t.Parallel()

	for table, want := range map[string]string{
		"":                                  "the table has nobody",
		"Name,Meet\n":                       "the table has nobody",
		"Who,Meet\nAnn,Bob\n":               "line 1: no column gives the names",
		"Name,Meet\n,Bob\n":                 "line 2: a line without a name",
		"Name,Age\nAnn,30\n":                "line 2: whom does Ann meet?",
		"Name,Candidate\na,b\n":             "", // see below
		"Name,Meet,With\na,b,\n":            `line 1: the columns "Meet" and "With" say the same thing: keep one`,
		"Name,Meet,31/02/2026\nAnn,Bob,x\n": "31/02/2026: there is no such day",
		"Name,Meet,2 November\nAnn,Bob,x\n": "2 november: of which year?",
		"Name,Meet,2026-11-02\nAnn,Bob,perhaps not\n":                     `line 2, 2026-11-02: "perhaps not" is no time`,
		"Name,Meet,Availability\nAnn,Bob,9h-10h 11h\n":                    "line 2, Availability:",
		"Name,Meet,Availability\nAnn,Bob,\"9h-10h, 2026-11-02 9h-10h\"\n": "times with a date and times without one",
		"Name,Meet,Priority\nAnn,Bob,high\n":                              "the table gives a problem file that does not hold",
		"Name,Meet,With us since 2 May 2020\nAnn,Bob,Yes\n":               `"With us since 2 May 2020": a date, and "with us since" besides`,
		"Name,Meet,2-4 November 2026\nAnn,Bob,x\n":                        `"2-4 November 2026": a date, and "2" besides`,
		"Name,Meet,1. 2 November 2026\nAnn,Bob,x\n":                       `a date, and "1." besides`,
		"Name,Meet,Friday 2 November 2026\nAnn,Bob,x\n":                   `"Friday 2 November 2026": 2026-11-02 is a Monday`,
		"Name,Meet,mar 3\nAnn,Bob,x\n":                                    "mar 3: a day of March, or a Tuesday? write the month whole",
		"Name,Meet,Availability\nAnn,Bob,mar 9:00-12:00\n":                `"mar 9:00-12:00" is no time`,
		"Name,Meet,Availability\nAnn,Bob,12-14 novembre 2026\n":           `"12" is no time`,
		"Name,Meet,Availability\nAnn,Bob,vendredi 2 novembre 2026\n":      "2026-11-02 is a Monday",
		"Name,Meet,2026-11-02\nAnn,Bob,2-4\n":                             `"2-4" is no time`,
		"Name,Meet,2026-11-02\nAnn,Bob,from 6 pm\n":                       `"from 6 pm": the day of the file is 09:00-17:00`,
		"Name,Candidate,Meet\nAnn,Al,Bob\n":                               `the columns "Name" and "Candidate" say the same thing`,
		",2026-11-02,someday\n,9h,9h\nAnn,Yes,No\n":                       `line 1: "someday 9h" is no date and time`,
	} {
		_, _, err := fromTable(t, "", table, config.FoundOrder)
		require.ErrorContains(t, err, want, table)
	}

	// The day of a file that says nothing of it is a morning.
	_, _, err := fromTable(t, "duration: 1h\n", "Name,Meet,2026-11-02\nAnn,Bob,afternoon\n", config.FoundOrder)
	require.EqualError(t, err, `line 2, 2026-11-02: "afternoon": the day of the file is 08:00-12:00`)

	f, err := config.ParseSettings([]byte("- a list\n"))
	require.Error(t, err)
	require.Nil(t, f)

	_, _, err = (&config.File{}).WithTable(&config.Table{})
	require.ErrorContains(t, err, "needs a file read by")
}

// The names of a table are names, whatever they look like.
func TestTheNamesOfATable(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "", "Name,Meet\ntrue,\"12, no\"\n\"a: b # c\",12\n=1+1,12\n", config.FoundOrder)
	require.NoError(t, err)

	f, err := config.Parse([]byte(out))
	require.NoError(t, err)
	require.Len(t, f.Candidates, 3)
	require.Equal(t, "a: b # c", f.Candidates[1].Name)
	require.Equal(t, "12", f.Candidates[1].Value.Meet[0].Recruiter)
}

// The tables of the examples give files that hold.
func TestTheTablesOfTheExamples(t *testing.T) {
	t.Parallel()

	tables, err := filepath.Glob(filepath.Join("..", "example", "tables", "*.csv"))
	require.NoError(t, err)
	require.NotEmpty(t, tables)

	for _, path := range tables {
		data, err := os.ReadFile(path)
		require.NoError(t, err)

		_, _, err = fromTable(t, tableSettings, string(data), config.FoundOrder)
		require.NoError(t, err, path)
	}
}

// The first and the last names, in two columns; the title of one has commas
// that separate nothing.
func TestTheNamesInTwoColumns(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "", "Prénom;Nom;Rencontre;\"Remarques, questions, idées, regrets, espoirs\"\nZoé;Ek;Léa;aucune\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, "day: 09:00-17:00\nrecruiters:\n  Léa:\ncandidates:\n  Zoé Ek:\n    meet: [Léa]\n", out)
}

// What the file says of somebody it gives nothing to stays beside them.
func TestTheCommentsOfTheFileStay(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "recruiters:\n  # the head\n  Ada: ~ # by phone\n", "Recruiter,Availability\nada,9h-11h\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "  # the head\n  Ada: # by phone\n    availability: 09:00-11:00\n")
}

// Two people who share what the file says of them, written once: the table
// changes the one it names, and the other keeps it. A name is one name,
// however it is spaced.
func TestWhatIsSharedInTheFileIsNotInTheTable(t *testing.T) {
	t.Parallel()

	out, report, err := fromTable(t, `recruiters:
  Ada  Lee: &early
    desks: 2
    availability: 08:00-10:00
  Bob: *early
  Cid: *early
`, "Recruiter,Availability\nada lee,14-16\nCid,16-18\n", config.FoundOrder)
	require.NoError(t, err)
	require.Empty(t, report.New)

	f, err := config.Parse([]byte(out))
	require.NoError(t, err)

	for i, want := range []string{"14:00-16:00 2", "08:00-10:00 2", "16:00-18:00 2"} {
		r := f.Recruiters[i].Value
		require.Equal(t, want, fmt.Sprint(r.Availability.Daily, " ", r.Desks), f.Recruiters[i].Name)
	}
}

// The times said by one end, and by the names of the clock.
func TestTheEndsOfTheTimes(t *testing.T) {
	t.Parallel()

	for cell, want := range map[string]string{
		"from 2 pm": "14:00-17:00", "à partir de 14h": "14:00-17:00", "until noon": "09:00-12:00", "jusqu'à 10h30": "09:00-10:30",
		"9h-midi": "09:00-12:00", "midi - 14h": "12:00-14:00", "14-16": "14:00-16:00", "22h-0h": "22:00-24:00", "20h à minuit": "20:00-24:00",
		"9 h 30 - 11 h": "09:30-11:00", "minuit": "00:00-01:00",
	} {
		out, _, err := fromTable(t, "", "Name,Meet,2026-11-02\nAnn,Bob,\""+cell+"\"\n", config.FoundOrder)
		require.NoError(t, err, cell)
		require.Contains(t, out, "      2026-11-02: "+want+"\n", cell)
	}

	for title, want := range map[string]string{"2 novembre 2026 matin": "09:00-12:00", "2 November 2026 from 3 pm": "15:00-17:00", "2 nov. 2026, après-midi": "12:00-17:00"} {
		out, _, err := fromTable(t, "", "Name,Meet,\""+title+"\"\nAnn,Bob,x\n", config.FoundOrder)
		require.NoError(t, err, title)
		require.Contains(t, out, "      2026-11-02: "+want+"\n", title)
	}

	// The table alone gives a day that holds its times.
	out, report, err := fromTable(t, "", "Name,Meet,2026-11-02\nAnn,Bob,7h30-22h15\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "\nday: 07:00-23:00\n")
	require.Equal(t, []string{"2026-11-02"}, report.Days)
	require.Empty(t, report.Outside)

	_, report, err = fromTable(t, "from: 2026-11-02\nto: 2026-11-03\n", "Name,Meet,2026-11-01,2026-11-02,2026-11-03,2026-11-04\nAnn,Bob,x,x,x,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, []string{"2026-11-01", "2026-11-04"}, report.Outside)
}

// A line for each meeting, a column for each side: the candidates meet the
// recruiters, whichever column comes first.
func TestACandidateAndARecruiterOnEachLine(t *testing.T) {
	t.Parallel()

	const want = "day: 09:00-17:00\nrecruiters:\n  Bob:\n  Carl:\ncandidates:\n  Ann:\n    meet: [Bob, Carl]\n  Zoe:\n    meet: [Bob]\n"

	for _, table := range []string{
		"Candidat;Recruteur\nAnn;Bob\nAnn;Carl\nZoe;Bob\n", "Recruiter,Candidate\nBob,Ann\nCarl,Ann\nBob,Zoe\n", "Recruiter,Name\nBob,Ann\nCarl,Ann\nBob,Zoe\n",
	} {
		out, _, err := fromTable(t, "", table, config.FoundOrder)
		require.NoError(t, err)
		require.Equal(t, want, out)
	}
}

// Neither a phone number nor an address has a say on how the dates read.
func TestWhatIsNoDateSaysNothingOfTheDates(t *testing.T) {
	t.Parallel()

	for _, other := range []string{"06.25.11.12.13", "10.25.12.4"} {
		_, _, err := fromTable(t, "", "Name,Meet,Other,02/11/2026\nAnn,Bob,"+other+",x\n", config.FoundOrder)
		require.ErrorContains(t, err, "is it 2 November or 11 February?")
	}

	// When the answers came does.
	out, _, err := fromTable(t, "", "Timestamp,Name,Meet,02/11/2026\n10/13/2026 9:00,Ann,Bob,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "2026-02-11")
}

// A poll whose dates a spreadsheet merged over their times.
func TestAPollWithMergedDates(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "", ";02/11/2026;;03/11/2026;\n;9h-10h;14h-15h;9h-10h;14h-15h\nAnn;non;oui;non;oui\nBob;oui;oui;oui;oui\n", config.FoundOrder)
	require.ErrorContains(t, err, "whom does Ann meet?", out)

	out, _, err = fromTable(t, "recruiters: {Bob: }\n", ";02/11/2026;;03/11/2026;\n;9h-10h;14h-15h;9h-10h;14h-15h\nAnn;non;oui;non;oui\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "      2026-11-02: 14:00-15:00\n      2026-11-03: 14:00-15:00\n")
}

// "9:30" before the name of a month is a time, and no 30th of it.
func TestATimeIsNoDayOfTheMonth(t *testing.T) {
	t.Parallel()

	out, _, err := fromTable(t, "", "Name,Meet,Availability\nAnn,Bob,9:30 - 10:30 May 3 2027\n", config.FoundOrder)
	require.NoError(t, err)
	require.Contains(t, out, "2027-05-03: 09:30-10:30")
}

// The last answer is the one written last, wherever it is in the table; and
// when somebody leaves is not when they answered.
func TestTheLastAnswerIsTheOneWrittenLast(t *testing.T) {
	t.Parallel()

	for _, c := range [][3]string{
		{"13/10/2026 9:00:00", "13/10/2026 10:00:00", "none"}, {"13/10/2026 10:00:00", "13/10/2026 9:00:00", "09:00-17:00"},
		{"2026/10/12 9:00:00 PM", "2026/10/12 10:00:00 AM", "09:00-17:00"}, {"2026-10-12T10:00:00", "2026-10-13T09:00:00", "none"},
		{"12/10/2026 9:00:01", "12/10/2026 9:00:00", "09:00-17:00"}, // whichever way the date reads
	} {
		out, report, err := fromTable(t, "", "Timestamp,Name,Meet,2026-11-02\n"+c[0]+",Ann,Bob,yes\n"+c[1]+",Ann,Bob,no\n", config.FoundOrder)
		require.NoError(t, err)
		require.Contains(t, out, "2026-11-02: "+c[2]+"\n", c)
		require.Equal(t, []string{"Ann"}, report.Twice)
	}

	_, _, err := fromTable(t, "", "Timestamp,Name,Meet,2026-11-02\n02/11/2026 9:00,Ann,Bob,yes\n03/10/2026 9:00,Ann,Bob,no\n", config.FoundOrder)
	require.ErrorContains(t, err, "lines 2 and 3: which answer of Ann is the last?")

	_, report, err := fromTable(t, "", "Nom;Rencontre;Heure de fin\nAnn;Bob;12h\nAnn;Cid;12h\n", config.FoundOrder)
	require.NoError(t, err)
	require.Equal(t, []string{"Heure de fin"}, report.Unread)
	require.Empty(t, report.Twice)
}

// What the table says nothing of stays as the file has it.
func TestTheTableTakesNothingAway(t *testing.T) {
	t.Parallel()

	const file = `from: 2026-11-02
to: 2026-11-06
recruiters:
  Bob:
  Cid:
organisations:
  Acme: {members: [Del, Ann], meet: [Bob]}
candidates:
  Del:
  Ann:
    meet: {Bob: 1, Cid: 2}
    availability:
      2026-11-02: 09:00-10:00
      2026-11-05: 09:00-10:00
  Ines:
    meet: [Bob]
  Inès:
    meet: [Cid]
`

	out, report, err := fromTable(t, file, "Name,Meet,2026-11-02,2026-11-04\nDel,,x,\nann,\"cid, bob\",,10h-11h\nInes,,x,x\n", config.FoundOrder)
	require.NoError(t, err)
	require.False(t, report.MeetAll)
	require.Contains(t, out, `  Del:
    availability:
      2026-11-02: 08:00-12:00
      2026-11-04: none
  Ann:
    meet: {Bob: 1, Cid: 2}
    availability:
      2026-11-02: none
      2026-11-04: 10:00-11:00
      2026-11-05: 09:00-10:00
  Ines:
    meet: [Bob]
    availability:
      2026-11-02: 08:00-12:00
      2026-11-04: 08:00-12:00
  Inès:
    meet: [Cid]
`)

	_, _, err = fromTable(t, file, "Name,Meet\nINES,Bob\n", config.FoundOrder)
	require.EqualError(t, err, "line 2: INES: is it Ines or Inès? write the name as in the problem file")

	for _, list := range []string{"recruiters: [Bob]\n", "candidates: [Ann]\n"} {
		_, err := config.ParseSettings([]byte(list))
		require.ErrorContains(t, err, "names are expected", "not taken away")
	}
}

// The numbers are numbers in JSON too, and a place is a name.
func TestTheSettingsOfATable(t *testing.T) {
	t.Parallel()

	f, err := config.ParseSettings(nil)
	require.NoError(t, err)

	table, err := config.ReadTable([]byte("Name,Meet,Priority,Seats,Place,Duration\nAnn,Bob,2,3,null,90\n"), config.FoundOrder, "")
	require.NoError(t, err)

	f, _, err = f.WithTable(table)
	require.NoError(t, err)

	for _, fm := range []config.Format{config.YAML, config.JSON} {
		var b strings.Builder

		require.NoError(t, f.Write(&b, fm))

		back, err := config.Parse([]byte(b.String()))
		require.NoError(t, err, b.String())

		ann := back.Candidates[0].Value
		require.Equal(t, []any{2, 3, "null", config.Duration(90 * time.Minute)}, []any{ann.Priority, ann.Seats, ann.Place, ann.Duration})
	}
}
