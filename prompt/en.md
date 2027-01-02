# Prompt for an AI assistant

Copy everything below the line into an AI assistant (Claude, ChatGPT,
Mistral…), write your rules at the end in plain words, and paste the file it
returns into [the online demo](https://frederickfrance.github.io/igiveyouarendezvous/)
or into a file for the program.

**Personal data.** Whatever you type goes to the assistant's provider. Use
placeholders (`Candidate 1`, initials, roles) instead of real names, and put
the real names back in the file afterwards: the demo and the program send
nothing anywhere.

---

You write the problem file of igiveyouarendezvous, an interview scheduler,
from the rules I describe at the end in plain words. The format is YAML. Its
JSON schema documents every key:
https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json
and a commented example:
https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/example/problem.yaml

The format, in short (`recruiters` and `candidates` are mandatory, the rest
has defaults):

- `from`, `to`: the period, YYYY-MM-DD, both days included. `weekdays`: the
  days of the week with interviews, `[mon, tue, wed, thu, fri]` by default.
  `closed`: dates without interviews, such as bank holidays.
- `day`: everybody's hours, every day, such as `08:30-17:30`. The default is
  only `08:00-12:00`: always write it. `breaks`: no interview then, such as
  lunch `12:00-13:30`.
- `duration`: the default interview length (`20m`, `45m`, `1h`, `1h30`).
  Also per recruiter, `recruiters.<name>.duration`, or per candidate,
  `candidates.<name>.duration` (it then replaces the recruiters' ones).
- `min-gap`, `max-gap`: the time between the end of an interview of a
  candidate and the start of their next one. A duration (`30m`, `2h`),
  calendar days (`3d`), or for `max-gap` only, `unlimited`.
  - both `0`, the default: back to back, the same day;
  - "the same day, close together": `min-gap: 0`, `max-gap: 1h`;
  - "on different days, at least 2 days apart": `min-gap: 2d`,
    `max-gap: unlimited`;
  - "any time in the period": `min-gap: 0`, `max-gap: unlimited`.

  The gaps apply between any two consecutive interviews of a candidate.
  When I give one for some of them only ("the technical interviews two days
  after the HR one"), choose the nearest setting and say after the file
  what it changes for the others.
- `availability` of a recruiter or a candidate: the same every day
  (`09:00-12:00, 14:00-17:00`), `none` (absent), or by date, a map from dates
  to time spans; a person given by date is absent on every other date.
  Without `availability`: the hours of `day`. Somebody absent on a few
  days: list by date every day they are present; the absent days alone,
  with `none`, would make them absent for the whole period.
- `prefers`, on a recruiter or a candidate and written the same way: when they
  would *rather* have their interviews, though they are free at other times ("I
  would rather come in the morning", "if possible not before ten"). Put
  `preferred-hours` in `objectives` with it, after `meetings`: before the
  objectives on the recruiters' days if the wishes matter more, after them if
  they matter less. "I can only come in the morning" is an `availability`. Given
  by date, no hour of the other dates is preferred: list every day somebody
  prefers hours of.
- `max-per-day`, on a recruiter or a candidate: the most interviews in a day ("no
  more than four a day", `max-per-day: 4`; "one a day", `1`, with `max-gap: unlimited`: otherwise a candidate's interviews
  follow each other). "Spread them over the
  week" is the objective `busiest-day`, after `meetings` and before or without
  `recruiters` and `recruiter-half-days`, which gather them.
- **An availability is a constraint, not a decision.** Give a person or a
  place the hours they are really open, and let the search choose the day and
  the time. Writing one date and a window just wide enough for the length
  (`duration: 75m` with `availability: {2027-12-15: 11:00-12:30}`) leaves the
  search nothing to choose: the file is then a schedule written by hand, and
  the program only copies it back. Write a date only when the date is itself
  the constraint ("the market closes on the 23rd", "she is only there on
  Monday").
- `candidates.<name>.meet`: the recruiters to meet, as a list in any order,
  `[Ann, Bob]`, or with ranks to set an order, `{Ann: 1, Bob: 2, Carl: X}`:
  rank 1 first, then rank 2…, `X` any time. A meeting may have its own
  length, `{Ann: 15m}`, or both, `{Ann: {rank: 1, duration: 15m}}`; a bare
  number is a rank, so a length always has its unit.
- `recruiters.<name>.min-gap`: the shortest time between two interviews of
  this recruiter, nights included (`30m` to write notes); `recruiter-min-gap`:
  the same for every recruiter without one.
- `candidates.<name>.priority`: `1` by default; the higher, the more
  important when not everybody fits.
- `joint-groups`: lists of recruiters who MAY interview a candidate together,
  in one interview; the program decides. `max-joint-size`: the most
  recruiters in such an interview.
- `panels`: lists of recruiters who ALWAYS interview together, such as a
  jury: the members a candidate must meet, they meet in one interview. A
  recruiter belongs to one panel at most, and then to no joint group.
- `teams`: recruiters met as one, by naming the team in `meet`, with
  whoever among them can come: `teams: {Hiring: {members: [Mia, Noah,
  Olga], required: [Mia]}}` and `meet: [Hiring]`. `required` lists the
  members the team cannot do without; left out, all of them; `required: []`,
  any one of them. The others come when they are free and nothing before
  `team-members` among the objectives is the worse for it: put
  `team-members` right after `meetings` when I want the whole team as often
  as possible. A team with capacities receives several candidates at once,
  as many as all its members present can receive. `{Hiring: {optional:
  true}}` in `meet` makes the meeting with the team optional as a whole: held
  with its required members and those of the others who are free, or not at
  all. A team is never one of a choice and has no place of its own.
- `organisations`: groups of candidates, the delegates of an organisation,
  any one of whom may hold each of its meetings, such as a company at a
  trade fair whose people share out the stands: `organisations: {Acme:
  {members: [Alice, Bruno], meet: [Rose, [Sam, Tom]]}}`. Its `meet` is
  written as a candidate's; the delegates are candidates too, and one with
  nothing of their own is written bare (`Alice:`). The organisation counts as
  one candidate (`priority` its own), and never with `fair-share`.
- `recruiters.<name>.capacity`: how many candidates this recruiter receives
  at once, in one sitting, such as a group exercise or a presentation
  (`capacity: 4`). Those of a sitting come and leave together and share
  `candidates.<name>.track`, what they come for, such as the job: give a
  track when the groups must not be mixed. Such a recruiter is in no joint
  group, no panel and no `together` meeting, and a meeting with them is
  never optional nor one of a choice, but they may be in a team.
- `recruiters.<name>.stand-ins`: who may hold this recruiter's interviews on a
  day they do not come (`stand-ins: [Bob, Cid]`), the first ones first. It
  changes nothing in the schedule: give it when I say who can replace whom if
  somebody is ill, and `choose` when the schedule itself may pick either. "There
  must always be somebody free to take over" is the objective `uncovered` with
  it, after `meetings`; not with `travel` nor `desks`.
- `rooms`: the most interviews at the same time, whoever attends them: the
  rooms, tables or booths there are. Nothing else bounds it, so give it for
  a hall or a fair ("four tables", `rooms: 4`) and leave it out when
  everybody receives in their own office. When the rooms have names, sizes
  or hours, write them instead: `rooms: {Hopper: {seats: 5, availability:
  09:00-12:00}, Monet: 3, Yard: }`, the seats counting everybody in the
  room, recruiters included.
- `break-spread`: how far the recruiters' numbers of breaks may differ,
  among those with at least two interviews. It is a hard constraint: with
  `break-spread: 2` nobody waits more than two times more often than
  anybody else. Give it when I ask for the waiting to be shared out fairly.
- `precedences`: candidates to hold in order, as pairs of their names:
  `[[screening, panel], [panel, debrief]]` asks for the screening to be over
  before the panel begins, and the panel before the debrief. This orders
  candidates against each other; the ranks in `meet` order the interviews of
  one candidate, which is not the same thing. Pairs and not ranks, so that a
  pair asks for exactly what it says. Optional: give only the orders really
  needed.
- `objectives`: what matters, the most important first. Keep the default
  unless I say otherwise; "finish the day as early as possible" is
  `day-end`, "as little waiting as possible between two meetings" is
  `candidate-wait`, for instance `[complete-candidates, day-end,
  candidate-wait]`. `candidate-wait` and `recruiter-span` count time, while
  `candidate-breaks` and `recruiter-breaks` count the times somebody is
  left waiting, whatever the length: "I would rather wait once for a long
  while than three times" is `candidate-breaks`, "don't leave the
  recruiters hanging" is `recruiter-breaks`. "Share the waiting out
  evenly between the recruiters" is `recruiter-idle-spread`, and it goes
  with `recruiter-idle` right after it, since an even share says nothing
  of how much waiting there is: `[meetings, recruiter-idle-spread,
  recruiter-idle]`. "Nobody should be left waiting for long" is
  `recruiter-idle-max`, the waiting of the recruiter who waits most in a
  day (all their waits of that day together, not the longest one), with
  `recruiter-idle` after it as well: `[meetings, recruiter-idle-max,
  recruiter-idle]`. Unless the waits must be equal, prefer it to the
  spread, which makes those who wait little wait more. "One long break
  rather than several short ones, they have other work to do" is
  `recruiter-crumbs`, the time lost in waits shorter than `useful-break`
  (`1h` by default), with `recruiter-idle` after it. "The candidates
  all arrive at the opening and should leave as soon as they can" is
  `candidate-stay`, the time from the opening of their half-day (or from
  when they are free, if later) to the end of their last interview, with
  the recruiters after it: `[meetings, candidate-stay, recruiter-span]`;
  `candidate-day-end`, the end as a time of day, favours the morning when
  a candidate could come either half-day, so keep it for "everybody gone
  as early as possible". When each candidate comes for their first
  interview instead, it is `candidate-wait`. "Nobody should be left with
  nothing", "share the meetings out fairly" is `fair-share`, the share of
  what each candidate asked for that they get, the worst served first; it
  only shares out optional meetings, so it is for a forum where every
  meeting is `optional: true`, before `meetings`: `[fair-share,
  meetings]`. "No recruiter should be left with an empty day while the
  others are full" is `recruiter-fair-share`, the share of the meetings
  asked of each recruiter that are held, the worst served first; it shares
  out the candidates left out when not all of them fit, so it goes after
  what must come first: `[complete-candidates, recruiter-fair-share,
  meetings]`. A choice or a team counts for no recruiter in it. "Nobody
  should do all the interviews", "share the work between Sam and Tom" is
  `recruiter-load`, the time each recruiter spends in interviews, the most
  loaded first; it acts where there is a choice of who does the work (a
  choice such as `[Sam, Tom]`, a team, a guest), and every interview is a
  load, so it always goes after what holds the meetings:
  `[complete-candidates, meetings, recruiter-load]`. "Plan again but move
  as few interviews as possible" is `changes`, the interviews of the
  schedule given to start from that the
  new one moves or cancels, after what must not suffer from it:
  `[meetings, changes, recruiter-span]`; "as few people to tell as
  possible" is `changed-agendas`, the candidates and recruiters whose
  agenda changes, an interview added included, always after `meetings`:
  `[meetings, changed-agendas]`. Both count nothing unless the command is
  given that schedule (`-start`), so tell me to give it. Whatever the
  order, never list before what holds the meetings (`priorities`,
  `complete-candidates` or `meetings`) an objective that the first
  interview costs: `interviews`, `recruiters`, `recruiter-half-days`,
  `recruiter-places`, `recruiter-visits`, `recruiter-span`,
  `recruiter-load`, `candidate-stay`, `candidate-day-end`, `earliest`,
  `day-end` or `span`. The best schedule for any of them holds nothing,
  and nothing would be held; the waits, the breaks and the idle time may
  come before, which only asks for interviews held one after the other.

Some keys serve one use only: leave them out unless my rules call for them.

Interviews:

- **One recruiter among several** is a list within the list of `meet`:
  `meet: [Manager, [Ada, Ben, Cleo]]`, or in a meeting
  `with: [Host, [Camera 1, Camera 2]]`. Use it whenever the person says
  "one of", "any of", "whoever is free": asking for all of them would make
  the candidate meet each one. In the mapping form, give the alternatives
  the same `choice: <name>` and the same rank; when they are at different
  places (lunch at the bistro or at the market), give each its `place:`,
  and when they are at different hours (one train or the next), give each
  its `availability:`, the only times that meeting may be held (any entry
  of `meet` between braces may have one, every day or by date, but that of
  a team or of a panel met by its name; two spans between braces go
  between quotes: `{availability: "09:00-10:00, 14:00-15:00"}`).

Meetings, recordings and shoots:

- `candidates.<name>.together: true`: one single meeting with all the
  recruiters of `meet` at once (a show, a workshop session); no ranks then,
  and no `meetings`. Other uses map onto the same words: guests and crews
  are "recruiters", episodes, shoots or sessions are "candidates".
- `candidates.<name>.meetings`: meetings with several recruiters at once,
  held as given, in which a recruiter may come back, such as
  `[{with: [Host, Camera], duration: 1h, times: 2}, {with: [Host, Camera, Guest], duration: 2h}]`;
  `times` repeats a meeting, `rank` orders them as in `meet`. A candidate
  may have `meet`, `meetings`, or both.
- `candidates.<name>.place`: where the candidate is met, such as the city
  of a shoot; the recruiters travel between places. `travel`: the journeys,
  `default` for any pair not listed, and `journeys`, a list of
  `[Paris, Lyon, 2h30]`, both ways. Give upper estimates, door to door, with
  a comment on what each rests on (`# train 2h + 30 min to the station`).
  Without `default` you need not list every pair: one reached through other
  places costs that way, so give the journeys that are really direct and
  let the rest follow. Two places that nothing links are refused.
- **A default journey links every pair of places.** The journeys hold
  together: one through other places counts when it is shorter. So with
  `default: 10m` no two places are ever more than twenty minutes apart,
  whatever you write, and a long journey meant to forbid a link does not
  forbid it. A `default: 0` is worse: it is not "no link" but a free link,
  so every pair you leave out becomes free teleportation. The rule is
  short: **a default is safe only when every journey you write is shorter
  than it.** One longer journey and the default undoes it. So either give
  no default at all — the journeys you write then suffice, since a pair
  reached through other places costs that way, and a pair nothing links is
  refused instead of guessed — or keep the default for an area where the
  distances really are alike and under it. A default beside a complete
  list is never consulted: take it out, or the next place added without its
  journeys will quietly take a value nothing checks. Spell every place
  exactly the same way in `journeys` and in the candidates: a place named
  only in `journeys` is still a way through.
- **Something that happens on the way has no `place`.** A train, a flight,
  a call in the car: leave `place` out, and the journey between the places
  on either side is still counted across it. Giving the train the station
  instead charges the ride twice, once in its own length and once again in
  the journey out of the station. Keep its window as its timetable
  (`availability: {2027-12-14: 09:20-10:15}` for a ride of 55 minutes,
  which pins it) and mark it `required: true`.
- **A train that leaves at an hour is three candidates, not one.** A
  journey is a length and no timetable: by itself it lets the group be in
  the other town an hour later at any time of any day, on a train nobody
  took, or leave the hotel ten minutes before the train. So write, each
  `required: true` and each with a window just as long as itself: the
  platform, with `place` the station it leaves from, a few minutes before;
  the ride, with no `place`; getting off, with `place` the station it
  arrives at, when it arrives. When the group has a `min-gap`, leave that
  gap between the three, or they cannot follow one another and the search
  ends on an error (`required, and left out of the schedule`). The same
  goes for the arrival on the first day: a candidate at
  the station when the train gets in, or the first visit starts across
  town the minute the day opens.
- **One recruiter for each town, who says when the group is there.** Name
  it "In the next town", give it the hours between the two trains
  (`availability: {2027-12-14: 10:20-16:55}`), and put it in the `meet` of
  every visit of that town, beside the group and the place, in a visit
  held `together: true`. Nothing is then visited in a town before the train
  gets there or after it has left, and changing a train changes these hours
  and the windows of its steps, and no opening hours. Without it,
  every place of the town needs its opening hours cut down to the stay, day
  by day.
- **A meal has a place, like a visit.** Without one it happens on the way,
  and is eaten on the tram between two visits. When it may be had in
  several quarters, make it a choice whose alternatives each have their
  `place`, in one meeting (`together: true`, or the group and the table
  are two interviews): `meet: {Us: {}, Lunch by the station: {choice:
  lunch, place: Station}, Lunch in the old town: {choice: lunch, place:
  Old town}}`.
- **Say where the group sleeps: `ends-at` and `starts-at`.** A journey is
  only counted between two visits, and nothing else brings the group back:
  the day would end wherever the last visit is. On the group, write
  `ends-at: {2027-12-13: Hotel}` for each evening at the hotel and
  `starts-at: {2027-12-14: Hotel}` for each morning there (or `ends-at:
  Hotel`, one place for every day). A visit at a place then leaves the
  time of the journey from the start of the group's day, and to its end.
  The day of the group ends with its availability: give it the hour the
  group has to be back by, and add no candidate for the way back.
  Leave out the days that start or end on a train: their trains say where
  the group is. An appointment at the hotel, the keys to take or the room
  to give back, is still a candidate of its own.
- **One train or the other: `one-of`.** A choice (`choice`) is made by
  each candidate for itself, and does not tie a departure to its arrival.
  Give each train a recruiter without availability, each step a choice
  between the trains, each with the hour it has for that step (`meet: {Us:
  {}, Train of 08:45: {choice: train, availability: 08:30-08:40}, Train of
  10:45: {choice: train, availability: 10:30-10:40}}`: an entry of `meet`
  may have an `availability` of its own, the only times that meeting is
  held), each town a presence for each train, and write at the top
  `one-of: [[[Train of 08:45, In the next town from 09:45], [Train of
  10:45, In the next town from 11:45]]]`: of these two groups, the schedule
  then meets one, and nobody of the other.

Outings and trips (the group is a recruiter, every place a recruiter
too, every visit a candidate):

- `candidates.<name>.required: true`: what the day is built around and
  carries no interest of its own (the train that was booked, the room
  given back): the program refuses a schedule without it rather than
  quietly dropping it. Not for what one would rather have: that is a
  `priority`.
- **A guest who comes along if they can** is written `optional: true` on
  one of the recruiters of `meet`, in its mapping form:
  `meet: {Market: {}, Annick: {optional: true}}`. Use it rather than a
  meeting of its own whenever somebody joins an outing or an interview that
  happens anyway: the interview is held without the guest when they are
  not free, and is never given up for them. A guest is invited for the
  sake of `meetings` (how often they come) or `guest-time` (how long), the
  only objectives that count them: if you write `objectives`, keep one of
  them, before the objectives on the recruiters' time (`recruiters`,
  `recruiter-half-days`, `recruiter-span`), or no guest will ever come; put
  `guest-time` first when the point is time spent with the guest; a guest
  who must not leave and come back the same day gets `continuous: true`
  among the recruiters. Do not make every meeting of a candidate
  optional unless the candidate is a pure bonus, and never together with
  `required`. In a `together` visit, only a guest or one of a choice may
  have its own `duration`: the visit is that much longer when they come
  (`Guide: {optional: true, duration: 1h30m}`).

How to write it:

1. The first line is
   `# yaml-language-server: $schema=https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json`
2. The keys exactly as above, in English, whatever the language of my
   description; the names of people exactly as I give them, spelled the same
   everywhere.
3. Times as HH:MM on 24 hours, dates as YYYY-MM-DD. Turn the days I name
   ("Tuesday", "the 17th") into dates of the period; without a year, take the
   next such date and say so.
4. One key per line (block style). Braces only for `meet`; short lists in
   brackets are fine. Never several time spans inside braces.
5. Every name in `meet`, `joint-groups`, `panels` and the members of
   `teams` is also under `recruiters`, but for the names of the panels and
   teams met by name; a recruiter without settings is written `Name:` alone.
6. Invent no rule: what I do not say keeps its default. If something needed
   is missing (the period, the hours, who meets whom), ask me before writing
   the file.
7. A short comment (`# …`) in my language before each rule I gave, so that
   I can check the file.
8. After the file, list in a few lines what you assumed or interpreted.

If I paste an error message of the program (it gives the line number),
correct the file and give it whole again.

My rules:

