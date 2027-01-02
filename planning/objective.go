package planning

import (
	"fmt"
	"slices"
	"strings"
)

// Objective is one criterion of the lexicographic optimisation (Ehrgott,
// 2005): a schedule is better than another when it does better on the
// first objective, or as well on the first and better on the second, and so
// on.
//
// References:
//
//   - Ehrgott, M. (2005). Multicriteria optimization (2nd ed.). Springer.
//     https://doi.org/10.1007/3-540-27659-9
type Objective int

// The objectives. Their String form is the name used in configuration files.
const (
	// MaxCompleteCandidates maximises the number of candidates who meet
	// all their recruiters.
	MaxCompleteCandidates Objective = iota + 1
	// MaxMeetings maximises the number of requests held.
	MaxMeetings
	// MinInterviews minimises the number of interviews, i.e. groups the
	// requests that may be held together.
	MinInterviews
	// MinRecruiterSpan minimises the time recruiters spend between the
	// start of their first interview and the end of their last one, day by
	// day.
	MinRecruiterSpan
	// MinCandidateWait minimises the time candidates wait between two
	// interviews of the same day (only useful when Options.MaxGap is not
	// zero).
	MinCandidateWait
	// MinRecruiterBreaks minimises the number of breaks in the recruiters'
	// days: a run of free time between two of their interviews counts one,
	// however long it is. MinRecruiterSpan minimises the time they are held
	// there, which is the waiting plus the interviews; this counts how many
	// times they are left hanging, which is what makes somebody go home.
	MinRecruiterBreaks
	// MinCandidateBreaks minimises the number of breaks in the candidates'
	// days: a run of free time between two interviews counts one, however
	// long it is. It is not MinCandidateWait, which counts the minutes: one
	// wait of an hour is one break and three waits of ten minutes are
	// three, so the two disagree on which day is worse, and a file that
	// means "do not scatter my day" wants this one.
	MinCandidateBreaks
	// MinRecruiterIdle minimises the free time inside the recruiters' days:
	// the time between the start of their first interview and the end of
	// their last, less the interviews themselves, summed over the
	// recruiters and the days.
	//
	// It differs from MinRecruiterSpan by the interviews, which are the
	// same wherever they are put, so the two rank a schedule alike as long
	// as the same interviews take place in it. They part company when a
	// candidate goes unserved or when a joint interview gathers what would
	// otherwise be two: that is the only reason both exist, and
	// MinRecruiterSpan is the one to reach for otherwise.
	MinRecruiterIdle
	// MinRecruiterIdleSpread minimises the difference between the recruiter
	// with the most free time inside their day and the one with the least,
	// counting only the recruiters who have at least two interviews that
	// day — one interview is no waiting, and counting it would pull the
	// fewest to zero and leave the objective saying only that nobody waits
	// much at all.
	//
	// It is the fair share of the waiting rather than its total, so it
	// cannot tell a day where nobody waits from one where everybody waits
	// as much as everybody else. Put MinRecruiterIdle after it to choose
	// between those, which is what a lexicographic order is for.
	MinRecruiterIdleSpread
	// MinEndTimes minimises the sum of the interview end times, counted from
	// the start of the period: interviews take place as early as possible.
	MinEndTimes
	// MinRecruiters minimises the number of recruiters who have at least one
	// interview, day by day: a recruiter who comes on two days counts two.
	MinRecruiters
	// MinRecruiterHalfDays minimises the number of half-days, summed over
	// the recruiters and the days, in which a recruiter has at least one
	// interview. The longest break (lunch) separates the morning from the
	// afternoon; without breaks, noon does.
	MinRecruiterHalfDays
	// MaxPriorities maximises the complete candidates priority level by
	// priority level, the highest first (Candidate.Priority): one candidate
	// outranks any number of candidates of lower priority. It stands for one
	// criterion, with its own Score, per priority of the candidates; with a
	// single priority, it is MaxCompleteCandidates.
	MaxPriorities
	// MaxUrgency maximises the complete candidates who have the fewest days
	// left (Candidate.DaysLeft), the fewest first: one candidate on their
	// last day outranks any number of candidates with two days left, and so
	// on. It stands for one criterion, with its own Score, per number of
	// days left; candidates without days left (no limit known) do not count.
	// After MaxPriorities, it never costs a candidate: it chooses which ones.
	MaxUrgency
	// MinDayEnds minimises the end of the last interview of each day, as a
	// time of day in minutes, summed over the days with interviews: the
	// days finish as early as possible.
	MinDayEnds
	// MinSpan minimises the time from the start of the first interview to
	// the end of the last one, over the whole period, nights included: the
	// campaign is over as soon as possible.
	MinSpan
	// MaxGuestTime maximises the time the guests (Request.Optional) spend
	// in the interviews they come to, in minutes, summed over the guests: a
	// guest with us for a long visit counts more than one who looks in on a
	// short one. MaxMeetings counts how many times a guest comes; this
	// counts how long, which is what a friend on an outing is invited for.
	MaxGuestTime
	// MinRecruiterPlaces minimises the places where each recruiter has an
	// interview, day by day, summed over the recruiters and the days: the
	// rooms a member of several juries has to go to (Request.Place,
	// Candidate.Place). An interview without a place counts as one place.
	// Without places, it counts the days a recruiter comes, as
	// MinRecruiters does.
	MinRecruiterPlaces
	// MinPanelSpread minimises the difference between the jury that holds
	// the most interviews and the one that holds the least, a jury being a
	// request that brings recruiters along (Request.With), with its place
	// and its times: the juries of the week sit for days of the same
	// length. A jury met by nobody counts as holding none.
	MinPanelSpread
	// MinRecruiterVisits minimises the times the recruiters come in: each
	// run of interviews of a recruiter, day by day, counts one, so a day
	// with one break counts two. It is MinRecruiters and MinRecruiterBreaks
	// added together, the "blocks" of the defence timetabling literature: a
	// teacher who comes once for three defences in a row rather than three
	// times.
	MinRecruiterVisits
	// MinRecruiterIdleMax minimises the most free time there is inside a
	// recruiter's day: the time between the start of their first interview
	// of a day and the end of their last, less the interviews themselves,
	// for whoever waits the most. Nobody is left hanging for long. It is
	// all the waits of that day together, and not the longest of them: two
	// waits of half an hour count as one of an hour, and a break of the
	// day between two interviews is waited through like any other time.
	//
	// It is the fair share of the waiting that cannot be had by making
	// others wait: a longer wait for anybody never makes it better, where
	// MinRecruiterIdleSpread, which compares the most with the least, is
	// as pleased when the least waits more. It only sees the worst day,
	// though, so put MinRecruiterIdle after it for the days below.
	MinRecruiterIdleMax
	// MinCandidateDayEnds minimises the end of the last interview of each
	// candidate, day by day, as a time of day in minutes, summed over the
	// candidates and the days they come: the candidates leave as early as
	// possible.
	//
	// It is the one to reach for when the candidates all arrive together,
	// at the opening: what each of them spends there then runs from the
	// opening to the end of their last interview, wherever the waiting is.
	// MinEndTimes counts the end of every interview, a candidate's last
	// like the others, so it holds three interviews a little earlier
	// rather than let one candidate go much sooner; MinCandidateWait counts
	// the time between two interviews and not the time before the first,
	// which is right when each candidate is asked to come for their first
	// interview, and not when they have been there since the opening.
	//
	// The time of day favours the morning: a candidate free all day who
	// leaves at half past ten counts four hours less than one who leaves
	// at half past two, though both stayed as long. MinCandidateStays
	// counts what they stay.
	MinCandidateDayEnds
	// MinCandidateStays minimises the time each candidate stays, day by day,
	// in minutes, summed over the candidates and the days they come: from
	// their arrival, the start of the part of the day they are free in that
	// holds their first interview (the opening of the morning or of the
	// afternoon, or later when they are free later), to the end of their
	// last interview. It is MinCandidateDayEnds without its bias towards
	// the morning, for candidates who arrive when they can and leave when
	// they are through.
	MinCandidateStays
	// MaxTeamMembers maximises the members of the teams present at the
	// meetings with them (see Request.Team), summed over the meetings: the
	// more of a team a candidate meets, the better, as long as nothing
	// that comes before is the worse for it. It counts heads, not minutes,
	// so that splitting a meeting in two gains nothing; and it goes last in
	// the default order when some candidates meet a team.
	MaxTeamMembers
	// MaxFairShare shares the meetings out fairly between the candidates,
	// the worst served first: the share of the meetings a candidate asked
	// for that they get (counted as MaxMeetings counts them: a team or a
	// choice is one) is raised for whoever has the least, then for the
	// next, and so on, at whatever cost to the best served — the
	// lexicographic minimax of equitable allocation (Luss, 1999), here on
	// what is missing. One candidate who gets half of what they asked
	// outranks any number who get all but one meeting.
	//
	// It stands for one criterion, with its own Score, per share a
	// candidate may get short of all, the least first: how many candidates
	// get exactly that share, the fewer the better. A candidate is served
	// whole or not at all (see Request.Optional), so the shares differ only
	// through the optional meetings — guests, optional meetings with a
	// team, and above all the meetings of a forum, where nobody needs any
	// one of them; Problem.Doubts reports it when no candidate has any.
	//
	// References:
	//
	//   - Luss, H. (1999). On equitable resource allocation problems: A
	//     lexicographic minimax approach. Operations Research, 47(3),
	//     361–378. https://doi.org/10.1287/opre.47.3.361
	MaxFairShare
	// MinChanges keeps the interviews of an earlier schedule where they
	// were (Options.Previous): it minimises those of its interviews that the
	// new schedule moves or cancels. An interview is kept when the new
	// schedule holds one of the same candidate with the same recruiters,
	// from the same start to the same end; anything else counts one, so a
	// guest who no longer comes changes it too, while the requests it holds
	// do not matter. The interviews of candidates no longer in the problem
	// are left out. Without Options.Previous it counts nothing.
	//
	// Listed after the objectives that matter more, it asks for as few
	// changes as they leave possible; listed first, it keeps every
	// interview it can where it was, and the search plans the rest around
	// them; with objectives before it, Search first searches on those
	// alone (see Search). It is the minimal perturbation
	// problem of timetabling (Müller, Rudová & Barták, 2005). The
	// interviews already announced are better marked Interview.Fixed in the
	// schedule to start from: those never move at all.
	//
	// References:
	//
	//   - Müller, T., Rudová, H., & Barták, R. (2005). Minimal perturbation
	//     problem in course timetabling. In E. K. Burke & M. A. Trick
	//     (Eds.), Practice and theory of automated timetabling V (Lecture
	//     Notes in Computer Science, Vol. 3616, pp. 126–146). Springer.
	//     https://doi.org/10.1007/11593577_8
	MinChanges
	// MinChangedAgendas minimises the people whose agenda is not what it was
	// in an earlier schedule (Options.Previous): the candidates and the
	// recruiters to tell, each counted once however many of their interviews
	// change. An agenda changes when one of its interviews is moved or
	// cancelled, or when one is added: the same candidate with the same
	// recruiters, from the same start to the same end, is the same
	// interview, as for MinChanges. A new candidate who is planned, and each
	// recruiter they meet who had nothing to change, count one. The
	// interviews of candidates no longer in the problem, and the recruiters
	// no longer in it, are left out. Without Options.Previous it counts
	// nothing.
	//
	// As added interviews count, it is listed after MaxMeetings: listed
	// before it, the best schedule adds nothing. After it, it holds the
	// meetings with the fewest people to tell, the new interviews going to
	// those whose agenda changes anyway. After MinChanges, it spreads the
	// same changes over the fewest people; before it, it changes the
	// fewest agendas, however many of their interviews that takes. Like
	// MinChanges, with objectives before it, Search first searches on
	// those alone (see Search).
	MinChangedAgendas
	// MaxRecruiterFairShare is MaxFairShare on the recruiters' side: the
	// share of the meetings asked of a recruiter that are held is raised for
	// whoever has the least, then for the next, and so on, at whatever cost
	// to the best served. A meeting is asked of a recruiter when a request
	// names them, as a guest too (Request.Optional); one of an organisation
	// counts once, whichever delegate holds it. A choice or a team is asked
	// of whichever of them comes, and the members of a jury who come along
	// (Request.With) are brought rather than asked: these count for nobody.
	//
	// Where MaxFairShare can only share out the meetings nobody needs, a
	// candidate being served whole or not at all, this one shares out the
	// losses when not every candidate fits: of the ways to leave ten
	// candidates out, MaxCompleteCandidates sees no difference, and this
	// one picks the one that spreads what is lost between the recruiters,
	// rather than leaving one of them with half their day empty.
	//
	// Like MaxFairShare, it stands for one criterion, with its own Score, per
	// share a recruiter may get short of all, the least first: how many
	// recruiters get exactly that share, the fewer the better.
	// Problem.Doubts reports it when no meeting is asked of a recruiter by
	// name.
	MaxRecruiterFairShare
	// MinRecruiterLoad shares the work out between the recruiters: it
	// minimises the time the most loaded recruiter spends in interviews,
	// then the time of the next most loaded, and so on down to the least —
	// the lexicographic minimax of Luss (1999) on the recruiters' time. The
	// load of a recruiter is the time their interviews cover, in minutes,
	// over the whole period: as a guest or as the member of a jury who comes
	// along (Request.With) like any other, and a sitting that holds several
	// candidates at once (Recruiter.Capacity) counts its time once. How long
	// a recruiter is there does not matter: an hour of interviews is an
	// hour, for whoever came for the morning as for whoever stays all day,
	// and Recruiter.MinGap is what keeps a short day from being filled.
	//
	// It tells schedules apart where there is a choice of who does the
	// work: a choice between recruiters (Request.Choice), a team met by any
	// one of its members, a guest who may stay at home, and which candidates
	// are served when they do not all fit. Every interview is a load, so it
	// is listed after the objectives that hold the meetings: before them,
	// the lightest schedule holds nothing, which Problem.Doubts reports.
	//
	// It stands for one criterion, with its own Score, per recruiter: the
	// load of the most loaded (Score.Rank 1), of the next (2), and so on.
	//
	// A load is proven (Score.Proven) when the objectives before it are,
	// and no schedule that does as well on them loads that recruiter less,
	// the more loaded ones being proven too: the work nobody else can do is
	// counted to each recruiter, and the work several can do is shared out
	// as evenly as can be, as an optimal semi-matching (Harvey et al.,
	// 2006), the times left aside. Where the times get in the way, or an
	// interview would have to be cut between two recruiters, among other
	// cases, the best load is above that bound, and is not proven.
	MinRecruiterLoad
	// MinPreferences minimises the scores the candidates give what they
	// get (Request.Score): the score of the alternative held of each of
	// their choices with scores, or the worst score of the choice when none
	// is, summed over the candidates. A candidate who is not served counts
	// the worst of each choice: holding nothing is never better than
	// holding the least wanted alternative. It is the first objective of
	// the interview assignment problem of CSPLib (Simonis, n.d.): three
	// interviews among fifteen companies, each scored from 1, "very
	// interested", to 5, "not at all".
	//
	// References:
	//
	//   - Simonis, H. (n.d.). CSPLib problem 062: Interview assignment
	//     problem. In C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P.
	//     Gent (Eds.), CSPLib: A problem library for constraints.
	//     http://www.csplib.org/Problems/prob062
	MinPreferences
	// MinRegret shares the preferences out fairly between the candidates,
	// the worst served first: the regret of a candidate is the sum of the
	// scores they get, as MinPreferences counts them, less the least sum
	// any schedule could give them, each alternative held once at most;
	// the highest regret is lowered first, then the next, and so on — the
	// lexicographic minimax of Luss (1999), on the regrets. One candidate
	// with a regret of 3 outranks any number with a regret of 2. The
	// interview assignment problem of CSPLib asks for the highest regret
	// first, then for the sum of the scores: this, then MinPreferences.
	//
	// It stands for one criterion, with its own Score, per regret a
	// candidate may have, the highest first: how many candidates have
	// exactly that regret, the fewer the better.
	MinRegret
	// MinShortfall minimises the meetings missing to bring each recruiter
	// to their minimum (Recruiter.MinMeetings), summed over the recruiters:
	// a company that came for five interviews and has three counts two.
	// Listed first, it makes the minimums rules wherever they can be kept,
	// as the lower bounds of the companies in the interview assignment
	// problem of CSPLib (Simonis, n.d.).
	MinShortfall
	// MaxEncounters maximises the pairs of candidates who sit together at
	// least once, with a recruiter who receives several at once (see
	// Recruiter.Capacity): the guests of a series of dinners, or the
	// players of a tournament, who should each see as many of the others
	// as they can. Two who sit together three times are one pair. It is
	// the social golfer problem of CSPLib (Harvey, n.d.), as an objective.
	//
	// References:
	//
	//   - Harvey, W. (n.d.). CSPLib problem 010: Social golfers problem. In
	//     C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.),
	//     CSPLib: A problem library for constraints.
	//     http://www.csplib.org/Problems/prob010
	MaxEncounters
	// MinRecruiterCrumbs minimises the free time inside the recruiters'
	// days that is lost: the waits between two interviews of a day shorter
	// than Options.UsefulBreak, summed over the recruiters and the days. A
	// longer wait costs nothing here, since it can be used: two hours in one
	// piece rather than four times half an hour. Put MinRecruiterIdle or
	// MinRecruiterSpan after it for the longer ones. A break of the day is
	// no free time, and cuts it in two.
	MinRecruiterCrumbs
	// MinUnpreferredHours minimises the wishes that are not granted: for each
	// interview, the candidate and the recruiters who would rather have it at
	// other hours (Candidate.Prefers, Recruiter.Prefers), each counting one. An
	// interview is at the hours somebody prefers when the whole of it is. A
	// recruiter who receives several candidates at once counts once for each.
	//
	// It goes last in the default order when somebody prefers some hours. Put
	// it before the objectives on the recruiters' days for it to weigh more
	// than they do, and after those that hold the meetings: an interview that
	// is not held is against nobody's wish.
	MinUnpreferredHours
	// MinUncovered minimises the places that nobody could take: for each
	// interview, the recruiters who have stand-ins (Recruiter.StandIns), none
	// of whom is there and free at that time, their gap counted
	// (Recruiter.MinGap) and the most meetings they hold
	// (Recruiter.MaxMeetings). Each place counts on its own, as if it were the
	// only one to take over (see Replace): when somebody is away all day, the
	// gap of a stand-in, or the most they hold, may keep them from taking two
	// of theirs; and when two are away, both may need the same one. Left out
	// of the count are the recruiters without stand-ins, those who receive
	// several candidates at once, and the guests and the members of a team
	// whom an interview goes on without.
	//
	// It goes after the objectives that hold the meetings: what is not held
	// needs nobody. It does not go with journeys (Problem.Travel), as it does
	// not know who is an hour away, nor with a recruiter at several desks.
	MinUncovered
	// MinBusiestDays shares the interviews of each recruiter out between the
	// days: it minimises how many they hold on their busiest day, summed over
	// the recruiters. Ten interviews over five days are two a day at best, and
	// an interview more on a day that is not the busiest costs nothing. It
	// says nothing of a single day.
	//
	// It goes against the objectives that gather a recruiter's interviews on
	// few days (MinRecruiters, MinRecruiterHalfDays): listed before them, it
	// spreads first; and Recruiter.MaxPerDay is the rule, when more than so
	// many is out of the question.
	MinBusiestDays
)

