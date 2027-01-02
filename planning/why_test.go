package planning_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// whyNot asks why the first candidate is not received in the schedule of a day of
// standInDay, and says what would be enough: one word for each way.
func whyNot(t *testing.T, p *planning.Problem, o planning.Options, s *planning.Schedule) (string, *planning.Explanation) {
	t.Helper()

	const c = 0

	e, err := planning.Explain(t.Context(), p, o, planning.SearchOptions{Seed: 1, Iterations: 500}, s, c)
	if err != nil {
		t.Fatal(err)
	}

	var out []string

	for i := range e.Ways {
		way := &e.Ways[i]
		if !slices.ContainsFunc(way.Schedule.Interviews, func(iv planning.Interview) bool { return iv.Candidate == c }) {
			t.Errorf("way %d does not receive them", way.Kind)
		}

		switch way.Kind {
		case planning.PlaceLeft:
			out = append(out, "place")
		case planning.CallingBack:
			text := fmt.Sprint("call ", way.Called)
			if len(way.LeftOut) > 0 {
				text += fmt.Sprint(" not ", way.LeftOut)
			}

			out = append(out, text)
		case planning.MoreHours:
			var there []string

			for _, one := range way.There {
				name := "them"
				if one.Recruiter >= 0 {
					name = p.Recruiters[one.Recruiter].Name
				}

				there = append(there, fmt.Sprint(name, " ", one.Times))
			}

			out = append(out, strings.Join(there, " and "))
		case planning.LongerDay:
			parts := []string{fmt.Sprint("day ", way.Times)}
			for _, one := range way.There {
				parts = append(parts, fmt.Sprint(one.Recruiter, " ", one.Times))
			}

			out = append(out, strings.Join(parts, " with "))
		case planning.MoreMeetings:
			out = append(out, "more "+p.Recruiters[way.Recruiter].Name)
		case planning.MorePerDay:
			out = append(out, "more a day")
		case planning.MoreRooms:
			out = append(out, "room")
		case planning.LongerWait:
			out = append(out, "wait")
		case planning.InPlaceOf:
			out = append(out, "not "+p.Candidates[way.LeftOut[0]].Name)
		}

		if len(way.Rehoused) > 0 {
			out[len(out)-1] += fmt.Sprint(" rooms ", way.Rehoused)
		}
	}

	return strings.Join(out, ", "), e
}

// hours are those of the day from a half hour to another.
func hours(from, to int) []planning.Interval {
	return []planning.Interval{{Start: 9*time.Hour + time.Duration(from)*30*time.Minute, End: 9*time.Hour + time.Duration(to)*30*time.Minute}}
}

