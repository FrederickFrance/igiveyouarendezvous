package planning

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

const (
	// DefaultDayStart is the start of the default day, used when
	// Options.Day is nil.
	DefaultDayStart = 8 * time.Hour
	// DefaultDayEnd is the end of the default day.
	DefaultDayEnd = 12 * time.Hour
	// DefaultDuration is the interview length used when Options.Duration is zero.
	DefaultDuration = time.Hour
	// NoLimit is the Duration of an Options.MaxGap that lets any time pass
	// between two interviews of a candidate.
	NoLimit time.Duration = -1
	// DayLength is the length of a day of the period: day d covers
	// [d*DayLength, (d+1)*DayLength).
	DayLength = 24 * time.Hour
)

// Interval is the time span [Start, End), as offsets from the midnight of
// the first day of the period: within the first day, they are times of day.
type Interval struct {
	Start, End time.Duration
}

// Day returns the day of the period the interval starts on, from 0.
func (i Interval) Day() int {
	return dayOf(i.Start)
}

// String formats the times of day of the interval: "08:00-12:00".
func (i Interval) String() string {
	midnight := time.Duration(i.Day()) * DayLength

	return hhmm(i.Start-midnight) + "-" + hhmm(i.End-midnight)
}

// Clock formats the time of day of d: "08:30".
func Clock(d time.Duration) string {
	return hhmm(d - time.Duration(dayOf(d))*DayLength)
}

