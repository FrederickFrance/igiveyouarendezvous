package planning_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// recruiter-idle-max counts all the free time inside the day of the
// recruiter who has the most of it, and not their longest wait: two waits
// of half an hour are an hour, more than one wait of three quarters. A
// break of the day between two interviews is waited through like any other
// time. Its descriptions say so wherever one is read: they read as if it
// were the longest single wait.
func TestRecruiterIdleMaxCountsAllTheWaitsOfTheDay(t *testing.T) {
	t.Parallel()

	p := &planning.Problem{
		Recruiters: []planning.Recruiter{{Name: "Xu"}},
		Candidates: []planning.Candidate{{Name: "Ada"}, {Name: "Bo"}, {Name: "Cy"}},
		Requests:   []planning.Request{{Candidate: 0, Recruiter: 0}, {Candidate: 1, Recruiter: 0}, {Candidate: 2, Recruiter: 0}},
	}
	o := planning.Options{
		Day:        []planning.Interval{{Start: clock(9, 0), End: clock(15, 0)}},
		Duration:   time.Hour,
		Step:       15 * time.Minute,
		MaxGap:     planning.Gap{Duration: planning.NoLimit},
		Objectives: []planning.Objective{planning.MaxMeetings, planning.MinRecruiterIdleMax},
	}

	idle := func(o planning.Options, starts ...time.Duration) int {
		s := &planning.Schedule{}
		for c, start := range starts {
			s.Interviews = append(s.Interviews, planning.Interview{
				Candidate: c, Recruiters: []int{0}, Requests: []int{c}, Start: start, End: start + time.Hour,
			})
		}

		scores, err := planning.Evaluate(p, o, s)
		require.NoError(t, err)

		return valueOf(t, scores, planning.MinRecruiterIdleMax)
	}

	require.Equal(t, 60, idle(o, clock(9, 0), clock(10, 30), clock(12, 0)), "two waits of half an hour")
	require.Equal(t, 45, idle(o, clock(9, 0), clock(10, 0), clock(11, 45)), "one wait of three quarters")
	require.Equal(t, 30, idle(o, clock(9, 0), clock(10, 15), clock(11, 30)), "two waits of a quarter")
	require.Equal(t, 0, idle(o, clock(9, 0), clock(10, 0), clock(11, 0)), "no wait")

	lunch := o
	lunch.Breaks = []planning.Interval{{Start: clock(12, 0), End: clock(13, 0)}}
	require.Equal(t, 60, idle(lunch, clock(10, 0), clock(11, 0), clock(13, 0)), "the break between two interviews")

	// What is read of it, in the library, the two READMEs and the page.
	require.Equal(t, "minimise the free time inside the day of the recruiter who has the most of it, "+
		"all their waits of that day together", planning.MinRecruiterIdleMax.Description())

	for file, line := range map[string]string{
		"README.md": "| `recruiter-idle-max` | minimise the free time inside the day of the recruiter who has the most " +
			"of it, all their waits of that day together",
		"README.fr.md": "| `recruiter-idle-max` | minimise le temps libre à l'intérieur de la journée du recruteur " +
			"qui en a le plus, toutes ses attentes de ce jour-là ensemble",
		filepath.Join("web", "app.js"): `{ name: "recruiter-idle-max", en: "Least waiting, in a day, of the recruiter ` +
			`who waits most", fr: "Le moins d'attente possible, sur une journée, pour le recruteur qui attend le plus" }`,
	} {
		text, err := os.ReadFile(filepath.Join("..", file))
		require.NoError(t, err)
		require.Contains(t, string(text), line, file)
		require.NotContains(t, string(text), "ongest wait of a recruiter", file)
		require.NotContains(t, string(text), "plus longue attente d'un recruteur", file)
		require.NotContains(t, string(text), "plus long temps libre", file)
	}
}
