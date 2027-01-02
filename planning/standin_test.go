package planning_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

// The people of these tests, by their place in the problem.
const (
	ada = iota
	bob
	cid
	dan
)

// standInDay is a day from 9:00 to 12:00 with four recruiters, whose requests
// are req and whose interviews, of half an hour, are ivs.
func standInDay(req []planning.Request, ivs ...planning.Interview) (*planning.Problem, planning.Options, *planning.Schedule) {
	p := &planning.Problem{Requests: req}
	for _, name := range []string{"Ada", "Bob", "Cid", "Dan"} {
		p.Recruiters = append(p.Recruiters, planning.Recruiter{Name: name})
	}

	for r := range req {
		for len(p.Candidates) <= req[r].Candidate {
			p.Candidates = append(p.Candidates, planning.Candidate{Name: fmt.Sprintf("C%d", len(p.Candidates))})
		}
	}

	s := &planning.Schedule{Interviews: ivs}

	for r := range req {
		if !slices.ContainsFunc(ivs, func(iv planning.Interview) bool { return slices.Contains(iv.Requests, r) }) {
			s.Unscheduled = append(s.Unscheduled, r)
		}
	}

	return p, planning.Options{Day: []planning.Interval{{Start: 9 * time.Hour, End: 12 * time.Hour}}, Duration: 30 * time.Minute, MaxGap: planning.Gap{Duration: planning.NoLimit}}, s
}

// at is the interview of candidate c that holds requests, half hour n of the day.
func at(n, c int, recruiters, requests []int) planning.Interview {
	start := 9*time.Hour + time.Duration(n)*30*time.Minute

	return planning.Interview{Candidate: c, Recruiters: recruiters, Requests: requests, Start: start, End: start + 30*time.Minute}
}

// toldIn says what becomes of each interview of those away: "9:00 C0 Bob",
// "9:00 C0 alone" without them, "9:00 C0 -" when nobody holds it.
func toldIn(p *planning.Problem, r *planning.Replaced) string {
	var out []string

	for i, iv := range r.Given {
		by := []string{}
		for _, sub := range r.By[i] {
			by = append(by, p.Recruiters[sub.By].Name)
		}

		out = append(out, fmt.Sprintf("%s %s %s", planning.Clock(iv.Start), p.Candidates[iv.Candidate].Name, strings.Join(by, "+")))
	}

	for _, iv := range r.Without {
		out = append(out, fmt.Sprintf("%s %s without", planning.Clock(iv.Start), p.Candidates[iv.Candidate].Name))
	}

	for _, iv := range r.Out {
		out = append(out, fmt.Sprintf("%s %s -", planning.Clock(iv.Start), p.Candidates[iv.Candidate].Name))
	}

	slices.Sort(out)

	return strings.Join(out, ", ")
}

// replaceAda has Ada away, checks that what is left holds in the problem that
// StandIn gives, and returns what was told.
func replaceAda(t *testing.T, p *planning.Problem, o planning.Options, s *planning.Schedule) (string, *planning.Replaced) {
	t.Helper()

	if err := planning.Check(p, o, s); err != nil {
		t.Fatalf("the schedule given: %v", err)
	}

	r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada}})
	if err != nil {
		t.Fatal(err)
	}

	checkStoodIn(t, o, r)

	return toldIn(p, r), r
}

// checkStoodIn checks the schedule in the problem where the stand-ins hold
// their places, when it holds every candidate whole.
func checkStoodIn(t *testing.T, o planning.Options, r *planning.Replaced) {
	t.Helper()

	if !r.Proven {
		t.Error("not proven")
	}

	if len(r.Out) > 0 {
		return
	}

	if err := planning.Check(r.Problem, o, r.Schedule); err != nil {
		t.Errorf("with the stand-ins: %v", err)
	}
}

func meets(c, h int) planning.Request { return planning.Request{Candidate: c, Recruiter: h} }