func hhmm(d time.Duration) string {
	minutes := int(d / time.Minute)

	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// dayOf returns the day of the period of time t.
func dayOf(t time.Duration) int {
	return int(t / DayLength)
}

// Length formats a duration for people: "45 min", "1h", "1h30".
func Length(d time.Duration) string {
	minutes := int(d / time.Minute)

	switch {
	case minutes < 60:
		return fmt.Sprintf("%d min", minutes)
	case minutes%60 == 0:
		return fmt.Sprintf("%dh", minutes/60)
	default:
		return fmt.Sprintf("%dh%02d", minutes/60, minutes%60)
	}
}

// Bases says where a recruiter is at the start and at the end of a day, by
// day of the period: the hotel of a trip, the office they leave from and
// come back to. On a day with a StartsAt, the journey from it to the place
// of an interview (see Problem.Travel) has to fit between the start of the
// recruiter's day and the interview; on a day with an EndsAt, the journey
// from the place of an interview to it, between the interview and the end
// of their day. The day of a recruiter runs from the first time they are
// available that day to the last one, whatever the hours off in between;
// a break of the period (Options.Breaks) is no time off of theirs.
// Everybody of an interview is held to their own. An interview without a
// place (see Candidate.Place) is held on the way, and is under neither. An
// empty name, or a day past the end of the slice, is a day without one:
// the first day of a trip starts from a train, not from the hotel.
//
// Every place named is one to link like those of the candidates (see
// Travel), those of days past the period included. Nothing is counted
// between the place a day ends at and another one the next day starts
// from: the recruiter is said to be there. What a journey from or to such
// a place alone forbids, Search tells apart (see Schedule.OutOfReach).
type Bases struct {
	StartsAt, EndsAt []string
}

// starts returns the places the days start from; nil without any.
func (b *Bases) starts() []string {
	if b == nil {
		return nil
	}

	return b.StartsAt
}

// ends returns the places the days end at; nil without any.
func (b *Bases) ends() []string {
	if b == nil {
		return nil
	}

	return b.EndsAt
}

// Named tells whether some day starts from a place or ends at one.
func (b *Bases) Named() bool {
	return slices.ContainsFunc(slices.Concat(b.starts(), b.ends()), func(place string) bool { return place != "" })
}

// Recruiter is a person who meets one candidate at a time, or several in
// one sitting (see Capacity).
type Recruiter struct {
	Name string
	// Duration of an interview with this recruiter; zero means
	// Options.Duration. A joint interview lasts as long as its longest part.
	Duration time.Duration
	// Availability lists when the recruiter can hold interviews over the
	// period (see Interval), each span within one day; nil means Options.Day
	// on every day that is not closed.
	Availability []Interval
	// MinGap is the shortest time between two interviews of the recruiter,
	// from the end of one to the start of the next, nights included: to
	// write notes, to rest; the journeys between places come on top (see
	// Problem.Travel). Zero means none.
	MinGap time.Duration
	// Continuous, for a recruiter who is a guest (Request.Optional), forbids
	// that they leave the visits of a day and come back to a later one: once
	// away, they stay away that day. The visits are those of the candidates
	// who meet them, as a guest or not, so one that needs them late in the
	// day keeps them all day, or is not held. Visits that start together do
	// not hide one another: in one of them, the guest is still away from the
	// others. They may still come late or leave early. Without it the search
	// only avoids it, between schedules equally good on every objective.
	Continuous bool
	// Bases says where the recruiter is at the start and at the end of
	// their days (see Bases); nil, nowhere in particular.
	Bases *Bases
	// Capacity is how many candidates the recruiter receives at once, in
	// one sitting, such as a group exercise or a presentation: they come
	// and leave together, at the same place, and are of the same Track (see
	// Candidate). It holds for every interview of the recruiter; a sitting
	// may hold one candidate only, and how many sittings there are is left
	// to the search. Zero or one: one candidate at a time. With more, the
	// recruiter sits alone: none of their meetings is joint, optional or
	// part of a Meeting. One may be an alternative of a Choice: the dinner
	// of the Monday or that of the Tuesday. A candidate may take several
	// seats (see Candidate.Seats), and two of them may be kept apart (see
	// Problem.Apart).
	//
	// A sitting is one interview of the recruiter wherever theirs are
	// counted (Options.BreakSpread, MinRecruiterIdleSpread) and takes one
	// room (Options.Rooms). Fixed in a schedule to start from
	// (SearchOptions.Start), it keeps its free seats: the candidates
	// planned later may join it.
	Capacity int
	// MinCapacity, for a recruiter who receives several candidates at once,
	// is the fewest seats a sitting is held with: a dinner for four at
	// least. A schedule holds no sitting with fewer, but one that holds an
	// interview kept as it is (Interview.Fixed), which was announced. Zero
	// or one: any number.
	MinCapacity int
	// MaxMeetings, when positive, is the most meetings held with this
	// recruiter over the period: the requests naming them (Request.Recruiter)
	// that the schedule holds, one per candidate met, whatever the sittings,
	// and not those where another brings them along (Request.With) — the
	// interviews a company wants to hold at a job fair. Zero: no limit.
	MaxMeetings int
	// MaxPerDay, when positive, is the most interviews this recruiter holds in
	// a day, a sitting being one. Zero: no limit.
	MaxPerDay int
	// MinMeetings is the fewest meetings held with this recruiter that
	// MinShortfall asks for, counted as MaxMeetings counts them: a company
	// that comes for no fewer than five interviews. It is no rule of the
	// schedule: put MinShortfall first to have it whenever it can be had.
	MinMeetings int
	// Desks, when more than one, is how many interviews the recruiter holds
	// at once, each at a desk of its own with a candidate of its own, from
	// its own start to its own end: a company at a job fair with several
	// representatives. Each desk keeps the recruiter's availability, gap
	// and duration, and counts as a recruiter of its own for the objectives
	// on the recruiters' days; a candidate meets the recruiter at one desk,
	// once, and MaxMeetings and MinMeetings count the meetings of all the
	// desks. The schedule tells the desk of each interview (see
	// Interview.Desk). A recruiter at several desks meets their candidates
	// alone, by requests of their own or alternatives of a choice: of no
	// joint group, panel or team, receiving one candidate at a time, never
	// along with another, none of their meetings optional or part of a
	// Meeting, and asked by no candidate who meets everybody Together; and
	// no objective shares the meetings out between recruiters
	// (MaxRecruiterFairShare). MinChanges and MinChangedAgendas compare the
	// recruiter, whatever the desk. Zero or one: one desk.
	Desks int
	// StandIns are the recruiters (indexes in Problem.Recruiters) who may
	// hold the interviews of this one on a day they do not come, the first
	// ones first (see Replace). The search makes nothing of them, but
	// for MinUncovered: an alternative for the schedule to choose is a Choice of the candidate
	// (Request.Choice).
	StandIns []int
	// Prefers lists the hours the recruiter would rather hold interviews at,
	// within Availability, as it is written: a wish, for MinUnpreferredHours
	// to grant. Nil: no preference.
	Prefers []Interval
}

// Candidate is a person who must meet some recruiters (see Request).
type Candidate struct {
	Name string
	// Availability lists when the candidate can be interviewed, as for a
	// Recruiter.
	Availability []Interval
	// MaxPerDay, when positive, is the most interviews this candidate has in a
	// day: one, for a day each. Options.MinGap keeps the days apart.
	MaxPerDay int
	// Prefers lists the hours the candidate would rather be interviewed at,
	// as for a Recruiter.
	Prefers []Interval
	// Priority ranks the candidates for the MaxPriorities objective: one
	// candidate is preferred to any number of candidates of lower priority.
	// The higher, the more important; zero means 1.
	Priority int
	// DaysLeft is the number of days left to plan the candidate, this one
	// included, for the MaxUrgency objective: 1 when this is their last
	// chance. Zero means no limit is known (package config counts the dates
	// on which the candidate and their recruiters are available).
	DaysLeft int
	// Duration is the length of the interviews of the candidate, in place
	// of those of their recruiters; zero means the recruiters' ones. The
	// Duration of a Request still wins over it.
	Duration time.Duration
	// Together makes the candidate meet all their recruiters in one single
	// interview, whatever the joint groups and Options.MaxJointSize, or not
	// at all: a meeting, such as a recording or a game, rather than
	// interviews. Ranks then make no sense.
	Together bool
	// Place is where the candidate is met, such as the city of a shoot:
	// between two interviews of a recruiter at different places, the
	// journey (see Problem.Travel) comes on top of the recruiter's MinGap.
	// Empty means no journey to or from the candidate, such as a call.
	Place string
	// Track names what the candidate comes for, such as the job: a
	// recruiter who receives several candidates at once (see
	// Recruiter.Capacity) only sits candidates of the same Track together.
	// Empty is a track like another, that of those who name none.
	Track string
	// Seats is how many seats the candidate takes with a recruiter who
	// receives several at once (see Recruiter.Capacity): two for a couple
	// invited as one, five for a family. Zero is one.
	Seats int
	// Required makes the candidate a constraint and no longer an objective:
	// a schedule without them is no answer at all, so Search refuses to
	// return one and names them instead. It is for what a day is built
	// around and what carries no interest of its own — the train that was
	// booked, the keys handed back at the hotel, the room that has to be
	// given back at six. A Priority ranks what one would rather have; this
	// says there is nothing to rank. They are held when they are complete:
	// with all they need, whether their guests came or not (see
	// Request.Optional), which leaves a candidate whose every request is
	// optional with nothing to require, and such a problem is refused.
	Required bool
}

// Request states that a candidate must meet a recruiter.
type Request struct {
	Candidate int // index in Problem.Candidates
	Recruiter int // index in Problem.Recruiters
	// Rank orders the meetings of a candidate: those of rank 1 come first,
	// then those of rank 2, and so on, each in an interview held before the
	// interviews of the next ranks (so never jointly with them). Meetings of
	// the same rank come in any order, and may be joint. Zero means any
	// time: before, between or after the ranked ones.
	Rank int
	// Duration is the length of this meeting, in place of the candidate's
	// and the recruiter's; zero means the candidate's Duration, or else the
	// recruiter's. A joint interview lasts as long as its longest meeting.
	// When the candidate meets everybody Together, only a guest (Optional)
	// or an alternative of a Choice may have one: the interview is then the
	// longer when they come, such as a visit with a guide.
	Duration time.Duration
	// Meeting gathers the requests of a candidate held at once, in one
	// interview, with nobody else: those with the same non-zero Meeting. A
	// candidate may then meet a recruiter several times, in several
	// meetings, such as the host of a shoot with the camera operator, then
	// with them and a guest. Zero: an interview with this recruiter alone,
	// or jointly as JointGroups and Panels allow.
	Meeting int
	// MeetingName is the name the problem file gives the Meeting, if any,
	// the same for each of its requests: the search makes nothing of it,
	// and a plan read back tells the meetings of a candidate apart by it
	// (see config.ReadPlan).
	MeetingName string
	// Optional invites the recruiter without needing them: the candidate is
	// complete without this request, and holding it is a bonus the search
	// looks for. It is the guest who comes along if they can — a friend on
	// an outing, a second assessor if they are free, a manager who sits in
	// on the interview when their day allows.
	//
	// In an interview that gathers several people (a Meeting, a candidate
	// met Together, a panel), the guests who are free at that time are
	// there and the others are not, each on their own account: the
	// interview is never given up for a guest, and one of them away does
	// not keep the others at home. Once it is held, a guest who missed it
	// is not asked again (Schedule.Remaining). Alone, an optional request
	// is simply an interview that may not happen.
	//
	// A guest costs their time like anybody, and MaxMeetings and
	// MaxGuestTime are the only objectives that count them (how often, and
	// how long), with the shares of MaxFairShare and, for a guest asked by
	// name, MaxRecruiterFairShare: they come when one of them ranks before
	// the objectives their presence weighs on (MinRecruiters,
	// MinRecruiterSpan, MinRecruiterLoad and the like), only where they cost
	// nothing when they rank after them, and never when none is among the
	// objectives, which Problem.Doubts reports.
	//
	// A candidate whose every request is optional needs nothing: what they
	// hold is a bonus from end to end, counted as meetings and never as a
	// candidate served, and an interview made of guests only, having
	// nobody to be held around, is held whole or not at all.
	Optional bool
	// Choice makes alternatives of the requests of a candidate with the
	// same non-zero Choice, in the same Meeting: the candidate meets one of
	// their recruiters, whichever suits the schedule, and is complete with
	// any of them — one assessor among three, one restaurant among those
	// near the visit, one camera operator for the shoot. Exactly one is
	// held, or none when the candidate is not served; the others are left
	// out, and are not to plan later (Schedule.Remaining). The choice counts
	// as one meeting in MaxMeetings.
	//
	// The alternatives of one choice share their Meeting, Rank and
	// Optional: an optional choice is a guest who may be any of them, or
	// nobody. Their Duration may differ. A choice is made in an interview of
	// its own, in an interview with everybody (Candidate.Together) or in a
	// Meeting, and jointly as JointGroups allow, never with two of its
	// alternatives; not among the members of a panel.
	Choice int
	// Score is what the candidate thinks of this alternative of a Choice,
	// from 1, the best, to MaxScore: a preference given on a form, 1 for
	// "very interested" and 5 for "not at all". Zero: no score. The
	// alternatives of a choice all have one, or none of them does. Nothing
	// but MinPreferences and MinRegret look at the scores, and they stay
	// with the problem: a schedule does not show them. MinRegret stands for
	// one criterion per regret a candidate may have, 256 at most: scores
	// far apart over many choices need fewer levels, a smaller scale.
	Score int
	// With lists other recruiters (indexes in Recruiters) who come along
	// with Recruiter whenever this request is held: the other members of a
	// jury met as one, so that one alternative of a choice may be a whole
	// jury, each of them busy for the time. Someone the candidate also
	// meets on their own account, in the same interview, is there once.
	With []int
	// PanelName is the name the problem file gives the panel this request
	// is with (Recruiter, and With), when it has one: a jury met by its
	// name, at its own sittings (Availability), which may be one person
	// alone. The search makes nothing of it; a doubt names the panel by
	// it (see Problem.Doubts).
	PanelName string
	// Availability, when given, lists the only times this request may be
	// held, on top of the availabilities of the candidate and the
	// recruiter: the sittings of a jury, a visit open on some days only.
	// The interview that holds it is then within them, and one that holds
	// several requests is within the times of each.
	Availability []Interval
	// Place, for an alternative of a Choice, is where the candidate is met
	// when this alternative is the one held, in place of Candidate.Place:
	// lunch at the bistro in the old town or at the market, and the
	// journeys before and after are those of the place chosen. Only the
	// alternatives of one choice of a candidate may have places.
	Place string
	// Team, when non-zero, makes this the request of a member of the team
	// Team-1 (see Problem.Teams): Recruiter is one of its members, and the
	// candidate meets the team in one Meeting that holds one request for
	// each member and nothing else. The members the team can do without
	// are Optional: they come when they are free, as guests do, but they are
	// no guests — the team counts as one meeting in MaxMeetings, its members
	// are left out of MaxGuestTime, and MaxTeamMembers counts them. When
	// every member is optional, any one of them is enough: the team is met
	// by one member at least, and is needed like any meeting — unless the
	// meeting itself is optional (OptionalMeeting). A team takes no Choice,
	// With or Place of its own, and is not for a candidate who meets
	// everybody Together.
	Team int
	// OptionalMeeting, on every request of a meeting with a team (see
	// Team), makes the meeting itself optional: the candidate is complete
	// without it, and holding it is a bonus the search looks for, which
	// MaxMeetings and MaxTeamMembers count (Problem.Doubts reports it when
	// neither is among the objectives). Held, it is held like any meeting
	// with the team: with every member the team cannot do without, and the
	// others when they are free — the whole hiring team, when their day
	// allows, for a candidate who would only gain by meeting them. It is
	// the same on all the requests of the meeting, and only for a team:
	// for anybody else, Optional says it.
	OptionalMeeting bool
	// Shared, from 1, makes the request one of a meeting of the
	// candidate's organisation (see Problem.Organisations): the requests of
	// that number, one copy for each delegate who may hold it, are one
	// meeting, held when a delegate holds their copy, and only one may.
	// Zero, the request is the candidate's own. The copies a delegate has
	// of a meeting of their organisation make one meeting of theirs, or
	// one choice: they are their part of it, needed by the organisation
	// and not by the delegate, who is complete without them.
	Shared int
	// StandsFor says who of the people of this request hold the place of
	// whom, after Problem.StandIn: the search makes nothing of it, and a plan
	// tells it (see config.WritePlan), to be read back against the problem
	// as it was.
	StandsFor []Substitute
	// gathered tells that Meeting is one that StandIn made, of an interview
	// outside the meetings of the candidate.
	gathered bool
}

// Problem is what has to be planned.
type Problem struct {
	// lead is, in a problem searched with its desks (see desks), the first
	// desk of each recruiter: the recruiter as given. Nil otherwise.
	lead []int

	Recruiters []Recruiter
	Candidates []Candidate
	Requests   []Request
	// JointGroups lists groups of recruiters (indexes in Recruiters) who may
	// hold joint interviews: a candidate may meet several recruiters of the
	// same group in one interview (it is allowed, not required). A recruiter
	// may belong to several groups; one of no group always interviews alone.
	JointGroups [][]int
	// Panels lists groups of recruiters (indexes in Recruiters) who always
	// interview together, such as a jury: the members of a panel that a
	// candidate must meet, they meet in one interview, without anybody else
	// (and whatever Options.MaxJointSize). A recruiter belongs to one panel
	// at most, and then to no joint group.
	Panels [][]int
	// Teams lists groups of recruiters (indexes in Recruiters) that a
	// candidate meets as one, whoever among them the search brings along
	// (see Request.Team): a hiring team where the manager must be there and
	// the others come if they can. A recruiter may belong to several teams,
	// and keeps their other meetings. A team that some candidates meet at
	// once (see Recruiter.Capacity) seats as many as its members present
	// can all receive: the least of their capacities.
	Teams [][]int
	// Organisations lists groups of candidates, the delegates of an
	// organisation, any one of whom may hold its meetings (see
	// Request.Shared): a company at a trade fair, whose people share out
	// the stands to visit. A candidate belongs to one organisation at most,
	// and keeps their own meetings too. The organisation counts as one
	// candidate for MaxCompleteCandidates, MaxPriorities and MaxUrgency,
	// complete when each of its meetings is held. These are the complex
	// preferences of trade events, where a customer's people meet any one of
	// an exhibitor's (Ernst, Singh & Weiskircher, 2008).
	//
	// References:
	//
	//   - Ernst, A., Singh, G., & Weiskircher, R. (2008). Scheduling meetings
	//     at trade events with complex preferences. In Proceedings of the
	//     Eighteenth International Conference on Automated Planning and
	//     Scheduling (ICAPS 2008) (pp. 76–82). AAAI Press.
	Organisations []Organisation
	// Travel gives the journeys between the places of the candidates.
	Travel Travel
	// Precedences order candidates against each other, which Request.Rank
	// cannot do: a rank orders the interviews of one candidate.
	Precedences []Precedence
	// Rooms are the rooms the interviews are held in, one each, by name: how
	// many people each holds, and when it may be used. The schedule then
	// tells the room of each interview (see Interview.Room). Nil leaves the
	// rooms out, but for their number (see Options.Rooms).
	Rooms []Room
	// Apart lists candidates, by index, no two of whom ever sit together
	// with a recruiter who receives several at once (see
	// Recruiter.Capacity): two guests who no longer speak, the heads of two
	// rival teams. It says nothing of their other meetings.
	Apart [][]int

	// Links are the choices made once for the whole schedule (see Link):
	// of the groups of recruiters of a link, the schedule meets one at
	// most. Search makes a search for each combination of groups, and
	// returns the best of their schedules.
	Links []Link
}

// Organisation is a group of candidates, its delegates, who share the
// meetings of the organisation (see Problem.Organisations).
type Organisation struct {
	Name    string
	Members []int // indexes in Problem.Candidates
	// Priority and DaysLeft are those of the organisation as a whole, as
	// for a candidate (see Candidate).
	Priority int
	DaysLeft int
}

// Precedence requires one candidate to be over before another begins: every
// interview of Before ends no later than every interview of After starts.
//
// A pair says only what it says, which is why this is a list of pairs and
// not ranks: ranks cut the candidates into layers, and two candidates of
// different layers are then ordered even where nothing asks for it. Ranks
// are the shorter way to write a layering, and a layering is written here
// as the pairs it stands for.
//
// A candidate that is not planned constrains nobody: the precedence holds
// between the interviews that take place.
type Precedence struct {
	Before, After int // indexes in Problem.Candidates
}

// priority returns the priority of candidate c, 1 by default.
func (p *Problem) priority(c int) int {
	return max(1, p.Candidates[c].Priority)
}

// urgency returns the days left of candidate c, the fewer the more urgent;
// without a limit, they come last.
func (p *Problem) urgency(c int) int {
	if d := p.Candidates[c].DaysLeft; d > 0 {
		return d
	}

	return math.MaxInt
}

// rank orders candidates: the highest priority first, then the most urgent.
func (p *Problem) rank(a, b int) int {
	return cmp.Or(p.priority(b)-p.priority(a), cmp.Compare(p.urgency(a), p.urgency(b)))
}

// Gap is the time between two interviews of a candidate, from the end of one
// to the start of the next: a Duration or, when Days is set, a number of
// calendar days from the day of one to the day of the next (Monday to
// Thursday: 3), whatever the times.
type Gap struct {
	Duration time.Duration
	Days     int
}

// IsZero tells whether the gap is zero.
func (g Gap) IsZero() bool {
	return g == Gap{}
}

// String formats the gap: "30 min", "3 days", "no limit".
func (g Gap) String() string {
	switch {
	case g.Days == 1:
		return "1 day"
	case g.Days > 1:
		return fmt.Sprintf("%d days", g.Days)
	case g.Duration == NoLimit:
		return "no limit"
	default:
		return Length(g.Duration)
	}
}

// Options tunes the planning. The zero value is usable: one 08:00-12:00 day,
// one-hour interviews, every candidate meets all their recruiters in
// interviews that follow each other, and DefaultObjectives.
type Options struct {
	// Days is the length of the period, in calendar days; zero means 1,
	// MaxDays at most. Day d covers [d*DayLength, (d+1)*DayLength) (see
	// Interval).
	Days int
	// Closed lists the days without interviews (weekends, holidays), from 0.
	Closed []int
	// NotBefore is the first day of new interviews, to plan again in the
	// middle of a period: before it, only the fixed interviews of a start
	// schedule (Interview.Fixed) take place, as they are. 0 means the first
	// day of the period.
	NotBefore int
	// Day is the default availability of everybody on every day that is not
	// closed, as times of day; nil means DefaultDayStart-DefaultDayEnd.
	Day []Interval
	// Breaks, such as lunch, are times of day without interviews, every
	// day; besides, two interviews of a candidate on the same day never lie
	// on both sides of a break.
	Breaks []Interval
	// Duration is the default interview length; zero means DefaultDuration.
	Duration time.Duration
	// Step is the time grid: interviews start on multiples of it. Zero picks
	// the coarsest grid on which every duration, availability and pause
	// (the MinGap of the recruiters and of the candidates) falls, the
	// journeys rounded up to 5 minutes (2h07 counts as 2h10). A MinGap of a
	// candidate that a written step does not divide is rounded up to it,
	// and Problem.Doubts says so. It is a whole number of minutes, as every
	// time and duration of the problem is.
	Step time.Duration
	// MinGap and MaxGap bound the gap between two consecutive interviews of
	// a candidate. Both zero (the default): the interviews follow each other
	// without a break. A MaxGap of Duration NoLimit removes the upper bound;
	// a MinGap of Days 3 asks for three days between interviews. A candidate
	// meets all their recruiters within the period, or none of them.
	MinGap, MaxGap Gap
	// MaxJointSize caps the number of requests held together in a joint
	// interview: of recruiters, when each comes alone, a request met with
	// others (Request.With) counting for one. Zero means no cap.
	MaxJointSize int
	// BreakSpread caps how far the recruiters' numbers of breaks may differ:
	// with 2, nobody waits more than two times more often than anybody
	// else. It counts the recruiters who have at least two interviews,
	// since one interview is no waiting and nothing to be fair about, and
	// counting them would pull the fewest down to zero and leave the rule
	// saying only that nobody waits more than twice at all.
	//
	// A nil BreakSpread is no limit; zero is a limit of zero, which asks
	// every recruiter to wait exactly as often as every other. The two are
	// not the same, hence the pointer.
	BreakSpread *int
	// Rooms caps the interviews held at the same time, whoever attends
	// them: the rooms, tables or booths there are. Zero means no cap, which
	// is right when everybody meets in their own office and wrong in a hall
	// — twenty recruiters free at ten o'clock cannot all be met at ten
	// o'clock with four tables. A sitting takes one room however many
	// candidates sit in it (see Recruiter.Capacity). Rooms with a name, a
	// size or hours of their own go in Problem.Rooms instead.
	Rooms int
	// UsefulBreak is the shortest wait a recruiter can use for something
	// else, for MinRecruiterCrumbs. Zero means DefaultUsefulBreak, an hour.
	UsefulBreak time.Duration
	// Objectives are optimised in this order (lexicographically); nil means
	// DefaultObjectives.
	Objectives []Objective
	// Previous is the schedule MinChanges and MinChangedAgendas compare
	// with, usually the one the search starts from (SearchOptions.Start):
	// its interviews are those the first keeps where they were, and its
	// agendas those the second keeps as they were. Nil leaves both counting
	// nothing, and changes nothing else.
	Previous *Schedule
	// MostCalled caps the candidates to call back: those who have interviews
	// in Previous and no longer have just those (see Problem.Called). It
	// comes before every objective: the search returns a schedule that calls
	// back more only when it has found none that keeps the cap, as when the
	// interviews of some no longer hold. It starts best from that schedule
	// (SearchOptions.Start). Nil is no cap. See CallBacks for what each call is
	// worth.
	MostCalled *int
}

// Noon separates the morning from the afternoon when there is no break.
const Noon = 12 * time.Hour

// HalfDays returns the end of the morning and the start of the afternoon:
// the longest break (lunch), the first one in case of a tie; without breaks,
// both are Noon.
func (o Options) HalfDays() (morningEnd, afternoonStart time.Duration) {
	morningEnd, afternoonStart = Noon, Noon

	longest := time.Duration(0)
	for _, b := range o.Breaks {
		if b.End-b.Start > longest {
			longest, morningEnd, afternoonStart = b.End-b.Start, b.Start, b.End
		}
	}

	return morningEnd, afternoonStart
}

// halfDaysOf tells whether [start, end), within one day, lies in the morning
// and in the afternoon (both when it spans noon, without breaks).
func halfDaysOf(o Options, start, end time.Duration) [2]bool {
	morningEnd, afternoonStart := o.HalfDays()
	midnight := time.Duration(dayOf(start)) * DayLength

	return [2]bool{start-midnight < morningEnd, end-midnight > afternoonStart}
}

// days returns the number of days of the period.
func (o Options) days() int {
	return max(1, o.Days)
}

// open tells whether day d has interviews.
func (o Options) open(d int) bool {
	return d >= 0 && d < o.days() && !slices.Contains(o.Closed, d)
}

// everyDay repeats times of day on the days of the period that are not
// closed.
func (o Options) everyDay(times []Interval) []Interval {
	out := []Interval{}

	for d := range o.days() {
		if !o.open(d) {
			continue
		}

		midnight := time.Duration(d) * DayLength
		for _, iv := range times {
			out = append(out, Interval{midnight + iv.Start, midnight + iv.End})
		}
	}

	return out
}

// withDefaults returns the options with the defaults applied for the
// problem: those of Options.withDefaults, with MaxTeamMembers after the
// default objectives when some candidates meet a team, and then
// MinUnpreferredHours when somebody prefers some hours.
func (p *Problem) withDefaults(opts Options) (Options, error) {
	if opts.Objectives == nil {
		opts.Objectives = DefaultObjectives()

		if slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Team > 0 }) {
			opts.Objectives = append(opts.Objectives, MaxTeamMembers)
		}

		if p.prefers() {
			opts.Objectives = append(opts.Objectives, MinUnpreferredHours)
		}
	}

	o, err := opts.withDefaults()
	if err != nil {
		return o, err
	}

	if slices.Contains(o.Objectives, MinRegret) {
		if most := p.preferences().most; most > maxRegretLevels {
			return o, fmt.Errorf("planning: a candidate may have a regret of %d, which makes %s stand for as many levels, "+
				"%d at most: give lower scores", most, MinRegret, maxRegretLevels)
		}
	}

	return o, nil
}

