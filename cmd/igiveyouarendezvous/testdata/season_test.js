"use strict";

// The seasonal nonsense of the demo (web/season.js), run by
// TestTheSeasonOfTheDemo with node --test.

const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");

const { cheatCode, falling, follower, hatSeason, inField, replaceable } = require(path.join(__dirname, "..", "..", "..", "web", "season.js"));

test("the hat is on from the first of December to Epiphany", () => {
  assert.equal(hatSeason(new Date(2026, 10, 30)), false);
  assert.equal(hatSeason(new Date(2026, 11, 1)), true);
  assert.equal(hatSeason(new Date(2027, 0, 6)), true);
  assert.equal(hatSeason(new Date(2027, 0, 7)), false);
});

test("snow falls in winter, something else the rest of the year", () => {
  assert.ok(falling(new Date(2027, 1, 28)).includes("❄️"));
  assert.ok(!falling(new Date(2027, 2, 1)).includes("❄️"));
  assert.ok(falling(new Date(2027, 6, 14)).length > 0);
});

test("the code is told at its last key, whatever came before", () => {
  const typed = follower(cheatCode);
  const type = (keys) => keys.map((key) => typed(key));

  assert.deepEqual(type(cheatCode), [...Array(9).fill(false), true]);
  assert.equal(type(cheatCode).at(-1), true, "again");
  assert.equal(type(["x", "ArrowUp", ...cheatCode]).at(-1), true, "one up too many");
  assert.equal(type([...cheatCode.slice(0, 8), "Shift", "B", "A"]).at(-1), true, "in capitals");
  assert.ok(!type([...cheatCode.slice(0, 9), "x", "a"]).includes(true), "a wrong key starts again");
});

test("a problem being written does not set it off", () => {
  assert.equal(inField({ tagName: "TEXTAREA" }), true);
  assert.equal(inField({ tagName: "BODY" }), false);
  assert.equal(inField(null), false);
});

test("somebody's problem is replaced only if they say so", () => {
  const never = () => assert.fail("nothing to ask");

  assert.equal(replaceable("", "example", "hidden", never), true, "an empty editor");
  assert.equal(replaceable("example", "example", "hidden", never), true, "an example left as it was");
  assert.equal(replaceable("hidden", "example", "hidden", never), true, "there already");
  assert.equal(replaceable("mine", "example", "hidden", () => false), false);
  assert.equal(replaceable("mine", "example", "hidden", () => true), true);
});