func TestReplaceTakesTheStandInsInTheirOrder(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada), meets(3, bob), meets(4, cid)},
		at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{ada}, []int{1}), at(2, 2, []int{ada}, []int{2}),
		at(1, 3, []int{bob}, []int{3}), at(2, 4, []int{cid}, []int{4}))
	p.Recruiters[ada].StandIns = []int{cid, bob}

	if got, _ := replaceAda(t, p, o, s); got != "09:00 C0 Cid, 09:30 C1 Cid, 10:00 C2 Bob" {
		t.Errorf("told %s", got)
	}
}

// The first stand-in alone would hold one of two: the interviews are given
// together, and not one by one.
func TestReplaceHoldsTheMostInterviews(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, cid)},
		at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{ada}, []int{1}), at(1, 2, []int{cid}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob, cid}
	p.Recruiters[bob].MinGap = 30 * time.Minute

	if got, _ := replaceAda(t, p, o, s); got != "09:00 C0 Cid, 09:30 C1 Bob" {
		t.Errorf("told %s", got)
	}
}

func TestReplaceHoldsTheHighestPriorityFirst(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
		at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{ada}, []int{1}), at(2, 2, []int{ada}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob}
	p.Recruiters[bob].MinGap = 30 * time.Minute
	p.Candidates[1].Priority = 2

	got, r := replaceAda(t, p, o, s)
	if got != "09:00 C0 -, 09:30 C1 Bob, 10:00 C2 -" {
		t.Errorf("told %s", got)
	}

	if want := "Bob has 0s between two interviews (09:00-09:30 and 09:30-10:00), less than their gap of 30m0s"; r.Why[0] != want {
		t.Errorf("why %q, want %q", r.Why[0], want)
	}

	if want := []int{0, 2}; !slices.Equal(r.Schedule.Unscheduled, want) {
		t.Errorf("unscheduled %v, want %v", r.Schedule.Unscheduled, want)
	}
}

// What keeps a stand-in from an interview, and how it is told.
func TestReplaceTellsWhyNobodyCan(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name, why string
		change    func(p *planning.Problem, o *planning.Options)
	}{
		{"nobody", "nobody stands in for Ada", func(p *planning.Problem, _ *planning.Options) { p.Recruiters[ada].StandIns = nil }},
		{"elsewhere", "Bob is not available 09:00-09:30", func(p *planning.Problem, _ *planning.Options) {
			p.Recruiters[bob].Availability = []planning.Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}
		}},
		{"busy", "Cid is with C1 09:00-09:30", func(p *planning.Problem, _ *planning.Options) { p.Recruiters[ada].StandIns = []int{cid} }},
		{"met already", "C0 is to meet Dan too", func(p *planning.Problem, _ *planning.Options) { p.Recruiters[ada].StandIns = []int{dan} }},
		{"enough", "Cid has 1 meeting at most", func(p *planning.Problem, _ *planning.Options) {
			p.Recruiters[ada].StandIns = []int{cid}
			p.Recruiters[cid].MaxMeetings = 1
		}},
		{"two of them", "Bob is not available 09:00-09:30; C0 is to meet Dan too", func(p *planning.Problem, _ *planning.Options) {
			p.Recruiters[ada].StandIns = []int{bob, dan}
			p.Recruiters[bob].Availability = []planning.Interval{{Start: 10 * time.Hour, End: 12 * time.Hour}}
		}},
		{"too small a room", "Bob receives up to 4 candidates at once, and Cabin has 2 seats", func(p *planning.Problem, _ *planning.Options) {
			p.Rooms = []planning.Room{{Name: "Cabin", Seats: 2}, {Name: "Hall"}, {Name: "Attic"}}
			p.Recruiters[bob].Capacity = 4
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, dan), meets(1, cid)},
				at(0, 0, []int{ada}, []int{0}), at(1, 0, []int{dan}, []int{1}), at(0, 1, []int{cid}, []int{2}))
			p.Recruiters[ada].StandIns = []int{bob}
			tt.change(p, &o)

			if p.Recruiters[cid].MaxMeetings > 0 { // and free
				s.Interviews[2].Start, s.Interviews[2].End = 11*time.Hour, 11*time.Hour+30*time.Minute
			}

			if len(p.Rooms) > 0 {
				s.Interviews[0].Room, s.Interviews[1].Room, s.Interviews[2].Room = 1, 2, 3
			}

			got, r := replaceAda(t, p, o, s)
			if got != "09:00 C0 -" || r.Why[0] != tt.why {
				t.Errorf("told %s: %v, want %q", got, r.Why, tt.why)
			}
		})
	}
}