// withDefaults returns the options with the defaults applied, or an error
// when they are inconsistent.
func (o Options) withDefaults() (Options, error) {
	if o.Day == nil {
		o.Day = []Interval{{DefaultDayStart, DefaultDayEnd}}
	}

	day, err := normalize(o.Day, 1)
	if err != nil {
		return o, fmt.Errorf("planning: day: %w", err)
	}

	o.Day = day

	if o.Breaks, err = normalize(o.Breaks, 1); err != nil {
		return o, fmt.Errorf("planning: breaks: %w", err)
	}

	if err := o.checkPeriod(); err != nil {
		return o, err
	}

	if o.Duration == 0 {
		o.Duration = DefaultDuration
	}

	switch {
	case o.Duration < 0:
		return o, errors.New("planning: negative duration")
	case o.Step < 0:
		return o, errors.New("planning: negative step")
	case o.Step%time.Minute != 0:
		// The times are counted in minutes, the bounds of the search among
		// them: a grid between two minutes is one they would get wrong.
		return o, fmt.Errorf("planning: step %s is not a whole number of minutes", o.Step)
	case o.MaxJointSize < 0:
		return o, errors.New("planning: negative maximum joint size")
	}

	if o.Objectives == nil {
		o.Objectives = DefaultObjectives()
	}

	if len(o.Objectives) == 0 {
		return o, errors.New("planning: no objective")
	}

	for i, obj := range o.Objectives {
		if !obj.valid() {
			return o, fmt.Errorf("planning: unknown objective %d", int(obj))
		}

		if slices.Contains(o.Objectives[:i], obj) {
			return o, fmt.Errorf("planning: objective %s listed twice", obj)
		}
	}

	return o, nil
}