func TestExplainTheLeastChangeFirst(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, want string
		req        []planning.Request
		ivs        []planning.Interview
		change     func(p *planning.Problem, o *planning.Options)
	}{
		{
			"a place is left", "place",
			[]planning.Request{meets(0, ada), meets(1, ada)}, []planning.Interview{at(0, 1, []int{ada}, []int{1})},
			func(*planning.Problem, *planning.Options) {},
		},
		{
			"somebody can move", "call [1], them [09:30-10:00], not C1",
			[]planning.Request{meets(0, ada), meets(1, ada)}, []planning.Interview{at(0, 1, []int{ada}, []int{1})},
			func(p *planning.Problem, _ *planning.Options) { p.Candidates[0].Availability = hours(0, 1) },
		},
		{
			"somebody is fixed", "them [09:30-10:00]",
			[]planning.Request{meets(0, ada), meets(1, ada)}, []planning.Interview{at(0, 1, []int{ada}, []int{1})},
			func(p *planning.Problem, _ *planning.Options) { p.Candidates[0].Availability = hours(0, 1) },
		},
		{
			"half an hour more", "Ada [10:00-10:30], not C1, not C2",
			[]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
			[]planning.Interview{at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2})},
			func(p *planning.Problem, _ *planning.Options) { p.Recruiters[ada].Availability = hours(0, 2) },
		},
		{
			"a longer day", "day [10:00-10:30], not C1, not C2",
			[]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
			[]planning.Interview{at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2})},
			func(_ *planning.Problem, o *planning.Options) { o.Day = hours(0, 2) },
		},
		{
			"a longer day, and somebody who has hours of their own", "day [10:00-10:30] with 0 [10:00-10:30], not C1, not C2",
			[]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
			[]planning.Interview{at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2})},
			func(p *planning.Problem, o *planning.Options) {
				o.Day, p.Recruiters[ada].Availability = hours(0, 2), hours(0, 2)
			},
		},
		{
			"a longer day, and the candidate", "day [10:00-10:30] with -1 [10:00-10:30], not C1, not C2",
			[]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
			[]planning.Interview{at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2})},
			func(p *planning.Problem, o *planning.Options) {
				o.Day, p.Candidates[0].Availability = hours(0, 2), hours(0, 2)
			},
		},
		{
			"two meetings out of the day, in a row", "day [09:30-10:30]",
			[]planning.Request{meets(0, ada), meets(0, bob)}, nil,
			func(p *planning.Problem, o *planning.Options) {
				o.Day = hours(0, 1)
				p.Recruiters[ada].MaxMeetings, p.Recruiters[bob].MaxMeetings = 1, 1
				p.Candidates[0].Availability = hours(1, 9)
			},
		},
		{
			"an order, among those who meet nobody in common", "day [09:30-10:00] with -1 [09:30-10:00], not C1",
			[]planning.Request{meets(0, ada), meets(1, bob)}, []planning.Interview{at(0, 1, []int{bob}, []int{1})},
			func(p *planning.Problem, o *planning.Options) {
				o.Day = hours(0, 1)
				p.Precedences = []planning.Precedence{{Before: 1, After: 0}}
				p.Candidates[0].Availability, p.Candidates[1].Availability = hours(0, 1), hours(0, 1)
			},
		},
		{
			"a room that is exchanged", "call [] rooms [1], day [09:30-10:00] with -1 [09:30-10:00], room, not C1",
			[]planning.Request{meets(0, ada), meets(1, bob)}, []planning.Interview{at(0, 1, []int{bob}, []int{1})},
			func(p *planning.Problem, o *planning.Options) {
				o.Day = hours(0, 1)
				p.Candidates[0].Availability, p.Candidates[0].Seats = hours(0, 1), 3
				p.Rooms = []planning.Room{{Name: "Small", Seats: 2}, {Name: "Big", Seats: 4}}
			},
		},
		{
			"never together", "them [09:00-09:30], Ada [11:00-11:30]",
			[]planning.Request{meets(0, ada)}, nil,
			func(p *planning.Problem, _ *planning.Options) {
				p.Recruiters[ada].Availability, p.Candidates[0].Availability = hours(0, 1), hours(4, 5)
			},
		},
		{
			"two of them longer", "Ada [09:30-10:00] and Bob [10:00-10:30]",
			[]planning.Request{meets(0, ada), meets(0, bob), meets(1, ada), meets(2, bob), meets(3, bob)},
			[]planning.Interview{at(0, 1, []int{ada}, []int{2}), at(0, 2, []int{bob}, []int{3}), at(1, 3, []int{bob}, []int{4})},
			func(p *planning.Problem, _ *planning.Options) {
				p.Recruiters[ada].Availability, p.Recruiters[bob].Availability = hours(0, 1), hours(0, 2)
			},
		},
		{
			"one meeting more", "more Ada, not C1",
			[]planning.Request{meets(0, ada), meets(1, ada)}, []planning.Interview{at(0, 1, []int{ada}, []int{1})},
			func(p *planning.Problem, _ *planning.Options) { p.Recruiters[ada].MaxMeetings = 1 },
		},
		{
			"one room more", "them [09:30-10:00], room, not C1",
			[]planning.Request{meets(0, ada), meets(1, bob)}, []planning.Interview{at(0, 1, []int{bob}, []int{1})},
			func(p *planning.Problem, o *planning.Options) {
				o.Rooms, p.Candidates[0].Availability, p.Recruiters[bob].Availability = 1, hours(0, 1), hours(0, 1)
			},
		},
		{
			"a longer wait", "Ada [11:00-11:30], Bob [09:30-10:00], wait",
			[]planning.Request{meets(0, ada), meets(0, bob)}, nil,
			func(p *planning.Problem, o *planning.Options) {
				o.MaxGap = planning.Gap{}
				p.Recruiters[ada].Availability, p.Recruiters[bob].Availability = hours(0, 1), hours(5, 6)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o, s := standInDay(tt.req, tt.ivs...)
			tt.change(p, &o)

			switch tt.name {
			case "somebody is fixed":
				s.Interviews[0].Fixed = true
			case "a room that is exchanged":
				s.Interviews[0].Room = 2
			}

			if got, _ := whyNot(t, p, o, s); got != tt.want {
				t.Errorf("enough: %s, want %s", got, tt.want)
			}
		})
	}
}

