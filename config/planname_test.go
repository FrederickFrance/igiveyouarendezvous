package config

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// namedEpisode is the problem of an episode shot with Host and Camera twice,
// for an hour, the rehearsal and the shoot, named, and, with unnamed, once
// more without a name, and met by Guest.
func namedEpisode(t *testing.T, unnamed bool) (*planning.Problem, planning.Options) {
	t.Helper()

	text := `day: 09:00-13:00
recruiters: {Host: , Camera: , Guest: }
candidates:
  Episode:
    meet: [Guest]
    meetings:
      - {name: shoot, with: [Host, Camera], duration: 1h}
      - {name: Rehearsal, with: [Host, Camera], duration: 1h}
`
	if unnamed {
		text += "      - {with: [Host, Camera], duration: 1h}\n"
	}

	f, err := Parse([]byte(text))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	return p, o
}

// named returns the requests of the meeting of p named name, "" for those
// of the meetings without a name.
func named(p *planning.Problem, name string) []int {
	var out []int

	for r := range p.Requests {
		if req := &p.Requests[r]; req.Meeting > 0 && req.MeetingName == name {
			out = append(out, r)
		}
	}

	return out
}

// The rehearsal and the shoot are the same people for as long: only their
// names tell them apart. The plan writes the name of each, and reads it
// back: the rehearsal at nine is the rehearsal, though the problem lists
// the shoot first, and the shoot at eleven the shoot. Without the names,
// the reading takes the first of the problem for the first of the day.
func TestAMeetingIsReadBackByItsName(t *testing.T) {
	t.Parallel()

	p, o := namedEpisode(t, false)
	guest := []int{0}
	require.Equal(t, 2, p.Requests[0].Recruiter, "Guest first")

	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: named(p, "Rehearsal"), Start: at(9, 0), End: at(10, 0)},
		{Candidate: 0, Recruiters: []int{2}, Requests: guest, Start: at(10, 0), End: at(11, 0)},
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: named(p, "shoot"), Start: at(11, 0), End: at(12, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))

	var buf bytes.Buffer
	require.NoError(t, WritePlan(&buf, p, s, "", "", YAML))
	require.Equal(t, 1, strings.Count(buf.String(), "meeting: Rehearsal"), buf.String())
	require.Equal(t, 1, strings.Count(buf.String(), "meeting: shoot"), buf.String())

	plan, err := ReadPlan(buf.Bytes(), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 3)
	require.Equal(t, named(p, "Rehearsal"), plan.Schedule.Interviews[0].Requests)
	require.Equal(t, named(p, "shoot"), plan.Schedule.Interviews[2].Requests)

	var again bytes.Buffer
	require.NoError(t, WritePlan(&again, p, plan.Schedule, "", "", YAML))
	require.Equal(t, buf.String(), again.String(), "the names stay with their interviews")

	blind, err := ReadPlan([]byte(strings.NewReplacer("meeting: Rehearsal", "", "meeting: shoot", "").Replace(buf.String())), p, true)
	require.NoError(t, err)
	require.Equal(t, named(p, "shoot"), blind.Schedule.Interviews[0].Requests, "without the names, the first of the problem first")
}

// Two copies of the jury, times: 2, have its name each: a plan holding it
// twice holds both, one each.
func TestTheCopiesOfANamedMeetingReadBack(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meetings: [{name: jury, with: [Ada, Bruno], duration: 1h, times: 2}]}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.Len(t, named(p, "jury"), 4, "two copies of two requests")

	plan, err := ReadPlan([]byte(`candidates:
  Ana:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Ada, Bruno], meeting: jury}
      - {time: 10:00-11:00, recruiters: [Ada, Bruno], meeting: " jury "}
`), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 2)
	require.ElementsMatch(t, named(p, "jury"), append(copyOf(plan.Schedule.Interviews[0].Requests), plan.Schedule.Interviews[1].Requests...),
		"each copy once, the name read as the problem writes it, its spaces aside")
	require.NoError(t, planning.Check(p, o, plan.Schedule))
}

// copyOf returns a copy of rs, to append to.
func copyOf(rs []int) []int { return append([]int(nil), rs...) }