// MaxDays is the longest period, in calendar days: a year. The search
// keeps grids of every day of the period, for every recruiter, candidate
// and room, and a period of thousands of days fills the memory before
// anything is planned; a period longer than a year is better planned in
// parts, one after the other (see Schedule.Remaining).
const MaxDays = 366

// checkPeriod validates the period and the gaps.
func (o Options) checkPeriod() error {
	switch {
	case o.Days < 0:
		return errors.New("planning: negative number of days")
	case o.Days > MaxDays:
		return fmt.Errorf("planning: a period of %d days: %d at most, plan it in parts", o.Days, MaxDays)
	case o.MinGap.Duration < 0 || o.MinGap.Days < 0 || o.MaxGap.Days < 0:
		return errors.New("planning: negative gap")
	case o.MaxGap.Duration < 0 && o.MaxGap.Duration != NoLimit:
		return errors.New("planning: negative maximum gap")
	case o.MinGap.Days > 0 && o.MinGap.Duration != 0, o.MaxGap.Days > 0 && o.MaxGap.Duration != 0:
		return errors.New("planning: a gap is a duration or a number of days, not both")
	case o.MinGap.Days > 0 && o.MaxGap.Days == 0 && o.MaxGap.Duration != NoLimit:
		return fmt.Errorf("planning: a minimum gap of %s needs a maximum gap in days, or no limit", o.MinGap)
	case o.MinGap.Days > o.MaxGap.Days && o.MaxGap.Days > 0,
		o.MaxGap.Days == 0 && o.MaxGap.Duration != NoLimit && o.MinGap.Duration > o.MaxGap.Duration:
		return fmt.Errorf("planning: the minimum gap, %s, is more than the maximum gap, %s", o.MinGap, o.MaxGap)
	case o.UsefulBreak < 0:
		return errors.New("planning: negative useful break")
	case o.Rooms < 0:
		return errors.New("planning: negative number of rooms")
	case o.BreakSpread != nil && *o.BreakSpread < 0:
		return errors.New("planning: negative break spread")
	}

	for _, d := range o.Closed {
		if d < 0 || d >= o.days() {
			return fmt.Errorf("planning: closed day %d out of the period of %d days", d, o.days())
		}
	}

	if o.NotBefore < 0 || o.NotBefore >= o.days() {
		return fmt.Errorf("planning: first day of new interviews %d out of the period of %d days", o.NotBefore, o.days())
	}

	return nil
}

// checkRecruiters verifies the durations, gaps and availabilities of the
// recruiters.
func (p *Problem) checkRecruiters(o Options) error {
	for h := range p.Recruiters {
		r := &p.Recruiters[h]
		if r.Duration < 0 {
			return fmt.Errorf("planning: recruiter %s: negative duration", r.Name)
		}

		if r.MinGap < 0 {
			return fmt.Errorf("planning: recruiter %s: negative gap", r.Name)
		}

		if r.Capacity < 0 {
			return fmt.Errorf("planning: recruiter %s: negative capacity", r.Name)
		}

		if r.MinMeetings < 0 || r.MaxMeetings < 0 || r.MaxMeetings > 0 && r.MinMeetings > r.MaxMeetings {
			return fmt.Errorf("planning: recruiter %s: from %d to %d meetings: neither negative, and the fewest no more than the most",
				r.Name, r.MinMeetings, r.MaxMeetings)
		}

		if err := checkHours(r.Availability, r.Prefers, o); err != nil {
			return fmt.Errorf("planning: recruiter %s: %w", r.Name, err)
		}
	}

	if err := p.checkStandIns(o); err != nil {
		return err
	}

	if err := p.checkSittings(); err != nil {
		return err
	}

	return p.checkTables()
}

// sits tells whether recruiter h receives several candidates at once.
func (p *Problem) sits(h int) bool {
	return h >= 0 && h < len(p.Recruiters) && p.Recruiters[h].Capacity > 1
}

// checkSittings verifies that the recruiters who receive several candidates
// at once (see Recruiter.Capacity) sit alone, or with their team: they are
// of no joint group and of no panel, and none of their meetings is
// optional, part of a Meeting, with others, or that of a candidate who meets everybody Together, but for a team (see
// Problem.Teams).
func (p *Problem) checkSittings() error {
	for _, groups := range [][][]int{p.JointGroups, p.Panels} {
		for _, group := range groups {
			for _, h := range group {
				if p.sits(h) {
					return fmt.Errorf("planning: recruiter %s receives several candidates at once: they cannot be of a joint group or of a panel",
						p.Recruiters[h].Name)
				}
			}
		}
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		for _, h := range r.With {
			if p.sits(h) {
				return fmt.Errorf("planning: recruiter %s receives several candidates at once: they cannot come along with another",
					p.Recruiters[h].Name)
			}
		}

		if !p.sits(r.Recruiter) {
			continue
		}

		name := p.Recruiters[r.Recruiter].Name

		// A team is the one meeting of several that they may sit in (see
		// Problem.Teams): its own rules make its members sit together.
		if r.Team == 0 && (r.Meeting != 0 || r.Optional) || r.Team > 0 && r.Choice != 0 || len(r.With) > 0 {
			return fmt.Errorf("planning: recruiter %s receives several candidates at once: a meeting with them cannot be "+
				"optional, part of a meeting or with others, but with a team", name)
		}

		if c := r.Candidate; c >= 0 && c < len(p.Candidates) && p.Candidates[c].Together {
			return fmt.Errorf("planning: recruiter %s receives several candidates at once: %s, who meets everybody together, cannot ask for them",
				name, p.Candidates[c].Name)
		}
	}

	return nil
}