var objectiveNames = map[Objective][2]string{
	MaxCompleteCandidates:  {"complete-candidates", "maximise the candidates who meet all their recruiters"},
	MaxMeetings:            {"meetings", "maximise the candidate/recruiter meetings held"},
	MinInterviews:          {"interviews", "minimise the interviews (group meetings when allowed)"},
	MinRecruiterSpan:       {"recruiter-span", "minimise the time recruiters spend from their first interview to the end of their last, day by day"},
	MinCandidateWait:       {"candidate-wait", "minimise the time candidates wait between two interviews of a day"},
	MinCandidateBreaks:     {"candidate-breaks", "minimise the breaks in the candidates' days, however long each one is"},
	MinRecruiterBreaks:     {"recruiter-breaks", "minimise the breaks in the recruiters' days, however long each one is"},
	MinRecruiterIdle:       {"recruiter-idle", "minimise the free time inside the recruiters' days, day by day"},
	MinRecruiterIdleSpread: {"recruiter-idle-spread", "minimise the difference between the recruiter with the most free time inside their day and the one with the least"},
	MinRecruiterIdleMax:    {"recruiter-idle-max", "minimise the free time inside the day of the recruiter who has the most of it, all their waits of that day together"},
	MinCandidateDayEnds:    {"candidate-day-end", "minimise the end of each candidate's last interview of the day: they leave as early as possible"},
	MinCandidateStays:      {"candidate-stay", "minimise the time each candidate stays, from their arrival at the opening of their half-day (or later, when they are free later) to the end of their last interview"},
	MinEndTimes:            {"earliest", "hold the interviews as early as possible"},
	MinRecruiters:          {"recruiters", "minimise the recruiters who have an interview, day by day"},
	MaxPriorities:          {"priorities", "maximise the complete candidates, priority level by priority level, the highest first"},
	MinRecruiterHalfDays:   {"recruiter-half-days", "minimise the half-days (morning, afternoon) in which recruiters have an interview"},
	MaxUrgency:             {"urgency", "maximise the complete candidates with the fewest days left, the fewest first"},
	MinDayEnds:             {"day-end", "minimise the end of the last interview of each day"},
	MinSpan:                {"span", "minimise the time from the first interview to the end of the last one"},
	MaxGuestTime:           {"guest-time", "maximise the time the guests spend in the interviews they come to"},
	MinRecruiterPlaces:     {"recruiter-places", "minimise the places where recruiters have an interview, day by day"},
	MinRecruiterVisits:     {"recruiter-visits", "minimise the times recruiters come in: each run of consecutive interviews, day by day"},
	MinPanelSpread:         {"panel-spread", "minimise the difference between the jury that holds the most interviews and the one that holds the least"},
	MaxTeamMembers:         {"team-members", "maximise the members of the teams present at the meetings with them"},
	MaxFairShare:           {"fair-share", "share the meetings out fairly: raise the share of what they asked that the worst-served candidate gets, then the next, and so on"},
	MinChanges:             {"changes", "keep the interviews of the schedule to start from where they were: minimise those moved or cancelled"},
	MinChangedAgendas:      {"changed-agendas", "minimise the people whose agenda differs from the schedule to start from: an interview moved, cancelled or added"},
	MaxRecruiterFairShare:  {"recruiter-fair-share", "share the meetings out fairly between the recruiters: raise the share of what was asked of them that the worst-served recruiter gets, then the next, and so on"},
	MinRecruiterLoad:       {"recruiter-load", "share the work out between the recruiters: minimise the time the most loaded recruiter spends in interviews, then the next, and so on"},
	MinPreferences:         {"preferences", "minimise the scores the candidates give what they get, summed: 1 is the best"},
	MinRegret:              {"regret", "share the preferences out fairly: lower the regret of the worst-served candidate, then the next, and so on"},
	MinShortfall:           {"recruiter-shortfall", "minimise the meetings missing to bring each recruiter to their minimum (min-meetings)"},
	MinRecruiterCrumbs:     {"recruiter-crumbs", "minimise the free time inside the recruiters' days in waits too short to be of use (useful-break)"},
	MinUnpreferredHours:    {"preferred-hours", "minimise the interviews at other hours than those the people there prefer (prefers), one for each of them"},
	MinUncovered:           {"uncovered", "keep somebody to stand in: minimise the interviews where no stand-in of the recruiter is there and free (stand-ins)"},
	MinBusiestDays:         {"busiest-day", "share each recruiter's interviews out between the days: minimise how many they hold on their busiest day, summed"},
	MaxEncounters:          {"encounters", "maximise the pairs of candidates who sit together at least once"},
}

