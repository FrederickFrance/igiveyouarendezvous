package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The schema takes for the times of a meeting what the reader takes, where
// an entry of meet may be: every day as spans, as a list, between quotes,
// none, by date. Nothing after the colon is refused by both.
func TestTheSchemaTakesTheTimesOfAMeetingAsTheReaderDoes(t *testing.T) {
	t.Parallel()

	sch := compileSchema(t, "problem.schema.json")

	shapes := map[string]string{
		"a candidate":     "from: 2027-12-14\nrecruiters: {Us: , Ada: }\ncandidates:\n  Visit:\n    meet: {Us: {}, Ada: {availability: %s}}\n",
		"with other keys": "from: 2027-12-14\nrecruiters: {Us: , Ada: }\ncandidates:\n  Visit:\n    meet: {Us: {}, Ada: {rank: 1, duration: 15m, optional: true, availability: %s}}\n",
		"an organisation": "from: 2027-12-14\nrecruiters: {Us: , Ada: }\norganisations:\n  Firm: {members: [Visit], meet: {Ada: {availability: %s}}}\ncandidates:\n  Visit:\n    meet: [Us]\n",
	}

	for value, taken := range map[string]bool{
		`09:00-10:00`:                true,
		`"09:00-10:00, 14:00-15:00"`: true,
		`[09:00-10:00, 14:00-15:00]`: true,
		`none`:                       true,
		`{2027-12-14: 09:00-10:00}`:  true,
		`{2027-12-14: none}`:         true,
		`{2027-12-14: "09:00-10:00, 11:00-12:00", 2027-12-15: none}`: true,
		`{2027-12-14: [09:00-10:00, 11:00-12:00]}`:                   true,
		`{}`:                        true,
		``:                          false,
		`~`:                         false,
		`9`:                         false,
		`true`:                      false,
		`{14/12/2027: 09:00-10:00}`: false,
		`[[09:00-10:00]]`:           false,
	} {
		for shape, text := range shapes {
			data := fmt.Appendf(nil, text, value)

			f, err := Parse(data)
			if err == nil {
				_, _, err = f.Problem(string(f.From), string(f.To))
			}

			require.Equal(t, taken, err == nil, "the reader, %s: availability: %s (%v)", shape, value, err)
			require.Equal(t, taken, sch.Validate(asJSON(t, data)) == nil, "the schema, %s: availability: %s", shape, value)
		}
	}
}

