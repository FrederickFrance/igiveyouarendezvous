"use strict";

// The seasonal nonsense of the demo: a Santa hat on the title from the first
// of December to Epiphany, and, all year round, the cheat code of the old
// games (up, up, down, down, left, right, left, right, B, A, or seven taps
// on the title where there is no keyboard), which puts the hat on, lets
// something fall and loads a problem of its own (reunion.yaml). It asks
// before replacing one being written, and touches nothing of a schedule.
// cmd/igiveyouarendezvous/testdata/season_test.js checks it, in Node, as a
// module.

const cheatCode = ["ArrowUp", "ArrowUp", "ArrowDown", "ArrowDown", "ArrowLeft", "ArrowRight", "ArrowLeft", "ArrowRight", "b", "a"];

// The badges of some releases, and what falls in winter in their place.
const badges = ["🧣", "🧪", "🦀", "👠", "⚡", "📸", "🐻"];
const snow = ["❄️", "❅", "❆"];

// hatSeason tells whether the title wears its hat on date, a Date.
function hatSeason(date) {
  return date.getMonth() === 11 || (date.getMonth() === 0 && date.getDate() <= 6);
}

// falling returns what falls on date: snow from December to February.
function falling(date) {
  return [11, 0, 1].includes(date.getMonth()) ? snow : badges;
}

// follower returns a function to call with each key, which tells whether it
// ends the code. A wrong key starts again, and one that repeats the start
// keeps what still fits: up, up, up is as far as up, up. Shift and the like
// are no keys of their own.
function follower(code) {
  const typed = [];
  return (key) => {
    if (["Shift", "CapsLock", "Control", "Alt", "Meta"].includes(key)) {
      return false;
    }
    typed.push(key.length === 1 ? key.toLowerCase() : key);
    while (!typed.every((k, i) => k === code[i])) {
      typed.shift();
    }
    return typed.length === code.length;
  };
}

// inField tells whether element takes what is typed: the code is for the
// page, not for a problem being written.
function inField(element) {
  return Boolean(element && (element.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(element.tagName)));
}

// fall lets things fall over the page for a few seconds, once at a time, and
// never for somebody who asked for less motion.
function fall(things) {
  if (document.querySelector(".fall") || matchMedia("(prefers-reduced-motion: reduce)").matches) {
    return;
  }
  const sky = document.createElement("div");
  sky.className = "fall";
  sky.setAttribute("aria-hidden", "true");
  for (let i = 0; i < 48; i++) {
    const thing = document.createElement("span");
    thing.textContent = things[i % things.length];
    thing.style.left = `${Math.random() * 100}%`;
    thing.style.fontSize = `${1 + Math.random() * 1.5}rem`;
    thing.style.animationDelay = `${Math.random() * 5}s`;
    thing.style.animationDuration = `${4 + Math.random() * 4}s`;
    sky.append(thing);
  }
  document.body.append(sky);
  setTimeout(() => sky.remove(), 13000);
}

// replaceable tells whether the editor, which holds text, may take the
// hidden problem: nothing in it is anybody's work, or they say yes to ask.
function replaceable(text, example, hidden, ask) {
  return text.trim() === "" || text === example || text === hidden || ask();
}

// reunion loads the hidden problem, then asks: what is typed while it loads
// counts as well, and so does another example asked for meanwhile, which
// wins. The editor, the examples and the language are those of app.js.
async function reunion() {
  const ticket = ++loading;
  let hidden = "";
  try {
    const response = await fetch("reunion.yaml");
    hidden = response.ok ? await response.text() : "";
  } catch {
    return; // offline: the hat is all there is
  }
  const editor = document.getElementById("problem");
  const ask = () => confirm(lang === "fr" ? "Remplacer votre problème par l'exemple secret ?" : "Replace your problem with the secret example?");
  if (hidden === "" || ticket !== loading || !replaceable(editor.value, loadedExample, hidden, ask)) {
    return;
  }
  editor.value = hidden;
  editor.dispatchEvent(new Event("input"));
  currentExample = ""; // none of the examples shown
  renderExamples();
}

if (typeof document !== "undefined") {
  document.addEventListener("DOMContentLoaded", () => {
    const title = document.querySelector(".masthead h1");
    const party = () => {
      title.classList.add("hat");
      scrollTo({ top: 0 }); // the arrows of the code scroll the page
      fall(falling(new Date()));
      reunion();
    };

    title.classList.toggle("hat", hatSeason(new Date()));

    const typed = follower(cheatCode);
    document.addEventListener("keydown", (event) => {
      if (!inField(event.target) && typed(event.key)) {
        party();
      }
    });

    let taps = [];
    title.addEventListener("click", () => {
      const now = Date.now();
      taps = [...taps.filter((t) => now - t < 3000), now];
      if (taps.length >= 7) {
        taps = [];
        party();
      }
    });
  });
}

if (typeof module === "object") {
  module.exports = { cheatCode, falling, follower, hatSeason, inField, replaceable };
}