// checkIndexes checks, before anything else, that every index of a
// request names somebody: its candidate, its recruiter, those who come
// along and its team. Every later check may then name them, and one of a
// file written by hand or by a model does not panic on the first index out
// of range it meets. The indexes of the groups, the organisations and the
// precedences are checked with them, where nothing reads them before.
func (p *Problem) checkIndexes() error {
	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Candidate < 0 || r.Candidate >= len(p.Candidates) || r.Recruiter < 0 || r.Recruiter >= len(p.Recruiters) {
			return fmt.Errorf("planning: request %d: unknown candidate or recruiter", i)
		}

		if r.Team < 0 || r.Team > len(p.Teams) {
			return fmt.Errorf("planning: request %d: unknown team %d", i, r.Team)
		}

		if !p.withValid(*r) {
			return fmt.Errorf("planning: %s meets %s with an unknown recruiter, or one named twice",
				p.Candidates[r.Candidate].Name, p.Recruiters[r.Recruiter].Name)
		}
	}

	return nil
}

// check validates the problem itself, for the period of o.
func (p *Problem) check(o Options) error {
	given := len(p.Recruiters) // the later desks of a recruiter, after all of them, share their name (see desks)
	for h, lead := range p.lead {
		if lead != h {
			given = h

			break
		}
	}

	if err := uniqueNames("recruiter", given, func(i int) string { return p.Recruiters[i].Name }); err != nil {
		return err
	}

	if err := uniqueNames("candidate", len(p.Candidates), func(i int) string { return p.Candidates[i].Name }); err != nil {
		return err
	}

	if err := p.checkIndexes(); err != nil {
		return err
	}

	if err := p.checkLinksGiven(); err != nil {
		return err
	}

	if err := p.checkRoomList(o); err != nil {
		return err
	}

	if err := o.checkMostCalled(); err != nil {
		return err
	}

	if err := p.checkRecruiters(o); err != nil {
		return err
	}

	if err := p.checkDesks(o); err != nil {
		return err
	}

	if err := p.Travel.check(); err != nil {
		return err
	}

	trips := p.journeys()
	if a, b, ok := trips.unlinked(); ok {
		return fmt.Errorf("planning: travel: nothing links %s and %s: give the journey, such as "+
			"[%s, %s, 2h], or a journey to a place between them, or a travel.default", a, b, a, b)
	}

	for c := range p.Candidates {
		c := &p.Candidates[c]
		if err := checkHours(c.Availability, c.Prefers, o); err != nil {
			return fmt.Errorf("planning: candidate %s: %w", c.Name, err)
		}

		if c.Priority < 0 {
			return fmt.Errorf("planning: candidate %s: negative priority", c.Name)
		}

		if c.DaysLeft < 0 {
			return fmt.Errorf("planning: candidate %s: negative days left", c.Name)
		}

		if c.Duration < 0 {
			return fmt.Errorf("planning: candidate %s: negative duration", c.Name)
		}
	}

	for _, group := range p.JointGroups {
		if len(group) < 2 {
			return errors.New("planning: a joint group needs at least two recruiters")
		}

		for i, h := range group {
			if h < 0 || h >= len(p.Recruiters) || slices.Contains(group[:i], h) {
				return fmt.Errorf("planning: joint group %v: unknown or repeated recruiter", group)
			}
		}
	}

	if err := p.checkPanels(); err != nil {
		return err
	}

	if err := p.checkTeams(); err != nil {
		return err
	}

	if err := p.checkOrganisations(); err != nil {
		return err
	}

	if len(p.Organisations) > 0 && slices.Contains(o.Objectives, MaxFairShare) {
		return errors.New("planning: fair-share does not share the meetings of the organisations out: leave one or the other out")
	}

	if err := p.checkPrecedences(); err != nil {
		return err
	}

	return p.checkRequests(o)
}

// checkPrecedences validates the precedences: known candidates, nobody
// before themselves, and no cycle. A cycle is impossible to plan and the
// message names the way round, since a cycle written in pairs is spread
// over several lines and the pair at fault cannot be pointed at alone.
func (p *Problem) checkPrecedences() error {
	after := make([][]int, len(p.Candidates))

	for i, pr := range p.Precedences {
		if pr.Before < 0 || pr.Before >= len(p.Candidates) || pr.After < 0 || pr.After >= len(p.Candidates) {
			return fmt.Errorf("planning: precedence %d: unknown candidate", i)
		}

		if pr.Before == pr.After {
			return fmt.Errorf("planning: %s cannot come before themselves", p.Candidates[pr.Before].Name)
		}

		after[pr.Before] = append(after[pr.Before], pr.After)
	}

	// Depth-first, keeping the way down so the cycle can be named.
	const (
		fresh = iota
		open
		done
	)

	state := make([]int, len(p.Candidates))
	path := []int{}

	var walk func(c int) error

	walk = func(c int) error {
		state[c] = open
		path = append(path, c)

		for _, next := range after[c] {
			switch state[next] {
			case open:
				names := []string{}
				for _, c := range path[slices.Index(path, next):] {
					names = append(names, p.Candidates[c].Name)
				}

				return fmt.Errorf("planning: %s comes before themselves, through %s",
					p.Candidates[next].Name, strings.Join(names[1:], ", then "))
			case fresh:
				if err := walk(next); err != nil {
					return err
				}
			}
		}

		path = path[:len(path)-1]
		state[c] = done

		return nil
	}

	for c := range p.Candidates {
		if state[c] == fresh {
			if err := walk(c); err != nil {
				return err
			}
		}
	}

	return nil
}

// choiceKey names one choice of a candidate, in one meeting.
type choiceKey struct{ candidate, meeting, choice int }

// checkAlternative checks request i, an alternative of choice k, against
// the first alternative of k (alternative) and the choice of its candidate
// whose alternatives have places (placed), and records it in both.
func (p *Problem) checkAlternative(i int, k choiceKey, alternative map[choiceKey]int, placed map[int]choiceKey) error {
	r := p.Requests[i]
	name := p.Candidates[r.Candidate].Name

	if r.Place != "" {
		if other, ok := placed[r.Candidate]; ok && other != k {
			return fmt.Errorf("planning: %s: places are given to the alternatives of two choices: "+
				"which one says where the candidate is?", name)
		}

		placed[r.Candidate] = k
	}

	first, ok := alternative[k]
	if !ok {
		alternative[k] = i

		return nil
	}

	if q := p.Requests[first]; q.Rank != r.Rank || q.Optional != r.Optional {
		return fmt.Errorf("planning: %s: the alternatives %s and %s of one choice differ in rank or in being optional",
			name, p.Recruiters[q.Recruiter].Name, p.Recruiters[r.Recruiter].Name)
	} else if (q.Score == 0) != (r.Score == 0) {
		scored, unscored := q.Recruiter, r.Recruiter
		if q.Score == 0 {
			scored, unscored = unscored, scored
		}

		return fmt.Errorf("planning: %s: %s has a score in a choice where %s has none: all of them, or none",
			name, p.Recruiters[scored].Name, p.Recruiters[unscored].Name)
	}

	return nil
}