// A plan that names a meeting the problem no longer has: the plan of a
// fixed candidate is rejected, as with a recruiter no longer there; that
// of another is dropped, with a note.
func TestAMeetingNameNoLongerInTheProblem(t *testing.T) {
	t.Parallel()

	p, _ := namedEpisode(t, false)

	for _, fixed := range []bool{true, false} {
		plan, err := ReadPlan([]byte(strings.ReplaceAll(`candidates:
  Episode:
    fixed: FIXED
    interviews:
      - {time: 09:00-10:00, recruiters: [Host, Camera], meeting: scene 9}
`, "FIXED", map[bool]string{true: "true", false: "false"}[fixed])), p, false)
		require.NoError(t, err)
		require.Empty(t, plan.Schedule.Interviews)

		if fixed {
			require.Len(t, plan.Rejected, 1)
			require.Equal(t, `the meeting "scene 9" is not one of theirs in the problem file any more`, plan.Rejected[0].Reason)
		} else {
			require.Equal(t, []string{`Episode: the meeting "scene 9" is not one of theirs in the problem file any more`}, plan.Dropped)
		}
	}
}

// In a plan that names its meetings, an interview without a name holds no
// named one: at nine, Host and Camera hold the meeting without a name, not
// the shoot, which comes first in the problem and is held at eleven. An
// interview named shoot that brings Host alone holds what it brings of the
// shoot, for planning.Clean to say what no longer fits.
func TestAnInterviewWithoutANameHoldsNoNamedMeeting(t *testing.T) {
	t.Parallel()

	p, _ := namedEpisode(t, true)

	plan, err := ReadPlan([]byte(`candidates:
  Episode:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Host, Camera]}
      - {time: 11:00-12:00, recruiters: [Host, Camera], meeting: shoot}
      - {time: 12:00-13:00, recruiters: [Host], meeting: Rehearsal}
`), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 3)
	require.Equal(t, named(p, ""), plan.Schedule.Interviews[0].Requests)
	require.Equal(t, named(p, "shoot"), plan.Schedule.Interviews[1].Requests)
	require.Equal(t, named(p, "Rehearsal")[:1], plan.Schedule.Interviews[2].Requests, "Host's request of the rehearsal")
	require.Equal(t, 0, p.Requests[named(p, "Rehearsal")[0]].Recruiter, "Host")
}

// A name tells one meeting of a candidate apart: two of the same name are
// refused, its spaces aside (the case counts, as in every name), and a
// name is a word or more.
func TestTheNameOfAMeeting(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`recruiters: {Ada: , Bruno: }
candidates:
  Ana:
    meetings:
      - {name: jury, with: [Ada]}
      - {name: " jury ", with: [Bruno]}
`))
	require.NoError(t, err)

	_, _, err = f.Problem("", "")
	require.ErrorContains(t, err, `line 6: candidate Ana: the meeting of line 5 is named "jury" too: a name tells one meeting apart`)

	_, err = Parse([]byte("recruiters: {Ada: }\ncandidates:\n  Ana: {meetings: [{name: [x], with: [Ada]}]}\n"))
	require.ErrorContains(t, err, "the name of a meeting tells it apart in a plan, such as jury 2")

	// "~" is no name: it was once the name of the meeting, as written.
	_, err = Parse([]byte("recruiters: {Ada: }\ncandidates:\n  Ana: {meetings: [{name: ~, with: [Ada]}]}\n"))
	require.ErrorContains(t, err, "the name of a meeting tells it apart in a plan, such as jury 2")
}

// A plan that names the rehearsal, and not the interview at nine: Host and
// Camera hold there the meeting without a name, not the shoot, which comes
// first in the problem. The plan names its meetings, so an interview that
// does not holds none of them.
func TestAPlanThatNamesItsMeetingsHoldsNoNamedOneUnnamed(t *testing.T) {
	t.Parallel()

	p, _ := namedEpisode(t, true)

	plan, err := ReadPlan([]byte(`candidates:
  Episode:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Host, Camera]}
      - {time: 10:00-11:00, recruiters: [Host, Camera], meeting: Rehearsal}
`), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 2)
	require.Equal(t, named(p, ""), plan.Schedule.Interviews[0].Requests)
	require.Equal(t, named(p, "Rehearsal"), plan.Schedule.Interviews[1].Requests)
}

// Ana meets Host on her own account, and in the meeting named solo, Host
// alone too. A plan that names solo twice holds it once: the second
// interview named solo holds nothing, rather than Host on Ana's own
// account, which no interview of the plan meant, for planning.Clean to say
// so.
func TestAMeetingNamedTwiceHoldsOnce(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
recruiters: {Host: }
candidates:
  Ana:
    meet: [Host]
    meetings: [{name: solo, with: [Host], duration: 1h}]
`))
	require.NoError(t, err)

	p, _, err := f.Problem("", "")
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`candidates:
  Ana:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Host], meeting: solo}
      - {time: 10:00-11:00, recruiters: [Host], meeting: solo}
`), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 2)
	require.Equal(t, named(p, "solo"), plan.Schedule.Interviews[0].Requests)
	require.Empty(t, plan.Schedule.Interviews[1].Requests, "solo once, and not Host on Ana's own account")
}

// The file of the next period keeps the names of the meetings left: the
// episode not shot is planned again with its shoot and its rehearsal, a
// plan of the next period reading them back by their names.
func TestTheNextPeriodKeepsTheNamesOfTheMeetings(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-11-02
to: 2026-11-06
day: 09:00-13:00
recruiters: {Host: , Camera: }
candidates:
  Episode:
    meetings:
      - {name: shoot, with: [Host, Camera], duration: 1h}
      - {name: Rehearsal, with: [Host, Camera], duration: 1h}
`))
	require.NoError(t, err)

	p, _, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	all := make([]int, len(p.Requests))
	for r := range all {
		all[r] = r
	}

	next, err := f.Next(p, &planning.Schedule{Unscheduled: all})
	require.NoError(t, err)

	var b bytes.Buffer
	require.NoError(t, next.Write(&b, YAML))
	require.Contains(t, b.String(), "name: shoot")
	require.Contains(t, b.String(), "name: Rehearsal")

	np, _, err := next.Problem("2026-11-09", "2026-11-13")
	require.NoError(t, err)
	require.Len(t, named(np, "shoot"), 2)
	require.Len(t, named(np, "Rehearsal"), 2)
}

// Ana's plan names her jury; Bob's, written before his meeting had a name,
// does not: Bob reads as before, his interview holding his meeting, as a
// name in the plan of a candidate tells nothing of another's.
func TestANameInThePlanOfOneCandidateLeavesAnotherAsItWas(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
recruiters: {Ada: , Bruno: }
candidates:
  Ana: {meetings: [{name: jury, with: [Ada, Bruno], duration: 1h}]}
  Bob: {meetings: [{name: added, with: [Ada, Bruno], duration: 1h}]}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)

	plan, err := ReadPlan([]byte(`candidates:
  Ana:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Ada, Bruno], meeting: jury}
  Bob:
    fixed: true
    interviews:
      - {time: 10:00-11:00, recruiters: [Ada, Bruno]}
`), p, false)
	require.NoError(t, err)
	require.Len(t, plan.Schedule.Interviews, 2)
	require.Equal(t, []int{2, 3}, plan.Schedule.Interviews[1].Requests, "Bob holds his meeting")
	require.NoError(t, planning.Check(p, o, plan.Schedule))
}

// A recruiter without a name, in a plan, is an error of its line: it was
// read as no recruiter at all, and the candidate's interviews went without
// a word.
func TestAPlanWithARecruiterWithoutAName(t *testing.T) {
	t.Parallel()

	p, _ := namedEpisode(t, false)

	_, err := ReadPlan([]byte(`candidates:
  Episode:
    fixed: true
    interviews:
      - {time: 09:00-10:00, recruiters: [Host, " "]}
`), p, false)
	require.ErrorContains(t, err, "Episode: line 5: a recruiter without a name")
}

// A plan in JSON says the names as the one in YAML does, reads them back,
// and follows the schema, in both formats.
func TestANamedPlanInJSON(t *testing.T) {
	t.Parallel()

	p, o := namedEpisode(t, false)
	s := &planning.Schedule{Interviews: []planning.Interview{
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: named(p, "Rehearsal"), Start: at(9, 0), End: at(10, 0)},
		{Candidate: 0, Recruiters: []int{2}, Requests: []int{0}, Start: at(10, 0), End: at(11, 0)},
		{Candidate: 0, Recruiters: []int{0, 1}, Requests: named(p, "shoot"), Start: at(11, 0), End: at(12, 0)},
	}}
	require.NoError(t, planning.Check(p, o, s))

	sch := compileSchema(t, "plan.schema.json")

	for _, fm := range []Format{YAML, JSON} {
		var buf bytes.Buffer
		require.NoError(t, WritePlan(&buf, p, s, "", "", fm))
		require.NoError(t, sch.Validate(asJSON(t, buf.Bytes())), buf.String())

		if fm == JSON {
			require.Contains(t, buf.String(), `"meeting": "Rehearsal"`)
		}

		plan, err := ReadPlan(buf.Bytes(), p, false)
		require.NoError(t, err)
		require.Equal(t, named(p, "Rehearsal"), plan.Schedule.Interviews[0].Requests, "%v", fm)
		require.Equal(t, named(p, "shoot"), plan.Schedule.Interviews[2].Requests, "%v", fm)
	}
}
