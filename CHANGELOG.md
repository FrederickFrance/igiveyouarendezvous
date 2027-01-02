# Changelog

The notable changes of each version, the latest first. The release workflow
publishes the section of a version as the notes of its GitHub release: add
it before pushing the tag. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the versions
[semantic versioning](https://semver.org/) (before 1.0.0, a minor version
may break the files).

## [0.97.0] - 2027-01-02 "Scheherazade" 🌙

One tale a night, and not a thousand and one on the first. A schedule of several
days no longer packs them all into the Monday.

### Added

- **`max-per-day: 3`**, on a recruiter or a candidate: the most interviews they
  have in a day, a sitting being one. A rule.
- **The objective `busiest-day`**: each recruiter's interviews shared out between
  the days, by lowering how many they hold on their busiest one.
- `-why` tells when somebody would be received if only one more a day were held,
  and the stand-ins (`-away`, `uncovered`) keep to their `max-per-day`.
- `-check` tells when `max-per-day` leaves somebody no place: too few days, or a
  `max-gap` that keeps all their interviews on one.

For the library: `Recruiter.MaxPerDay`, `Candidate.MaxPerDay`, `MinBusiestDays`,
`MorePerDay`.

## [0.96.0] - 2027-01-02 "Kevin McCallister" 🏠

His family left without him. Your candidates will not be left alone: somebody
stays free to receive them, should their recruiter not come.

### Added

- **The objective `uncovered`**: the fewest interviews that depend on one person.
  An interview is covered when one of the recruiter's `stand-ins` is there and has
  no interview then, to take it over on the day (`-away`).
- **The schedule names the others**: the interviews where nobody could stand in,
  and the recruiters who have no `stand-ins`.
- `-check` says so when the objective is there and nobody has `stand-ins`.

For the library: `MinUncovered`, `Problem.Uncovered`, `Problem.ToCover`, `Uncovered`.

## [0.95.0] - 2027-01-02 "Garfield" 😼

He hates Mondays, and mornings. Your recruiters may say so too: they are free
all day, and would rather not before ten.

### Added

- **`prefers: 09:00-12:00`**, on a recruiter or a candidate, written as an
  `availability`: when they would rather have their interviews. A wish, and not
  a rule.
- **The objective `preferred-hours`**: the fewest interviews at other hours than
  those the people there prefer. It is added last when somebody prefers some
  hours and no objective is given, and it is often proven that nothing better can
  be done.
- **The schedule names them**: who has which interview at hours they would
  rather not.
- `-check` tells of the hours preferred when they count for nothing: the
  objective is not there, or they are never there then.

For the library: `Recruiter.Prefers`, `Candidate.Prefers`, `MinUnpreferredHours`,
`Problem.Unpreferred`.

## [0.94.0] - 2027-01-02 "Gregory House" 🩺

Everybody lies, and "the day was full" is the first lie. Ask why somebody is
not received: the answer is what would have cured it.

### Added

- **`-why "Zoe"`, with `-start`**: why this candidate is not received. Whom she
  is to meet, when they are there at the same time, and what is left of it;
  then what would be enough, the least change first: a place that is left,
  somebody to call back, somebody there longer, a longer day, one meeting more
  for a recruiter, one more room, a longer wait, or who would have to be left out;
  and, when no change is enough alone, the fewest found together.
- **Each answer is a schedule**, found and checked, and not a guess: nobody
  else moves but those it names. With `-out`, the one that receives everybody
  still is written.
- **The demo** answers on the last schedule.

For the library: `Explain`, `Explanation`, `MeetingTimes`, `Way`, `WayKind`,
`Presence`.

## [0.93.0] - 2027-01-02 "Mickey Barnes" 🖨️

He can always be replaced. Your recruiters cannot, but somebody can stand in
for one who is ill this morning, without a single candidate to call.

### Added

- **`stand-ins: [Bob, Cid]`**, on a recruiter of the problem file: who may hold
  their appointments on a day they do not come, the first ones first.
- **`-away "Ada"`, with `-start`**: each of her appointments goes to a
  stand-in who is free then, at the time told and in the same room, with the
  gaps, the journeys and the limits of their own day. As many as can be are
  held, whichever way the stand-ins must share them. Somebody whom the
  candidate could have met instead (`choose`, a team) comes first, and a guest
  who is away is done without. The program tells who stands in where, and what
  nobody can hold, with why.
- **`-away-on "2026-11-03 10:20-18:00"`**: away on that day, or at those hours.
- **`-if-away`, with `-start`**: before anybody is ill, how many appointments
  would be held all the same if each recruiter did not come, and by whom.
- The plan written is one to go on from, with a delay, another absence or a
  new search: it tells who is in whose place, `in-place-of: {Bob: Ada}`.
- **The demo** does both on the last schedule.

For the library: `Recruiter.StandIns`, `Replace`, `Absence`, `Replaced`,
`Substitute`, `Request.StandsFor`, `Problem.StandIn`, `config.Plan.StandIns`.

## [0.92.0] - 2027-01-02 "Stephen Vincent Strange" 🌀

He looked at every future before he chose one. Three will do: as many people
served in each, and really different.

### Added

- **`-different 3`** gives several schedules to choose from, side by side:
  when each candidate is received, and what each schedule reaches on the
  objectives. They all serve as many people as the best one, and each
  receives about half of the candidates, often more, at none of the times
  they had in those before. With `-out`, a plan is written for each: start from the one
  chosen. When no other
  way to serve as well is found in the time given, the program says so.

For the library: `Differents`, `Different`.

## [0.91.0] - 2027-01-02 "Kermit the Frog" 🐸

The show goes on: it is ten past nine, everything runs twenty minutes late.
Who is to be told?

### Added

- **`-late 20m`, with `-start`**: the interviews under way end late, and the
  rest of the day waits as little as it can. Everybody keeps the people they
  meet, their room and their turn; the free times and the breaks take the
  delay in. The program tells who has a new time, what no longer fits in the
  day and who is gone by then, and from when nothing changes. No other way of
  keeping the order lets anybody start earlier.
- **`-late-for "Ada"`**: one person alone is late. When it is a candidate, the
  others go before them if fewer appointments are lost, or fewer people to be
  told. A sitting begins without those who come late on the same grounds.
- **`-now 10:20`**: the time it is, when it is not that of the computer.
- **The demo** sets the day of the last schedule again.

For the library: `Postpone`, `Late`, `Postponed`.

## [0.90.0] - 2027-01-02 "Bob Cratchit" 📒

From a spreadsheet to everybody's calendar, without typing a name again.

### Added

- **`-import answers.csv -into problem.yaml`** puts the people of a table in
  a problem file: a spreadsheet saved as CSV, the answers to a form, or a
  poll of dates of Framadate. It finds the separator, the letters Excel
  writes, the columns in English or in French, the dates in their titles and
  the times as people write them, then says what it understood, whom it did
  not know and which columns it did not read; what reads two ways, 02/11 or
  2-4, is refused rather than guessed. The file it writes is a
  problem file like another, to read over before planning; it never writes
  over one. A problem file given besides brings its settings and its
  recruiters, comments kept.
- **`-ics calendars`** writes the appointments as calendars, one file for each
  recruiter and each candidate, with their own appointments and nothing of
  the others'; `-ics all.ics`, everybody's in one. An appointment that moves
  keeps its identity from one schedule to the next.
- **The demo** reads a table, which stays in the browser, and gives the
  calendar.

For the library: `config.ReadTable`, `config.ParseSettings`,
`File.WithTable`, `TableReport`, `DateOrder`.

## [0.89.0] - 2027-01-02 "Ferris Bueller" 🕶️

One wait of two hours rather than four of half an hour: free time that can
be used.

### Added

- **The objective `recruiter-crumbs`** minimises the time the recruiters lose
  in waits too short to do anything with. A wait of an hour or more costs
  nothing there: that is time for something else. `recruiter-breaks` counts
  the waits, `recruiter-idle` adds them up, and neither tells one wait of two
  hours from an hour and fifty minutes with ten minutes more elsewhere. The
  lunch break is no free time and cuts a wait in two. Follow it with
  `recruiter-idle` or `recruiter-span` for the longer waits: `[meetings,
  recruiter-crumbs, recruiter-idle]`. It is not among the default objectives,
  which stay as they were.
- **`useful-break`**: from how long a wait is of use, `1h` by default.

For the library: `MinRecruiterCrumbs`, `Options.UsefulBreak`.

## [0.88.0] - 2027-01-02 "Lu-Tze" 🪷

Somebody withdraws from a schedule already announced: what is each call back
worth?

### Added

- **`-call-back 0-3`, with `-start`**: once a schedule is announced, changing
  it means calling people back. The program tells the best schedule it finds
  when nobody is, then what one call brings, two, three: what each reaches,
  who is called, with their new and old appointments, who is new, and which
  recruiters have another day. With `-out plan.yaml`, it writes a plan for
  each (`plan-0.yaml`, `plan-1.yaml`…), and the choice is left to whoever
  makes the calls. A call that brings nothing is not proposed.
- **`-call-back 2`**: one schedule, with two candidates called back at most.
  Those whose appointments no longer hold are called in any case, and the
  number comes on top of them.

A fixed candidate never moves, as before. The objective `changes` weighs the
interviews that move against the rest; this caps the people to call.

For the library: `Options.MostCalled`, `CallBacks`, `CallBackAtMost`,
`Problem.Called`; and `Plan.Written` in the package `config`, the plan with
the names that are gone.

## [0.87.0] - 2027-01-02 "Basil Fawlty" 🛎️

The rooms have names, sizes and hours, and each interview is told its own.

### Added

- **Rooms by name.** `rooms` still takes a number, the most interviews held at
  once. It now takes the rooms too, with how many people each holds,
  recruiters included, and when it may be used: `rooms: {Hopper: {seats: 5,
  availability: 09:00-12:00}, Monet: 3, Yard: }`. Each interview gets a room
  that holds everybody until its end, never two at once in one, and the
  recruiters change rooms as little as the program finds. The room is told on the
  screen, on the page to print, in the table and in the plan, where an
  appointment already announced keeps it.
- **Meetings that no room holds are told apart** from those of people who are
  never free together, and `-check` tells the recruiters who need a larger
  room than there is, and the rooms that are never free.
- **An example**: [a day of interviews in three rooms](example/rooms.yaml),
  also in the demo.

### Fixed

- `-check` counted the members of a panel one after the other, and could say
  of a candidate that they were free for no longer than what they were asked
  to attend, when they had time left.

For the library: `Problem.Rooms`, `Interview.Room`, `Schedule.NoRoom`. In
the package `config`, `File.Rooms` is no longer a number: it is in
`File.Rooms.Count`.

## [0.86.0] - 2027-01-02 "Velma Dinkley" 🔍

`-check` tells, before anything is planned, when there is not enough time for
everybody, and whose time it is.

### Added

- **What no schedule can do, before planning.** On a day too short, `-check`
  prints the most candidates and meetings that the hours allow (`meetings:
  320 of 326`), then the people asked for more time than they have, the most
  short of it first: `R12: 9h asked, room for 8h`. That is what an organiser
  can act on: an hour more of somebody, or a request less. The demo prints it
  too, under "Check the file". It is no doubt about the file, and the exit
  code stays that of the doubts.
- **How the search will go about it**, when the shape of the problem changes
  it: `-check` recognises the meetings of a business forum, whose times are
  mostly exchanged since 0.83.0.

For the library: `Problem.Outlook`.

## [0.85.0] - 2027-01-02 "Tetsuya Ishigami" 📐

On a day too short for everybody, the search often knows when nobody else
fits, and turns to the rest.

### Added

- **The most meetings, and the most candidates, that the hours allow.** Every
  meeting takes time of somebody, and some people are asked for more than
  they have. The bound puts a price on their hours, all together, and works
  out what no schedule can beat; it used to look at one recruiter at a time
  for the candidates, and at nobody's hours for the meetings. When the
  schedule reaches it, the objective is `proven optimal`; until then the line
  tells the room left, for the meetings as for the candidates: `519/543, at
  most 522`.

### Changed

- **Better schedules on days too full.** Some of the search waits until who
  is met is proven at its best: the exchanges of two times of 0.83.0, and the
  stricter acceptance of 0.82.0. On those days that proof was out of reach,
  and they never came. Measured with paired seeds and a rule of decision
  written first, where the proof now comes: as many meetings, and fewer
  breaks or shorter days, with the moves given as with a time limit; clearly
  worse on none of the problems tried.

  Where nobody has to be left out, nothing changes: the schedules are those
  of 0.84.0.

### Fixed

- **Proofs that were wrong.** With a schedule to start from (`-start`) whose
  interviews are off the grid, their time was rounded out: the shares, the
  recruiters and their places could be said `proven optimal` when a finer
  `step` does better.
- **Two meetings with one recruiter are two interviews.** A plan could hold in
  one interview a candidate's meeting with somebody and the one with a jury
  they head, which the search never does. It is now refused, unless a joint
  group allows it, and `max-joint-size` counts the meetings joined, somebody
  asked for twice included. An interview announced that way in a plan to
  start from is dropped with a warning, and planned again.

## [0.84.0] - 2026-12-31 "Eugene H. Krabs" 🦀

The same schedules, for less: the search makes more moves in the same time.

### Changed

- **The search spends less on each move.** Nothing it decides has changed:
  given its moves (`-iterations`), it gives the schedules of 0.83.0, seed for
  seed. Given a time, it tries more. What it no longer pays for:
  - a copy of the whole schedule at each move it keeps: only the best one is
    copied, when it changes;
  - the list of the interviews at two times, made again for every time an
    exchange tries: it is made once, and a time where the interview may not
    start is passed over before the rest is looked at;
  - the breaks of a day counted slot by slot: they are counted 64 slots at a
    time;
  - the memory of each step of a chain of places given on;
  - the state of a placement being tried, copied several times for each
    interview added to it: it is copied once.

  The gain depends on the problem: most for juries and meetings of two,
  little for a few interviews on a short day.

## [0.83.0] - 2026-12-31 "Panoramix" 🧪

Meetings of two, as at a business forum, get fewer breaks for the
participants, with as many meetings held.

### Added

- **Meetings of two are searched with many more exchanges of two times, once
  who is met is settled.** When each candidate stands for a meeting of two
  recruiters at once, with neither choice nor team, all of one length and on
  one day, as at a business forum, the meetings are the edges of a graph, and
  giving them times is colouring its edges. An exchange carries a whole chain
  of meetings from one time to another, which is how a colouring is changed
  without undoing it: four moves in five are now exchanges there, in place of
  one in ten.

  An exchange brings nobody in, though. So this waits until the objectives
  that only look at who is met (everybody served, the priorities, the shares)
  are proven at their best, all those listed before the first one that looks
  at the times: one or several, as the file orders them.

  Measured with paired seeds and a rule of decision written first: far fewer
  breaks on the meetings between companies, and clearly worse on no problem.
  Forums of a dozen people, and large ones with much room, gain little.

  Everywhere else nothing changes, and the schedules are those of 0.82.0. A
  search given its moves (`-iterations`) still gives one schedule for a seed.

- **The setting `kempe-pairs` of a profile** (`-move-profile-file`): the
  share of these exchanges there, `0.8` by default, `0` for the share of
  `kempe` everywhere, which gives the schedules of 0.82.0, seed for seed.
  `-kempe`, when given, goes over both.

For the library: `Profile.KempePairs`.

## [0.82.0] - 2026-12-31 "Linus van Pelt" 🧣

Once everybody is served, the search stays closer to its best schedule: far
fewer breaks where every meeting can be held.

### Added

- **Once its first objective is the best there is, the search accepts by
  the distance to its best schedule** rather than by its history. As long as
  more could be served, it often has to lose on that objective to win on it
  in the end, and nothing changes. When its best schedule is proven the best
  there is on it, everybody served for instance, only the next objectives are
  left to better: from its first return to that schedule on, it strays from
  it by less and less, down to nothing.

  The objectives have no common scale, and the distance needs none: it is
  one of the worsenings the search has just met, by its rank in the order of
  the objectives.

  It was measured before it was made the default, with paired seeds and a
  rule of decision written first: far fewer breaks for the participants of
  meetings between companies, as many meetings held, and clearly worse
  schedules on none of the problems tried, twenty of them drawn for that.
  Where the first objective is not proven at its best, the schedules are
  those of 0.81.0. **The others are not**; a search given its moves
  (`-iterations`) still gives one schedule for a seed.

- **The setting `deviation` of a profile** (`-move-profile-file`): the share
  of the last worsenings it draws from, which shrinks along the search, `0.2`
  by default, `0` for never, which gives the schedules of 0.81.0, seed for
  seed.

For the library: `Profile.Deviation`.

## [0.81.0] - 2026-12-30 "Leonard Shelby" 📸

The search goes back to its best schedule on the way: better schedules in
the same time.

### Added

- **The search goes back to its best schedule**, three times on the way by
  default, the first after a quarter of it, and forgets what it was before.
  To leave a dead end, the search keeps a move that is no worse than the
  schedule of a while ago: that is also how it drifts away from the best
  schedule it found, for good when time is short. It now does so for a
  quarter of its moves or of its time, to find a good place, then makes the
  most of the best schedule it has, and keeps nothing worse than the one it
  went back to.

  It was measured before it was made the default, with paired seeds and a
  rule of decision written first: better schedules on many problems, and
  worse on none.

  It holds with one worker as with several, and in the demo, but not for a
  search that its patience ends in its first quarter. **The schedules of a
  seed are not those of 0.80.0**; a search given its moves (`-iterations`)
  still gives one schedule for a seed.

- **The setting `go-back` of a profile** (`-move-profile-file`): how many
  times it goes back, `0` for never, which gives the schedules of 0.80.0,
  seed for seed.

For the library: `Profile.GoBack`.

## [0.80.0] - 2026-12-30 "Hannibal Lecter" 🍷

Dinners and groups: tables held with enough guests, couples, people kept
apart, and guests who mix.

### Added

- **`min-capacity`, on a recruiter with a `capacity`**: the fewest seats
  taken for a sitting to be held. With fewer candidates it is not held, and
  they are placed elsewhere or left out. One announced already is held
  whoever comes.
- **`seats`, on a candidate**: the seats they take in a sitting, two for a
  couple invited as one.
- **`apart`**: groups of candidates who never sit together.
- **The objective `encounters`** maximises the pairs of candidates who sit
  together at least once: the guests of a series of dinners, who should
  each meet as many of the others as they can.
- **One may choose between recruiters who receive several at once**
  (`choose`, or alternatives in `meet`): the dinner of the Monday or that of
  the Tuesday. It was refused.
- **An example of dinners**, `example/dinners.yaml`
  (`example/fr/dinners.yaml` in French), in the demo too, and the section
  "Dinners and groups" of the README.

For the library: `Recruiter.MinCapacity`, `Candidate.Seats`,
`Problem.Apart` and `MaxEncounters`.

No schedule changes for a file without the new keys: they are those of
0.79.0, seed for seed.

## [0.79.0] - 2026-12-30 "Hercule Poirot" 🧐

More schedules proven the best there can be, and searches that stop as soon
as they are.

### Added

- **Nine objectives are proven when the schedule is at its best**, as far as
  the objectives before them say which meetings are held: `interviews`,
  `recruiter-span`, `recruiters`, `recruiter-half-days`, `recruiter-places`,
  `recruiter-visits`, `span`, and, over one day, `recruiter-breaks` and
  `day-end`. The meetings held take some time at least of each recruiter, and
  that time some days, and the lunch break when it does not fit on one side
  of it: no schedule does better. The line says `proven optimal`, where it
  said `not proven` of the same schedule.

  **The search stops when every objective is proven**, as it did: with the
  default objectives, a forum with room enough is now planned and proven at
  once, where the search went on until its patience was over.

- **The shares are proven with interviews kept as they are** (`-start`,
  fixed), and the recruiters' shares (`recruiter-fair-share`) with
  organisations: they never were.

### Changed

