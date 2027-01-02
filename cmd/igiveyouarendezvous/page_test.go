package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const stay = `
from: 2027-06-01
to: 2027-06-02
day: 09:00-18:00
max-gap: unlimited
travel: {default: 10m, journeys: [[Harbour, Hill, 40m]]}
recruiters:
  Us:
  "<b>Guide</b> & Co":
  Friend: {availability: {2027-06-02: 09:00-10:00}}
candidates:
  Boat:
    place: Harbour
    duration: 1h
    availability: {2027-06-01: 09:00-10:00}
    meet: [Us, "<b>Guide</b> & Co"]
    together: true
  Castle:
    place: Hill
    duration: 1h
    availability: {2027-06-01: 12:00-13:00}
    meet: {Us: {}, Friend: {optional: true}}
    together: true
  Market:
    duration: 30m
    availability: {2027-06-02: 11:00-11:30}
    meet: [Us]
  Theatre:
    duration: 4h
    availability: {2027-06-02: 11:00-13:00}
    meet: [Us]
`

// node is an element of a page read back, or a text when it has no name.
type node struct {
	name, text string
	attrs      map[string]string
	children   []*node
}

// parsePage reads a page back as a browser does, near enough: the tags of a
// page of this program are closed but for those of the head.
func parsePage(t *testing.T, data []byte) *node {
	t.Helper()

	d := xml.NewDecoder(bytes.NewReader(data))
	d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity

	root := &node{}
	open := []*node{root}

	for {
		token, err := d.Token()
		if errors.Is(err, io.EOF) {
			require.Len(t, open, 1, "every tag closed")

			return root
		}

		require.NoError(t, err)

		in := open[len(open)-1]

		switch token := token.(type) {
		case xml.StartElement:
			n := &node{name: token.Name.Local, attrs: map[string]string{}}
			for _, a := range token.Attr {
				n.attrs[a.Name.Local] = a.Value
			}

			in.children = append(in.children, n)
			open = append(open, n)
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			in.children = append(in.children, &node{text: string(token)})
		}
	}
}

// walk calls f with n and everything under it, in order.
func (n *node) walk(f func(*node)) {
	f(n)

	for _, c := range n.children {
		c.walk(f)
	}
}

// words returns the text under n, one space between the words.
func (n *node) words() string {
	var words []string

	n.walk(func(c *node) { words = append(words, strings.Fields(c.text)...) })

	return strings.Join(words, " ")
}

// find returns the elements of that name under n, in order.
func find(n *node, name string) []*node {
	var out []*node

	n.walk(func(c *node) {
		if c.name == name {
			out = append(out, c)
		}
	})

	return out
}

func attribute(n *node, name string) (string, bool) {
	value, ok := n.attrs[name]

	return value, ok
}

// pageOf runs the command with flags on a problem, and returns its page, as
// written and read back.
func pageOf(t *testing.T, problem string, flags ...string) (string, *node) {
	t.Helper()

	var out, errs bytes.Buffer

	dir := t.TempDir()
	path := filepath.Join(dir, "page.html")
	args := append([]string{"-workers", "1", "-iterations", "300", "-patience", "0", "-page", path}, flags...)
	require.NoError(t, run(t.Context(), append(args, file(t, dir, "p.yaml", problem)), nil, &out, &errs), errs.String())

	data, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(data), parsePage(t, data)
}

// read writes the text of a page as lines: one per heading, line of the
// list and paragraph.
func read(n *node) []string {
	var out []string

	n.walk(func(c *node) {
		if c.name == "h2" || c.name == "li" || c.name == "p" {
			out = append(out, c.words())
		}
	})

	return out
}