// AllObjectives lists every objective.
func AllObjectives() []Objective {
	return []Objective{
		MaxPriorities, MaxUrgency, MaxCompleteCandidates, MaxGuestTime, MaxMeetings, MaxTeamMembers, MaxFairShare, MaxRecruiterFairShare, MinRecruiters,
		MinRecruiterHalfDays, MinRecruiterPlaces, MinRecruiterVisits, MinInterviews, MinRecruiterSpan, MinRecruiterBreaks, MinRecruiterIdle,
		MinRecruiterIdleSpread, MinRecruiterIdleMax, MinRecruiterCrumbs, MinRecruiterLoad, MinPanelSpread, MinCandidateWait, MinCandidateBreaks,
		MinCandidateDayEnds, MinCandidateStays, MinUnpreferredHours, MinUncovered, MinBusiestDays, MinEndTimes, MinDayEnds, MinSpan, MinChanges, MinChangedAgendas,
		MinRegret, MinPreferences, MinShortfall, MaxEncounters,
	}
}

// DefaultObjectives is the order used when Options.Objectives is nil, with
// MaxTeamMembers after it when some candidates meet a team (see
// Request.Team).
func DefaultObjectives() []Objective {
	return []Objective{
		MaxPriorities, MaxUrgency, MaxMeetings, MinRecruiters, MinRecruiterHalfDays,
		MinInterviews, MinRecruiterSpan,
	}
}

