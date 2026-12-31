package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// A profile file changes the settings it gives on its base, the default
// profile when it names none, and keeps the others; it is named by the
// file unless it names itself.
func TestAProfileFileChangesItsBase(t *testing.T) {
	t.Parallel()

	pr, err := config.ReadProfile([]byte(`
# the forums of a bench
retime: 0.4
wave: 0
exact: 0.05
kempe: 0
kempe-pairs: 0.5
swap: 0.1
reassign: 0.25
chain: 0.6
recompose: 3
cut-from: 0
history: 2500
history-share: 0.2
stall: 500
shake: 7
noise: 0
ruin: 4
go-back: 5
deviation: 0.1
long-start: true
`), "forums")
	require.NoError(t, err)
	require.Equal(t, planning.Profile{
		Name: "forums", Retime: 0.4, Wave: 0, Exact: 0.05, Kempe: 0, KempePairs: 0.5, Swap: 0.1, Reassign: 0.25, Chain: 0.6,
		Recompose: 3, CutFrom: 0, History: 2500, HistoryShare: 0.2, Stall: 500, Shake: 7, Noise: 0, Ruin: 4, GoBack: 5, Deviation: 0.1, LongStart: true,
	}, pr)

	pr, err = config.ReadProfile([]byte("name: patient\nbase: default\nstall: 90000\n"), "file")
	require.NoError(t, err)

	want := planning.DefaultProfile()
	want.Name, want.Stall = "patient", 90000
	require.Equal(t, want, pr)

	pr, err = config.ReadProfile([]byte(`{"history": 10, "retime": -1}`), "json")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.History = "json", 10
	require.Equal(t, want, pr, "JSON too, and a negative retime for the search to choose")

	pr, err = config.ReadProfile([]byte(`{"long-start": true}`), "long")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.LongStart = "long", true
	require.Equal(t, want, pr)

	pr, err = config.ReadProfile([]byte("grow-start: true\n"), "grow")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.GrowStart = "grow", true
	require.Equal(t, want, pr)

	pr, err = config.ReadProfile([]byte("grow-start: false\n"), "usual")
	require.NoError(t, err)
	require.False(t, pr.GrowStart)

	_, err = config.ReadProfile([]byte("grow-start: 2\n"), "wrong")
	require.ErrorContains(t, err, "into bool")

	pr, err = config.ReadProfile([]byte("long-start: false\n"), "usual")
	require.NoError(t, err)
	require.False(t, pr.LongStart)

	// The compound move is a share of the moves, nought by default.
	pr, err = config.ReadProfile([]byte("compound: 0.05\n"), "compound")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.Compound = "compound", 0.05
	require.Equal(t, want, pr)
	require.Zero(t, planning.DefaultProfile().Compound)

	_, err = config.ReadProfile([]byte("compound: 2\n"), "wrong")
	require.ErrorContains(t, err, "compound is a share, between 0 and 1")

	// The block move is a share of the moves.
	pr, err = config.ReadProfile([]byte("block: 0.25\n"), "blocks")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.Block = "blocks", 0.25
	require.Equal(t, want, pr)

	_, err = config.ReadProfile([]byte("block: 2\n"), "wrong")
	require.ErrorContains(t, err, "block is a share, between 0 and 1")

	// The search goes back to its best schedule three times by default,
	// another number with the key, and never with nought, said in a file.
	require.Equal(t, 3, planning.DefaultProfile().GoBack)

	for file, times := range map[string]int{"go-back: 9\n": 9, "go-back: 0\n": 0} {
		pr, err = config.ReadProfile([]byte(file), "back")
		require.NoError(t, err)

		want = planning.DefaultProfile()
		want.Name, want.GoBack = "back", times
		require.Equal(t, want, pr)
	}

	// Once its first objective is the best there is, the search accepts by
	// the distance to its best schedule, by default; another deviation with
	// the key, and none with nought, said in a file.
	require.InDelta(t, 0.2, planning.DefaultProfile().Deviation, 0)

	for file, deviation := range map[string]float64{"deviation: 0.05\n": 0.05, "deviation: 0\n": 0} {
		pr, err = config.ReadProfile([]byte(file), "record")
		require.NoError(t, err)

		want = planning.DefaultProfile()
		want.Name, want.Deviation = "record", deviation
		require.Equal(t, want, pr)
	}

	// A share of the moves bounds the history of a search with a time
	// limit: three hundredths by default, another with the key, and none
	// with nought, said in a file.
	require.InDelta(t, 0.03, planning.DefaultProfile().HistoryShare, 0)

	pr, err = config.ReadProfile([]byte("history-share: 0.2\n"), "shared")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.HistoryShare = "shared", 0.2
	require.Equal(t, want, pr)

	pr, err = config.ReadProfile([]byte("history-share: 0\n"), "unshared")
	require.NoError(t, err)

	want = planning.DefaultProfile()
	want.Name, want.HistoryShare = "unshared", 0
	require.Equal(t, want, pr)

	_, err = config.ReadProfile([]byte("history-share: 1.5\n"), "wrong")
	require.ErrorContains(t, err, "history-share is a share, between 0 and 1, not 1.5")

	_, err = config.ReadProfile([]byte("history-share: -0.1\n"), "wrong")
	require.ErrorContains(t, err, "history-share is a share, between 0 and 1, not -0.1")
}