// The page tells the schedule day by day, with the places, the journeys
// and the free time of the people who hold every appointment, and what is
// left. A name of the file is text, whatever it looks like.
func TestThePageTellsTheScheduleDayByDay(t *testing.T) {
	t.Parallel()

	text, doc := pageOf(t, stay, "-page-title", "A stay <here>")

	require.NotContains(t, text, "<b>Guide")
	require.NotContains(t, text, "<here>")

	pages := find(doc, "main")
	require.Len(t, pages, 1+3+4, "everybody, three recruiters and four candidates")

	require.Equal(t, []string{
		"Tuesday 1 June 2027",
		"09:00-10:00 Boat with Us, <b>Guide</b> & Co Harbour",
		"Journey 40 min · Free time 1h20",
		"12:00-13:00 Castle with Us Hill",
		"Wednesday 2 June 2027",
		"11:00-11:30 Market with Us",
		"Not planned", "Theatre Us",
		"Guests who are not there", "Castle Friend",
	}, read(pages[0]))

	for i, p := range pages {
		_, hidden := attribute(p, "hidden")
		require.Equal(t, i > 0, hidden, "page %d: the first alone is shown", i)
	}

	// The list at the top has every page, by its number, and is hidden
	// until the script runs.
	options := find(doc, "option")
	require.Len(t, options, len(pages))

	for i, o := range options {
		value, _ := attribute(o, "value")
		id, _ := attribute(pages[i], "id")
		require.Equal(t, id, value)
	}

	_, hidden := attribute(find(doc, "nav")[0], "hidden")
	require.True(t, hidden)

	groups := find(doc, "optgroup")
	require.Len(t, groups, 2)
	require.Len(t, find(groups[0], "option"), 3, "the recruiters")
	require.Len(t, find(groups[1], "option"), 4, "the candidates")

	require.Equal(t, "A stay <here>", find(doc, "h1")[0].words())
	require.Equal(t, "A stay <here>", find(doc, "title")[0].words())
	require.Contains(t, text, `<p class="period">Tuesday 1 June 2027 to Wednesday 2 June 2027</p>`)
}

// The page loads nothing: no address in it, no picture, no style or script
// of another file.
func TestThePageLoadsNothing(t *testing.T) {
	t.Parallel()

	text, doc := pageOf(t, stay)
	require.NotRegexp(t, `(?i)https?:|//[a-z]|url\(|@import`, text)

	doc.walk(func(n *node) {
		for _, name := range []string{"src", "href"} {
			_, has := attribute(n, name)
			require.False(t, has, "%s of <%s>", name, n.name)
		}
	})
}

// The page of somebody is theirs alone: it holds their appointments and
// what is left of theirs, and names nobody else but those they meet, so
// that it can be sent to them. Their own name is not among whom they meet.
func TestThePageOfSomebodyIsTheirsAlone(t *testing.T) {
	t.Parallel()

	text, doc := pageOf(t, stay, "-page-for", "<b>Guide</b>  & Co")
	require.Equal(t, []string{"<b>Guide</b> & Co", "Tuesday 1 June 2027", "09:00-10:00 Boat with Us Harbour"}, read(find(doc, "main")[0]))
	require.Len(t, find(doc, "main"), 1)
	require.Empty(t, find(doc, "nav"))
	require.Empty(t, find(doc, "script"))

	for _, other := range []string{"Castle", "Market", "Theatre", "Friend"} {
		require.NotContains(t, text, other)
	}

	// A candidate: whom they meet comes first, and not their own name.
	_, doc = pageOf(t, stay, "-page-for", "Boat")
	require.Equal(t, []string{"Boat", "Tuesday 1 June 2027", "09:00-10:00 Us, <b>Guide</b> & Co Harbour"}, read(find(doc, "main")[0]))

	// Nothing for them: said, with what is left.
	_, doc = pageOf(t, stay, "-page-for", "Theatre")
	require.Equal(t, []string{"Theatre", "No appointment.", "Not planned", "Theatre Us"}, read(find(doc, "main")[0]))

	_, doc = pageOf(t, stay, "-page-for", "Friend")
	require.Equal(t, []string{"Friend", "No appointment.", "Guests who are not there", "Castle"}, read(find(doc, "main")[0]))
}