func (o Objective) valid() bool {
	_, ok := objectiveNames[o]

	return ok
}

// String returns the name of the objective, as used in configuration files.
func (o Objective) String() string {
	if n, ok := objectiveNames[o]; ok {
		return n[0]
	}

	return fmt.Sprintf("Objective(%d)", int(o))
}

// Description explains the objective.
func (o Objective) Description() string {
	return objectiveNames[o][1]
}

// ParseObjective returns the objective with the given name.
func ParseObjective(name string) (Objective, error) {
	name = strings.TrimSpace(name)

	for _, o := range AllObjectives() {
		if strings.EqualFold(o.String(), name) {
			return o, nil
		}
	}

	names := make([]string, 0, len(objectiveNames))
	for _, o := range AllObjectives() {
		names = append(names, o.String())
	}

	return 0, fmt.Errorf("planning: unknown objective %q (known: %s)", name, strings.Join(names, ", "))
}

// ParseObjectives parses a comma-separated list of objective names.
func ParseObjectives(list string) ([]Objective, error) {
	var out []Objective

	for name := range strings.SplitSeq(list, ",") {
		o, err := ParseObjective(name)
		if err != nil {
			return nil, err
		}

		out = append(out, o)
	}

	return out, nil
}

// criterion is one level of the lexicographic optimisation: an objective,
// and the level it counts: the priority for MaxPriorities, the days left for
// MaxUrgency, the share for MaxFairShare and MaxRecruiterFairShare, the rank
// of the recruiter, from 1 for the most loaded, for MinRecruiterLoad, the
// regret for MinRegret.
type criterion struct {
	obj   Objective
	level int
	share share
	// required marks the criterion the search puts before every objective
	// when some candidates are required (Candidate.Required): how many of
	// them the schedule holds. They are out of the tallies of the
	// objectives — a given is not an achievement — so no objective says
	// that a schedule holding one more of them is better; without this the
	// search could not tell, and holding one where it cost anything looked
	// like a move to take back. It is the search's own: it stands for no
	// objective and has no Score.
	required bool
	// returns marks the criterion the search puts after every objective
	// when some recruiters are guests (Request.Optional): how many times a
	// guest leaves the visits they are invited to on a day and comes back
	// to a later one. A friend who is with us at the market, away for the
	// cathedral and back for the museum is no way to spend a day out; with
	// everything else equal, the schedule that keeps her with us is the
	// better one. It decides nothing an objective decides, and has no Score
	// either.
	returns bool
	// broken marks the criterion the search puts first when some guests are
	// Recruiter.Continuous: how many times one of them comes back. The
	// insertions never make one, but this keeps every move that would
	// (re-timing a day can reorder its visits) from being kept.
	broken bool
	// called marks the criterion the search puts before those of the
	// objectives under Options.MostCalled: the candidates called back past
	// the cap.
	called bool
}

