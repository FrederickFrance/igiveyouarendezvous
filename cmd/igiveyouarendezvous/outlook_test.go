package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// -check tells who is short of time, and at most what fits; the file still
// holds together, and the command ends well.
func TestCheckTellsADayTooShort(t *testing.T) {
	t.Parallel()

	var b strings.Builder

	b.WriteString("day: 09:00-11:00\nduration: 30m\nrecruiters: {Ada: , Bea: }\ncandidates:\n")

	for i := range 6 {
		fmt.Fprintf(&b, "  Candidate %d: {meet: [Ada]}\n", i+1)
	}

	b.WriteString("  Candidate 7: {meet: [Bea]}\nobjectives: [meetings]\n")

	var out bytes.Buffer

	path := file(t, t.TempDir(), "problem.yaml", b.String())
	require.NoError(t, run(t.Context(), []string{"-check", path}, nil, &out, &out), out.String())
	require.Contains(t, out.String(), "at most:\n\n  meetings: 5 of 7\n\nAsked for more time than they have:\n\n  Ada: 3h asked, room for 2h\n\n")
	require.Contains(t, out.String(), "nothing in it looks like a slip of the pen")
	require.NotContains(t, out.String(), "business forum")
}

// A long list is cut, and says so; a forum is told how it is searched.
func TestTheOutlookIsCutAndTellsTheForum(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{}
	look := planning.Outlook{Pairs: true, Limits: []planning.Limit{{Objective: planning.MaxPriorities, Priority: 3, Most: 1, All: 2}}}

	for h := range maxShort + 2 {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: fmt.Sprint("R", h)})
		look.Short = append(look.Short, planning.Shortage{Recruiter: h, Asked: 90 * time.Minute, Free: time.Hour})
	}

	var out bytes.Buffer

	printOutlook(&out, p, look)
	require.Contains(t, out.String(), "  priority 3: 1 of 2\n")
	require.Equal(t, maxShort, strings.Count(out.String(), ": 1h30 asked, room for 1h\n"))
	require.Contains(t, out.String(), "\n  and 2 others.\n")
	require.Contains(t, out.String(), "as at a business forum")

	out.Reset()
	printOutlook(&out, p, planning.Outlook{})
	require.Empty(t, out.String())
}
