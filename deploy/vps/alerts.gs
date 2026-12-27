// Reads the state of the game every 5 minutes and sends messages to Telegram. It works at Google (script.google.com),
// because the server may have no access to Telegram. How to turn it on: docs/MONITORING.md.
// Settings, in "Script properties": STATUS_URL, for example https://example.com/games/status, and BOT_TOKEN.

const REPEAT_CRITICAL = 60 * 60 * 1000;
const REPEAT_WARNING = 12 * REPEAT_CRITICAL;
/** The server writes its state every minute. */
const TOO_OLD = 5 * 60 * 1000;
/** The hour of the daily message, in the time zone of the script: without it silence would mean nothing. */
const DAILY_HOUR = 10;

/** Run it once by hand: it finds the chat, turns on the schedule and sends a message. */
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
  const { problems } = look();
  send(["The alerts are on. " + (problems.length ? "There are problems, the next message is about them" : "Everything is fine now")]);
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
  const url = PropertiesService.getScriptProperties().getProperty("STATUS_URL");
  let error = "";
  for (let attempt = 0; attempt < 3; attempt++) {
    if (attempt) Utilities.sleep(20000); // a short break in the network is not a reason to wake anybody up
    try {
      const response = UrlFetchApp.fetch(url, { muteHttpExceptions: true, followRedirects: false });
      if (response.getResponseCode() === 200) return read(response.getContentText(), Date.now());
      error = "code " + response.getResponseCode();
    } catch (e) {
      error = String(e.message).slice(0, 200);
    }
  }
  return { known: false, problems: [{ id: "site", critical: true, text: "The site does not answer: " + error }] };
}

/** known is false if the server has not told what works: then nothing is over. */
function read(text, now) {
  const broken = (why) => ({ known: false, problems: [{ id: "status", critical: true, text: why }] });
  try {
    const status = JSON.parse(text);
    if (now - status.time * 1000 > TOO_OLD) return broken("The server has stopped checking itself");
    return { known: true, problems: status.problems.map(({ id, critical, text }) => ({ id, critical, text })) };
  } catch (e) {
    return broken("The state of the server cannot be read");
  }
}

/** Compares what is seen with what has been sent. state is { day, sent: { id: { text, last } } }. */
function decide({ known, problems }, old, now, day, hour) {
  const messages = [];
  const before = old.sent || {};
  const sent = {};
  for (const { id, critical, text } of problems) {
    const last = before[id] && before[id].last;
    // A minute less, because the runs are not exactly on time
    const again = last && now - last >= (critical ? REPEAT_CRITICAL : REPEAT_WARNING) - 60000;
    if (!last || again) messages.push((critical ? "🔴 " : "🟡 ") + text + (again ? " (still)" : ""));
    sent[id] = { text, last: !last || again ? now : last };
  }
  for (const id of Object.keys(before)) {
    if (sent[id]) continue;
    // The site answers again, even if its state is not known; the rest stays until the server says that it is over
    if (known || id === "site") messages.push("🟢 Over: " + before[id].text);
    else sent[id] = before[id];
  }
  let lastDay = old.day;
  if (hour >= DAILY_HOUR && lastDay !== day) {
    lastDay = day;
    if (!Object.keys(sent).length) messages.push("✅ Everything is fine");
  }
  return { messages, state: { day: lastDay, sent } };
}

function send(messages) {
  const chat = PropertiesService.getScriptProperties().getProperty("CHAT_ID");
  telegram("sendMessage", { chat_id: chat, text: "Durak online\n" + messages.join("\n") });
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