// The texts write the two trains as the program reads them, and with the
// hours of the example: the READMEs in a snippet, completed here with the
// people it leaves out, the prompts in two lines of their paragraph. A key
// that does not exist, an hour that is not that of the example, and the
// text is one nobody can copy.
func TestTheTextsWriteTheTwoTrainsAsTheProgramReadsThem(t *testing.T) {
	t.Parallel()

	space := regexp.MustCompile(`\s+`)

	check := func(why, problem, example string, steps int) {
		f, err := Parse([]byte(problem))
		require.NoError(t, err, "%s:\n%s", why, problem)

		p, o, err := f.Problem("", "")
		require.NoError(t, err, "%s:\n%s", why, problem)
		require.NoError(t, p.Validate(o), why)
		require.Len(t, p.Links, 1, "%s: one-of", why)

		var timed [][]planning.Interval

		for _, r := range p.Requests {
			if r.Availability != nil {
				timed = append(timed, r.Availability)
			}
		}

		at := func(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

		require.Len(t, timed, 2*steps, why)
		require.Equal(t, []planning.Interval{{Start: at(8, 30), End: at(8, 40)}}, timed[0], "%s: the platform of the first train", why)
		require.Equal(t, []planning.Interval{{Start: at(10, 30), End: at(10, 40)}}, timed[1], "%s: that of the second", why)

		// What carries the choice is written as the example writes it: each
		// alternative with its hour, and the groups of one-of.
		alternatives := regexp.MustCompile(`Train (of|de) \d\d:\d\d: \{choice: train, availability: \d\d:\d\d-\d\d:\d\d\}`).FindAllString(problem, -1)
		require.Len(t, alternatives, 2*steps, why)

		// Not require.Contains: it prints the haystack, a whole file.
		for _, alternative := range alternatives {
			require.True(t, strings.Contains(example, "      "+alternative+"\n"), "%s: %s is not in the example", why, alternative) //nolint:testifylint // see above
		}

		groups := regexp.MustCompile(`\[\[Train [^\n]*\]\]`).FindString(problem)
		require.NotEmpty(t, groups, why)
		groups = "[[" + strings.Trim(groups, "[]") + "]]"
		require.True(t, strings.Contains(example, "  - "+groups+"\n"), "%s: %s is not the one-of of the example", why, groups) //nolint:testifylint // see above
	}

	for _, c := range []struct{ readme, prompt, example, title, people, us string }{
		{
			"README.md", filepath.Join("prompt", "en.md"), filepath.Join("example", "trains.yaml"),
			"**One train or the other.**", "  Us:\n  Market:\n", "Us",
		},
		{
			"README.fr.md", filepath.Join("prompt", "fr.md"), filepath.Join("example", "fr", "trains.yaml"),
			"**Un train ou l'autre.**", "  Nous:\n  Marché:\n", "Nous",
		},
	} {
		example, err := os.ReadFile(filepath.Join("..", c.example))
		require.NoError(t, err)

		// The README: the first snippet after the title of the paragraph.
		data, err := os.ReadFile(filepath.Join("..", c.readme))
		require.NoError(t, err)

		_, after, found := strings.Cut(string(data), c.title)
		require.True(t, found, c.readme)

		_, after, found = strings.Cut(after, "```yaml\n")
		require.True(t, found, c.readme)

		snippet, _, found := strings.Cut(after, "```")
		require.True(t, found, c.readme)
		require.Equal(t, 1, strings.Count(snippet, "\nrecruiters:\n"), c.readme)

		check(c.readme, "day: 08:00-19:00\nmax-gap: unlimited\n"+strings.Replace(snippet, "\nrecruiters:\n", "\nrecruiters:\n"+c.people, 1),
			string(example), 1)

		// The prompt: the entry of meet and the key, each between backquotes
		// in the paragraph of the two trains.
		data, err = os.ReadFile(filepath.Join("..", c.prompt))
		require.NoError(t, err)

		text := space.ReplaceAllString(string(data), " ")

		meet := regexp.MustCompile("`(meet: \\{[^`]*choice: train[^`]*)`").FindStringSubmatch(text)
		require.NotNil(t, meet, c.prompt)

		oneOf := regexp.MustCompile("`(one-of: \\[{3}[^`]*)`").FindStringSubmatch(text)
		require.NotNil(t, oneOf, c.prompt)

		var names []string
		for _, group := range regexp.MustCompile(`\[([^\[\]]+)\]`).FindAllStringSubmatch(oneOf[1], -1) {
			names = append(names, strings.Split(group[1], ", ")...)
		}

		require.Len(t, names, 4, c.prompt)

		check(c.prompt, "day: 08:00-19:00\nmax-gap: unlimited\n"+oneOf[1]+"\nrecruiters: {"+c.us+": , "+strings.Join(names, ": , ")+": }\n"+
			"candidates:\n  Step:\n    "+meet[1]+"\n    together: true\n    duration: 10m\n", string(example), 1)
	}
}

// The other places where the texts write the key are read too: the entry
// of the reference paragraph of the READMEs, and the two spans between
// quotes that the prompts tell a model to write.
func TestTheTextsWriteTheTimesOfAMeetingAsTheProgramReadsThem(t *testing.T) {
	t.Parallel()

	space := regexp.MustCompile(`\s+`)

	read := func(why, entry string, want []planning.Interval) {
		f, err := Parse([]byte("day: 08:00-19:00\nrecruiters: {Us: , Guide: }\ncandidates:\n  Visit:\n    meet: {Us: {}, Guide: " + entry + "}\n"))
		require.NoError(t, err, "%s: %s", why, entry)

		p, o, err := f.Problem("", "")
		require.NoError(t, err, "%s: %s", why, entry)
		require.NoError(t, p.Validate(o), why)
		require.Equal(t, want, p.Requests[1].Availability, "%s: %s", why, entry)
	}

	hours := func(from, to int) planning.Interval {
		return planning.Interval{Start: time.Duration(from) * time.Hour, End: time.Duration(to) * time.Hour}
	}

	for readme, title := range map[string]string{"README.md": "**The times of a meeting.**", "README.fr.md": "**Les heures d'une rencontre.**"} {
		data, err := os.ReadFile(filepath.Join("..", readme))
		require.NoError(t, err)

		_, after, found := strings.Cut(string(data), title)
		require.True(t, found, readme)

		paragraph, _, _ := strings.Cut(after, "\n\n")
		entry := regexp.MustCompile("`meet: \\{Guide: (\\{[^`]*\\})\\}`").FindStringSubmatch(space.ReplaceAllString(paragraph, " "))
		require.NotNil(t, entry, "%s: the entry of the paragraph", readme)

		read(readme, entry[1], []planning.Interval{hours(9, 12)})
	}

	for _, prompt := range []string{"en.md", "fr.md"} {
		data, err := os.ReadFile(filepath.Join("..", "prompt", prompt))
		require.NoError(t, err)

		entry := regexp.MustCompile("`(\\{availability: \"[^`]*\\})`").FindStringSubmatch(space.ReplaceAllString(string(data), " "))
		require.NotNil(t, entry, "%s: two spans between quotes", prompt)

		read(prompt, entry[1], []planning.Interval{hours(9, 10), hours(14, 15)})
	}
}

// What the comments of the example say of its steps is what the file
// writes: the three steps of a train and the two of the train home are
// required, and the visits are not.
func TestTheStepsOfTheTrainsOfTheExampleAreRequired(t *testing.T) {
	t.Parallel()

	for _, example := range []string{"trains.yaml", filepath.Join("fr", "trains.yaml")} {
		data, err := os.ReadFile(filepath.Join("..", "example", example))
		require.NoError(t, err)

		f, err := Parse(data)
		require.NoError(t, err, example)

		var required []bool
		for _, c := range f.Candidates {
			required = append(required, c.Value.Required)
		}

		require.Equal(t, []bool{true, true, true, false, false, false, false, true, true}, required, example)
	}
}
