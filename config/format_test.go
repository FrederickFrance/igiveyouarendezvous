package config

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func TestFormatOf(t *testing.T) {
	t.Parallel()

	require.Equal(t, JSON, FormatOf("dir/plan.JSON"))
	require.Equal(t, YAML, FormatOf("problem.yaml"))
	require.Equal(t, YAML, FormatOf("problem.yml"))
	require.Equal(t, YAML, FormatOf("problem"))
}

func TestParseJSONKeepsOrderAndLines(t *testing.T) {
	t.Parallel()

	doc, err := parse([]byte("\xef\xbb\xbf{\n  \"b\": 1,\n  \"a\": [true, null, 2.5, \"x\\/y\"],\n\t\"c\": {}\n}\n"))
	require.NoError(t, err)

	root := doc.Content[0]
	require.Equal(t, yaml.MappingNode, root.Kind)
	require.Len(t, root.Content, 6)

	b, a, c := root.Content[0], root.Content[2], root.Content[4]
	require.Equal(t, []string{"b", "a", "c"}, []string{b.Value, a.Value, c.Value})
	require.Equal(t, []int{2, 3, 4}, []int{b.Line, a.Line, c.Line})

	list := root.Content[3]
	require.Equal(t, yaml.FlowStyle, list.Style, "a list of scalars stays on one line in YAML")
	require.Equal(t, []string{"!!bool", "!!null", "!!float", "!!str"},
		[]string{list.Content[0].Tag, list.Content[1].Tag, list.Content[2].Tag, list.Content[3].Tag})
	require.Equal(t, "x/y", list.Content[3].Value, "an escape YAML does not know")
	require.Equal(t, "!!int", root.Content[1].Tag)
}

func TestParseJSONErrors(t *testing.T) {
	t.Parallel()

	for text, msg := range map[string]string{
		"{\n\"a\": 1,\n\"a\": 2}": `line 3: "a" is given twice`,
		`{"a": 1} {"b": 2}`:       "unexpected text after the end",
		"{\n\"a\": [1,\n}":        "line 3",
		`{"a": `:                  "line 1",
		`{"a" 1}`:                 "line 1",
	} {
		_, err := parse([]byte(text))
		require.ErrorContains(t, err, msg, text)
	}
}

func TestParseYAML(t *testing.T) {
	t.Parallel()

	doc, err := parse([]byte("# nothing\n"))
	require.NoError(t, err)
	require.Equal(t, yaml.MappingNode, doc.Content[0].Kind, "an empty document is an empty mapping")

	doc, err = parse(nil)
	require.NoError(t, err)
	require.Equal(t, yaml.MappingNode, doc.Content[0].Kind)

	_, err = parse([]byte("a: [1\n"))
	require.Error(t, err)

	doc, err = parse([]byte("[1, 2]"))
	require.NoError(t, err, "a list starts like YAML")
	require.Equal(t, yaml.SequenceNode, doc.Content[0].Kind)
}

func TestCheckKeys(t *testing.T) {
	t.Parallel()

	sh := shape{"a": nil, "people": {"*": {"age": nil, "pets": {"name": nil}}}}

	for text, msg := range map[string]string{
		"a: 1\nb: 2":                                   `line 2: unknown key "b" in the top level (known: a, people)`,
		"people:\n  Ann:\n    agee: 3":                 `line 3: unknown key "agee" in people > Ann (known: age, pets)`,
		"people:\n  Ann:\n    pets:\n      - nom: Rex": `line 4: unknown key "nom" in people > Ann > pets (known: name)`,
	} {
		doc, err := parse([]byte(text))
		require.NoError(t, err)
		require.EqualError(t, checkKeys(doc.Content[0], sh, ""), msg, text)
	}

	doc, err := parse([]byte("a: {free: 1}\npeople:\n  Ann:\n  Bob: {age: 3, pets: [{name: Rex}]}"))
	require.NoError(t, err)
	require.NoError(t, checkKeys(doc.Content[0], sh, ""))
}

func TestWriteJSON(t *testing.T) {
	t.Parallel()

	doc, err := parse([]byte(`# a comment
b: 0x1F
a: [x, "1", 2, true, ~, <&>]
c: {}
d: []
e:
  - {f: 1, g: [h]}
  - k: v
alias: &x {y: 1}
ref: *x
`))
	require.NoError(t, err)

	inline := doc.Content[0].Content[9].Content[0]
	require.Equal(t, yaml.FlowStyle, inline.Style&yaml.FlowStyle)

	var b bytes.Buffer
	require.NoError(t, write(&b, doc, JSON))
	require.JSONEq(t, `{"b": "0x1F", "a": ["x", "1", 2, true, null, "<&>"], "c": {}, "d": [],
		"e": [{"f": 1, "g": ["h"]}, {"k": "v"}], "alias": {"y": 1}, "ref": {"y": 1}}`, b.String())
	require.Contains(t, b.String(), `"a": ["x", "1", 2, true, null, "<&>"]`, "a list of scalars on one line, no HTML escapes")
	require.Contains(t, b.String(), `{"f": 1, "g": ["h"]}`, "a flow mapping on one line")
	require.True(t, json.Valid(b.Bytes()))

	// Read back, the order is kept.
	back, err := parse(b.Bytes())
	require.NoError(t, err)
	require.Equal(t, "b", back.Content[0].Content[0].Value)

	var y bytes.Buffer
	require.NoError(t, write(&y, back, YAML))
	require.Contains(t, y.String(), `a: [x, "1", 2, true, null, <&>]`)
}