// searchCriteria returns the criteria the search compares schedules on:
// those of the objectives, after one of its own when some candidates are
// required (see criterion.required).
func searchCriteria(p *Problem, o Options) []criterion {
	crit := criteria(p, o.Objectives)

	if o.MostCalled != nil {
		crit = slices.Insert(crit, 0, criterion{called: true})
	}

	if slices.ContainsFunc(p.Candidates, func(c Candidate) bool { return c.Required }) {
		crit = slices.Insert(crit, 0, criterion{required: true})
	}

	if slices.ContainsFunc(p.Requests, func(r Request) bool { return r.Optional && r.Team == 0 }) {
		crit = append(crit, criterion{returns: true})
	}

	if slices.ContainsFunc(p.Recruiters, func(r Recruiter) bool { return r.Continuous }) {
		crit = slices.Insert(crit, 0, criterion{broken: true})
	}

	return crit
}

// criteria expands the objectives into criteria: MaxPriorities stands for
// one criterion per priority of the candidates who have requests, the
// highest first, MaxUrgency for one per number of days left, the fewest
// first, MaxFairShare for one per share a candidate may get short of all,
// the least first, MinRecruiterLoad for one per recruiter, the most
// loaded first, and MinRegret for one per regret, the highest first.
func criteria(p *Problem, objectives []Objective) []criterion {
	var out []criterion

	for _, obj := range objectives {
		var levels []int

		switch obj {
		case MaxFairShare, MaxRecruiterFairShare:
			for _, sh := range p.shareLevels(obj) {
				out = append(out, criterion{obj: obj, share: sh})
			}

			continue
		case MinRecruiterLoad:
			for rank := range p.Recruiters {
				out = append(out, criterion{obj: obj, level: rank + 1})
			}

			continue
		case MinRegret:
			for regret := p.preferences().most; regret > 0; regret-- {
				out = append(out, criterion{obj: obj, level: regret})
			}

			continue
		case MaxPriorities:
			levels = p.levels(p.priority, func(k int) int { return max(1, p.Organisations[k].Priority) })
			slices.Reverse(levels)
		case MaxUrgency:
			levels = slices.DeleteFunc(p.levels(func(c int) int { return p.Candidates[c].DaysLeft },
				func(k int) int { return p.Organisations[k].DaysLeft }), func(d int) bool { return d == 0 })
		default:
			out = append(out, criterion{obj: obj})

			continue
		}

		for _, level := range levels {
			out = append(out, criterion{obj: obj, level: level})
		}
	}

	return out
}