func TestReplaceWithoutAGuest(t *testing.T) {
	t.Parallel()

	guest := planning.Request{Candidate: 0, Recruiter: ada, Meeting: 1, Optional: true, Duration: time.Hour}
	host := planning.Request{Candidate: 0, Recruiter: dan, Meeting: 1}
	iv := at(0, 0, []int{ada, dan}, []int{0, 1})
	iv.End += 30 * time.Minute

	p, o, s := standInDay([]planning.Request{guest, host}, iv)
	p.Recruiters[ada].StandIns = []int{bob}

	got, r := replaceAda(t, p, o, s)
	if got != "09:00 C0 without" {
		t.Errorf("told %s", got)
	}

	if now := r.Schedule.Interviews[0]; !slices.Equal(now.Recruiters, []int{dan}) || now.End != 9*time.Hour+30*time.Minute {
		t.Errorf("without their guest: %v", now)
	}
}

// Somebody the candidate could have met instead comes before the stand-ins.
func TestReplaceTakesTheOtherAlternative(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{
		{Candidate: 0, Recruiter: ada, Choice: 1}, {Candidate: 0, Recruiter: cid, Choice: 1},
	}, at(0, 0, []int{ada}, []int{0}))
	p.Recruiters[ada].StandIns = []int{bob}

	got, r := replaceAda(t, p, o, s)
	if got != "09:00 C0 Cid" || !slices.Equal(r.Schedule.Interviews[0].Requests, []int{1}) {
		t.Errorf("told %s, holding %v", got, r.Schedule.Interviews[0].Requests)
	}
}

// A jury, a joint group, a panel and a team are met with the stand-in as
// they were without.
func TestReplaceInAJointInterview(t *testing.T) {
	t.Parallel()

	two := []planning.Request{meets(0, ada), meets(0, dan)}

	for _, tt := range []struct {
		name   string
		req    []planning.Request
		change func(p *planning.Problem, o *planning.Options)
	}{
		{"jury", []planning.Request{{Candidate: 0, Recruiter: dan, With: []int{ada}}}, func(*planning.Problem, *planning.Options) {}},
		{"joint group", two, func(p *planning.Problem, _ *planning.Options) { p.JointGroups = [][]int{{ada, dan}} }},
		{"panel", two, func(p *planning.Problem, _ *planning.Options) { p.Panels = [][]int{{ada, dan}} }},
		{"together", two, func(p *planning.Problem, _ *planning.Options) { p.Candidates[0].Together = true }},
		{"team", []planning.Request{{Candidate: 0, Recruiter: ada, Meeting: 1, Team: 1}, {Candidate: 0, Recruiter: dan, Meeting: 1, Team: 1}},
			func(p *planning.Problem, _ *planning.Options) { p.Teams = [][]int{{ada, dan}} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			held := make([]int, len(tt.req))
			for r := range held {
				held[r] = r
			}

			p, o, s := standInDay(tt.req, at(0, 0, []int{ada, dan}, held))
			p.Recruiters[ada].StandIns = []int{bob}
			p.Recruiters[bob].Duration = time.Hour // the interview lasts as long as it was told
			tt.change(p, &o)

			got, r := replaceAda(t, p, o, s)
			if got != "09:00 C0 Bob" || !slices.Equal(r.Schedule.Interviews[0].Recruiters, []int{bob, dan}) {
				t.Errorf("told %s, with %v", got, r.Schedule.Interviews[0].Recruiters)
			}
		})
	}
}

