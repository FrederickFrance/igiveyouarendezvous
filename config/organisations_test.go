package config

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Acme sends Alice and Bruno to see Rose, and Sam or Tom; Bruno also sees
// Victor on his own account.
const acme = `day: 09:00-12:00
duration: 30m
organisations:
  Acme: {members: [Alice, Bruno], meet: [Rose, [Sam, Tom]], priority: 2}
recruiters: {Rose: , Sam: , Tom: , Victor: }
candidates:
  Alice:
  Bruno: {meet: [Victor]}
`

// The meetings of an organisation are copied to each delegate, each copy
// with the number of its meeting, the alternatives of a choice sharing one;
// the organisation keeps its priority. Planned, Rose is seen once, and Sam
// or Tom once, by Alice or by Bruno.
func TestTheMeetingsOfAnOrganisationGoToEachDelegate(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(acme))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.Equal(t, []planning.Organisation{{Name: "Acme", Members: []int{0, 1}, Priority: 2}}, p.Organisations)
	require.Equal(t, []planning.Request{
		{Candidate: 1, Recruiter: 3},
		{Candidate: 0, Recruiter: 0, Shared: 1},
		{Candidate: 0, Recruiter: 1, Choice: 1, Shared: 2},
		{Candidate: 0, Recruiter: 2, Choice: 1, Shared: 2},
		{Candidate: 1, Recruiter: 0, Shared: 1},
		{Candidate: 1, Recruiter: 1, Choice: 1, Shared: 2},
		{Candidate: 1, Recruiter: 2, Choice: 1, Shared: 2},
	}, p.Requests)

	s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: 1, Iterations: 300})
	require.NoError(t, err)
	require.NoError(t, planning.Check(p, o, s))

	seen := map[int]int{}

	for _, iv := range s.Interviews {
		for _, r := range iv.Requests {
			seen[p.Requests[r].Shared]++
		}
	}

	require.Equal(t, map[int]int{0: 1, 1: 1, 2: 1}, seen, "Victor, Rose, and Sam or Tom, once each")
}

// The days left of an organisation are those on which one delegate or
// another can come, with all its recruiters.
func TestTheDaysLeftOfAnOrganisation(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-14
to: 2026-12-18
day: 09:00-12:00
duration: 30m
organisations:
  Acme: {members: [Alice, Bruno], meet: [Rose]}
recruiters: {Rose: }
candidates:
  Alice: {availability: {2026-12-14: 09:00-12:00}}
  Bruno: {availability: {2026-12-15: 09:00-12:00}}
`))
	require.NoError(t, err)

	p, _, err := f.Problem("2026-12-14", "2026-12-18")
	require.NoError(t, err)
	require.Equal(t, 2, p.Organisations[0].DaysLeft)
}

// What an organisation must be.
func TestTheOrganisationsOfTheFileAreChecked(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ from, to, want string }{
		{"members: [Alice, Bruno]", "members: []", `Alice: line 7: "meet" is missing: the recruiters to meet (or "meetings")`},
		{"members: [Alice, Bruno]", "members: [Alice], foo: 1", `line 4: unknown key "foo" in organisations > Acme (known: meet, members, priority)`},
		{"members: [Alice, Bruno]", "members: [Alice, Zoé]", `line 4: organisations: Acme: "Zoé" is not a candidate of the file`},
		{"members: [Alice, Bruno]", "members: [Alice, Alice]", "line 4: organisations: Acme: Alice is given twice"},
		{`meet: [Rose, [Sam, Tom]]`, "meet: []", "line 4: organisations: Acme has nothing to meet"},
		{"meet: [Rose,", "meet: [Rosa,", `line 4: organisation Acme: "Rosa" is not a recruiter of the file`},
		{"Bruno: {meet: [Victor]}", "Bruno: {meet: [Rose]}", "line 4: organisations: Acme: Bruno meets Rose on their own already"},
		{"  Alice:\n", "  Alice:\n  Acme: {meet: [Victor]}\n", "line 4: organisations: Acme is also a candidate: an organisation needs a name of its own"},
	} {
		f, err := Parse([]byte(replace(acme, tc.from, tc.to)))
		if err == nil {
			_, _, err = f.Problem("", "")
		}

		require.EqualError(t, err, tc.want)
	}
}

// A delegate's own choice and own meeting with a team are not those of the
// organisation: Alice meets Sam or Tom and the team Day on her own account,
// and, for Acme, Uma or Val and the team Night. The copies are numbered
// after her own, or the engine would read one choice of four recruiters and
// one meeting of both teams.
func TestTheMeetingsOfAnOrganisationAreNumberedAfterTheDelegatesOwn(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`day: 09:00-12:00
duration: 30m
teams:
  Day: {members: [Ann, Bob]}
  Night: {members: [Cat, Dan]}
organisations:
  Acme: {members: [Alice, Bruno], meet: [[Uma, Val], Night]}
recruiters: {Sam: , Tom: , Uma: , Val: , Ann: , Bob: , Cat: , Dan: }
candidates:
  Alice: {meet: [[Sam, Tom], Day]}
  Bruno: {meet: [Sam]}
`))
	require.NoError(t, err)

	p, o, err := f.Problem("", "")
	require.NoError(t, err)
	require.NoError(t, p.Validate(o))

	type part struct{ meeting, choice int }

	own, shared := map[part]bool{}, map[part]bool{}

	for _, r := range p.Requests {
		if r.Candidate != 0 {
			continue
		}

		k := part{r.Meeting, r.Choice}
		if r.Meeting > 0 {
			k.choice = 0
		}

		if r.Shared > 0 {
			shared[k] = true
		} else {
			own[k] = true
		}
	}

	require.Len(t, own, 2, "a choice and a meeting of her own")
	require.Len(t, shared, 2, "a choice and a meeting for Acme")

	for k := range shared {
		require.False(t, own[k], "%+v is her own and Acme's", k)
	}
}

// Acme needs Sam and may do without its team, which never comes: complete
// with Sam alone, as Beta is without its guest Tom.
func TestAnOrganisationIsCompleteWithoutItsOptionalTeam(t *testing.T) {
	t.Parallel()

	f, err := Parse([]byte(`from: 2026-12-10
day: 09:00-12:00
duration: 1h
objectives: [complete-candidates, meetings]
teams:
  T: {members: [Ines]}
recruiters: {Sam: , Tom: {availability: {}}, Ines: {availability: {}}}
organisations:
  Acme: {members: [Ana], meet: {Sam: {}, T: {optional: true}}}
  Beta: {members: [Bob], meet: {Sam: {}, Tom: {optional: true}}}
candidates:
  Ana:
  Bob:
`))
	require.NoError(t, err)

	p, o, err := f.Problem(string(f.From), string(f.To))
	require.NoError(t, err)

	for seed := range uint64(4) {
		s, err := planning.Search(context.Background(), p, o, planning.SearchOptions{Seed: seed, Iterations: 300, Workers: 1})
		require.NoError(t, err)
		require.Equal(t, 2, s.Scores[0].Value, "seed %d: Acme and Beta, each with Sam", seed)
		require.True(t, s.Scores[0].Proven, "seed %d", seed)

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)
		require.Equal(t, 2, scores[0].Value, "seed %d", seed)
	}
}
