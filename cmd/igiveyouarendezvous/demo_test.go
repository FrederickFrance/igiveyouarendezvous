package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The online demo runs the command without files: what it reads and writes
// stays in memory.
func TestRunInMemory(t *testing.T) {
	t.Parallel()

	problem, err := os.ReadFile(filepath.Join("..", "..", "example", "show.yaml"))
	require.NoError(t, err)

	var lines []string

	progress := &lineWriter{line: func(line string) { lines = append(lines, line) }}
	var bests, tables []string

	output, written, err := runInMemory(t.Context(),
		// the arguments of the demo, which draws its curves from the reports
		[]string{"-patience", "200ms", "-progress-json", "-objectives", "complete-candidates,day-end",
			"-out", "plan.json", "-rest", "rest.yaml", "-csv", "schedule.csv", "-csv-separator", ";"},
		string(problem), nil, progress, func(text, plan, table string) {
			require.Contains(t, text, "planned with the local search")
			require.True(t, json.Valid([]byte(plan)), plan)
			bests, tables = append(bests, plan), append(tables, table)
		})
	require.NoError(t, err)
	progress.Flush()

	require.NotEmpty(t, bests, "every better schedule, as it is found")
	require.JSONEq(t, written["plan.json"], bests[len(bests)-1], "the last one is the result")
	require.Equal(t, written["schedule.csv"], tables[len(tables)-1], "the table too")
	require.True(t, strings.HasPrefix(written["schedule.csv"], "\ufeffdate;start;end;candidate;recruiters;fixed\n"))

	require.Contains(t, output, "All meetings are planned.")
	require.NotEmpty(t, lines, "the progress, line by line")

	reports := 0

	for _, line := range lines { // the notes and the reports share the output
		if !strings.HasPrefix(line, "{") {
			continue
		}

		var report progressLine
		require.NoError(t, json.Unmarshal([]byte(line), &report), line)
		require.Len(t, report.Scores, 2, "the two objectives asked for")
		require.Equal(t, "complete-candidates", report.Scores[0].Objective)
		reports++
	}

	require.NotZero(t, reports, "the progress of the search, as the demo reads it")

	require.Contains(t, written["rest.yaml"], "candidates: {}")

	var plan struct {
		From       string                     `json:"from"`
		Candidates map[string]json.RawMessage `json:"candidates"`
	}

	require.NoError(t, json.Unmarshal([]byte(written["plan.json"]), &plan))
	require.Equal(t, "2026-11-16", plan.From)
	require.Len(t, plan.Candidates, 3)

	// Started from that plan, everything fixed: the same schedule.
	again, _, err := runInMemory(t.Context(), []string{"-patience", "100ms", "-start", "start.json", "-fix-all"},
		string(problem), map[string]string{"start.json": written["plan.json"]}, &lineWriter{line: func(string) {}}, nil)
	require.NoError(t, err)
	require.Equal(t, 3, strings.Count(again, "fixed\n"), again)

	_, _, err = runInMemory(t.Context(), []string{"-start", "missing.json"}, string(problem), nil, &lineWriter{line: func(string) {}}, nil)
	require.ErrorContains(t, err, "missing.json")
}

func TestLineWriter(t *testing.T) {
	t.Parallel()

	var lines []string

	w := &lineWriter{line: func(line string) { lines = append(lines, line) }}

	for _, part := range []string{"one\ntw", "o\n", "", "three\nfo", "ur"} {
		n, err := w.Write([]byte(part))
		require.NoError(t, err)
		require.Equal(t, len(part), n)
	}

	require.Equal(t, []string{"one", "two", "three"}, lines)

	w.Flush()
	require.Equal(t, []string{"one", "two", "three", "four"}, lines)
}

// The demo writes the values of its curves by their unit: the minutes as
// hours, the percents with their sign. A unit it does not know is written
// as a bare number, a share of 50 among counts of 50.
func TestTheDemoKnowsEveryUnit(t *testing.T) {
	t.Parallel()

	demo, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	for _, unit := range []string{"minutes", "percent"} {
		require.Regexp(t, `score\.unit [!=]== "`+unit+`"`, string(demo), "the demo does not write the unit %s", unit)
	}
}

