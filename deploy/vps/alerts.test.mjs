// node --test deploy/vps/alerts.test.mjs
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import vm from "node:vm";

const code = readFileSync(new URL("alerts.gs", import.meta.url), "utf8");
const MINUTE = 60_000;
const START = Date.parse("2026-12-27T12:00:00Z");
const KEY = "key-of-the-status";
const game = { id: "game", critical: true, text: "The game does not answer" };
const backup = { id: "backup", critical: false, text: "No backup" };
const crash = { id: "crash", critical: false, text: "A crash", value: 2 };
const down = { known: false, problems: [{ id: "site", critical: true, note: "Код ответа 502" }] };
const seen = (problems = [], rest = {}) => ({ known: true, problems, info: {}, ...rest });

/** 9 o'clock for the schedule, so that there is no daily summary; the real time in UTC for the messages. */
function formatDate(date, _zone, format) {
  const iso = new Date(date).toISOString();
  if (format === "yyyy-MM-dd H") return "2026-12-27 9";
  return format === "HH:mm" ? iso.slice(11, 16) : `${iso.slice(8, 10)}.${iso.slice(5, 7)} ${iso.slice(11, 16)}`;
}

/** The script with stand-ins for the services of Google. pages: answers of the site; a string is the page, a number a code. */
function google(pages = [], updates = []) {
  const properties = new Map([["STATUS_URL", "https://example.com/games/status"], ["STATUS_KEY", KEY], ["BOT_TOKEN", "secret"]]);
  const sent = [];
  const triggers = [];
  const answer = (code, text) => ({ getResponseCode: () => code, getContentText: () => text });
  const telegram = { code: 200 };
  const context = vm.createContext({
    PropertiesService: { getScriptProperties: () => ({ getProperty: (k) => properties.get(k) ?? null, setProperty: (k, v) => properties.set(k, v) }) },
    Utilities: { sleep() {}, formatDate },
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
        assert.equal(options.headers.Authorization, `Bearer ${KEY}`);
        const page = pages.length > 1 ? pages.shift() : pages[0];
        if (page === undefined) throw new Error("Address unavailable");
        return typeof page === "number" ? answer(page, "") : answer(200, page);
      },
    },
  });
  vm.runInContext(code, context);
  return { ...context, known: () => vm.runInContext("Object.keys(KNOWN)", context), properties, sent, triggers, telegram };
}

/** Results of the script are objects of another realm, which deepEqual does not accept. */
const plain = (value) => JSON.parse(JSON.stringify(value));
const status = (problems, age = 0, rest = {}) => JSON.stringify({ time: Math.floor((Date.now() - age) / 1000), problems, ...rest });

/** Runs decide for every [minute, what is seen] and returns the texts of the messages. */
function run(steps, hour = 9, state = {}) {
  const { decide } = google();
  return steps.map(([minute, what]) => {
    const result = decide(what, state, START + minute * MINUTE, "2026-12-27", hour);
    state = plain(result.state);
    return plain(result.messages).map(({ text }) => text);
  });
}

const GAME = "🔴 <b>Игра или её база не отвечает</b>";
const GAME_CHECK = "Проверить: <code>systemctl status cardsgo postgresql@16-main</code>";
const BACKUP = "🟡 <b>Нет бэкапа больше 26 часов</b>";
const BACKUP_CHECK = "Проверить: <code>systemctl start cardsgo-backup; journalctl -u cardsgo-backup -n 20</code>";

test("a problem is reported once, repeated with its duration and then over", () => {
  const both = seen([game, backup]);
  assert.deepEqual(run([[0, seen()], [5, both], [10, both], [65, both], [70, seen()], [75, seen()]]), [
    [],
    [`${GAME}\n${GAME_CHECK}`, `${BACKUP}\n${BACKUP_CHECK}`],
    [],
    [`${GAME}\nНачалось: 12:05, прошло 1 ч\n${GAME_CHECK}`],
    [
      "🟢 Закончилось: Игра или её база не отвечает\nДлилось 1 ч 5 мин (12:05–13:10)",
      "🟢 Закончилось: Нет бэкапа больше 26 часов\nДлилось 1 ч 5 мин (12:05–13:10)",
    ],
    [],
  ]);
});

