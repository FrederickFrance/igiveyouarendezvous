"use strict";

// The board of the demo (web/board.js), run by TestTheBoardOfTheDemo with
// node --test.

const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");

const { boardDays, boardPeople } = require(path.join(__dirname, "..", "..", "..", "web", "board.js"));

// Ada meets Xavier at nine, then Yann and Zoé together at a quarter past
// ten, after a wait; Bo meets Yann at nine; on the next day, Bo meets Zoé,
// whose appointment is fixed.
const plan = {
  candidates: {
    Ada: {
      fixed: false,
      interviews: [
        { date: "2027-01-14", time: "09:00-09:30", recruiters: ["Xavier"] },
        { date: "2027-01-14", time: "10:15-10:45", recruiters: ["Yann", "Zoé"] },
      ],
    },
    Bo: {
      interviews: [{ date: "2027-01-14", time: "09:00-09:30", recruiters: ["Yann"] }],
    },
    Cy: {
      fixed: true,
      interviews: [{ date: "2027-01-15", time: "14:00-14:30", recruiters: ["Zoé"] }],
    },
  },
};

test("by recruiter, a row is a person who receives, a strip names the candidate", () => {
  const days = boardDays(plan, "recruiters");
  assert.deepEqual(
    days.map((d) => d.date),
    ["2027-01-14", "2027-01-15"],
  );

  const [first] = days;
  assert.equal(first.from, 9 * 60);
  assert.equal(first.to, 11 * 60);
  assert.deepEqual(
    first.rows.map((r) => r.name),
    ["Xavier", "Yann", "Zoé"],
  );

  const yann = first.rows[1];
  assert.deepEqual(
    yann.strips.map((s) => [s.label, s.start, s.end, s.colour]),
    [
      ["Bo", 540, 570, 1],
      ["Ada", 615, 645, 0],
    ],
  );
  assert.equal(yann.strips[1].title, "Ada, 10:15-10:45, Yann + Zoé");
});

test("by candidate, a row is a candidate, a strip names who they meet", () => {
  const [first, second] = boardDays(plan, "candidates");
  assert.deepEqual(
    first.rows.map((r) => r.name),
    ["Ada", "Bo"],
  );

  const ada = first.rows[0];
  assert.deepEqual(
    ada.strips.map((s) => [s.label, s.start, s.end]),
    [
      ["Xavier", 540, 570],
      ["Yann + Zoé", 615, 645],
    ],
  );
  // The wait is the gap between the two strips.
  assert.equal(ada.strips[1].start - ada.strips[0].end, 45);

  // One colour per person, the first of an interview, the same every day.
  assert.deepEqual(
    ada.strips.map((s) => s.colour),
    [0, 1],
  );
  assert.equal(first.rows[1].strips[0].colour, 1, "Bo meets Yann, in the colour of Yann");
  assert.equal(second.rows[0].strips[0].colour, 2, "Zoé, on the next day too");

  // A fixed appointment stays one.
  assert.equal(second.rows[0].strips[0].fixed, true);
  assert.equal(ada.strips[0].fixed, false);
});

test("a group sitting is one strip in each row of its candidates", () => {
  const sitting = {
    candidates: {
      Ada: { interviews: [{ time: "09:00-10:00", recruiters: ["Koro"] }] },
      Bo: { interviews: [{ time: "09:00-10:00", recruiters: ["Koro"] }] },
    },
  };

  const [byRecruiter] = boardDays(sitting, "recruiters");
  assert.equal(byRecruiter.date, "", "a plan of one day has no date");
  assert.equal(byRecruiter.rows.length, 1);
  assert.deepEqual(
    byRecruiter.rows[0].strips.map((s) => s.label),
    ["Ada", "Bo"],
  );

  const [byCandidate] = boardDays(sitting, "candidates");
  assert.deepEqual(
    byCandidate.rows.map((r) => [r.name, r.strips.length]),
    [
      ["Ada", 1],
      ["Bo", 1],
    ],
  );
});

test("a day lasts an hour at least, and a plan without interviews has no day", () => {
  const short = { candidates: { Ada: { interviews: [{ time: "09:10-09:20", recruiters: ["Xavier"] }] } } };
  const [day] = boardDays(short, "candidates");
  assert.equal(day.from, 9 * 60);
  assert.equal(day.to, 10 * 60);

  assert.deepEqual(boardDays({ candidates: {} }, "candidates"), []);
  assert.deepEqual(boardDays({}, "recruiters"), []);
});

test("the key gives each person who receives the colour of their strips", () => {
  assert.deepEqual(boardPeople(plan), [
    { name: "Xavier", colour: 0 },
    { name: "Yann", colour: 1 },
    { name: "Zoé", colour: 2 },
  ]);

  const [first] = boardDays(plan, "candidates");
  const key = new Map(boardPeople(plan).map((p) => [p.name, p.colour]));
  for (const row of first.rows) {
    for (const strip of row.strips) {
      assert.equal(strip.colour, key.get(strip.label.split(" + ")[0]), strip.title);
    }
  }

  const many = { candidates: { Ada: { interviews: [{ time: "09:00-10:00", recruiters: ["a", "b", "c", "d", "e", "f", "g", "h", "i"] }] } } };
  assert.equal(boardPeople(many)[8].colour, 0, "eight colours, then again");
  assert.deepEqual(boardPeople({}), []);
});

// The room of an interview, when the rooms have names, is told by its strip.
test("a strip tells the room", () => {
  const [day] = boardDays(
    { candidates: { Ada: { interviews: [{ time: "09:00-10:00", recruiters: ["Bea"], room: "Hopper" }, { time: "10:00-11:00", recruiters: ["Bea"] }] } } },
    "recruiters",
  );
  assert.deepEqual(
    day.rows[0].strips.map((s) => s.title),
    ["Ada, 09:00-10:00, Bea, Hopper", "Ada, 10:00-11:00, Bea"],
  );
});

// Acme holds two interviews at once, at two desks: a row for each desk.
test("a recruiter at two desks is a row per desk", () => {
  const desks = {
    candidates: {
      Ada: { interviews: [{ time: "09:00-10:00", recruiters: ["Acme"], desk: 1 }] },
      Bo: { interviews: [{ time: "09:00-10:00", recruiters: ["Acme"], desk: 2 }] },
    },
  };

  const [day] = boardDays(desks, "recruiters");
  assert.deepEqual(
    day.rows.map((r) => [r.name, r.strips.map((s) => s.label)]),
    [
      ["Acme (1)", ["Ada"]],
      ["Acme (2)", ["Bo"]],
    ],
  );

  const [byCandidate] = boardDays(desks, "candidates");
  assert.deepEqual(
    byCandidate.rows.map((r) => [r.strips[0].label, r.strips[0].colour]),
    [
      ["Acme (1)", 0],
      ["Acme (2)", 0],
    ],
    "the colour of Acme, whatever the desk",
  );
});
