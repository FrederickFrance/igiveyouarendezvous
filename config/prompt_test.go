package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The prompts for an AI say how to write a trip, in both languages: each
// of the five things is there, the meal they give as an example is a file
// the program reads as one meeting with a choice of two places, and the
// error they quote is the one the search ends on when the steps of a train
// are written at once, with no pause of the group between them.
func TestThePromptsSayHowToWriteATrip(t *testing.T) {
	t.Parallel()

	meal := regexp.MustCompile("`(meet: \\{[^`]*choice:[^`]*place:[^`]*\\}\\})`")
	space := regexp.MustCompile(`\s+`)

	for _, ex := range []struct {
		file, us, station, town string
		titles                  []string
	}{
		{"en.md", "Us", "Station", "Old town", []string{
			"**A train that leaves at an hour is three candidates, not one.**",
			"**One recruiter for each town, who says when the group is there.**",
			"**A meal has a place, like a visit.**",
			"**Coming back to the hotel at night is a candidate too**",
			"**A choice between several trains does not tie a departure to its\n  arrival**",
		}},
		{"fr.md", "Nous", "Gare", "Vieille ville", []string{
			"**Un train qui part à une heure, c'est trois ",
			"**Un recruteur par ville, qui dit quand le groupe y est.**",
			"**Un repas a un lieu, comme une visite.**",
			"**Le retour à l'hôtel le soir est un candidat lui aussi**",
			"**Un choix entre plusieurs trains ne relie pas un départ à son\n  arrivée**",
		}},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "prompt", ex.file))
		require.NoError(t, err)

		text := string(raw)

		for _, title := range ex.titles {
			require.Contains(t, text, title, ex.file)
		}

		require.Contains(t, text, "`required, and left out of the schedule`", ex.file)
		require.Contains(t, text, "`together: true`", ex.file)

		// The meal of the prompt, written into a file as it is given.
		m := meal.FindStringSubmatch(text)
		require.NotNil(t, m, "%s: the meal with a choice of places", ex.file)

		snippet := space.ReplaceAllString(m[1], " ")

		var names []string
		for _, part := range regexp.MustCompile(`([^{},:]+): \{choice:`).FindAllStringSubmatch(snippet, -1) {
			names = append(names, strings.TrimSpace(part[1]))
		}

		require.Len(t, names, 2, "%s: %s", ex.file, snippet)

		f, err := Parse([]byte("travel:\n  journeys:\n    - [" + ex.station + ", " + ex.town + ", 12m]\n" +
			"recruiters:\n  " + ex.us + ":\n  " + names[0] + ":\n  " + names[1] + ":\n" +
			"candidates:\n  Lunch:\n    " + snippet + "\n    together: true\n"))
		require.NoError(t, err, "%s: %s", ex.file, snippet)

		p, o, err := f.Problem("", "")
		require.NoError(t, err, "%s: %s", ex.file, snippet)
		require.NoError(t, p.Validate(o))

		s, err := planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 200})
		require.NoError(t, err)
		require.Len(t, s.Interviews, 1, "%s: one meal, the group with one of the two tables", ex.file)
		require.Len(t, s.Interviews[0].Recruiters, 2)
	}

	// The error quoted, on the trip of the examples with the platform
	// ending when the ride starts.
	raw, err := os.ReadFile(filepath.Join("..", "example", "trip.yaml"))
	require.NoError(t, err)

	const apart, atOnce = "availability: {2027-12-14: 09:05-09:15}", "availability: {2027-12-14: 09:10-09:20}"
	require.Equal(t, 1, strings.Count(string(raw), apart))

	f, err := Parse([]byte(strings.Replace(string(raw), apart, atOnce, 1)))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	_, err = planning.Search(t.Context(), p, o, planning.SearchOptions{Seed: 1, Workers: 1, Iterations: 200})
	require.ErrorContains(t, err, "required, and left out of the schedule")
}