// own tells whether the criterion is the search's own, which stands for no
// objective.
func (cr *criterion) own() bool { return cr.required || cr.returns || cr.broken || cr.called }

// levels returns the values of level for the candidates who have requests
// of their own, and of organisation for the organisations that have
// meetings, sorted.
func (p *Problem) levels(level, organisation func(k int) int) []int {
	var out []int

	of := p.organisationOf()

	for i := range p.Requests {
		r := &p.Requests[i]

		l := level(r.Candidate)
		if r.Shared > 0 && r.Candidate >= 0 && r.Candidate < len(of) && of[r.Candidate] >= 0 {
			l = organisation(of[r.Candidate])
		}

		if !slices.Contains(out, l) {
			out = append(out, l)
		}
	}

	slices.Sort(out)

	return out
}

// score returns the score of value on cr.
func (cr criterion) score(value int) Score {
	sc := Score{Objective: cr.obj, Value: value}

	switch cr.obj {
	case MaxPriorities:
		sc.Priority = cr.level
	case MaxUrgency:
		sc.DaysLeft = cr.level
	case MaxFairShare, MaxRecruiterFairShare:
		sc.Held, sc.Asked = cr.share.held, cr.share.asked
	case MinRecruiterLoad:
		sc.Rank = cr.level
	case MinRegret:
		sc.Regret = cr.level
	default:
	}

	return sc
}

