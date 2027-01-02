# igiveyouarendezvous

[![CI](https://github.com/FrederickFrance/igiveyouarendezvous/actions/workflows/ci.yml/badge.svg)](https://github.com/FrederickFrance/igiveyouarendezvous/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/FrederickFrance/igiveyouarendezvous.svg)](https://pkg.go.dev/github.com/FrederickFrance/igiveyouarendezvous)
[![DOI](https://zenodo.org/badge/DOI/10.5281/zenodo.25089508.svg)](https://doi.org/10.5281/zenodo.25089508)

**English** · [Français](README.fr.md) · [Deutsch](README.de.md) · [Italiano](README.it.md) · [ไทย](README.th.md) · [tlhIngan Hol](README.tlh.md) · [Ch'ti](README.pcd.md)

**You have everybody's availabilities; igiveyouarendezvous makes the
schedule.** Who meets whom, and when, for fifty candidates and five
recruiters over a week as well as for one day: as many candidates as possible
meet all their recruiters, and the schedule comes back as a table for a mail
merge, or as a plan to resume from. A poll such as Doodle or Framadate
collects the availabilities; this program makes the schedule that comes
after.

**[Try it online](https://frederickfrance.github.io/igiveyouarendezvous/)**: edit an example and plan it, in your browser,
without installing anything. Everything is computed on your computer: what
you type is sent nowhere. New here? The [user guide](GUIDE.md) takes you
through it, task by task.

A command and a Go library, free (0BSD or WTFPL).

Each candidate must meet some recruiters. The rules:

- a recruiter meets one candidate at a time, or several in one **sitting**
  when they have a `capacity`; a candidate may meet several recruiters in
  one joint interview when they belong to a same **joint group**, or a
  **team** as one, with whoever among its members can come;
- a candidate meets **all their recruiters in the period** planned (a day, a
  week…), or none of them;
- between two interviews of a candidate, a **minimum and a maximum gap**:
  back to back by default, or for instance at least three days apart; two
  interviews of a day never lie on both sides of a **break** such as lunch;
- the meetings of a candidate may have an **order**: this recruiter first,
  then that one, the others at any time;
- everybody has availabilities, the same every day or **by date**, and each
  recruiter an interview length;
- candidates may have a **priority**: one candidate goes before any number of
  candidates of a lower priority;
- among candidates who are worth the same, the **most urgent** go first: those
  with the fewest days left.

Everything is described in one **problem file**, in YAML or JSON. One run
plans **one period**, from a first to a last date, Monday to Friday by
default, without the holidays; the candidates who do not fit are written to
the problem file of the next period.

Not only interviews: the recordings of a show with guests who are hard to
gather, the programme of a colloquium, role-playing games… see [By use](#by-use).

## Your first schedule, step by step

No programming, no installation: follow these steps exactly, in order. (To
just try, the [online demo](https://frederickfrance.github.io/igiveyouarendezvous/) needs none of them.)

**1. Get the program.** Open the [Releases](https://github.com/FrederickFrance/igiveyouarendezvous/releases/latest) page and download the zip
of your computer:

| Your computer | The file |
|---|---|
| Windows | `igiveyouarendezvous-windows.zip` |
| Mac with an Apple chip (M1, M2…: Apple menu > About This Mac) | `igiveyouarendezvous-mac-apple.zip` |
| Mac with an Intel processor | `igiveyouarendezvous-mac-intel.zip` |
| Linux | `igiveyouarendezvous-linux.zip` |

Unzip it (on a Mac, double-click; on Windows, right-click > Extract All). You
get a folder with the program and a file named `problem.yaml`.

**2. Describe your day.** Open `problem.yaml` with a plain text editor: on
Windows, right-click > Open with > Notepad; on a Mac, right-click > Open
With > TextEdit. Put the names of your recruiters and candidates in place of
those of the example; under each candidate, `meet:` lists the recruiters
they must meet, between square brackets and separated by commas. Three
rules: keep the spaces at the start of the lines exactly as they are (two
spaces, never the Tab key); write each name the same way everywhere; leave
the colons. Save.

```yaml
day: 09:00-17:00
breaks: 12:00-13:30
duration: 1h

recruiters:
  Alice:
  Bob:

candidates:
  David:
    meet: [Alice, Bob]
  Emma:
    meet: [Bob]
```

**3. Open a terminal in the folder.**
- Windows: open the folder, click in the address bar at the top, type `cmd`,
  press Enter. A black window opens.
- Mac: open the Terminal app (Applications > Utilities), type `cd ` (with a
  space), drag the folder into the window, press Enter.
- Linux: right-click in the folder > Open in Terminal.

**4. Run it.** Type this line, then press Enter:
- Windows: `igiveyouarendezvous problem.yaml`
- Mac and Linux: `./igiveyouarendezvous problem.yaml`

Within a minute, the schedule appears: who meets whom, and when. On a Mac,
the first time, the system blocks the program because it does not know it:
open System Settings > Privacy & Security, click Open Anyway at the bottom,
and type the line again. (Windows may warn too: More info > Run anyway.)

**5. Keep the result.** To get it in a file rather than in the window, type
`igiveyouarendezvous problem.yaml > schedule.txt` (Mac and Linux: with `./`
in front), then open `schedule.txt` as in step 2.

**6. The next day.** For the people who could not fit today, type
`igiveyouarendezvous -rest tomorrow.yaml problem.yaml` (Mac and Linux: with
`./` in front). The program also writes `tomorrow.yaml`: the same file, with
only the candidates left. Complete it if needed, and use it the next day in
place of `problem.yaml`. (To plan a whole week in one go, see `from` and
`to` in `example-full.yaml`.)

**If something goes wrong**, the program tells which line of the file is
wrong: check the spaces at the start of that line, the colon, and that the
names are written as under `recruiters`. The full commented example,
`example-full.yaml`, shows everything else: availabilities by person and by
date, priorities, joint interviews… `example-panel.yaml` plans a selection
panel, and the other `example-….yaml` files other things than interviews: a
show, a colloquium, role-playing games. The folder `exemples-fr` has all of
them in French.

## Install

Go 1.27.5 or later, no C dependency:

```sh
go install github.com/FrederickFrance/igiveyouarendezvous/cmd/igiveyouarendezvous@latest
```

## How it works

A local search in pure Go: the schedule improves as long as it runs. It is
optimal on the first objective in every test case, and close on the others
(see [Quality](#quality-of-the-local-search)).

It starts with a greedy schedule, built in a millisecond with additions
only: the candidates of the highest priority first and, within a priority,
the most urgent, then the ones with the fewest meetings (ties broken at
random), each at the first
place found. It goes over that schedule once: each candidate, in the same
order, is taken out and put back at their best place, the others staying
where they are, and each candidate left out is tried again at their best
place; a change is kept when the schedule is no worse (not where a recruiter
receives several candidates at once). Then it repeats "ruin and recreate" moves: it removes a few
candidates (at random, those sharing a recruiter, those of a time window,
those who could do better…) and puts them back in the best place, trying the
possible groupings and orders of their interviews. Now and then it first
forces in a candidate left out and takes out those in the way, to put them
back after: the candidate goes where they last were, when that still fits
the rooms and the order between candidates, else to the best place as if
the recruiters were free. When the candidates put back break a rule over
several candidates (`break-spread`, a `continuous` guest), the last ones put
back are taken out again until it holds, rather than the whole move being
thrown away. A move is accepted when
the new schedule is not worse than the current one, or than the one of so
many moves ago (*late acceptance hill climbing*) — three hundredths of the
moves of the search, from 100 to 1,000 of them: accepting a slightly worse
schedule now and then gets the search out of dead ends. A move that had to
take candidates out again is accepted on the first ground only. A few times
on the way, the search goes back to the best schedule it found and forgets
what it was before, to search around it (`go-back`, among the settings of
the profiles). From there, once that schedule is the best there can be on the
first objective — everybody served, for instance —, a move is accepted by
its distance to the best schedule instead, a distance that shrinks to nothing
along the search (`deviation`).

There are two other kinds of moves. A re-timing takes a whole day, keeps
who meets whom and packs the interviews as tight as they go. A wave takes
one interview of a candidate out, pushes their other interviews of the day
away from it and puts it back where the schedule is best, even when the
candidate then waits: half an hour of waiting for one candidate sometimes
lets a recruiter's interviews follow each other. The search chooses between
the three kinds by itself: it gives more moves to the kind that has lately
improved the schedule most for the work it took. That work is counted, never
timed, so with `-iterations` the same seed gives the same schedule on every
machine (with a time limit alone, each machine goes as far as it can).
With `-exact`,
some moves also take the day of one recruiter that has a break and put its
interviews back where they leave the fewest breaks there can be, for the
recruiter and for everybody they meet: on days of one-slot meetings, as at a
business forum, that placement is worked out rather than tried. One move in
ten (`-kempe`) exchanges two times of the schedule along a chain of
interviews, each sharing somebody with the next: only the ends of the chain
change time, which carries a wait from one end to the other, or closes two
at once, where moving any one interview would open a wait for each it
closes. Four moves in five are such exchanges when each meeting is of two
recruiters at once, all of one length and on one day, as at a business
forum: giving times to them is colouring the edges of a graph, where two
colours only make paths and cycles. They change the time of the meetings
held, though, and bring in none: this waits until the objectives that only
look at who is met, listed before the first one that looks at the times, are
proven at their best (everybody served, for instance). Where these methods
come from: [References](#references). The command runs one search per core.

It stops after `-timeout`, after `-patience` without improvement, or as soon
as every objective is proven the best there can be: each reaches a bound that
no schedule passes. These are everybody served, or as many as the hours of
the recruiters allow, the shares and the loads,
and, those meetings being held, what they take at least: the number of
interviews, the time the recruiters are there, the lunch break included when
their interviews do not fit on one side of it, the days and the half-days
they come, their breaks, the end of the day. The line of the objective then
says `proven optimal`. Elsewhere, as for the waits of the candidates, nothing
is proven, even when the schedule is the best.

The longer it runs, the better: on the hardest test case, 10 minutes with a
patience of 3 minutes give 110 meetings out of an optimum of 111, against 103
with the default settings (see [Quality](#quality-of-the-local-search)).

## Usage

```sh
igiveyouarendezvous -rest week2.yaml example/problem.yaml     # the week of the file
igiveyouarendezvous -from 2026-11-16 -to 2026-11-20 -rest week3.yaml week2.yaml
igiveyouarendezvous -date 2026-11-23 week3.yaml               # one day
```

| Flag | Meaning |
|---|---|
| `-from 2026-11-16` | first day of the period to plan, in place of `from` in the file |
| `-to 2026-11-20` | last day, included, in place of `to` in the file (default: the first day) |
| `-date 2026-11-23` | one day: `-from` and `-to` at once |
| `-not-before 2026-11-18` | to plan again in the middle of the period: nothing new before this date (see below) |
| `-rest next.yaml` | write the problem file of the next period: the same, without the candidates served |
| `-objectives a,b,c` | objectives by priority, overriding the problem file |
| `-out plan.yaml` | also write the schedule to a plan file, to resume from it with `-start` |
| `-csv schedule.csv` | also write the schedule as a table, one row per interview (date, start, end, candidate, recruiters, fixed), for Excel or a mail merge of the invitations |
| `-page schedule.html` | also write the schedule day by day, as a page to read on a phone, print, or save as a PDF from the browser (see below) |
| `-page-for "Ann"` | with `-page`: the page of one person alone, a recruiter or a candidate, to send them |
| `-page-title "Three days by the sea"` | with `-page`: its title (default: `Schedule`) |
| `-page-lang fr` | with `-page`: the language of its words, `en` (default) or `fr` |
| `-ics calendars` | also write the appointments as calendars, to import in Outlook, Google Calendar, a phone…: one file for each person in this directory; `-ics all.ics`: everybody's in one (see below) |
| `-import answers.csv` | plan nothing: put the people of this table, from a spreadsheet, a form or a poll of dates, in the problem file (see [From a table](#from-a-table)) |
| `-into problem.yaml` | with `-import`: the problem file to write, never one that is there already |
| `-import-dates dmy` | with `-import`: how the dates of the table read, `dmy` (02/11 is in November) or `mdy` (in February), when it does not tell |
| `-csv-separator ";"` | the separator of the table: `,` (default), `;` (what Excel expects in French) or `tab` |
| `-show-scores screen` | show the scores the candidates give what they get (`choose`): `screen`, `csv` (a column of the table of `-csv`) or `both`; none by default, they are the candidates' own |
| `-different 3` | three schedules to choose from, 2 to 6: as many people served in each, at other times (see [below](#following-stopping-and-resuming)) |
| `-start plan.yaml` | start from this schedule instead of from scratch (see below) |
| `-call-back 0-3` | with `-start`: what calling candidates back is worth, from nobody to three; `-call-back 2`: a schedule with two at most (see [below](#following-stopping-and-resuming)) |
| `-late 20m` | with `-start`, on the day itself: everything runs late; the rest of the day waits as little as it can, and the program tells the new times (see [below](#following-stopping-and-resuming)) |
| `-late-for "Ada"` | with `-late`: the one who is late, a recruiter or a candidate (default: everybody) |
| `-now 10:20` | with `-late`: the time it is, `10:20` or `"2026-11-03 10:20"` (default: the clock of the computer) |
| `-away "Ada"` | with `-start`: Ada does not come; those who may stand in for her (`stand-ins`) hold her appointments at the times told (see [below](#following-stopping-and-resuming)). Once for each who is away |
| `-away-on 2026-11-03` | with `-away`: when they are away, a day or `"2026-11-03 10:20-18:00"` (default: the whole period) |
| `-if-away` | with `-start`: for each recruiter, how many of their appointments would be held all the same if they did not come, and by whom |
| `-why "Zoe"` | with `-start`: why this candidate is not received, and what would be enough to receive them, the least change first (see [below](#following-stopping-and-resuming)). Once for each |
| `-fix-all` | with `-start`: every candidate of the file is fixed |
| `-timeout 1m` | maximum computing time |
| `-patience 30s` | stop after this long without improvement (`0`: until the timeout) |
| `-progress` | print every improvement |
| `-progress-json` | print every improvement as one JSON object per line, for a program to read |
| `-workers N` | searches run in parallel, at least 1 (default: the number of cores) |
| `-seed N` | random seed |
| `-iterations N` | maximum moves of each search (0: no limit) |
| `-retime S` | for measurements: the share of the moves that re-time a whole day, from `0` to `1`; the search chooses when it is left out |
| `-exact S` | for measurements, experimental: the share of the moves that re-time one recruiter's day to the fewest breaks there can be, from `0` (default: never) to `1` |
| `-kempe S` | for measurements: the share of the moves that exchange two times of the schedule along a chain of interviews of the same length, from `0` to `1` (default `0.1`, and `0.8` for the meetings of two recruiters at once, of one length, on one day, once the objectives on who is met that come first are proven; `0`: never) |
| `-cut-from N` | for measurements: the interviews a candidate needs for the moves that cut a piece of their plan (its beginning, its end, or around the first or last interview of a recruiter's day) and rebuild it (default `8`; `0`: never) |
| `-moves` | for measurements: once the search is over, print what each kind of move did (see below) |
| `-move-profile default` | for measurements: the profile of the moves built in (see below) |
| `-move-profile-file f.yaml` | for measurements: a profile of the moves in a file, YAML or JSON (see below) |
| `-cpuprofile cpu.prof` | write a CPU profile of the run, for `go tool pprof` (see [Development](#development)); not in the demo |
| `-memprofile mem.prof` | write a profile of the memory allocated during the run, for `go tool pprof`; not in the demo |
| `-list-objectives` | list the objectives |

Files named `.json` are written in JSON, the others in YAML; both formats are
read whatever the name. Without a file name (or with `-`), the problem is read
from the standard input.

The command exits with code 0 when all is well, 2 when fixed appointments no
longer hold (see below), 130 when stopped by Ctrl+C (the best schedule found
so far is printed and written all the same), and 1 on an error.

The command prints the schedule by time (with the dates, over several days),
the agenda of each recruiter day by day, the value reached on each objective
and the meetings left. It also reports the **impossible** meetings: the
people available at no time of the period, then the candidates and
recruiters never free together long enough. They stay in the
problem file of the next period and will come back every time until the
availabilities change.

**A page to read or to print.** `-page schedule.html` writes the schedule
day by day: the times, what is held, with whom and where, then what is not
planned. It is one file that loads nothing, so it opens on a phone without
a network, and the browser prints it or saves it as a PDF. A list at its
top gives the page of each person, a recruiter or a candidate. The page of
a person also tells the journeys (`travel`) and the free time, from half an
hour on, between two of their appointments of a day, the lunch break included; everybody's does when
somebody holds every appointment, such as the travellers of a trip. The
journeys from `starts-at` and to `ends-at` are not told, nor the scores.
Everybody's page holds everybody's appointments, whichever is shown: to
send somebody theirs and nothing of the others', write it alone with
`-page-for "Ann"`. It names those Ann meets or was to meet, and nobody else.

**Calendars to send.** `-ics calendars` writes a file for each recruiter and
each candidate with an appointment, `Ann.ics`: their own appointments, whom
they meet and where, and nothing of the others'. Opened or imported, it fills
their calendar. The times are those of the clock on the wall, without a time
zone: a calendar shows them as they are written, wherever it is opened. After
a change, send the new file: an appointment that moved keeps its identity, so
that a calendar that goes by it moves the old one rather than adding a
second. One that is cancelled has to be taken out by hand; and the program
says which files of the directory are of another schedule, somebody having no
appointment any more. A calendar needs dates: `from` and `to`, or `-date`.

## The problem file

A [commented example](example/problem.yaml), and
[the same in JSON](example/problem.json):

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json
from: 2026-11-09
to: 2026-11-13
closed: [2026-11-11]
day: 08:00-17:00
breaks: 12:00-13:30
joint-groups:
  - [recruiter 2, recruiter 3]
recruiters:
  recruiter 1:
    duration: 30m
    availability: 09:00-12:00
  recruiter 2:                 # the defaults
  recruiter 3:
candidates:
  candidate A:
    meet: [recruiter 1, recruiter 2, recruiter 3]
    priority: 2
  candidate B:
    meet: {recruiter 1: 1, recruiter 2: X, recruiter 3: 2}
    availability:
      2026-11-09: none
      2026-11-10: 08:00-12:00
```

`recruiters` and `candidates` are mandatory, the rest is optional:

| Key | Default | Meaning |
|---|---|---|
| `from`, `to` | none | the period to plan, both days included (`to`: `from` by default), a year at most (366 days); `-from` and `-to` replace them |
| `not-before` | none | to plan again in the middle of the period: no new interview before this date (see below) |
| `weekdays` | `[mon, tue, wed, thu, fri]` | the days of the week with interviews (`mon` or `monday`…) |
| `closed` | none | dates without interviews: `[2026-11-11, 2026-12-25]` |
| `day` | `08:00-12:00` | default availability of everybody, every day; several spans allowed: `08:00-12:00, 14:00-17:00` |
| `breaks` | none | breaks such as lunch (`12:00-13:30`): no interview then, and two interviews of a candidate on a day never lie on both sides |
| `duration` | `1h` | default interview length (`45m`, `1h30`, `90`) |
| `step` | automatic | time grid, in whole minutes; by default the coarsest one on which every duration, time and pause falls |
| `min-gap` | `0` | the least time between two interviews of a candidate: a duration (`30m`, `2h`) or calendar days (`3d`) |
| `max-gap` | `0` | the most time between two interviews of a candidate: a duration, calendar days (`1d`: the next day at the latest) or `unlimited`; `0` and `0`: back to back |
| `joint-groups` | none | groups of recruiters who may interview together (see below) |
| `one-of` | none | choices made once for the whole schedule: each is a list of recruiters, or of groups of recruiters, of which the schedule meets one at most, such as `- [Early train, Late train]` (see [Outings and trips](#outings-and-trips)) |
| `panels` | none | groups of recruiters who always interview together, such as a jury, or juries by name with when they sit and where (see below) |
| `teams` | none | recruiters met as one, by naming the team in `meet`, with whoever among them can come (see below) |
| `teams.<name>.members` | mandatory | the members of the team |
| `teams.<name>.required` | all the members | those the team cannot do without; `[]`: any one of them is enough |
| `organisations` | none | groups of candidates, the delegates of an organisation, who share its meetings: any one of them holds each (see below) |
| `organisations.<name>.members` | mandatory | the delegates, among the candidates |
| `organisations.<name>.meet` | mandatory | the meetings of the organisation, written as a candidate's `meet` |
| `organisations.<name>.priority` | 1 | the priority of the organisation as a whole |
| `max-joint-size` | `0` | most meetings held together in a joint interview, that is most recruiters when each comes alone; a jury counts for one (`0`: no limit) |
| `rooms` | `0` | most interviews at the same time, whoever attends them: the rooms, tables or booths there are (`0`: no limit); or the rooms by name, with how many people they hold and when (see below) |
| `rooms.<name>.seats` | no limit | how many people the room holds, the recruiters included; `Monet: 3` is short for `Monet: {seats: 3}` |
| `rooms.<name>.availability` | every day, all day | when the room may be used, every day or by date |
| `useful-break` | `1h` | the shortest wait a recruiter can use for something else, for the objective `recruiter-crumbs` |
| `break-spread` | none | how far the recruiters' numbers of breaks may differ, among those with at least two interviews (`2`: nobody waits more than two times more often than anybody else); none: no limit |
| `precedences` | none | candidates to hold in order: pairs of names, `[[a, b], [a, c]]` asking for `a` to be over before `b` and before `c` begin (see below) |
| `apart` | none | candidates who never sit together with a recruiter who has a `capacity`: groups of names, `[[a, b], [c, d, e]]` |
| `objectives` | see below | objectives, the most important first |
| `recruiters.<name>.duration` | `duration` | length of the interviews with this recruiter; a joint interview lasts as long as its longest part |
| `recruiters.<name>.availability` | `day` | time spans of the recruiter (`none`: absent), every day or by date (see below) |
| `recruiters.<name>.min-gap` | `recruiter-min-gap` | the shortest time between two interviews of this recruiter, from the end of one to the start of the next, nights included: to write notes (`30m`), to rest (`12h`); the journeys come on top (see `travel`); `0`: none |
| `recruiters.<name>.starts-at` | none | where they are at the start of their days, a place for every day or by date (`{2027-12-14: Hotel}`): an interview at a place starts no sooner than the journey from there after the start of their day (see [Outings and trips](#outings-and-trips)) |
| `recruiters.<name>.ends-at` | none | where they are at the end of their days, written the same way: an interview at a place is over by the journey to there before the end of their day |
| `recruiters.<name>.continuous` | `false` | for a guest: once away from the visits of a day, they stay away that day (see the guests, below) |
| `recruiters.<name>.capacity` | `1` | how many candidates they receive at once, in one sitting, such as a group exercise (see [Recruiting](#recruiting)) |
| `recruiters.<name>.min-capacity` | `1` | with a `capacity`: the fewest seats a sitting is held with; with fewer, it is not held |
| `recruiters.<name>.max-meetings` | none | the most meetings held with them over the period, one per candidate who asks for them, not counting those where a panel brings them along: the interviews a company wants at a job fair |
| `recruiters.<name>.max-per-day` | none | the most interviews they hold in a day, a sitting being one; over the days, the objective `busiest-day` evens them out |
| `recruiters.<name>.min-meetings` | none | the fewest meetings held with them that `recruiter-shortfall` asks for, counted the same way |
| `recruiters.<name>.desks` | `1` | how many interviews they hold at once, each at a desk of its own with a candidate of its own: a company with several representatives (see [Recruiting](#recruiting)) |
| `recruiters.<name>.prefers` | none | when they would rather hold interviews, written as an `availability`: a wish and not a rule, for the objective `preferred-hours` |
| `recruiters.<name>.stand-ins` | none | who may hold their appointments on a day they do not come, the first ones first: `[Bob, Cid]` (see `-away`). The schedule is made without them, but for the objective `uncovered`: for an alternative it may choose, see `choose` |
| `recruiter-min-gap` | `0` | the `min-gap` of every recruiter without one of their own, such as `10m` of break for everybody |
| `candidates.<name>.meet` | mandatory without `meetings` | the recruiters to meet, one interview each, in any order, or with their ranks, the lengths of the meetings and the times they may be held (see below) |
| `candidates.<name>.choose` | none | interviews to choose among recruiters, whichever suit the schedule, with the scores the candidate gives them: `{count: 3, among: {Acme: 1, Bolt: 3, Coil: 2}}` (see [Recruiting](#recruiting)) |
| `candidates.<name>.meetings` | none | meetings with several recruiters at once, each held as given; a recruiter may come back in several (see below) |
| `candidates.<name>.availability` | `day` | time spans of the candidate, every day or by date |
| `candidates.<name>.prefers` | none | when they would rather come, written as an `availability`: a wish and not a rule, for the objective `preferred-hours` |
| `candidates.<name>.max-per-day` | none | the most interviews they have in a day: `1` for a day each, with a `max-gap` that lets the days pass (`unlimited`) |
| `candidates.<name>.priority` | `1` | the higher, the more important (objective `priorities`) |
| `candidates.<name>.required` | `false` | `true`: a constraint and no longer an objective — a schedule without this candidate is refused and they are named (see below) |
| `candidates.<name>.duration` | the recruiters' | length of the interviews of this candidate, in place of the recruiters' ones (the length of a meeting in `meet` still wins) |
| `candidates.<name>.together` | `false` | `true`: a meeting, all the recruiters at once in one interview, or not at all (see [By use](#by-use)) |
| `candidates.<name>.place` | none | where the candidate is met, such as the city of a shoot; none: no journey to or from them, such as a call (see below) |
| `candidates.<name>.track` | none | what they come for, such as the job: with a recruiter who has a `capacity`, only candidates of the same track sit together |
| `candidates.<name>.seats` | `1` | the seats they take with a recruiter who has a `capacity`: `2` for a couple invited as one |
| `travel` | none | the journeys between the places: `default`, and `journeys`, such as `[Paris, Lyon, 2h]` (see below) |

An unknown key (a typo), an unknown recruiter or a name given twice is an
error, with its line number. Inside braces, `{availability: "09:00-12:00,
14:00-16:00"}`, quote the time spans: YAML takes the comma for the end of
the value.

An availability is either the same every day, or given **by date**:

```yaml
candidates:
  candidate A:
    meet: [recruiter 1]
    availability: 09:00-12:00              # every day
  candidate B:
    meet: [recruiter 1]
    availability:                          # by date
      2026-11-03: 08:00-10:00, 14:00-17:00
      2026-11-05: 09:00-12:00
```

A person without availability is available whenever `day` allows. When
most of the others have one, it may be an oversight: the command lists them
in a note, except those whose every meeting gives its own times (see "The
times of a meeting").
A person whose availability is given by date is absent on the other dates.
A period is then needed, `from` and `to` in the file or `-from` and `-to`:
without one, the command refuses to run, and lists the dates found in the
file. Without dates anywhere, a file without period plans one day without
date, as in the tutorial.

**The period.** The interviews take place on the days of `weekdays` between
`from` and `to`, without the `closed` dates. A candidate meets all their
recruiters within the period, or none of them, and an interview never runs
past midnight.

**The gaps.** `min-gap` and `max-gap` bound the time between the end of an
interview of a candidate and the start of their next one. Durations count
the time; days count calendar days, from the date of one interview to the
date of the next, whatever the times: with `min-gap: 3d`, an interview on a
Monday is followed on Thursday at the earliest, and with `max-gap: 1d` on
Tuesday at the latest (a Friday is followed on Monday only with 3 days).

```yaml
min-gap: 0          # the default: back to back, the same day
max-gap: 0

min-gap: 3d         # at least three days between two interviews
max-gap: unlimited

min-gap: 30m        # the same day, with 30 minutes to 2 hours between
max-gap: 2h
```

**Pauses.** A pause of a few minutes after every interview is a `min-gap`
for the candidates and a `recruiter-min-gap`, or a `min-gap` of their own,
for the recruiters:

```yaml
duration: 10m
min-gap: 2m             # the candidates catch their breath
recruiter-min-gap: 2m   # the recruiters write their notes
max-gap: unlimited
```

The time grid holds the pauses: with interviews of ten minutes and a pause
of two, the next interview starts twelve minutes after the first one, not
twenty. When the pause of the candidates makes the grid five times finer,
the search first spends half of its time on the coarser one, with the
pause rounded up, then goes on from there with the exact pause, so that
the finer grid does not slow it down. A `step` written in the file is kept as it is; when the `min-gap`
or the `max-gap` of the candidates is not a multiple of it, `-check` says
what it costs (with `step: 10m` and `min-gap: 2m`, two interviews of a
candidate are twenty minutes apart at least), and a `recruiter-min-gap` that
is not a multiple of it is refused. A `max-gap` does not set the grid: it
is rounded down to it, and `-check` warns when nothing is left of it.

**The rooms.** `rooms` caps the interviews held at the same time, whoever
attends them: the rooms, tables or booths there are. Nothing else bounds
it, so twenty recruiters free at ten o'clock are all met at ten o'clock
unless the file says otherwise — right when everybody receives in their own
office, wrong in a hall with four tables. `0`, the default, is no cap.

Rooms that are not alike have names, and how many people each holds, **the
recruiters included**: a candidate before two people needs three seats. A
room may have its own hours, every day or by date, written as everywhere
else. The program then tells the room of each interview, on the screen, on
the page to print, in the table (column `room`) and in the plan (`room:
Hopper`).

```yaml
rooms:
  Hopper: {seats: 5, availability: 09:00-12:00}   # somebody else has it in the afternoon
  Monet: 3                                        # three people, all day
  Yard:                                           # anybody, all day
```

No interview is ever held without a room that holds everybody until its
end. Rooms are given last, so that the recruiters change rooms as little as
it finds; they do not weigh on the objectives. A sitting (see `capacity`)
takes a room for everybody it may receive, however many come. An
appointment announced (`fixed: true`) keeps the room written in the plan,
and the others keep theirs when they can. When that room is no longer in
the file, the appointment stays and another room is given, which a note says. A room has nothing to do with
`place`, which is for the journeys. Full example:
[a day of interviews in three rooms](example/rooms.yaml).

**The same waiting for everybody.** `break-spread` bounds the difference
between the recruiter left waiting most often and the one left waiting
least: with `break-spread: 2`, nobody waits more than two times more often
than anybody else. It is a hard constraint and not an objective, so it is
never traded away for a better score elsewhere: a schedule that breaks it
is refused, by the search and by `-check` alike. It compares the recruiters
with at least two interviews, since one interview is no waiting and nothing
to be fair about — counting those recruiters would pull the fewest down to
zero and leave the rule saying only that nobody waits more than twice at
all. Leaving the key out is no limit; `break-spread: 0` is a limit of zero,
which asks every recruiter to wait exactly as often as every other. The two
are not the same.

```yaml
rooms: 14                                # a hall with fourteen tables
break-spread: 2                          # waiting shared out evenly
objectives: [meetings, recruiter-breaks]
```

**The order between candidates.** The ranks in `meet` order the interviews
of **one** candidate; `precedences` orders candidates against each other.
Each entry is a pair, the first over before the second begins: every
interview of the first ends no later than every interview of the second
starts.

```yaml
precedences:
  - [screening, panel]     # the panel sees nobody before the screening
  - [screening, debrief]
  - [panel, debrief]       # and the debrief comes last
```

Pairs rather than ranks, because a pair says only what it says. Ranks cut
the candidates into layers, and two candidates in different layers are then
held in order even where nothing asks for it; a layering written as the
pairs it stands for asks for exactly as much as it means. The key is
optional and only as long as the orders really needed.

A candidate who is not planned holds nobody back: the order applies between
the interviews that take place. A cycle is refused, with the way round
named, since a cycle spread over several lines has no one pair at fault.

**The order.** `meet` is a list, in any order, or the recruiters with their
ranks: rank 1 first, then the rank 2, and so on; `X` (or `any`, or nothing)
at any time. With `{recruiter 1: 1, recruiter 2: X, recruiter 3: 2}`,
recruiter 1 comes before recruiter 3, and recruiter 2 before, between or
after them. Several recruiters may have the same rank, in any order between
them; a joint interview never mixes two ranks.

**The length of a meeting.** A meeting may have its own length, in place of
the candidate's `duration`, or else the recruiter's: `meet: {Alice: 15m,
Bob: 6m}`, or with a rank, `{Alice: {rank: 1, duration: 15m}}`. A bare
number is a rank: a length needs its unit (`15m`, `1h30`). A joint
interview lasts as long as its longest meeting.

**The times of a meeting.** A meeting may have times of its own, the only
ones it may be held at, within those of the candidate and of the recruiter:
`meet: {Guide: {availability: 09:00-12:00}}`, every day or by date, written
as the availability of a person is. A visit that a guide gives in the
morning only, a train met at its hour: the times are written once, on the
meeting they are the times of. With a choice, each alternative has its own
([one train or the other](example/trains.yaml)). The key goes in an entry
of `meet` written between braces, that of a candidate or of an
organisation: a panel met by its name sits at its own times, given in
`panels`, and a team has those of its members. A meeting whose times are by
date counts for `urgency` as a person whose availability is: the candidate
who meets somebody on one date only can only come on that date (see
`urgency`, below). `-check` tells a meeting that does not fit in its own
times, within the hours of the day and outside the breaks. It does not
count the people, nor times that are all on closed days; and when a visit
gathers several choices, an alternative is checked against the meetings
that are always held, not against the alternatives of the other choices.
Its silence is no proof that a meeting can be held.

**Joint groups.** A candidate who must meet recruiters of a same group
**may** meet them in one joint interview, or in separate ones. A recruiter
may belong to several groups, and a joint interview needs all its recruiters
in one group: with `[[R2, R3], [R3, R4]]`, 2+3 and 3+4 are possible, 2+4 is
not. A recruiter of no group always interviews alone; without groups, every
interview is one-to-one.

**Panels.** Recruiters who always interview together, such as a jury:
`panels: [[Alice, Bob, Chloé]]`. The members of a panel that a candidate
must meet, the candidate meets in one interview, with nobody else, or not at
all: never one after the other. A recruiter belongs to one panel at most,
and then to no joint group; `max-joint-size` does not apply to panels. Full
example: [a selection panel](example/panel.yaml).

**Panels by name.** A panel may also have a name, the times it sits and its
room; the candidate then meets it by its name, and may meet one of several,
as a choice: a defence before one of the juries of the week.

```yaml
panels:
  Jury 1: {members: [Ana, Bea, Cal], availability: {2026-06-15: 09:00-12:00}, place: Room A}
  Jury 2: {members: [Ana, Dan, Eve], availability: {2026-06-16: 14:00-17:00}, place: Room B}
candidates:
  Student:
    meet: {Sup: {}, Jury 1: {choice: jury}, Jury 2: {choice: jury}}
    together: true
```

The times of a panel are when it sits, on top of the availabilities of its
members, who may sit on other panels at other times (Ana here). Someone the
candidate meets on their own account and who sits on the panel chosen, a
supervisor on the jury, is there once. A panel with a room and met alone
asks for the candidate to have that place instead. Full example:
[defences before one of three juries](example/defences.yaml).

**Teams.** A team is recruiters met as one, whoever among them can come:
the candidate names the team in `meet`, and meets in one interview the
members the team cannot do without (`required`, all of them when the key is
left out) and the others who are free then: a hiring team where the manager
must be there and the others come with their own questions. With
`required: []`, any one member is enough.

```yaml
teams:
  Hiring: {members: [Mia, Noah, Olga], required: [Mia]}
recruiters:
  Mia: {capacity: 3}
  Noah: {capacity: 2}
  Olga: {capacity: 3}
candidates:
  Anselme: {meet: [Hiring, Farah]}
```

A team counts as one meeting in `meetings`, whoever comes, and
`team-members` counts the members present. It comes last by default when a
candidate meets a team: a member who is not required then comes only where
nothing that comes before is the worse for it, such as a recruiter who
would otherwise not come in that day. Put it earlier to bring them along
at that price. A team whose members have a `capacity` receives several
candidates at once, as many as all its members present can receive: with
Noah, who has room for two, a sitting holds two at most; Mia and Olga alone
hold three. Only the same members of the same team sit together, and a
member keeps their other meetings and may be in several teams. A team takes
no choice or place of its own.

The meeting with a team may itself be optional,
`meet: {Farah: {}, Hiring: {optional: true}}`: the candidate is served
without it, and it takes place, or not at all, with the members the team
cannot do without and those of the others who are free — the whole team
for a candidate who would only gain by meeting it, when their day allows.
Held, it counts one meeting in `meetings` and in the share of `fair-share`,
and its members in `team-members`: one of the three must be among the
`objectives` for it to take place, which `-check` reports. Full example: [a hiring team, two
candidates at a time](example/team.yaml).

**Organisations.** An organisation sends several delegates, and any one of
them may hold each of its meetings: a company at a trade fair, whose people
share out the stands to visit. Its `meet` is written as a candidate's
(recruiters, choices, teams, guests, ranks, durations), and each of its
meetings is held once, by the delegate the search chooses. A delegate keeps
their own meetings, and may have none: written bare, `Alice:`, or with
`meet: []` next to other keys.

```yaml
organisations:
  Acme: {members: [Alice, Bruno], meet: [Rose, [Sam, Tom]], priority: 2}
recruiters: {Rose: , Sam: , Tom: , Victor: }
candidates:
  Alice:
  Bruno: {meet: [Victor]}
```

The organisation counts as one candidate in `complete-candidates`,
`priorities` and `urgency`: complete when each of its meetings is held,
whoever held it; its days left are those on which one delegate or another
can come with its recruiters. Its meetings count once in `meetings`, and the
output lists those left under its name. Two delegates never hold the same
meeting together. `fair-share` does not share the meetings of an
organisation out, and refuses them.

When candidates choose among several panels and each brings people of their
own (a supervisor, a referee), have `recruiter-places` among the
objectives: the search then gathers the candidates of the same person
before the same panel before it sets any time, so that this person goes to
fewer rooms. Before or after `recruiter-visits` and `recruiter-breaks`, it
comes to the same; last of all, it has little left to decide. Put
`recruiter-idle` after the visits or the breaks: these are counts, which
many schedules share, and the idle time tells them apart and leads the
search to fewer of them. For instance:
`[complete-candidates, recruiter-places, recruiter-visits, recruiter-idle]`.

**Meetings.** `meet` gives one interview per recruiter; `meetings` gives
meetings with several recruiters at once, held as given, with nobody else,
in which a recruiter may come back: the shoot of an episode, with the host
and the camera operator, then with them and a guest; or a candidate who
meets the lead alone, then with a colleague.

```yaml
candidates:
  episode Lille:
    meetings:
      - {with: [Host, Camera], duration: 1h, times: 2}   # two such meetings
      - {with: [Host, Camera, Nathan], duration: 2h, rank: 2, name: interview}
```

`times` repeats a meeting (64 times at most, the most interviews a
candidate holds), `rank` orders the meetings as in `meet` (`1`
first, `X` any time). A meeting lasts its `duration`, or else the
candidate's, or else the default `duration` of the file, never a
recruiter's, since they are several. The candidate meets all of `meet` and
all of `meetings`, or nothing; the gaps (`min-gap`, `max-gap`) apply between
all their interviews, and the `min-gap` of a recruiter between two meetings
of the same candidate too. `together: true` is a shortcut for one meeting
with everybody of `meet`, so it does not go with `meetings`. `name` tells a
meeting apart in a plan file, and nowhere else: the plan says which
interview holds it, whatever else is alike (see *Following, stopping and
resuming*); a candidate has one meeting of a name, its copies (`times`)
aside.

**Places and journeys.** A candidate may have a `place`, such as the city
of a shoot; the recruiters travel from one to the next. Between two
interviews of a recruiter at different places, they need the journey, plus
their `min-gap`, nights included. The journeys are upper estimates that you
give, door to door: the program computes no route.

```yaml
travel:
  default: 5h                 # any journey not listed
  journeys:
    - [Paris, Lyon, 2h30]     # both ways
    - [Lyon, Marseille, 2h]
candidates:
  episode 1:
    meet: [Host, Guest 1]
    together: true
    place: Lyon
```

A journey through other places counts when it is shorter: Paris to
Marseille takes at most 2h30 plus 2h here. That is what makes a default
dangerous, since it links every pair: with `default: 10m`, no two places
are ever more than twenty minutes apart, whatever the file says, and a long
journey written to forbid a link does not forbid it. **A default is safe
only when every journey listed is shorter than it** — as the `5h` above is.
Beside a complete list it is never consulted at all, and `-check` says so:
take it out, so that a place added later without its journeys is refused
rather than given a value nothing checks. Without `default`, the journeys
need not list every pair: a pair reached through other places costs that
way, so Paris to Marseille needs no line once Paris to Lyon and Lyon to
Marseille are given. `-check` shows the times worked out that way, with the
way through, so they can be looked over before they are trusted. Two places
that nothing links at all are refused: there is no time to plan with, and
holding them to be the same place is how a schedule comes out impossible on
the day. With a `default`, the command notes a place that no journey names,
which may be a typo. A candidate without place takes
no journey, but a recruiter still travels from Paris to Lyon around them.
On the time grid, the journeys are rounded up to 5 minutes: `2h07` counts
as `2h10`, rather than making a grid of one minute. Full example: [a
tour](example/tour.yaml).

**Journeys hold together.** A journey through other places counts when it
is shorter, so the times you give have to be consistent: Paris to Dijon
cannot take longer than Paris to Lyon and then Lyon to Dijon. Two things
follow, and both surprise. A **default journey links every pair of
places**, so with a default of ten minutes no two places are ever more
than twenty minutes apart, whatever the file says — a long journey given
to forbid a link is void. And **a default of zero is not "no link", it is
a free link**: every pair you leave out of the file becomes a way through
at no cost. A place named in `journeys` is a place even when no candidate
is met there, so a misspelt name opens a way nobody wanted. The program
reports every journey a way through makes shorter than you gave it.

**The next period.** `-rest` writes the problem file again, with the
candidates served removed; the others keep all their meetings. The period
(`from`, `to`, `not-before`), planned, is removed, for the next one to be
chosen. Everything else is kept as it is, the comments too in YAML (but not
the blank lines), so that the file of the next period can be edited by hand
like the first one: new candidates, new availabilities…

### In an editor

The JSON schemas of the [problem file](schema/problem.schema.json) and of the
[plan file](schema/plan.schema.json) let an editor check the files as they
are typed, with completion and the documentation of each key. In VS Code, for
YAML (with the Red Hat YAML extension), a first line such as:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json
```

and for JSON, a key:

```json
{"$schema": "https://raw.githubusercontent.com/FrederickFrance/igiveyouarendezvous/main/schema/problem.schema.json"}
```

A relative path to a local copy of the schema works too. The `$schema` key is
ignored by the command.

### With an AI assistant

To avoid writing the YAML yourself: [a prompt](prompt/en.md) to copy into an
AI assistant (Claude, ChatGPT, Mistral…), followed by your rules in plain
words ("every candidate first meets HR for 30 minutes, then the manager…").
The assistant writes the file, commented rule by rule, and says what it
assumed; the program checks it, and an error, with its line number, goes
back to the assistant to correct.

Whatever you type goes to the assistant's provider: give placeholders
(`Candidate 1`, initials), and put the real names back in the file
afterwards. The demo and the program send nothing anywhere.

### From a table

The names and the availabilities are often in a table already: a
spreadsheet, the answers to a form, a poll of dates. Save it as CSV, then:

```sh
igiveyouarendezvous -import answers.csv -into problem.yaml settings.yaml
```

`settings.yaml` is a problem file that may hold the settings alone, `day`,
`breaks`, `duration`, and the recruiters; leave it out to start from the
table alone. The people of the table are added to it, and the result is a
problem file like another, `problem.yaml`, to read over before planning.
The program says what it understood: who is new, the days, which columns it
did not read. Somebody the file has already, whatever the capitals and the
accents, takes what the table says and keeps the rest, their times on other
dates included.

Two shapes are read:

- **one line of titles, then a line for each person** (or for each meeting:
  the lines of one person add up). The columns, in any order, in English or
  in French: `name`, or `first name` and `last name` (`candidate` and
  `recruiter` say which they are, and side by side, who meets whom); `meet`,
  whom they meet, separated by commas; `availability`; `priority`, `duration`, `place`, `track`, `seats`.
  A column titled with a date, alone or with a time (`2 November 2026`,
  `02/11/2026 9h-10h`, or a line of a grid of Google Forms, `Your times
  [Monday 2 November]`), says when they are free: `9:00-12:00, 14:00-16:00`,
  `from 2 pm`, `morning`, `all day`, `yes`, or nothing for not at all;
- **the poll of dates of Framadate**, as it exports it: every slot answered
  yes, and those answered "if need be", which the program counts and tells.

Who answered a poll or a form twice changed their mind: the last answer
counts. Without a column saying whom they meet, the new candidates meet every
recruiter. The dates give the period when the file has none. What reads two
ways is refused rather than guessed: `2-4`, which may be hours of the morning
or of the afternoon; a date beside the wrong day of the week; 02/11/2026,
unless the rest of the table settles it, or `-import-dates`. Two small tables to try: [a
poll](example/tables/framadate.csv), [a form](example/tables/form.csv).
The demo reads a table too, and it stays in your browser.

## By use

The program places "candidates" who must meet "recruiters", each in one
place at a time. Many other plannings fit this mould: the names of the keys
stay, only their meaning changes.

Most of the keys below serve one use only; left out, they change nothing for
the others. A setting with nothing after its colon, or `~`, is a setting left
out, whether of the file, of a recruiter or of a candidate (an editor that
reads the schema of the file flags it). It is not so for a name (`Ada:` is a
recruiter with the settings of the file), for `recruiters:` and `candidates:`
themselves (empty, not missing), for a date, nor, a rank apart, inside an
entry of `meet`, `meetings` or `choose`, where a value is expected.

### Recruiting

Interviews proper: candidates, recruiters, ranks, joint interviews and
panels (see [the problem file](#the-problem-file)), priorities and urgency.
See [example/problem.yaml](example/problem.yaml),
[example/panel.yaml](example/panel.yaml) and
[example/assessors.yaml](example/assessors.yaml).

**One recruiter among several** is a list within the list of `meet`: `meet:
[Manager, [Ada, Ben, Cleo]]` meets the manager and one of the three
assessors, whoever suits the schedule. In the mapping form, the alternatives
carry the same `choice`, any name, and share their rank: `{Manager: 1, Ada:
{rank: 2, choice: assessor}, Ben: {rank: 2, choice: assessor}}`. In a
meeting, it is a list within `with`: `{with: [Host, [Camera 1, Camera 2]]}`.
The candidate is complete with any one of them, the choice counts as one
meeting in `meetings`, and the others are not to plan later: they were not
needed. With `optional: true` on all of them, the choice is a guest who may
be any of them, or nobody. A choice is never met twice in one interview,
even jointly, and its alternatives are not members of a panel, which is met
whole. See [example/assessors.yaml](example/assessors.yaml).

**Interviews to choose, with preferences** — a job fair or a conference
where each student meets three companies of fifteen, after what they said
of each — is `choose`:

```yaml
candidates:
  Ada:
    choose: {count: 3, among: {Acme: 1, Bolt: 3, Coil: 2, Dyna: 5}}
```

Ada has three interviews, each with a different company of the four,
whichever suit the schedule. The numbers are her scores, from 1, "very
interested", to 99 (5 is "not at all" on a scale of five); without them,
`among` is a plain list. `regret` counts each regret a candidate may have
apart, 256 of them at most: a scale of five or ten is plenty. `preferences` lowers the scores summed over the
candidates, a choice not held counting its worst score, and `regret` what
each candidate gets above the best they could have, the worst served first:
`[complete-candidates, regret, preferences]` asks, as the interview
assignment problem of CSPLib does, for the fewest candidates far from their
best, then for the best scores in all. A candidate may have several groups,
in a list, and `meet` besides, without the recruiters of `choose`. The
scores stay with the problem: a plan does not show them, only the values of
the objectives, nor does the output, unless `-show-scores` asks. See [example/jobfair.yaml](example/jobfair.yaml).

A company that wants some interviews, and no more, has `max-meetings`, the
most meetings held with them, and `min-meetings`, the fewest that the
objective `recruiter-shortfall` asks for: first among the objectives, it
makes the minimums rules wherever they can be kept, as in
`[recruiter-shortfall, complete-candidates, regret, preferences]`.

**Several interviews at once**, a company with several representatives, is
`desks` on the recruiter: `Acme: {desks: 2}` holds up to two interviews at
the same time, each at a desk of its own, with a candidate of its own, from
its own start to its own end. Each desk has the recruiter's availability,
gap and duration. A candidate meets Acme once, at one desk, whether by
`meet` or `choose`, and `min-meetings` and `max-meetings` count the meetings
of all the desks. The schedule tells the desk of each interview: `Acme
(desk 2)` in the output, `desk: 2` in the plan, a column `desk` in the
table; the desks of a recruiter are numbered in the order of their first
interviews. In a plan given to resume (`-start`), an interview without a
desk takes the first one free for it, gap and journeys included, once those
with a desk are placed; `desk: 1` is the only desk of a recruiter at one.
`changes` and `changed-agendas` compare the recruiters, not their desks: an
interview moved to another desk of the same recruiter, at the same time,
is no change. For the objectives on the recruiters' days, such as
`recruiter-idle` or `busiest-day`, each desk is a day of its own. Such a recruiter meets
their candidates alone: no joint interview, panel or team, no sitting
(`capacity`), not a guest, not with a jury, not in a meeting of several
(`meetings`), not asked by a candidate who meets everybody together
(`together`), and not with `recruiter-fair-share`, which would not tell
them from their desks.

**Several candidates at once**, for a group exercise or a presentation, is a
`capacity` on the recruiter: `Farah: {capacity: 4}` receives up to four
candidates in one sitting. Those of a sitting come and leave together, at
the same place, and share their `track`, what they come for, such as the
job: `Anselme: {track: developer, meet: [Farah, Gaspard]}`. The capacity
holds for every interview of that recruiter, a sitting may hold one
candidate only, and the program chooses how many sittings there are, when,
and who is in which. For the candidate it is a meeting like another, which
goes along with their interviews one to one with the other recruiters; for
the recruiter and for the rooms, a sitting counts once. When a schedule is
resumed (`-start`), a sitting already announced keeps its free seats, and
the candidates planned later may still join it. Such a recruiter sits
alone: no joint interview, no panel, not a guest; but one may choose
between several of them (see [Dinners and groups](#dinners-and-groups)). The
days of a problem with sittings are not re-timed as a whole, so the
recruiters' days may come out a little less tidy. See
[example/sitting.yaml](example/sitting.yaml).

### Dinners and groups

A dinner, a table of players or a workshop is a recruiter with a `capacity`,
and the guests are the candidates:

```yaml
apart:
  - [Iris, Jonas]                # not at the same table, whatever the evening
objectives: [complete-candidates, encounters]
recruiters:
  Monday dinner:  {capacity: 6, min-capacity: 4, availability: {2027-03-08: 20:00-22:00}}
  Tuesday dinner: {capacity: 6, min-capacity: 4, availability: {2027-03-09: 20:00-22:00}}
candidates:
  Ada and Bert:
    seats: 2                     # a couple: two chairs
    choose: {count: 1, among: [Monday dinner, Tuesday dinner]}
```

`min-capacity` is the fewest seats taken for a dinner to be held: with fewer
guests it is not held, and they are placed elsewhere or left out. One
announced already (`-start`, fixed) is held whoever comes. `seats` counts
the chairs of those invited as one, a couple or a family, against both
numbers. `apart` keeps people from one table, and says nothing of their
other appointments. `choose` lets a guest come to some of the evenings,
whichever suit the plan, `meet` to those named.

`encounters`, among the objectives, counts the pairs of guests who sat at the
same table at least once, and raises it: two who meet three times count as
one pair, so the tables mix. It is proven the best when everybody has as
many new faces as their seats allow. For several tables at the same hour,
write a recruiter for each. See [example/dinners.yaml](example/dinners.yaml).

### Meetings, recordings and shoots

**Meetings: everybody at once.** With `together: true`, a candidate meets all
their recruiters in one single interview, whatever the joint groups, or not
at all: a recording, a game, a meeting. The program finds a time when all of
them are free; when there is none, the meeting is not planned (and listed as
impossible), never split into pieces. `duration` on the candidate gives its
length. A single meeting is what a poll such as Doodle does; the program
helps when several meetings compete for the same people.

```yaml
from: 2026-11-16
to: 2026-11-20
day: 09:00-18:00
recruiters:              # the people
  Camille (host):
  Ada: {availability: {2026-11-17: 09:00-12:00, 2026-11-19: 14:00-18:00}}
  Blaise: {availability: {2026-11-19: 09:00-18:00}}
candidates:              # the episodes
  the joys of operations research:
    meet: [Camille (host), Ada, Blaise]
    together: true
    duration: 2h
  a short one on scheduling:
    meet: [Camille (host), Blaise]
    together: true
    duration: 30m
```

The host is in every episode: as a "recruiter" does one thing at a time, two
recordings never overlap, and the guests shared by several episodes neither.
Full examples ([in French](example/fr) too): [the recordings of a show](example/show.yaml),
[role-playing games](example/roleplay.yaml) whose game master runs two
tables.

**A shoot over several days in a row.** The shoot is one candidate; each
day of it is a panel by name, with the whole team; the ranks give the
order of the days, and the gaps make them follow each other:

```yaml
min-gap: 1d
max-gap: 1d
panels:
  Team day 1: {members: [Ada, Blaise]}
  Team day 2: {members: [Ada, Blaise]}
candidates:
  the shoot:
    duration: 6h
    meet: {Team day 1: 1, Team day 2: 2}
```

Without two days in a row with the whole team, the shoot is not planned.
Ada is Ada on both days: another recording of hers, in the same file,
cannot fall on a day of the shoot. (Before v0.20, each person had to be
written once a day, `Ada day 1` and `Ada day 2`, and the program could not
see that they were the same person.)

**Shoots in several cities.** The shoot of an episode is a candidate, at
its `place`, with its `meetings`: the host and the camera operator, alone or
with a guest, all recruiters. The team travels between the cities with the
journeys of `travel`, which may include the time to pack the gear: a
`min-gap` would also apply between two meetings of the same shoot. See [the
example of a tour](example/tour.yaml).

### A programme: colloquia and games

**A programme: one thing after the other.** For a colloquium in one room,
the colloquium is the candidate and the speakers its recruiters: it is in one
place at a time, so the talks follow each other. Each speaker's `duration` is
the length of their talk, the ranks put the opening first and the closing
last, and their availabilities fix their days ([full
example](example/colloquium.yaml)):

```yaml
day: 09:00-12:00, 14:00-17:00   # lunch as a gap in the day: talks before and after
max-gap: unlimited
objectives: [complete-candidates, earliest]
candidates:
  colloquium:
    meet: {opening: 1, Ada: 2, Blaise: 2, Grace: 2, closing: 3}
```

Some traps:
- the lunch goes in `day`, not in `breaks`: a break forbids the interviews of
  a candidate on both sides of it on the same day, so a day would have talks
  in the morning or in the afternoon only;
- the objective `candidate-wait` counts the lunch as waiting, and packs the
  talks into the mornings: leave it out;
- all or nothing: a speaker who cannot be placed leaves the whole colloquium
  unplanned (the output says who); one room only.

Role-playing games work the same way: each game is a candidate, the players
and the game master its recruiters. See
[example/roleplay.yaml](example/roleplay.yaml) and
[example/colloquium.yaml](example/colloquium.yaml).

### Outings and trips

Not only interviews, and not only a working day: the same file plans [two
days away by train](example/trip.yaml), commented line by line. The model
turns around: the family or the group is a recruiter, which is in one place
at a time; every place is a recruiter too, whose availability is its opening
hours; every visit is a candidate, a meeting between the two. The hotel and
the trains are `required`, a friend joins some of the visits as a guest, and
the lunch is at one of two places.

A journey is a length and no timetable, so a train that leaves at an hour
is written as three candidates, each pinned by a window of its own length:
the platform, at the station it leaves from; the ride, which has no place;
getting off, at the station it arrives at. And each town is a recruiter
too, "In the next town", there between the two trains and met by every
visit of that town: nothing is visited there before the train gets in. The
example shows both.

**Where the day starts and ends.** A journey is counted between two visits,
and nothing brings the group back at night: the day would end wherever the
last visit is. `ends-at` on the group says where it sleeps, and `starts-at`
where it wakes up, a place for every day or a place by date:

```yaml
recruiters:
  Us:
    ends-at: {2027-12-13: Hotel}   # the first evening
    starts-at: {2027-12-14: Hotel} # the second morning
```

A visit at a place then starts no sooner than the journey from the hotel
after the start of the group's day, and is over by the journey back before
its end; the day of the group runs from the first time it is available that
day to the last, whatever the hours off in between, and a break of the
period (`breaks`) is no time off of the group. The days that are not listed
have none: the first day of the example starts off a train, and the last
one ends on one. A visit without a place is held on the way, and is under
neither. Nothing is counted between the place an evening ends at and
another one the next morning starts from: the file says the group is
there. A visit that such a journey alone forbids is said so when the
schedule is printed, apart from those whose hours never meet. It is for a
recruiter who goes from an office to their interviews as well.

**One train or the other.** A choice (`choice`, in `meet`) is made by each
candidate for itself: with two trains to take, nothing keeps the platform
from being that of the first and the ride that of the second. `one-of`
makes the choice once for the whole schedule: of the recruiters it lists,
or of the groups of recruiters, the schedule meets one at most.

```yaml
one-of:
  - [[Train of 08:45, In the next town from 09:45], [Train of 10:45, In the next town from 11:45]]

recruiters:
  Train of 08:45:
  Train of 10:45:
  In the next town from 09:45:
    availability: 09:45-16:30
  In the next town from 11:45:
    availability: 11:45-16:30

candidates:
  On the platform:
    meet:
      Us: {}
      Train of 08:45: {choice: train, availability: 08:30-08:40} # its platform
      Train of 10:45: {choice: train, availability: 10:30-10:40}
    together: true
    duration: 10m
    required: true
  The market:
    meet: {Us: {}, In the next town from 09:45: {choice: there}, In the next town from 11:45: {choice: there}, Market: {}}
    together: true
```

Each step of a train is a candidate that meets one train of the two, at the
hour that train has for the step, and each visit meets the town at the
hours one of them gets there. An entry of `meet` may have an `availability`
of its own, as this one has: the only times that meeting is held, every day
or by date, within those of the candidate and of the recruiter, so that
the hour of a step is written once, on the step it is the hour of. Any
entry may have one, except that of a panel, which has its own, and that of
a team, which has those of its members (see "The times of a meeting").
[The whole day](example/trains.yaml) is an example, commented line by line.
Whoever takes a step of the first train then takes no step of the second,
and no visit at its hours. A choice is a list of two recruiters
or more, or of groups of them (`[Early train, Late train]`), and the key is
a list of choices. The program plans each combination, with an equal share
of the time or of the moves, and keeps the best schedule. The bounds it
gives are those of the file without the key, which hold with it: the key
only forbids schedules. A recruiter is in one group at most, and holds
interviews at one desk. An appointment already announced (`-start`, with
`-fix-all` or `fixed: true`) is kept: its train is then the one of the
whole schedule, and the other is not tried. Appointments announced with
both trains cannot all be kept: those of the train that has the most of
them are, and the program says which ones it leaves out.

**`required: true`** makes a candidate a constraint instead of an
objective: the program refuses to return a schedule without them and
names them instead. It is for what the day is built around and carries no
interest of its own — the train that was booked, the keys handed back at
the hotel, the room given back at six. A `priority` ranks what one would
rather have; this says there is nothing to rank, so a required candidate
stays out of the tallies of candidates served.

**`optional: true`** on one of the recruiters of `meet` invites them
without needing them: `meet: {Market: {}, Annick: {optional: true}}`. The
candidate is complete without them, and the interview is held with the
guests who are free at that time and without the others, each on their
own account. It is the guest who comes along if they can — a friend on
an outing, a second assessor if they are free, a manager who sits in on
an interview when their day allows. An interview is never given up for a
guest: it is held without them when they cannot be there at an hour that
suits the others. Once it is held, the guest who missed it is not asked
again: the candidate is served, and is not in the file of what is left
(`-rest`). A guest costs their time like anybody, and `meetings` and
`guest-time` are the only objectives that count them, how often and how
long: they come when one of them ranks before the objectives on the
recruiters' time, as `meetings` does by default, and never when neither is
among the `objectives`, which `-check` reports. A candidate whose every
meeting is optional is a bonus: counted in `meetings`, never among the
candidates served.

In a visit (`together: true`), a guest may have a length of their own, the
visit's when they come: `meet: {Us: {}, Museum: {}, Guide: {optional: true,
duration: 1h30m}}` with `duration: 1h` is an hour's visit, an hour and a
half with the guide; the longer one is held with the guide only where it
fits. The same holds for one of a choice (the lunch that takes longer at
the market). A visit lasts as long as its longest part there, so such a
length only lengthens it.

Between two schedules as good on every objective, the one where a guest
does not leave the day's visits and come back to a later one is preferred: the friend is with us at the
market and the cathedral, not at the market, away for the cathedral and
back for the museum. To forbid it outright, give the guest
`continuous: true` among the recruiters: once away from the day's visits,
they stay away that day (they may still come late or leave early). A
visit that needs them, where they are not optional, counts like the
others: missing the cathedral, the friend who has the museum tickets
cannot be there for the museum, so the search keeps her with us or away
until the museum, never both.

Each of a choice may say where the candidate is met when it is the one
chosen, for the journeys: `Lunch: {meet: {Us: {}, Bistro: {choice: lunch,
place: Old town}, Café: {choice: lunch, place: Next town}}, together: true}`
is lunch at the bistro or at the café, whichever the journeys before and
after allow. Only the alternatives of one choice of a candidate have places.

## Objectives

| Name | Meaning |
|---|---|
| `priorities` | maximise the candidates who meet all their recruiters, priority level by priority level, the highest first |
| `urgency` | among them, prefer the candidates with the fewest days left (see below) |
| `complete-candidates` | maximise the candidates who meet all their recruiters, whatever their priority |
| `guest-time` | maximise the time the guests (`optional: true`) spend in the interviews they come to: a guest with you for a long visit counts more than one who looks in on a short one |
| `meetings` | maximise the meetings held |
| `team-members` | maximise the members of the teams present at the meetings with them; last by default when a candidate meets a team (see `teams`) |
| `fair-share` | share the meetings out fairly between the candidates: raise the share of what they asked that the worst served gets, then the next, and so on (see below) |
| `recruiter-fair-share` | the same between the recruiters: raise the share of the meetings asked of them that the worst served recruiter gets, then the next, and so on (see below) |
| `recruiters` | minimise the recruiters who have at least one interview, day by day: a recruiter who comes on two days counts two |
| `recruiter-half-days` | minimise the half-days (morning, afternoon) in which recruiters have an interview, summed over the recruiters and the days |
| `recruiter-places` | minimise the places where recruiters have an interview, day by day: the rooms a member of several juries goes to; without places, the days they come |
| `recruiter-visits` | minimise the times recruiters come in: each run of interviews in a row counts one, day by day, so a day with one break counts two (`recruiters` and `recruiter-breaks` added together: the "blocks" of a teacher at thesis defences) |
| `interviews` | minimise the interviews, so group meetings when allowed |
| `recruiter-span` | minimise the time recruiters spend from the start of their first interview to the end of their last, day by day |
| `recruiter-breaks` | minimise the times a recruiter is left waiting between two interviews of a day, counting each wait once however long it lasts |
| `recruiter-idle` | minimise the free time inside the recruiters' days: from their first interview to the end of their last, less the interviews themselves |
| `recruiter-idle-spread` | minimise the difference between the recruiter with the most free time inside their day and the one with the least, among those with at least two interviews that day |
| `recruiter-idle-max` | minimise the free time inside the day of the recruiter who has the most of it, all their waits of that day together: the day where somebody waits the most |
| `recruiter-crumbs` | minimise the free time of the recruiters lost in waits too short to be of use, shorter than `useful-break` (an hour by default); a longer wait costs nothing, and lunch cuts one in two (`breaks`; a hole left in `day` does not) |
| `preferred-hours` | minimise the interviews at other hours than those the people there prefer (`prefers`), one for each of them; last by default when somebody prefers some hours (see below) |
| `uncovered` | minimise the interviews where nobody could stand in for the recruiter: none of their `stand-ins` is there and free then (see [below](#following-stopping-and-resuming)) |
| `busiest-day` | over several days: share each recruiter's interviews out between them, by minimising how many they hold on their busiest day, summed over the recruiters (see below) |
| `recruiter-load` | share the work out between the recruiters: minimise the time the most loaded recruiter spends in interviews, then the next, and so on (see below) |
| `regret` | share the preferences out fairly: lower the regret of the worst-served candidate, what they get above the best they could have, then of the next, and so on (see [Recruiting](#recruiting)) |
| `preferences` | minimise the scores the candidates give what they get (`choose`), summed: 1 is the best, and a choice not held counts its worst score |
| `recruiter-shortfall` | minimise the meetings missing to bring each recruiter to their `min-meetings`; first, it makes the minimums rules wherever they can be kept |
| `encounters` | maximise the pairs of candidates who sit together at least once, with a recruiter who has a `capacity` (see [Dinners and groups](#dinners-and-groups)) |
| `panel-spread` | minimise the difference between the jury that holds the most interviews and the one that holds the least, among the juries by name (`panels`): days of the same length; a jury nobody meets holds none |
| `candidate-wait` | minimise the time candidates wait between two interviews of a day (useful when `max-gap` is not `0`) |
| `candidate-breaks` | minimise the times a candidate is left waiting between two interviews of a day, counting each wait once however long it lasts |
| `candidate-day-end` | let the candidates leave as early as possible: minimise the end of each candidate's last interview of the day, as a time of day, summed over the candidates and the days they come; it favours the morning when a candidate could come either half-day |
| `candidate-stay` | let the candidates stay as short a time as possible: minimise the time from their arrival, at the opening of their half-day or later when they are free later, to the end of their last interview, summed over the candidates and the days they come (for candidates who all arrive at the opening) |
| `earliest` | hold the interviews as early as possible in the period |
| `day-end` | finish each day as early as possible: minimise the end of the last interview of the day, summed over the days with interviews |
| `span` | be over as soon as possible: minimise the time from the start of the first interview to the end of the last one, over the whole period, nights included |
| `changes` | keep the interviews of the `-start` schedule where they were: minimise those the new schedule moves or cancels (see *Moving as little as possible*) |
| `changed-agendas` | minimise the people whose agenda differs from the `-start` schedule: an interview moved, cancelled or added (see *Moving as little as possible*) |

The optimisation is **lexicographic**: a schedule is better than another if
it does better on the first objective, or as well on the first and better on
the second, and so on. There is no weight to tune. The default order is
`priorities, urgency, meetings, recruiters, recruiter-half-days,
interviews, recruiter-span`, and the `objectives` key changes it.

`priorities` stands for one objective per priority of the candidates: first
the candidates of the highest priority who meet all their recruiters, then
those of the next priority, and so on. One candidate thus goes before any
number of candidates of a lower priority, even when serving them would see
more people: a candidate of priority 2 who needs four recruiters may cost
three candidates of priority 1. Without priorities, it is the number of
candidates who meet all their recruiters.

`urgency` looks at the **days left** of each candidate: the working dates of
the file, from the first day planned on (or `not-before`), on which the
candidate and all their recruiters are available. A candidate on their last
day goes before any number of candidates with two days left, and so on;
somebody available every day is never urgent. Placed after `priorities`, it
never costs a candidate: the number of candidates seen stays the highest
possible, and `urgency` only chooses which ones, so that the candidate who
can only come on one date is not sacrificed for one who has others. The days
left are counted on the dates only (whether everybody is free at the same
time that day is not checked), and the command shows them as `last day`,
`2 days left`… A meeting whose own times are by date is there on its dates
only, as a person is, and so is a panel met by its name on the dates of its
sittings, and a team on those when the members it needs are there. A choice limits the candidate when too few of its alternatives are
there every day for as many as it asks: one train by date and one bus every
day, and they are not urgent for it. Nor is a candidate with no date left,
whom nobody can serve.

`fair-share` shares the meetings out between the candidates, **the worst
served first**: the share of the meetings a candidate asked for that they
get (a team, a choice and a guest count one each, as in `meetings`) is
raised for whoever has the least, then for the next, and so on — the
lexicographic minimax of equitable allocation. One candidate who gets half
of what they asked goes before any number who get all but one, even when it
costs meetings. Where Rose is there for an hour, Anne asks for Rose and
Victor, and Bruno only for Rose, `meetings` is as pleased to give Rose to
Anne, who then has all she asked for and Bruno nothing; `fair-share` gives
her to Bruno. A candidate is served whole or not at all, so the shares only
differ through the optional meetings: guests, optional meetings with a
team, and above all a forum where every meeting is `optional: true`;
without any, `-check` says that it changes nothing. The output sums it up
on one line, the candidates by the share they get, the least first, those
nobody has left out and the others past the third: `fair-share   1/3: 2,
1/2: 5, all: 14`. A share is proven when no schedule leaves fewer
candidates with it: when each gets the most they could alone, or the
evenest sharing there is of the meetings asked, times left aside, each
candidate within their own time, each recruiter within theirs and the
rooms within their number, a sitting taking one room however many sit
in it (after the lexicographically optimal flows of Megiddo, 1974, and
Fujishige, 1980; in whole meetings, by marginal allocation, Federgruen &
Groenevelt, 1986). A forum whose rooms are few is proven that way. In a
large forum, each move of the search takes longer with it.

`recruiter-fair-share` does the same **between the recruiters**: the share
of the meetings asked of a recruiter that are held, raised for whoever has
the least, then for the next. A meeting is asked of a recruiter when a
request names them, as a guest too; one of an organisation counts once,
whichever delegate holds it. A choice (`[Sam, Tom]`) and a team are asked of
whichever of them comes, and the members of a jury who come along (`with`)
are brought rather than asked: these count for nobody, and when nothing else
is asked, `-check` says that it counts nothing. Where `fair-share` only
shares out the optional meetings, this one shares out **the losses when not
every candidate fits**: of the ways to leave ten candidates out,
`complete-candidates` sees no difference, and `recruiter-fair-share` picks
the one that spreads what is lost between the recruiters, rather than
leaving one of them with half their day empty. Listed after
`complete-candidates`, it chooses among the schedules that serve as many;
before it, it may serve fewer to share out better. The output sums it up
the same way, the recruiters by the share they get:
`recruiter-fair-share   3/4: 1, all: 5`, and is proven the same way, the
candidates' time and the rooms bounding what each recruiter can hold.

`recruiter-load` shares out **the work**, where `recruiter-fair-share`
shares out the meetings asked for: it shortens the time the most loaded
recruiter spends in interviews, then the time of the next, and so on down
to the least loaded. It tells schedules apart where there is a choice of
who does the work: a candidate who asks for `[Sam, Tom]` goes to whichever
of the two has the least to do, a team met by any one of its members sends
the least loaded, and when not every candidate fits, of the ways to serve
as many it takes the one that spares the busiest recruiters. A recruiter's
load is the time their interviews take over the whole period, as a guest or
in a jury like any other; a sitting of several candidates (`capacity`)
counts its time once. How long a recruiter is there does not matter: an
hour of interviews is an hour, for whoever came for the morning as for
whoever stays all day, and `recruiter-min-gap` is what keeps a short day
from being filled. Every interview is a load, so it goes **after** the
objectives that hold the meetings:

```yaml
objectives: [complete-candidates, meetings, recruiter-load]
```

Before them, the lightest schedule is the one that holds nothing, and
`-check` says so. The output shows the recruiters by load, the most loaded
first: `recruiter-load   2h00: 1, 1h30: 3` is one recruiter with two hours
of interviews and three with an hour and a half. The line is proven when
the objectives before it are and the loads are the lightest there can be:
each recruiter with the work nobody else can do, and the work several can
do shared out as evenly as it can be, whatever the times (an optimal
semi-matching: Harvey et al., 2006). Where the times get in the way of
that sharing, or an interview would have to be cut between two recruiters,
among other cases where the bound is not reached, the loads may well be the
best there are, and the line still says `not proven`.

In [example/assessors.yaml](example/assessors.yaml), nine candidates each
meet the manager and one of three assessors, and nothing there keeps the
search from giving six of them to one assessor and none to another, when
the days are the shorter for it. With `recruiter-load` after `priorities`,
each assessor hears three: `recruiter-load   4h30: 1, 2h15: 3`, the manager
whom everybody meets, then the three assessors — and `proven optimal`:
nine interviews for three assessors are three each at best.

`candidate-wait` and `recruiter-span` count time; `candidate-breaks` and
`recruiter-breaks` count **times**. One gap of three hours is one break and
three hours of waiting; three gaps of one hour are three breaks and the same
three hours. Which of the two to minimise is a real choice: somebody who
came for the day would rather take one long pause than be sent away three
times, and somebody who came for an hour would rather wait less in all. The
two measures rank those days the other way round, which is why both exist. A
break is counted once however long it lasts, and interviews that follow each
other with nothing between them are no break at all.

`recruiter-idle-spread` is about sharing and not about the total: it is
nought when nobody waits, and nought just the same when everybody waits an
hour. That is its meaning and not a flaw, but it is why it is seldom the
only word on the matter: put `recruiter-idle` after it, and among the days
shared out as evenly the search keeps the one with the least waiting in all.

```yaml
objectives: [meetings, recruiter-idle-spread, recruiter-idle]
```

`recruiter-idle-max` is the other way of being fair, and the one to reach
for when nobody should be left hanging for long: it looks at the day where
a recruiter waits the most, and shortens that wait — all the waits of that
day together, not the longest of them, so that two waits of half an hour
count as one of an hour. A longer wait for
anybody never makes it better, where the spread is as pleased when the one
who waited least waits more: on a day where one recruiter cannot help
waiting two hours, the smallest spread makes the others wait two hours as
well, and the smallest worst day of waiting leaves them alone. It sees only the
worst day, so `recruiter-idle` goes after it here too.

```yaml
objectives: [meetings, recruiter-idle-max, recruiter-idle]
```

`recruiter-crumbs` is for the recruiters who have other work to do: half an
hour between two interviews is lost, two hours in one piece are not. It
counts the time of the waits shorter than `useful-break`, an hour by
default, and nothing for the others: a wait that cannot be avoided grows
until it can be used, or goes. It says nothing of the long ones, so
`recruiter-idle` goes after it.

```yaml
useful-break: 1h30
objectives: [meetings, recruiter-crumbs, recruiter-idle]
```

`preferred-hours` is for the people who are free all day and would rather come
in the morning. Their `availability` is a rule, and `prefers` a wish: each
interview counts one for each of the people there who would rather have it at
other hours, and the schedule says whom, so that somebody may have a word with
them. An interview half in those hours is out of them. Given by date, the hours
preferred are those alone: on the other days, none is. `none` is no preference.
A recruiter who receives several candidates at once counts once for each.

```yaml
objectives: [meetings, preferred-hours, recruiter-span]
recruiters:
  Ada: {prefers: 09:00-12:00}
candidates:
  Zoe: {meet: [Ada], prefers: 14:00-17:00}
```

Without `objectives`, it comes last as soon as somebody prefers some hours: the
wishes are granted as far as they cost nothing else. Put it higher, but after
`meetings` (and `guest-time` or `team-members`, or somebody who may stay away
does, rather than come at other hours), for them to weigh more than the
recruiters' days. In a file that has its `objectives`, add it, or nothing is done
for the wishes. When nothing better can be done, it is often proven: where Ada prefers the morning and Zoe the
afternoon, one of the two is not granted, and twelve interviews do not fit in a
morning.

`busiest-day` is for a period of several days: ten interviews over a week are two
a day, rather than eight on the Monday. It counts how many interviews each
recruiter holds on their busiest day. And `max-per-day`, on a recruiter or a
candidate, is the rule: no more than so many, whatever it costs. By default the
interviews of a candidate follow each other: for them to be on several days, let
time pass between them (`max-gap`).

```yaml
from: 2026-11-02
to: 2026-11-06
max-gap: unlimited
objectives: [meetings, busiest-day, recruiter-span]
recruiters:
  Ada: {max-per-day: 4}
  Bob:
  Cid:
candidates:
  Zoe: {meet: [Ada, Bob, Cid], max-per-day: 1}
```

It goes against `recruiters` and `recruiter-half-days`, which gather the interviews
on few days: the one listed first decides. To keep a candidate's days apart, give
a `min-gap` in days (`2d`).

`recruiter-idle` itself is `recruiter-span` less the interviews, which are
the same wherever they are put: the two rank schedules alike as long as the
same interviews take place, and part company only when a candidate goes
unserved or a joint interview gathers two into one. Reach for
`recruiter-span` unless the free time is what you mean to count.

The **lunch break** separates the morning from the afternoon: with several
breaks, the longest one; without breaks, noon. A recruiter with interviews
only before lunch counts one half-day, with interviews on both sides two.

The order changes the result. Since all of a candidate's meetings take place
in the period, `meetings` first favours the candidates who need many
recruiters, `complete-candidates` first those who need few.

### An order for your case

The default order suits a recruiting day: as many candidates as possible,
then as few recruiters brought in as possible, then compact days. It is a
choice, and not always yours. On the selection panel of
[example/panel.yaml](example/panel.yaml), it holds the 24 meetings with 8
days of recruiters, who then spend ten and a half hours waiting between
two interviews. Ask for the waiting before the days,

```yaml
objectives: [priorities, urgency, meetings, recruiter-idle, recruiters, recruiter-half-days, interviews, recruiter-span]
```

and one more day of a recruiter buys days where nobody waits at all: 9
days, no free time between two interviews, and 19 h 30 of presence instead
of 30 h. Neither schedule is the better one. Whether a recruiter's day or
everybody's waiting costs more is yours to say, and the order is how you
say it.

One thing an order cannot do is list, before the objectives that hold the
meetings, one that the first interview costs: `interviews`, `recruiters`,
`recruiter-half-days`, `recruiter-places`, `recruiter-visits`,
`recruiter-span`, `recruiter-load`, `candidate-stay`, `candidate-day-end`,
`earliest`, `day-end` or `span`. No schedule does better on any of them
than the one that holds nothing, so nothing is held, and `-check` says so.
The waits, the breaks and the idle time are another matter: interviews
held one after the other cost them nothing, and `recruiter-idle` before the
days, above, asks for exactly that. When only `guest-time`, `team-members`
or `recruiter-fair-share` comes before one of the twelve, they bring along
whoever has a guest, a team or a recruiter asked by name, and `-check`
counts the candidates that nothing asks for: they are met only where it
costs nothing.

When the waiting is to be shared fairly, there are two ways of meaning it:
`recruiter-idle-max` shortens the worst day of waiting and never makes
anybody wait more, `recruiter-idle-spread` evens the waits out and makes those who
wait little wait more when that is what evens them. Unless equal waits are
the point, take the first.

A recruiting session by half-days is another case. The recruiters are
there for the morning, for the afternoon or for both, so their days are
not what there is to spare; the candidates come for one half-day and all
arrive when it opens, so what each of them spends there runs from the
opening to the end of their last interview. On
[example/session.yaml](example/session.yaml), the default order holds the
28 meetings and the candidates leave at 13:20 on average, morning and
afternoon together. Ask for them first,

```yaml
objectives: [meetings, candidate-day-end, recruiter-span]
```

and they leave at 13:02, 18 minutes sooner each, while the recruiters
spend two hours more between them from their first
interview to their last, 21 h 30 instead of 19 h 30. `earliest` is not the same request: it
counts the end of every interview, a candidate's last like the others,
where `candidate-day-end` only counts when each candidate is through; in
its place, the candidates leave at 13:05. And when each candidate is asked
to come for their first interview rather than for the opening, the time
between two interviews is what they spend waiting: `candidate-wait` is
then the one to put there.

Here each candidate's half-day is set. When a candidate could come in the
morning or in the afternoon, `candidate-day-end` reads the end of their
day on the clock, and the morning wins: leaving at half past ten counts
four hours less than leaving at half past two, though both stayed as
long. `candidate-stay` counts what they stay, from their arrival (the
opening of their half-day, or later when they are free later) to the end
of their last interview: `[meetings, candidate-stay, recruiter-span]`. On
the example, where both come to the same, the candidates stay 2h02 on
average and the recruiters 21 h 30 between them. With the
half-days, the output says when the candidates of each leave: `leave at
13:02 on average (morning 10:32, afternoon 15:32)`.

## Following, stopping and resuming

- **How many candidates, or meetings, the hours allow.** Every interview
  takes a recruiter's time, so no schedule serves more candidates than the
  shortest of them fit into the hours available. The program works that out
  and prints it next to the count: `147/200, at most 154`. It ignores the
  order of the interviews, which is what makes it a bound and not a schedule,
  and it is the only thing that says whether an answer is good on a day where
  the demand is higher than the hours. It counts each recruiter's hours too:
  when everybody must see Alice, who is there two hours, four half-hour
  interviews with her is all the day can hold, however free the others are.
  And it counts those of all the busy people together: a candidate who needs
  both Alice and Bob takes from the two at once. Where the count reaches it,
  the answer is proven with nothing to enumerate, and the search turns to the
  objectives that follow. `-check` tells it before anything is planned, with
  who is asked for more time than they have:

  ```text
  There is not enough time for everybody. Whatever the schedule, at most:

    meetings: 320 of 326

  Asked for more time than they have:

    R12: 9h asked, room for 8h
    R01: 8h30 asked, room for 8h
  ```

  An hour more of each of the two, or a few requests less, and everybody may fit:
  may, for the order of the interviews is left aside there too. The room is
  what whole interviews fill: fifty minutes hold one of half an hour.
- **Following**: `-progress` prints the objectives at every improvement, with
  the time elapsed, and at the end those of the schedule returned, when it
  is not the last one printed. `-progress-json` prints the same thing as one JSON object
  per line, for a program: `{"seconds":4.7,"iterations":812345,"scores":
  [{"objective":"day-end","label":"day-end","value":1283,"unit":"minutes",
  "direction":"min","proven":false}]}`. The demo draws its curves from it.
  `fair-share` is one score there, the least share a candidate gets, with
  the unit `"percent"`, and `recruiter-fair-share` the least share a
  recruiter gets; `recruiter-load` is one score too, the time of the most
  loaded recruiter, in minutes.
  When a search shortens its history (`history-share`, below), both tell
  it, once for each search a worker makes: two when the pause of the
  candidates makes the grid finer (the coarser grid, then the finer one),
  one for each combination of `one-of`. With `history-share: 0.02`,
  `-progress` prints
  ```
      0.1 s  history 1000 -> 350 moves (worker 1): 875 moves made, some 17498 expected at that pace
  ```
  and `-progress-json` an object that has no `scores`,
  ```
  {"seconds":0.1,"history":{"from":1000,"to":350,"made":875,"expected":17498,"worker":1}}
  ```
  The history of the second worker (they count from `0`) goes from a
  thousand moves to 350, the share of the 17,498 moves it expects to make
  at the pace of the 875 it made. The
  moves are those of the search that shortens, and the time is that of
  the whole search, as it is for an improvement. A search that is given
  its moves (`-iterations 5000`) tells before its first: `history 1000 ->
  100 moves (worker 0): 5000 moves given`, with `"made":0`,
  `"expected":5000` and `"given":true` in the object. A program that reads
  these lines takes those that have `scores` for the improvements, as the
  demo does.
  Both go to the standard error output, so the schedule on the standard
  output stays clean.
- **Measuring the moves**: `-moves` prints, once the search is over, what
  each kind of move tried did, summed over the workers: how many were
  tried, made (they changed the schedule, though a rule over several
  candidates may take them back; a ruin always), kept by the search, kept
  and better than the schedule before, and how many gave a new best
  schedule (to the worker that made them).
  A kind the problem does not call for is never tried, and is left out;
  on `example/jobfair.yaml`, with `-seed 1 -workers 2 -iterations 20000`:
  ```
  move            tried       made       kept     better       best
  kempe            3952       3952       3952          0          0
  swap             7212       7212       3462        103          2
  reassign        14354      11248      11248        458         10
  chain            5252        270        270        270          3
  retime           8093       8093       8093          0          0
  wave             5694       5142       5142          3          0
  ruin             4083       4083       2717          7          1
  ```
  It goes to the standard error output too, and changes nothing in the
  search. Under the table comes a line for each history shortened
  (`history-share`), as `-progress` prints it, without the time.
- **Profiles of the moves**: a profile is how the search searches — which
  moves it draws, how often, and how it accepts, shakes and rebuilds —
  never what the schedule must hold. Without one, the search goes by the
  `default` profile. `-move-profile` picks a profile built in
  (only `default` for now), and `-move-profile-file` reads one from a file, which
  changes only the settings it gives on its `base` (`default` when left
  out):
  ```yaml
  base: default
  name: steady      # the name of the file otherwise
  retime: 0         # a share, from 0 to 1; negative: the search chooses
  wave: 0           # of the rebuilds; negative: the search chooses
  exact: 0.05       # shares, from 0 to 1
  kempe: 0
  kempe-pairs: 0.8  # in place of kempe for the meetings of two recruiters at once, of one length, on one day, once the objectives on who is met that come first are proven; 0, or a kempe of 0: no change
  swap: 0.2
  reassign: 0.5     # of what the swaps leave
  chain: 0.3        # of what the swaps and reassignments leave
  recompose: 8      # one move in 8; 0: never
  cut-from: 8       # 0: no cuts
  history: 1000     # moves of the late acceptance history
  stall: 20000      # moves without a new best before a shake…
  shake: 3          # …of 3 moves kept whatever they cost
  noise: 8          # one candidate in 8 put back at random; 0: never
  ruin: 20          # the most candidates a ruin drawn at random takes out
  long-start: false # true: start as if every meeting lasted the longest one
  grow-start: false # true: start with half of the candidates, then half of the rest
  compound: 0       # a share, from 0 to 1, of what the moves above leave: a candidate left out comes in where another gives way
  block: 0          # a share, from 0 to 1, of what the moves above leave: interviews that touch move together
  history-share: 0.03 # a share, from 0 to 1, of the moves of a search: its history is no longer; 0: no share
  go-back: 3        # how many times the search goes back to its best schedule on the way; 0: never
  deviation: 0.2    # a share, from 0 to 1: how far from its best schedule the search strays once that one is the best there is on the first objective; 0: by its history
  ```
  `-exact`, `-kempe`, `-cut-from` and `-retime`, when given, go over the
  profile. With `-moves`, which shows what each kind of move did, it is the
  way to see whether a kind of problem calls for other moves. A kind that
  never makes the schedule better may still be needed: it moves the search
  at the same score, for the others to improve on. Only a measurement on
  paired seeds tells.

  `kempe-pairs` is the share of the exchanges of two times on the problems
  made of meetings of two recruiters, as at a business forum: each candidate
  stands for a meeting, of two recruiters at once (`together`), with neither
  choice nor team, and all the meetings are of one length, on one day. The
  meetings are then the edges of a graph, the recruiters its vertices and the
  times the colours of the edges, and an exchange is the way to change a
  colouring without undoing it. An exchange brings nobody in, so it takes
  over from `kempe` once the objectives that only look at who is met, up to
  the first one that looks at the times, are proven at their best: one with
  `[meetings, recruiter-breaks]`, two with `[recruiter-shortfall, meetings,
  recruiter-breaks]`, and so on. Elsewhere an exchange is worth less: with
  one recruiter a meeting and one meeting a candidate it moves one interview
  or swaps two, with three recruiters it takes along most of the interviews
  of the two times, and it never goes from one day to another, nor changes
  who is met. A single meeting of another kind, one longer or one of three,
  leaves the whole problem to `kempe`. It is part of the default profile
  since 0.83.0, and `-kempe`, when given, goes over it.

  `long-start` is for the problems whose meetings do not all last the same.
  From an empty schedule, the search first plans every candidate as if each
  meeting lasted as long as the longest one, then gives the meetings the
  lengths they have: in the usual order of its construction, a candidate
  keeps the starts found so or, when their interviews are now too far apart
  for `max-gap`, has each brought forward as late as that gap allows, the
  same day; one whose plan holds neither way is placed as usual, at their
  turn, and so are the `required` candidates, first. It
  changes nothing when every meeting lasts the same, nor when the search
  keeps an interview of a schedule it starts from (`-start`), fixed or not.
  On the problems it was measured on, it gave no better schedules than the
  usual start in the same time, and worse ones where everything fits and
  the gaps are free: it is a setting to try on your own problems, with
  paired seeds, and no profile built in.

  `grow-start` is for the problems of twenty candidates or more. From an
  empty schedule, the search places the first half of the candidates, in
  the usual order of its construction, and moves them alone for a stage,
  the others being held out; half of those held out then come in, each at
  the first place found, for another stage, and so on, all of them once
  fewer than a tenth of the candidates are held out. The stages take the
  first quarter of the budget, of `-iterations` or of `-timeout`, shared
  equally between them; of the first phase of the search when it has
  several (a pause shorter than the interviews, a replanning). A stage
  ends sooner when nothing gets better for the time of `-patience`.
  Nothing is printed by `-progress` before everybody is in play, which
  they are before the search ends, whatever ends it. It changes nothing
  with fewer candidates, nor when the search keeps an interview of a
  schedule it starts from; where it applies, `long-start` is not made.
  On the problems it was measured on, in the same time, it gave no better
  schedules than the usual start, and worse ones on some of middle size:
  the quarter of the time spent on a part of the candidates was not made
  up. It is a setting to try on your own problems too, and no profile
  built in.
  `compound` is for the problems with choices that leave candidates out.
  On its share of what the moves above leave, a candidate left out comes
  in where another gives way: another candidate, who holds an interview by
  a choice with a recruiter the first needs, meets another recruiter of
  that choice instead, at the same time when they are free then, at
  another otherwise, and the first takes the place, with all they need.
  Where no insertion places the candidate, neither half is a move the
  search makes alone; the move does not look whether an insertion would
  do. `-moves` counts it as `compound`. On the problems it was
  measured on, in the same time, it gave schedules neither better nor
  worse than the search without it. It is a setting to try on your own
  problems, and no part of the default profile.

  `block` moves interviews that touch together: each begins when the one
  before it ends, for somebody they share, and they go earlier or later by
  the same time, with no wait opened between them. The first of them moved
  alone would open one. On its share of what the moves above leave, it tries
  every other time of the day for such a block, or for the interviews of it
  that come before one of them or after. `-moves` counts it as `block`. On
  the problems it was measured on, in the same time, it gave schedules
  neither better nor worse than the search without it: a setting to try,
  too, and no part of the default profile.

  `go-back` has each search go back to its best schedule on the way, at
  equal parts of its moves or of its time (with neither `-iterations` nor a
  time limit, never), and forget the history of the acceptance. Keeping a
  move that is no worse than the schedule of a while ago is how the search
  leaves a dead end, and also how it drifts away from the best schedule it
  found, for good when time is short. After the first return, a quarter of
  the way in, it keeps nothing worse than the schedule it went back to, but
  for a shake (`stall`), and each return takes the best found since for
  limit: it looks for a good place first, then makes the most of the best one. A
  search that ends sooner, by its patience for one, may not have gone back.
  With `deviation`, below, it may stray a little from that schedule again.
  It is part of the default profile since
  0.81.0, three times, with one worker or several, and in the demo. It was
  measured with paired seeds and a rule of decision written first: better
  schedules on many problems, and worse on none. `go-back: 0` gives the
  search there was before.

  `deviation` changes what the search accepts once its best schedule is proven
  the best there is on the first objective, everybody served for instance, and
  it has gone back to it (`go-back`). Until then the search has to lose on
  that objective now and then to win on it in the end, and the history lets
  it. Afterwards only the next objectives are left to better, and the search
  does it closer to its best schedule: a move is kept when it is no worse than
  that schedule by more than a deviation. The objectives have no common scale,
  so the deviation is no amount: it is one of the last 200 worsenings the
  moves brought, by its rank in the order of the objectives. `0.2` is a fifth
  of them, the mildest first, at the start of the search, and it shrinks
  evenly to none at the end of its moves or of its time: some 15% when it
  first applies, at the first return. Nothing changes for a search whose best
  schedule is not proven the best on the first objective. It is part of the
  default profile since 0.82.0, measured as `go-back` was: far fewer breaks on
  meetings between companies, and clearly worse schedules on none of the
  problems tried. `deviation: 0` gives the search there was before.

  `history-share` bounds the history of the acceptance by a share of the
  moves of a search. A move is kept when the schedule is no worse than it
  was `history` moves ago, and a thousand moves are long for a search that
  makes a few thousand: it compares with where it started from for much
  of its time. With the setting the history is the share of the moves,
  a hundred moves at least, and never more than `history`: a search that makes
  enough moves goes on as it would without it.
  With `-iterations` the search knows its moves, and its history is their
  share from the first: `history-share: 0.03` and `-iterations 5000` are
  a history of 150 moves. Nothing is measured, and the same seed gives
  the same schedule on every machine, as long as neither `-timeout` nor
  `-patience` ends the search before its moves (the share is that of the
  moves given, made or not). Each search has the share of its own moves:
  the coarser grid and the finer one half of them each, each combination
  of `one-of` its part. The turns before the changes of a replanning
  (`changes`, `changed-agendas`), whose moves are their own, keep
  `history`, and the search that follows them has the share of the moves
  they left.
  With a time limit and no `-iterations`, the search starts with
  `history` and, a twentieth of its time in and twenty moves at least,
  counts the moves it will make at the pace of those it made; when the
  share of them is less than `history`, the history is made again that
  long, from the schedule it has. The time is what `-timeout` leaves once
  the first schedule is built, a minute when it is not given, whether
  `-patience` ends the search sooner or not. When the history is
  shortened, and by how much, then depend on the pace the search
  measures: two runs with the same seed, on the same machine too, do not
  make the same moves in a search the share shortens.
  It is part of the default profile since 0.74.0. It was measured with
  paired seeds and rules of decision written first, with a time limit from
  a few seconds to half a minute, and with the moves given, from a few
  hundred to some fifteen thousand: against a history of a thousand, it
  gave better schedules on about half of the problems, a third of those
  that start from other objectives, and worse on none. `history-share: 0`
  gives the search there was before.
  `-progress`, `-progress-json` and `-moves` tell when a history is
  shortened, and to how many moves (see *Following* above): a run that
  prints nothing of it kept `history`.
- **Stopping**: Ctrl+C stops the computation and prints the best schedule
  found so far, as if the timeout had been reached, and writes its files; the
  exit code, 130, tells a script that the search was cut short. A second
  Ctrl+C kills the program.
- **Resuming**: with `-out plan.yaml`, the schedule is also written to a plan
  file. `-start plan.yaml` starts from it, so that an interrupted or too short
  run can go on later. `-start` and `-out` may name the same file, which is
  replaced only at the end:

  ```sh
  igiveyouarendezvous -timeout 10m -out plan.yaml problem.yaml
  igiveyouarendezvous -timeout 10m -start plan.yaml -out plan.yaml problem.yaml
  ```

The plan file lists the candidates, each **fixed** or not, with the date of
each interview, and records the period of the schedule: starting from the
schedule of another period is refused.

```yaml
from: 2026-11-09
to: 2026-11-13
candidates:
  candidate A:
    fixed: true
    interviews:
      - date: 2026-11-10
        time: 08:00-09:00
        recruiters: [recruiter 2, recruiter 3]
  candidate B:
    fixed: false
    interviews:
      - date: 2026-11-12
        time: 09:00-09:30
        recruiters: [recruiter 1]
```

An interview that holds a meeting or a recruiter with a rank also says
`rank: 2`: two meetings of the same people at two ranks are told apart by
it. One that holds an alternative of a choice of which an alternative
sits in a room of its own says `place: Room B`, or `place: ""` for one
without (written so: an empty value says nothing of rooms): two juries of
the same people in two rooms are told apart by it. In a plan that gives
ranks, an interview without one holds nothing of a rank; a plan without
any, as plans written before 0.50 are, is read by the order of the
interviews. One that holds a meeting with a `name` says so,
`meeting: interview`, and the name decides: the interview holds that
meeting, and nothing else. Of a candidate whose interviews give names, an
interview without one holds no named meeting; a name the problem file no
longer has is read as a recruiter who is no longer in it (see below).

- **A fixed candidate** has been convened: their appointments are kept
  exactly as they are, and the search plans around them. The fixed plans are
  added one by one, in the order of the file. A plan that no longer holds
  (a recruiter who is no longer available then, a new break, a meeting added
  or removed since, an overlap with a plan added before…) is **not** kept: an
  **alert** at the top of the output says why, and what became of the
  candidate, planned again from scratch (new times, or not planned in the
  period).
  The command then exits with code 2, so that the convocation is sent again.
- **A candidate who is not fixed** may be moved, or left out. Their
  interviews that no longer fit are dropped, each with the reason, and the
  candidate is planned again. On an unchanged problem, the result is no
  worse than the start, given more than a handful of moves.
- **`fixed` is mandatory**: a candidate without it is an error, because
  forgetting to fix a convened candidate would move their appointments
  without notice. `-out` writes `false` for the candidates it plans, and
  keeps `true` for the fixed ones; once the convocations are sent, `-fix-all`
  fixes the whole file.

**Planning again in the middle of the period.** On Wednesday, candidate X
failed after two interviews, A and B are convened, C is not yet, and N
arrives. In the plan file of the week, A and B get `fixed: true` and C
`fixed: false`; in the problem file, X is removed and N added. Then, on the
same period:

```sh
igiveyouarendezvous -start plan.yaml -not-before 2026-11-11 -out plan.yaml problem.yaml
```

The appointments of A and B stay as they are, Monday and Tuesday included;
nothing new is planned before Wednesday, so C, whose interview fell on
Monday, and N are planned from Wednesday on. X comes as an alert (exit code
2): a reminder to cancel their appointments left.

**Several schedules to choose from.** The best schedule is the best on what
was written; whoever decides knows more. `-different 3` gives three, side by
side, before anybody is told:

```
Candidate   Schedule 1    Schedule 2    Schedule 3
Alix        09:45-11:15   10:30-12:00   09:00-11:15
Basile      14:15-15:45   09:00-10:30   10:30-12:00

Objective        Schedule 1   Schedule 2   Schedule 3
meetings         20/20        20/20        20/20
recruiter-span   23h15        23h15        25h30

Schedule 2 receives 4 candidates of 6 at none of the times of schedule 1.
Schedule 3 receives 3 candidates of 6 at none of the times of those before.
```

The first is the best one found. Each of the others serves as well, on the
objectives that count who is served (`priorities`, `meetings`…), and receives
about half of the candidates, often more, at none of the times they had
before: that is a choice, where the next best schedule only swaps two people.
What it costs on the other objectives is there to read. When no other way to
serve as well is found in the time given, the program says so and gives fewer.
With
`-out plan.yaml`, it writes `plan-1.yaml`, `plan-2.yaml`…: start from the one
chosen to make its table, its page or its calendars (`-start plan-2.yaml
-fix-all -page schedule.html`). The time is shared between them.

**What a call back is worth.** Somebody withdraws from a schedule already
announced. Left as it is, it has a hole; planned again, it may be better, at
the price of calling back half of the candidates. Take them out of the
problem file, then ask what each call brings:

```sh
igiveyouarendezvous -start plan.yaml -call-back 0-3 -out new.yaml problem.yaml
```

The program gives the best schedule it finds when nobody is called back,
then those that one call, two and three make better, with who is called,
their new appointments and their old ones:

```
Nobody called back
  meetings 41, recruiter-breaks 6
  the plan: new-0.yaml

1 candidate called back
  meetings 42, recruiter-breaks 5
    Alix: 09:30-10:00 with Ada, instead of 09:00-09:30 with Ada
    Dan, new: 09:00-09:30 with Ada
    to tell too, their day changes: Ada
  the plan: new-1.yaml
```

A call that brings nothing is not proposed. Those whose appointments no
longer hold, a recruiter being away for instance, are called in any case, and
the calls you allow come on top. The recruiters to tell are those whose day
is no longer what they were told, the one who loses an appointment
included. With a number alone, `-call-back 1`, the program gives one
schedule, with that many calls at most. A fixed candidate is never called:
write `fixed: false` for those you accept to call. The time is shared between
the schedules of the list.

**On the day, everything runs late.** It is ten past nine, and the interview
under way will end twenty minutes late. Who is to be told, and what?

```sh
igiveyouarendezvous -start plan.yaml -late 20m -now "2026-11-02 09:10" -out plan.yaml problem.yaml
```

```
Everybody: 20m late at Mon 2026-11-02 09:10

To tell:
  Emma with Ada: 09:50-10:20, instead of 09:30-10:00

The appointments told after 09:30 stay as they are.
```

Nothing is planned again: everybody keeps the people they were to meet, their
room and their turn, and starts at the time they were told or, when they
cannot, as soon as those before them are over. No other way of keeping the
order lets anybody start earlier. The free times, the breaks and the ends of
the days take the delay in, and an appointment that no longer fits is listed,
with who is gone by then; the exit code is 2. A candidate may then wait between
two interviews longer than `max-gap`: nobody is moved to spare it. With a
number of rooms and no names (`rooms: 3`), each takes the first one free.

`-late-for "Bob"`: Bob alone is late, and those who wait for him. When it is a
candidate, the others go before them if that leaves fewer appointments out, or
fewer people to tell; and a sitting begins without those who come late on the
same grounds, unless too few would be left (`min-capacity`). Without `-now`, it is
the time of the computer. When nobody is in an interview, by the plan, it is
the next one that starts late. The delay grows? Run it again on the plan just
written: as long as the interview under way is within its time, give the whole
of its delay; past it, what is added to the time told to the next one. `-csv`,
`-page` and `-ics` write the new day.

**Somebody does not come.** Ada is ill this morning. Who can receive her
candidates, at the times they were told? Write who may stand in for her once
and for all, in the problem file, the first ones first:

```yaml
recruiters:
  Ada: {stand-ins: [Bob, Cid]}
```

```sh
igiveyouarendezvous -start plan.yaml -away Ada -out plan.yaml problem.yaml
```

```
Away: Ada

At the times told, with a stand-in:
  09:00-09:30 Emma with Bob, in place of Ada
  09:30-10:00 Farid with Cid, in place of Ada

Nobody can hold, to call:
  11:00-11:30 Hugo with Ada: Bob is with Ines 11:00-11:30; Cid is not available 11:00-11:30
```

Each appointment keeps its time, its room and its length, and the stand-ins
keep their own appointments: no candidate is called, but those nobody can hold.
Of all the ways to share them out, it takes the one that holds the most, those
of the highest `priority` first (and says so if there are too many to try). A stand-in must be available, with their gap
and their journeys, and not meet the candidate already. Somebody whom the
candidate could have met instead, in a `choose` or a team, comes before the
stand-ins; and where Ada was a guest, the others go on without her. What is
left tells why, and the exit code is 2.

`-away-on 2026-11-03`, or `-away-on "2026-11-03 10:20-18:00"`, when it is not
for the whole period; `-away Ada -away Dan` when they are two. The plan written
is one to go on from, with `-late`, another `-away` or a new search: it tells
who is in whose place (`in-place-of: {Bob: Ada}`), and the candidates keep
their stand-ins. If Bob falls ill in his turn, those who may stand in for Ada
may take it from him, and never Ada herself that day. Name all those who are
away each time (`-away Bob -away Cid`): the plan remembers Ada, not everybody
who held her place since. For those nobody can
hold, write in the problem file when Ada is there, then `-start plan.yaml
-fix-all -objectives meetings,changes` finds them another time, and moves as
little as it can of what else they were told.

And before anybody is ill, `-if-away` tells what each absence would do:

```
If one of them did not come, appointments held all the same, at the times told:
  Dan  0 of 4  (nobody stands in for them)
  Bob  0 of 2  (nobody stands in for them)
  Ada  2 of 3  (Bob 1, Cid 1)
```

**Nobody left alone.** Better still, make the schedule for that day before it
comes. The objective `uncovered` keeps somebody free: for each interview, one of
the recruiter's `stand-ins` at least is there, and has no interview then. When
Ada and Bob stand in for each other, they receive in turn rather than at once.

```yaml
objectives: [meetings, uncovered, recruiter-span]
recruiters:
  Ada: {stand-ins: [Bob]}
  Bob: {stand-ins: [Ada]}
```

It counts the interviews where nobody could, and the output names them: those
appointments depend on one person. So do all those of a recruiter without
`stand-ins`: they are not counted, and the output names them too. Each interview
counts on its own, as if it were the only one to take over, with the gap
(`min-gap`), the `max-meetings` and the `max-per-day` of the stand-ins. For somebody away all day, or
for two at once, see `-if-away` and `-away`: one stand-in may be wanted twice. Only
`stand-ins` count here, not the other people of a `choose` or a team, whom `-away`
asks first; nor somebody with a `capacity` when the rooms have names. Left
out are those who receive several candidates at once, and the guests and the
members of a team whom the interview goes on without; and it does not go with `travel`, nor with `desks`. Put it after `meetings`: the
first thing is still to receive everybody.

**Why is Zoe not received?** She will ask, and "the day was full" is no answer:

```sh
igiveyouarendezvous -start plan.yaml -why Zoe problem.yaml
```

```
Why Zoe is not received

Who they are to meet:
  Ada, 1h: there at the same time 09:00-10:00, but never free for 1h in a row

What would be enough, any one of these:
  - 1 candidate called back (Yan 10:00-11:00 with Ada, instead of 09:00-10:00 with Ada): Zoe 09:00-10:00 with Ada
  - Zoe there 10:00-11:00 too: Zoe 10:00-11:00 with Ada
  - Yan left out, and Zoe in their place
```

Each line is enough on its own, and each is a schedule that was found and
checked: nobody moves but those it names. They come from the one that asks the
least of the others to the one that asks the most: a place that is left;
candidates to call back, as few as were found; somebody there longer, half an
hour first, or several people when one is not enough; a longer day, for those
who gave no hours, or for the others too when nobody longer there within the
day is enough; a recruiter past their `max-meetings`, or somebody past their `max-per-day`; one more room; a wait longer than `max-gap`; and who would have
to be left out. The appointments that are `fixed` never move. With `-out`, the
schedule that receives her and everybody else still, when there is one, is
written.

When no single change is enough, it tells the smallest set of calls and of
candidates left out that it found. What is not listed was not found, which is
no proof that there is none. On a large file it takes some seconds, and
more of them when there are rooms, which bind everybody; `-timeout` caps it, and
the answer says so when the time ran out: there may be more to find then, or
fewer people to call back.

**Moving as little as possible.** A candidate who is not fixed may move: on
an unchanged problem the search does no worse, given more than a handful of
moves, but once anything has
changed, nothing keeps it from moving everybody for a slightly better
schedule. The objective `changes` counts the interviews of the `-start`
schedule that the new one moves or cancels: unless the same candidate meets
the same recruiters from the same start to the same end, an interview
counts one. Its place in the order says what it is worth. `[meetings,
changes, recruiter-span]` holds every meeting it can, then moves as few
interviews as that allows, and only then shortens the recruiters' days;
first, `[changes, meetings]` keeps every interview it can where it was and
plans the newcomers around them. With objectives before it, the search
first works on those alone, by turns of 500 moves, until a turn brings
nothing better or half of its time is spent, then goes on from what it
found with `changes` too: started from the old schedule, where every move
costs a change, it would seldom find the meeting that needs a few
interviews moved. The output says how many moved, and how few at least:
`changes   13 moved or cancelled, at least 2`. Without `-start` it counts
nothing, and the command says so. A convened candidate is still better
fixed: their appointments never move at all.

`changed-agendas` counts people instead: the candidates and the recruiters
whose agenda is no longer what it was, an interview moved, cancelled or
added, each once however many of their interviews change — the people to
tell. As added interviews count too, those of a newcomer and of each
recruiter they meet, it goes after `meetings`: before it, the best schedule
adds nothing, and the command says so. After `changes`, it spreads the same
changes over the fewest people; before it, it tells the fewest people,
however many interviews that moves. With objectives before it, the search
first works on those alone, as for `changes`. The output says how many:
`changed-agendas   9 people to tell, at least 2`, for the 13 interviews
moved above.

## As a library

```go
import (
	"github.com/FrederickFrance/igiveyouarendezvous/config"
	"github.com/FrederickFrance/igiveyouarendezvous/planning"
)

f, err := config.Load("problem.yaml")             // or config.Parse(data), YAML or JSON
p, o, err := f.Problem("2026-11-09", "2026-11-13") // the problem and the options of that period

ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
defer cancel()

s, err := planning.Search(ctx, p, o, planning.SearchOptions{
	Patience: 10 * time.Second,
	Workers:  runtime.NumCPU(),
	Progress: func(pr planning.Progress) { log.Println(pr.Elapsed, pr.Scores) },
})
// s.Interviews: the schedule; s.Scores: the value reached on each objective;
// s.Unscheduled, s.Impossible: what could not be placed.

next, err := f.Next(p, s)          // the problem file of the next period
err = next.Write(w, config.YAML)   // with its comments
```

The problem may also be built directly:

```go
p := &planning.Problem{
	Recruiters: []planning.Recruiter{{Name: "R1"}, {Name: "R2", Duration: 30 * time.Minute}, {Name: "R3"}},
	Candidates: []planning.Candidate{{Name: "A", Priority: 2}, {Name: "B"}},
	Requests: []planning.Request{
		{Candidate: 0, Recruiter: 0},
		{Candidate: 0, Recruiter: 1},
		{Candidate: 0, Recruiter: 2},
		{Candidate: 1, Recruiter: 0},
	},
	JointGroups: [][]int{{0, 1}}, // R1 and R2 may interview together, R3 alone
}

s, err := planning.Search(ctx, p, planning.Options{
	Days:   5,                 // a week: the times count from the midnight of its first day
	Closed: []int{2},          // without Wednesday
	Day:    []planning.Interval{{Start: 8 * time.Hour, End: 17 * time.Hour}},
	Breaks: []planning.Interval{{Start: 12 * time.Hour, End: 13*time.Hour + 30*time.Minute}},
	MinGap: planning.Gap{Days: 3}, // at least three days between two interviews
	MaxGap: planning.Gap{Duration: planning.NoLimit},
}, planning.SearchOptions{Patience: 10 * time.Second})
```

Day `d` of the period runs from `d*planning.DayLength`: an interview on
Thursday at 9:00 starts at `3*planning.DayLength + 9*time.Hour`, and
`Interval.Day` gives its day. `Request.Rank` gives the order of the
meetings, and `Options.NotBefore` the first day of new interviews.

- **Following**: `Progress` is called at every improvement. Besides the
  scores, `pr.Schedule` is the schedule itself, which can be displayed or
  kept. `Moves` is called once the search is over, with what each kind of
  move did (`MoveCount`), as `-moves` prints it. `HistoryChanged` is
  called when a search shortens its history (`Profile.HistoryShare`), with
  a `HistoryChange`: when, which worker, the moves its search had made,
  those it then expects to make in all, and the lengths before and after;
  for a search that is given its moves (`Given`), before its first, with
  the moves given for those expected.
- **Searching another way**: `Profile` is how the search searches
  (`DefaultProfile`, `Profiles`, `ProfileNamed`); `config.ReadProfile`
  reads one from a file, as `-move-profile-file` does.
- **Stopping**: `Search` stops when its context is done, and then returns the
  best schedule found so far, without error. To stop it on demand, use
  `context.WithCancel` and call `cancel()`, from another goroutine or from
  `Progress`.
- **Resuming**: `SearchOptions{Start: s}` starts from schedule `s`, for
  instance one returned by an earlier `Search` or received by `Progress`.
  The plans of the candidates with interviews marked `Fixed` are added one by
  one and kept as they are, unless they no longer hold. `planning.Clean`
  tells beforehand what is kept, the fixed plans rejected and the interviews
  dropped, with the reasons. `config.WritePlan` and `config.ReadPlan` save a
  schedule and read it back against a problem that changed.
- **Priorities and urgency**: `Candidate.Priority` and `Candidate.DaysLeft`
  (computed by `config` from the dates); `Score.Priority` and `Score.DaysLeft`
  tell the level of each score of the `priorities` and `urgency` objectives.
- **Meetings**: `Candidate.Together` (everybody at once, or not at all) and
  `Candidate.Duration` (in place of the recruiters' durations).

| Package | Content |
|---|---|
| `planning` | the problem, the options, `Search`, `Check` (checks a schedule independently), `Evaluate`, `Clean` |
| `config` | reads the problem file (`Load`, `Parse`, `Problem(from, to)`), writes the one of the next period (`Next`, `Write`); writes and reads plan files (`WritePlan`, `ReadPlan`), in YAML or JSON |

`planning` depends on the standard library only.

## Quality of the local search

Compared with the optimum, proven with the exact solver
[HiGHS](https://highs.dev) (not part of this project), on random problems (1
to 4 meetings per candidate), with the default rules (all of a candidate's
meetings the same day, chained) and the objectives `complete-candidates,
meetings, interviews, recruiter-span` (an earlier default order; without
priorities, `priorities` gives the same as `complete-candidates`). Values:
complete candidates / meetings / interviews / recruiter span. One search (one
core, seed 1), stopped after 30 s.

| Case | Optimum | Search | Last improvement |
|---|---|---|---|
| 100 × 10, morning, one-hour interviews | 35 / 40 / 35 / 40h00 | same | < 0.1 s |
| 100 × 12, morning, one-hour interviews | 32 / 48 / 32 / 48h00 | same | < 0.1 s |
| 100 × 10, varied durations and availabilities | 32 / 41 / 39 / 32h30 | same | 5 s |
| 60 × 10, varied durations and availabilities | 31 / 56 / 42 / 35h30 | 31 / 55 / 41 / 35h45 | 3 s |
| 100 × 12, varied durations and availabilities | 36 / 52 / 48 / 38h00 | 36 / 51 / 46 / 37h30 | 3 s |
| 60 × 10, 08:00-17:00 day with a lunch break | 34 / 61 / 38 / 66h00 | 34 / 61 / 38 / 67h00 | 2 s |
| 100 × 12, 08:00-17:00 day with a lunch break | 56 / 111 / 76 / 98h30 | 56 / 103 / 77 / 98h00 | 26 s |
| same, 2 searches, `-timeout 10m -patience 3m` | | 56 / 110 / 84 / 99h30 | 50 s |
| same, unlimited waiting | 56 / 111 / 76 / 98h00 | 56 / 111 / 78 / 99h00 | 6 s |

The first objective is optimal in every case, within 10 s. Elsewhere the
search usually falls one meeting short on the second objective, or an hour
of recruiter time; on the hardest case (a full day with a lunch break), it
misses 8 meetings out of 111 in 30 s, and 1 when it runs longer.

The tests also check, on 60 small random problems of one day (with or
without breaks, waiting, priorities and urgency) and on 80 small random
periods of two or three days (gaps in time or in days, orders, closed days,
availabilities by day), that the search finds the same result as an
enumeration of every possible schedule. Every schedule returned is checked
again by `planning.Check`.

**Why no exact solver.** Up to v0.3, the library also offered an exact model,
solved by [go-milp](https://github.com/daniel-sullivan/go-milp) (pure Go). It
proved the optimum of a few candidates, but found no schedule at all within
minutes on 60 to 100, even given the greedy schedule as a bound. It was
removed in v0.4.0, with its dependency: the solvers that prove these optima,
such as HiGHS, are written in C or C++.

## Development

```sh
go test ./...               # unit tests, examples and an exhaustive comparison on small problems
go test -race -short ./...  # the race detector, without the exhaustive comparisons
golangci-lint run           # strict linter (.golangci.yml), version 2.15 or later for Go 1.27
```

The tests check the examples and the files the command writes against the
JSON schemas, and that the schemas know the same keys and objectives as the
code. Three fuzz targets (`config/fuzz_test.go`) feed the readers with
files bent at random, from the examples on: a problem file, followed to the
schedule and the file of the rest, which must read back; a plan file
(`-start`); each kind of value on its own. `go test` plays the cases kept in
`config/testdata/fuzz`; to look for new ones, one target at a time:

```sh
go test ./config -run '^$' -fuzz '^FuzzProblemFile$' -fuzztime 10m   # or FuzzPlanFile, FuzzTable, FuzzValues
```

The command is built with profile-guided optimisation: `go build` and `go
install` pick up `cmd/igiveyouarendezvous/default.pgo`, a CPU profile of
the search on the examples, and the same moves take a few percent to about
ten percent less time; the schedules are the same. After a change to the
search, write the profile again and compare with `go build -pgo=off`:

```sh
go run scripts/pgo.go . cmd/igiveyouarendezvous/default.pgo
```

To see where a run spends its time or its memory, on a problem of your
own: `-cpuprofile` and `-memprofile` write the profiles of the run, from
the reading of the problem to the writing of the schedule, and `go tool
pprof` shows them, in the browser with a flame graph:

```sh
igiveyouarendezvous -timeout 30s -cpuprofile cpu.prof -memprofile mem.prof problem.yaml
go tool pprof -http=:8080 cpu.prof
go tool pprof -http=:8080 -sample_index=alloc_space mem.prof
```

To contribute, report a problem or a vulnerability: the
[contributing guide](CONTRIBUTING.md) and the [security policy](SECURITY.md).

The GitHub CI (`.github/workflows/ci.yml`) runs the tests with the coverage,
the tests again with the race detector beside them (without the exhaustive
comparisons, `-short`), the linter, `osv-scanner` and zizmor, which checks
the workflows themselves, on every push and pull request, and the scan again
every week. The actions of every workflow are pinned by the commit of their
version, written beside it. Dependabot proposes the
updates of the Go modules and of the actions; what it does not see, the Go
of `go.mod`, the version of golangci-lint and the new major versions of the
modules (a module of another name: `go.yaml.in/yaml/v4` after
`go.yaml.in/yaml/v3`), a weekly workflow
(`.github/workflows/versions.yml`) watches, opening an issue when a newer one
is out and closing it once all are raised. Every Sunday night, a deep run
(`.github/workflows/deep.yml`, `scripts/deep.sh`) plays the comparisons with
an exhaustive search and the walks over random problems on thousands of
problems, new ones each week, searches a hundred big ones, of up to two
hundred candidates, and ten of a thousand and more, where no best schedule
is known but every rule must hold, and opens an issue naming the seed of
any that fails: `DEEP_FROM=<seed> DEEP_SEEDS=1 go test -run <test> ./planning/`
plays it again. It runs in eight parts side by side, each on its machine
with an eighth of the problems, and a last job reports for them all; an
exhaustive search that takes more than five minutes on one problem is
given up, and the problem counted in the report beside the best schedules
the search missed: neither fails the run. A version tag (`git tag v0.1.0
&& git push origin v0.1.0`) publishes a release with the ready-to-use zips of
the tutorial (`.github/workflows/release.yml`, `scripts/package.sh`), each
with an attestation of where it comes from, from 0.36.0 on: `gh attestation
verify igiveyouarendezvous-linux.zip --repo FrederickFrance/igiveyouarendezvous`
checks that the zip was built by that workflow, from the sources of the
repository.

The changes of each version are in the [changelog](CHANGELOG.md): before
pushing a tag, add the section of the version there; the release takes it as
its notes (`scripts/notes.sh`), and its title from the heading, with the name
of the version after the date: `## [0.4.1] - 2026-11-08 "Cinderella" 👠`
gives `v0.4.1 Cinderella 👠` (`scripts/title.sh`).

The [online demo](https://frederickfrance.github.io/igiveyouarendezvous/) is the program compiled to WebAssembly
(`cmd/igiveyouarendezvous/main_js.go`) behind a static page (`web/`), which
runs it in a worker: the files it reads and writes stay in memory
(`demo.go`). The board of the schedule, by recruiter or by candidate, is
data first (`web/board.js`), checked with Node.js
(`cmd/igiveyouarendezvous/testdata/board_test.js`, run by the Go tests
when `node` is there). `scripts/web.sh` builds it into `dist/web`
(`python3 -m http.server -d dist/web` to try it), the CI runs the tests
compiled to WebAssembly with Node.js, and `.github/workflows/pages.yml`
publishes it on GitHub Pages whenever `main` changes. Pages must be set to
"GitHub Actions" once, in Settings > Pages.

## Dependencies

| Module | License | Used by |
|---|---|---|
| go.yaml.in/yaml/v4 | MIT and Apache-2.0 | `config` |
| github.com/stretchr/testify | MIT | tests only |
| github.com/santhosh-tekuri/jsonschema/v6 | Apache-2.0 | tests only (the schemas) |

A distributed binary must come with their copyright and license notices
(and the `NOTICE` of go.yaml.in/yaml).

## Writing the file with a model on your own machine

Nothing has to leave your computer. The program reads JSON as well as YAML —
YAML is a superset of JSON, so a `.json` file loads as it is — and a model
running locally (Ollama, llama.cpp) can be made to answer against a JSON
schema, which the decoding then enforces: it cannot invent a key or forget
a duration. Give it `schema/problem.schema.json` as the schema and
`prompt/en.md` as the instructions, and feed its answer straight to the
program.

What a schema cannot check is the substance: a file that writes your own
plan down instead of modelling it, a place spelt two ways, a priority the
wrong way round. Read `prompt/en.md` yourself once — it is short, and it
names the mistakes a model makes on this format.

## References

The search puts together methods of the literature, listed here in the style
of APA 7 and cited in the documentation of the code where each is used:
accepting a move not worse than the schedule of so many moves ago (Burke &
Bykov, 2017), then, once the first objective is the best there is, one not
too far from the best schedule found (Dueck, 1993; Santini et al., 2018), by
a threshold drawn from the worsenings met (Winker & Fang, 1997) in the order
of the objectives (Geiger, 2012; Bent & Van Hentenryck, 2004, for the first
objective, then the next); removing some candidates and putting them back
(Schrimpf et al., 2000), chosen among related ones, such as those sharing a
recruiter or a time window (Shaw, 1998), or a piece of the plan of a
candidate with many interviews, its beginning, its end or the interviews
around one that opens or closes the day of a recruiter (`-cut-from`), as
strings of customers are taken out of routes (Christiaens & Vanden Berghe,
2020); forcing a candidate left out into the schedule and taking out those
in the way, as customers wait in a pool to be inserted again (Lim & Zhang,
2007); the kinds of moves chosen by what they lately brought (Ropke &
Pisinger, 2006); objectives in a strict order (Ehrgott, 2005); the exact
re-timing of one recruiter's day (`-exact`), a dynamic programme over the
subsets of its interviews (Held & Karp, 1962); two times exchanged along a
chain of interviews (`-kempe`), an alternating path of an edge colouring
(Gabow & Kariv, 1982), as at a job fair (Bartholdi & McCroan, 1990); to know
when no schedule can serve more candidates, a knapsack of each recruiter's
hours (Kellerer et al., 2004), and a price put on the hours of all those who
are asked for more than they have (a Lagrangian relaxation: Held & Karp,
1970; Fisher, 1981); and, to know when none shares the work out
better, an optimal semi-matching of the work that several recruiters can do
(Harvey et al., 2006). Five objectives come from it too: the lexicographic
minimax of equitable allocation, on the meetings of the candidates and of
the recruiters, on the recruiters' time in interviews and on the regrets of
the candidates (`fair-share`, `recruiter-fair-share`, `recruiter-load` and
`regret`; Luss, 1999), and the minimal perturbation problem of timetabling
(`changes`; Müller et al., 2005); what each call back is worth, a schedule
for each number of them, is the recovery of timetables by Lindahl et al.
(2019); a day that runs late, set again in the same order, is the right-shift
rescheduling of workshops (`-late`; Vieira et al., 2003); giving the
appointments of somebody absent to others, at the times told, is the
rerostering of nurses (`-away`; Moz & Pato, 2003); why somebody is not
received, told by the least change that would have them received, is a
counterfactual explanation (`-why`; Korikov & Beck, 2021), after the sets of
constraints that cannot hold together (Junker, 2004); several schedules as
good and really different are the modelling to generate alternatives of Brill
et al. (1982). The hours people would rather have (`preferred-hours`) are the
preferred times of timetabling (Rudová, 2001) and the windows that patients ask
for (Vieira et al., 2020). Keeping somebody free to stand in for each recruiter
(`uncovered`) makes a super solution of constraint programming (Hebrard et al.,
2004), and is the substitutability of the rosters of staff (Ingels & Maenhout,
2017). Spreading interviews over the days (`max-per-day`, `busiest-day`) is what
timetabling asks for the lectures of a course (Bonutti et al., 2012) and the
examinations of a student (Carter et al., 1996). The scores the candidates give the
recruiters they choose among, and the regret, are those of the interview
assignment problem of CSPLib (`preferences` and `regret`; Simonis, n.d.),
the least regret of each found by the Hungarian method (Kuhn, 1955), which
also gives the interviews a few recruiters hold by such choices back to
their candidates the best way at once: a very large-scale neighbourhood
searched exactly (Ahuja et al., 2002); as many guests as can be meeting one
another, table after table, is the social golfer problem of CSPLib
(`encounters`; Harvey, n.d.); and a recruiter who is full is given to a
candidate who scores them better along a chain of places, each candidate on
the way taking, at one of their times, an alternative they score as well or
better, up to a recruiter with room: an ejection chain (Glover, 1996). The
organisations, any one of whose delegates may hold each of their meetings,
are the complex preferences of trade events (Ernst et al., 2008).

- Ahuja, R. K., Ergun, Ö., Orlin, J. B., & Punnen, A. P. (2002). A survey of
  very large-scale neighborhood search techniques. *Discrete Applied
  Mathematics, 123*(1–3), 75–102.
  https://doi.org/10.1016/S0166-218X(01)00338-9
- Bartholdi, J. J., III, & McCroan, K. L. (1990). Scheduling interviews for a
  job fair. *Operations Research, 38*(6), 951–960.
  https://doi.org/10.1287/opre.38.6.951
- Bent, R., & Van Hentenryck, P. (2004). A two-stage hybrid local search for
  the vehicle routing problem with time windows. *Transportation Science,
  38*(4), 515–530. https://doi.org/10.1287/trsc.1030.0049
- Bonutti, A., De Cesco, F., Di Gaspero, L., & Schaerf, A. (2012). Benchmarking
  curriculum-based course timetabling: Formulations, data formats, instances,
  validation, visualization, and results. *Annals of Operations Research,
  194*(1), 59–70. https://doi.org/10.1007/s10479-010-0707-0
- Brill, E. D., Jr., Chang, S.-Y., & Hopkins, L. D. (1982). Modeling to
  generate alternatives: The HSJ approach and an illustration using a problem
  in land use planning. *Management Science, 28*(3), 221–235.
  https://doi.org/10.1287/mnsc.28.3.221
- Burke, E. K., & Bykov, Y. (2017). The late acceptance hill-climbing
  heuristic. *European Journal of Operational Research, 258*(1), 70–78.
  https://doi.org/10.1016/j.ejor.2016.07.012
- Carter, M. W., Laporte, G., & Lee, S. Y. (1996). Examination timetabling:
  Algorithmic strategies and applications. *Journal of the Operational Research
  Society, 47*(3), 373–383. https://doi.org/10.2307/3010580
- Christiaens, J., & Vanden Berghe, G. (2020). Slack induction by string
  removals for vehicle routing problems. *Transportation Science, 54*(2),
  417–433. https://doi.org/10.1287/trsc.2019.0914
- Dueck, G. (1993). New optimization heuristics: The great deluge algorithm
  and the record-to-record travel. *Journal of Computational Physics,
  104*(1), 86–92. https://doi.org/10.1006/jcph.1993.1010
- Ehrgott, M. (2005). *Multicriteria optimization* (2nd ed.). Springer.
  https://doi.org/10.1007/3-540-27659-9
- Ernst, A., Singh, G., & Weiskircher, R. (2008). Scheduling meetings at trade
  events with complex preferences. In *Proceedings of the Eighteenth
  International Conference on Automated Planning and Scheduling (ICAPS
  2008)* (pp. 76–82). AAAI Press.
- Federgruen, A., & Groenevelt, H. (1986). Optimal flows in networks with
  multiple sources and sinks, with applications to oil and gas lease
  investment programs. *Operations Research, 34*(2), 218–225.
  https://doi.org/10.1287/opre.34.2.218
- Fujishige, S. (1980). Lexicographically optimal base of a polymatroid with
  respect to a weight vector. *Mathematics of Operations Research, 5*(2),
  186–196. https://doi.org/10.1287/moor.5.2.186
- Fisher, M. L. (1981). The Lagrangian relaxation method for solving integer
  programming problems. *Management Science, 27*(1), 1–18.
  https://doi.org/10.1287/mnsc.27.1.1
- Gabow, H. N., & Kariv, O. (1982). Algorithms for edge coloring bipartite
  graphs and multigraphs. *SIAM Journal on Computing, 11*(1), 117–129.
  https://doi.org/10.1137/0211009
- Geiger, M. J. (2012). Applying the threshold accepting metaheuristic to
  curriculum based course timetabling: A contribution to the second
  international timetabling competition ITC 2007. *Annals of Operations
  Research, 194*(1), 189–202. https://doi.org/10.1007/s10479-010-0703-4
- Glover, F. (1996). Ejection chains, reference structures and alternating
  path methods for traveling salesman problems. *Discrete Applied
  Mathematics, 65*(1–3), 223–253.
  https://doi.org/10.1016/0166-218X(94)00037-E
- Harvey, N. J. A., Ladner, R. E., Lovász, L., & Tamir, T. (2006).
  Semi-matchings for bipartite graphs and load balancing. *Journal of
  Algorithms, 59*(1), 53–78. https://doi.org/10.1016/j.jalgor.2005.01.003
- Harvey, W. (n.d.). CSPLib problem 010: Social golfers problem. In
  C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.),
  *CSPLib: A problem library for constraints*.
  http://www.csplib.org/Problems/prob010
- Hebrard, E., Hnich, B., & Walsh, T. (2004). Super solutions in constraint
  programming. In J.-C. Régin & M. Rueher (Eds.), *Integration of AI and OR
  techniques in constraint programming for combinatorial optimization problems*
  (Lecture Notes in Computer Science, Vol. 3011, pp. 157–172). Springer.
  https://doi.org/10.1007/978-3-540-24664-0_11
- Held, M., & Karp, R. M. (1962). A dynamic programming approach to sequencing
  problems. *Journal of the Society for Industrial and Applied Mathematics,
  10*(1), 196–210. https://doi.org/10.1137/0110015
- Held, M., & Karp, R. M. (1970). The traveling-salesman problem and minimum
  spanning trees. *Operations Research, 18*(6), 1138–1162.
  https://doi.org/10.1287/opre.18.6.1138
- Ingels, J., & Maenhout, B. (2017). Employee substitutability as a tool to
  improve the robustness in personnel scheduling. *OR Spectrum, 39*(3),
  623–658. https://doi.org/10.1007/s00291-017-0476-0
- Junker, U. (2004). QuickXplain: Preferred explanations and relaxations for
  over-constrained problems. In *Proceedings of the Nineteenth National
  Conference on Artificial Intelligence* (pp. 167–172). AAAI Press.
- Kellerer, H., Pferschy, U., & Pisinger, D. (2004). *Knapsack problems*.
  Springer. https://doi.org/10.1007/978-3-540-24777-7
- Korikov, A., & Beck, J. C. (2021). Counterfactual explanations via inverse
  constraint programming. In L. D. Michel (Ed.), *27th International
  Conference on Principles and Practice of Constraint Programming (CP 2021)*
  (LIPIcs, Vol. 210, 35:1–35:16). Schloss Dagstuhl.
  https://doi.org/10.4230/LIPIcs.CP.2021.35
- Kuhn, H. W. (1955). The Hungarian method for the assignment problem.
  *Naval Research Logistics Quarterly, 2*(1–2), 83–97.
  https://doi.org/10.1002/nav.3800020109
- Lim, A., & Zhang, X. (2007). A two-stage heuristic with ejection pools
  and generalized ejection chains for the vehicle routing problem with time
  windows. *INFORMS Journal on Computing, 19*(3), 443–457.
  https://doi.org/10.1287/ijoc.1060.0186
- Lindahl, M., Stidsen, T., & Sørensen, M. (2019). Quality recovering of
  university timetables. *European Journal of Operational Research, 276*(2),
  422–435. https://doi.org/10.1016/j.ejor.2019.01.026
- Luss, H. (1999). On equitable resource allocation problems: A
  lexicographic minimax approach. *Operations Research, 47*(3), 361–378.
  https://doi.org/10.1287/opre.47.3.361
- Megiddo, N. (1974). Optimal flows in networks with multiple sources and
  sinks. *Mathematical Programming, 7*, 97–107.
  https://doi.org/10.1007/BF01585506
- Moz, M., & Pato, M. V. (2003). An integer multicommodity flow model applied
  to the rerostering of nurse schedules. *Annals of Operations Research,
  119*(1), 285–301. https://doi.org/10.1023/A:1022907212477
- Müller, T., Rudová, H., & Barták, R. (2005). Minimal perturbation problem
  in course timetabling. In E. K. Burke & M. A. Trick (Eds.), *Practice and
  theory of automated timetabling V* (Lecture Notes in Computer Science,
  Vol. 3616, pp. 126–146). Springer. https://doi.org/10.1007/11593577_8
- Ropke, S., & Pisinger, D. (2006). An adaptive large neighborhood search
  heuristic for the pickup and delivery problem with time windows.
  *Transportation Science, 40*(4), 455–472.
  https://doi.org/10.1287/trsc.1050.0135
- Rudová, H. (2001). *Soft scheduling*. arXiv.
  https://doi.org/10.48550/arXiv.cs/0106004
- Santini, A., Ropke, S., & Hvattum, L. M. (2018). A comparison of
  acceptance criteria for the adaptive large neighbourhood search
  metaheuristic. *Journal of Heuristics, 24*(5), 783–815.
  https://doi.org/10.1007/s10732-018-9377-x
- Schrimpf, G., Schneider, J., Stamm-Wilbrandt, H., & Dueck, G. (2000). Record
  breaking optimization results using the ruin and recreate principle.
  *Journal of Computational Physics, 159*(2), 139–171.
  https://doi.org/10.1006/jcph.1999.6413
- Shaw, P. (1998). Using constraint programming and local search methods to
  solve vehicle routing problems. In M. Maher & J.-F. Puget (Eds.),
  *Principles and practice of constraint programming — CP98* (Lecture Notes in
  Computer Science, Vol. 1520, pp. 417–431). Springer.
  https://doi.org/10.1007/3-540-49481-2_30
- Simonis, H. (n.d.). CSPLib problem 062: Interview assignment problem. In
  C. Jefferson, I. Miguel, B. Hnich, T. Walsh, & I. P. Gent (Eds.), *CSPLib:
  A problem library for constraints*. http://www.csplib.org/Problems/prob062
- Vieira, B., Demirtas, D., van de Kamer, J. B., Hans, E. W., Rousseau, L.-M.,
  Lahrichi, N., & van Harten, W. H. (2020). Radiotherapy treatment scheduling
  considering time window preferences. *Health Care Management Science*,
  *23*(4), 520–534. https://doi.org/10.1007/s10729-020-09510-8
- Vieira, G. E., Herrmann, J. W., & Lin, E. (2003). Rescheduling
  manufacturing systems: A framework of strategies, policies, and methods.
  *Journal of Scheduling, 6*(1), 39–62.
  https://doi.org/10.1023/A:1022235519958
- Winker, P., & Fang, K.-T. (1997). Application of threshold-accepting to
  the evaluation of the discrepancy of a set of points. *SIAM Journal on
  Numerical Analysis, 34*(5), 2028–2042.
  https://doi.org/10.1137/S0036142995286076

## License

At your choice, [0BSD](LICENSE) or [WTFPL](WTFPL.txt), version 2: do what you
want with it, no strings attached. Both say the same; the 0BSD is the one
pkg.go.dev recognises, so that it shows the documentation.

This program comes without any warranty, to the extent permitted by
applicable law.