// Nobody is enough alone: the fewest found, together.
func TestExplainSeveralAtOnce(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, bob), meets(1, ada), meets(2, ada), meets(3, bob), meets(4, bob), meets(5, dan)},
		at(0, 1, []int{ada}, []int{2}), at(1, 2, []int{ada}, []int{3}), at(0, 3, []int{bob}, []int{4}), at(1, 4, []int{bob}, []int{5}), at(0, 5, []int{dan}, []int{6}))
	o.Day, o.MaxGap = hours(0, 2), planning.Gap{}
	p.Recruiters[ada].MaxMeetings, p.Recruiters[bob].MaxMeetings = 2, 2 // a longer day is no help
	p.Candidates[0].Availability = hours(0, 2)
	p.Candidates[2].Priority, p.Candidates[3].Priority = 2, 2

	if got, _ := whyNot(t, p, o, s); got != "call [] not [1 4]" {
		t.Errorf("enough: %s", got)
	}

	// Who is required stays.
	p.Candidates[1].Required, p.Candidates[2].Required = true, true

	if got, _ := whyNot(t, p, o, s); got != "" {
		t.Errorf("enough, with Ada taken for good: %s", got)
	}
}

// The others left out of the schedule do not take the place, and those who are
// in it stay where they are but for those named.
func TestExplainMovesNobodyElse(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada), meets(3, ada), meets(4, bob)},
		at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2}), at(3, 4, []int{bob}, []int{4}))
	p.Recruiters[ada].Availability = hours(0, 2)
	p.Candidates[1].Priority = 3

	got, e := whyNot(t, p, o, s)
	if got != "Ada [10:00-10:30], not C2, not C1" { // C3 is out as well, and C1 comes before
		t.Errorf("enough: %s", got)
	}

	if !e.Alone || e.Received {
		t.Errorf("alone %v, received %v", e.Alone, e.Received)
	}

	for _, way := range e.Ways {
		for _, iv := range way.Schedule.Interviews {
			was := slices.IndexFunc(s.Interviews, func(was planning.Interview) bool { return was.Candidate == iv.Candidate })
			if iv.Candidate != 0 && (was < 0 || s.Interviews[was].Start != iv.Start || iv.Fixed) {
				t.Errorf("way %d: %v, who was not asked to change", way.Kind, iv)
			}
		}
	}
}

func TestExplainWhenTheMeetingsCouldBe(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{
		meets(0, ada), {Candidate: 0, Recruiter: bob, Choice: 1}, {Candidate: 0, Recruiter: cid, Choice: 1, Duration: time.Hour}, {Candidate: 0, Recruiter: dan, Optional: true},
		meets(1, ada), meets(2, bob), meets(3, bob),
	}, at(0, 1, []int{ada}, []int{4}), at(1, 2, []int{bob}, []int{5}), at(2, 3, []int{bob}, []int{6}))
	o.Breaks = hours(3, 4)
	p.Candidates[0].Availability = hours(0, 5)
	p.Recruiters[ada].MaxMeetings = 1
	p.Recruiters[bob].Availability = hours(1, 3)
	p.Recruiters[cid].Availability = hours(4, 5)

	_, e := whyNot(t, p, o, s)
	if len(e.Meetings) != 2 {
		t.Fatalf("meetings %v: a guest is not needed", e.Meetings)
	}

	for i, want := range []string{
		"[0] 30m0s together [09:00-10:30 11:00-11:30] free [09:30-10:30 11:00-11:30] full [0]",
		"[1 2] 30m0s together [09:30-10:30 11:00-11:30] free [] full []",
	} {
		m := e.Meetings[i]
		if got := fmt.Sprint(m.Requests, " ", m.Length, " together ", m.Together, " free ", m.Free, " full ", m.Full); got != want {
			t.Errorf("meeting %d: %s, want %s", i, got, want)
		}
	}
}