- A search that proves its schedule before its moves are made
  (`-iterations`) gives the schedule it has: the scores are those of 0.78.0
  or better, and the schedule may be another one with the same scores.

## [0.78.0] - 2026-12-30 "Emmet Brickowski" 🧱

A new kind of move to try on your own problems: interviews that touch, moved
together.

### Added

- **The setting `block` of a profile** (`-move-profile-file`), a share of
  the moves from 0 to 1: interviews that follow one another without a wait
  are moved together, earlier or later, like bricks that hold. The other
  moves take the interviews one by one, or a day at a time. `-moves` counts
  it as `block`.

  **It is off by default**: measured on two families of problems, in the
  same time, it gave schedules neither better nor worse than the search
  without it. The schedules are those of 0.77.0, seed for seed.

For the library: `Profile.Block`.

## [0.77.0] - 2026-12-30 "Bartholomew Henry Allen" ⚡

A faster search on large problems: the same schedules, sooner.

### Changed

- **The search makes more moves in the same time**: half as many again on
  most large problems, twice as many on some, and little more on small
  ones, which had time enough. Looking for the first hour somebody is free,
  it now jumps over the hours they are busy instead of trying each of them;
  the hours an interview may start at are read sixty-four at a time.

  **The same schedules, seed for seed**, when the moves are given
  (`-iterations`): those of 0.76.0, down to the last interview. With a time
  limit the search goes further, and most often finds better ones.

## [0.76.0] - 2026-12-30 "Sadako Yamamura" 📼

The days left of a candidate are those of the people they cannot do
without.

### Fixed

- **`urgency` counts the days left as they are.** Two cases were wrong:
  - a choice with an alternative by date and another free every day: the
    candidate was counted on the dates, though they can come any day. A
    choice now limits the candidate only when too few of its alternatives
    are there every day, and then on the days when enough of them are;
  - a panel or a team met by its name was not looked at: the candidate now
    has the dates of the sittings and of the members of the panel, and
    those of the members the team needs. A period that holds none of the
    dates of a panel is told as it is for a person's.

  **A file with `urgency` among its objectives may get other schedules**
  than before, when it is in one of these cases. The others are unchanged,
  seed for seed.

- **`-check` takes the times of the members of a panel together** when the
  panel is written as a list in `meet`: a time given to the meeting that
  each member could hold, and that they are never all there for, is now
  told. Each was looked at alone.

## [0.75.0] - 2026-12-28 "April Ryan" 📔

The schedule as a page to read on a phone, to print, or to send to one
person.

### Added

- **`-page schedule.html` writes the schedule as a page**, day by day: the
  hours, what is held, with whom and where, then what is not scheduled. It
  is one file that loads nothing: it opens on a phone without a network,
  and the browser prints it or saves it as a PDF. A list at the top gives
  the page of each person, recruiter or candidate.

  The page of a person also tells the journeys (`travel`) and the free
  time, from half an hour, between two of their appointments of a day; the
  page of everybody does so too when somebody is in every appointment, as
  the travellers of a trip are.

- **`-page-for "Anne"`** writes the page of one person alone, to send it to
  them: it names those they meet or were to meet, and nobody else. A name
  that is nobody's, or none, is refused before the search. `-page-title` gives the page a title, and
  `-page-lang fr` puts its words in French.

- **The demo has the page among its downloads**, in the language of the
  demo.

- For the library, `Problem.Ways` tells the journey between two places, as
  the search counts it.

No schedule changes: they are those of 0.74.0, seed for seed.

## [0.74.0] - 2026-12-28 "Goldilocks" 🐻

The history of the search is neither too long nor too short: a share of the
moves it makes, for everybody.

### Changed

- **A search compares with a schedule less far behind** (`history-share:
  0.03` in the default profile). It keeps a move when the schedule is no
  worse than it was so many moves ago: a thousand until now, whatever the
  search. A search of a few seconds on a large problem makes a few thousand
  moves, and spent much of them comparing with where it started from. It
  now goes back three hundredths of the moves it makes, a hundred at least
  and a thousand at most: a search of some thirty thousand moves or more is
  what it was.

  The setting was there since 0.69.0, for those who asked for it. It is the
  default since a measurement whose rules were written first, on schedules
  drawn with other seeds than those that chose it: with a time limit from a
  few seconds to half a minute, better schedules on about half of the
  problems, and worse on none. It had been so for a search given its moves
  (`-iterations`) too.

  **The same seed gives other schedules than 0.73.0** when the search
  makes fewer moves than that. `history-share: 0` in a profile file gives
  the search there was before.

- **A share gives a history of a hundred moves at least**, instead of ten:
  with so few, a short search on some problems stopped in the first dead
  end. A profile with a `history` of its own under a hundred keeps it.

- **`-progress`, `-progress-json` and `-moves` tell a history shortened**
  without being asked for a profile: a line such as `history 1000 -> 350
  moves`, or an object without `scores` in the JSON of the progress.

For the library: `DefaultProfile` has a `HistoryShare` of 0.03, and
`SearchOptions.HistoryChanged` is called for it.

## [0.73.0] - 2026-12-28 "Evelyn Wang" 🥯

A meeting may have times of its own: of two trains, each step is at the
hour of its train.

### Added

- **An entry of `meet` may have an `availability`**: the only times that
  one meeting may be held, every day or by date, written as any other
  availability, within those of the candidate and of the recruiter.
  ```yaml
  On the platform:
    meet:
      Us: {}
      Train of 08:45: {choice: train, availability: 08:30-08:40}
      Train of 10:45: {choice: train, availability: 10:30-10:40}
    together: true
  ```
  The alternatives of a choice were held at the hours of their recruiter
  and of the candidate, so a train had to carry the hours of all its
  steps, and each step those of both trains. The hour of a step is now
  written once, on the step it is the hour of. It is not for the
  alternatives of a choice only: any entry of `meet` written between
  braces may have one, that of a candidate or of an organisation — a visit
  that a guide gives in the morning only. A panel met by its name and a team may not, and the file
  is refused with the reason: a panel sits at its own times, given in
  `panels`, and a team has those of its members. `availability:` with
  nothing after its colon is refused too, and two spans between braces
  get the hint a person gets: write them between quotes.

  A meeting whose times are by date counts for `urgency` as a person whose
  availability is: the candidate who meets somebody on one date only can
  only come on that date. With a period that holds none of its dates, the
  note that said the people by date were absent says the meeting is not
  held.

  For package `planning` the key is nothing new: it is
  `Request.Availability`, that the sittings of a panel already used.
  Package `config` gains `Meet.Availability` and `File.GivenByDate`.

- **`-check` tells a meeting its own times cannot hold**: within the hours
  of the day and outside the breaks, no stretch of them is as long as the
  meeting — an hour mistyped, a stretch too short, one that a break cuts.
  Such a meeting is never held, and `-check` said nothing: the search took
  the other alternative, or left the candidate out.
  ```
    On the platform
      meets Train of 08:45 at times given to this meeting that cannot hold it: 5 min in a row at most within the hours of the day, and it lasts 10 min — it is never held
  ```
  The length is that of the whole interview: a candidate met by everybody
  at once (`together`) has one, as long as its longest part, and it is
  within the times of every meeting it holds. So a train that gives half
  an hour to a visit that lasts an hour because of somebody else is told,
  and so are two meetings of one visit whose times are never the same for
  long enough, once, of both. The meeting of an organisation is told when
  none of its delegates can hold it, once, of the organisation. The people
  are not counted, and neither are times that are all on closed days; and
  when a visit gathers several choices, an alternative is checked against
  the meetings that are always held, not against those of the other
  choices.

  The times of a meeting are written as those of a person, and their slips
  are told the same way: a date outside the period, a date that `closed`
  lists or a day of the week without interviews, times by date that list
  no day, or days off only.

- **An example of two trains to choose from**, `example/trains.yaml`
  (`example/fr/trains.yaml` in French), commented line by line, and in the
  demo: a day in the next town, a museum that only the first train reaches
  in time, and the program to tell which train the day needs. "One train
  or the other", in the README, is written with it, and "The times of a
  meeting" is the key's entry in the reference.

### Changed

- **`-check` tells a sitting shorter than the defences it is for.** The
  sittings of a panel met by its name are times of the same kind, and
  were never looked at: a file without the new key may have a doubt it
  did not have. It is told once, of the panel, by its name, for all the
  candidates it was to hear:
  ```
    Jury Wednesday (Farid + Gina + Hugo)
      sits at times that cannot hold its meetings with Léa and 8 others: 30 min in a row at most within the hours of the day and outside the breaks, and each lasts 1h — none is ever held
  ```
  For the library, `Request.PanelName` is new: the name of a panel met by
  its name, which the search makes nothing of.

- **The note on the people without availability leaves out those whose
  every meeting gives its own times.** A train whose steps each say their
  hour has hours enough: `note: no availability for …` no longer names it,
  nor a candidate whose entries of `meet` all have their times and who
  has nothing else to hold. It still names whoever is met once without
  times — in another entry of `meet`, in `meetings`, in `choose`, in a
  team or in a panel.