// A profile file with a key the search does not know, a setting out of its
// bounds, a base that is no profile, or no keys at all, is refused with
// what is wrong.
func TestAWrongProfileFileIsRefused(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ file, err string }{
		{"history: 10\nhistroy: 20\n", `line 2: unknown key "histroy" in the top level`},
		{"kempe: 1.5\n", "kempe is a share, between 0 and 1, not 1.5"},
		{"exact: .nan\n", "exact is a share, between 0 and 1, not NaN"},
		{"retime: 2\n", "retime is a share, between 0 and 1, or negative"},
		{"wave: 1.5\n", "wave is a share, between 0 and 1, or negative"},
		{"cut-from: 1\n", "cut-from is 0, for no cuts, or at least 2, not 1"},
		{"history: 0\n", "history is from 1 to 1000000 moves, not 0"},
		{"history: 1000001\n", "history is from 1 to 1000000 moves, not 1000001"},
		{"shake: 1001\n", "shake is from 0 to 1000 moves, not 1001"},
		{"", "the file is empty"},
		{"# nothing\n", "the file is empty"},
		{"stall: 0\n", "stall is at least 1 move, not 0"},
		{"shake: -1\n", "shake is from 0 to 1000 moves, not -1"},
		{"noise: -2\n", "noise is one in how many candidates, 0 for never, not -2"},
		{"ruin: 0\n", "ruin is at least 1 candidate, not 0"},
		{"go-back: -1\n", "go-back is how many times the search goes back to its best schedule, from 0 to 1000, not -1"},
		{"go-back: 1001\n", "from 0 to 1000, not 1001"},
		{"kempe-pairs: 2\n", "kempe-pairs is a share, between 0 and 1, not 2"},
		{"deviation: 1.5\n", "deviation is a share, between 0 and 1, not 1.5"},
		{"deviation: -0.1\n", "deviation is a share, between 0 and 1, not -0.1"},
		{"recompose: -1\n", "recompose is one in how many moves, 0 for never, not -1"},
		{"base: nimble\n", `no such profile: "nimble"; the profiles are default`},
		{"history: many\n", "line 1: cannot construct !!str `many` into int"},
		{"long-start: 2\n", "line 1: cannot construct !!int `2` into bool"},
		{"- history\n", "line 1: keys are expected, such as base and history"},
	} {
		_, err := config.ReadProfile([]byte(c.file), "wrong")
		require.ErrorContains(t, err, c.err, c.file)
	}
}