// Somebody whose absence would leave another alone in a sitting for two is not
// to be left out.
func TestExplainLeavesNobodyAloneInASitting(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, bob), meets(1, ada), meets(1, bob), meets(2, ada)},
		at(0, 1, []int{ada}, []int{1}), at(0, 2, []int{ada}, []int{3}), at(1, 1, []int{bob}, []int{2}))
	p.Recruiters[ada].Capacity, p.Recruiters[ada].MinCapacity = 2, 2
	p.Recruiters[ada].Availability, p.Recruiters[bob].Availability = hours(0, 1), hours(1, 2)

	if got, _ := whyNot(t, p, o, s); strings.Contains(got, "not C1") || !strings.HasPrefix(got, "Bob") {
		t.Errorf("enough: %s", got)
	}
}

// Somebody else who is left out does not come in with them, though there is room
// for both, and who is required is not asked to leave.
func TestExplainIsAboutOneCandidate(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)}, at(0, 1, []int{ada}, []int{1}))

	if got, e := whyNot(t, p, o, s); got != "place" || len(e.Ways[0].Schedule.Interviews) != 2 {
		t.Errorf("enough: %s, %v", got, e.Ways)
	}

	o.Rooms = 4 // the rooms are everybody's: the whole problem is looked at

	if got, e := whyNot(t, p, o, s); got != "place" || len(e.Ways[0].Schedule.Interviews) != 2 {
		t.Errorf("enough, with rooms: %s, %v", got, e.Ways)
	}

	p.Recruiters[ada].Availability, p.Candidates[1].Required = hours(0, 1), true

	if got, _ := whyNot(t, p, o, s); got != "Ada [09:30-10:00]" {
		t.Errorf("enough, C1 being required: %s", got)
	}
}

// Of an interview that begins in the hours written, only what is out of them is
// asked for.
func TestExplainTheHoursThatAreMissing(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{{Candidate: 0, Recruiter: ada, Duration: 90 * time.Minute}})
	p.Recruiters[ada].Availability = hours(0, 2)

	if got, _ := whyNot(t, p, o, s); got != "Ada [10:00-10:30]" {
		t.Errorf("enough: %s", got)
	}
}

// A recruiter with two desks, or who receives two at once, is free until both
// are taken.
func TestExplainTheHoursOfADeskAndOfASitting(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(r *planning.Recruiter){
		"desks": func(r *planning.Recruiter) { r.Desks = 2 }, "capacity": func(r *planning.Recruiter) { r.Capacity = 2 },
	} {
		p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, dan), meets(1, ada), meets(2, ada), meets(3, ada)},
			at(0, 1, []int{ada}, []int{2}), at(0, 2, []int{ada}, []int{3}), at(1, 3, []int{ada}, []int{4}))
		change(&p.Recruiters[ada])

		if p.Recruiters[ada].Desks > 1 {
			s.Interviews[0].Desk, s.Interviews[1].Desk, s.Interviews[2].Desk = 1, 2, 1
		}

		p.Recruiters[dan].Availability = []planning.Interval{}

		if _, e := whyNot(t, p, o, s); fmt.Sprint(e.Meetings[0].Free) != "[09:30-12:00]" {
			t.Errorf("%s: free %v", name, e.Meetings[0].Free)
		}
	}
}

// A guest, and the meetings of an organisation, are nothing they need.
func TestExplainWhoNeedsNothing(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{{Candidate: 0, Recruiter: ada, Optional: true}})
	if _, e := whyNot(t, p, o, s); !e.NeedsNothing || e.Received {
		t.Errorf("a guest alone: needs nothing %v, received %v", e.NeedsNothing, e.Received)
	}

	p, o, s = standInDay([]planning.Request{{Candidate: 0, Recruiter: ada, Shared: 1}, {Candidate: 1, Recruiter: ada, Shared: 1}})
	p.Organisations = []planning.Organisation{{Name: "Acme", Members: []int{0, 1}}}

	if _, e := whyNot(t, p, o, s); !e.NeedsNothing {
		t.Error("a delegate: something is needed")
	}
}