test("a warning is repeated every 12 hours", () => {
  const what = seen([backup]);
  assert.deepEqual(run([[0, what], [700, what], [720, what]]).map((texts) => texts.length), [1, 0, 1]);
});

test("what happens at a moment has no duration", () => {
  assert.deepEqual(run([[0, seen([crash])], [35, seen()]])[1], ["🟢 Больше не повторяется: Игра упала и запущена снова"]);
});

test("nothing is over while the server is silent", () => {
  const texts = run([[0, seen([backup])], [5, down], [10, seen([backup])]]);
  assert.deepEqual(texts[1], ["🔴 <b>Сайт не отвечает</b>\nКод ответа 502\nПроверить: <code>systemctl status nginx</code>"]);
  assert.deepEqual(texts[2], ["🟢 Закончилось: Сайт не отвечает\nДлилось 5 мин (12:05–12:10)"]);
});

test("the state of the previous version of the script is understood", () => {
  const old = { day: "2026-12-27", sent: { game: { text: "The game does not answer", last: START }, new: { text: "Something", last: START } } };
  assert.deepEqual(run([[5, seen()]], 9, old), [[
    "🟢 Закончилось: Игра или её база не отвечает\nДлилось 5 мин (12:00–12:05)",
    "🟢 Закончилось: Something\nДлилось 5 мин (12:00–12:05)",
  ]]);
});

test("only critical messages have a sound", () => {
  const { decide } = google();
  const loud = (what, state = {}) => plain(decide(what, state, START, "2026-12-27", 9).messages).map((message) => message.loud);
  assert.deepEqual(loud(seen([game, backup])), [true, false]);
  assert.deepEqual(loud(seen([], { update: { time: 2, result: "installed", version: "a" } }), { update: 1 }), [false]);
  assert.deepEqual(loud(seen([], { update: { time: 2, result: "returned", version: "a" } }), { update: 1 }), [true]);
});

test("an update is reported once, but not an old one", () => {
  const update = (time, result) => seen([], { update: { time, result, version: "a1b2c3d Change <b>" } });
  assert.deepEqual(run([[0, update(1, "installed")], [5, update(2, "installed")], [10, down], [15, update(2, "installed")], [20, update(3, "returned")]]).map((t) => t.filter((x) => x.includes("Верси") || x.includes("верси"))), [
    [],
    ["🚀 Установлена новая версия\nВерсия: a1b2c3d Change &lt;b&gt;"],
    [],
    [],
    ["🔴 Обновление не удалось, возвращена прежняя версия\nВерсия: a1b2c3d Change &lt;b&gt;"],
  ]);
  // The first update of a server that has not had any
  assert.equal(run([[0, seen()], [5, update(1, "installed")]])[1].length, 1);
});

test("the daily summary comes once, with the numbers", () => {
  const what = seen([], {
    info: {
      running: true, database: true, started: START / 1000 - 3 * 86400, version: "a1b2c3d Change", disk_free: 54, memory_free: 62,
      backup_time: START / 1000 - 6 * 3600, backup_size: 12 * 1024 * 1024, games_active: 3, connections: 8,
    },
    stats: {
      day: { games: 40, give_up: 4, missed_turns: 2, players: 11, new_users: 5 },
      before: { games: 30, give_up: 0, missed_turns: 0, players: 9, new_users: 0 },
    },
  });
  assert.deepEqual(run([[0, what], [5, what]], 10), [[[
    "✅ <b>Сводка за сутки: всё работает</b>",
    "Партии: 40 (днём ранее 30)",
    "Сдались: 10% · Пропустили ходы: 5%",
    "Игроки: 11 (9) · Новые: 5 (0)",
    "Партий сейчас: 3 · соединений: 8",
    "Свободно: диск 54% · память 62%",
    "Бэкап: 6 ч назад, 12.0 МБ",
    "Версия: a1b2c3d Change",
    "Работает без перезапуска: 3 д",
  ].join("\n")], []]);
});

