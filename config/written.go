package config

import (
	"slices"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// Written is a plan as it was written, whoever is no longer in the problem
// included: what people were told. The indexes past those of the problem
// are those of the names that are gone.
type Written struct {
	Schedule *planning.Schedule
	// Candidates, Recruiters and Rooms are the names by index, those of the
	// problem first; the rooms by index less one, as
	// planning.Interview.Room counts from 1.
	Candidates, Recruiters, Rooms []string
}

// writtenPlan reads the interviews of f as they are.
func writtenPlan(p *planning.Problem, f *planFile, dates []string) *Written {
	w := &Written{Schedule: &planning.Schedule{}}

	for c := range p.Candidates {
		w.Candidates = append(w.Candidates, p.Candidates[c].Name)
	}

	for h := range p.Recruiters {
		w.Recruiters = append(w.Recruiters, p.Recruiters[h].Name)
	}

	for _, r := range p.Rooms {
		w.Rooms = append(w.Rooms, r.Name)
	}

	at := func(names *[]string, name string) int {
		name = NormalizeName(name)

		i := slices.Index(*names, name)
		if i < 0 {
			i = len(*names)
			*names = append(*names, name)
		}

		return i
	}

	for _, e := range f.Candidates {
		for i := range e.Value.Interviews {
			pi := &e.Value.Interviews[i]
			when, err := ParseInterval(pi.Time)
			if err != nil {
				continue // told already, but for somebody who is gone
			}

			day, err := dayIn(pi.Date, dates)
			if err != nil {
				continue
			}

			shift := time.Duration(day) * planning.DayLength
			iv := planning.Interview{Candidate: at(&w.Candidates, e.Name), Start: when.Start + shift, End: when.End + shift}

			for _, name := range pi.Recruiters {
				iv.Recruiters = append(iv.Recruiters, at(&w.Recruiters, name))
			}

			slices.Sort(iv.Recruiters)

			if NormalizeName(pi.Room) != "" {
				iv.Room = at(&w.Rooms, pi.Room) + 1
			}

			w.Schedule.Interviews = append(w.Schedule.Interviews, iv)
		}
	}

	return w
}