// Calling somebody back takes the time there is: when it was cut, the
// explanation says so, even if another search came after it, and what is
// quick to look for is found all the same.
func TestExplainSaysItWasCut(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, bob), meets(1, ada), meets(2, ada), meets(3, bob), meets(4, bob)},
		at(0, 1, []int{ada}, []int{2}), at(1, 2, []int{ada}, []int{3}), at(0, 3, []int{bob}, []int{4}), at(1, 4, []int{bob}, []int{5}))
	o.Day = hours(0, 2)

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	// No patience: the search of whom to call back goes on as long as it may.
	e, err := planning.Explain(ctx, p, o, planning.SearchOptions{Seed: 1, Workers: 1}, s, 0)
	if err != nil || !e.Cut || len(e.Ways) == 0 || e.Ways[0].Kind != planning.LongerDay {
		t.Errorf("cut %v, ways %v, %v", e.Cut, e.Ways, err)
	}

	// Two to call back are found at once, and the search of one was cut.
	p, o, s = standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)}, at(0, 1, []int{ada}, []int{1}), at(1, 2, []int{ada}, []int{2}))
	p.Candidates[0].Availability, p.Candidates[1].Availability, p.Candidates[2].Availability = hours(0, 1), hours(0, 2), hours(1, 3)

	again, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()

	e, err = planning.Explain(again, p, o, planning.SearchOptions{Seed: 1, Workers: 1}, s, 0)
	if err != nil || !e.Cut || len(e.Ways) == 0 || len(e.Ways[0].Called) != 2 {
		t.Errorf("cut %v, ways %v, %v", e.Cut, e.Ways, err)
	}
}

// One to call back is the fewest: the search does not go on for all the time
// it has, in a browser either, where no timer fires while it runs.
func TestExplainStopsAtOneToCallBack(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada)}, at(0, 1, []int{ada}, []int{1}))
	p.Candidates[0].Availability = hours(0, 1)

	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()

	began := time.Now()

	e, err := planning.Explain(ctx, p, o, planning.SearchOptions{Seed: 1, Workers: 1}, s, 0)
	if took := time.Since(began); err != nil || e.Cut || len(e.Ways) == 0 || len(e.Ways[0].Called) != 1 || took > 15*time.Second {
		t.Errorf("in %s: cut %v, ways %v, %v", took, e.Cut, e.Ways, err)
	}
}

// Out of time, the explanation says so.
func TestExplainOutOfTime(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada)}, at(0, 1, []int{ada}, []int{1}))
	p.Candidates[0].Availability = hours(0, 1)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	e, err := planning.Explain(ctx, p, o, planning.SearchOptions{Iterations: 10}, s, 0)
	if err != nil || !e.Cut || len(e.Meetings) != 1 {
		t.Errorf("cut %v, meetings %v, %v", e.Cut, e.Meetings, err)
	}

	if _, e := whyNot(t, p, o, s); e.Cut {
		t.Error("cut, with the time it needs")
	}
}

func TestExplainWhoIsReceived(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), {Candidate: 0, Recruiter: bob, Optional: true}}, at(0, 0, []int{ada}, []int{0}))

	if got, e := whyNot(t, p, o, s); got != "" || !e.Received {
		t.Errorf("enough: %s, received %v", got, e.Received)
	}

	for _, c := range []int{-1, 1} {
		if _, err := planning.Explain(t.Context(), p, o, planning.SearchOptions{Iterations: 1}, s, c); err == nil {
			t.Errorf("candidate %d: no error", c)
		}
	}
}

// What a schedule is refused for with a Fixed interview that is not: a sitting
// too small once somebody is left out.
func TestExplainLeavesNoSittingTooSmall(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, bob), meets(1, ada), meets(1, bob), meets(2, ada)},
		at(0, 1, []int{ada}, []int{2}), at(0, 2, []int{ada}, []int{4}), at(1, 1, []int{bob}, []int{3}))
	o.MaxGap = planning.Gap{}
	p.Recruiters[ada].Capacity, p.Recruiters[ada].MinCapacity = 2, 2
	p.Recruiters[ada].Availability, p.Recruiters[bob].Availability = hours(0, 1), hours(1, 2)

	// Of the two who sit with Ada, only C1 leaves the time of Bob as well;
	// C0 then sits with C2.
	if got, _ := whyNot(t, p, o, s); !strings.HasSuffix(got, "not C1") || strings.Contains(got, "not C2") {
		t.Errorf("enough: %s", got)
	}
}
