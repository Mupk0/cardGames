// node --test deploy/vps/alerts.test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import vm from "node:vm";

const code = readFileSync(new URL("alerts.gs", import.meta.url), "utf8");
const MINUTE = 60_000;
const START = Date.parse("2026-12-27T12:00:00Z");
const fine = { known: true, problems: [] };
const game = { id: "game", critical: true, text: "The game does not answer" };
const backup = { id: "backup", critical: false, text: "No backup" };
const down = { known: false, problems: [{ id: "site", critical: true, text: "The site does not answer" }] };

/** The script with stand-ins for the services of Google. pages: answers of the site; a string is the page, a number a code. */
function google(pages = [], updates = []) {
  const properties = new Map([["STATUS_URL", "https://example.com/games/status"], ["BOT_TOKEN", "secret"]]);
  const sent = [];
  const triggers = [];
  const answer = (code, text) => ({ getResponseCode: () => code, getContentText: () => text });
  const telegram = { code: 200 };
  const context = vm.createContext({
    PropertiesService: { getScriptProperties: () => ({ getProperty: (k) => properties.get(k) ?? null, setProperty: (k, v) => properties.set(k, v) }) },
    Utilities: { sleep() {}, formatDate: () => "2026-12-27 9" },
    Session: { getScriptTimeZone: () => "UTC" },
    ScriptApp: {
      getProjectTriggers: () => [...triggers],
      deleteTrigger: (t) => triggers.splice(triggers.indexOf(t), 1),
      newTrigger: (name) => ({ timeBased: () => ({ everyMinutes: (n) => ({ create: () => triggers.push(`${name} ${n}`) }) }) }),
    },
    UrlFetchApp: {
      fetch(url, options) {
        if (url.startsWith("https://api.telegram.org/botsecret/")) {
          if (url.endsWith("/getUpdates")) return answer(200, JSON.stringify({ result: updates }));
          if (telegram.code === 200) sent.push(JSON.parse(options.payload));
          return answer(telegram.code, "{}");
        }
        const page = pages.length > 1 ? pages.shift() : pages[0];
        if (page === undefined) throw new Error("Address unavailable");
        return typeof page === "number" ? answer(page, "") : answer(200, page);
      },
    },
  });
  vm.runInContext(code, context);
  return { ...context, properties, sent, triggers, telegram };
}

/** Results of the script are objects of another realm, which deepEqual does not accept. */
const plain = (value) => JSON.parse(JSON.stringify(value));
const status = (problems, age = 0) => JSON.stringify({ time: Math.floor((Date.now() - age) / 1000), problems });

/** Runs decide for every [minute, what is seen] and returns the messages. */
function run(steps, hour = 9) {
  const { decide } = google();
  let state = {};
  return steps.map(([minute, seen]) => {
    const result = decide(seen, state, START + minute * MINUTE, "2026-12-27", hour);
    state = plain(result.state);
    return plain(result.messages);
  });
}

test("a problem is reported once, repeated and then over", () => {
  const seen = { known: true, problems: [game, backup] };
  assert.deepEqual(run([[0, fine], [5, seen], [10, seen], [65, seen], [70, fine], [75, fine]]), [
    [],
    ["🔴 The game does not answer", "🟡 No backup"],
    [],
    ["🔴 The game does not answer (still)"],
    ["🟢 Over: The game does not answer", "🟢 Over: No backup"],
    [],
  ]);
});

test("a warning is repeated every 12 hours", () => {
  const seen = { known: true, problems: [backup] };
  assert.deepEqual(run([[0, seen], [700, seen], [720, seen]]), [["🟡 No backup"], [], ["🟡 No backup (still)"]]);
});

test("nothing is over while the server is silent", () => {
  assert.deepEqual(run([[0, { known: true, problems: [backup] }], [5, down], [10, { known: true, problems: [backup] }]]), [
    ["🟡 No backup"],
    ["🔴 The site does not answer"],
    ["🟢 Over: The site does not answer"],
  ]);
});

test("the daily message comes once and only if everything is fine", () => {
  assert.deepEqual(run([[0, fine], [5, fine]], 10), [["✅ Everything is fine"], []]);
  assert.deepEqual(run([[0, { known: true, problems: [game] }], [5, fine]], 10), [["🔴 The game does not answer"], ["🟢 Over: The game does not answer"]]);
});

test("the page of the server is read", () => {
  assert.deepEqual(plain(google([status([backup])]).look()), { known: true, problems: [backup] });
  assert.equal(google([status([], 10 * MINUTE)]).look().problems[0].id, "status");
  assert.equal(google(["<html>"]).look().problems[0].id, "status");
  assert.equal(google([502]).look().problems[0].text, "The site does not answer: code 502");
  assert.equal(google([]).look().problems[0].text, "The site does not answer: Address unavailable");
  assert.equal(google([502, status([])]).look().known, true); // the second attempt
});

test("setup finds the chat and turns on one schedule", () => {
  assert.throws(() => google([status([])]).setup(), /Write any message/);
  const g = google([status([])], [{ message: { chat: { id: 42 } } }]);
  g.setup();
  g.setup();
  assert.deepEqual(g.triggers, ["check 5"]);
  assert.deepEqual(g.sent[0], { chat_id: "42", text: "Durak online\nThe alerts are on. Everything is fine now" });
});

test("a message that Telegram has not accepted is sent again", () => {
  const g = google([status([game])]);
  g.properties.set("CHAT_ID", "42");
  g.telegram.code = 500;
  assert.throws(() => g.check(), /Telegram/);
  g.telegram.code = 200;
  g.check();
  g.check();
  assert.deepEqual(g.sent, [{ chat_id: "42", text: "Durak online\n🔴 The game does not answer" }]);
});
