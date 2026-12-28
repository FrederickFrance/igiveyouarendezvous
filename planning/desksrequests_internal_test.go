package planning

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Acme is at two desks, Bolt at one. A schedule as given tells, of the
// requests it leaves, those not planned, those that cannot be and those a
// journey alone forbids: the schedule searched names each of them at every
// desk of its recruiter, and the way back names each once, as given.
func TestTheRequestsLeftOfAScheduleGivenAreToldAtEveryDesk(t *testing.T) {
	t.Parallel()

	p := &Problem{Recruiters: []Recruiter{{Name: "Acme", Desks: 2}, {Name: "Bolt"}}}
	for c := range 3 {
		p.Candidates = append(p.Candidates, Candidate{Name: string(rune('a' + c))})
		p.Requests = append(p.Requests, Request{Candidate: c, Recruiter: 0}, Request{Candidate: c, Recruiter: 1})
	}

	_, d := p.withDesks()
	require.NotNil(t, d)

	given := &Schedule{Unscheduled: []int{0, 1, 2, 3, 4, 5}, Impossible: []int{2}, OutOfReach: []int{4, 5}}
	in := d.in(p, given)

	require.Equal(t, []int{4, 5}, given.OutOfReach, "the schedule given is left as it is")

	acme := d.copies[4] // c's request of Acme, at each desk
	require.Len(t, acme, 2, "Acme has two desks")
	require.Equal(t, 4, acme[0], "the first desk is the request as given")
	require.Nil(t, d.copies[5], "Bolt has one desk")

	require.ElementsMatch(t, []int{acme[0], acme[1], 5}, in.OutOfReach, "the journey forbids the visit at both desks")
	require.ElementsMatch(t, d.copies[2], in.Impossible)
	require.Len(t, in.Unscheduled, 9, "three requests at two desks, three at one")
	require.IsIncreasing(t, in.OutOfReach)

	out := d.out(in)
	require.Equal(t, []int{4, 5}, out.OutOfReach, "each once, as given")
	require.Equal(t, []int{2}, out.Impossible)
	require.Equal(t, []int{0, 1, 2, 3, 4, 5}, out.Unscheduled)
}