// checkRequests validates the requests: a candidate meets a recruiter once
// outside meetings, and once in each meeting at most.
func (p *Problem) checkRequests(o Options) error {
	type key struct{ candidate, meeting, recruiter int }

	seen := map[key]bool{}
	byChoice := map[key]bool{}         // seen as an alternative of a choice outside meetings only
	inChoice := map[choiceKey]bool{}   // the recruiter of a choice, in place of its meeting
	rank := map[key]int{}              // of each meeting, without its recruiter
	called := map[key]string{}         // the name of each meeting, without its recruiter
	alternative := map[choiceKey]int{} // the first request of each choice
	placed := map[int]choiceKey{}      // the choice whose alternatives have places, by candidate

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Candidate < 0 || r.Candidate >= len(p.Candidates) || r.Recruiter < 0 || r.Recruiter >= len(p.Recruiters) {
			return fmt.Errorf("planning: request %d: unknown candidate or recruiter", i)
		}

		if err := p.checkRequest(*r, o); err != nil {
			return err
		}

		name := p.Candidates[r.Candidate].Name

		if r.Choice > 0 {
			if err := p.checkAlternative(i, choiceKey{r.Candidate, r.Meeting, r.Choice}, alternative, placed); err != nil {
				return err
			}
		}

		// A request that brings a whole jury (With) may share a member with
		// another one: the member is there once (see Request.With).
		// Several choices outside meetings may share recruiters, met once
		// at most (see Request.Choice); one choice never names one twice.
		k := key{r.Candidate, r.Meeting, r.Recruiter}
		alt := choiceKey{r.Candidate, r.Recruiter, r.Choice}
		among := r.Meeting == 0 && r.Choice > 0 && len(r.With) == 0

		switch {
		case len(r.With) > 0:
		case among && inChoice[alt]:
			return fmt.Errorf("planning: %s names %s twice in one choice", name, p.Recruiters[r.Recruiter].Name)
		case among && seen[k] && byChoice[k]:
		case seen[k] && r.Meeting == 0:
			return fmt.Errorf("planning: %s must meet %s twice outside meetings", name, p.Recruiters[r.Recruiter].Name)
		case seen[k]:
			return fmt.Errorf("planning: %s meets %s twice in one meeting", name, p.Recruiters[r.Recruiter].Name)
		}

		if len(r.With) == 0 {
			byChoice[k] = among && (byChoice[k] || !seen[k])
			seen[k] = true
		}

		if among {
			inChoice[alt] = true
		}

		if r.Meeting > 0 {
			m := key{r.Candidate, r.Meeting, -1}
			if k, ok := rank[m]; ok && k != r.Rank {
				return fmt.Errorf("planning: %s: a meeting with two ranks", name)
			}

			rank[m] = r.Rank

			if n, ok := called[m]; ok && n != r.MeetingName {
				return fmt.Errorf("planning: %s: a meeting with two names, %q and %q", name, n, r.MeetingName)
			}

			called[m] = r.MeetingName
		}
	}

	if err := p.checkSharedChoices(); err != nil {
		return err
	}

	return p.checkRequired()
}

// maxSharedRecruiters is the most recruiters the choices of one candidate
// may share (see Problem.sharedChoices): the search keeps them in a word.
const maxSharedRecruiters = 64

// sharedChoices returns, for each candidate, the recruiters that several of
// their choices outside meetings share, sorted, and the choices that share
// one (see Request.Choice): three interviews among fifteen companies are
// three choices among the same fifteen, each company met once at most.
func (p *Problem) sharedChoices() (shared [][]int, linked map[choiceKey]bool) {
	shared = make([][]int, len(p.Candidates))
	linked = map[choiceKey]bool{}
	choices := map[[2]int][]int{} // [candidate, recruiter]: the choices that name them

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Meeting != 0 || r.Choice <= 0 || len(r.With) > 0 {
			continue
		}

		k := [2]int{r.Candidate, p.company(r.Recruiter)} // the desks of a recruiter are one (see desks)
		if !slices.Contains(choices[k], r.Choice) {
			choices[k] = append(choices[k], r.Choice)
		}
	}

	for k, cs := range choices {
		if len(cs) < 2 {
			continue
		}

		shared[k[0]] = append(shared[k[0]], k[1])

		for _, ch := range cs {
			linked[choiceKey{k[0], 0, ch}] = true
		}
	}

	for c := range shared {
		slices.Sort(shared[c])
	}

	return shared, linked
}

// checkSharedChoices keeps the choices that share recruiters to what the
// search makes of them: interviews of their own or joint ones, with
// recruiters needed, each alone, where the candidate is.
func (p *Problem) checkSharedChoices() error {
	shared, linked := p.sharedChoices()

	for c, hs := range shared {
		if len(hs) > maxSharedRecruiters {
			return fmt.Errorf("planning: %s: the choices share %d recruiters, more than %d",
				p.Candidates[c].Name, len(hs), maxSharedRecruiters)
		}
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		if !linked[choiceKey{r.Candidate, r.Meeting, r.Choice}] || r.Meeting != 0 {
			continue
		}

		name := p.Candidates[r.Candidate].Name

		switch {
		case p.Candidates[r.Candidate].Together:
			return fmt.Errorf("planning: %s meets everybody together: no two choices of the same recruiters", name)
		case r.Optional:
			return fmt.Errorf("planning: %s: a choice that shares recruiters with another is not optional", name)
		case len(r.With) > 0 || r.Place != "" || r.Shared > 0:
			return fmt.Errorf("planning: %s: a choice that shares recruiters with another brings nobody along, "+
				"has no place and is the candidate's own", name)
		}
	}

	return nil
}

// checkRequest validates the fields of request r, whose candidate and
// recruiter are known.
func (p *Problem) checkRequest(r Request, o Options) error {
	if r.Rank < 0 {
		return fmt.Errorf("planning: %s: negative rank", p.Candidates[r.Candidate].Name)
	}

	if r.Rank > 0 && p.Candidates[r.Candidate].Together {
		return fmt.Errorf("planning: %s meets everybody together: no ranks", p.Candidates[r.Candidate].Name)
	}

	name := p.Candidates[r.Candidate].Name

	switch {
	case r.Duration < 0:
		return fmt.Errorf("planning: %s meets %s: negative duration", name, p.Recruiters[r.Recruiter].Name)
	case r.Duration > 0 && p.Candidates[r.Candidate].Together && !r.Optional && r.Choice == 0:
		return fmt.Errorf("planning: %s meets everybody together: no durations but for a guest or a choice, give the candidate's", name)
	case r.Meeting < 0:
		return fmt.Errorf("planning: %s: negative meeting", name)
	case r.MeetingName != "" && r.Meeting == 0:
		return fmt.Errorf("planning: %s meets %s outside meetings, and gives the meeting a name, %q", name, p.Recruiters[r.Recruiter].Name, r.MeetingName)
	case r.Meeting > 0 && p.Candidates[r.Candidate].Together:
		return fmt.Errorf("planning: %s meets everybody together: no other meetings", name)
	case r.Choice < 0:
		return fmt.Errorf("planning: %s: negative choice", name)
	case r.Score < 0 || r.Score > MaxScore:
		return fmt.Errorf("planning: %s gives %s the score %d: from 1, the best, to %d", name, p.Recruiters[r.Recruiter].Name, r.Score, MaxScore)
	case r.Score > 0 && r.Choice == 0:
		return fmt.Errorf("planning: %s gives %s a score outside a choice: scores tell the alternatives of a choice apart",
			name, p.Recruiters[r.Recruiter].Name)
	case r.Score > 0 && (r.Optional || r.Shared > 0):
		return fmt.Errorf("planning: %s gives %s a score in a choice that is optional or of an organisation: "+
			"a choice with scores is the candidate's own, and needed", name, p.Recruiters[r.Recruiter].Name)
	case !p.withValid(r):
		return fmt.Errorf("planning: %s meets %s with an unknown recruiter, or one named twice", name, p.Recruiters[r.Recruiter].Name)
	case r.Place != "" && r.Choice == 0:
		return fmt.Errorf("planning: %s meets %s at %s: only one of a choice is met elsewhere than the candidate",
			name, p.Recruiters[r.Recruiter].Name, r.Place)
	case r.Choice > 0 && p.panelOf(r.Recruiter) >= 0:
		return fmt.Errorf("planning: %s meets %s as one choice among others, and %s is in a panel, which is met whole",
			name, p.Recruiters[r.Recruiter].Name, p.Recruiters[r.Recruiter].Name)
	}

	if _, err := normalize(r.Availability, o.days()); r.Availability != nil && err != nil {
		return fmt.Errorf("planning: %s: %w", name, err)
	}

	return nil
}

// units returns, for each request, the meeting it stands for in a count of
// the meetings, as an index from 0, and the number of units: a request is
// a unit of its own, but for the alternatives of one choice (see
// Request.Choice), which make one unit together, and for the members of a
// team met by any one of them (see Request.Team), who do too. A unit is
// held when one of its requests is.
func (p *Problem) units() (unit []int, n int) {
	type key struct{ candidate, meeting, choice int }

	unit = make([]int, len(p.Requests))
	seen := map[key]int{}
	one := p.anyOne()

	for r := range p.Requests {
		req := &p.Requests[r]
		if req.Choice > 0 || one[r] { // a team takes no choice: its key is its own
			k := key{req.Candidate, req.Meeting, req.Choice}
			if u, ok := seen[k]; ok {
				unit[r] = u

				continue
			}

			seen[k] = n
		}

		unit[r] = n
		n++
	}

	return unit, n
}

// checkRequired refuses a required candidate who needs nothing: with guests
// only (see Request.Optional), there is no interview the schedule could be
// refused for, and the two keys say opposite things.
func (p *Problem) checkRequired() error {
	asked := make([]bool, len(p.Candidates))
	needs := make([]bool, len(p.Candidates))

	spare := p.spares()

	for i := range p.Requests {
		r := &p.Requests[i]
		asked[r.Candidate] = true
		needs[r.Candidate] = needs[r.Candidate] || !spare[i]
	}

	for c := range p.Candidates {
		cand := &p.Candidates[c]
		if cand.Required && asked[c] && !needs[c] {
			return fmt.Errorf("planning: %s is required, and every one of their meetings is optional", cand.Name)
		}
	}

	return nil
}

func uniqueNames(kind string, n int, name func(int) string) error {
	seen := map[string]bool{}

	for i := range n {
		switch nm := name(i); {
		case nm == "":
			return fmt.Errorf("planning: %s %d has no name", kind, i)
		case seen[nm]:
			return fmt.Errorf("planning: two %ss are named %q", kind, nm)
		default:
			seen[nm] = true
		}
	}

	return nil
}