func TestWriteKeepsYAMLComments(t *testing.T) {
	t.Parallel()

	text := "# head\n\na: 1 # one\n# before b\nb: [x, y]\n"

	doc, err := parse([]byte(text))
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, write(&b, doc, YAML))
	require.Equal(t, text, b.String())
}

// A long line is written whole, as it was read: with yaml v4, the encoder
// of the v3 defaults folds the lines at 80 characters, and the juries of
// example/defences.yaml came back cut in two in the file of the next day.
func TestWriteKeepsLongLinesWhole(t *testing.T) {
	t.Parallel()

	text := "panels:\n  Jury Monday: {members: [Ada, Bruno, Chloé], availability: {2026-06-15: '08:30-16:30'}, place: Room 101}\n" +
		"objectives: [priorities, urgency, meetings, recruiters, recruiter-half-days, interviews, recruiter-span] # the order\n"

	doc, err := parse([]byte(text))
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, write(&b, doc, YAML))
	require.Equal(t, text, b.String())
}

func TestWriteRejectsUnknownNodes(t *testing.T) {
	t.Parallel()

	var b bytes.Buffer
	require.Error(t, write(&b, mapping(scalar("a"), &yaml.Node{}), JSON))
}

func TestNodeBuilders(t *testing.T) {
	t.Parallel()

	n := mapping(scalar("name"), scalar("true"), scalar("n"), number(3), scalar("ok"), boolean(true),
		scalar("date"), plain("2026-11-03"), scalar("who"), names([]string{"a", "1"}), scalar("deep"), list(mapping()))

	var b bytes.Buffer
	require.NoError(t, write(&b, n, YAML))
	require.Equal(t, "name: \"true\"\nn: 3\nok: true\ndate: 2026-11-03\nwho: [a, \"1\"]\ndeep:\n  - {}\n", b.String())
}

// An empty value on one line, such as Bob in "recruiters: {Bob, Chloe}",
// reads as a recruiter with nothing set; written back as an empty string
// between quotes, it read as a string, and the file of the rest (-rest) did
// not read back. Found by
// FuzzProblemFile with "candidates: {0}".
func TestAnEmptyValueOnOneLineIsWrittenSoItReadsBack(t *testing.T) {
	t.Parallel()

	for _, text := range []string{
		"recruiters: {Bob, Chloe}\ncandidates:\n  Alice:\n    meet: [Bob, Chloe]\n",
		"recruiters: {Bob: , Chloe: }\ncandidates:\n  Alice:\n    meet: [Bob]\n",
		"recruiters:\n  Bob:\ncandidates: {Alice: {meet: [Bob]}, Dan: {meet: [Bob], availability: [09:00-10:00, ]}}\n",
	} {
		f, err := Parse([]byte(text))
		require.NoError(t, err, text)

		var b bytes.Buffer
		require.NoError(t, f.Write(&b, YAML))

		_, err = Parse(b.Bytes())
		require.NoError(t, err, "written:\n%s", b.String())
	}

	// The tree read stays as it was: only what is written changes.
	f, err := Parse([]byte("recruiters: {Bob}\ncandidates:\n  Alice:\n    meet: [Bob]\n"))
	require.NoError(t, err)

	var written bytes.Buffer
	require.NoError(t, f.Write(&written, YAML))
	require.Empty(t, value(f.doc.Content[0], "recruiters").Content[1].Value)

	// A block keeps its empty values as they were written.
	text := "recruiters:\n  Bob:\ncandidates:\n  Alice:\n    meet: [Bob]\n"
	f, err = Parse([]byte(text))
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, f.Write(&b, YAML))
	require.Equal(t, text, b.String())
}

// A key given twice in one mapping is refused in YAML as in JSON. The YAML
// reader kept both: "meet: {Ada, Ada}" was read, and written back in JSON
// as a file that did not read again. Found by FuzzProblemFile.
func TestAKeyGivenTwiceIsRefused(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]string{
		"recruiters:\n  Ada:\ncandidates:\n  Bo:\n    meet: {Ada, Ada}\n":                                `line 5: "Ada" is already given line 5`,
		"recruiters:\n  Ada:\n    duration: 1h\n    duration: 2h\ncandidates:\n  Bo:\n    meet: [Ada]\n": `line 4: "duration" is already given line 3`,
		"day: 09:00-12:00\nday: 14:00-17:00\nrecruiters:\n  Ada:\ncandidates:\n  Bo:\n    meet: [Ada]\n": `line 2: "day" is already given line 1`,
		`{"recruiters": {"Ada": null}, "candidates": {"Bo": {"meet": {"Ada": 1, "Ada": 2}}}}`:            `line 1: "Ada" is given twice`,
	} {
		_, err := Parse([]byte(text))
		require.EqualError(t, err, want, text)
	}

	// The same name in two mappings is no repetition.
	_, err := Parse([]byte("recruiters:\n  Ada:\n  Bo:\ncandidates:\n  Cy:\n    meet: {Ada: 1}\n  Di:\n    meet: {Ada: 1, Bo: 2}\n"))
	require.NoError(t, err)
}