- **The weekly deep run plays in eight parts instead of four**
  (`.github/workflows/deep.yml`): one of the four drew more problems too
  large for the exhaustive search than the others, and was stopped by the
  clock before the end. No test had failed (issue #97).

- **The dependencies are up to date**: `golang.org/x/text` 0.45.0, which
  composes the names, and in the workflows `golangci-lint-action` 10.0.0,
  `osv-scanner-action` 2.8.0 and `upload-pages-artifact` 5.0.1.

### Fixed

- **An alias is read in an entry of `meet`** (`Guide: {duration: *short}`,
  `Guide: *rank`), as it is for a person: it was refused as if nothing
  were written.

No schedule changes for a file without the new key: they are those of
0.72.0, seed for seed. The error of an unknown key in an entry of
`meet` names the new key among those it knows.

## [0.72.0] - 2026-12-28 "Count von Count" 🧛

A search that is given its moves counts them: its history is their share
from the first.

### Changed

- **With `-iterations`, `history-share` sets the history from the first
  move** (a setting of the profiles of the moves, off by default; it did
  nothing there). A search that is given its moves knows how many it
  makes: its history is their share from the start — `history-share:
  0.03` and `-iterations 5000`, a history of 150 moves — ten moves at
  least, and never more than `history`. Nothing is measured along the
  way, as it is with a time limit alone, so the same seed gives the same
  schedule on every machine, as long as neither `-timeout` nor
  `-patience` ends the search before its moves: a run with a shorter
  history can be made again, and compared with another. Each search has
  the share of its own moves: the coarser grid and the finer one half of
  them each, each combination of `one-of` its part. The turns before the
  changes of a replanning (`changes`, `changed-agendas`), whose moves are
  their own, keep `history`, and the search that follows them has the
  share of the moves they left.

  The search tells it before its first move, as it tells a history
  shortened along the way (0.71.0). With `-progress`:
  ```
      0.0 s  history 1000 -> 150 moves (worker 0): 5000 moves given
  ```
  The same line, without the time, comes under the table of `-moves`.
  With `-progress-json`, the object has `"given":true`:
  ```
  {"seconds":0.0005,"history":{"from":1000,"to":150,"made":0,"expected":5000,"worker":0,"given":true}}
  ```
  For the library, `SearchOptions.HistoryChanged` is called with
  `HistoryChange.Given` set, no move made, and the moves given for those
  expected.

  **A profile with `history-share`, run with `-iterations`, gives other
  schedules than it did.** Without the setting, which is the default,
  nothing changes: the schedules are those of 0.71.0, seed for seed.

  Measured before the release on generated problems, with the moves
  given, from 150 to 50,000 of them, paired seeds and a rule of decision
  written first. Given 500 moves or more, a history of a few tens to a
  few hundred moves gave better schedules than one of a thousand far more
  often than worse; given 150, the shortest history tried lost on some
  large problems. The rule asked of a default that it be worse nowhere,
  and every setting tried was worse somewhere: the default profile stays
  without a share. It is a setting to try on your own problems.

- **The tests on macOS run once a week**, or when asked by hand, and no
  longer on every change (`.github/workflows/ci.yml`): GitHub is short of
  machines, and a change or a release waited for one far longer than for
  all the other checks together.

## [0.71.0] - 2026-12-28 "C-3PO" 🗣️

The search tells when it shortens its history.

### Added

- **The search tells when it shortens its history** (`history-share`, a
  setting of the profiles of the moves, off by default). With the
  setting, a search that has a time limit counts, a twentieth of its time
  in, the moves it will make, and shortens its history when a thousand
  moves are too long for them: whether it did, when and to what length
  was known to the search alone, and a run that kept its history looked
  like one that had not. Now it tells, once for each search a worker
  makes — two when the pause of the candidates makes the grid finer (the
  coarser grid, then the finer one), one for each combination of
  `one-of`:
  - `-progress` prints a line among the improvements, with
    `history-share: 0.02`:
    ```
        0.1 s  history 1000 -> 350 moves (worker 1): 875 moves made, some 17498 expected at that pace
    ```
  - `-progress-json` prints an object that has no `scores`:
    ```
    {"seconds":0.1,"history":{"from":1000,"to":350,"made":875,"expected":17498,"worker":1}}
    ```
    **A program that reads these lines takes those that have `scores`
    for the improvements**: the demo does. A file without
    `history-share` prints the lines it printed;
  - `-moves` prints the same lines under its table, without the time;
  - the library calls `SearchOptions.HistoryChanged` with a
    `HistoryChange`: when, which worker (they count from nought), the
    moves its search had made, those it then expects to make in all, and
    the lengths before and after.

  The moves told are those of the search that shortens, of which the
  length is the share, to the move: it is now counted from the whole
  number of moves that is told. The time is that of the whole search, as
  it is for the progress.
  Nothing is told when nothing is shortened: without the setting, with
  `-iterations`, or when the search will make moves enough for the
  history it has. Nothing else changes in the search: the schedules are
  those of 0.70.0, seed for seed where the moves are given.

### Fixed

- **`~` is no name in an entry of `meet` or of `meetings`.** `place: ~`
  and `choice: ~` in an entry of `meet`, and `name: ~` in one of
  `meetings`, were read as a place, a choice and a meeting named "~"
  (and `null` as one named "null"). They are refused, as the same keys
  with nothing after their colon already were, with the message that
  says what is expected. A name written between quotes, `"~"`, stays a
  name.

### Changed

- **The README says what a setting with nothing after its colon is: a
  setting left out**, `~` too, as the files have always been read, for
  `starts-at` and `ends-at` as for the other settings of the file, of a
  recruiter and of a candidate. And what is not one: a name,
  `recruiters:` and `candidates:` themselves, a date (`starts-at:
  {2027-12-14: ~}` stays refused: a date left out says it already), and
  what is written inside an entry of `meet`, `meetings` or `choose`, a
  rank apart. Tests now keep it, and one more keeps the requests a
  schedule leaves — not planned, impossible, out of reach of a journey —
  told once each when a recruiter has several desks.

- **The tests on macOS run on an Intel machine** of GitHub
  (`macos-26-intel`). The jobs that ask for an Apple silicon one have been
  cancelled after a quarter of an hour in the queue, for want of machines,
  since November 2026; the same tests run on the same macOS, whose sh is
  the point of them.

## [0.70.0] - 2026-12-26 "Edna Mode" 🧵

A guest asked by name is placed where it counts for the shares of the
recruiters.

### Fixed

- **The placements of a candidate see the shares of the recruiters, when
  the shares come first** (`recruiter-fair-share`, the first of the
  objectives). The shares are counted by the score of a schedule,
  recruiter by recruiter, and they were nought where the search compares
  the placements of one candidate, to place them at the best. A meeting
  that only the shares reward — a guest asked by name (`optional: true`),
  in a file whose objectives have `recruiter-fair-share` and not
  `meetings` — was then never better than no meeting: the first schedule
  held none of them, and each waited for a rebuild to put it back at
  random. Twelve guests asking for an hour of a recruiter who has eight:
  none or one was held after the first move, and the eight are now; the
  search got there after a few hundred moves, and it now starts there. A
  placement now counts what it changes of the shares: each recruiter it
  holds a meeting with leaves the share they are at for the next. A
  required candidate, or a guest who stays with a visit (`continuous`),
  changes nothing to that: the shares are the first of the objectives all
  the same.
  Measured before the release, on generated problems where more is asked
  than the day holds and the shares come first, with paired seeds and a
  protocol written first, in the same time: better schedules on most of
  the problems where the shares alone reward a guest, with required
  candidates or without; little or nothing where `meetings`, further down
  the objectives, rewards the guests too; worse on none.
  Behind another objective the placements do not see the shares, as
  before: a guest held there takes the time of somebody the objective
  before counts, and the search, measured with the shares seen there too,
  gave worse schedules on some problems. A file where
  `recruiter-fair-share` is not the first of the objectives, or is none of
  them, is planned as before, move for move.

## [0.69.0] - 2026-12-26 "Samantha Waters" 🔍

How far back the search looks, by how long it has.

### Added

- **`history-share`, among the settings of a profile of the moves**
  (`history-share: 0.03` in a profile file; nought, the default, is no
  share). The search keeps a move when the schedule is no worse than it
  was a thousand moves ago: its history. The time the method takes to
  settle grows with that length, and what it settles on gets better with
  it (Burke & Bykov, 2017): a thousand moves are long for a search that
  makes a few thousand, which compares with where it started from for
  much of its time. With the setting, a search with `-timeout` and no
  `-iterations` counts, a twentieth of its time in and twenty moves at
  least, the moves it will make at the pace of those it made; when that
  share of them is fewer than its history, the history is made again that
  long, ten moves at least, from the schedule it has. A search that will
  make enough moves keeps its history, and goes on as it would without
  the setting: the share only shortens. The time is what `-timeout`
  leaves once the first schedule is built, a minute when it is not given,
  whether `-patience` ends the search sooner or not. With `-iterations`,
  and in the library for a search that is given a number of moves or no
  deadline, the setting does nothing.
  Measured before it was given a place in the default profile, on
  generated problems, with paired seeds and a protocol written first, at
  three time limits from a few seconds to half a minute. At the two longer
  limits the schedules were better on half of the problems or more and
  worse on none; at the shortest, better on most of them and worse on
  some: where the search makes so few moves that ten of history are a
  greedy descent, and where it settles in its time with the history of
  the profile anyway. It is then no part of the default profile, only a
  setting to try on one's own problems, large ones first.
  When the history is shortened, and by how much, depend on the pace the
  search measures: **two runs with the same seed, on the same machine
  too, do not make the same moves in a search the share shortens**. A file
  planned without the setting is planned as before, move for move. In the
  library, `Profile.HistoryShare`.

## [0.68.0] - 2026-12-26 "Gotenks" 🤝

Two moves that are nothing alone, made as one: a candidate left out comes
in where another gives way.

### Added

- **A compound move, among the settings of a profile of the moves**
  (`compound: 0.05` in a profile file, a share of what the moves drawn
  before it leave; nought, the default, never draws it), for the problems
  with choices that leave candidates out. A candidate left out cannot
  always come in by an insertion: the times of a recruiter they need are
  held by others. When one of those holds their interview by a choice,
  they meet another recruiter of that choice instead, at the same time
  when both are free then, at another otherwise, and the candidate left
  out takes the place, with all they need, at the first places found.
  Where the insertion is impossible, neither half is a move the search
  makes alone: meeting another recruiter of a choice holds no meeting
  more. It is the shortest of the ejection chains (Glover, 1996). The move
  does not look whether an insertion would do, and may make room for a
  candidate who needed none; it is kept or undone by the acceptance of the
  search like any other, and `-moves` counts it as `compound`. A file
  planned without the setting is planned as before, move for move. In the
  library, `Profile.Compound`; `SearchOptions.Moves` tells one kind of
  move more, `compound`, after `chain`: its entries are read by their
  name, not by their place.
  Measured before it was given a place in the default profile, on
  generated problems with choices that leave candidates out, with paired
  seeds and a protocol written first, it gave schedules neither better
  nor worse than the search without it in the same time, on any of them.
  It is then no part of the default profile, only a setting to try on
  one's own problems.

## [0.67.0] - 2026-12-26 "Samuel Beckett" ⚡

A choice made once for the whole schedule: one train or the other, with
all that goes with it.

### Added

- **`one-of`, at the top of the file**: choices that hold for the whole
  schedule. Each is a list of recruiters, or of groups of recruiters, of
  which the schedule meets one at most (`- [Early train, Late train]`, or
  `- [[Train of 09:20, In the next town from 10:20], [Train of 10:20, In
  the next town from 11:20]]`). A choice of `meet` is made by each
  candidate for itself: with two trains to take, nothing kept the platform
  from being that of the one and the ride that of the other, and the way
  round was a file for each train. With the key, whoever takes a step of a
  train takes no step of the other, nor a visit at the hours of the other.
  The program plans each combination of groups, with an equal share of the
  time or of the moves, and keeps the best schedule, compared on the file
  as it is; what it tells of its progress goes one way across the
  combinations and ends on the schedule returned. The schedule comes with
  the bounds of the file without the key, which hold with it, since the
  key only forbids schedules; what a search proves on its way holds for
  its combination alone, and is not kept. A combination in which a
  required candidate cannot be held is no answer, and the others are. A
  recruiter is in one group at most, and holds interviews at one desk; the
  combinations are sixty-four at most. `-check` tells a group that no
  candidate meets, taking it being taking nothing, and a candidate who
  needs recruiters of two groups — by requests of their own, or by choices
  that are each within one group — whom no schedule can hold. An
  appointment announced is kept, as without the key: of a schedule to
  start from, the program tries no combination that would leave out the
  recruiter of a fixed interview; those that are not fixed leave the
  choice open. Appointments announced with two groups cannot all be kept:
  those of the group that has the most of them are, and the others are
  told as fixed appointments that no longer hold — before the error too,
  when the day then has no answer. `-moves` counts the moves of all the
  combinations together, and the time and the moves of `-progress` go on
  from one combination to the next. In the library, `Problem.Links`:
  `Check` refuses a schedule that meets two groups of a link and names
  them; `Evaluate` gives the scores of the problem without its links;
  `Clean` keeps, of a schedule to start from that meets two groups, the
  group with the most fixed interviews, then the most interviews, gives
  the link as the reason of what the link alone leaves out, and describes
  what it keeps for the problem as it is; `Search` starts from what
  `Clean` keeps; `Schedule.Remaining` keeps the links.

### Changed

- **The prompts for an AI say to write `one-of`** (`prompt/en.md`,
  `prompt/fr.md`) where they said to write a file for each train.

## [0.66.0] - 2026-12-26 "Bilbo Baggins" 💍

A recruiter says where their days start and where they end: there and back
again.

### Added

- **`starts-at` and `ends-at`, on a recruiter**: the place they are at
  when their day starts, and the one they are at when it ends, a place for
  every day (`ends-at: Hotel`) or a place by date (`starts-at:
  {2027-12-14: Hotel}`, the other days having none). A journey was only
  counted between two interviews: nothing brought the group of a trip back
  to its hotel at night, and the day ended wherever the last visit was;
  the way round it was a required candidate at the hotel, with a window to
  guess. With `starts-at`, an interview at a place starts no sooner than
  the journey from there after the start of the recruiter's day; with
  `ends-at`, it is over by the journey to there before its end. The day of
  a recruiter runs from the first time they are available that day to the
  last one, within the hours of the period, whatever the hours off in
  between; a break of the period (`breaks`) is no time off of theirs, and
  the day starts with it when it opens the day. Everybody of an interview
  is held to their own place. An interview without a place is held on the
  way, and is under neither. The place is one to link like those of the
  candidates (`travel`), and a file that does not is refused the same way.
  Nothing is counted between the place an evening ends at and another one
  the next morning starts from: the file says the recruiter is there. A
  place by date in a file without dates is refused, as an availability by
  date is. In the library, `Recruiter.Bases`, by day of the period;
  `Check` refuses a schedule that breaks either, and says which journey is
  missing.
- **A meeting out of reach for a journey alone is said so.** When the
  hours of a meeting do meet and the journey from where a recruiter of it
  starts the day, or to where they end it, is all that forbids it, the
  program no longer says only that they are never free together long
  enough, which sends one looking at hours that do meet: it says that they
  are not once that journey is counted, and names the two keys. It says so
  for that meeting and no other: hours that never meet are still said as
  such, beside a place or not. In the library, `Schedule.OutOfReach` lists
  those requests, among the impossible ones. An interview of a schedule
  to start from (`-start`) dropped for such a journey is dropped with the
  journey as its reason.
- **`-check` reads the two keys.** A place given for a date outside the
  period, or for a day without interviews, is read and dropped, and said
  so, as the hours of an availability are; and a place is said to change
  nothing when no candidate is met at one.

### Changed

- **The trip of the examples sleeps at its hotel by two lines**
  (`example/trip.yaml`, `example/fr/trip.yaml`): the group ends its first
  day at the hotel and starts the second from it. The required meeting at
  the hotel in the evening, which was the way round, is gone; the lit
  streets are open until the day ends, and the line is what brings the
  group back in time. The prompts for an AI (`prompt/en.md`,
  `prompt/fr.md`) say to write the two keys where they said to add a
  candidate for the way back.

### Fixed

- **The places `-check` counts are all the places somebody is at.** The
  note on the places that no journey names, and the doubt on a default
  that is never consulted, only looked at the places of the candidates. A
  place of an alternative of a choice, of a panel, or one a day starts
  from or ends at, linked to the others by the default alone, was left out
  of the note; and `-check` could advise to take out a default that the
  file needs, after which it was refused.

## [0.65.0] - 2026-12-26 "Trafalgar D. Water Law" ⚕️

The search can start with half of the candidates, then half of the rest.

### Added

- **A growing start, among the settings of a profile of the moves**
  (`grow-start: true` in a profile file, off by default), for the problems
  of twenty candidates or more. From an empty schedule, the first half of
  the candidates, in the usual order of the construction, is placed and
  refined, and the search moves them alone for a stage: the others are
  held out, and no move places them. Half of those held out then come in,
  each at the first place found, for another stage, and so on; all of them
  once fewer than a tenth of the candidates are held out. The stages take
  the first quarter of the budget, moves or time, shared equally between
  them: the budget of the search, or of its first phase when it has
  several (a coarse grid, a replanning); in the library, without either, a
  stage lasts a hundred moves for each candidate in play. A stage ends
  sooner when nothing gets better for the time of the patience, or when
  the schedule of those in play is at every bound. Everybody is in play
  before the search returns, whatever ends it, and nothing is told nor
  proven before: a schedule of some of the candidates is not one of the
  problem. Nothing changes with fewer than twenty candidates, nor when the
  search keeps an interview of a schedule it starts from, fixed or not;
  where it applies, the long start, asked too, is not made; the default
  profile does not have it, and its schedules are those of 0.64.0. In the
  library, `Profile.GrowStart`.
  Measured before it was given a name among the profiles built in, on
  generated problems of small, middle and large size, with paired seeds
  and a protocol written first, it gave no better schedules than the
  usual start in the same time, and worse ones on some problems of middle
  size: the quarter of the time spent on a part of the candidates was not
  made up by where the search then started from. It is then no profile
  built in, only a setting to try on one's own problems.

### Fixed

- **A search sees its time limit under WebAssembly.** The deadline of a
  context is a timer, and nothing preempts a loop there: a search that
  neither waits nor allocates never handed the processor over, the timer
  never fired, and a search given a time limit and nothing else never
  ended. The demo gives a patience with its time limit, which reads the
  clock, and ended by it; a program using the library with a deadline
  alone did not. Under WebAssembly the search now reads the clock against
  its deadline. Elsewhere nothing changes: the timer fires as it did.

## [0.64.0] - 2026-12-25 "Arthur Herbert Fonzarelli" 👍

The progress of a search goes one way, and so does what it returns. No
file changes, and no schedule does where the search did not return worse
than it had found.

### Fixed

- **A report is never worse than the one before.** A replanning searches
  by turns on the objectives that come before the changes, then on all of
  them, from the best schedule of the turns with the candidates left out
  placed again. When leaving a candidate out pays — the meetings are not
  the first objective —, that start is worse than what the turns told, in
  the order of the objectives: the first one on which the two differ had
  gone back. It was told all the same, as progress. It is no longer told.
  A report where a later objective goes back for an earlier one to improve
  is a better one, and is told as it always was.
- **A search never returns worse than a schedule it found.** With a few
  moves, the search on all the objectives ended on that start, below the
  schedule the turns had handed it. And the search on the fine grid, which
  follows a coarse one when a pause is shorter than the interviews, ended
  below the schedule of the coarse grid, replanning or not. The search now
  returns the best schedule of its phases, the same whether anybody
  listens to its progress or not; one taken back from an earlier phase
  comes as that phase had it, without proofs or bounds. A schedule given
  with `-start` is not a phase: with one or two moves the search may still
  end below it, which the documentation now says.
- **The last schedule told has the scores of the result.** A schedule told
  by the coarse grid or by the turns comes without proofs or bounds, which
  only hold for the search that follows; when that search ended on the
  very same schedule, it returned it with its bounds and did not tell it
  again. It now tells it once more, last, with them:
  `SearchOptions.Progress` and the demo end on what the search returns,
  bounds included. `-progress` and `-progress-json` print no bounds, and
  their last line may then repeat the scores of the one before.

## [0.63.0] - 2026-12-25 "Dr. Emmett Brown" 🚂

The program and its guides say what to write, where a file went wrong
without a word.

### Changed

- **The doubt of a maximum gap names the step to write.** When `max-gap`
  is no multiple of the step written, the candidates wait less than it
  says; when it is shorter than the grid, they do not wait at all: with
  interviews of an hour and `max-gap: 30m`, every hour is a start and
  nobody waits. `-check` said so; it now ends on the step that holds the
  gap, `write a step that divides both, such as 30 min`. When `min-gap` is
  off the step as well, the two doubts name the same step, which answers
  both. Where there is none to name, the doubt says so: a gap that is no
  whole number of minutes, which no step holds, and a step so fine over
  the period that the search would refuse it. The grid still does not take
  a maximum gap in on its own: a finer one has more starts to try, for a
  gap most schedules do not need.
- **`-check` tells an availability that lists only days off.** By date, a
  person is away on the dates that are not listed: `2027-03-08: none` alone
  makes them away for the whole period, where one meant that day only. The
  doubt says to list the days they are there, for a recruiter, a candidate
  or a jury met by its name; an availability by date that lists no day at
  all, `{}`, is told too.
- **The trip of the examples takes its trains at their hour**
  (`example/trip.yaml`, `example/fr/trip.yaml`). A journey is a length and
  no timetable: by itself it let a visit of the first town be planned
  between the two trains of the second day, as if a train nobody took had
  brought the group back. The train out is now three candidates, each
  pinned by a window of its own length — the platform, at the station it
  leaves from; the ride, with no place; getting off, at the station it
  arrives at —, the train home the first two, the arrival of the first day
  is one too, and each town is a recruiter, there between the two trains
  and met by every visit of that town. The steps of a train are written
  five minutes apart, the pause of the group: at once, they could not
  follow one another, which `-check` does not see and the search ends on,
  `required, and left out of the schedule`.
- **The prompts for an AI say it too** (`prompt/en.md`, `prompt/fr.md`):
  the train in three candidates, the recruiter of each town, a place for
  every meal (without one it is had on the way), the return to the hotel as
  a candidate at the end of the evening, and one file for each train when
  there is a choice of trains, which does not tie a departure to its
  arrival.
- **`recruiter-idle-max` says what it counts**: the free time inside the
  day of the recruiter who has the most of it, all their waits of that day
  together and not the longest of them. The objective is what it was; its
  descriptions read as if it were the longest single wait.

## [0.62.0] - 2026-12-25 "Mrs. Penelope Puff" 🐡

The search can start as if every meeting lasted the longest one.

### Added

- **A long start, among the settings of a profile of the moves**
  (`long-start: true` in a profile file, off by default), for the problems
  whose meetings do not all last the same. From an empty schedule, a first
  greedy plans every candidate as if each meeting lasted as long as the
  longest one, on the grid of the problem; the meetings then get the
  lengths they have. In the usual order of the construction, a candidate
  keeps the starts found so or, when their interviews are now too far
  apart for `max-gap`, has each brought forward as late as that gap allows,
  the same day; one whose plan holds neither way is placed as usual, at
  their turn, and so are the required candidates, first and whatever plan
  they had. The usual refinement follows. Nothing changes when
  every meeting lasts the same, nor when the search keeps an interview of
  a schedule it starts from, fixed or not; the default profile does not
  have it, and its schedules are those of 0.61.0. In the library,
  `Profile.LongStart`.
  Measured before it was given a name among the profiles built in, on
  generated problems of two and three lengths, with paired seeds and a
  protocol written first, it gave no better schedules than the usual start
  in the same time, and worse ones on some problems where everything fits
  and the gaps are free: the interviews it spreads take more recruiter-days
  than the search brings back. It is then no profile built in, only a
  setting to try on one's own problems.

## [0.61.0] - 2026-12-20 "Winston Wolfe" 🧹

Four defects of the progress, of the replannings and of their budget,
fixed.

### Fixed

- **The same scores told twice**: a schedule the search keeps for its own
  criteria, finer than the objectives, was told with the scores of the one
  before it, and so was the last schedule of the coarse grid, with several
  workers. Each report along the way now has scores of its own, or new
  proofs. The last schedule told is still the one the search returns: when
  it ends on another one, another worker's or one with the scores told
  last, it tells it then, the only report that may repeat the scores of
  the one before.
- **A replanning with several workers was not the same run after run**:
  after the turns on the objectives before the changes, the schedule the
  search on all the objectives goes on from was chosen among the schedules
  told, in the order the workers happened to tell them. It is now the
  best on all the objectives of every schedule every worker finds and, of
  two as good, the first worker's: the same seed and moves give the same
  schedule, as everywhere else. With one worker, the schedules are what
  they were, but in rare replannings where a turn after the first finds a
  schedule as good on the objectives before the changes and better on the
  others: the turns left it aside, and now go on from it.
- **A schedule told was not the listener's alone**: in a replanning, the
  schedule told during the turns was the one they went on from, and a
  `Progress` that changed it changed the search. It is now a copy, as the
  others are.
- **The budget of a replanning overrun**: when no turn on the objectives
  before the changes gave a schedule to go on from (a required candidate
  who can no longer be held), their moves were not taken off the budget,
  and `-iterations 600` made 900. They are now, as when a turn gives one.

### Changed

- **In a deep run, a best schedule off the grid of the search is a miss, no
  longer a failure**: the exhaustive search of the tests starts the
  interviews on the half-hours, and the search on the coarsest grid that
  divides the lengths and the windows of the problem, every hour when all
  of them are whole hours. A maximum gap of 30 minutes, which is not part of
  the grid (`-check` says so), can then make the best schedule start on a
  half-hour: the search, started again from it, dropped the interviews off
  its grid, as it says it does, and the deep run took it for a schedule
  given up (issue #97). The best schedule is now searched again on a grid
  that holds it, where a search that gives it up still fails, and the miss
  is counted with the others, noted as one whose best schedule is off the
  grid. Nothing changes in the search.

## [0.60.0] - 2026-12-20 "Major Boothroyd" 🔧

The search can search another way: a profile of its moves, for a kind of
problem.

### Added

- **Profiles of the moves**: a profile is how the search searches — which
  moves it draws and how often (re-timings, waves, exact re-timings, Kempe
  exchanges, swaps, reassignments, chains of places, recompositions, cuts),
  and how it accepts, shakes and rebuilds (the late acceptance history, the
  stall and its shake, the noise, the size of a ruin) — never what the
  schedule must hold. `-move-profile` picks one built in (only `default` for now: the
  profiles measured for forums, fairs with choices and candidates with many
  interviews did no better than it);
  `-move-profile-file` reads one from a file, YAML or JSON, which changes
  only the settings it gives on its base. In the library, `Profile`,
  `DefaultProfile`, `Profiles`, `ProfileNamed`, `SearchOptions.Profile` and
  `config.ReadProfile`. Without one, the search goes by the default
  profile: a seed gives the same schedule as before.
- `-exact`, `-kempe`, `-cut-from` and `-retime`, when given, go over the
  profile; left out, the profile decides.

### Changed

- Each release has a name of its own, which a test now checks against the
  changelog: a patch only keeps the name of the release it patches.

## [0.59.0] - 2026-12-19 "Jocasta Nu" 📜

Every move of the search is declared in one registry, and its work can be
counted.

### Added

- **`-moves`**: once the search is over, prints what each kind of move
  did, summed over the workers and the phases of the search: how many were
  tried, made, kept, kept and better than the schedule before, and how
  many gave a new best schedule. In the library, `SearchOptions.Moves`
  receives the same counts (`MoveCount`), even when `Search` then refuses
  its schedule for a required candidate left out. It changes nothing in
  the search: a seed gives the same schedule with it and without.

### Changed

- The moves of the search are declared in one registry, each with the
  problems it suits: the moves drawn on a share of their own are drawn in
  its order, the others still chosen by what they lately brought, and a
  move that does not suit a problem is never drawn, as before. The
  schedules of a seed are the same.

## [0.58.0] - 2026-12-19 "Robin of Locksley" 🏹

A recruiter who is full goes to the candidates who need them most.

### Added

- **Chains of places**: when a candidate misses a recruiter they score
  better because the recruiter holds the most of their meetings
  (`max-meetings`), the search gives them the recruiter along a chain: a
  candidate who holds that recruiter takes instead, at one of their times,
  the same one or another, an alternative they score as well or better,
  of a recruiter with room, or full too and so on, up to one with room —
  an ejection chain (Glover, 1996). No candidate on the way holds a worse
  score for that choice, and no recruiter goes beyond the most of their
  meetings; what else changes, a recruiter left under their least, a
  wait, the objectives weigh. Drawn only on problems with scores and a
  maximum of meetings, so that the moves of the others stay what they
  were.

## [0.57.0] - 2026-12-19 "Speedy Gonzales" 🐭

The search makes the same moves in less time: from a fifth to nearly half
less on the examples of the repository, the schedules the same.

### Changed

- **Faster search, the same schedules**: with the same seed and the same
  moves, the schedule found is the same, byte for byte, in less time — on
  the examples of the repository, `tour` 46 % less, `jobfair` 31 %,
  `mentoring` 22 %, `problem` 20 %, the others about 5 %. In the same
  time, the search makes that many more moves. Found with the profiles of
  0.56:
  - the check of a candidate's plan (`fits`), which most moves only ask
    yes or no, no longer writes why not, nor copies the interviews it
    checks;
  - the time a recruiter needs free around an interview, for their gap
    and journeys, is looked up in a table rather than searched, and only
    their busy slots are visited;
  - the node of a placement, compared on every objective, is no longer
    copied at each comparison;
  - the plans a reassignment tries, and the rows of the Hungarian method,
    use buffers of their own.
- The profile the command is built with (`default.pgo`) is written again
  for the new search.

## [0.56.0] - 2026-12-19 "Frank Black" 👁️

The command tells where a run spends its time and its memory.

### Added

- **Profiles**: `-cpuprofile cpu.prof` writes a CPU profile of the run,
  from the reading of the problem to the writing of the schedule, and
  `-memprofile mem.prof` a profile of the memory allocated, after a
  collection, as `go test -memprofile` does; `go tool pprof` reads both,
  `-http=:8080` with a flame graph. They are outputs of their own, never
  the problem file, the plan to start from nor another output; their files
  are created before the run, which a path that cannot be written stops at
  once, and written at its end, interrupted or not, with the same exit
  code (a profile that fails is said on the standard error). Not in the
  demo, which has no disk to write them to.

## [0.55.0] - 2026-12-18 "James Arthur “Jamie” Madrox" 👥

A recruiter may hold several interviews at once, each at a desk of its own:
a company that came to a job fair with several representatives.

### Added

- **Desks**: `desks: 2` on a recruiter (`planning.Recruiter.Desks`) lets
  them hold up to two interviews at once, each at a desk of its own, with a
  candidate of its own, from its own start to its own end. Each desk has
  the recruiter's availability, gap and duration; a candidate meets the
  recruiter once, at one desk, by `meet` or `choose`, and `min-meetings` and
  `max-meetings` count the meetings of all the desks. For the objectives on
  the recruiters' days, each desk is a day of its own. Such a recruiter
  meets their candidates alone: of no joint group, panel or team, without
  `capacity`, never a guest nor along with a jury, not in a meeting of
  several (`meetings`), not asked by a candidate who meets everybody
  together (`together`), and not with `recruiter-fair-share`. `changes`
  and `changed-agendas` compare the recruiters, not their desks.
- **The desk of each interview** (`planning.Interview.Desk`): `Acme (desk
  2)` in the output, `desk: 2` in the plan, a column `desk` in the table
  when a recruiter has desks, a row per desk on the board of the demo. The
  desks of a recruiter are numbered in the order of their first interviews,
  those of a fixed interview keeping theirs; cleaning a plan to resume
  keeps its desks. In a plan to resume (`-start`), an interview without a
  desk takes the first one free for it, gap and journeys included, once
  those with a desk are placed; `desk: 1` is the only desk of a recruiter
  at one, as in a plan written when they had more.

### Changed

- **The description for citing the software** (`CITATION.cff`,
  `.zenodo.json`) names what it schedules beyond job interviews: job
  fairs, thesis defences before a jury, business-to-business meetings,
  visits; with the keywords `meeting scheduling`, `thesis defense
  scheduling` and `B2B meeting scheduling`. A test checks that both files
  give the same summary, as they gave the same keywords.

### Fixed

- Two interviews at once were told apart by the names of their
  recruiters; they are told apart by the recruiters themselves.

## [0.54.0] - 2026-12-18 "Will Hunting" 🍎

The search gives the interviews of a few recruiters back to their
candidates the best way at once, by the method it already uses for the
best each candidate could have.

### Added

- **A reassignment move**: on a problem with scores, and `preferences` or
  `regret` among its objectives, the search draws two to four recruiters,
  frees the interviews candidates hold with them by a choice, and gives
  them back to the same candidates the best way at once, by the Hungarian
  method (Kuhn, 1955) — the scores first, or the regrets first when
  `regret` comes before `preferences`. Each candidate takes one of the
  interviews freed, or one at a time its recruiter has free, and each
  recruiter keeps as many meetings as before. Three candidates or more may
  move round, as no exchange of two can make them: a very large-scale
  neighbourhood searched exactly (Ahuja et al., 2002), the assignment then
  checked as a whole. It takes 24 candidates and 32 free times of each
  recruiter at most, drawn among more, so that a try stays cheap on a large
  problem. Other problems are searched as before, a given seed giving the
  same schedule.

## [0.53.0] - 2026-12-16 "Ghostface" 📞

Candidates may choose their interviews among recruiters, with the scores
they give them, and recruiters may hold some meetings and no more: the
interview assignment problem of CSPLib (problem 062).

### Added

- **`choose`** on a candidate: `{count: 3, among: {Acme: 1, Bolt: 3, Coil:
  2, Dyna: 5}}` makes three interviews, each with a different recruiter of
  `among`, whichever suit the schedule; the numbers are the scores the
  candidate gives them, from 1, the best, to 99 (`regret` counts 256 regrets
  at most: a scale of five or ten is plenty), and without them `among` is a
  plain list. A candidate may have several groups, in a list, and `meet`
  besides, without the recruiters of `choose`.
- **The objectives `preferences` and `regret`**: the sum of the scores the
  candidates get, a choice not held counting its worst score; and the
  lexicographic minimax of the regrets, what each candidate gets above the
  best they could have, the worst served first (Luss, 1999). The least sum
  of each candidate is found by the Hungarian method (Kuhn, 1955), and
  `preferences` is proven when everybody has theirs.
- **`max-meetings` and `min-meetings`** on a recruiter, with the objective
  `recruiter-shortfall`: the most meetings held with them, a rule, and the
  fewest, which the objective asks for — first, it makes the minimums rules
  wherever they can be kept.
- **`-show-scores screen|csv|both`**, and a box in the demo: the scores, a
  column of the output and of the table of `-csv`, with the regret of each
  candidate below their best. None by default: the scores are the
  candidates' own, and no plan file ever holds them — only the values of
  the objectives, summed over the candidates.
- **An exchange move**: two candidates exchange the alternatives of their
  choices, and their times, which leaves every recruiter's day and every
  count as it was. Taking a candidate away from a company at its minimum,
  and putting them back, sends them to that company again; the exchange is
  what changes who meets whom there.
- In the library: `planning.Request.Score`, `planning.Recruiter.MaxMeetings`
  and `MinMeetings`, `planning.MinPreferences`, `MinRegret` and
  `MinShortfall`, `Problem.Regrets`, `Problem.ScoresOf`, `Score.Regret`, and
  `config.WriteCSVWithScores`. Several choices of a candidate outside
  meetings may now share recruiters, each met once at most: `Check` refuses
  a schedule that holds the same recruiter for two of them, and `Validate` a
  choice that names one twice.

## [0.52.0] - 2026-12-16 "Rumpelstiltskin" 🧵

A meeting may have a name, which a plan file writes and reads back: the
interview it names holds that meeting, whatever else is alike.

### Added

- **`name` on a meeting** of `meetings`, such as `{with: [Host, Camera],
  duration: 1h, name: shoot}`: it tells the meeting apart in a plan file,
  and nowhere else. A candidate has one meeting of a name, its copies
  (`times`) aside; two are refused, with the lines of both.
- **`meeting` in a plan file**: an interview that holds a named meeting
  says its name, and reads back as that meeting, without the reading by
  the people, the ranks, the times and the rooms that tells apart those
  without a name — a rehearsal and a shoot of the same people for as long
  are no longer read by the order of the problem. Of a candidate whose
  interviews give names, an interview without one holds no named meeting.
  A name the problem file no longer has is read as a recruiter who is no
  longer in it: the plan of a fixed candidate is rejected with an alert,
  that of another dropped with a note. Plans without names read as before.
- `planning.Request.MeetingName` carries the name; the search makes nothing
  of it. `Validate` refuses a meeting with two names, and a name on a
  request outside meetings.

### Fixed

- **A recruiter without a name in a plan file** (`recruiters: [" "]`) is an
  error of its line: it was read as no recruiter at all, and the
  candidate's interviews went without a word.

## [0.51.1] - 2026-12-16 "Harry Tuttle" 🔧

A fix: nothing the program plans, writes or says changes.

### Fixed

- **The tests pass on macOS** (#81). The sh of macOS is bash 3.2, of
  2006, which cannot read a `case` inside `$( )` whose patterns do not
  open with their parenthesis: `scripts/versions.sh`, the weekly watch of
  the versions, could not be read there, and its two tests failed on every
  Mac. Every pattern of the scripts now opens with its parenthesis,
  `(v[0-9]*)`, which every shell reads, and a test keeps it so.

### Changed

- **The tests also run on macOS** in the checks of every change, all of
  them, so that what only macOS refuses is seen before it is merged.

## [0.51.0] - 2026-12-16 "Charles Francis Xavier" 🧠

The shares of `fair-share` and of `recruiter-fair-share` are proven far
more often: the search now knows the best a schedule can give, share by
share, in two stages.

### Added

- **The share of each, alone.** A candidate who gets all they can get
  alone, everybody else aside, holds a share no schedule beats; so does a
  recruiter who holds every meeting asked of them that some interview can
  hold (a meeting of an organisation once, whichever delegate holds it).
  The criteria of the shares count them, and a share they reach is proven.
  A candidate whose plan is kept as it is counts in none of them, as the
  search counts them apart.
- **The shares of all, together.** Times left aside, the meetings asked
  make a network of capacities: each candidate holds no more than their
  time allows, each recruiter serves no more than theirs, and the rooms,
  when they are counted, hold no more sittings at once than there are
  rooms, a sitting taking one room however many sit in it. The evenest
  sharing of that network, found one meeting at a time for the least
  served, is at least as even as that of any schedule (after the
  lexicographically optimal flows of Megiddo, 1974, and Fujishige, 1980;
  in whole meetings, by marginal allocation, Federgruen & Groenevelt,
  1986). The
  shares a schedule reaches with it are proven. A forum whose rooms are
  few, where the rooms rather than anyone's time decide who gets what, is
  now proven share by share; so are recruiters who share candidates short
  of time. The network depends on the problem alone, and is worked out
  once for all the workers; it is left out while interviews are kept as they are,
  and, for the recruiters, with an organisation.
- These bounds hold only while the criteria before them are at their best:
  they prove, and stay out of the `bound` of the scores, as those of
  `recruiter-load` do.

### Changed

- The tests hold the bounds of the shares, which no score shows, against
  the best schedule there is, and not only what the search finds: a bound
  that is too tight proves nothing wrong as long as the search finds the
  best, and is caught all the same.

### Fixed

- The tests: the exhaustive search gives a meeting the length of the
  options when nobody gives it one; it gave it none, and found only the
  empty schedule of a problem without lengths of its own.

## [0.50.1] - 2026-12-16 "Tom Cutler" 🧽

A version of cleaning: nothing it plans, writes or says changes.

### Changed

- **Starting from a fixed plan of hundreds of candidates is quick again.**
  Each interview of the plan was checked with what each request stands for
  counted afresh, for every candidate added: starting from a plan of 300
  candidates with ten meetings each took fifty seconds before the search
  began, and now takes five.
- **A pull request plays a third of the comparisons with an exhaustive
  search** (`DEEP_FEW=3`): its checks take about half the time. The pushes
  on `dev` and `main`, the weekly run and the deep run play them all.
- The tests: the winner of the workers that end on the same score is
  chosen by a function of its own, tested without a race of goroutines,
  which one processor could not show; the test of the outputs writes in a
  folder of its own, whatever breaks; a candidate met by twenty recruiters
  together reads back from a plan at once.

## [0.50.0] - 2026-12-15 "Angus MacGyver" 📎

### Changed

- **Go 1.27.5**, the version with the latest security fixes of Go; none of
  them is in what the program uses, which has no network. The lint job
  uses golangci-lint v2.16.0.
- **A name is one whatever its accents are made of**: "Léa" typed with an
  é, or with an e and its accent, is the same recruiter or candidate (the
  names are composed to the form NFC of Unicode, with `golang.org/x/text`,
  which the module had already, and now uses directly). So is the name of
  a choice (`choice: café`), whose spaces are trimmed and collapsed as
  those of names are.

- **Ctrl+C makes the command exit with code 130.** The best schedule found
  so far is printed and its files written as before, but the exit code no
  longer says 0: a script that sends the plan on can tell a search cut
  short from one that ran to its timeout or its patience. It comes before
  the code 2 of the alerts, which are of that schedule.
- **A period is a year at most**: 366 days, in the file (`from`, `to`) and in
  the library (`Options.Days`, `planning.MaxDays`). A longer one is planned
  in parts, one after the other.
- **`times` in a meeting is 64 at most**, the most interviews a candidate
  holds (`planning.MaxInterviews`), in the file and in the schema.

### Fixed

- **A plan is read back as it was written** (`-start`, `-fix-all`). A team
  met without one of its optional members, a jury brought along (`with`),
  a choice between juries: their interviews were read back holding nothing,
  or the wrong requests, and the plan of a candidate already convened was
  refused, an alert asking to convene them again. Each way an interview may
  hold the requests is now weighed: first by the availability of those it
  holds (a jury that sits only in the afternoon holds no interview of the
  morning), then by its length, then by its rank; and an interview outside
  meetings holds as few requests as bring its people, all of them for a
  candidate met together, a choice of theirs included. The interviews of a
  candidate are matched together, for the best in all, rather than each in
  turn taking the best for it: a jury of nine and a meeting of ten of the
  same people are both read back, whichever comes first in the problem. Of
  as good readings, the one that holds the most of what the candidate
  needs wins (a jury and its members met together, `joint-groups`), then
  one whose ranks follow the times. Meetings alike are tried once, which
  keeps a plan of a candidate with dozens of them, or of hundreds of
  candidates, quick to read. A meeting with a choice in it (`with: [Host,
  [Cam1, Cam2]]`) is read back too, which 0.49 never did. The plan writes
  the room of a jury of a choice whose juries sit in rooms of their own
  (`place: Room B`, or `place: ""` for the one without), which tells apart
  two juries of the same people in two rooms: one was read back in the
  other's room, silently. A plan that holds both of a choice says again
  that one is enough. A plan of 0.49 says no room: a choice between juries
  of the same people is read there as the first listed, as 0.49 read it,
  and a plan that then no longer holds is said so, its candidate planned
  again. A plan written by 0.49, without ranks, reads back as it
  did, its ranks told by the order of the interviews. Every example is now planned,
  written, read back and checked in the tests. The plan writes the rank of
  what an interview holds (`rank: 2`), which tells apart two meetings of
  the same people at two ranks.
- **The file of what is left (`-rest`) reads back.** A candidate served
  took their precedences with them only in the list of candidates, and the
  file was refused; a delegate who held a meeting for their organisation
  went, though still one of its members, and the organisation asked again
  for the meetings held. Only a candidate's own meetings now say whether
  they are served; an organisation keeps the meetings left to hold, and its
  delegates with it, and goes when it has held them all.
- **The scores of a plan file say their level** for `fair-share`,
  `recruiter-fair-share` (`share: 1/2`) and `recruiter-load` (`rank: 1`), as
  they did for `priorities` and `urgency`: the lines read as one objective
  over and over.
- **Two meetings of the same people at two ranks are no longer held in
  the order of the file.** The search took them for twins, whose order
  changes nothing, when nothing came before either: a meeting of rank 2
  was held after the meeting of any time, and could then come after rank
  3. A candidate whose one schedule had them the other way round was never
  served.
- **`Check` refuses a schedule without a required candidate**, as `Search`
  does: it only refused one where the candidate was partly served, and a
  required candidate with no interview at all went through. Along the way,
  the search no longer tells a schedule without its required candidates
  either: stopped early, the demo or `-best` kept a day without its train.
- **`urgency` counts the days left with the recruiters of the meetings**,
  and without the guests: the days a candidate and their recruiters are all
  available only looked at `meet`, so a candidate met in `meetings` alone
  had no deadline, and a guest who comes if they can shortened it.
- **The bounds count the interviews kept.** Searching from a plan with fixed
  interviews, the value of an objective counted them and its bound did not,
  so that the bound could be below what a schedule that keeps them reaches:
  `2/4, at most 3` where all 4 could be served. The bound now adds what
  they count, as the value does. A request held by a fixed interview is no
  longer listed among the impossible ones either.
- **A shared meeting of guests alone is held by nobody when nobody came.**
  Every delegate's copy was taken as held, being short of nothing: a
  schedule without it was refused, the meeting said held by them all. Such
  a meeting is no meeting the organisation needs, as a guest is none a
  candidate needs: the organisation is complete without it, in the scores
  of the search too, which asked for it; and an organisation that only
  invites needs nothing, and is never complete, where it was. So is an
  optional meeting with a team (`T: {optional: true}`) none the
  organisation needs.
- **A delegate's own choices and meetings are no longer mixed with their
  organisation's.** The copies of an organisation's meetings were numbered
  from 1 for each delegate, as their own are: a delegate who had a choice or
  a team of their own read as one choice of all the recruiters, or as
  meeting two teams at once, and the file was refused.
- **A meeting whose times all fall outside the day is never held.** The
  search read no time left as no constraint at all, and held it at any
  time, which `Check` refused: "the search built an invalid schedule".
- **What makes one jury** (for `panel-spread`): the people brought along in
  any order, and the times to the day. A jury of Monday morning was one with
  that of Tuesday morning, the same people written in another order made
  two, and no times left one with any time.
- **A step given needs to hold the lengths in use only**: a `step: 45m`
  where every meeting lasts 45 minutes was refused because of the default
  length of an hour, which nobody took.
- **An organisation is checked as a candidate is**: a name of its own, and
  no negative priority or days left.
- **The errors of the grid say whose time it is**: `1m30s is not a whole
  number of minutes (the length of the interviews of Ana)`, where they gave
  the time alone.
- **`-check` no longer says an optional team meeting is held for nothing
  under `fair-share`**, which counts it as a meeting asked for, and holds it.
- **A second document in a file is refused** (after `---`), rather than
  left unread, empty ones that open or end the file excepted (a file
  opened by `---` twice was read empty); and a YAML file written on one
  line in the flow style,
  `{recruiters: …}`, is read as YAML, where the start of JSON made it an
  error of JSON.
- **`duration: 0` is refused**, for the file, a recruiter or a candidate:
  it meant the default without a word, and leaving `duration` out is how
  the default is asked for. `{optional: yes}` says that optional is true or
  false, where the error spoke of ranks and durations.
- **An output never goes over the problem file or the plan to start from**,
  under its name or another (a link, another case of the letters):
  `-rest problem.yaml` wrote the rest over the problem, and two outputs
  could be one file. The plan of `-start` is still written again with
  `-out`.
- **A release is built only from a tag that is the version of the program**
  and has its section in the changelog (`scripts/checkrelease.sh`); the
  notes are no longer made up from the commits when the section is
  missing. The zips are built and tested by a job without any right to
  write, and published by another.
- **The place of one of a choice is read as the other places are**, its
  spaces trimmed and collapsed: `' Old  town '` was not the `Old town` of
  the journeys, and nothing linked it.
- **In the table (`-csv`), an interview that ends at midnight ends at
  24:00**, as in the plan, and no longer at 00:00 of its date, before it
  starts.
- **A duration longer than a year is refused**: a number of minutes large
  enough went round to a negative duration.
- **`-check` takes the breaks out of a candidate's free time**: free from
  nine to noon with a break at half past ten, a candidate asked for three
  hours in a row cannot be served, which went unsaid.
- **`-check` reports a date of `closed` that was closed already**, a day of
  the week `weekdays` leaves out: a holiday listed on a Saturday is more
  often the Friday mistyped, which stays open. The dates outside the period
  are left alone.
- **The demo selects the line of an error in the right editor**: an error
  of the plan to start from selected the line of that number in the
  problem.
- **`-check` says that `fair-share` has nothing to share out** with the
  optional members of a team the candidate needs, too: the meeting with the
  team counts once, whoever comes.
- **The same seeds give the same schedule with several workers** and the
  progress told (`-progress-json`, `-best`, the demo): of the workers that
  end on the same score, the one told last won, whichever had finished
  first. The first of them wins now, and is told last when it was not.
- **The search no longer checks the whole problem again for every better
  schedule it tells**, which `Evaluate` now does: it took twice as long on
  large problems, the progress waiting on it.
- **An index out of range no longer makes the check panic.** A request with
  no team in a meeting with a team, whose recruiter is unknown, or an
  unknown candidate who meets a panel at two ranks, made `Validate`, `-check`
  and the search panic instead of naming the request. Every index of the
  requests is now checked before anything reads it.
- **`Evaluate` checks what it reads**: the problem as `Validate` does, and
  the indexes of the schedule, rather than panicking on an interview of an
  unknown candidate, request or recruiter. A schedule that breaks the rules
  is evaluated as before.
- **`Validate` refuses a candidate with more than 64 interviews**, which only
  the search did.
- **A period to `9999-12-31` no longer makes the file reader run for ever**:
  the day after it, `10000-01-01`, came before it in the order of the dates,
  and the list of the days never ended. The length is checked first.
- **`times: 1000000000` is refused** instead of filling the memory.
- **`earliest` and the other sums of times no longer overflow.** Over a long
  period, the ends of some three hundred interviews added up past what a
  duration holds, and `Evaluate` returned a negative value; they are now
  added up in minutes.
- **The demo no longer says "Searching…" for ever** when the engine fails,
  in the call or in a goroutine of the search: the error is shown, and a
  new planner started, the best schedule shown so far kept. Stopped while
  it checks the file, the page no longer shows the next schedule as a
  report.

## [0.49.0] - 2026-12-14 "Phoenix Wright" 👉

### Added

- **`recruiter-load` can be proven.** The line says `proven optimal` when
  the objectives before it are proven and no schedule that does as well on
  them loads the recruiters less, the most loaded first. The work nobody
  else can do is counted to each recruiter: what every plan of a candidate
  takes of them, among the plans that hold what the objectives before the
  load make the candidate hold. The work several can do — a choice such as
  `[Sam, Tom]`, a team met by any one of its members — is shared out as
  evenly as it can be, the times left aside, which is an optimal
  semi-matching (Harvey, Ladner, Lovász & Tamir, 2006). A recruiter who
  receives several candidates at once is counted by their seats, and the
  interviews kept from a schedule to start from as they are. In
  [example/assessors.yaml](example/assessors.yaml) with `recruiter-load`
  after `priorities`: `recruiter-load   4h30: 1, 2h15: 3   proven optimal`.
  Where the times get in the way of that sharing, or an interview would
  have to be cut between two recruiters, among other cases where the bound
  is not reached, the line stays `not proven`. In
  the library, `Score.Proven` says it rank by rank, and `Score.Bound` stays
  nought for a load: its bound only holds for the schedules that do as well
  on what comes before.
- **`-check` names the objective that keeps every meeting away.** No
  schedule does better on `interviews`, `recruiters`,
  `recruiter-half-days`, `recruiter-places`, `recruiter-visits`,
  `recruiter-span`, `recruiter-load`, `candidate-stay`,
  `candidate-day-end`, `earliest`, `day-end` or `span` than the one that
  holds nothing: listed before every objective that holds the meetings, any
  of them leaves the schedule empty, as `[recruiter-span, meetings]` did
  without a word. `-check` says so for the twelve, where it only knew
  `recruiter-load`, and also when what comes before holds nobody in the
  file at hand: `urgency` where no candidate has days left, `guest-time`
  without a guest, `team-members` without a team. When only `guest-time`,
  `team-members` or `recruiter-fair-share` comes before, it counts the
  candidates that nothing asks for, who are met only where it costs
  nothing. The waits, the breaks and the idle time are left alone:
  interviews held one after the other cost them nothing.

### Changed

- **`recruiter-idle`, `recruiter-idle-spread` and `recruiter-idle-max` are
  written as times**, `10h30` where the output had `630`, and
  `-progress-json` gives them the unit `"minutes"` where it said `"count"`
  of what were minutes already: the page of the demo writes them as times
  too.
- The doubt of `-check` about `recruiter-load` before the meetings is the
  one above, and reads accordingly.
- **A `step` is a whole number of minutes.** `step: 90s` was accepted, and
  counted as one minute a slot where the times are counted in minutes:
  the bound of the candidates served came out at one where two could be
  held. Every other time and duration was a whole number of minutes
  already; the step now is too, and anything else is refused.
- **A negative `Patience`, `Iterations` or `Workers` is refused** by the
  library: a negative patience stopped nothing, and the search ran on for
  ever.

### Fixed

Scores said `proven optimal` that a schedule beats, found by a review of
0.48 and by reviews of the code. Each case is now a test, and the
exhaustive comparisons check every bound against the best value of its
objective over every valid schedule, where they compared it with the best
schedule in the order of the objectives only.

- **A recruiter met on their own and in a jury they sit in**, both in one
  interview, had their time counted twice in the bound of the candidates
  served: two candidates whom the hours held were said to be one at most,
  and a schedule holding one was proven optimal. A recruiter in two
  meetings of a candidate is now counted on the candidate's plans, once
  per interview.
- **The defences kept from a schedule to start from were left out of
  `panel-spread`**: the juries looked even with the defences planned
  alone, and a schedule moving a defence to the busier jury was proven
  optimal.
- **An interview kept off the grid** — from half past nine, on a grid of
  hours — takes whole slots inside the search, where `Evaluate` counts its
  times: a break after it could be counted away, and the breaks proven at
  one where nought was possible. The objectives counted on the slots are
  never said proven while such an interview is kept: the spans, breaks and
  idle times of the recruiters, their half-days and visits, `day-end` and
  `span`, and, to be safe, the waits, breaks, stays and day ends of the
  candidates, `earliest` and `guest-time`. `recruiter-load` was counted to
  the minute already.
- **An organisation whose meetings are all held by interviews kept** was
  complete in the score and impossible in the bound of `complete-candidates`,
  `priorities` and `urgency`: a schedule a candidate short of the best was
  proven optimal.
- **The copies of a meeting of an organisation may differ** between its
  delegates, a guest in one of them: the bound of `meetings` counted the
  first delegate's copy, and could be below what a schedule held. It
  counts the fullest copy.
- **A jury member also met on their own**, by the same candidate, kept no
  gap (`min-gap`) or journey between those two interviews of theirs: the
  search built a schedule its own check refused, and stopped on an error.
- `-check`, on what is new above: a required candidate silenced the doubt
  about an objective that holds nothing, the candidates served counting
  them although they count nobody required; `changes` and
  `changed-agendas` silenced it without a schedule to compare with, where
  they count nothing; the waits and breaks of the candidates silenced the
  count of the candidates left out, although another candidate does
  nothing for them. `Problem.Doubts` returns nothing for a problem that
  does not hold together, as it says, where it could panic.

## [0.48.0] - 2026-12-13 "Samuel Vimes" 🥾

### Added

- **`recruiter-load`**, `MinRecruiterLoad` in the library: the work shared
  out between the recruiters. It minimises the time the most loaded
  recruiter spends in interviews, then the time of the next, and so on down
  to the least loaded — the lexicographic minimax of Luss (1999) on the
  recruiters' time, one score per recruiter (`Score.Rank`), shown as one
  line: `recruiter-load   2h00: 1, 1h30: 3`. It tells schedules apart where
  there is a choice of who does the work: a choice such as `[Sam, Tom]`
  goes to whichever has the least to do, a team met by any one of its
  members sends the least loaded, and when not every candidate fits, of the
  ways to serve as many it takes the one that spares the busiest
  recruiters. The load is the time the interviews of a recruiter take over
  the whole period, as a guest or in a jury like any other; a sitting of
  several candidates counts its time once, and how long a recruiter is
  there does not matter. Every interview is a load, so it is listed after
  the objectives that hold the meetings: before them the lightest schedule
  holds nothing, and `-check` says so. Out of the default order.

### Changed

- **The weekly deep run plays in four parts side by side**
  (`.github/workflows/deep.yml`, `scripts/deep.sh`), each on its machine
  with a quarter of the 2,000 problems of every test, and a last job reports
  for them all. Seven versions had each added comparisons with an exhaustive
  search: one machine went through them in half an hour in November, and no
  longer in the five hours a run is given.
- **In a deep run, an exhaustive search that takes more than five minutes
  on one problem is given up** (`DEEP_LIMIT`): the problem is counted in the
  report, beside the best schedules the search missed, and fails nothing.
  One small problem in a thousand has schedules by thousands of millions,
  and the exhaustive search of one alone had lasted the best part of an
  hour. The ordinary run of the tests has no limit, and changes in nothing.
- **A deep run that is out of time says so**, with the tests that were
  still running, where the issue it opened named no test at all; so does one
  of which a part did not report.
- The tests of the CI are given twenty minutes instead of the ten `go test`
  gives a package: they take five there, and every version adds some.

## [0.47.0] - 2026-12-12 "Judy Hopps" 🐰

### Added

- **`recruiter-fair-share`**, `MaxRecruiterFairShare` in the library: the
  fair share on the recruiters' side. The share of the meetings asked of a
  recruiter that are held is raised for whoever has the least, then for the
  next, and so on — the lexicographic minimax of `fair-share` (Luss, 1999),
  one score per share, shown as one line: `recruiter-fair-share   3/4: 1,
  all: 5`. A meeting is asked of a recruiter when a request names them, as a
  guest too; one of an organisation counts once. A choice and a team are
  asked of whichever of them comes, and the members of a jury who come
  along (`with`) are brought: these count for nobody, and `-check` says so
  when nothing else is asked. Where `fair-share` only shares out the
  optional meetings, this one shares out the losses when not every
  candidate fits: of the ways to leave candidates out that serve as many,
  it picks the one that spreads what is lost between the recruiters. Out of
  the default order. `Problem.Sharing` tells how many candidates or
  recruiters a share objective shares out between.

### Fixed

- `-check` said that the guests all stay at home when neither `meetings`
  nor `guest-time` is among the objectives, even with `fair-share`, which
  counts them too: a guest held is a larger share of what the candidate
  asked for. It now names the objectives that count the guests, the
  recruiters' share among them for a guest asked by name.

## [0.46.0] - 2026-12-11 "Agent Smith" 🕶️

### Added

- **Organisations**: `organisations: {Acme: {members: [Alice, Bruno], meet:
  [Rose, [Sam, Tom]], priority: 2}}`, `Problem.Organisations` and
  `Request.Shared` in the library. An organisation sends several delegates,
  any one of whom may hold each of its meetings, as a company at a trade fair
  whose people share out the stands. Its `meet` is written as a candidate's
  and copied to every delegate; each of its meetings is held once, by the
  delegate the search chooses, and never by two. The organisation counts as
  one candidate in `complete-candidates`, `priorities` and `urgency`,
  complete when each of its meetings is held; its days left are those on
  which one delegate or another can come. Its meetings count once in
  `meetings`, and the output lists those left under its name. A delegate
  keeps their own meetings, and may have none (written bare, `Alice:`).
  `fair-share` does not share the meetings of an organisation out, and
  refuses them. `Check` refuses a meeting of an organisation held by two
  delegates; the problem left for later (`Schedule.Remaining`) keeps every
  delegate's copy of a meeting nobody held, and none of one somebody did.
  These are the complex preferences of trade events (Ernst, Singh &
  Weiskircher, 2008), the 14th reference of the package documentation and
  of both READMEs.
- The bound of `meetings` counts a meeting of an organisation once, so that
  the meetings can be proven optimal with organisations too.
- How to cite the software: `.zenodo.json`, read by Zenodo when it archives
  a release with its DOI, and `CITATION.cff`, behind GitHub's "Cite this
  repository". Both name the author with an ORCID and no affiliation, and no
  version, which the tag of each release gives; those who sent a few
  changes are contributors on Zenodo. Zenodo takes one licence, 0BSD, and
  its description gives the WTFPL, while `CITATION.cff` gives both. The DOI
  of all the versions, 10.5281/zenodo.25089508, is in `CITATION.cff` and in
  a badge of every README. A test keeps it all in agreement, since Zenodo
  reads only `.zenodo.json` when both files are there.

## [0.45.0] - 2026-12-11 "Jiminy Cricket" 🦗

### Added

- **The objective `changed-agendas`**, `MinChangedAgendas` in the library:
  plan again with as few people to tell as possible. It counts the
  candidates and the recruiters whose agenda differs from the schedule to
  compare with (`Options.Previous`, the schedule of `-start` for the
  command), each once: an interview moved, cancelled or added. As the
  interviews added count too, it goes after `meetings`, and the command says
  so when it comes before an objective that adds interviews; after
  `changes`, it spreads the same changes over the fewest people. Like
  `changes`, with objectives before it, `Search` first searches on those
  alone. The output gives the number of people to tell and, when known, how
  few at least.

### Fixed

- `Check`, and so `-check`, accepted a meeting held in two interviews, when
  each held a part of it: a team whose members are all optional, met by one
  member in one interview and by another in a second. A meeting is held in
  one interview. A schedule to start from that held such a meeting in fixed
  interviews was kept as it was, and the search returned it.

## [0.44.0] - 2026-12-11 "Gudetama" 🍳

### Added

- **The objective `changes`**, `MinChanges` in the library, with
  `Options.Previous`: plan again moving as few interviews as possible. It
  counts the interviews of the schedule to compare with that the new one
  moves or cancels; an interview is kept when the same candidate meets the
  same recruiters from the same start to the same end. The command compares
  with the schedule of `-start`, as it was written, and says so when
  `changes` is asked for without it. Its place in the order says what it is
  worth: after the meetings, as few changes as holding every meeting
  allows; first, every interview kept where it can be, the newcomers
  planned around them. It is the minimal perturbation problem of
  timetabling (Müller, Rudová & Barták, 2005). The output gives the number
  moved or cancelled and, when known, how few at least: the interviews no
  schedule can hold as they were any more.
- With other objectives before `changes` and a schedule to compare with,
  `Search` first searches on those objectives alone, from the schedule it
  starts from, by turns of 500 moves, and goes on with all of them from the
  best it found: started from the old schedule, where every move costs a
  change, it would seldom find the meeting that needs a few interviews
  moved. The first search stops at the first turn that finds nothing
  better, when those objectives reach their bounds, or at half of the
  budget, so that it does not wander far from where it started; its
  progress is told on all the objectives.

## [0.43.0] - 2026-12-11 "Andromeda Shun" 🌌

### Changed

- **The search exchanges two times along a chain by default.** One move in
  ten (`-kempe 0.1`, `DefaultKempe` in the library) now exchanges two times
  of a day along a chain of interviews, which was off unless asked for:
  only the ends of the chain change time, which carries a wait from one end
  to the other, or closes two at once. The moves drawn change with it: the
  same seed may give another schedule than before. `-kempe 0` turns
  the exchanges off, and the search then goes as it did.
  `SearchOptions.Kempe` is now a pointer, as `Retime` and `CutFrom` are:
  nil is the default.

## [0.42.0] - 2026-12-10 "Anpanman" 🍞

### Added

- **The objective `fair-share`**, `MaxFairShare` in the library: the
  meetings shared out between the candidates, the worst served first. The
  share of the meetings a candidate asked for that they get (a team, a
  choice and a guest count one each, as in `meetings`) is raised for
  whoever has the least, then for the next, and so on: the lexicographic
  minimax of equitable allocation (Luss, 1999), exact, one criterion per
  share a candidate may get short of all, with its own score
  (`Score.Held`, `Score.Asked`). A candidate is served whole or not at all,
  so it shares out the optional meetings: guests, optional meetings with a
  team, a forum where every meeting is optional; without any, `-check` says
  that it changes nothing. It is out of the default order. The output sums
  it up on one line, the candidates by the share they get, the three least
  (`1/3: 2, 1/2: 5, all: 14`), and the progress as one score, the least
  share, in percent (the unit `"percent"` of `-progress-json`), which the
  demo draws as one curve.

## [0.41.0] - 2026-12-10 "Spanish Inquisition" 🪑

### Added

- **An optional meeting with a team**, and `Request.OptionalMeeting` in the
  library: `meet: {Léon: {}, Hiring: {optional: true}}`. The candidate is
  served without the team, and the meeting takes place, or not at all,
  with the members the team cannot do without and those of the others who
  are free — the whole team for a candidate who would only gain by meeting
  it. Held, it counts one meeting in `meetings` and its members in
  `team-members`; without either among the objectives it never takes place,
  which `-check` reports. The end of the output names the optional meetings
  with a team that did not take place apart from the meetings to plan
  later, and the demo too. The members who missed a meeting with their team
  that took place are never asked again in the problem left, even for a
  candidate who needs nothing. Until now a team could not be optional.

## [0.40.0] - 2026-12-09 "Yukio & Sutekichi" ♊

### Added

- **`-kempe`, and `SearchOptions.Kempe` in the library**, experimental: the
  share of the moves that exchange two times of the schedule along a chain
  of interviews. One interview moves from its time to the other; whoever
  it meets has their interview there moved to its time; whoever that one
  meets moves in turn, and so on, until the interviews of the same length
  at the two times that share somebody, recruiter or candidate, have all
  changed sides. Somebody busy at both times stays busy at both: only the
  ends of the chain change time, which carries a wait from one end to the
  other, or closes two at once, where moving any one interview opens a
  wait for each one it closes. The move draws an interview, tries every
  other time of its day and keeps the best schedule; every rule is checked
  as for any move, and an exchange where one interview cannot come back
  changes nothing. Fixed interviews stay where they are. Nought, the
  default, never tries it, and the same seed gives the same schedule as
  0.39.0. The chain is an alternating path of an edge colouring (Gabow &
  Kariv, 1982), as in the scheduling of a job fair (Bartholdi & McCroan,
  1990); README, "References".

## [0.39.0] - 2026-12-09 "Hannibal Smith" 🚐

### Added

- **Teams: recruiters met as one, with whoever among them can come.**
  `teams: {Hiring: {members: [Inès, Jules, Kenza], required: [Inès]}}`,
  and a candidate names the team in `meet`. They meet in one interview the
  members the team cannot do without, all of them when `required` is left
  out, and the others who are free then; with `required: []`, any one
  member is enough. A team counts as one meeting in `meetings`, whoever
  comes.
- **The objective `team-members`**: the members of the teams present at the
  meetings with them. It comes last by default when a candidate meets a
  team, so that a member who is not required comes only where nothing that
  comes before is the worse for it; put it earlier to bring the members
  along at that price.
- **A team receives several candidates at once** when its members have a
  `capacity`: as many as all its members present can receive. Only the same
  members of the same team sit together. A new move of the search brings a
  free member into a sitting, or sends one away, for all its candidates at
  once.
- The output says which team members are not there; the demo, the schema,
  the prompt for an AI and the guides know the teams, and a new example
  shows a hiring team receiving the candidates two at a time
  (`example/team.yaml`).
- In the library, `Problem.Teams`, `Request.Team`, `MaxTeamMembers` and
  `Objective.Maximised`.

## [0.38.0] - 2026-12-09 "Molly Jensen" 🏺

### Changed

- **The search goes over the greedy schedule once before its moves.**
  Each candidate the greedy placed, in its order, is taken out and put back
  at their best place, the others staying where they are; then each
  candidate it left out is tried again at their best place, which tries
  every order of their interviews where the greedy took the first one that
  fit, and may now find room. A change is kept when the schedule is no
  worse, so the moves start from a schedule at least as good, and often
  better: the first place found is seldom the best. The time of the pass is
  part of the time of the search. A schedule given to resume from stays as
  it is, and where a recruiter receives several candidates at once the
  greedy schedule is left as it was.
- With the same seed and number of moves, a search no longer gives the
  schedule of 0.37.0. On `example/session.yaml`, the candidates leave at
  13:02 on average instead of 13:03 (README, "An order for your case").

## [0.37.0] - 2026-12-08 "Guillaume Tell" 🍎

### Fixed

- **A syntax error of a file names the line of the mistake.** It named the
  line before, often an empty line or a comment, sometimes ten lines above
  the key out of place. Of 474 spoilt variants of the examples where the
  line given changes, it is now within one line of the mistake 376 times,
  against 22 before.
- A recruiter of `meet:` named by a mapping or a list (`{[Ada]: 1}`), or
  with an empty name, is refused on its line, instead of `"" is not a
  recruiter of the file`. Found by fuzzing the reader of the files again.

### Changed

- The files are read and written by **yaml v4** (`go.yaml.in/yaml/v4`
  4.0.0); v3 now only receives security fixes. Nothing else changes: the
  examples give the same schedules, the same files of the next day and the
  same tables, byte for byte, and 3,228 spoilt variants of them are
  refused, or accepted, as before.
- An error of yaml about a value says "cannot construct" where it said
  "cannot unmarshal", such as "line 3: cannot construct !!str `maybe` into
  int".
- The demo is about 6 % heavier to download (2.3 MB compressed instead of
  2.2).

## [0.36.0] - 2026-12-08 "Hermes Conrad" 🗃️

### Added

- **Each zip of a release comes with an attestation of where it was
  built**: `gh attestation verify igiveyouarendezvous-linux.zip --repo
  FrederickFrance/igiveyouarendezvous` checks that the release workflow of
  this repository built it, from the commit of its tag (see
  [SECURITY.md](SECURITY.md)).
- **zizmor checks the workflows** in the CI (job `workflows`): code a pull
  request or an issue could inject, a token left within reach, a cache
  shared with the release, a permission no job needs, an action that can
  change under us. A finding fails the pull request, as the linter does.
- **The weekly watch of the versions reports the new major versions** of
  the modules `go.mod` requires (`scripts/versions.sh`): a new major
  version is a module of another name, which Dependabot never offers. Its
  first find: `go.yaml.in/yaml/v4`.

### Changed

- Every action is pinned by the commit of its version, written beside it;
  Dependabot raises both, a week after a release. The checkouts leave no
  token in `.git`, and each job asks for the permissions it needs, and no
  more.
- The CI no longer runs on version tags: the commit of a tag has passed it
  on `dev`. The release runs the tests without the exhaustive comparisons
  (`-short`), and builds the zips without the cache of Go.

## [0.35.0] - 2026-12-08 "Kinpatsu Sakamochi" 📇

### Added

- **The demo shows the schedule by candidate too.** Above the schedule,
  **By candidate** turns the rows round: one row per candidate, the
  earliest first, a strip per interview naming who they meet, one colour
  per person with the key of the colours; the gaps of a row are the waits
  of the candidate. **By recruiter** is the board as it was. The page
  remembers the choice.

### Fixed

- Before any schedule, the empty line of the downloads of the demo no
  longer takes room under the board: its display beat the attribute that
  hides it. A test now checks every part of the page that starts hidden.

### Changed

- The board of the demo is data first (`web/board.js`), drawn by the page
  and checked with Node.js (`cmd/igiveyouarendezvous/testdata/board_test.js`),
  which the Go tests run when `node` is installed.

## [0.34.0] - 2026-12-08 "Sim" ⏳

### Added

- **`candidate-stay`**, the time each candidate stays: from their arrival,
  at the opening of their half-day or later when they are free later, to
  the end of their last interview, summed over the candidates and the days
  they come. `candidate-day-end` reads the end on the clock, and favours
  the morning when a candidate could come either half-day: leaving at half
  past ten counts four hours less than leaving at half past two, though
  both stayed as long. In the demo too.
- **Each half-day leaves at its own time**: when candidates come in the
  morning and in the afternoon, the line of `candidate-day-end` says when
  those of each leave on average, `leave at 13:03 on average (morning
  10:35, afternoon 15:32)`.

## [0.33.0] - 2026-12-07 "Piper Halliwell" ⏸️

### Changed

- **A pause costs only the pause.** The time grid chosen when `step` is
  left out now holds the `min-gap` of the candidates, as it held the one of
  the recruiters: with interviews of ten minutes and `min-gap: 2m`, the next
  interview of a candidate starts twelve minutes after the first one, where
  it started twenty minutes after, a whole slot lost. A `step` written in
  the file is kept as it is.
- **A finer grid is searched in two times.** When the pause of the
  candidates alone makes the grid finer, five times as many starts to try,
  the search spends the first half of its time on the coarser grid, with
  the pause rounded up, then goes on from there on the fine grid, with the
  exact pause. The progress counts the time and the moves of both, and
  proves nothing while on the coarse grid.

### Added

- **`-check` warns about the gaps a written `step` does not hold**: a
  `min-gap` of the candidates that is not a multiple of it, with what it
  costs and a step that divides both, and a `max-gap` that is not a
  multiple of it either, or that the grid cuts down to nothing.
- **Pauses** in the README: a `min-gap` for the candidates, a
  `recruiter-min-gap` for the recruiters.

## [0.32.0] - 2026-12-07 "Pennywise" 🎈

### Fixed

- **A file written back reads back.** Recruiters or candidates written on
  one line, with nothing after a name (`recruiters: {Bob, Chloe}`), were
  read, but written back with an empty string in place of nothing: the
  file of the rest (`-rest`) did not read again the next day. Nothing is
  now written `~`, as YAML has it.
- **A key given twice in one mapping is refused**, in YAML as it was in
  JSON, with the line of the first one: `meet: {Ada, Ada}` was read, and
  written back in JSON as a file that did not read again.
- **A candidate written without anything is refused**, as one written
  `Alice: {}` was: both lack the recruiters to meet, which the schema
  already asked for. An empty list (`meet: []`) is still accepted.

### Changed

- **Profile-guided optimisation.** The command is built with a CPU profile
  of the search on the examples (`cmd/igiveyouarendezvous/default.pgo`,
  written by `scripts/pgo.go`), which `go build` and `go install` pick up by
  themselves: the same moves take a few percent to about ten percent less
  time, depending on the problem, and the schedules are the same, seed for
  seed.

### Added

- **Fuzz targets** for the readers (`config/fuzz_test.go`): a problem file
  followed to the schedule and the file of the rest, a plan file, every
  kind of value on its own. The first defect above was found by one of
  them, and the key given twice too; the cases are kept with the tests. See
  Development in the README.

## [0.31.0] - 2026-12-07 "Nyota Uhura" 🖖

### Changed

- **The short READMEs catch up.** The German, Italian, Thai, Picard and
  Klingon READMEs open on what the program is for, as the English one does:
  you have everybody's availabilities, it makes the schedule. They point to
  the guide, name the other examples of the zip, and list what the program
  has learnt since they were written, each with its example: checking the
  file with `-check`, the order of the objectives, sittings of several
  candidates, one recruiter among several, a session by half-days, places
  and journeys, resuming a schedule. They remain short: the whole
  documentation is in English and in French.

### Fixed

- The READMEs asked for Go 1.27.3; the module needs Go 1.27.4.

## [0.30.0] - 2026-12-07 "ミスター・サタン" 🥋

Misutā Satan, the champion cheered for the fights that others won.

### Fixed

- **A move that changed nothing is no longer paid for the move that
  replaced it.** The search gives more moves to the kinds that improve the
  schedule most for their work. When a retiming, a wave or a cut found
  nothing to do, the ruin and recreate that took over was counted to it,
  work and improvement alike: a kind that nearly always fails looked as good
  as the ruin, and was drawn ever more often. It now gets the work of its
  attempt and nothing else, so the moves go to the kinds that work. Large
  problems gain the most; the schedules of a seed are not the same as
  before.

## [0.29.0] - 2026-12-07 "Hippolyte Kurtzmann" ⛓️

### Added

- **The objective `candidate-day-end`**: the end of each candidate's last
  interview of the day, for candidates who leave as early as possible. It
  is the one to ask for when they all arrive together, at the opening of a
  recruiting session: what each of them spends there then runs from the
  opening to the end of their last interview, wherever the waiting is.
  `earliest` counts the end of every interview, a candidate's last like the
  others, and `candidate-wait` the time between two interviews, not the
  time before the first. The recruiters go after it:
  `[meetings, candidate-day-end, recruiter-span]`. See "An order for your
  case" in the README and the new `example/session.yaml`, a recruiting
  session by half-days, which the demo offers too. Without the objective,
  the schedules are the same, seed for seed.

## [0.28.1] - 2026-12-05 "Keitarō Urashima" ♨️

This is the version that 0.28.0 was meant to be. The tag `v0.28.0` was put
by mistake on the code of 0.27.0, and a version cannot be published twice:
0.28.0 is retracted in `go.mod`, and is 0.27.0 under another number.

### Added

- **The objective `recruiter-idle-max`**: the longest free time inside a
  recruiter's day, for whoever waits the most. It is the fair share of the
  waiting that cannot be had by making others wait: a longer wait for
  anybody never makes it better, where `recruiter-idle-spread`, which
  compares the most with the least, is as pleased when the one who waited
  least waits more. It sees only the worst day, so `recruiter-idle` goes
  after it: `[meetings, recruiter-idle-max, recruiter-idle]`. The search
  keeps the count of the days by their free time, so neither the score nor
  the choice of a place walks the days. Without it, the schedules are the
  same, seed for seed.
- **"An order for your case"**, in the README: what the order of the
  objectives decides, on `example/panel.yaml`. The default order holds the
  24 meetings with 8 days of recruiters and ten and a half hours of
  waiting; with the waiting before the days, one more day of a recruiter
  leaves nobody waiting. Neither is the better one, and the page says how
  to choose, and which of the two fair shares of the waiting to take.

## [0.27.0] - 2026-12-05 "The Living Tribunal" ⚖️

### Fixed

- **With `break-spread`, a full day no longer freezes the search.** A move
  takes some candidates out and puts them back with others left out of the
  schedule; when one of them broke the spread of the breaks (or brought a
  `continuous` guest back), the whole move was thrown away. On a day with
  many candidates left out, some candidate who fits somewhere nearly always
  broke it, so nearly every move was thrown away and the search could stay
  on the schedule it started from, holding far fewer meetings than the day
  allows. The candidates put back are now taken out again, the last one
  first, until the rules hold, and such a move is kept only when the
  schedule is no worse than before. Without `break-spread` and without
  continuous guests, the schedules are the same, seed for seed; with them,
  they may differ.

## [0.26.0] - 2026-12-05 "Koro-sensei" 😁

### Added

- **A recruiter may receive several candidates at once.** `capacity: 4` on
  a recruiter (`Recruiter.Capacity`) lets them hold sittings of up to four
  candidates, such as a group exercise or a presentation: those of a sitting
  come and leave together, at the same place, and share their `track`
  (`Candidate.Track`), what they come for, such as the job. The capacity
  holds for every interview of that recruiter; a sitting may hold one
  candidate only, and the search chooses how many sittings there are, when,
  and who is in which. For the candidate it is a meeting like another, next
  to their interviews one to one; for the recruiter and for the rooms, a
  sitting counts once, and so it does where the recruiters' breaks or free
  time are compared: whoever holds one sitting came once. A sitting already
  announced, in a schedule to resume from (`-start`), keeps its free seats
  for the candidates planned later. Such a recruiter sits alone for now: no
  joint interview, no panel, not a guest, not one of a choice, and the
  program says so when a file asks for it. `Check` knows the rules, and the
  bound on the candidates heard counts every seat. In a problem with
  sittings, the days are not re-timed as a whole. Without a capacity, the
  schedules are the same, seed for seed. See `example/sitting.yaml`.

## [0.25.0] - 2026-12-05 "Herbert West" 💉

### Changed

- **Candidates pushed out come back where they were.** Now and then, a ruin
  forces a candidate left without interviews into the schedule and takes
  out those in the way. That candidate now goes first where they last were,
  wherever the others are now, and to the best place as if the recruiters
  were free only when they were never in the schedule, or when the rooms or
  the order between candidates no longer let them back there. The schedules
  found may differ, seed for seed, wherever the search leaves candidates out
  on the way.

## [0.24.0] - 2026-12-04 "Edward Scissorhands" ✂️

### Changed

- **The days of the recruiters are trimmed.** For a candidate with eight
  interviews or more, a third of the cuts now take out the interviews
  around one that opens or closes the day of one of its recruiters, one to
  half of the plan, and put back the best they find there, the rest of the
  plan kept; the day of the recruiter may then begin later or end sooner.
  Problems where nobody has eight interviews or more keep their schedules,
  seed for seed.

## [0.23.0] - 2026-12-04 "Ash Williams" 🪚

### Changed

- **The plans of candidates with many interviews are reworked a piece at a
  time.** For a candidate with eight interviews or more, the search also
  cuts the beginning or the end of their plan, one to half of their
  interviews, and puts back the best it finds there, the rest of the plan
  kept, where it used to rebuild the whole plan each time; the room freed
  goes to the candidates left out. Problems where nobody has eight
  interviews or more keep their schedules, seed for seed: the search sees
  at the start that no plan can be that long, and never looks for a cut.

### Added

- The command accepts `-cut-from N`, and the library
  `SearchOptions.CutFrom`, for measurements: the interviews a candidate
  needs for that move (default 8; `0` turns it off).

## [0.22.0] - 2026-12-04 "Naruto" 🍥

### Fixed

- **Candidates with many meetings in a row are placed.** A candidate who
  meets a dozen recruiters or more back to back, some of them there in the
  morning and the others in the afternoon, could be left out of the
  schedule altogether, whatever the time given: the search spent all its
  effort on starts where each meeting left could still be held on its own,
  though not all of them together. It now counts the time the meetings
  left need all together, and passes those starts at once.
- Most schedules stay the same, seed for seed; a few change, as the search
  spends its effort differently.
- The scripts of `scripts/` can be run as their headers say: they are
  executable now (#44, thanks to dipesh-singh07).
- The command refuses `-workers` below 1, which used to run one search
  without a word (#47, thanks to cloudgpuapp).

### Added

- The command accepts `-iterations N`, the number of moves of each search
  at most, for a run that gives the same schedule on any machine (#45,
  thanks to dipesh-singh07).
- An example of a morning of project mentoring, in English and in French:
  each student meets two of three mentors, one of them both at once, and
  the mentors have five minutes between reviews for their notes (#48,
  thanks to dipesh-singh07).

## [0.21.0] - 2026-11-30 "Matt Trakker" 🚗

### Changed

- **Candidates who choose among places are gathered first.** When
  `recruiter-places` is among the objectives and candidates may be heard in
  several places (one of several juries, each in its room), the search
  first chooses a place and a day for each of them, before any time is set,
  so that the candidates of one person are heard in the same place: a
  supervisor with five students goes to one room rather than five. It
  keeps to these places while it puts the days in order, and is free to
  move anybody once it stops improving.
- This choice has no weights: it keeps to the time each recruiter has,
  then follows the order of the objectives — the places they go to where
  `recruiter-places` stands, the changes of place within a day where the
  first of `recruiter-visits`, `recruiter-breaks`, `recruiter-idle` and
  `recruiter-span` stands, and not at all without them.
- With a schedule to start from (`-start`), those who are placed stay
  where they are and count there.
- The schedules of the other problems do not change, seed for seed, but
  for the fix below.
- The READMEs, the contributing guide and the pull request template name
  the commands the CI runs: `go test ./...` and `go test -race -short ./...`.

### Fixed

- With `recruiter-visits` among the objectives and not `recruiter-breaks`,
  the search did not see that an interview after a break makes a recruiter
  come back: it could keep, for good, an interview that cost a visit more,
  a guest heard at the price of a second trip for instance. It counts them
  now (since v0.20.0).

## [0.20.0] - 2026-11-28 "Sorting Hat" 🎩

### Added

- **Juries by name.** `panels` may also name its juries, each with its
  members, the times it sits and its room; a candidate meets one by its
  name, and may meet one of several as a choice: a defence before one of
  the juries of the week, with the supervisor. A member may sit on several
  juries at different times, and someone the candidate meets on their own
  account who sits on the jury chosen is there once. In the library, a
  request may bring other recruiters along (`Request.With`) and may have
  times of its own (`Request.Availability`). `planning.Request` holds
  slices now, and is no longer comparable with `==`.
- **Objective `recruiter-places`**: the places where each recruiter has an
  interview, day by day — the rooms a member of several juries has to go
  to. Without places, it counts the days they come, as `recruiters` does.
- **`example/defences.yaml`** (and its French version, in the demo too): a
  week of defences before one of three juries, one of whom sits on two.
- The schedule shows the place of the alternative held (the room of the
  jury, the restaurant chosen), no longer always the candidate's.
- **Objective `recruiter-visits`**: the times the recruiters come in, day
  by day, each run of interviews in a row counting one: `recruiters` and
  `recruiter-breaks` added together, the "blocks" of the teachers at
  thesis defences, in one count rather than one after the other.
- **Objective `panel-spread`**: the difference between the jury by name
  that holds the most interviews and the one that holds the least — the
  juries of the week sit for days of the same length.

## [0.19.0] - 2026-11-28 "Armando Muñoz" 🧬

### Added

- **A candidate may wait so that a recruiter does not.** A new kind of
  move, the wave, takes one interview of a candidate out, pushes their
  other interviews of the day away from it and puts it back where the
  schedule is best, wherever that is. Until now an interview of a candidate
  always started as early as it could after the one before, so the search
  never built the day where one candidate waits half an hour and a
  recruiter's interviews follow each other for it. The pushes are counted
  in interviews, the shortest of the problem, and not in slots: a grid of
  one minute changes nothing to them.

### Changed

- **The search chooses its moves by itself.** It has three kinds of moves:
  re-timing a whole day, the wave, and removing some candidates to put
  them back. It used to give one move in fifty to the last. It now follows
  what each kind lately brought: the improvements of the schedule for the
  work it took, the recent moves counting most, and every kind keeping at
  least one draw in twenty (Ropke & Pisinger, 2006, added to the
  references). The work is counted, never timed, so a seed still gives the
  same schedule on every machine. That schedule is not the one the same
  seed gave in 0.18: the moves are drawn differently. `-retime` still sets
  the share of the re-timings by hand, for measurements.

## [0.18.0] - 2026-11-25 "Régis-Robert" 🐕

### Added

- **A guest may lengthen a visit.** In a candidate met `together`, a guest
  (`optional: true`) or one of a choice may now have a `duration` of their
  own: the visit lasts that long when they come, and is held without them,
  at its usual length, where the longer one does not fit. Everybody else
  in the visit still takes the candidate's length.
- **Objective `guest-time`**: the most time the guests spend in the
  interviews they come to. `meetings` counts how often a guest comes; this
  counts how long, so a long visit with a friend beats two short ones. It
  pays for the guests as `meetings` does, so `-check` no longer reports
  guests nothing holds when it is among the objectives. The trip example
  puts it right after the priorities.
- **A guest is not sent away and back.** Between two schedules as good on
  every objective, the search prefers the one where a guest who leaves the
  visits of a day does not come back to a later one. It decides nothing the
  objectives decide, and has no score of its own. **`continuous: true`** on
  a recruiter forbids it outright: once away from the visits of a day, they
  stay away that day. The visits that need them count like the others, so
  a guest who misses one cannot be back for the next. `-check` refuses a
  schedule that breaks it.
- **A place for each of a choice.** In the mapping form of `meet`, one of a
  choice may have a `place` (`Bistro: {choice: lunch, place: Old town}`):
  where the candidate is met when it is the one chosen, in place of the
  candidate's `place`. The journeys before and after are those of the
  place chosen, so lunch is at the bistro or at the café of the next town,
  whichever the day allows. The journeys now follow the place of each
  interview rather than of each candidate, and two interviews of one
  candidate at two places keep the journey between them. The trip example
  (EN, FR) has lunch on the first day, at the hotel restaurant or at the
  bistro of the old town.

### Changed

- The README's "Other uses" section is now "By use", one part per use
  (recruiting; meetings, recordings and shoots; a programme; outings and
  trips), and the prompts for language models group the keys that serve one
  use only the same way.
- The tests also search big problems, of fifty to two hundred candidates
  with every option in use somewhere, two on each run and a hundred in the
  weekly deep run, which adds ten of a thousand candidates and more: no
  best schedule is known there, but every rule must hold, a seed must give
  its schedule again, and the search must resume from it as it is.
- The guides spell out the three writing rules with an example, list the
  examples and the words of the last versions (one of several recruiters,
  a trip, `optional`, `required`, `choice`), and say that the project is
  also a library on which a simpler program can be built.

## [0.17.0] - 2026-11-23 "X-Or, le shérif de l'espace" ⚡

X-Or is the name the French gave to Space Sheriff Gavan, and XOR is the
exclusive or: one of them, and only one. That is what this version adds —
a candidate who meets one recruiter among several, whoever suits the
schedule: one assessor of three, one restaurant near the visit, one of two
camera operators for a shoot.

### Added

- **One recruiter among several.** In `meet`, a list within the list:
  `meet: [Manager, [Ada, Ben, Cleo]]` meets the manager and one of the three
  assessors. In the mapping form, the alternatives carry the same `choice`,
  any name, and share their rank: `{Manager: 1, Ada: {rank: 2, choice:
  assessor}, Ben: {rank: 2, choice: assessor}}`. In a meeting, a list within
  `with`: `{with: [Host, [Camera 1, Camera 2]]}`. Exactly one alternative is
  held when the candidate is served; the choice counts as one meeting in
  `meetings` and in the totals of the schedule and of `-check`; the others
  are not to plan later, nor in the file of what is left (`-rest`), nor
  "guests who are not there". With `optional: true`, a choice is a guest who
  may be any of them, or nobody. A choice is never held twice in one
  interview, jointly or not, and its alternatives are not members of a panel,
  which is met whole. The days left of the objective `urgency` count a day
  on which one alternative is available. In the library: `Request.Choice`.
- **`example/assessors.yaml`** (and its French version): nine candidates who
  each meet the manager, then one technical assessor of three, over two
  days. It is in the demo too.

### Fixed

- **A schedule the search had found was refused when the search resumed
  from it** (`-start`), with `break-spread`: the fixed plans were checked
  one by one, each with those accepted before it, and a part of them can
  break the spread of the breaks where all of them keep it. It is now
  checked on all of them. Found by the first deep run of the tests (issue
  #35); it dates from `break-spread`.
- **The deployment of the demo can be run again**: run again in the job that
  uploaded it, the site was uploaded twice, and the deployment refused to
  choose. It is now built in one job and deployed in another.

### Changed

- **The deep run fails on defects only**: a schedule that breaks a rule, a
  bound that a schedule beats, a schedule refused when the search resumes
  from it, a schedule better than the exhaustive search. A best schedule the
  search misses, out of thousands of problems, is a miss of a heuristic: the
  deep run counts them and shows them in the summary of the run, from week
  to week, and the ordinary run still requires the best schedule on the
  problems it draws. The first deep run found 1 defect and 10 misses.
- The bound on the hours counts a choice as its shortest alternative, and as
  nobody's time in particular.

## [0.16.1] - 2026-11-22 "L'Arlésienne" 💃

L'Arlésienne is the girl everybody in the play talks about, and who never
appears on stage. A guest, in a problem file, is somebody invited with
`optional`: the friend who joins a visit if she can. A visit was meant to be
held without her when she cannot come, and in more than one place it went
otherwise — a visit dropped because the friend was away, a schedule refused
over a guest who stayed at home, a second friend kept at home by the
absence of the first. This version goes through every place where a guest
is counted, and checks them all against an exhaustive search.

### Fixed

- **A visit was dropped when its guest could not come**, as soon as the
  objectives of the file did not count the meetings. The search held a
  candidate complete only with every guest, where the score of the schedule
  rightly holds them complete without: a visit whose guest was away was
  worth nothing to the search, cost the time of its recruiters, and was
  left out, with every hour of the period free. `example/trip.yaml` did it
  with the friend away for the two days: neither the cathedral nor the
  Christmas market was planned. A candidate is now complete, in the search
  as on the scoreboard, when they hold everything they need.
- **Each guest comes on their own account.** An interview with several
  guests was offered with all of them or with none: one friend away for the
  week, and the other was never asked. Every choice of guests is now on
  offer, up to twelve guests in one interview.
- **A required candidate whose guest stayed at home was refused**, as
  "required, and left out of the schedule", with their interview in the
  schedule. Required now means complete: with all they need.
- **A required candidate is placed by the search**, and no longer left
  where the opening dropped them. No objective says that a schedule holding
  one more required candidate is better — they are out of the tallies — so
  the search took back every move that put one in at a cost, could only put
  one back at random, and refused a problem whose opening had left one out
  although a schedule existed. Holding them is now the first thing the
  search compares, before every objective.
- **A candidate whose every meeting is optional is planned**, as the bonus
  it is: held when the meetings count and there is room, never counted
  among the candidates served, and not in the number they are counted out
  of (`1/1`, not `1/2`). It was never planned at all, while the score of a
  schedule holding it counted it as a candidate served. With `required` on
  top, which leaves nothing to require, the file is refused.
- **`-rest` kept a visit held without its guest.** The friend's meeting
  was not held, so the candidate had something left, and a candidate is
  kept whole: the file of the next day planned the cathedral again. A
  candidate who holds all they need is gone, whether their guests came or
  not. In the library, `Schedule.Remaining` no longer asks a guest again to
  an interview that took place, and keeps the `Precedences`, which it
  dropped.
- **"To plan later" named the guests who were not there**, as if their
  interview were still to hold. They are told apart: "Guests who are not
  there: The cathedral (Friend)", after "All the meetings that were needed
  are planned" when nothing else is left. The demo says both in French too.
- **A visit held without its guest was refused when the search resumed
  from it** (`-start`), as having "new meetings since the plan, with
  Friend", and planned again from scratch: an appointment already
  announced could move.
- **A guest invited to a panel** let the panel sit without them in the
  documentation only: the panel was held whole, or the candidate left out.
  It follows the rule of every interview that gathers several people.
- **A guest of an earlier rank held the later ranks back**: an assessor
  invited first, with `optional`, and away for the day, and the candidate
  could not meet the manager of the next rank at all. The ranks order the
  interviews that take place; a guest who stays at home is not waited for.
- In the library, **a guest invited to a meeting** (`Request.Optional` with
  `Request.Meeting`) made `Search` fail every time: the checker asked for
  everybody named in the meeting, and refused the schedule the search had
  built. A meeting also counted all its requests as held, whoever came.
- **`precedences` failed on any day of four interviews or more**, with
  "the search built an invalid schedule": the search re-times such a day
  by taking its interviews out and putting them back one by one, and the
  order between candidates did not see those already put back. Two of them
  then came in whatever order the re-timing took them, and the check at
  the end refused the result. Found by crossing the guests with the other
  rules, which is how the deep run below came about.

### Changed

- **The bound on the meetings counts what one schedule can hold**: a guest
  who is never free when the others are is not counted, and of two guests
  never free together only one is. A schedule holding one of them is then
  proven the best there is, and the search stops as soon as every objective
  is proven.
- **`example/trip.yaml` has `meetings` among its objectives**, after the
  priorities. It is what invites the friend: a guest costs their time like
  anybody, and the meetings held are the only objective that counts them.
  In the previous versions she came because the visit only counted with
  her, which is the first defect above.
- On a problem with `optional` or `required`, a seed no longer gives the
  schedule it gave: the search does not compare the schedules as it did.
  Elsewhere nothing changes.

### Added

- **`-check` reports the guests nothing pays for**: meetings marked
  `optional` in a file whose `objectives` leave `meetings` out, where no
  guest would ever be invited.
- **A deep run of the tests every week** (`.github/workflows/deep.yml`,
  `scripts/deep.sh`), on Sunday night: the comparisons with an exhaustive
  search and the walks over random problems, on 2,000 problems each instead
  of a few dozen, new ones every week. It changes nothing; when it fails it
  opens an issue naming the seeds, and closes it once a later run passes.
  The ordinary run stays as quick as it was.
- **A comparison with an exhaustive search for the guests**, in the tests:
  small random problems where guests are invited in every way there is —
  alone, to an interview with everybody, to a meeting, to a panel, jointly,
  several at once, as the whole of a candidate, beside required candidates
  — on which the search must find the best schedule the checker accepts and
  the scoreboard ranks. Another test walks a search over random problems
  and compares, move after move, what the engine counts with what the
  scoreboard counts: their disagreement is what kept the first defect above
  out of sight since `optional` exists. A third crosses the guests with
  rooms, `precedences`, `break-spread`, places, gaps and ranks. And every
  schedule the search finds on those problems is handed back to it as a
  start, every interview fixed, and must be kept as it is.

## [0.16.0] - 2026-11-21 "Jill Valentine" 🧟

Eight slots in her inventory, six in Chris's: not every bag holds as much.
Until now the program knew how many candidates all the recruiters' hours
put together could hold. It now also knows each recruiter's, and the
tightest of them is the one that counts.

### Changed

- **The bound on the complete candidates counts each recruiter's hours**,
  as a knapsack of their own, besides all the hours put together. When
  everybody must see the same recruiter, the day holds no more complete
  candidates than those who do not need them, plus as many of those who do
  as fit into that recruiter's hours, however free the others are. The
  count printed beside the result (`147/200, at most 154`) is then the true
  ceiling of such a day, and a schedule that reaches it is proven optimal on
  that count, where it used to stay unproven; the search stops as soon as
  every objective is proven. A reference to the knapsack problems (Kellerer
  et al., 2004) joins the others.
- **The CI runs the tests faster**: the race detector, which slows them
  down several times over, now runs in a job of its own beside the others,
  without the comparisons with an exhaustive search (`-short`), which share
  nothing between goroutines; the tests that let a search run for a second
  or two now stop after a number of moves, which also makes them give the
  same result every time.

## [0.15.0] - 2026-11-20 "Bullseye" 🎯

Some breaks are not found by trying: they can be worked out. On a day where
one recruiter meets one person after another, a slot each, where those
interviews go decides every break of that day — the recruiter's, and those
of the people they meet — and nothing else. That day can then be laid out
for the fewest breaks there can be, outright, rather than reached by moves
that may or may not land on it. This version adds that move, as a setting
to measure with, and says where the methods of the search come from.

### Added

- **`-exact`, and `SearchOptions.Exact` in the library**: the share of the
  moves that take the day of one recruiter with a break and put its
  interviews back where they leave the fewest breaks there can be, for the
  recruiter and for everybody they meet, everything else held. A dynamic
  programme over the slots of the day finds that placement, remembering
  which interviews are placed and whether the recruiter is waiting. It
  applies to days of one-slot interviews whose candidates have nothing
  else planned and follow nobody, up to twelve of them, under an objective
  on breaks, without journeys, for a recruiter who needs no time between
  interviews; elsewhere the move gives way to the others. Nought, the
  default, never tries it, and the same seed gives the same schedule as
  before. A test compares the placement with every
  possible one, up to five meetings, on random forums.
- **References**, in the style of APA 7: the methods the search puts
  together, and where each comes from. The readmes list them; in the code,
  each is written out in full on what uses it — `Search`, `SearchOptions`,
  `Objective` and the functions inside — so that hovering over a name in
  an editor shows the reference with the documentation, as at the foot of
  an article. A test keeps every copy equal to the list of the package
  documentation, and both readmes to it.
- **A weekly watch over the versions Dependabot does not see**: the Go of
  `go.mod` and the version of golangci-lint. A workflow opens an issue when
  a newer one is out, and closes it once both are raised.

- **The documentation of each version on pkg.go.dev the same day**: the
  release workflow asks the Go module proxy for the new version, which is
  what makes pkg.go.dev show it; until then it waited for somebody to
  fetch the version.

- **Every pull request runs the checks**, one that changes only the
  documentation too, so that `dev` can require them before a merge.

### Fixed

- **A problem file saved with the line endings of Windows** was planned
  right, but the next file written by `-rest` came out with every line of
  its comments doubled and some comments under the wrong key: the YAML
  reader takes those line endings for line breaks in the values, not in the
  comments. They are now read as plain line breaks. A test reads every
  example as Notepad saves it, with a byte order mark and the line endings
  of Windows, and requires the same file, problem and plan.
- **A share of moves that is not a share is refused**, `SearchOptions.Exact`
  as `SearchOptions.Retime` was; and for both, a share that is not a
  number, which slipped through the comparison before.

## [0.14.0] - 2026-11-18 "Mildred Ratched" 📋

The ward runs on a timetable, and this version is about the room and the
rhythm of the day. Until now nothing said how many interviews could be held
at once — right when each recruiter receives in their own office, wrong in a
hall with four tables — and nothing counted how often somebody is sent away
to wait, only how long. A day is now held to the rooms there are, the times
each person is left hanging are counted, nobody may be left hanging far more
often than anybody else, and candidates can be held in a fixed order. Those
are what a business forum needs, where many people meet many others over a
few tables in one day.

### Added

- **`precedences`**: candidates held in order, as pairs of their names, each
  one over before the next begins. The ranks of `meet` order the interviews
  of one candidate and could not do this. Pairs and not ranks, because ranks
  cut the candidates into layers and two candidates of different layers are
  then held in order where nothing asks for it; the pairs ask for exactly
  what they say. A candidate nobody plans holds nobody back, and a cycle is
  refused with the way round named, a cycle spread over several lines having
  no one pair at fault.
- **`-check` says when the availabilities cannot hold an order**: the
  earlier candidate cannot be over in time for the later one to begin. That
  is the kind of mistake nothing in the file is wrong about on its own, and
  which comes out as an impossible day rather than as a refusal. Both
  bounds are loose on purpose, the longest interview and not the sum, since
  joint interviews make the sum an overestimate and a checker that cries
  wolf is a checker nobody reads.
- **`rooms`**: the most interviews at the same time, whoever attends them —
  the rooms, tables or booths there are. Nothing else bounded it, so twenty
  recruiters free at ten o'clock were all met at ten o'clock. `0`, the
  default, is no cap and leaves every file as it was.
- **The objectives `recruiter-breaks` and `candidate-breaks`**: the times
  somebody is left waiting between two interviews of a day, each wait
  counted once however long it lasts. `recruiter-span` and `candidate-wait`
  count time, and cannot tell one gap of three hours from three gaps of an
  hour; these count the gaps, and prefer the single one. Which of the two to
  minimise is a real choice and not a refinement: the two measures rank
  those days the other way round.
- **The objectives `recruiter-idle-spread` and `recruiter-idle`**: the
  difference between the recruiter with the most free time inside their day
  and the one with the least, among those with at least two interviews, and
  the free time itself. The first is what `break-spread` bounds, turned into
  something the search can minimise; it is nought when nobody waits and
  nought just the same when everybody waits an hour, so the second goes
  after it to tell those apart. The search is guided by the true increase
  of the range and not by how tight the days are: the best share sometimes
  wants somebody to wait on purpose, as long as another who cannot help it,
  and a search that prefers tight days never proposes that — the exhaustive
  test caught it on a problem of five meetings.
- **`break-spread`**: how far the recruiters' numbers of breaks may differ,
  among those with at least two interviews. With `break-spread: 2` nobody
  waits more than two times more often than anybody else. It is a hard
  constraint and not an objective, so it is never traded away for a better
  score elsewhere, and `-check` refuses a schedule that breaks it whoever
  built it. Omitting the key is no limit; `0` is a limit of zero, which asks
  every recruiter to wait exactly as often as every other.
- **`-retime`, and `SearchOptions.Retime` in the library**: the share of
  the moves that re-time a whole day rather than take interviews out and put
  them back, between 0 and 1. Unset, the search keeps its own share and
  finds exactly the plans it found before. A setting to measure with, not
  one to tune by hand.
- **The demo points to the prompt for an AI**, in the language of the page,
  under the editor: whoever has no time to learn the format gives it to an
  assistant with their rules in plain words, and pastes back what it writes.
  The prompt was there all along, but only the readmes and the guide said
  so, and someone who arrives by a link to the demo reads neither.
- **The four new objectives can be ticked in the demo**, with a test that
  the demo lists every objective of the program, in its order: the list is
  written by hand, to name each objective in both languages, and nothing
  else would notice one missing.
- **A test that both readmes document every key and every objective.** Four
  keys were added by hand to six files, which is how a key comes to exist
  only in the code. The prompt files stay out of it on purpose: they are
  instructions for writing a problem file, not a reference.
- **A test that walks a search over random forums and checks, after every
  move, that the counters agree with the plans and that the plans keep the
  rules.** The searcher keeps counters beside the schedule and maintains
  them in more than one place; one updated in one place and forgotten in
  another is invisible until the final check refuses the result. That has
  now happened once per counter added, so the invariant is tested rather
  than the symptoms: taking the room count out of `mark` fails the first
  half, taking it out of `hold` fails the second.

### Changed

- **The search makes four fifths more moves a second**, which is that much
  more search for the same wait. Measured on a business forum of 154
  meetings in one day, where a move re-times the whole of it: 3 500 moves a
  second before, 6 300 after. Three gains, each measured on its own.
  - A re-timing put its interviews in the order of their starts by
    shuffling them and sorting them again, every move, to then move one of
    them: a seventh of the whole search spent rebuilding an order that was
    nearly the same every time. The starts are slots of one day, so they
    are counted instead, and only the interviews that really do start
    together are shuffled, which is all the shuffling was for.
  - Two buffers were allocated afresh on every move and are now kept: nine
    million allocations a second came down to two.
  - The command gives the garbage collector a ceiling of 64 MiB to work to
    rather than the default ratio. The search allocates heavily against a
    small live heap, so by default a collection ran every few milliseconds
    and cost about a quarter of its speed. `GOGC` or `GOMEMLIMIT` of your
    own always wins, and the demo is left alone: a browser tab decides
    what it may use. A ceiling rather than a bigger ratio because the
    ratio multiplies what is live and what is live here is small — asking
    for eight times it reached the same speed and 168 MiB instead of 58.
- **Ruin and recreate aims at a recruiter who is actually kept waiting.**
  Mending a break means pulling what comes after it earlier, which moves
  those interviews for their candidates, and then for the other recruiters
  of those candidates — a chain the other cases found only by chance, since
  they pick a recruiter and a window at random. The day now comes apart
  whole, and the day is chosen uniformly among those that have a break. The
  breaks were already counted for the objective, so aiming costs one pass.

### Fixed

- **A fixed interview did not take a room, and was not counted among the
  interviews the fairness rule compares.** `apply`, which installs the
  interviews of `-start`, writes them straight into the busy sets and is a
  third place that takes slots after `mark` and `hold`: the two counters
  added in this version were missing there. With `rooms: 1` the search put
  two interviews at nine o'clock, and an unfair set of fixed plans went
  through the rule unseen. Nothing invalid was ever returned — the final
  check held — but it was the search confessing to a schedule it should not
  have built instead of planning around what was already taken.
- **`candidates.<name>.required` was missing from the key tables** of both
  readmes. It was explained in the prose further down, but nobody reading
  the table could find it. The test above is what found it.

## [0.13.0] - 2026-11-16 "Allied Mastercomputer" 🤐

AM allows no choice it did not allow. This version is about what the
journeys already say: a hotel twenty minutes from the station and a station
fifty-five minutes from the next town say what the hotel to the next town
costs, and until now the file had to repeat it. It no longer does — and
what nothing links at all is refused outright rather than crossed for free.

### Changed

- **The journeys no longer have to list every pair.** A pair of places that
  a way through other places reaches costs that way: four journeys between
  four places are enough, and the fifteen that a hand-written matrix of six
  places needs are now four or five. Repeating what the journeys already
  said is how `example/fr/trip.yaml` came to carry `72h` twice.
- **Two places that nothing links are refused.** Until now, with no
  `travel.default`, a pair the journeys left out was crossed in no time at
  all: the program held the two to be the same place and sent people
  between them for free, which is how a schedule comes out impossible on
  the day. There is no time to plan with and no honest number to invent, so
  the program says which pair is missing and stops. Give the journey, a
  journey to a place between them, or a `travel.default`.
- **`planning.Travel.Default` is now a `*time.Duration`** (`nil` for none,
  `new(d)` to set one). A default of zero is a free link and
  the absence of a default refuses the pair: they are not the same thing,
  and the library could not tell them apart. Files are unaffected.

### Added

- **`-check` shows the journeys it worked out**, with the way through:
  `Hotel to Next town: 1h15 through Station`. The search plans with these
  times, and a way through is only as good as the journeys under it — one
  wrong journey spreads quietly into every pair it is part of — so they are
  put in front of the author rather than used behind their back.

### Fixed

- **`-check` no longer calls a station a slip of the pen.** A place nobody
  is met at, that a way through uses, is what the journeys are for. One
  that carries nothing is still reported, since that is what a misspelt
  name looks like.
- **A `travel.default` of zero is reported once, not once per line.** It
  makes every pair of places free, which undoes every journey in the file
  at the same time; the report said so pair by pair, and on a small example
  that was eight doubts for one fact — one of them naming a pair the file
  did give.

## [0.12.0] - 2026-11-16 "Columbo" 🕵️

Columbo already knows. He comes back to the door for one more small
question, about the detail that does not fit. This version is about `-check`
learning which details actually do not fit: it cried wolf on conventions
that are not mistakes, and it had no say over the examples it was written
to guard — which is how an example shipped carrying the exact mistake the
previous version added `-check` to catch.

### Added

- **`-check` in the demo.** A second button beside the one that plans. It
  reads the file and says what looks wrong in it without scheduling
  anything, so a file written by hand or by a model can be looked over
  before it is run.
- **Every example is checked by the tests.** The examples are what a reader
  copies, so a slip of the pen in one of them teaches the slip. `-check` is
  the program's own opinion of what a slip looks like, so an example it
  complains about is either a bad example or a bad complaint; the suite now
  refuses both.
- **`-check` reports the hours it never sees.** An availability given for a
  date that has no interviews is read, found to be on no day of the period,
  and dropped, so the file says something that has no effect. The report
  names the day of the week, which key closed it — `weekdays`, `closed`, or
  the period itself — and what to write instead, because the correction is
  not the same in the three cases. A file that never mentions `weekdays`
  closes Saturday and Sunday without a word about it, and the report now
  says so rather than leaving it to be found.
- **`-check` reports a `travel.default` that nothing can reach.** A default
  beside a complete matrix is never consulted, and that is the trouble with
  it: it reads as a safety net, so a place added later without its journeys
  takes a value that was already dead. A default of `0` is reported too — a
  free link between every pair is not the absence of a link.

### Fixed

- **`-check` no longer calls a convention a slip.** Names a letter apart
  were all reported as possible duplicates, which made `candidate A`,
  `candidate B`, `candidate C` look like three mistakes instead of a
  convention. Three names sharing a shape are now a series and stay quiet,
  while two — `Dupond` and `Dupont`, or one name written twice — are still
  a question worth asking.
- **`-check` no longer doubts a fixed appointment.** A candidate free for
  exactly as long as what they are asked to attend leaves the search nothing
  to choose, which is a slip of the pen on an ordinary candidate and the
  whole point on a `required` one: the booked train leaves at 09:10 and the
  ride takes an hour. It is no longer reported for a required candidate —
  but a required candidate who cannot be served at all still is, since
  required makes that worse and not better.
- **`-check` no longer doubts an availability that a closed day trims.** An
  availability given without a date is a pattern for every day, and it is
  no mistake for a pattern not to apply on a day the file closes. Only the
  hours lost inside an open day are reported now.
- **The demo reads on a phone.** A `-check` report is prose and was shown
  in the box built for a schedule, which keeps its columns and scrolls
  sideways: on a narrow screen the end of every line was off the edge, and
  a line nobody scrolls to is a line nobody reads. The report wraps now; a
  schedule still scrolls.
- **The demo no longer runs two sentences together.** An error ending
  without a full stop was followed by "The line is selected in the editor."
  with nothing between them.
- **The vulnerability scan no longer builds the scanner.** It installed
  `osv-scanner@latest` from source on every run, and so downloaded the whole
  of the scanner's dependency tree — none of it ours. A flaky download deep
  inside that tree failed the job with an HTTP/2 stream error, over a module
  the project does not depend on. The official reusable workflow runs a
  scanner that is already built, at a pinned version, and reports to the
  Security tab.
- **The travel in both `trip.yaml` examples.** The French one gave two
  journeys as `72h` to forbid a link, which is exactly what the previous
  version added `-check` to report, and no test looked. Both now have three
  places and no default — a default of twelve minutes made the hotel 24
  minutes from the next town instead of the 1h15 given — and the two trains
  carry no place, so the ride costs its own time once instead of being
  charged again in the journey out of the station.

## [0.11.0] - 2026-11-14 "Jack Burton" 🚚

Jack Burton drives the truck. He is not the hero, he understands none of
what happens to him, and nothing holds together without him. This version
is about the parts of a day that are nobody's goal and without which there
is no day: the booked train, the keys to hand back, the friend who comes if
she can — and about saying out loud what a file does not add up to.

### Added

- **`required: true` on a candidate.** A constraint and no longer an
  objective: the program refuses to return a schedule without them and
  names them instead, rather than quietly handing over a day that dropped
  the booked train or the keys to hand back. They are inserted first, a
  move that cannot put one of them back is thrown away, and they stay out
  of the tallies of candidates served — a given is not an achievement.
- **`optional: true` on a meeting.** It invites the recruiter without
  needing them: the candidate is complete without them, the interview is
  held with the guests who are free at that time and without the others,
  and holding it is a bonus the search looks for. The guest who comes along
  if they can — a friend on an outing, a second assessor if they are free,
  a manager who sits in when their day allows. Written in the mapping form
  of `meet`: `{Market: {}, Annick: {optional: true}}`.
- **Journeys that do not hold are reported.** A journey through other places
  counts when it is shorter, which surprises twice over. A default journey
  links every pair of places, so with a default of ten minutes no two places
  are ever more than twenty minutes apart, whatever the file says: a long
  journey given to forbid a link is void. And a default of zero is not "no
  link" but a free link, so every pair left out of the file becomes a way
  through at no cost. A place named in the journeys counts as a place even
  when nobody is met there, so a misspelt name opens a way nobody wanted.
  The program now names every journey that a way through makes shorter than
  it was given.
- **`-check`: what looks wrong in a file, without planning anything.** It
  counts what the file holds — a file meant for fifteen candidates and
  holding fourteen is wrong in a way only its author can see — and then
  names what looks like a slip of the pen without being one: a journey of
  seventy-two hours where seventy-two minutes was meant, a place named and
  never visited, two names one letter apart, an availability cut by the
  hours of the day, one reduced to the exact length of the one visit it is
  for, a person nobody meets, a priority nobody competes with. Each doubt
  names the key it bears on, the value found and what makes that value look
  wrong, so that a file can be corrected from the text alone — by a person
  or by the model that wrote it. The command exits with code 2 when it has
  something to say, and prints at most twenty doubts: a checker that cries
  wolf is a checker nobody reads.
- **How many candidates the hours allow.** Every interview takes a
  recruiter's time, so no schedule serves more candidates than the shortest
  of them fit into the hours available. The program now works that bound
  out — a sort, nothing more — and prints it: `147/200, at most 154`
  instead of `147/200 not proven`. On a day where the demand is higher than
  the hours, it is the only thing that says whether an answer is good, and
  on a campus day of two hundred students it matched, to the candidate, the
  bound an exact solver took two minutes to find. It also proves an answer
  outright where it is reached: three candidates of half an hour for one
  recruiter for one hour are two at best, with nothing to enumerate.
- `Score.Bound` carries it to a program, next to `Score.Proven`.
- **The version in the demo**, in the footer and linked to its release
  notes, and `-version` on the command. Somebody who only ever uses the
  demo had no way of seeing that a new version was out. The page reads it
  from the program, so the two cannot disagree, and a test compares it to
  this file, so raising one and forgetting the other fails the build.
- **An example of two days away** (`example/trip.yaml`), the only one that
  exercises `required`, `optional` and places together: the model turned
  around, where the party is a recruiter that can only be in one place at a
  time, every place is a recruiter with opening hours, and every visit is a
  candidate. Invented names.

### Changed

- **A move that does not yet hold every indispensable candidate stands.**
  The guard undid any move that left one of them out, which protected them
  once they were all in and forbade building them up: no single move places
  them all at once. The schedule therefore depended on the opening greedy
  having placed every one of them, with no way back if it had not. The guard
  now compares — a move that holds fewer of them than before goes back, the
  others stand. Nothing a user could reach, as far as could be shown; the
  dependence was the point.
- `.gitattributes` fixes the line endings of the repository (`* text=auto
  eol=lf`), so that `gofmt -l .` on a clone made with `core.autocrlf=true`
  no longer lists every file.

### Fixed

- **A guest who could not come lost the candidate.** The search held the
  visit without them, as `optional` asks, but the score of the schedule
  counted every request as mandatory: a candidate whose guest stayed at
  home was counted incomplete, and so lost from the tallies of candidates
  served and from its priority. The engine and the scoreboard disagreed,
  and the scoreboard is what a user reads. Found by the build server on
  `example/trip.yaml`, where the friend cannot come on the second day.

## [0.10.0] - 2026-11-12 "Thomas Anderson" 💊

Thomas Anderson is Neo's name before he chooses. The red pill or the blue
one: here you choose what the schedule is optimised for.

### Added

- **The objectives are chosen in the demo**: a block to tick them and order
  them, so that a case of the scientific literature can be run on the
  criterion of its paper without editing the file. Nothing ticked leaves the
  objectives of the problem file, which stays the right thing for an
  ordinary day.
- **The curves of the objectives in the demo**: one step chart per
  objective, drawn as the search improves, which shows what the computing
  time bought and when it stopped buying anything.
- **The objective `span`**: be over as soon as possible, from the start of
  the first interview to the end of the last one, over the whole period,
  nights included. It is the only objective that can ask for an interview to
  be held *later*: if two days are needed, the first one may as well end late
  and the second one start early.
- **`-progress-json`**: every improvement as one JSON object per line, with
  the value, its unit and the way that is better for each objective, for a
  program to read. The demo draws its curves from it.

### Fixed

- **A meeting of several requests counted as one.** The objective `meetings`
  counts the candidate/recruiter meetings held, but the search counted the
  interviews that held them: a meeting of a candidate with two recruiters at
  once counted one instead of two, so the search could drop it in favour of
  a single meeting and believe the two schedules equal. The comparison with
  the exhaustive search found it on a problem it had never drawn before.
- **An availability past the end of the day.** Somebody free until ten on a
  day that ends at half past nine was interviewed until ten: an availability
  was taken as it was given, instead of being cut to the hours of the day.
  Both the search and `Check` did it, so the schedule looked valid.

### Changed

- Go 1.27.4.

## [0.9.1] - 2026-11-11 "Dupond et Dupont" 👬

Dupond et Dupont, Thomson and Thompson in English, are the two detectives
nobody can tell apart.

### Fixed

- **The schedule returned is the last one reported.** With several workers,
  the search often ends on several schedules of the same score, and the
  progress only reports a better one: the result could then be a schedule
  the caller had never seen, as good but not the one on the last line of
  the progress. The tie now goes to the schedule reported last.

## [0.9.0] - 2026-11-11 "Lola rennt" 🏃‍♀️

### Changed

- **A tighter schedule on a full day.** Until now the search placed one
  candidate at a time, in the room the others had left. It now also re-times
  a whole day: it takes its interviews in the order of their starts, moves
  one of them in this order, and places them all again, each as early as the
  people and the gaps allow. Everybody moves, so a day nobody could improve
  by an insertion gets packed. On a dense evening of 197 interviews, the
  last one ends 100 minutes earlier than before. A day with room to spare is
  unchanged, since nothing was blocking there. The name is the film where
  the same twenty minutes are run again and again, and a few seconds of
  difference change everything.

## [0.8.0] - 2026-11-11 "Terminator" 🤖

### Added

- **Meetings**: `candidates.<name>.meetings`, meetings with several
  recruiters at once, held as given, in which a recruiter may come back
  ("I'll be back"): the shoot of an episode, with the host and the camera
  operator, then with them and a guest; a candidate who meets the lead
  alone, then with a colleague. `times` repeats a meeting, `rank` orders
  them as in `meet`; a candidate may have `meet`, `meetings`, or both, all
  or nothing. A plan file tells identical meetings apart by their order
  (`planning.Request.Meeting`).

### Changed

- The example of a tour: each episode has its meetings, and the journeys
  count the time to pack the gear, rather than a gap that would also apply
  between two meetings of the same shoot.
- The messages name three recruiters or more as "A, B and C".

### Removed

- The `lol` folder, hello worlds in esoteric languages added in 0.5.1.

## [0.7.0] - 2026-11-10 "Mary Poppins" ☂️

### Added

- **A user guide**, task by task, for people who do not program
  (`GUIDE.md`, `GUIDE.fr.md`): try an example, describe a case with an AI
  assistant or from an example, read the result, send the appointments,
  plan again when something changes, the common traps, ask for help. The
  READMEs and the online demo link to it.

### Changed

- The READMEs and the online demo start with what the program does for its
  users: "You have everybody's availabilities; igiveyouarendezvous makes the
  schedule."
- The CI skips the changes of `docs/` too, the images of the guide.

## [0.6.0] - 2026-11-10 "Phileas Fogg" 🚂

### Added

- **The gap of a recruiter**: `recruiters.<name>.min-gap`, the shortest
  time between two of their interviews, nights included: 30 minutes to
  write notes, an hour to pack the gear; `recruiter-min-gap` gives it to
  every recruiter without one (`planning.Recruiter.MinGap`).
- **Places and journeys**: `candidates.<name>.place`, such as the city of a
  shoot, and `travel`, the journeys between places, upper estimates given
  by the user: `default`, and `journeys` such as `[Paris, Lyon, 2h30]`.
  Between two interviews of a recruiter at different places, the journey
  comes on top of their gap; a journey through other places counts when
  shorter. A tour among the examples (`planning.Candidate.Place`,
  `planning.Problem.Travel`).
- **A place column** in the table (`-csv`) and in the printed schedule,
  when some candidate has a place.

## [0.5.1] - 2026-11-09 "Dan Hibiki" 🌸

### Changed

- Dependencies: `go.yaml.in/yaml/v3` 3.0.6, and the actions `checkout` v7
  and `setup-go` v7.
- The changelog links every version to its changes.

## [0.5.0] - 2026-11-08 "White Rabbit" 🐇

### Added

- **The length of a meeting**, in `meet`: `{Alice: 15m}`, or with a rank,
  `{Alice: {rank: 1, duration: 15m}}`; it wins over the candidate's
  `duration` and the recruiter's (`planning.Request.Duration`).
- **The objective `day-end`**: each day finishes as early as possible (the
  end of its last interview); shown as a time of day.
- **The schedule as a table**: `-csv schedule.csv` writes one row per
  interview (date, start, end, candidate, recruiters, fixed), for Excel or a
  mail merge of the invitations; `-csv-separator ";"` for Excel in French.
  The online demo offers it, with the separator of its language.
- **The link of a case**, in the online demo: "Copy the link of my case"
  puts the problem, compressed, after the `#` of the address, which the
  browser never sends to the server; the link opens the demo with the
  problem. With it, a section "A problem, an idea?": the link, the file,
  a message on LinkedIn or an issue on GitHub.

### Changed

- **The impossible meetings, explained**: the people available at no time
  of the period are named once (`Impossible, available at no time of the
  period: Ines`), rather than a meeting with each of their candidates; the
  others are grouped by candidate (`Impossible, never free together long
  enough: C (Lea)`). The library gives them in `Schedule.Absent`.
- The note about people without availability lists them only when most
  of the others have one: when few people have one, the day is the rule,
  on purpose.

## [0.4.1] - 2026-11-08 "Cinderella" 👠

### Changed

- The title of a release gives the name of the version, from its section
  of the changelog: `v0.4.1 Cinderella 👠` (`scripts/title.sh`).
- The CI skips the changes of documentation only (Markdown, the prompts,
  the licences, the issue forms), and a new commit on a pull request
  cancels the run of the previous one.

### Fixed

- From a start plan with fixed interviews, the search could move a
  candidate onto a fixed interview, and then stopped with "the search built
  an invalid schedule".

## [0.4.0] - 2026-11-06 "Cinderella" 👠

### Added

- **A prompt for an AI assistant** (`prompt/en.md`, `prompt/fr.md`): the
  rules described in plain words become a problem file, commented rule by
  rule, with the assumptions listed after it; tested on recruitment, a
  jury, interviews over two weeks and a podcast.
- **Community files**: a contributing guide, a code of conduct, a security
  policy, issue forms (a problem, an idea) and a pull request template.

### Changed

- The CI runs golangci-lint-action v9, on Node.js 24.

### Removed

- **The exact model of the library**: `planning.Solve`,
  `planning.ErrUnsupported`, the packages `mip` and `mip/gomilp`, and the
  dependency on go-milp. The command never used it; it only proved the
  optimum of a few candidates, on one day, and found no schedule at all on
  real cases. `planning.Search` remains, and the tests still compare it with
  an exhaustive search on small problems.

## [0.3.0] - 2026-11-03

### Added

- **Online demo**, on GitHub Pages: the examples, or any problem file, are
  planned in the browser, by the program compiled to WebAssembly; the
  schedule shows as a board, one row per person, and improves as the search
  goes on. It can start from a plan (fixed appointments, `-fix-all`,
  `-not-before`); nothing typed leaves the browser.
- **Panels**: `panels` lists recruiters who always interview together, such
  as a jury: a candidate meets the members of a panel at once, with nobody
  else, or not at all. With them, a shoot over several days in a row keeps
  each day's team together (README, other uses).
- **Examples in French** (`example/fr`, `exemples-fr/` in the zips, and in
  the demo when it is in French), and an example of a selection panel.
- A note lists the people without availability when others have one: they
  are available whenever the day allows, which may be an oversight.

### Fixed

- The problem file of the next period (`-rest`) was unreadable when every
  candidate was served and the `candidates` key had a comment.
- The linter of the CI no longer depends on a varying report of gosec.
- `planning.Schedule.Remaining` kept no joint groups; it keeps them, and the
  panels.

## [0.2.0] - 2026-11-02

### Breaking

- `max-wait` is replaced by `max-gap` (and `min-gap`); a file that still has
  it is refused, with a message that says so.
- Plan files (`-out`, `-start`) give the period, `from` and `to`, and a
  `date` for each interview, instead of a `date` at the root: a plan written
  by 0.1 is no longer read.
- The problem file of the next period (`-rest`) no longer has `from`, `to`
  and `not-before`: the next period is chosen anew.

### Added

- **Periods**: a run plans from `from` to `to` (in the file, or `-from`,
  `-to`; `-date` for one day), on the days of `weekdays` (Monday to Friday by
  default), without the `closed` dates. A candidate meets all their
  recruiters within the period, or none of them.
- **Gaps**: `min-gap` and `max-gap` bound the time between two interviews of
  a candidate, as a duration (`30m`) or calendar days (`3d`); `max-gap` may
  be `unlimited`. Back to back by default.
- **Order**: `meet` may give ranks, `{recruiter 1: 1, recruiter 2: X,
  recruiter 3: 2}`: rank 1 first, then 2; `X` at any time.
- **Planning again in the middle of a period**: `-not-before` (or
  `not-before`) keeps the fixed appointments of the days before and plans
  nothing new then.
- **Meetings**: `together: true` makes a candidate meet all their recruiters
  in one single interview, or not at all; `duration` on a candidate gives the
  length of their interviews.
- **Other uses** in the README, with three examples, also in the zips: the
  recordings of a show, the programme of a colloquium, role-playing games.
- The objectives count day by day over a period (`recruiters` counts
  recruiter-days); the output gives the date of each interview.

### Changed

- The meetings left are announced as "To plan later" (was "To plan another
  day").
- `planning.Solve`, the exact model, plans one day only, back to back or
  with any wait, without ranks; beyond, it returns
  `planning.ErrUnsupported`.
- The release workflow runs `scripts/package.sh` through `sh`, so that a
  lost executable bit no longer stops it.

## [0.1.1] - 2026-11-01

### Fixed

- The executable bit of `scripts/package.sh`, needed by the release
  workflow.

## [0.1.0] - 2026-11-01

First version: interviews planned one day at a time by a local search in
pure Go, from one problem file in YAML or JSON (with JSON schemas):
priorities, urgency, joint interviews, breaks, availabilities by date,
lexicographic objectives, fixed appointments resumed with `-start`, the
problem file of the next day with `-rest`, and ready-to-use zips for a
beginner's tutorial.

[0.9.1]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.1.1...v0.2.0
[0.1.1]: https://github.com/FrederickFrance/igiveyouarendezvous/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/FrederickFrance/igiveyouarendezvous/releases/tag/v0.1.0