// normalize returns the intervals sorted, with the overlapping ones merged;
// each lies within one of the days of a period. A nil input stays nil
// (meaning "use the default").
func normalize(intervals []Interval, days int) ([]Interval, error) {
	if intervals == nil {
		return nil, nil
	}

	out := slices.Clone(intervals)
	for _, iv := range out {
		switch {
		case iv.Start < 0 || iv.Start >= iv.End:
			return nil, fmt.Errorf("invalid interval %s", iv)
		case iv.End > time.Duration(iv.Day()+1)*DayLength:
			return nil, fmt.Errorf("interval %s spans midnight", iv)
		case iv.Day() >= days:
			return nil, fmt.Errorf("interval %s on day %d, out of the period of %d days", iv, iv.Day(), days)
		}
	}

	if len(out) == 0 { // explicitly never available
		return out, nil
	}

	slices.SortFunc(out, func(a, b Interval) int { return cmp.Compare(a.Start, b.Start) })

	merged := out[:1]
	for _, iv := range out[1:] {
		last := &merged[len(merged)-1]
		if iv.Start <= last.End {
			last.End = max(last.End, iv.End)

			continue
		}

		merged = append(merged, iv)
	}

	return merged, nil
}

// availability returns own when set, the default day on every open day
// otherwise; never on closed days.
func availability(own []Interval, o Options) []Interval {
	if own == nil {
		return o.everyDay(o.Day)
	}

	merged, _ := normalize(own, o.days()) // already validated by check
	merged = slices.DeleteFunc(merged, func(iv Interval) bool { return !o.open(iv.Day()) })

	// The hours of the day frame the period: somebody who says they are free
	// until ten, on a day that ends at half past nine, is free until half
	// past nine.
	return intersect(merged, o.everyDay(o.Day))
}

// intersect returns the parts of the intervals of a that are also in one of
// the intervals of b.
func intersect(a, b []Interval) []Interval {
	var out []Interval

	for _, x := range a {
		for _, y := range b {
			if start, end := max(x.Start, y.Start), min(x.End, y.End); start < end {
				out = append(out, Interval{Start: start, End: end})
			}
		}
	}

	return out
}

// jointAllowed tells whether the recruiters belong to a common joint group.
func (p *Problem) jointAllowed(recruiters []int) bool {
	for _, group := range p.JointGroups {
		inside := true

		for _, h := range recruiters {
			inside = inside && slices.Contains(group, h)
		}

		if inside {
			return true
		}
	}

	return false
}

// length returns the length of an interview holding requests: its longest
// request.
func (p *Problem) length(requests []int, o Options) time.Duration {
	var length time.Duration
	for _, r := range requests {
		length = max(length, p.requestDuration(r, o))
	}

	return length
}

// long returns the problem where every meeting lasts as long as the
// longest one of p, and false when they all last the same already (see
// Profile.LongStart). The lengths are changed where they are written, a
// request's or a candidate's staying one of its own, so that the problem
// is valid wherever p is; every recruiter has one, so that the default
// length of the options no longer counts.
func (p *Problem) long(o Options) (*Problem, bool) {
	if o.Duration == 0 {
		o.Duration = DefaultDuration
	}

	longest, shortest := time.Duration(0), time.Duration(0)

	for r := range p.Requests {
		d := p.requestDuration(r, o)
		longest = max(longest, d)

		if r == 0 || d < shortest {
			shortest = d
		}
	}

	if longest == shortest {
		return nil, false
	}

	q := *p
	q.Recruiters = slices.Clone(p.Recruiters)
	q.Candidates = slices.Clone(p.Candidates)
	q.Requests = slices.Clone(p.Requests)

	for h := range q.Recruiters {
		q.Recruiters[h].Duration = longest
	}

	for c := range q.Candidates {
		if q.Candidates[c].Duration > 0 {
			q.Candidates[c].Duration = longest
		}
	}

	for r := range q.Requests {
		if q.Requests[r].Duration > 0 {
			q.Requests[r].Duration = longest
		}
	}

	return &q, true
}

// requestDuration returns the length of request r: its own, the
// candidate's, or the recruiter's.
func (p *Problem) requestDuration(r int, o Options) time.Duration {
	req := p.Requests[r]
	if req.Duration > 0 {
		return req.Duration
	}

	if d := p.Candidates[req.Candidate].Duration; d > 0 {
		return d
	}

	return p.duration(req.Recruiter, o)
}

// joint tells whether candidate c may meet recruiters in one interview, as
// far as the joint groups go (see panel for the panels).
func (p *Problem) joint(c int, recruiters []int, o Options) error {
	switch {
	case len(recruiters) < 2 || p.Candidates[c].Together || p.panelOf(recruiters[0]) >= 0:
		return nil
	case !p.jointAllowed(recruiters):
		return errors.New("recruiters of no common joint group")
	case o.MaxJointSize > 0 && len(recruiters) > o.MaxJointSize:
		return fmt.Errorf("more than %d recruiters", o.MaxJointSize)
	}

	return nil
}

// checkPanels validates the panels: two members at least, known, in one
// panel at most and in no joint group; and a candidate meets the members of
// a panel with one rank at most.
func (p *Problem) checkPanels() error {
	in := map[int]bool{}

	for _, panel := range p.Panels {
		if len(panel) < 2 {
			return errors.New("planning: a panel needs at least two recruiters")
		}

		for _, h := range panel {
			switch {
			case h < 0 || h >= len(p.Recruiters):
				return fmt.Errorf("planning: panel %v: unknown recruiter", panel)
			case in[h]:
				return fmt.Errorf("planning: %s is in two panels, or twice in one", p.Recruiters[h].Name)
			case slices.ContainsFunc(p.JointGroups, func(g []int) bool { return slices.Contains(g, h) }):
				return fmt.Errorf("planning: %s is in a panel and in a joint group: a panel always interviews alone", p.Recruiters[h].Name)
			}

			in[h] = true
		}
	}

	type key struct{ candidate, panel int }

	ranks := map[key]int{}

	for i := range p.Requests {
		r := &p.Requests[i]
		k := key{r.Candidate, p.panelOf(r.Recruiter)}
		if k.panel < 0 || r.Rank == 0 || r.Meeting > 0 { // a meeting is as given
			continue
		}

		if rank, seen := ranks[k]; seen && rank != r.Rank {
			return fmt.Errorf("planning: %s meets the panel %s at once: their ranks differ",
				p.Candidates[r.Candidate].Name, recruiterNames(p, p.Panels[k.panel]))
		}

		ranks[k] = r.Rank
	}

	return nil
}

// panelOf returns the index of the panel of recruiter h, or -1.
func (p *Problem) panelOf(h int) int {
	return slices.IndexFunc(p.Panels, func(panel []int) bool { return slices.Contains(panel, h) })
}

// checkTeams validates the teams and the requests to meet them: known
// members, each once; a request of a member, in a meeting that holds one
// request for each member of that team and nothing else, with no choice,
// no one along, no place and no candidate met Together (see Request.Team).
func (p *Problem) checkTeams() error {
	if err := p.checkTeamLists(); err != nil {
		return err
	}

	type key struct{ candidate, meeting int }

	held := map[key][]int{} // the requests of each meeting with a team
	var order []key         // the meetings with a team, as they come

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Team == 0 {
			if r.OptionalMeeting && r.Candidate >= 0 && r.Candidate < len(p.Candidates) &&
				r.Recruiter >= 0 && r.Recruiter < len(p.Recruiters) {
				return fmt.Errorf("planning: %s: only a meeting with a team is optional as a whole: "+
					"for %s, Optional says it", p.Candidates[r.Candidate].Name, p.Recruiters[r.Recruiter].Name)
			}

			continue
		}

		if r.Team < 0 || r.Team > len(p.Teams) {
			return fmt.Errorf("planning: request %d: unknown team %d", i, r.Team)
		}

		if r.Candidate < 0 || r.Candidate >= len(p.Candidates) || r.Recruiter < 0 || r.Recruiter >= len(p.Recruiters) {
			continue // checkRequests names it
		}

		name, member := p.Candidates[r.Candidate].Name, p.Recruiters[r.Recruiter].Name

		switch {
		case !slices.Contains(p.Teams[r.Team-1], r.Recruiter):
			return fmt.Errorf("planning: %s: %s is not a member of the team %s", name, member, recruiterNames(p, p.Teams[r.Team-1]))
		case r.Meeting == 0:
			return fmt.Errorf("planning: %s meets the team %s outside a meeting: a team is met as one", name, recruiterNames(p, p.Teams[r.Team-1]))
		case r.Choice != 0 || len(r.With) > 0 || r.Place != "":
			return fmt.Errorf("planning: %s: a team takes no choice, nobody along and no place of its own", name)
		case p.Candidates[r.Candidate].Together:
			return fmt.Errorf("planning: %s meets everybody together, and cannot meet a team", name)
		}

		k := key{r.Candidate, r.Meeting}
		if held[k] == nil {
			order = append(order, k)
		}

		held[k] = append(held[k], i)
	}

	for i := range p.Requests {
		r := &p.Requests[i]
		k := key{r.Candidate, r.Meeting}
		if r.Team != 0 || held[k] == nil {
			continue
		}

		return fmt.Errorf("planning: %s: a meeting with a team holds its members and nobody else, not %s",
			p.Candidates[r.Candidate].Name, p.Recruiters[p.Requests[i].Recruiter].Name)
	}

	for _, k := range order {
		if err := p.checkTeamMeeting(k.candidate, held[k]); err != nil {
			return err
		}
	}

	return nil
}

