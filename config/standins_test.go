package config_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

const standInsFile = `
day: 09:00-12:00
duration: 30m
max-gap: unlimited
joint-groups: [[Ada, Dan]]
recruiters:
  Ada: {stand-ins: [Bob, Cid]}
  Bob: {duration: 1h}
  Cid:
  Dan: {stand-ins: [Bob]}
candidates:
  Zoe: {meet: [Ada, Dan]}
  Yan: {meet: [Ada]}
  Xia: {meet: [Cid, Ada]}
`

func standInsProblem(t *testing.T, text string) (*planning.Problem, planning.Options) {
	t.Helper()

	f, err := config.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}

	p, o, err := f.Problem("", "")
	if err != nil {
		t.Fatal(err)
	}

	return p, o
}

func TestStandInsAreRead(t *testing.T) {
	t.Parallel()

	p, _ := standInsProblem(t, standInsFile)
	if got := p.Recruiters[0].StandIns; !slices.Equal(got, []int{1, 2}) {
		t.Errorf("Ada's stand-ins: %v", got)
	}

	for list, want := range map[string]string{
		"[Bob, Eve]":  `line 7: recruiter Ada: stand-in "Eve" is not among the recruiters`,
		"[Ada]":       "line 7: recruiter Ada cannot stand in for themselves",
		"[Bob, Bob ]": "line 7: recruiter Ada: stand-in Bob is given twice",
	} {
		f, err := config.Parse([]byte(strings.Replace(standInsFile, "[Bob, Cid]", list, 1)))
		if err != nil {
			t.Fatal(err)
		}

		if _, _, err := f.Problem("", ""); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", list, err, want)
		}
	}
}

// A plan where stand-ins hold some places is read as one that holds, and the
// problem then has the candidates meet them.
func TestReadPlanWithStandIns(t *testing.T) {
	t.Parallel()

	p, o := standInsProblem(t, standInsFile)

	plan, err := config.ReadPlan([]byte(`
candidates:
  Zoe: {fixed: true, interviews: [{time: 09:00-09:30, recruiters: [Bob, Dan]}]}
  Yan: {fixed: true, interviews: [{time: 09:30-10:00, recruiters: [Bob]}]}
  Xia: {fixed: false, interviews: [{time: 10:00-10:30, recruiters: [Cid]}, {time: 10:30-11:00, recruiters: [Bob]}]}
`), p, false)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Bob stands in for Ada with Zoe, Yan, Xia"}; !slices.Equal(plan.StandIns, want) {
		t.Errorf("told %q, want %q", plan.StandIns, want)
	}

	if err := planning.Check(p, o, plan.Schedule); err != nil {
		t.Errorf("the plan: %v", err)
	}

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	if err != nil {
		t.Fatal(err)
	}

	if len(cleaned.Rejected)+len(cleaned.Dropped) > 0 {
		t.Errorf("the plan resumed: %v, %v", cleaned.Rejected, cleaned.Dropped)
	}
}

// A place held by somebody who stands in for nobody there is what it was: an
// interview that is no longer asked for.
func TestReadPlanWithAStranger(t *testing.T) {
	t.Parallel()

	for name, recruiters := range map[string]string{
		"no stand-in of Ada":     "{time: 09:00-09:30, recruiters: [Dan]}",
		"Ada is in the plan too": "{time: 09:00-09:30, recruiters: [Ada]}, {time: 09:30-10:00, recruiters: [Bob]}",
	} {
		p, o := standInsProblem(t, standInsFile)

		plan, err := config.ReadPlan([]byte("candidates:\n  Yan: {fixed: true, interviews: ["+recruiters+"]}\n"), p, false)
		if err != nil {
			t.Fatal(err)
		}

		cleaned, err := planning.Clean(p, o, plan.Schedule)
		if err != nil {
			t.Fatal(err)
		}

		if len(plan.StandIns) != 0 || len(cleaned.Rejected) != 1 {
			t.Errorf("%s: told %q, rejected %v", name, plan.StandIns, cleaned.Rejected)
		}
	}
}

// Of two meetings with Ada, one is held by Bob, and the other by her.
func TestReadPlanWithAStandInOnce(t *testing.T) {
	t.Parallel()

	p, o := standInsProblem(t, strings.Replace(standInsFile, "  Yan: {meet: [Ada]}", "  Yan: {meetings: [{with: [Ada]}, {with: [Ada, Cid]}]}", 1))

	plan, err := config.ReadPlan([]byte(`
candidates:
  Yan: {fixed: true, interviews: [{time: 09:00-09:30, recruiters: [Bob]}, {time: 09:30-10:00, recruiters: [Ada, Cid]}]}
`), p, false)
	if err != nil {
		t.Fatal(err)
	}

	cleaned, err := planning.Clean(p, o, plan.Schedule)
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"Bob stands in for Ada with Yan"}; !slices.Equal(plan.StandIns, want) || len(cleaned.Rejected) > 0 {
		t.Errorf("told %q, want %q; rejected %v", plan.StandIns, want, cleaned.Rejected)
	}
}