// The demo lists the objectives by hand, in the order of AllObjectives, to
// give each a name in both languages. An objective the program knows and
// the demo does not cannot be ticked there, and nothing else would say so:
// four were missing for a while.
func TestTheDemoKnowsEveryObjective(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	text := string(data)
	start := strings.Index(text, "const objectives = [")
	require.NotEqual(t, -1, start, "the list of the objectives in app.js")

	end := strings.Index(text[start:], "];")
	require.NotEqual(t, -1, end)

	var listed []string
	for _, match := range regexp.MustCompile(`name: "([a-z-]+)"`).FindAllStringSubmatch(text[start:start+end], -1) {
		listed = append(listed, match[1])
	}

	var want []string
	for _, objective := range planning.AllObjectives() {
		want = append(want, objective.String())
	}

	require.Equal(t, want, listed, "the objectives of web/app.js, in the order of AllObjectives")
}

// The demo points to the prompt for an AI in the language of the page, and
// both prompts exist where it points.
func TestTheDemoLinksThePromptForAnAI(t *testing.T) {
	t.Parallel()

	app, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	page, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	require.NoError(t, err)

	// Counted rather than require.Contains, which would print both files.
	require.Equal(t, 1, strings.Count(string(page), `id="ai-prompt"`), "the link in index.html")
	require.Equal(t, 1, strings.Count(string(app), `prompt/${lang === "fr" ? "fr.md" : "en.md"}`),
		"the link follows the language")

	for _, name := range []string{"en.md", "fr.md"} {
		_, err := os.Stat(filepath.Join("..", "..", "prompt", name))
		require.NoError(t, err, "prompt/%s", name)
	}
}

// The demo shows the conclusion of the program in the language of the
// page, by recognising its lines: a line worded otherwise on either side
// simply disappears from the page, and nothing says so. Each conclusion
// the program prints is therefore looked for where the demo recognises
// it, with a text in both languages: present in the texts alone, the line
// was shown nowhere.
func TestTheDemoKnowsEveryConclusion(t *testing.T) {
	t.Parallel()

	demo, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	program, err := os.ReadFile("print.go")
	require.NoError(t, err)

	for _, line := range []string{
		"All meetings are planned.",
		"All the meetings that were needed are planned.",
		"To plan later:",
		"Guests who are not there:",
		"Optional meetings with a team, not held:",
		"Team members who are not there:",
		"Impossible, available at no time of the period:",
		"Impossible, never free together long enough:",
	} {
		require.Contains(t, string(program), line, "the program no longer prints this: the test is out of date")
		requireRecognised(t, string(demo), line)
	}

	// And nothing else is printed after the objectives without the demo
	// knowing: the lines of printLeft and printImpossible are those above.
	from := bytes.Index(program, []byte("func printLeft("))
	require.NotEqual(t, -1, from)

	printed := regexp.MustCompile(`Fprint(?:f|ln)\(w, "(?:\\n)?([A-Z][^"%\\]*[.:])`).FindAllSubmatch(program[from:], -1)
	require.NotEmpty(t, printed)

	for _, m := range printed {
		if bytes.HasPrefix(m[1], []byte("Journey shortened")) {
			continue // a note, shown with the text output
		}

		requireRecognised(t, string(demo), string(m[1]))
	}
}

// requireRecognised fails unless the demo recognises line, a line of the
// conclusion of the program, whole or as the start of one, and has a text
// for it in English and in French.
func requireRecognised(t *testing.T, demo, line string) {
	t.Helper()

	q := regexp.QuoteMeta(line)

	var key string

	for _, re := range []string{`line === "` + q + `"\) \{\s*return t\("(\w+)"\)`, `\["(\w+)", "` + q + `"\]`} {
		if m := regexp.MustCompile(re).FindStringSubmatch(demo); m != nil {
			key = m[1]

			break
		}
	}

	require.NotEmpty(t, key, "the demo does not recognise this line of the program: %q", line)
	require.Equal(t, 2, strings.Count(demo, "\n    "+key+":"), "the demo has no text for %q (%s) in both languages", line, key)
}