// checkTeamLists checks the teams themselves: members, each once.
func (p *Problem) checkTeamLists() error {
	for k, team := range p.Teams {
		if len(team) == 0 {
			return fmt.Errorf("planning: team %d has no members", k+1)
		}

		for i, h := range team {
			if h < 0 || h >= len(p.Recruiters) || slices.Contains(team[:i], h) {
				return fmt.Errorf("planning: team %d: unknown or repeated recruiter", k+1)
			}
		}
	}

	return nil
}

// checkTeamMeeting checks the requests of candidate c in one meeting with a
// team: of that team only, one for each member, and optional as a whole or
// not at all (see Request.OptionalMeeting).
func (p *Problem) checkTeamMeeting(c int, requests []int) error {
	team := p.Requests[requests[0]].Team
	optional := p.Requests[requests[0]].OptionalMeeting

	var members []int

	for _, r := range requests {
		if p.Requests[r].Team != team {
			return fmt.Errorf("planning: %s meets two teams in one meeting", p.Candidates[c].Name)
		}

		if p.Requests[r].OptionalMeeting != optional {
			return fmt.Errorf("planning: %s meets the team %s: the meeting is optional for some members and not for others: "+
				"it is optional as a whole, or not at all", p.Candidates[c].Name, recruiterNames(p, p.Teams[team-1]))
		}

		members = append(members, p.Requests[r].Recruiter)
	}

	slices.Sort(members)

	if !slices.Equal(members, slices.Sorted(slices.Values(p.Teams[team-1]))) {
		return fmt.Errorf("planning: %s meets the team %s: one request for each member, no more, no less",
			p.Candidates[c].Name, recruiterNames(p, p.Teams[team-1]))
	}

	return nil
}

// guest tells whether request r invites a guest (see Request.Optional): an
// optional request outside the teams, whose optional members are no guests.
func (p *Problem) guest(r int) bool {
	return p.Requests[r].Optional && p.Requests[r].Team == 0
}

// anyOne tells, for each request, whether it is that of a member of a team
// met by any one of its members: every member of the team optional (see
// Request.Team).
func (p *Problem) anyOne() []bool {
	type key struct{ candidate, meeting int }

	all := map[key]bool{} // whether every member of the meeting is optional

	for i := range p.Requests {
		r := &p.Requests[i]
		if r.Team == 0 {
			continue
		}

		k := key{r.Candidate, r.Meeting}
		if v, ok := all[k]; ok {
			all[k] = v && r.Optional
		} else {
			all[k] = r.Optional
		}
	}

	out := make([]bool, len(p.Requests))

	for i := range p.Requests {
		r := &p.Requests[i]
		out[i] = r.Team != 0 && all[key{r.Candidate, r.Meeting}]
	}

	return out
}

// spares tells, for each request, whether its candidate is complete
// without it: a guest, an optional member of a team that some members it
// cannot do without make, or any member of an optional meeting with a team
// (see Request.OptionalMeeting). The members of a team met by any one of
// them are no spares otherwise: they make one unit together (see units),
// which is needed, and one of them holds it.
func (p *Problem) spares() []bool {
	one := p.anyOne()
	out := make([]bool, len(p.Requests))

	for i := range p.Requests {
		r := &p.Requests[i]
		out[i] = r.Optional && !one[i] || r.OptionalMeeting || r.Shared > 0
	}

	return out
}

// panelMembers returns the members of panel k that candidate c is to meet,
// sorted, and those among them the interview cannot be held without: all
// but the guests (see Request.Optional), or everybody when they are all
// guests.
func (p *Problem) panelMembers(c, k int) (members, must []int) {
	for i := range p.Requests { // outside meetings, which are as given
		r := &p.Requests[i]
		if r.Candidate == c && r.Meeting == 0 && slices.Contains(p.Panels[k], r.Recruiter) {
			members = append(members, r.Recruiter)

			if !r.Optional {
				must = append(must, r.Recruiter)
			}
		}
	}

	slices.Sort(members)
	slices.Sort(must)

	if len(must) == 0 {
		must = members
	}

	return members, must
}

// panel tells whether recruiters, in one interview of candidate c, respect
// the panels: the members of a panel that c is to meet, all of them but the
// guests who are not there, and nobody else.
func (p *Problem) panel(c int, recruiters []int) error {
	if p.Candidates[c].Together {
		return nil
	}

	for _, h := range recruiters {
		k := p.panelOf(h)
		if k < 0 {
			continue
		}

		members, must := p.panelMembers(c, k)

		if slices.ContainsFunc(recruiters, func(h int) bool { return !slices.Contains(members, h) }) ||
			slices.ContainsFunc(must, func(h int) bool { return !slices.Contains(recruiters, h) }) {
			return fmt.Errorf("%s meets %s in one interview, without anybody else", p.Candidates[c].Name, recruiterNames(p, must))
		}

		return nil
	}

	return nil
}

// duration returns the interview length of recruiter h.
func (p *Problem) duration(h int, o Options) time.Duration {
	if d := p.Recruiters[h].Duration; d > 0 {
		return d
	}

	return o.Duration
}

// overlaps tells whether [start, end) meets one of the intervals.
func overlaps(intervals []Interval, start, end time.Duration) bool {
	for _, iv := range intervals {
		if iv.Start < end && start < iv.End {
			return true
		}
	}

	return false
}

// inside tells whether [start, end) fits in one of the intervals.
func inside(intervals []Interval, start, end time.Duration) bool {
	for _, iv := range intervals {
		if iv.Start <= start && end <= iv.End {
			return true
		}
	}

	return false
}

// withValid tells whether the recruiters who come along with request r
// (see Request.With) are known, distinct, and not its recruiter.
func (p *Problem) withValid(r Request) bool {
	for i, h := range r.With {
		if h < 0 || h >= len(p.Recruiters) || h == r.Recruiter || slices.Contains(r.With[:i], h) {
			return false
		}
	}

	return true
}

// people returns the recruiters request r brings: its recruiter, and
// those who come along with it (see Request.With).
func (p *Problem) people(r int) []int {
	req := p.Requests[r]
	if len(req.With) == 0 {
		return []int{req.Recruiter}
	}

	return append([]int{req.Recruiter}, req.With...)
}

// gather returns the recruiters of an interview holding the requests, each
// once and sorted.
func (p *Problem) gather(requests []int) []int {
	var out []int

	for _, r := range requests {
		for _, h := range p.people(r) {
			if !slices.Contains(out, h) {
				out = append(out, h)
			}
		}
	}

	slices.Sort(out)

	return out
}

// heads returns the recruiters of the requests themselves, each once and
// sorted, without those who come along (see Request.With): the panels and
// joint groups are theirs.
func (p *Problem) heads(requests []int) []int {
	var out []int

	for _, r := range requests {
		if h := p.Requests[r].Recruiter; !slices.Contains(out, h) {
			out = append(out, h)
		}
	}

	slices.Sort(out)

	return out
}

// juries returns the jury of each request, as an index from 0, -1 for a
// request that brings nobody along, and the number of juries: the requests
// that bring the same people (Request.With) to the same place at the same
// times are one jury, met by several candidates (see MinPanelSpread).
func (p *Problem) juries() (jury []int, n int) {
	jury = make([]int, len(p.Requests))
	seen := map[string]int{}

	for r := range p.Requests {
		req := &p.Requests[r]
		if len(req.With) == 0 {
			jury[r] = -1

			continue
		}

		key := juryKey(req)
		if k, ok := seen[key]; ok {
			jury[r] = k

			continue
		}

		seen[key] = n
		jury[r] = n
		n++
	}

	return jury, n
}

// juryKey is what makes two requests one jury: the recruiter, the people
// brought along whatever their order, the place, and the times, to the day,
// however they are cut, none given (any time) told from none left (never).
func juryKey(req *Request) string {
	with := slices.Sorted(slices.Values(req.With))

	times := "any"
	if req.Availability != nil {
		ivs := slices.Clone(req.Availability)
		slices.SortFunc(ivs, func(a, b Interval) int { return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End)) })

		var merged []Interval // nine to ten and ten to eleven are nine to eleven

		for _, iv := range ivs {
			if n := len(merged); n > 0 && iv.Start <= merged[n-1].End {
				merged[n-1].End = max(merged[n-1].End, iv.End)
			} else {
				merged = append(merged, iv)
			}
		}

		var b strings.Builder

		b.WriteString("only")

		for _, iv := range merged {
			fmt.Fprintf(&b, " %d-%d", int64(iv.Start), int64(iv.End))
		}

		times = b.String()
	}

	return fmt.Sprintf("%d %v %q %s", req.Recruiter, with, req.Place, times)
}

// spreadOf returns the largest value less the smallest, 0 for none.
func spreadOf(values []int) int {
	if len(values) == 0 {
		return 0
	}

	return slices.Max(values) - slices.Min(values)
}
