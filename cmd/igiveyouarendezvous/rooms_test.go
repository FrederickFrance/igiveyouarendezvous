package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const office = `day: 09:00-10:00
duration: 1h
rooms: {Hopper: 3, Monet: 2, Vault: {seats: 9, availability: 20:00-21:00}}
panels: [[Ida, Jules], [Karim, Lou, Mona]]
recruiters: {Ida: , Jules: , Karim: , Lou: , Mona: , Nils: }
candidates:
  Alix: {meet: [Ida, Jules]}
  Bo: {meet: [Nils]}
  Cyr: {meet: [Karim, Lou, Mona]}
`

// The output tells the room of each interview, the page too, and why a jury
// of three is not held.
func TestTheOutputTellsTheRooms(t *testing.T) {
	t.Parallel()

	page := filepath.Join(t.TempDir(), "schedule.html")

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-patience", "200ms", "-iterations", "500", "-page", page}, strings.NewReader(office), &out, &out))
	require.Contains(t, out.String(), "Ida + Jules, in Hopper")
	require.Contains(t, out.String(), "Nils, in Monet")
	require.Contains(t, out.String(), impossibleRoom+" Cyr (Karim, Lou, Mona)")
	require.NotContains(t, out.String(), "never free together")

	text, err := os.ReadFile(page)
	require.NoError(t, err)
	require.Contains(t, string(text), `<span class="place">Hopper</span>`)
}

// -check tells the room that is never free and the jury that is too many.
func TestTheCheckTellsTheRooms(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	_ = run(t.Context(), []string{"-check"}, strings.NewReader(office), &out, &out)

	text := strings.Join(strings.Fields(out.String()), " ")
	require.Contains(t, text, "Vault a room free at no time of the period, within the hours of the day: nothing is held there")
	require.Contains(t, text, "Karim needs a room for 4 people, everybody included, and the largest holds 3")
	require.NotContains(t, text, "Ida needs a room")
}

// The members of a panel are met at once: a candidate free for an hour and
// a half has time left, for a jury and one more, of half an hour each.
func TestAPanelIsMetAtOnceForTheCheck(t *testing.T) {
	t.Parallel()

	const day = `duration: 30m
panels: [[Ida, Jules]]
recruiters: {Ida: , Jules: , Nils: }
candidates: {Alix: {meet: [Ida, Jules, Nils], availability: 09:00-10:30}}
`

	var out bytes.Buffer
	require.NoError(t, run(t.Context(), []string{"-check"}, strings.NewReader(day), &out, &out))
	require.Contains(t, out.String(), "nothing in it looks like a slip of the pen")
}

// Of a choice between a jury and one person alone, the room has to hold the
// smaller: no doubt then.
func TestAChoiceNeedsTheSmallerRoom(t *testing.T) {
	t.Parallel()

	const day = `duration: 30m
rooms: {Monet: 2}
recruiters: {Ida: , Jules: , Nils: }
panels: {Jury: {members: [Ida, Jules]}}
candidates: {Alix: {meet: {Jury: {choice: one}, Nils: {choice: one}}}}
`

	var out bytes.Buffer
	_ = run(t.Context(), []string{"-check"}, strings.NewReader(day), &out, &out)
	require.NotContains(t, out.String(), "needs a room")

	out.Reset()
	require.NoError(t, run(t.Context(), []string{"-iterations", "200"}, strings.NewReader(day), &out, &out))
	require.Contains(t, out.String(), "Nils, in Monet")
}