// A sitting is given whole, or not at all.
func TestReplaceInASitting(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		seats int
		want  string
	}{{2, "09:00 C0 Bob, 09:00 C1 Bob"}, {1, "09:00 C0 -, 09:00 C1 -"}} {
		p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada)}, at(0, 0, []int{ada}, []int{0}), at(0, 1, []int{ada}, []int{1}))
		p.Recruiters[ada].StandIns, p.Recruiters[ada].Capacity, p.Recruiters[bob].Capacity = []int{bob}, 2, tt.seats

		if got, _ := replaceAda(t, p, o, s); got != tt.want {
			t.Errorf("with %d seats: told %s, want %s", tt.seats, got, tt.want)
		}
	}
}

func TestReplaceAtADesk(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, bob)}, at(0, 0, []int{ada}, []int{0}), at(0, 1, []int{bob}, []int{1}))
	p.Recruiters[ada].StandIns, p.Recruiters[bob].Desks = []int{bob}, 2
	s.Interviews[1].Desk = 1

	got, r := replaceAda(t, p, o, s)
	if got != "09:00 C0 Bob" || r.Schedule.Interviews[0].Desk != 2 {
		t.Errorf("told %s, at desk %d", got, r.Schedule.Interviews[0].Desk)
	}
}

func TestReplaceAtSomeTimesOnly(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, ada)},
		at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{ada}, []int{1}), at(3, 2, []int{ada}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob}

	// Away from 9:15 to 10:00: the one under way is not held to its end.
	r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada}, Times: []planning.Interval{{Start: 9*time.Hour + 15*time.Minute, End: 10 * time.Hour}}})
	if err != nil {
		t.Fatal(err)
	}

	checkStoodIn(t, o, r)

	if got := toldIn(p, r); got != "09:00 C0 Bob, 09:30 C1 Bob" {
		t.Errorf("told %s", got)
	}
}

// Two are away from one interview: one stand-in cannot take both places, and
// one who is away takes none.
func TestReplaceTwoAtOnce(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		forDan    []int
		want, why string
	}{
		{[]int{cid, bob}, "09:00 C0 Bob+Cid", ""},
		{[]int{bob}, "09:00 C0 -", "not enough stand-ins for Ada and Dan at once"},
		{[]int{ada}, "09:00 C0 -", "Ada is away too"},
	} {
		p, o, s := standInDay([]planning.Request{{Candidate: 0, Recruiter: dan, With: []int{ada}}}, at(0, 0, []int{ada, dan}, []int{0}))
		p.Recruiters[ada].StandIns, p.Recruiters[dan].StandIns = []int{bob}, tt.forDan

		r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada, dan}})
		if err != nil {
			t.Fatal(err)
		}

		checkStoodIn(t, o, r)

		if got := toldIn(p, r); got != tt.want || tt.why != "" && r.Why[0] != tt.why {
			t.Errorf("told %s (%v), want %s (%s)", got, r.Why, tt.want, tt.why)
		}
	}
}

func TestReplaceRefuses(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada)}, at(0, 0, []int{ada}, []int{0}))

	for _, a := range []planning.Absence{{}, {Recruiters: []int{9}}, {Recruiters: []int{-1}}} {
		if _, err := planning.Replace(p, o, s, a); err == nil {
			t.Errorf("%v away: no error", a.Recruiters)
		}
	}

	for _, list := range [][]int{{ada}, {bob, bob}, {9}} {
		p.Recruiters[ada].StandIns = list
		if err := p.Validate(o); err == nil {
			t.Errorf("stand-ins %v: no error", list)
		}
	}
}

