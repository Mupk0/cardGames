// Reads the state of the game every 5 minutes and sends messages to Telegram. It works at Google (script.google.com),
// because the server may have no access to Telegram. How to turn it on: docs/MONITORING.md.
// Settings, in "Script properties": STATUS_URL, for example https://example.com/games/status, STATUS_KEY and BOT_TOKEN.
// The messages are in Russian, as the owner of the game reads them.

const MINUTE = 60 * 1000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;
const REPEAT_CRITICAL = HOUR;
const REPEAT_WARNING = 12 * HOUR;
/** The server writes its state every minute. */
const TOO_OLD = 5 * MINUTE;
/** The hour of the daily summary, in the time zone of the script: without it silence would mean nothing. */
const DAILY_HOUR = 10;
/** How many past problems the summary lists and the script remembers: the place for the state is limited. */
const SHOWN_PROBLEMS = 5;
const KEPT_PROBLEMS = 30;

/**
 * The problems by their ids in monitor.sh. note gets the number of the problem and the info of the server.
 * once: it happens at a moment, so it has no duration.
 */
const KNOWN = {
  site: { title: "Сайт не отвечает", check: "systemctl status nginx" },
  status: { title: "Сервер перестал проверять себя", check: "systemctl status cardsgo-monitor.timer" },
  game: {
    title: "Игра или её база не отвечает",
    note: (_, info) => `Сервис: ${works(info.running)} · База: ${works(info.database)}`,
    check: "systemctl status cardsgo postgresql@16-main",
  },
  saves: { title: "Не удалось сохранить партию", once: true, note: (n) => `Ошибок: ${n}`, check: 'journalctl -u cardsgo -o cat | grep -E "Error saving|Error ending|Error trying"' },
  stuck: { title: "Сервер не сходил за игрока, чьё время вышло", note: (n) => `Партий: ${n}`, check: "journalctl -u cardsgo -n 100" },
  panic: { title: "Ошибка в коде сервера", once: true, note: (n) => `Сколько раз: ${n}`, check: 'journalctl -u cardsgo -o cat | grep -A 30 "Panic recovered"' },
  mail: { title: "Письмо не отправлено", once: true, note: (n) => `Писем: ${n}`, check: 'journalctl -u cardsgo -o cat | grep "Could not send a password"' },
  crash: { title: "Игра упала и запущена снова", once: true, note: (n) => `Перезапусков: ${n}`, check: "journalctl -u cardsgo -n 100" },
  disk: { title: "Диск почти заполнен", note: (n) => `Свободно ${n}%`, check: "du -xh / --max-depth=3 | sort -rh | head" },
  disk_low: { title: "На диске мало места", note: (n) => `Свободно ${n}%`, check: "du -xh / --max-depth=3 | sort -rh | head" },
  memory: { title: "Мало свободной памяти", note: (n) => `Свободно ${n}% вместе с подкачкой`, check: "free -h; systemctl status cardsgo" },
  backup: { title: "Нет бэкапа больше 26 часов", check: "systemctl start cardsgo-backup; journalctl -u cardsgo-backup -n 20" },
};

const UPDATES = {
  installed: { icon: "🚀", text: "Установлена новая версия" },
  returned: { icon: "🔴", text: "Обновление не удалось, возвращена прежняя версия", failed: true },
  untouched: { icon: "🔴", text: "Обновление не удалось, игра продолжает работать на прежней версии", failed: true },
  down: { icon: "🔴", text: "Обновление не удалось, и прежней версии нет: игра не работает", failed: true },
};

/** Run it once by hand: it finds the chat, turns on the schedule and sends the summary. */
function setup() {
  const properties = PropertiesService.getScriptProperties();
  if (!properties.getProperty("CHAT_ID")) {
    const chats = telegram("getUpdates", {}).result.map((update) => update.message && update.message.chat.id);
    const chat = chats.filter(Boolean).pop();
    if (!chat) throw new Error("Write any message to the bot in Telegram and run setup again");
    properties.setProperty("CHAT_ID", String(chat));
  }
  ScriptApp.getProjectTriggers().forEach((trigger) => ScriptApp.deleteTrigger(trigger));
  ScriptApp.newTrigger("check").timeBased().everyMinutes(5).create();
  const seen = look();
  const now = Date.now();
  const open = seen.problems.map((problem) => ({ title: title(problem), since: now }));
  send([{ text: "🔔 Оповещения включены" }, { text: summary(seen, open, [], now) }]);
}