// In French, the words and the dates are French, the names those of the
// file.
func TestThePageSpeaksFrench(t *testing.T) {
	t.Parallel()

	_, doc := pageOf(t, stay, "-page-lang", "fr")
	require.Equal(t, []string{
		"mardi 1er juin 2027",
		"09:00-10:00 Boat avec Us, <b>Guide</b> & Co Harbour",
		"Trajet 40 min · Temps libre 1h20",
		"12:00-13:00 Castle avec Us Hill",
		"mercredi 2 juin 2027",
		"11:00-11:30 Market avec Us",
		"Pas planifié", "Theatre Us",
		"Invités absents", "Castle Friend",
	}, read(find(doc, "main")[0]))
	require.Equal(t, "Planning", find(doc, "h1")[0].words())
	require.Equal(t, "du mardi 1er juin 2027 au mercredi 2 juin 2027", find(find(doc, "header")[0], "p")[0].words())

	lang, _ := attribute(find(doc, "html")[0], "lang")
	require.Equal(t, "fr", lang)
}

// Every date of the year is written right in French, and in both languages
// the day of the week is that of the date.
func TestTheDatesOfThePage(t *testing.T) {
	t.Parallel()

	fr, en := wordsOf("fr"), wordsOf("en")
	months := map[string]bool{}

	for d := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == 2028; d = d.AddDate(0, 0, 1) {
		pe := period{dates: []string{d.Format(time.DateOnly)}}
		text := fr.day(pe, 0)
		require.Regexp(t, `^(lundi|mardi|mercredi|jeudi|vendredi|samedi|dimanche) (1er|[2-9]|[12]\d|3[01]) \p{L}+ 2028$`, text)
		months[strings.Fields(text)[2]] = true

		require.Equal(t, d.Format("Monday 2 January 2006"), en.day(pe, 0))
	}

	require.Len(t, months, 12)
	require.Equal(t, "samedi 1er janvier 2028", fr.day(period{dates: []string{"2028-01-01"}}, 0))
	require.Equal(t, "mardi 29 février 2028", fr.day(period{dates: []string{"2028-02-29"}}, 0))
	require.Empty(t, fr.day(period{}, 0), "a day without date")
}