// The list of the stand-ins says who is asked first, over the whole day: Bob
// holds one of two, and it is not the one that would send for Dan.
func TestReplaceAsksTheFirstNamedOverTheDay(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, cid)},
		at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{ada}, []int{1}), at(1, 2, []int{cid}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob, cid, dan}
	p.Recruiters[bob].MinGap = 30 * time.Minute

	if got, _ := replaceAda(t, p, o, s); got != "09:00 C0 Cid, 09:30 C1 Bob" {
		t.Errorf("told %s", got)
	}
}

// The day of a stand-in ends where they said.
func TestReplaceAndTheWayHome(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada)}, at(0, 0, []int{ada}, []int{0}), at(5, 1, []int{ada}, []int{1}))
	p.Candidates[1].Place = "Lille"
	p.Travel = planning.Travel{Journeys: []planning.Journey{{From: "Lille", To: "Paris", Duration: time.Hour}}}
	p.Recruiters[ada].StandIns = []int{bob}
	p.Recruiters[bob].Bases = &planning.Bases{EndsAt: []string{"Paris"}}

	if got, _ := replaceAda(t, p, o, s); got != "09:00 C0 Bob, 11:30 C1 -" {
		t.Errorf("told %s", got)
	}
}

// Somebody met in two meetings has the same stand-in in both; of one, never
// two in the place of two others.
func TestReplaceInTwoMeetings(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{
		{Candidate: 0, Recruiter: ada, Meeting: 1}, {Candidate: 0, Recruiter: dan, Meeting: 1}, {Candidate: 0, Recruiter: ada, Meeting: 2},
	}, at(0, 0, []int{ada, dan}, []int{0, 1}), at(1, 0, []int{ada}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob}

	if got, _ := replaceAda(t, p, o, s); got != "09:00 C0 Bob, 09:30 C0 Bob" {
		t.Errorf("told %s", got)
	}

	// Ada alone, and Dan alone, both away: Bob cannot be met twice.
	p, o, s = standInDay([]planning.Request{meets(0, ada), meets(0, dan)}, at(0, 0, []int{ada}, []int{0}), at(1, 0, []int{dan}, []int{1}))
	p.Recruiters[ada].StandIns, p.Recruiters[dan].StandIns = []int{bob}, []int{bob}

	r, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada, dan}})
	if err != nil {
		t.Fatal(err)
	}

	if got := toldIn(p, r); got != "09:00 C0 Bob, 09:30 C0 -" && got != "09:00 C0 -, 09:30 C0 Bob" || r.Why[0] != "C0 is to meet Bob too" {
		t.Errorf("told %s, %v", got, r.Why)
	}
}

// Who stood in for somebody, and does not come either: those who may stand in
// for the one asked for hold the place, and never that one, nor anybody whose
// place is held that day.
func TestReplaceAStandIn(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, dan)}, at(0, 0, []int{ada}, []int{0}), at(1, 1, []int{dan}, []int{1}))
	p.Recruiters[ada].StandIns = []int{bob, cid}
	p.Recruiters[bob].StandIns = []int{ada}
	p.Recruiters[dan].StandIns = []int{ada}

	_, first := replaceAda(t, p, o, s)

	r, err := planning.Replace(first.Problem, o, first.Schedule, planning.Absence{Recruiters: []int{bob, dan}})
	if err != nil {
		t.Fatal(err)
	}

	if got := toldIn(p, r); got != "09:00 C0 Cid, 09:30 C1 -" || r.Why[0] != "Ada is away too" {
		t.Errorf("told %s, %v", got, r.Why)
	}

	if got, want := r.Problem.Requests[0].StandsFor, []planning.Substitute{{Away: ada, By: cid}}; !slices.Equal(got, want) {
		t.Errorf("stands for %v, want %v", got, want)
	}
}

