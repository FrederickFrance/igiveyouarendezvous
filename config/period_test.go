package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A period is a year at most, the longest the planning takes. One to the
// last date that can be written is refused at once, by its length, rather
// than listed day after day: the day after it, 10000-01-01, comes before it
// in the order of the strings, and the list would never end.
func TestAPeriodIsAYearAtMost(t *testing.T) {
	t.Parallel()

	dates, err := Period("2028-01-01", "2028-12-31")
	require.NoError(t, err, "a leap year is 366 days")
	require.Len(t, dates, planning.MaxDays)

	_, err = Period("2027-01-01", "2028-01-02")
	require.ErrorContains(t, err, "is 367 days long: 366 at most")

	done := make(chan error, 1)

	go func() {
		_, err := Period("2026-01-01", "9999-12-31")
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorContains(t, err, "366 at most")
	case <-time.After(10 * time.Second):
		require.FailNow(t, "the period to 9999-12-31 is still being listed")
	}
}

// What a file holds is read whole, or refused: a second document is not
// left unread; and a YAML file written on one line, in the flow style, is read as YAML,
// though it starts with "{" as JSON does.
func TestAFileIsReadWholeOrRefused(t *testing.T) {
	t.Parallel()

	_, err := Parse([]byte("recruiters: {R: }\ncandidates: {A: {meet: [R]}}\n---\ncandidates: {B: {meet: [R]}}\n"))
	require.EqualError(t, err, "line 3: a second document: a file holds one, the problem or the plan")

	for _, end := range []string{"---\n", "---\n# the end\n", "---\n...\n", "---\n---\n"} {
		_, err = Parse([]byte("recruiters: {R: }\ncandidates: {A: {meet: [R]}}\n" + end))
		require.NoError(t, err, "an empty document after it: %q", end)
	}

	// Nor before it: the document with content is the file.
	for _, start := range []string{"---\n", "---\n---\n", "# a problem\n---\n---\n"} {
		f, err := Parse([]byte(start + "recruiters: {R: }\ncandidates: {A: {meet: [R]}}\n"))
		require.NoError(t, err, "an empty document before it: %q", start)
		require.Len(t, f.Candidates, 1, "%q", start)
	}

	_, err = Parse([]byte("---\n---\nrecruiters: {R: }\n---\ncandidates: {B: }\n"))
	require.EqualError(t, err, "line 4: a second document: a file holds one, the problem or the plan")

	f, err := Parse([]byte("{recruiters: {R: }, candidates: {A: {meet: [R]}}}\n"))
	require.NoError(t, err)
	require.Len(t, f.Candidates, 1)

	_, err = Parse([]byte(`{"recruiters": {"R": {}}, "candidates": {"A": {"meet": ["R"]}}}`))
	require.NoError(t, err, "JSON is JSON")

	_, err = Parse([]byte(`{"recruiters": {"R": {}}, `))
	require.Error(t, err, "neither")
}

// A duration of nothing is no default: "duration: 0" is refused where it
// is the length of the interviews, of the file, of a recruiter or of a
// candidate, left out being how the default is asked for. And an optional
// guest is true or false, which the error says.
func TestAFileSaysWhatItMeans(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"duration: 0\nrecruiters: {R: }\ncandidates: {A: {meet: [R]}}\n":                 "line 1: a duration of 0: give the length of the interviews, or leave duration out for the default",
		"recruiters: {R: {duration: 0m}}\ncandidates: {A: {meet: [R]}}\n":                "line 1: a duration of 0m: give the length",
		"recruiters: {R: }\ncandidates: {A: {meet: [R], duration: 0}}\n":                 "line 2: a duration of 0: give the length",
		"recruiters: {R: , S: }\ncandidates: {A: {meet: {R: {}, S: {optional: yes}}}}\n": "line 2: S: optional is true or false",
	} {
		_, err := Parse([]byte(text))
		require.ErrorContains(t, err, want, text)
	}
}

// A duration longer than the longest period is refused: a number of
// minutes large enough went round to a negative duration.
func TestADurationIsShorterThanTheLongestPeriod(t *testing.T) {
	t.Parallel()

	d, err := ParseDuration("527040") // 366 days, in minutes
	require.NoError(t, err)
	require.Equal(t, time.Duration(planning.MaxDays)*planning.DayLength, d)

	for _, s := range []string{"527041", "999999999999999", "9000h"} {
		_, err := ParseDuration(s)
		require.ErrorContains(t, err, "is longer than the longest period, 366 days", s)
	}
}

// "Léa" typed with an é, or with an e and its accent, is one name: Léa is
// met under either, and is not named twice.
func TestANameIsOneWhateverItsAccentsAreMadeOf(t *testing.T) {
	t.Parallel()

	composed, decomposed := "Léa", "Léa"
	require.NotEqual(t, composed, decomposed)
	require.Equal(t, NormalizeName(composed), NormalizeName(decomposed))

	f, err := Parse([]byte("recruiters: {" + composed + ": }\ncandidates: {Ana: {meet: [" + decomposed + "]}}\n"))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))
	require.Equal(t, composed, p.Recruiters[p.Requests[0].Recruiter].Name)

	_, err = Parse([]byte("recruiters: {" + composed + ": , " + decomposed + ": }\ncandidates: {}\n"))
	require.ErrorContains(t, err, "is already given", "one recruiter, named twice")
}

// A choice is one whatever its accents are made of too: Ana meets Ada or
// Bruno, once, the choice "café" typed both ways.
func TestAChoiceIsOneWhateverItsAccentsAreMadeOf(t *testing.T) {
	t.Parallel()

	composed, decomposed := "café", "café"
	f, err := Parse([]byte("recruiters: {Ada: , Bruno: , Cleo: }\ncandidates:\n  Ana: {meet: {Ada: {choice: " +
		composed + "}, Bruno: {choice: \" " + decomposed + " \"}, Cleo: 1}}\n"))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	choices := map[int]bool{}

	for _, r := range p.Requests {
		if p.Recruiters[r.Recruiter].Name != "Cleo" {
			require.NotZero(t, r.Choice, p.Recruiters[r.Recruiter].Name)
			choices[r.Choice] = true
		}
	}

	require.Len(t, choices, 1, "Ada or Bruno, one choice")
}
