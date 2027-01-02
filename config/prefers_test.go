package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The hours preferred are read as an availability is, every day or by date;
// dates out of the period say nothing of its days.
func TestTheHoursPreferredOfTheFile(t *testing.T) {
	t.Parallel()

	const (
		hour = time.Hour
		day  = planning.DayLength
	)

	for _, tt := range []struct {
		name, period, prefers string
		want                  []planning.Interval
	}{
		{"none", "", "", nil},
		{"one day", "", ", prefers: 09:00-12:00", []planning.Interval{{Start: 9 * hour, End: 12 * hour}}},
		{
			"every day", "from: 2026-11-02\nto: 2026-11-03\n", `, prefers: "09:00-10:00, 14:00-15:00"`,
			[]planning.Interval{{Start: 9 * hour, End: 10 * hour}, {Start: 14 * hour, End: 15 * hour}, {Start: day + 9*hour, End: day + 10*hour}, {Start: day + 14*hour, End: day + 15*hour}},
		},
		{"a date", "from: 2026-11-02\nto: 2026-11-03\n", ", prefers: {2026-11-03: 09:00-12:00}", []planning.Interval{{Start: day + 9*hour, End: day + 12*hour}}},
		{"another date", "from: 2026-11-02\nto: 2026-11-03\n", ", prefers: {2026-11-09: 09:00-12:00}", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, err := config.Parse([]byte(tt.period + "recruiters: {Ada: {capacity: 1" + tt.prefers + "}}\ncandidates: {Zoe: {meet: [Ada]" + tt.prefers + "}}\n"))
			require.NoError(t, err)

			p, _, err := f.Problem(string(f.From), string(f.To))
			require.NoError(t, err)
			require.Equal(t, tt.want, p.Recruiters[0].Prefers)
			require.Equal(t, tt.want, p.Candidates[0].Prefers)
			require.Nil(t, p.Recruiters[0].Availability)
		})
	}

	for _, who := range []string{"recruiters: {Ada: {prefers: 12:00-09:00}}\ncandidates: {Zoe: {meet: [Ada]}}", "recruiters: {Ada: }\ncandidates: {Zoe: {meet: [Ada], prefers: 9h}}"} {
		f, err := config.Parse([]byte(who + "\n"))
		if err == nil {
			_, _, err = f.Problem("", "")
		}

		require.Error(t, err, who)
	}
}

// A date out of the period is told, as that of an availability is.
func TestTheHoursPreferredOutOfThePeriod(t *testing.T) {
	t.Parallel()

	f, err := config.Parse([]byte("from: 2026-11-02\nto: 2026-11-03\nrecruiters: {Ada: {prefers: {2026-11-09: 09:00-12:00}}}\ncandidates: {Zoe: {meet: [Ada], prefers: {2026-11-10: 09:00-12:00}}}\n"))
	require.NoError(t, err)

	dates, err := config.Period(string(f.From), string(f.To))
	require.NoError(t, err)

	doubts := f.Doubts(dates)
	require.Len(t, doubts, 2)

	for i, name := range []string{"Ada", "Zoe"} {
		require.Equal(t, name, doubts[i].About)
		require.Contains(t, doubts[i].Text, "prefers hours on ")
		require.Contains(t, doubts[i].Text, "outside the period")
	}
}