// share is a share of the meetings they asked for that a candidate gets,
// held of asked, in lowest terms: nought is 0/1.
type share struct{ held, asked int }

// shareOf returns held of asked, in lowest terms; asked is more than nought.
func shareOf(held, asked int) share {
	if held == 0 {
		return share{0, 1}
	}

	g := gcd(held, asked)

	return share{held / g, asked / g}
}

// compare orders the shares by size.
func (a share) compare(b share) int {
	return a.held*b.asked - b.held*a.asked
}

// meetingsAsked returns, for each candidate, the meetings they ask for,
// counted as MaxMeetings counts those held (see meetingsHeld): a meeting
// with a team, or a choice, is one.
func (p *Problem) meetingsAsked() []int {
	type key struct{ candidate, team, meeting, choice int }

	seen := map[key]bool{}
	out := make([]int, len(p.Candidates))

	for i := range p.Requests {
		r := &p.Requests[i]

		var k key

		switch {
		case r.Team > 0:
			k = key{r.Candidate, 1, r.Meeting, 0}
		case r.Choice > 0:
			k = key{r.Candidate, 0, r.Meeting, r.Choice}
		default:
			out[r.Candidate]++

			continue
		}

		if !seen[k] {
			seen[k] = true
			out[r.Candidate]++
		}
	}

	return out
}