// Without somebody who holds every appointment there is no journey to tell
// on everybody's page; there is on the page of a person. A day without date
// has no heading, a choice nobody made is told with its alternatives, and
// two appointments at once, at two desks, have no time between them.
func TestTheJourneysAreThoseOfSomebody(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-12:00
max-gap: unlimited
duration: 1h
travel: {default: 0m, journeys: [[A, B, 1h]]}
recruiters: {Ann: , Bob: {availability: 09:00-10:00}, Stand: {desks: 2, availability: 09:00-10:00}}
candidates:
  One: {place: A, availability: 09:00-10:00, meet: [Ann]}
  Two: {place: B, availability: 11:00-12:00, meet: [Ann]}
  Three: {availability: 09:00-10:00, meet: [Stand]}
  Four: {availability: 09:00-10:00, meet: [Stand]}
  Five: {availability: 10:00-11:00, meet: {Bob: {choice: x}, Stand: {choice: x}}}
`

	_, doc := pageOf(t, problem)
	pages := find(doc, "main")

	for _, line := range read(pages[0]) {
		require.NotContains(t, line, "Journey")
	}

	require.Empty(t, find(find(doc, "header")[0], "p"), "no period")
	require.Len(t, find(pages[1], "h2"), 1, "her name: no date, and nothing left")
	require.Contains(t, read(pages[0]), "Five one of Bob or Stand")
	require.Equal(t, []string{"Ann", "09:00-10:00 One A", "Journey 1h00", "11:00-12:00 Two B"}, read(pages[1]))
	require.Regexp(t, `^Stand 09:00-10:00 (Three|Four) \(desk [12]\) 09:00-10:00 (Three|Four) \(desk [12]\) Not planned Five one of several$`,
		strings.Join(read(pages[3]), " "))
}

// The flags of the page are checked before anything is planned.
func TestTheFlagsOfThePage(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "p.yaml", stay)
	page := filepath.Join(dir, "page.html")

	for want, args := range map[string][]string{
		`-page-lang: "de" is "en" or "fr"`:                        {"-page", page, "-page-lang", "de", problem},
		`-page-lang: "FR" is "en" or "fr"`:                        {"-page", page, "-page-lang", "FR", problem},
		"which is not asked for":                                  {"-page-for", "Boat", problem},
		"-page-for: whose page?":                                  {"-page", page, "-page-for", "", problem},
		"-page-for: whose page? a recruiter or a candidate":       {"-page", page, "-page-for", " ", problem},
		"-page-for, -page-title and -page-lang are of the page":   {"-page-title", "x", problem},
		"of the page of -page":                                    {"-page-lang", "fr", problem},
		"-page-for: nobody is called Zoe, neither a recruiter no": {"-page", page, "-page-for", "Zoe", problem},
		"would write over the problem file":                       {"-page", problem, problem},
		"-csv and -page write the same file":                      {"-page", page, "-csv", page, problem},
	} {
		var out, errs bytes.Buffer

		started := time.Now()
		require.ErrorContains(t, run(t.Context(), args, nil, &out, &errs), want)
		require.Less(t, time.Since(started), 5*time.Second, "told before the search")
		require.NoFileExists(t, page)
	}
}

// The demo gets the page of every better schedule, for the one kept when it
// is stopped, and of the last, in its language.
func TestTheDemoGetsThePage(t *testing.T) {
	t.Parallel()

	var pages []string

	_, files, err := runInMemory(t.Context(),
		[]string{"-workers", "1", "-iterations", "300", "-patience", "0", "-page", "schedule.html", "-page-lang", "fr"}, stay, nil, &bytes.Buffer{},
		func(_, _, _, page string) { pages = append(pages, page) })
	require.NoError(t, err)
	require.NotEmpty(t, pages)
	require.Contains(t, files["schedule.html"], "mardi 1er juin 2027")
	require.Equal(t, files["schedule.html"], pages[len(pages)-1])

	app, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)
	require.Contains(t, string(app), `"-page", "schedule.html", "-page-lang", lang, "-ics", "schedule.ics");`)
	require.Regexp(t, `best = \{[^}]*page: files\["schedule\.html"\]`, string(app))
	require.Regexp(t, `best = \{[^}]*page: message\.page`, string(app))
}

// Ways gives the shortest journey, through other places when it is shorter,
// and none where there is nothing to tell.
func TestWays(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Candidates: []planning.Candidate{{Name: "a", Place: "A"}, {Name: "b", Place: "B"}, {Name: "c", Place: "C"}, {Name: "d", Place: "D"}},
		Travel: planning.Travel{Journeys: []planning.Journey{
			{From: "A", To: "B", Duration: time.Hour}, {From: "B", To: "C", Duration: time.Hour}, {From: "A", To: "C", Duration: 3 * time.Hour},
		}},
	}
	ways := p.Ways()

	for pair, want := range map[[2]string]time.Duration{
		{"A", "B"}: time.Hour, {"C", "A"}: 2 * time.Hour, {"A", "A"}: 0, {"", "A"}: 0, {"A", "Nowhere"}: 0, {"A", "D"}: 0,
	} {
		require.Equal(t, want, ways(pair[0], pair[1]), strconv.Quote(pair[0]+" "+pair[1]))
	}
}

// Somebody who holds two appointments at once, at two desks, is free when
// the last of them ends, whichever began last.
func TestNobodyIsFreeWhileTheyMeetSomebody(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-13:00
recruiters: {Stand: {desks: 2}}
candidates:
  Long: {duration: 2h, availability: 09:00-11:00, meet: [Stand]}
  Early: {duration: 30m, availability: 09:00-09:30, meet: [Stand]}
  Late: {duration: 30m, availability: 12:00-12:30, meet: [Stand]}
`

	_, doc := pageOf(t, problem, "-page-for", "Stand")

	var free []string

	for _, line := range read(find(doc, "main")[0]) {
		if strings.Contains(line, "Free") {
			free = append(free, line)
		}
	}

	require.Equal(t, []string{"Free time 1h00"}, free, "from eleven, not from half past nine")
}

