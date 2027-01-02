"use strict";

// The board of the demo, as data: the interviews of a plan by day, and each
// day in rows, one per recruiter or one per candidate, each row with a strip
// per interview. app.js draws it; cmd/igiveyouarendezvous/testdata/board_test.js
// checks it, in Node, as a module.

// clockMinutes reads "09:30" as minutes after midnight.
function clockMinutes(clock) {
  const [h, m] = clock.split(":").map(Number);
  return h * 60 + m;
}

// boardDays returns the days of plan (the JSON of the plan file), the
// earliest first: { date, from, to, rows }, from and to whole hours around
// the interviews, in minutes. by is "recruiters" or "candidates".
//
// By recruiter, a row is a person who receives, the earliest first, and a
// strip names the candidate, in the colour of the candidate. By candidate,
// a row is a candidate, the earliest first, and a strip names who they meet,
// in the colour of the first of them: the waits of a candidate show as the
// gaps of their row. A colour is a number from 0 to 7, the same on every
// day for the same person. A recruiter at several desks is a row per desk,
// "Acme (2)", and a strip names the desk too.
function boardDays(plan, by) {
  const candidates = Object.keys((plan && plan.candidates) || {});
  const recruiters = boardPeople(plan).map((p) => p.name);
  const days = new Map();

  for (const [candidate, entry] of Object.entries((plan && plan.candidates) || {})) {
    for (const interview of entry.interviews || []) {
      const [start, end] = interview.time.split("-").map(clockMinutes);
      const date = interview.date || "";
      if (!days.has(date)) {
        days.set(date, []);
      }
      // A recruiter at several desks is a row per desk: "Acme (2)" (see planning.Interview.Desk).
      const recruiters = interview.desk ? interview.recruiters.map((r) => `${r} (${interview.desk})`) : interview.recruiters;
      days.get(date).push({ candidate, start, end, recruiters, first: interview.recruiters[0], room: interview.room || "", fixed: Boolean(entry.fixed) });
    }
  }

  const out = [];

  for (const date of [...days.keys()].sort()) {
    const interviews = days.get(date).sort((a, b) => a.start - b.start || candidates.indexOf(a.candidate) - candidates.indexOf(b.candidate));
    const from = Math.floor(Math.min(...interviews.map((iv) => iv.start)) / 60) * 60;
    const to = Math.ceil(Math.max(...interviews.map((iv) => iv.end)) / 60) * 60; // an hour after from at least

    const names = [];
    for (const iv of interviews) {
      for (const name of by === "candidates" ? [iv.candidate] : iv.recruiters) {
        if (!names.includes(name)) {
          names.push(name);
        }
      }
    }

    const rows = names.map((name) => ({
      name,
      strips: interviews
        .filter((iv) => (by === "candidates" ? iv.candidate === name : iv.recruiters.includes(name)))
        .map((iv) => ({
          start: iv.start,
          end: iv.end,
          label: by === "candidates" ? iv.recruiters.join(" + ") : iv.candidate,
          colour: (by === "candidates" ? recruiters.indexOf(iv.first) : candidates.indexOf(iv.candidate)) % 8,
          fixed: iv.fixed,
          title: `${iv.candidate}, ${clockText(iv.start)}-${clockText(iv.end)}, ${iv.recruiters.join(" + ")}${iv.room ? `, ${iv.room}` : ""}`,
        })),
    }));

    out.push({ date, from, to, rows });
  }

  return out;
}

// boardPeople returns the people who receive in plan, in the order they
// first come in it, each with their colour in the rows by candidate:
// { name, colour }. The page shows them as the key of those colours, which
// a strip too narrow for a name still has.
function boardPeople(plan) {
  const names = [];

  for (const entry of Object.values((plan && plan.candidates) || {})) {
    for (const interview of entry.interviews || []) {
      for (const person of interview.recruiters) {
        if (!names.includes(person)) {
          names.push(person);
        }
      }
    }
  }

  return names.map((name, i) => ({ name, colour: i % 8 }));
}

// clockText writes minutes after midnight as "09:30".
function clockText(m) {
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
}

if (typeof module === "object") {
  module.exports = { boardDays, boardPeople, clockMinutes, clockText };
}