/** Runs on schedule. If it fails, the state is not saved and the next run sends the messages; Google writes an email. */
function check() {
  const properties = PropertiesService.getScriptProperties();
  const now = new Date();
  const [day, hour] = Utilities.formatDate(now, Session.getScriptTimeZone(), "yyyy-MM-dd H").split(" ");
  const old = JSON.parse(properties.getProperty("STATE") || "{}");
  const { messages, state } = decide(look(), old, now.getTime(), day, Number(hour));
  if (messages.length) send(messages);
  properties.setProperty("STATE", JSON.stringify(state));
}

function look() {
  const properties = PropertiesService.getScriptProperties();
  const options = {
    muteHttpExceptions: true,
    followRedirects: false,
    headers: { Authorization: "Bearer " + properties.getProperty("STATUS_KEY") },
  };
  let error = "";
  for (let attempt = 0; attempt < 3; attempt++) {
    if (attempt) Utilities.sleep(20000); // a short break in the network is not a reason to wake anybody up
    try {
      const response = UrlFetchApp.fetch(properties.getProperty("STATUS_URL"), options);
      const code = response.getResponseCode();
      if (code === 200) return read(response.getContentText(), Date.now());
      error = "Код ответа " + code + (code === 404 ? ": проверьте STATUS_URL и STATUS_KEY" : "");
    } catch (e) {
      error = String(e.message).slice(0, 200);
    }
  }
  return { known: false, problems: [{ id: "site", critical: true, note: error }] };
}

/** known is false if the server has not told what works: then nothing is over. An older server sends only problems. */
function read(text, now) {
  const broken = (note) => ({ known: false, problems: [{ id: "status", critical: true, note }] });
  try {
    const status = JSON.parse(text);
    const age = now - status.time * 1000;
    if (age > TOO_OLD) return broken("Последняя проверка была " + duration(age) + " назад");
    const info = status.info || {};
    const problems = status.problems.map(({ id, critical, text, value }) => {
      const { note } = KNOWN[id] || {};
      // Only the game has a note without a number
      const has = note && (id === "game" ? status.info : isNumber(value));
      return { id, critical, text, note: has ? note(value, info) : "" };
    });
    return { known: true, problems, info, stats: status.stats, update: status.update };
  } catch (e) {
    return broken("Ответ сервера не удалось прочитать");
  }
}

/**
 * Compares what is seen with what has been sent. A message is { text, loud }.
 * state is { day, sent: { id: { title, critical, since, last } }, past: [{ title, from, to }], update }.
 */
function decide(seen, old, now, day, hour) {
  const messages = [];
  const before = {};
  // An older version of the script has saved { text, last }
  for (const [id, was] of Object.entries(old.sent || {})) before[id] = { title: title({ id, text: was.text }), since: was.last, ...was };
  const sent = {};
  const past = (old.past || []).filter(({ to }) => now - to < DAY);
  for (const problem of seen.problems) {
    const { id, critical } = problem;
    const last = before[id] && before[id].last;
    const since = last ? before[id].since : now;
    // A minute less, because the runs are not exactly on time
    const again = last && now - last >= (critical ? REPEAT_CRITICAL : REPEAT_WARNING) - MINUTE;
    if (!last || again) messages.push({ text: alarm(problem, since, now), loud: critical });
    sent[id] = { title: title(problem), critical, since, last: !last || again ? now : last };
  }
  for (const id of Object.keys(before)) {
    if (sent[id]) continue;
    // The site answers again, even if its state is not known; the rest stays until the server says that it is over
    if (seen.known || id === "site") {
      const { since, critical } = before[id];
      const ended = { title: before[id].title, from: since, to: now, once: isOnce(id) };
      messages.push({ text: over(ended), loud: critical });
      past.push(ended);
    } else sent[id] = before[id];
  }
  let update = old.update;
  if (seen.known) {
    const time = seen.update ? seen.update.time : 0;
    // Without a remembered time the script has just been turned on, and the update is old news
    if (update !== undefined && time > update) messages.push(updated(seen.update));
    update = time;
  }
  let lastDay = old.day;
  if (hour >= DAILY_HOUR && lastDay !== day) {
    lastDay = day;
    messages.push({ text: summary(seen, Object.values(sent), past, now) });
  }
  return { messages, state: { day: lastDay, sent, past: past.slice(-KEPT_PROBLEMS), update } };
}

function title({ id, text }) {
  return KNOWN[id] ? KNOWN[id].title : text;
}

function isOnce(id) {
  return Boolean(KNOWN[id] && KNOWN[id].once);
}

function alarm(problem, since, now) {
  const { check } = KNOWN[problem.id] || {};
  return lines([
    `${problem.critical ? "🔴" : "🟡"} <b>${escape(title(problem))}</b>`,
    now > since && `Началось: ${clock(since, now)}, прошло ${duration(now - since)}`,
    problem.note && escape(problem.note),
    check && `Проверить: <code>${escape(check)}</code>`,
  ]);
}