// A choice is named "one of A, B or C" in the lists of the conclusion, and
// the demo in French says "un parmi A, B ou C": the two must stay worded
// alike, or the choice stays in English on a French page.
func TestTheDemoTranslatesAChoice(t *testing.T) {
	t.Parallel()

	program, err := os.ReadFile("print.go")
	require.NoError(t, err)
	require.Contains(t, string(program), `"one of "+strings.Join(g.names[:n-1], ", ")+" or "+g.names[n-1]`)

	demo, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)
	require.Contains(t, string(demo), "/one of ([^(),]+(?:, [^(),]+)*) or ([^(),]+)/g")
	require.Contains(t, string(demo), "`un parmi ${first} ou ${last}`")
}

// The demo offers the examples that scripts/web.sh copies to the site, and
// nothing else: an example listed in the page and not copied is a button that
// loads nothing, and the one example added since was, until this test.
func TestTheDemoOffersTheExamplesItCopies(t *testing.T) {
	t.Parallel()

	app, err := os.ReadFile(filepath.Join("..", "..", "web", "app.js"))
	require.NoError(t, err)

	var offered []string
	for _, m := range regexp.MustCompile(`\{ file: "([a-z-]+)\.yaml"`).FindAllSubmatch(app, -1) {
		offered = append(offered, string(m[1]))
	}

	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "web.sh"))
	require.NoError(t, err)

	m := regexp.MustCompile(`(?m)^for example in ([a-z -]+); do$`).FindSubmatch(script)
	require.NotNil(t, m, "the loop over the examples in scripts/web.sh")

	copied := strings.Fields(string(m[1]))
	require.NotEmpty(t, offered)
	require.ElementsMatch(t, offered, copied)

	for _, name := range copied {
		for _, dir := range []string{"example", filepath.Join("example", "fr")} {
			require.FileExists(t, filepath.Join("..", "..", dir, name+".yaml"))
		}
	}
}

// The board of the demo, one row per recruiter or one per candidate, is
// data first (web/board.js), checked in Node by testdata/board_test.js. A
// machine without Node, and the tests built for WebAssembly, which cannot
// start a program, leave it to the continuous integration, whose machines
// have Node.
func TestTheBoardOfTheDemo(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "js" {
		t.Skip("no program to start from WebAssembly")
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	out, err := exec.CommandContext(t.Context(), node, "--test", filepath.Join("testdata", "board_test.js")).CombinedOutput()
	require.NoError(t, err, "%s", out)
}

// The page loads the board before the program that draws it.
func TestTheDemoLoadsTheBoard(t *testing.T) {
	t.Parallel()

	page, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	require.NoError(t, err)

	board := bytes.Index(page, []byte(`<script src="board.js" defer></script>`))
	app := bytes.Index(page, []byte(`<script src="app.js" defer></script>`))
	require.GreaterOrEqual(t, board, 0)
	require.Greater(t, app, board)
}

// An element of the page that starts hidden, and whose class the style sheet
// gives a display of its own, needs a rule to stay hidden: the display of
// the class beats the one the browser gives the attribute. The switch of the
// board by candidate showed its key in the rows by recruiter until this
// test, and the empty links of the downloads took their room before any
// schedule.
func TestTheHiddenPartsOfTheDemoStayHidden(t *testing.T) {
	t.Parallel()

	page, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	require.NoError(t, err)

	style, err := os.ReadFile(filepath.Join("..", "..", "web", "style.css"))
	require.NoError(t, err)

	shown := map[string]bool{} // the classes with a display other than none
	for _, m := range regexp.MustCompile(`(?m)^\.([a-z-]+) \{([^}]*)\}`).FindAllSubmatch(style, -1) {
		if d := regexp.MustCompile(`display: ([a-z-]+);`).FindSubmatch(m[2]); len(d) == 2 && string(d[1]) != "none" {
			shown[string(m[1])] = true
		}
	}

	checked := 0

	for _, m := range regexp.MustCompile(`<[a-z]+ [^>]*\bclass="([^"]+)"[^>]*\bhidden\b[^>]*>`).FindAllSubmatch(page, -1) {
		for class := range strings.FieldsSeq(string(m[1])) {
			if shown[class] {
				checked++

				require.Regexp(t, `(?s)\.`+class+`\[hidden\][^{]*\{\s*display: none;`, string(style), "the class %s, in %s", class, m[0])
			}
		}
	}

	require.Positive(t, checked)
}
