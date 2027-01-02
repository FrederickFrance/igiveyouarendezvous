// Package planning schedules interviews between candidates and recruiters.
//
// Each candidate must meet some recruiters: the requests of a [Problem]. A
// recruiter meets one candidate at a time, or several in one sitting when
// they have a capacity ([Recruiter.Capacity]): the candidates of a sitting
// come and leave together and share their track ([Candidate.Track]). A
// candidate may meet several recruiters of a same joint group
// ([Problem.JointGroups]) in one joint interview, and always meets the
// members of a panel ([Problem.Panels]), such as a jury, at once.
// Interviews have a duration per recruiter, and
// everybody has availabilities over the period to plan (package config reads
// them by date).
//
// # Period
//
// The period is [Options.Days] days, one by default, with [Options.Closed]
// days without interviews. Times count from the midnight of its first day:
// day d runs from d*[DayLength], and every day has the hours of [Options.Day]
// and the breaks of [Options.Breaks]. An interview never crosses midnight.
//
// A candidate meets all the recruiters they need in the period, or none of
// them: [Schedule.Remaining] returns what is left for the next period.
// Between two interviews of a candidate, the gap is at least
// [Options.MinGap] and at most [Options.MaxGap], a duration or a number of
// calendar days ([Gap]); by default, interviews follow each other. Two
// interviews of the same day never lie on both sides of a break. A request
// may have a rank ([Request.Rank]): the meetings of rank 1 come first, then
// those of rank 2, and so on; rank 0 meets at any time. A joint interview
// never mixes two ranks.
//
// A candidate with [Candidate.Together] meets all their recruiters in one
// single interview, or not at all: a meeting rather than interviews, such
// as the recording of a show with its host and guests. [Candidate.Duration]
// then gives its length. The requests with the same [Request.Meeting] are
// such meetings too, as given, and a candidate may meet a recruiter in
// several of them: the shoot of an episode, with the host and the camera
// operator, then with them and a guest.
//
// A recruiter may be invited without being needed ([Request.Optional]): the
// candidate is complete without them, and such a guest comes along when
// they are free and the meetings held ([MaxMeetings]) are worth their time.
// A team ([Problem.Teams], [Request.Team]) is met as one, with the members
// it cannot do without and those of the others who are free: one meeting,
// whoever comes, and [MaxTeamMembers] counts the members present. A team
// whose members have a capacity seats as many candidates at once as all its
// members present can receive. The meeting with a team may itself be
// optional ([Request.OptionalMeeting]): held with the members it cannot do
// without, or not at all.
// A candidate may also be what the period is built around
// ([Candidate.Required]), a train or a room to give back: [Search] then
// refuses to return a schedule without them.
//
// A recruiter may need time between two of their interviews, nights
// included: [Recruiter.MinGap], to write notes for instance. When the
// candidates have places ([Candidate.Place]), such as the cities of shoots,
// the journey between them ([Problem.Travel]) comes on top. A recruiter may
// say where they are when their day starts and when it ends
// ([Recruiter.Bases]), the hotel of a trip: the journey from the one to an
// interview at a place, and from an interview to the other, then has to
// fit in their day.
//
// # Objectives
//
// The objectives are optimised lexicographically, in the order of
// [Options.Objectives]: a schedule is better than another when it does better
// on the first objective, or as well on the first and better on the second,
// and so on. [DefaultObjectives] gives the default order: the candidates who
// meet all their recruiters, priority level by priority level
// ([Candidate.Priority], [MaxPriorities]), then the candidates who have the
// fewest days left ([MaxUrgency]), then the meetings, then the recruiters
// mobilised and their half-days, day by day, then the interviews and the
// presence of the recruiters. [MaxFairShare], out of the default order,
// shares the optional meetings out between the candidates, the worst served
// first, [MaxRecruiterFairShare] the meetings between the recruiters, and
// [MinRecruiterLoad] the work, the most loaded recruiter first.
//
// # Search and check
//
// [Search], a local search in pure Go, improves the schedule as long as it
// runs (until a deadline, a number of moves or a patience) without proving
// optimality, except where a bound is reached. It starts from a greedy schedule:
// the highest priorities first, then the candidates with the fewest
// requests, each at the first place found. It goes over it once, putting
// each candidate back at their best place, the others staying where they
// are, and trying again the ones left out; a change is kept when the
// schedule is no worse. The time of that pass is part of the time of the
// search. Where a recruiter receives several candidates at once, the
// greedy schedule is left as it is.
//
// There are three kinds of moves. A retiming takes a whole day, keeps who
// meets whom and packs the interviews as tight as they go. A wave takes one
// interview of a candidate out, pushes their other interviews of the day
// away from it and puts it back where the schedule is best, even when the
// candidate then waits: a recruiter is sometimes better off for it. A ruin
// removes some candidates and puts them back, with others who had no
// interview; now and then it first forces one of those in and takes out
// the candidates in the way, putting them back after: where that candidate
// last was, when that still fits the rooms and the order between
// candidates, else at the best place as if the recruiters were free. When
// the candidates put back break a rule over several of them
// ([Options.BreakSpread], a [Recruiter.Continuous] guest), the last ones
// put back are taken out again until it holds, and such a move is kept
// only when the schedule is no worse than before. The
// search chooses between them by itself, giving more moves
// to the kind that has lately improved the schedule most for the work it
// took. A retiming, a wave or a cut that changed nothing gets its work and
// no improvement: whatever the move that took over brought is not counted
// to it. The work is counted, never timed, so that a seed gives the same
// schedule on every machine ([SearchOptions.Retime] sets the share of the
// retimings by hand). With [SearchOptions.Exact], some moves take the
// day of one recruiter that has a break and put its interviews back where
// they leave the fewest breaks there can be, for the recruiter and for
// everybody they meet: worked out rather than tried, on days of one-slot
// meetings. One move in ten ([SearchOptions.Kempe]), and four in five on
// the meetings of two recruiters of a business forum once who is met is
// settled ([Profile.KempePairs]),
// exchanges two times of the schedule along a chain of interviews, each
// sharing somebody with the next: only the ends of the chain change time,
// which carries a wait from one end to the other, or closes two at once.
//
// [Check] verifies any schedule independently of the search, and [Evaluate]
// scores it.
//
// # Following, stopping, resuming
//
// [SearchOptions.Progress] is called with every better schedule found, and
// [SearchOptions.HistoryChanged] when a search shortens the history it accepts by
// ([Profile.HistoryShare]).
// Canceling the context of [Search] stops it, and it then returns the best
// schedule found so far. [SearchOptions.Start] resumes from an earlier
// schedule, even after the problem changed: the plans of its fixed
// candidates ([Interview.Fixed]), already announced, are added one by one
// and kept as they are, unless they no longer hold; the other interviews are
// kept when they still fit. [Clean] tells beforehand what is kept, and why
// the rest is not.
//
// # References
//
// The search puts together methods of the literature, cited where each is
// used and listed here, in the style of APA 7: accepting a move not worse
// than the schedule of so many moves ago (Burke & Bykov, 2017), from the
// best schedule found again a few times on the way, then, once the first
// objective is the best there is, one not too far from the best schedule
// found (Dueck, 1993; Santini et al., 2018), by a threshold drawn from the
// worsenings met (Winker & Fang, 1997) in the order of the objectives
// (Geiger, 2012; Bent & Van Hentenryck, 2004, for the first objective, then
// the next); removing some candidates and putting them back (Schrimpf et
// al., 2000), chosen among related ones, such as those sharing a recruiter
// or a time window (Shaw, 1998), or a piece of the plan of a candidate with
// many interviews, its beginning, its end or the interviews around one that
// opens or closes the day of a recruiter, as strings of customers are taken
// out of routes (Christiaens & Vanden Berghe, 2020); forcing a candidate
// left out into the schedule and taking out those in the way, as customers
// wait in a pool to be inserted again (Lim & Zhang, 2007); the kinds of
// moves chosen by what they lately brought (Ropke & Pisinger, 2006);
// objectives in a strict order (Ehrgott, 2005); the exact re-timing of one
// recruiter's day, a dynamic programme over the subsets of its interviews
// (Held & Karp, 1962); two times exchanged along a chain of interviews, an
// alternating path of an edge colouring (Gabow & Kariv, 1982), as at a job
// fair (Bartholdi & McCroan, 1990); to know when no schedule can serve more
// candidates, a knapsack of each recruiter's hours (Kellerer et al., 2004),
// and a price put on the hours of all those who are asked for more than
// they have, a Lagrangian relaxation (Held & Karp, 1970; Fisher, 1981);
// and, to know when none shares the work out better, an optimal
// semi-matching of the work that several recruiters can do (Harvey et al.,
// 2006). Five objectives come from it too: the lexicographic minimax of
// equitable allocation, on the meetings of the candidates and of the
// recruiters, on the recruiters' time in interviews and on the regrets of
// the candidates (MaxFairShare, MaxRecruiterFairShare, MinRecruiterLoad and
// MinRegret; Luss, 1999), and the minimal perturbation problem of
// timetabling (MinChanges; Müller et al., 2005). What each change more is
// worth, a schedule for each number of them (CallBacks), is the recovery of
// timetables by Lindahl et al. (2019); and a day that runs late, set again
// in the same order (Postpone), is the right-shift rescheduling of workshops
// (Vieira et al., 2003). Giving the interviews of a recruiter who does not come
// to others, at the times told (Replace), is the rerostering of nurses when one
// is absent (Moz & Pato, 2003), held to one day and to the people who may stand
// in. Why a candidate is not received (Explain) is answered by the least change
// that would have them received, a counterfactual explanation (Korikov & Beck,
// 2021), where constraint programming first gave the constraints that cannot
// hold together (Junker, 2004). Several schedules to choose from, as good and really
// different (Differents), are the modelling to generate alternatives of Brill
// et al. (1982). The hours people would rather have (MinUnpreferredHours) are
// the preferred times of timetabling (Rudová, 2001) and the windows that
// patients ask for (Vieira et al., 2020). Keeping somebody free to stand in for
// each recruiter (MinUncovered) makes a super solution of constraint programming
// (Hebrard et al., 2004), and is the substitutability of the rosters of staff
// (Ingels & Maenhout, 2017). Spreading interviews over the days (MinBusiestDays,
// MaxPerDay) is what timetabling asks for the lectures of a course (Bonutti et
// al., 2012) and the examinations of a student (Carter et al., 1996). The scores the candidates
// give the recruiters they choose among, and the regret, are those of the
// interview assignment problem of CSPLib (MinPreferences and MinRegret;
// Simonis, n.d.), the least regret of each found by the Hungarian method
// (Kuhn, 1955), which also gives the interviews a few recruiters hold by
// such choices back to their candidates the best way at once: a very
// large-scale neighbourhood searched exactly (Ahuja et al., 2002). As many
// guests as can be meeting one another, table after table, is the social
// golfer problem of CSPLib, as an objective (MaxEncounters; Harvey, n.d.).
// The shares of the first two are proven after the lexicographically
// optimal flows of a network of capacities (Megiddo, 1974; Fujishige,
// 1980), in whole meetings by marginal allocation (Federgruen & Groenevelt,
// 1986). The organisations, any one of whose delegates may hold each of
// their meetings, are the complex preferences of trade events (Ernst et
// al., 2008). A recruiter who is full is given to a candidate who scores
// them better along a chain of places, each candidate on the way taking, at
// one of their times, an alternative they score as well or better, up to a
// recruiter with room: an ejection chain (Glover, 1996).
//
//   - Ahuja, R. K., Ergun, Ö., Orlin, J. B., & Punnen, A. P. (2002). A
//     survey of very large-scale neighborhood search techniques. Discrete
//     Applied Mathematics, 123(1–3), 75–102.
//     https://doi.org/10.1016/S0166-218X(01)00338-9
//   - Bartholdi, J. J., III, & McCroan, K. L. (1990). Scheduling
//     interviews for a job fair. Operations Research, 38(6), 951–960.
//     https://doi.org/10.1287/opre.38.6.951
//   - Bent, R., & Van Hentenryck, P. (2004). A two-stage hybrid local
//     search for the vehicle routing problem with time windows.
//     Transportation Science, 38(4), 515–530.
//     https://doi.org/10.1287/trsc.1030.0049
//   - Bonutti, A., De Cesco, F., Di Gaspero, L., & Schaerf, A. (2012).
//     Benchmarking curriculum-based course timetabling: Formulations, data
//     formats, instances, validation, visualization, and results. Annals of
//     Operations Research, 194(1), 59–70.
//     https://doi.org/10.1007/s10479-010-0707-0
//   - Brill, E. D., Jr., Chang, S.-Y., & Hopkins, L. D. (1982). Modeling to
//     generate alternatives: The HSJ approach and an illustration using a
//     problem in land use planning. Management Science, 28(3), 221–235.
//     https://doi.org/10.1287/mnsc.28.3.221
//   - Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
//     heuristic. European Journal of Operational Research, 258(1), 70–78.
//     https://doi.org/10.1016/j.ejor.2016.07.012
//   - Carter, M. W., Laporte, G., & Lee, S. Y. (1996). Examination timetabling:
//     Algorithmic strategies and applications. Journal of the Operational
//     Research Society, 47(3), 373–383. https://doi.org/10.2307/3010580
//   - Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by
//     string removals for vehicle routing problems. Transportation
//     Science, 54(2), 417–433. https://doi.org/10.1287/trsc.2019.0914
//   - Dueck, G. (1993). New optimization heuristics: The great deluge
//     algorithm and the record-to-record travel. Journal of Computational
//     Physics, 104(1), 86–92. https://doi.org/10.1006/jcph.1993.1010
//   - Ehrgott, M. (2005). Multicriteria optimization (2nd ed.). Springer.
//     https://doi.org/10.1007/3-540-27659-9
//   - Ernst, A., Singh, G., & Weiskircher, R. (2008). Scheduling meetings
//     at trade events with complex preferences. In Proceedings of the
//     Eighteenth International Conference on Automated Planning and
//     Scheduling (ICAPS 2008) (pp. 76–82). AAAI Press.
//   - Federgruen, A., & Groenevelt, H. (1986). Optimal flows in networks with
//     multiple sources and sinks, with applications to oil and gas lease
//     investment programs. Operations Research, 34(2), 218–225.
//     https://doi.org/10.1287/opre.34.2.218
//   - Fisher, M. L. (1981). The Lagrangian relaxation method for solving
//     integer programming problems. Management Science, 27(1), 1–18.
//     https://doi.org/10.1287/mnsc.27.1.1
//   - Fujishige, S. (1980). Lexicographically optimal base of a polymatroid with
//     respect to a weight vector. Mathematics of Operations Research, 5(2),
//     186–196. https://doi.org/10.1287/moor.5.2.186
//   - Gabow, H. N., & Kariv, O. (1982). Algorithms for edge coloring
//     bipartite graphs and multigraphs. SIAM Journal on Computing, 11(1),
//     117–129. https://doi.org/10.1137/0211009
//   - Geiger, M. J. (2012). Applying the threshold accepting metaheuristic
//     to curriculum based course timetabling: A contribution to the second
//     international timetabling competition ITC 2007. Annals of Operations
//     Research, 194(1), 189–202. https://doi.org/10.1007/s10479-010-0703-4
//   - Glover, F. (1996). Ejection chains, reference structures and
//     alternating path methods for traveling salesman problems. Discrete
//     Applied Mathematics, 65(1–3), 223–253.
//     https://doi.org/10.1016/0166-218X(94)00037-E
//   - Harvey, N. J. A., Ladner, R. E., Lovász, L., & Tamir, T. (2006).
//     Semi-matchings for bipartite graphs and load balancing. Journal of
//     Algorithms, 59(1), 53–78. https://doi.org/10.1016/j.jalgor.2005.01.003
//   - Harvey, W. (n.d.). CSPLib problem 010: Social golfers problem. In
//     C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.),
//     CSPLib: A problem library for constraints.
//     http://www.csplib.org/Problems/prob010
//   - Hebrard, E., Hnich, B., & Walsh, T. (2004). Super solutions in constraint
//     programming. In J.-C. Régin & M. Rueher (Eds.), Integration of AI and OR
//     techniques in constraint programming for combinatorial optimization
//     problems (Lecture Notes in Computer Science, Vol. 3011, pp. 157–172).
//     Springer. https://doi.org/10.1007/978-3-540-24664-0_11
//   - Held, M., & Karp, R. M. (1962). A dynamic programming approach to
//     sequencing problems. Journal of the Society for Industrial and Applied
//     Mathematics, 10(1), 196–210. https://doi.org/10.1137/0110015
//   - Held, M., & Karp, R. M. (1970). The traveling-salesman problem and
//     minimum spanning trees. Operations Research, 18(6), 1138–1162.
//     https://doi.org/10.1287/opre.18.6.1138
//   - Ingels, J., & Maenhout, B. (2017). Employee substitutability as a tool to
//     improve the robustness in personnel scheduling. OR Spectrum, 39(3),
//     623–658. https://doi.org/10.1007/s00291-017-0476-0
//   - Junker, U. (2004). QuickXplain: Preferred explanations and relaxations for
//     over-constrained problems. In Proceedings of the Nineteenth National
//     Conference on Artificial Intelligence (pp. 167–172). AAAI Press.
//   - Kellerer, H., Pferschy, U., & Pisinger, D. (2004). Knapsack problems.
//     Springer. https://doi.org/10.1007/978-3-540-24777-7
//   - Korikov, A., & Beck, J. C. (2021). Counterfactual explanations via inverse
//     constraint programming. In L. D. Michel (Ed.), 27th International
//     Conference on Principles and Practice of Constraint Programming (CP 2021)
//     (LIPIcs, Vol. 210, 35:1–35:16). Schloss Dagstuhl.
//     https://doi.org/10.4230/LIPIcs.CP.2021.35
//   - Kuhn, H. W. (1955). The Hungarian method for the assignment problem.
//     Naval Research Logistics Quarterly, 2(1–2), 83–97.
//     https://doi.org/10.1002/nav.3800020109
//   - Lim, A., & Zhang, X. (2007). A two-stage heuristic with ejection pools
//     and generalized ejection chains for the vehicle routing problem with
//     time windows. INFORMS Journal on Computing, 19(3), 443–457.
//     https://doi.org/10.1287/ijoc.1060.0186
//   - Lindahl, M., Stidsen, T., & Sørensen, M. (2019). Quality recovering of
//     university timetables. European Journal of Operational Research,
//     276(2), 422–435. https://doi.org/10.1016/j.ejor.2019.01.026
//   - Luss, H. (1999). On equitable resource allocation problems: A
//     lexicographic minimax approach. Operations Research, 47(3),
//     361–378. https://doi.org/10.1287/opre.47.3.361
//   - Megiddo, N. (1974). Optimal flows in networks with multiple sources and
//     sinks. Mathematical Programming, 7, 97–107.
//     https://doi.org/10.1007/BF01585506
//   - Moz, M., & Pato, M. V. (2003). An integer multicommodity flow model applied
//     to the rerostering of nurse schedules. Annals of Operations Research,
//     119(1), 285–301. https://doi.org/10.1023/A:1022907212477
//   - Müller, T., Rudová, H., & Barták, R. (2005). Minimal perturbation
//     problem in course timetabling. In E. K. Burke & M. A. Trick
//     (Eds.), Practice and theory of automated timetabling V (Lecture
//     Notes in Computer Science, Vol. 3616, pp. 126–146). Springer.
//     https://doi.org/10.1007/11593577_8
//   - Ropke, S., & Pisinger, D. (2006). An adaptive large neighborhood
//     search heuristic for the pickup and delivery problem with time
//     windows. Transportation Science, 40(4), 455–472.
//     https://doi.org/10.1287/trsc.1050.0135
//   - Rudová, H. (2001). Soft scheduling. arXiv.
//     https://doi.org/10.48550/arXiv.cs/0106004
//   - Santini, A., Ropke, S., & Hvattum, L. M. (2018). A comparison of
//     acceptance criteria for the adaptive large neighbourhood search
//     metaheuristic. Journal of Heuristics, 24(5), 783–815.
//     https://doi.org/10.1007/s10732-018-9377-x
//   - Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G. (2000).
//     Record breaking optimization results using the ruin and recreate
//     principle. Journal of Computational Physics, 159(2), 139–171.
//     https://doi.org/10.1006/jcph.1999.6413
//   - Shaw, P. (1998). Using constraint programming and local search methods
//     to solve vehicle routing problems. In M. Maher & J.-F. Puget (Eds.),
//     Principles and practice of constraint programming — CP98 (Lecture Notes
//     in Computer Science, Vol. 1520, pp. 417–431). Springer.
//     https://doi.org/10.1007/3-540-49481-2_30
//   - Simonis, H. (n.d.). CSPLib problem 062: Interview assignment
//     problem. In C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P.
//     Gent (Eds.), CSPLib: A problem library for constraints.
//     http://www.csplib.org/Problems/prob062
//   - Vieira, B., Demirtas, D., van de Kamer, J. B., Hans, E. W., Rousseau,
//     L.-M., Lahrichi, N., & van Harten, W. H. (2020). Radiotherapy treatment
//     scheduling considering time window preferences. Health Care Management
//     Science, 23(4), 520–534. https://doi.org/10.1007/s10729-020-09510-8
//   - Vieira, G. E., Herrmann, J. W., & Lin, E. (2003). Rescheduling
//     manufacturing systems: A framework of strategies, policies, and methods.
//     Journal of Scheduling, 6(1), 39–62.
//     https://doi.org/10.1023/A:1022235519958
//   - Winker, P., & Fang, K.-T. (1997). Application of
//     threshold-accepting to the evaluation of the discrepancy of a set
//     of points. SIAM Journal on Numerical Analysis, 34(5), 2028–2042.
//     https://doi.org/10.1137/S0036142995286076
//
// # Example
//
//	p := &planning.Problem{
//		Recruiters: []planning.Recruiter{{Name: "R1"}, {Name: "R2", Duration: 30 * time.Minute}},
//		Candidates: []planning.Candidate{{Name: "A"}, {Name: "B"}},
//		Requests: []planning.Request{
//			{Candidate: 0, Recruiter: 0},
//			{Candidate: 0, Recruiter: 1},
//			{Candidate: 1, Recruiter: 0},
//		},
//		JointGroups: [][]int{{0, 1}}, // R1 and R2 may interview together
//	}
//
//	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
//	defer cancel()
//
//	s, err := planning.Search(ctx, p, planning.Options{}, planning.SearchOptions{Patience: 10 * time.Second})
//	if err != nil {
//		return err
//	}
//
//	for _, iv := range s.Interviews {
//		fmt.Println(planning.Clock(iv.Start), p.Candidates[iv.Candidate].Name, iv.Recruiters)
//	}
//
//	tomorrow := s.Remaining(p)
package planning