function over({ title, from, to, once }) {
  if (once) return `🟢 Больше не повторяется: ${escape(title)}`;
  return `🟢 Закончилось: ${escape(title)}\nДлилось ${duration(to - from)} (${clock(from, to)}–${clock(to, to)})`;
}

function updated({ result, version }) {
  const { icon, text, failed } = UPDATES[result] || { icon: "ℹ️", text: "Обновление: " + result };
  return { text: lines([`${icon} ${escape(text)}`, version && `Версия: ${escape(version)}`]), loud: Boolean(failed) };
}

function summary({ known, info = {}, stats }, open, past, now) {
  const number = (n, text) => isNumber(n) && text;
  return lines([
    open.length ? "⚠️ <b>Сводка за сутки: есть проблемы</b>" : "✅ <b>Сводка за сутки: всё работает</b>",
    ...open.map(({ title, since }) => `• ${escape(title)}, уже ${duration(now - since)}`),
    !known && "Данных с сервера сейчас нет",
    ...(stats && stats.day && stats.before ? played(stats.day, stats.before) : []),
    list([
      number(info.games_active, `Партий сейчас: ${info.games_active}`),
      number(info.connections, `соединений: ${info.connections}`),
    ]),
    list([
      number(info.disk_free, `Свободно: диск ${info.disk_free}%`),
      number(info.memory_free, `память ${info.memory_free}%`),
    ]),
    number(info.backup_time, `Бэкап: ${duration(now - info.backup_time * 1000)} назад, ${size(info.backup_size)}`),
    info.version && `Версия: ${escape(info.version)}`,
    info.running && number(info.started, `Работает без перезапуска: ${duration(now - info.started * 1000)}`),
    past.length > 0 && `Закончившиеся проблемы: ${past.length}`,
    ...past.slice(-SHOWN_PROBLEMS).map(({ title, from, to, once }) => `• ${escape(title)}${once ? "" : ", " + duration(to - from)}`),
    past.length > SHOWN_PROBLEMS && `Показаны последние ${SHOWN_PROBLEMS}`,
  ]);
}

/** The numbers of the last 24 hours, and in brackets those of the 24 hours before. */
function played(day, before) {
  const percent = (n) => Math.round((100 * n) / day.games) + "%";
  return [
    `Партии: ${day.games} (днём ранее ${before.games})`,
    day.games > 0 && `Сдались: ${percent(day.give_up)} · Пропустили ходы: ${percent(day.missed_turns)}`,
    `Игроки: ${day.players} (${before.players}) · Новые: ${day.new_users} (${before.new_users})`,
  ];
}

function lines(parts) {
  return parts.filter(Boolean).join("\n");
}

function list(parts) {
  return parts.filter(Boolean).join(" · ");
}

function isNumber(value) {
  return typeof value === "number";
}

function works(value) {
  return value ? "работает" : "не работает";
}

function duration(ms) {
  const minutes = Math.max(0, Math.round(ms / MINUTE));
  if (minutes < 1) return "меньше минуты";
  const [days, hours, rest] = [Math.floor(minutes / 1440), Math.floor((minutes % 1440) / 60), minutes % 60];
  if (days) return `${days} д` + (hours ? ` ${hours} ч` : "");
  if (hours) return `${hours} ч` + (rest ? ` ${rest} мин` : "");
  return `${rest} мин`;
}

function size(bytes) {
  return bytes < 1024 * 1024 ? `${Math.ceil(bytes / 1024)} КБ` : `${(bytes / 1024 / 1024).toFixed(1)} МБ`;
}

/** The time of the day, with the date if it is not of the last 24 hours. */
function clock(time, now) {
  return Utilities.formatDate(new Date(time), Session.getScriptTimeZone(), now - time < DAY ? "HH:mm" : "dd.MM HH:mm");
}

function escape(text) {
  return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
}

/** Without sound, unless something critical has begun or is over. */
function send(messages) {
  const chat = PropertiesService.getScriptProperties().getProperty("CHAT_ID");
  telegram("sendMessage", {
    chat_id: chat,
    text: "<b>Cards for Two</b>\n\n" + messages.map(({ text }) => text).join("\n\n"),
    parse_mode: "HTML",
    disable_notification: !messages.some(({ loud }) => loud),
  });
}

function telegram(method, payload) {
  const token = PropertiesService.getScriptProperties().getProperty("BOT_TOKEN");
  const response = UrlFetchApp.fetch("https://api.telegram.org/bot" + token + "/" + method, {
    method: "post",
    contentType: "application/json",
    payload: JSON.stringify(payload),
    muteHttpExceptions: true, // the text of the exception would have the token
  });
  if (response.getResponseCode() !== 200) throw new Error("Telegram: " + response.getContentText().slice(0, 300));
  return JSON.parse(response.getContentText());
}
