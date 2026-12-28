package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// trainsExample is what the two files of the example of the two trains
// call the same things.
type trainsExample struct {
	file                              string
	early, late, home                 string
	there, later                      string
	platform, ride, off, back, toHome string
	museum, us                        string
}

func trainsExamples() []trainsExample {
	return []trainsExample{
		{
			file: "trains.yaml", early: "Train of 08:45", late: "Train of 10:45", home: "Train home",
			there: "In the next town from 09:45", later: "In the next town from 11:45",
			platform: "On the platform", ride: "The ride", off: "Off the train",
			back: "On the platform, to go home", toHome: "The ride home", museum: "The museum", us: "Us",
		},
		{
			file: filepath.Join("fr", "trains.yaml"), early: "Train de 08:45", late: "Train de 10:45", home: "Train du retour",
			there: "Dans la ville voisine dès 09:45", later: "Dans la ville voisine dès 11:45",
			platform: "Sur le quai", ride: "Le trajet", off: "Descente du train",
			back: "Sur le quai, pour rentrer", toHome: "Le trajet du retour", museum: "Le musée", us: "Nous",
		},
	}
}

// appointments reads the table of a schedule as printed: for each
// candidate, its hours and its recruiters. The columns are two spaces
// apart or more, whatever their widths.
func appointments(t *testing.T, out string) map[string][2]string {
	t.Helper()

	table, _, found := strings.Cut(out, "\nRecruiters\n")
	require.True(t, found, out)

	rows := map[string][2]string{}
	columns := regexp.MustCompile(`\s{2,}`)

	for l := range strings.Lines(table) {
		if cells := columns.Split(strings.TrimSpace(l), -1); len(cells) == 3 && regexp.MustCompile(`^\d\d:\d\d-\d\d:\d\d$`).MatchString(cells[0]) {
			rows[cells[1]] = [2]string{cells[0], cells[2]}
		}
	}

	return rows
}

// The example of the two trains does what its comments say, in English and
// in French, whatever the seed: the museum closes at 13:00, so the day
// takes the first train, whose three steps are at their hours, and holds
// everything, in the next town at the hours of that train alone; with a
// museum that closes at 11:00 no train gets there in time, the museum is
// left out, and the day takes the later train. The train home is at its
// hours either way. No note says that the trains have no availability:
// each of their steps gives its own.
func TestTheExampleOfTheTwoTrainsTakesTheTrainTheDayNeeds(t *testing.T) {
	t.Parallel()

	for _, c := range trainsExamples() {
		data, err := os.ReadFile(filepath.Join("..", "..", "example", c.file))
		require.NoError(t, err)

		plan := func(problem string, seed int) (rows map[string][2]string, all string) {
			var out, errs bytes.Buffer

			path := file(t, t.TempDir(), "trains.yaml", problem)
			require.NoError(t, run(t.Context(),
				[]string{"-seed", strconv.Itoa(seed), "-workers", "1", "-iterations", "3000", "-patience", "0", path}, nil, &out, &errs), c.file)

			return appointments(t, out.String()), errs.String() + out.String()
		}

		// taken checks the day of one train: its three steps at their
		// hours, the train home at its own, and nobody of the other train.
		taken := func(rows map[string][2]string, train, town, other, otherTown string, hours [3]string, why string) {
			for i, step := range []string{c.platform, c.ride, c.off} {
				require.Equal(t, [2]string{hours[i], c.us + " + " + train}, rows[step], "%s: %s", why, step)
			}

			require.Equal(t, [2]string{"16:30-16:40", c.us + " + " + c.home}, rows[c.back], why)
			require.Equal(t, [2]string{"16:45-17:35", c.us + " + " + c.home}, rows[c.toHome], why)

			visits := 0

			for candidate, row := range rows {
				require.NotContains(t, row[1], other, "%s: %s", why, candidate)
				require.NotContains(t, row[1], otherTown, "%s: %s", why, candidate)

				if strings.Contains(row[1], town) {
					visits++
				}
			}

			require.Equal(t, len(rows)-5, visits, "%s: every visit in the town at the hours of the train taken", why)
		}

		require.Contains(t, string(data), "availability: 09:00-13:00")
		early := strings.Replace(string(data), "availability: 09:00-13:00", "availability: 09:00-11:00", 1)

		for seed := 1; seed <= 4; seed++ {
			why := c.file + ", seed " + strconv.Itoa(seed)

			rows, all := plan(string(data), seed)
			require.NotContains(t, all, "no availability for", why)
			require.Len(t, rows, 9, "%s: nine appointments", why)
			require.Contains(t, rows, c.museum, why)
			taken(rows, c.early, c.there, c.late, c.later, [3]string{"08:30-08:40", "08:45-09:35", "09:40-09:45"}, why)

			// A museum that closes at 11:00: the later train, without it.
			rows, _ = plan(early, seed)
			require.Len(t, rows, 8, "%s, the museum closing at 11:00", why)
			require.NotContains(t, rows, c.museum, why)
			taken(rows, c.late, c.later, c.early, c.there, [3]string{"10:30-10:40", "10:45-11:35", "11:40-11:45"}, why+", the museum closing at 11:00")
		}
	}
}

