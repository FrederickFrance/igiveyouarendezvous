package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
)

// twoTrains is a morning with two trains to the next town, written with
// the hours on the trains, and the key that makes the train one choice for
// the whole schedule.
const twoTrains = `from: 2027-12-14
day: 08:00-19:00
max-gap: unlimited
objectives: [priorities, recruiter-span]

one-of:
  - [[Train of 09:20, In the next town from 10:20], [Train of 10:20, In the next town from 11:20]]

recruiters:
  Us:
    min-gap: 5m
  Train of 09:20:
    availability: 09:05-09:15, 09:20-10:15, 10:20-10:25
  Train of 10:20:
    availability: 10:05-10:15, 10:20-11:15, 11:20-11:25
  In the next town from 10:20:
    availability: 10:20-16:55
  In the next town from 11:20:
    availability: 11:20-16:55
  Market:
    availability: 11:00-18:00

candidates:
  On the platform:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 10m
    required: true
    availability: 09:05-09:15, 10:05-10:15
  The ride:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 55m
    required: true
    availability: 09:20-10:15, 10:20-11:15
  Off the train:
    meet: {Us: {}, Train of 09:20: {choice: train}, Train of 10:20: {choice: train}}
    together: true
    duration: 5m
    required: true
    availability: 10:20-10:25, 11:20-11:25
  The market:
    meet: {Us: {}, In the next town from 10:20: {choice: there}, In the next town from 11:20: {choice: there}, Market: {}}
    together: true
    duration: 2h
`

// The tickets are bought: the day is announced with the train of 09:20,
// and -fix-all keeps it, though the train of 10:20 makes a shorter day.
//
// The program once planned the day again with the other train, having
// said that the four appointments were kept: it searched each train, the
// later one rejected the appointments of the earlier, planned its own,
// scored better and was returned.
func TestTheAppointmentsAnnouncedAreKeptWithOneOf(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "two.yaml", twoTrains)
	plan := file(t, dir, "plan.yaml", `from: 2027-12-14
to: 2027-12-14
candidates:
  On the platform:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 09:05-09:15
        recruiters: [Us, 'Train of 09:20']
  The ride:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 09:20-10:15
        recruiters: [Us, 'Train of 09:20']
  Off the train:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 10:20-10:25
        recruiters: [Us, 'Train of 09:20']
  The market:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 11:00-13:00
        recruiters: [Us, 'In the next town from 10:20', Market]
`)

	// Free, the day is the later train's: the test tests something.
	var out, errs bytes.Buffer
	bounded := []string{"-iterations", "2000", "-patience", "0", "-timeout", "10m", "-seed", "1"} // by the moves, not by the clock

	require.NoError(t, run(t.Context(), append(slices.Clone(bounded), "-workers", "1", problem), nil, &out, &errs))
	require.Contains(t, out.String(), "\n10:05-10:15 ", out.String())

	for _, workers := range []string{"1", "2"} {
		out.Reset()
		require.NoError(t, run(t.Context(),
			append(slices.Clone(bounded), "-workers", workers, "-start", plan, "-fix-all", problem), nil, &out, &errs))

		text := out.String()
		for _, kept := range []string{"\n09:05-09:15 ", "\n09:20-10:15 ", "\n10:20-10:25 ", "\n11:00-13:00 "} {
			require.Contains(t, text, kept, text)
		}

		require.NotContains(t, text, "\n10:05-10:15 ", text)
		require.NotContains(t, text, "ALERTS", text)
	}
}

// Appointments announced with both trains cannot all be kept: those of one
// are, the train with the most of them, the first when they are level, and
// the others are left out before the search. When the day then has no
// answer — the ride of the train kept falls on its platform, which is
// fixed —, the program says which appointments it left out, and why,
// before the error: they are told with the schedule otherwise, and there
// is none.
func TestTheAppointmentsLeftOutAreToldBeforeAnErrorOfTheSearch(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	problem := file(t, dir, "two.yaml", twoTrains)
	plan := file(t, dir, "plan.yaml", `from: 2027-12-14
to: 2027-12-14
candidates:
  On the platform:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 10:05-10:15
        recruiters: [Us, 'Train of 09:20']
  The ride:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 10:20-11:15
        recruiters: [Us, 'Train of 10:20']
  Off the train:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 11:20-11:25
        recruiters: [Us, 'Train of 10:20']
  The market:
    fixed: false
    interviews:
      - date: 2027-12-14
        time: 11:30-13:30
        recruiters: [Us, 'In the next town from 10:20', Market]
`)

	var out, errs bytes.Buffer

	err := run(t.Context(), []string{"-iterations", "2000", "-patience", "0", "-timeout", "10m", "-seed", "1", "-workers", "1",
		"-start", plan, "-fix-all", problem}, nil, &out, &errs)
	require.ErrorContains(t, err, "required, and left out of the schedule: The ride")

	kept := "Train of 09:20 + In the next town from 10:20"
	why := ": held with Train of 10:20: the schedule meets " + kept + " or Train of 10:20 + In the next town from 11:20, and not both, and it keeps " + kept + "\n"

	require.Contains(t, errs.String(), "fixed appointments that no longer hold, left out before the search:\n")
	require.Contains(t, errs.String(), "  The ride"+why)
	require.Contains(t, errs.String(), "  Off the train"+why)
	require.Empty(t, out.String())
}