// Half an hour between two appointments is told, and less is not.
func TestTheShortestFreeTimeIsHalfAnHour(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-13:00
duration: 30m
recruiters: {Ann: }
candidates:
  One: {availability: 09:00-09:30, meet: [Ann]}
  Two: {availability: 10:00-10:30, meet: [Ann]}
  Three: {availability: 10:55-11:25, meet: [Ann]}
`

	_, doc := pageOf(t, problem, "-page-for", "Ann")
	require.Equal(t, []string{"Ann", "09:00-09:30 One", "Free time 30 min", "10:00-10:30 Two", "10:55-11:25 Three"}, read(find(doc, "main")[0]))
}

// Whoever is a recruiter and a candidate under one name has one page, with
// their appointments on both sides, and is once in the list.
func TestSomebodyOnBothSidesHasOnePage(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-12:00
duration: 30m
recruiters: {Ada: {availability: 11:00-11:30}, Ben: {availability: 09:30-10:00}}
candidates:
  Ada: {meet: [Ben]}
  Cleo: {meet: [Ada]}
`

	want := []string{"Ada", "09:30-10:00 Ben", "Free time 1h00", "11:00-11:30 Cleo"}

	_, doc := pageOf(t, problem, "-page-for", "Ada")
	require.Equal(t, want, read(find(doc, "main")[0]))

	_, doc = pageOf(t, problem)
	require.Len(t, find(doc, "main"), 1+3, "everybody, Ada, Ben and Cleo")
	require.Equal(t, want, read(find(doc, "main")[1]))

	groups := find(doc, "optgroup")
	require.Len(t, groups, 2)
	require.Equal(t, "Ada Ben", groups[0].words())
	require.Equal(t, "Cleo", groups[1].words())
}

// What a schedule leaves of the teams is on the page too: the members who
// are not there, and the optional meetings that were not held. On the page
// of a recruiter, a candidate who had a choice is named with that alone:
// who else they could meet is no business of the recruiter.
func TestThePageTellsWhatIsLeftOfTheTeams(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-10:00
duration: 1h
objectives: [meetings]
recruiters:
  Ann:
  Bob: {availability: none}
  Eve: {availability: none}
teams:
  Crew: {members: [Ann, Bob], required: [Ann]}
candidates:
  Zoe: {meet: [Crew]}
  Will: {meet: {Bob: {choice: x}, Eve: {choice: x}}}
`

	text, doc := pageOf(t, problem, "-page-for", "Bob")
	require.Equal(t, []string{"Bob", "No appointment.", "Not planned", "Will one of several", "Team members who are not there", "Zoe"}, read(find(doc, "main")[0]))
	require.NotContains(t, text, "Eve")

	_, doc = pageOf(t, problem, "-page-lang", "fr", "-page-title", "  ")
	require.Contains(t, strings.Join(read(find(doc, "main")[0]), "|"), "Pas planifié|Will un parmi Bob et Eve|Membres d'équipe absents|Zoe Bob")
	require.Equal(t, "Planning", find(doc, "h1")[0].words(), "a blank title is none")
}

// The interview of a panel that is not planned is left on the page of each
// of its members: the one asked for, and the one who comes along.
func TestWhatIsLeftIsToldToThoseWhoComeAlong(t *testing.T) {
	t.Parallel()

	const problem = `
day: 09:00-10:00
duration: 1h
objectives: [meetings]
recruiters:
  Ann:
  Bob: {availability: none}
  Eve:
panels:
  Duo: {members: [Bob, Eve]}
candidates:
  Will: {meet: [Duo]}
`

	for who, want := range map[string][]string{
		"Bob": {"Bob", "No appointment.", "Not planned", "Will"},
		"Eve": {"Eve", "No appointment.", "Not planned", "Will"},
		"Ann": {"Ann", "No appointment."},
	} {
		_, doc := pageOf(t, problem, "-page-for", who)
		require.Equal(t, want, read(find(doc, "main")[0]), who)
	}
}
