package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The file tells from how long a wait is of use; nothing leaves the
// default to the library.
func TestTheUsefulBreakOfTheFile(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]time.Duration{"useful-break: 1h30\n": 90 * time.Minute, "": 0} {
		f, err := config.Parse([]byte(text + "objectives: [meetings, recruiter-crumbs]\n" + roomPeople))
		require.NoError(t, err)

		_, o, err := f.Problem("", "")
		require.NoError(t, err)
		require.Equal(t, want, o.UsefulBreak)
		require.Equal(t, []planning.Objective{planning.MaxMeetings, planning.MinRecruiterCrumbs}, o.Objectives)
	}
}