// The two files of the example are one day: the same hours and the same
// lengths, in the same order, under names of the one language and of the
// other.
func TestTheExampleOfTheTwoTrainsIsTheSameInFrench(t *testing.T) {
	t.Parallel()

	figures := regexp.MustCompile(`\d\d:\d\d(-\d\d:\d\d)?|: \d+(h\d*|m)$`)

	var read [][]string

	for _, c := range trainsExamples() {
		data, err := os.ReadFile(filepath.Join("..", "..", "example", c.file))
		require.NoError(t, err)

		var found []string

		for l := range strings.Lines(string(data)) {
			found = append(found, figures.FindAllString(strings.TrimRight(l, "\n"), -1)...)
		}

		require.Greater(t, len(found), 40, c.file)

		read = append(read, found)
	}

	require.Equal(t, read[0], read[1])
}

// The example is offered by the demo, copied with it, in the archive of a
// release, and named by the guides as the demo names it.
func TestTheExampleOfTheTwoTrainsIsOffered(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]string{
		filepath.Join("web", "app.js"):         `\{ file: "trains\.yaml", en: "One train or the other", fr: "Un train ou l'autre" \}`,
		filepath.Join("scripts", "web.sh"):     `(?m)^for example in [a-z -]* trains[a-z -]*; do$`,
		filepath.Join("scripts", "package.sh"): `(?m)^\s*for other in [a-z -]*\btrains\b[a-z -]*; do`,
		"GUIDE.md":                             `\| One train or the other \|`,
		"GUIDE.fr.md":                          `\| Un train ou l'autre \|`,
	} {
		data, err := os.ReadFile(filepath.Join("..", "..", name))
		require.NoError(t, err)
		require.Regexp(t, want, string(data), name)
	}
}

// -check says nothing of the example, and tells the hour of a train that
// was mistyped: seven o'clock for the platform of the first train, on a
// day that starts at eight, is a train the day never takes, and the plan
// alone would not show why.
func TestCheckTellsTheHourOfATrainThatCannotBe(t *testing.T) {
	t.Parallel()

	check := func(problem string) (string, error) {
		var out, errs bytes.Buffer

		err := run(t.Context(), []string{"-check", file(t, t.TempDir(), "trains.yaml", problem)}, nil, &out, &errs)

		return out.String() + errs.String(), err
	}

	for _, c := range trainsExamples() {
		data, err := os.ReadFile(filepath.Join("..", "..", "example", c.file))
		require.NoError(t, err)

		said, err := check(string(data))
		require.NoError(t, err, c.file)
		require.Contains(t, said, "nothing in it looks like a slip of the pen", c.file)

		hour := c.early + ": {choice: train, availability: 08:30-08:40}"
		require.Contains(t, string(data), hour)

		said, err = check(strings.Replace(string(data), hour, c.early+": {choice: train, availability: 07:30-07:40}", 1))
		require.ErrorContains(t, err, "things to look into", c.file)
		require.Contains(t, said, "1 thing to look into", c.file)
		require.Contains(t, said, "  "+c.platform+"\n    meets "+c.early+" at times given to this meeting that cannot hold it: "+
			"0 min in a row at most within the hours of the day, and it lasts 10 min — it is never held\n", c.file)
	}
}

// What -check and the note say of times by date that the period leaves
// out: of a meeting, that it is not held, and not that somebody is away.
func TestTheTimesOfAMeetingOutsideThePeriodAreTold(t *testing.T) {
	t.Parallel()

	const head = "from: 2027-12-13\nto: 2027-12-15\nday: 08:00-18:00\nmax-gap: unlimited\n"

	check := func(problem string) string {
		var out, errs bytes.Buffer

		_ = run(t.Context(), []string{"-check", file(t, t.TempDir(), "visit.yaml", problem)}, nil, &out, &errs)

		return errs.String() + out.String()
	}

	said := check(head + "recruiters: {Us: , Guide: }\ncandidates:\n  Visit:\n" +
		"    meet: {Us: {}, Guide: {availability: {2027-12-20: 10:00-11:00}}}\n    together: true\n    duration: 1h\n")
	require.Contains(t, said, "note: no availability is given in 2027-12-13 to 2027-12-15: the meetings with times by date are not held\n")
	require.Contains(t, said, "  Visit\n    meets Guide on Mon 2027-12-20, outside the period 2027-12-13 to 2027-12-15: "+
		"the hours are read and dropped — correct the date, or widen from and to\n")

	// Somebody by date too: both are said.
	said = check(head + "recruiters: {Us: {availability: {2027-12-21: 09:00-17:00}}, Guide: }\ncandidates:\n  Visit:\n" +
		"    meet: {Us: {}, Guide: {availability: {2027-12-20: 10:00-11:00}}}\n    together: true\n    duration: 1h\n")
	require.Contains(t, said, "note: no availability is given in 2027-12-13 to 2027-12-15: "+
		"the people with availabilities by date are absent, and the meetings with times by date are not held\n")

	// Nobody but people: the note of before.
	said = check(head + "recruiters: {Us: {availability: {2027-12-21: 09:00-17:00}}, Guide: }\ncandidates:\n  Visit:\n" +
		"    meet: {Us: {}, Guide: {}}\n    together: true\n    duration: 1h\n")
	require.Contains(t, said, "note: no availability is given in 2027-12-13 to 2027-12-15: the people with availabilities by date are absent\n")
}