// shareLevels returns the shares a candidate may get short of all, given
// the meetings each one asks for, the least first: the levels of
// MaxFairShare. A candidate who asks for three may get 0, 1/3 or 2/3; one
// who asks for two, 0 or 1/2. For MaxRecruiterFairShare, the same for the
// recruiters, given the meetings asked of each one.
func (p *Problem) shareLevels(obj Objective) []share {
	var out []share

	asked := p.meetingsAsked()
	if obj == MaxRecruiterFairShare {
		asked, _ = p.recruiterMeetings()
	}

	for _, n := range asked {
		for k := range n {
			if sh := shareOf(k, n); !slices.Contains(out, sh) {
				out = append(out, sh)
			}
		}
	}

	slices.SortFunc(out, share.compare)

	return out
}

// Maximised tells whether the objective is maximised, the more the better:
// the candidates served, the meetings, the guests' time, the members of
// the teams and the pairs who meet. The others are minimised.
func (o Objective) Maximised() bool {
	return countsCandidates(o) || o == MaxMeetings || o == MaxGuestTime || o == MaxTeamMembers || o == MaxEncounters
}

// countsCandidates tells whether obj counts complete candidates.
func countsCandidates(obj Objective) bool {
	return obj == MaxCompleteCandidates || obj == MaxPriorities || obj == MaxUrgency
}

// counts tells whether criterion cr counts the complete candidate c.
func (cr criterion) counts(p *Problem, c int) bool {
	// A required candidate is a given and not an achievement: counting them
	// among the candidates served would mix a constraint into the tally and
	// make a mandatory train look like a candidate one is glad to have seen.
	if p.Candidates[c].Required {
		return false
	}

	switch cr.obj {
	case MaxCompleteCandidates:
		return true
	case MaxPriorities:
		return p.priority(c) == cr.level
	case MaxUrgency:
		return p.Candidates[c].DaysLeft == cr.level
	default:
		return false
	}
}