// A choice is not between panels.
func TestStandInOfAPanelAndAChoice(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{{Candidate: 0, Recruiter: ada, Choice: 1}, {Candidate: 0, Recruiter: cid, Choice: 1}, meets(1, cid)},
		at(0, 0, []int{ada}, []int{0}), at(0, 1, []int{cid}, []int{2}))
	p.Recruiters[ada].StandIns = []int{bob}
	p.Panels = [][]int{{bob, dan}}

	got, r := replaceAda(t, p, o, s)
	if want := "Cid is with C1 09:00-09:30; Bob is in a panel, and C0 has the choice between several people"; got != "09:00 C0 -" || r.Why[0] != want {
		t.Errorf("told %s, %v, want %s", got, r.Why, want)
	}
}

// Away for an hour, Ada is there for the rest of her day, and may stand in for
// somebody then.
func TestReplaceBySomebodyWhoIsBack(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(1, ada), meets(2, dan), meets(3, dan)},
		at(0, 0, []int{ada}, []int{0}), at(4, 1, []int{ada}, []int{1}), at(0, 2, []int{dan}, []int{2}), at(2, 3, []int{dan}, []int{3}))
	p.Recruiters[ada].StandIns, p.Recruiters[dan].StandIns = []int{bob}, []int{ada}

	first, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada}, Times: []planning.Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}})
	if err != nil {
		t.Fatal(err)
	}

	r, err := planning.Replace(first.Problem, o, first.Schedule, planning.Absence{Recruiters: []int{dan}})
	if err != nil {
		t.Fatal(err)
	}

	if got := toldIn(p, r); got != "09:00 C2 -, 10:00 C3 Ada" || r.Why[0] != "Ada is away too" {
		t.Errorf("told %s, %v", got, r.Why)
	}
}

// Dan holds the place of Cid with the candidate, who asked for Cid: he does not
// come back to them in the place of Ada.
func TestReplaceNotByOneAskedForFirst(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, cid), meets(1, cid)},
		at(0, 0, []int{ada}, []int{0}), at(1, 0, []int{cid}, []int{1}), at(4, 1, []int{cid}, []int{2}))
	p.Recruiters[ada].StandIns, p.Recruiters[cid].StandIns = []int{cid}, []int{dan}

	first, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{cid}, Times: []planning.Interval{{Start: 9*time.Hour + 30*time.Minute, End: 10 * time.Hour}}})
	if err != nil {
		t.Fatal(err)
	}

	if got, r := replaceAda(t, first.Problem, o, first.Schedule); got != "09:00 C0 -" || r.Why[0] != "C0 is to meet Cid too" {
		t.Errorf("told %s, %v", got, r.Why)
	}
}

// The same, where the stand-ins are of a panel: what StandIn makes one meeting
// of is not a meeting of theirs.
func TestReplaceNotByOneAskedForFirstInAPanel(t *testing.T) {
	t.Parallel()

	p, o, s := standInDay([]planning.Request{meets(0, ada), meets(0, cid), meets(1, cid)},
		at(0, 0, []int{ada}, []int{0}), at(1, 0, []int{cid}, []int{1}), at(4, 1, []int{cid}, []int{2}))
	p.Panels = [][]int{{bob, dan}}
	p.Recruiters[ada].StandIns, p.Recruiters[cid].StandIns, p.Recruiters[bob].StandIns = []int{bob}, []int{dan}, []int{cid}

	first, err := planning.Replace(p, o, s, planning.Absence{Recruiters: []int{ada, cid}, Times: []planning.Interval{{Start: 9 * time.Hour, End: 10 * time.Hour}}})
	if err != nil {
		t.Fatal(err)
	}

	r, err := planning.Replace(first.Problem, o, first.Schedule, planning.Absence{Recruiters: []int{bob}})
	if err != nil {
		t.Fatal(err)
	}

	if got := toldIn(p, first) + "; " + toldIn(p, r); got != "09:00 C0 Bob, 09:30 C0 Dan; 09:00 C0 -" {
		t.Errorf("told %s, %v", got, r.Why)
	}
}