// Two away with the same stand-in, of somebody with ranks and notes: the plan
// says who holds whose place, and it is read as it was written.
func TestAPlanTellsWhosePlaceIsHeld(t *testing.T) {
	t.Parallel()

	const text = `
day: 09:00-13:00
duration: 1h
max-gap: unlimited
recruiters:
  Ada: {stand-ins: [Bob, Cid]}
  Bob: {availability: 09:00-10:00}
  Cid: {availability: 11:00-12:00, stand-ins: [Eve]}
  Dan: {stand-ins: [Bob, Cid]}
  Eve:
candidates:
  Ann: {meet: {Dan: 1, Ada: 2}}
`

	p, o := standInsProblem(t, text)

	plan, err := config.ReadPlan([]byte(`
candidates:
  Ann: {fixed: true, interviews: [{time: 09:00-10:00, recruiters: [Dan], rank: 1}, {time: 11:00-12:00, recruiters: [Ada], rank: 2}]}
`), p, false)
	if err != nil {
		t.Fatal(err)
	}

	// Ada and Dan, then Cid, who stood in for one of them.
	for _, away := range [][]int{{0, 3}, {2}} {
		day, err := planning.Replace(p, o, plan.Schedule, planning.Absence{Recruiters: away})
		if err != nil {
			t.Fatal(err)
		}

		if len(day.Out) > 0 {
			t.Fatalf("%v away: %v", away, day.Why)
		}

		var file bytes.Buffer
		if err := config.WritePlan(&file, day.Problem, day.Schedule, "", "", config.YAML); err != nil {
			t.Fatal(err)
		}

		p, o = standInsProblem(t, text)
		if plan, err = config.ReadPlan(file.Bytes(), p, false); err != nil {
			t.Fatal(err)
		}

		if err := planning.Check(p, o, plan.Schedule); err != nil {
			t.Errorf("%v away: %v\n%s", away, err, file.String())
		}
	}

	if want := []string{"Bob stands in for Dan with Ann", "Eve stands in for Ada with Ann"}; !slices.Equal(plan.StandIns, want) {
		t.Errorf("told %q, want %q", plan.StandIns, want)
	}
}

func TestInPlaceOfRefuses(t *testing.T) {
	t.Parallel()

	for places, want := range map[string]string{
		"{Cid: Ada}": "Yan: line 3: in-place-of: Cid is not one of the recruiters of the interview",
		"{Bob: }":    "Yan: line 3: in-place-of: whose place does Bob hold?",
		"{Bob: Bob}": "Yan: line 3: in-place-of: Bob is in the interview",
	} {
		p, _ := standInsProblem(t, standInsFile)

		_, err := config.ReadPlan([]byte("\ncandidates:\n  Yan: {fixed: true, interviews: [{time: 09:00-09:30, recruiters: [Bob], in-place-of: "+places+"}]}\n"), p, false)
		if err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", places, err, want)
		}
	}

	// Who is gone from the problem file, and who is no longer asked for.
	p, _ := standInsProblem(t, standInsFile)

	plan, err := config.ReadPlan([]byte(`
candidates:
  Yan: {fixed: true, interviews: [{time: 09:00-09:30, recruiters: [Bob], in-place-of: {Bob: Zed}}]}
  Xia: {fixed: true, interviews: [{time: 09:30-10:00, recruiters: [Cid], in-place-of: {Cid: Dan}}, {time: 10:00-10:30, recruiters: [Ada]}]}
`), p, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Rejected) != 1 || plan.Rejected[0].Reason != "Zed is not a recruiter of the problem file any more" {
		t.Errorf("rejected %v", plan.Rejected)
	}

	// Told to be in the place of Dan, whom Yan does not ask for: not guessed
	// to be in that of Ada.
	p, _ = standInsProblem(t, standInsFile)

	other, err := config.ReadPlan([]byte("candidates:\n  Yan: {fixed: true, interviews: [{time: 09:00-09:30, recruiters: [Bob], in-place-of: {Bob: Dan}}]}\n"), p, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(other.StandIns) != 0 {
		t.Errorf("guessed %q", other.StandIns)
	}

	if len(plan.StandIns) != 0 || len(plan.Schedule.Interviews) != 2 || len(plan.Schedule.Interviews[0].Requests) != 1 {
		t.Errorf("Xia meets Cid in his own name: %q, %v", plan.StandIns, plan.Schedule.Interviews)
	}
}
