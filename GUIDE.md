# User guide

**English** · [Français](GUIDE.fr.md)

This guide is for you if you organise appointments: a recruitment day,
interviews over a week, a jury, shoots… You know when
everybody is free; the program finds who meets whom, and when. No
programming needed: everything happens in the
[online demo](https://frederickfrance.github.io/igiveyouarendezvous/), in
your browser. Nothing you type is sent anywhere: the computation runs on
your computer.

1. [Try it in two minutes](#1-try-it-in-two-minutes)
2. [Describe your case](#2-describe-your-case)
3. [Read the result](#3-read-the-result)
4. [Send the appointments](#4-send-the-appointments)
5. [When something changes](#5-when-something-changes)
6. [Common traps](#6-common-traps)
7. [Ask for help](#7-ask-for-help)

## 1. Try it in two minutes

1. Open the [demo](https://frederickfrance.github.io/igiveyouarendezvous/).
2. Under **Examples**, click **A week of interviews**.
3. Click **Plan**. A few seconds later, the schedule appears on the right:
   one row per person, one colour per candidate.

![The schedule of a week of interviews in the demo](docs/guide/schedule-en.png)

The file on the left has comments: each line that starts with `#` explains
the rule below it. Change an availability, plan again, and see what
changes.

## 2. Describe your case

The program reads a **problem file**: who must meet whom, and when everybody
is free. Two ways to write it, without knowing the format.

### With an AI assistant (the simplest)

1. Open the [prompt](prompt/en.md) and copy everything below the line.
2. Paste it into an assistant (Claude, ChatGPT, Mistral…) and write your
   rules at the end, in plain words: "Three recruiters, Ann, Bob and Chloe.
   Twelve candidates. From 16 to 20 November, 9 am to 5 pm, lunch from
   12:00 to 13:30. Each candidate meets Ann, then Bob. Chloe is only there
   on Tuesday."
3. The assistant asks you questions if something is missing, then gives the
   file, commented rule by rule, and the list of what it assumed: read it,
   that is where misunderstandings hide.
4. Paste the file into the demo, in place of the example, and plan. On an
   error, give the message back to the assistant: it corrects the file.

**Personal data.** Whatever you type into an assistant goes to its
provider. Give it placeholders (`Candidate 1`, initials) and put the real
names back in the demo afterwards: the demo sends nothing.

### From a table you have already

The names and the availabilities are in a spreadsheet, a form or a Framadate
poll? Save the table as CSV, empty the example of the demo, then **Add people
from a table**. One line for each person: a column `name`, a column `meet`
for whom they see, and the times in a column `availability` or in one column
for each date. The demo writes the file: read it over, add the lunch break
and the length of the interviews, and plan. The table stays in your browser.

### From an example

Take the example closest to your case, then change the names, dates and
hours:

| Your case | The example |
|---|---|
| One day, each candidate meets one or two recruiters | A day of interviews |
| A week, availabilities by date, priorities | A week of interviews |
| A jury: its members interview together | A selection panel |
| A team: one member always, the others when they are free | A hiring team, two candidates at a time |
| Recordings with guests who are hard to gather | Recordings of a show |
| Each candidate meets one or another of several recruiters | One assessor among three |
| Defences, each before one of the juries of the week | Defences before one of three juries |
| Shoots in several cities, with the journeys | A tour of shoots in five cities |
| A colloquium, games | A colloquium; Role-playing games |
| An outing or a trip: visits, trains, a guest | Two days away, by train |
| Two trains to choose from, and the day that decides | One train or the other |

Three writing rules, which the program checks:

- **The indent at the start of a line matters**: it says what the line
  belongs to. A line indented two spaces more than the line above is part
  of it. Here, `Ada` is one of the `recruiters`, and `availability` gives
  her own hours:

  ```yaml
  recruiters:
    Ada:
      availability: 09:00-12:00
  ```

  Indent with spaces, not with the Tab key.
- **A name is written the same way everywhere**, capitals and accents
  included: `Chloé` under `recruiters` and `Chloe` in `meet` are two
  different names to the program, which reports it as an error.
- **Times and dates are written in figures**: times on the 24-hour clock
  with a colon, `09:00` or `14:30` (not `9am`); dates in the order
  year-month-day, `2026-11-16` for 16 November 2026.

### The words of the file

The file speaks of "recruiters" and "candidates", but it serves many other
purposes:

| Word | What it is | Elsewhere |
|---|---|---|
| `recruiters` | the people who receive, one at a time | jury members, guests of a show, the crew of a shoot |
| `candidates` | what has to be planned | an episode, a game, a shoot |
| `meet` | whom the candidate must meet, one interview each, possibly in an order | |
| `meetings` | meetings with several people at once, as given; somebody may come back | the scenes of a shoot, a candidate who meets the lead again |
| `availability` | when a person is free; without it, the hours of `day` | |
| `duration` | the length of an interview | |
| `together: true` | a meeting: everybody of `meet` at once | a recording |
| `place`, `travel` | the place of a candidate, and the journeys between places | the cities of a tour |
| `optional: true` | a guest: welcome if they can come, the meeting takes place without them | a friend who joins a visit |
| `required: true` | what must be planned, without counting as an achievement | the hotel and the trains of a trip |
| `choice` | one or the other: the candidate meets only one of those with the same `choice` | one assessor among three, one restaurant out of two |
| `availability`, in an entry of `meet` | the only times that meeting is held | the hour of each of two trains, on each of their steps |

Every key is in the [README](README.md#the-problem-file).

## 3. Read the result

- **The status**, under "The schedule": the search stops when it no longer
  improves, or after the time chosen in **Search for at most**. For a big
  case, give it more time.
- **The notes**, above the schedule: a person without availability, a place
  that no journey names… They are not errors, but check that they are
  intended.
- **The schedule**: one row per person, one colour per candidate, day by
  day. Hatched: a fixed appointment (see below). **By candidate**, above
  it, turns the rows round: one per candidate, one colour per person, with
  the key of the colours; the gaps of a row are the candidate's waits.
  The page remembers the choice.
- **Under the schedule**: "All meetings are planned", or "To plan later",
  the candidates who do not fit in the period, for the next one. "Guests
  who are not there" names those invited with `optional` who missed an
  interview that took place: nothing is left to plan for them.
  "Impossible" points at somebody never available, or two people never free
  together long enough: the file needs a look, not the search.
- **An error** says what is wrong, and the line at fault is selected in the
  editor.

What the program looks for, in this order: the most candidates who meet
all their recruiters, the priority ones first, then the most urgent; then
the most meetings; then the fewest days and half-days of presence for the
recruiters, and compact days. For another order (finish early, wait as
little as possible…), see the [objectives](README.md#objectives), and
[an order for your case](README.md#an-order-for-your-case) for what the
order decides on an example.

## 4. Send the appointments

Under the schedule, **Download** offers:

- **the page to print (one for each person)**: the schedule day by day, in
  a new tab. A list at its top gives the page of one person; the browser
  prints it, or saves it as a PDF. To send somebody theirs, send that PDF:
  the page itself holds everybody's;
- **the table (CSV, for a spreadsheet)**: one row per interview, for Excel
  or a mail merge of the invitations in Word or LibreOffice;
- **the calendar (ICS)**, when the period has dates: every appointment, to
  import in Outlook, Google Calendar or a phone. The program, on your
  computer, writes one for each person, to send them (`-ics calendars`);
- **the plan (JSON)**: keep it, it serves to plan again (next section);
- **the problem left for later (YAML)**: the candidates who found no place,
  for the next period.

## 5. When something changes

A candidate withdraws, a recruiter falls ill, new candidates come… without
moving everything:

1. Change the problem file: remove, add, change an availability.
2. Open **Start from a plan**, then **Take the last schedule** if the page
   stayed open, or **Import a file** with the plan downloaded.
3. The appointments already announced must not move: tick **Fix every
   appointment of this plan**. (To fix only some, write `fixed: true` under
   these candidates in the plan, `false` under the others.)
4. In the middle of the period, put tomorrow in **No new interview
   before**: nothing new is placed before.
5. Plan. If a fixed appointment no longer holds, because the person is no
   longer available for instance, the demo says so at the top of the text
   output, and that candidate is planned again.

![Start from a plan in the demo](docs/guide/plan-en.png)

**On the day itself, everything runs late?** Open **On the day: we are late**,
give the delay and, if one person alone is late, their name, then **Set the
day again**. The text output says who is to be told a new time, and who no
longer fits in the day. Everybody else keeps their time.

**Somebody does not come?** In the file, write who may stand in for whom
(`Ada: {stand-ins: [Bob, Cid]}`), then open **Somebody does not come**, give
the name and **Find stand-ins**. The candidates keep their times; the text
output says who receives them, and whom nobody can receive. **What if?** tells
the same of each recruiter before it happens. And the objective `uncovered`
makes a schedule where somebody is free to stand in, wherever it can.

**Somebody is not received?** Open **Why is somebody not received?** and give
the name. The text output says what would be enough: somebody to call back, a
recruiter there half an hour longer, one more room.

## 6. Common traps

- **The default hours** are only `08:00-12:00`: always write `day`, such as
  `day: 09:00-17:00`.
- **Somebody absent on some days**: list by date every day they are
  present. A person whose availability is given by date is absent on the
  other dates; listing only the days of absence would make them absent for
  the whole period.
- **The gaps** (`min-gap`, `max-gap`) apply between any two consecutive
  interviews of a candidate. By default, their interviews follow each
  other, the same day.
- **A name written differently** in `meet` or `meetings` than under
  `recruiters` is an error: the program says so, with the line.
- **Inside braces**, quote the time spans:
  `{availability: "09:00-12:00, 14:00-16:00"}`.
- **Two kinds of order**: the ranks in `meet` order the interviews of one
  candidate; `precedences` orders candidates against each other. Asking for
  one with the other is the usual mix-up.
- **Everybody at once**: nothing limits how many interviews are held at the
  same time, which is right when each recruiter receives in their own
  office. In a hall, write how many tables there are (`rooms: 4`), or the
  schedule will hold twenty meetings at ten o'clock.
- **Nobody fits**: a rule is probably too strict. Relax it (a gap, an
  availability, a length) and plan again.

## 7. Ask for help

Under **A problem, an idea?**, **Copy the link of my case** makes a link
that holds your whole problem: it opens the demo with your file. The
problem is after the `#` of the link, which the browser never sends to the
server. Send it in a message on
[LinkedIn](https://www.linkedin.com/in/frederic-sauvage-rueangpanichpiban),
or in an [issue](https://github.com/FrederickFrance/igiveyouarendezvous/issues/new/choose)
if you have a GitHub account. An issue is public: use made-up names.

For regular use, the downloaded program does the same, faster and without
a time limit: see
[Your first schedule, step by step](README.md#your-first-schedule-step-by-step).

The project is also a library, in Go: a developer can use it to build
another program around the same engine, for instance a simpler interface,
made for your team or plugged into your tools. See
[As a library](README.md#as-a-library).