test("the summary comes with problems too, and without the numbers that are not known", () => {
  assert.deepEqual(run([[0, down]], 10)[0][1], "⚠️ <b>Сводка за сутки: есть проблемы</b>\n• Сайт не отвечает, уже меньше минуты\nДанных с сервера сейчас нет");
  const { decide } = google();
  const past = [
    { title: "Old", from: START - 1500 * MINUTE, to: START - 1441 * MINUTE },
    { title: "Recent", from: START - 85 * MINUTE, to: START - 60 * MINUTE },
  ];
  const { messages } = decide(seen([], { stats: null }), { past }, START, "2026-12-27", 10);
  assert.equal(messages[0].text, "✅ <b>Сводка за сутки: всё работает</b>\nЗакончившиеся проблемы: 1\n• Recent, 25 мин");
});

test("a day without games has no percents", () => {
  const none = { games: 0, give_up: 0, missed_turns: 0, players: 0, new_users: 0 };
  assert.doesNotMatch(run([[0, seen([], { stats: { day: none, before: none } })]], 10)[0][0], /NaN|Сдались/);
});

test("the page of the server is read", () => {
  const note = (pages) => google(pages).look().problems[0].note;
  assert.deepEqual(plain(google([status([backup])]).look().problems), [{ id: "backup", critical: false, text: "No backup", note: "" }]);
  assert.equal(note([status([crash])]), "Перезапусков: 2");
  assert.equal(note([status([{ ...crash, value: null }])]), "");
  assert.equal(note([status([game], 0, { info: { running: true, database: false } })]), "Сервис: работает · База: не работает");
  assert.equal(note([status([], 10 * MINUTE)]), "Последняя проверка была 10 мин назад");
  assert.equal(google(["<html>"]).look().problems[0].id, "status");
  assert.equal(note([502]), "Код ответа 502");
  assert.equal(note([404]), "Код ответа 404: проверьте STATUS_URL и STATUS_KEY");
  assert.equal(note([]), "Address unavailable");
  assert.equal(google([502, status([])]).look().known, true); // the second attempt
});

test("setup finds the chat, turns on one schedule and sends the summary", () => {
  assert.throws(() => google([status([])]).setup(), /Write any message/);
  const g = google([status([])], [{ message: { chat: { id: 42 } } }]);
  g.setup();
  g.setup();
  assert.deepEqual(g.triggers, ["check 5"]);
  assert.deepEqual(g.sent[0], {
    chat_id: "42",
    text: "<b>Cards for Two</b>\n\n🔔 Оповещения включены\n\n✅ <b>Сводка за сутки: всё работает</b>",
    parse_mode: "HTML",
    disable_notification: true,
  });
});

test("a message that Telegram has not accepted is sent again", () => {
  const g = google([status([game])]);
  g.properties.set("CHAT_ID", "42");
  g.telegram.code = 500;
  assert.throws(() => g.check(), /Telegram/);
  g.telegram.code = 200;
  g.check();
  g.check();
  assert.equal(g.sent.length, 1);
  assert.equal(g.sent[0].disable_notification, false);
  assert.match(g.sent[0].text, /Игра или её база не отвечает/);
});

test("every problem of monitor.sh has a text in the script", () => {
  const monitor = readFileSync(new URL("monitor.sh", import.meta.url), "utf8");
  const ids = [...monitor.matchAll(/\bproblem ([a-z_]+) (?:true|false) /g)].map((match) => match[1]);
  assert.ok(ids.length > 8);
  const known = google().known();
  assert.deepEqual(ids.filter((id) => !known.includes(id)), []);
});
