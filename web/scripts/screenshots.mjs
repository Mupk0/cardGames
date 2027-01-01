// Takes pictures of all the screens and states of the game: `make screenshots`, see "Screenshots" in README.md.
//
// Two browsers play real games on temporary servers with temporary databases, which are deleted at the end.
// DATABASE_URL only says where PostgreSQL is: the database in it is not changed.
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { chromium } from "@playwright/test";

const ROOT = fileURLToPath(new URL("../..", import.meta.url));
// READMEs are in English: the pictures for them are taken apart from the others and copied to docs/images
const FOR_README = process.env.README_IMAGES === "1";
const OUT = join(ROOT, "screenshots", FOR_README ? "en" : "");
const README_IMAGES = [
  { device: "desktop", shot: "game-defend-several", file: "game-desktop.webp", width: 1600 },
  { device: "mobile", shot: "lobby", file: "lobby-phone.webp", width: 780 },
  { device: "mobile", shot: "game-defend-several", file: "game-phone.webp", width: 780 },
  { device: "mobile", shot: "result-won", file: "result-phone.webp", width: 780 },
  { device: "mobile", shot: "twenty-one-middle", file: "twenty-one-phone.webp", width: 780 },
  { device: "mobile", shot: "uno-turn", file: "uno-phone.webp", width: 780 },
  { device: "mobile", shot: "poker-turn", file: "poker-phone.webp", width: 780 },
];
const PASSWORD = "screenshots-1";

const DEVICES = {
  desktop: {
    names: ["Anna", "Boris", "Viktor"],
    twentyOneNames: ["Olga", "Pavel"],
    unoNames: ["Nina", "Gleb"],
    pokerNames: ["Daria", "Fedor"],
    context: { viewport: { width: 1280, height: 720 }, deviceScaleFactor: 2 },
    overview: { columns: 3, width: 640, perPage: 12 },
  },
  mobile: {
    names: ["Elena", "Denis", "Maxim"],
    twentyOneNames: ["Irina", "Roman"],
    unoNames: ["Vera", "Artem"],
    pokerNames: ["Alisa", "Timur"],
    context: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 3, isMobile: true, hasTouch: true },
    overview: { columns: 8, width: 300, perPage: 24 },
  },
};

// The number of a file is its place here, so it does not depend on the course of the game
const SHOTS = [
  "auth-start", "auth-login", "auth-register", "auth-register-errors", "auth-login-wrong-password", "auth-forgot-password",
  "auth-new-password", "invite-guest-signin",
  "guest-lobby", "guest-menu", "guest-account", "guest-result",
  "lobby", "game-page", "player-menu", "my-games", "settings", "rules", "history-empty", "watch-kinds", "watch-list-empty", "invite-host", "search",
  "game-trump-call", "game-attack", "game-waiting", "game-attack-selected", "game-opponent-selected-face-down",
  "game-defend", "game-opponent-defends", "game-defend-several", "game-defend-ready", "game-defend-must-pick-up", "game-all-beaten",
  "game-throw-in", "game-table-full", "game-middle", "game-deck-empty", "game-opponent-no-cards",
  "game-menu", "game-info", "give-up-dialog", "game-four-colors",
  "missed-turn", "missed-turn-last-warning", "watch-list", "watch-game", "watch-result",
  "result-won", "result-lost", "result-gave-up", "result-draw",
  "rematch-waiting", "rematch-offered", "lobby-rematch-notice", "rematch-refused",
  "history", "leaderboard", "lobby-english", "connection-lost",
  "lobby-light", "game-light",
  "twenty-one-lobby", "twenty-one-rules", "twenty-one-invite", "twenty-one-search",
  "twenty-one-turn", "twenty-one-waiting", "twenty-one-middle", "twenty-one-light", "twenty-one-complete", "twenty-one-deal-end",
  "twenty-one-info", "twenty-one-result-won", "twenty-one-result-lost", "twenty-one-history",
  "uno-lobby", "uno-rules", "uno-turn", "uno-waiting", "uno-light", "uno-colors", "uno-drawn", "uno-last-card",
  "uno-result-won", "uno-result-lost",
  "poker-lobby", "poker-rules", "poker-start", "poker-turn", "poker-waiting", "poker-light", "poker-raise", "poker-all-in", "poker-showdown", "poker-fold",
  "poker-result-won", "poker-result-lost",
];

const fileName = (shot) => `${String(SHOTS.indexOf(shot) + 1).padStart(2, "0")}-${shot}.png`;
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/** Things to undo at the end, also after a failure or Ctrl+C. */
const cleanups = [];
function cleanUp() {
  while (cleanups.length > 0) {
    try {
      cleanups.pop()();
    } catch (e) {
      console.error(`Clean-up failed: ${e.message}`);
    }
  }
}

function freePort() {
  return new Promise((resolve, reject) => {
    const probe = createServer();
    probe.once("error", reject);
    probe.listen(0, "127.0.0.1", () => {
      const { port } = probe.address();
      probe.close(() => resolve(port));
    });
  });
}

/** Starts a server with its own empty database and returns its address. */
async function startServer(binary, device) {
  const admin = process.env.DATABASE_URL;
  const name = `cardsgo_screenshots_${device}_${process.pid}`;
  const sql = (text) => execFileSync("psql", [admin, "-qc", text], { stdio: ["ignore", "ignore", "inherit"] });
  sql(`CREATE DATABASE ${name}`);
  cleanups.push(() => sql(`DROP DATABASE ${name} WITH (FORCE)`));
  const url = new URL(admin);
  url.pathname = `/${name}`;
  execFileSync("make", ["migrate", `DATABASE_URL=${url}`], { cwd: ROOT, stdio: ["ignore", "ignore", "inherit"] });

  const base = `http://127.0.0.1:${await freePort()}`;
  const server = spawn(binary, {
    cwd: ROOT, // it serves web/dist
    env: {
      ...process.env,
      ENV: "",
      ENVIRONMENT: "",
      DATABASE_URL: String(url),
      HTTP_ADDR: new URL(base).host,
      ALLOWED_ORIGINS: base,
      TRUST_PROXY: "1", // every player has their own address
      METRICS_ADDR: "",
      LOG_LEVEL: "error",
    },
    stdio: ["ignore", "inherit", "inherit"],
  });
  cleanups.push(() => server.kill());
  for (let i = 0; i < 100; i++) {
    if (server.exitCode !== null) break;
    if (await fetch(`${base}/health`).then((r) => r.ok, () => false)) return base;
    await wait(100);
  }
  throw new Error(`The server for ${device} has not started`);
}

async function capture(browser, base, device) {
  const { names, twentyOneNames, unoNames, pokerNames, context: contextOptions } = DEVICES[device];
  const dir = join(OUT, device);
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });

  const taken = new Set();
  /** Waits for the end of the animations and, unless they are the subject, of the messages. */
  async function shot(page, name, { delay = 900, messages = false } = {}) {
    if (!SHOTS.includes(name)) throw new Error(`"${name}" is not in SHOTS`);
    if (taken.has(name)) return;
    taken.add(name);
    if (!messages) await page.waitForFunction(() => !document.querySelector(".toast"), null, { timeout: 12_000 });
    await wait(delay);
    await page.screenshot({ path: join(dir, fileName(name)) });
  }

  async function shotInLight(page, name) {
    const setTheme = (theme) =>
      page.evaluate((choice) => document.querySelector(`[data-theme-choice="${choice}"]`).click(), theme);
    await setTheme("light");
    await shot(page, name, { delay: 400 });
    await setTheme("dark");
  }

  let visitors = 0;
  async function open(url = base) {
    const context = await browser.newContext({
      ...contextOptions,
      locale: FOR_README ? "en-US" : "ru-RU",
      extraHTTPHeaders: { "X-Forwarded-For": `10.0.0.${++visitors}` },
    });
    const page = await context.newPage();
    page.setDefaultTimeout(15_000);
    await page.goto(url);
    return page;
  }
  const connected = (page) => page.waitForSelector(".app-header:not(.app-header--offline) #userInfo:not(.hidden)");
  async function register(page, name) {
    await page.click("#startRegisterBtn:visible, #openRegisterBtn:visible");
    await page.fill("#regUsername", name);
    await page.fill("#regEmail", `${name}@example.com`);
    await page.fill("#regPassword", PASSWORD);
    await page.click("#registerBtn");
    await connected(page);
  }
  const openMenu = (page) => page.click("#userInfo summary:visible, #gameMenu summary:visible"); // one menu at the table
  async function choose(page, item) {
    await openMenu(page);
    await page.click(`#${item}Btn`);
  }
  async function openHistory(page, kind) {
    await choose(page, "history");
    await page.click(`#userStatsRows [data-kind="${kind}"]`);
  }
  const openGamePage = (page) => page.click('#gameChoiceButtons [data-kind="durak"]');
  async function setLanguage(page, locale) {
    await choose(page, "settings");
    await page.click(`#settingsDialog [data-locale="${locale}"]`);
    await page.click("#settingsCloseBtn");
  }
  async function chooseInGame(page, button) {
    await page.click("#gameMenu summary");
    await page.click(button);
  }
  const gameBegins = (pages) =>
    Promise.all(
      pages.map((page) =>
        page.waitForFunction(
          () => document.querySelectorAll("#hand .card").length >= 6 && document.querySelector("#gameResult.hidden"),
          null,
          { timeout: 25_000 }
        )
      )
    );

  async function captureTwentyOne() {
    const pages = [];
    for (const name of twentyOneNames) {
      const page = await open();
      await register(page, name);
      await page.locator("#gameChoiceButtons button").nth(1).click();
      pages.push(page);
    }
    const [host, other] = pages;
    await shot(host, "twenty-one-lobby", { delay: 1500 });
    await host.click("#rulesBtn");
    await shot(host, "twenty-one-rules");
    await host.keyboard.press("Escape");
    await host.click("#inviteBtn");
    await host.waitForFunction(() => document.querySelector("#inviteLink").value);
    await shot(host, "twenty-one-invite");
    await host.click("#cancelInviteBtn");
    await host.click("#searchBtn");
    await wait(1500);
    await shot(host, "twenty-one-search");
    await other.click("#searchBtn");
    for (const page of pages) {
      await page.waitForFunction(() => document.querySelectorAll("#hand .card").length === 2, null, { timeout: 25_000 });
    }
    await wait(1500);
    await playTwentyOne(pages, shot, shotInLight);

    const hostLost = await host.locator('#gameResult[data-outcome="lost"]').count();
    const [loser, winner] = hostLost ? pages : [other, host];
    await shot(winner, "twenty-one-result-won", { delay: 3000 });
    await shot(loser, "twenty-one-result-lost");
    await winner.click("#closeResultBtn");
    await openHistory(winner, "twenty_one");
    await shot(winner, "twenty-one-history");
    for (const page of pages) await page.context().close();
  }

  async function captureUno() {
    const pages = [];
    for (const name of unoNames) {
      const page = await open();
      await register(page, name);
      await page.click('#gameChoiceButtons [data-kind="uno"]');
      pages.push(page);
    }
    const [first, second] = pages;
    await shot(first, "uno-lobby", { delay: 1500 });
    await first.click("#rulesBtn");
    await shot(first, "uno-rules");
    await first.keyboard.press("Escape");
    for (const page of pages) await page.click("#searchBtn");
    for (const page of pages) {
      await page.waitForFunction(() => document.querySelectorAll("#hand .card").length >= 7, null, { timeout: 25_000 });
    }
    await wait(1500);
    await playUno(pages, shot, shotInLight);

    const firstLost = await first.locator('#gameResult[data-outcome="lost"]').count();
    const [loser, winner] = firstLost ? pages : [second, first];
    await shot(winner, "uno-result-won", { delay: 3000 });
    await shot(loser, "uno-result-lost");
    for (const page of pages) await page.context().close();
  }

  async function capturePoker() {
    const pages = [];
    for (const name of pokerNames) {
      const page = await open();
      await register(page, name);
      await page.click('#gameChoiceButtons [data-kind="poker"]');
      pages.push(page);
    }
    const [first, second] = pages;
    await shot(first, "poker-lobby", { delay: 1500 });
    await first.click("#rulesBtn");
    await shot(first, "poker-rules");
    await first.keyboard.press("Escape");
    for (const page of pages) await page.click("#searchBtn");
    for (const page of pages) await page.waitForSelector("#hand .card", { timeout: 25_000 });
    await wait(1500);
    await playPoker(pages, shot, shotInLight);

    const firstLost = await first.locator('#gameResult[data-outcome="lost"]').count();
    const [loser, winner] = firstLost ? pages : [second, first];
    await shot(winner, "poker-result-won", { delay: 3000 });
    await shot(loser, "poker-result-lost");
    for (const page of pages) await page.context().close();
  }

  // ---- Sign-in and the lobby
  const first = await open();
  const second = await open();
  const players = [first, second];
  await shot(first, "auth-start", { delay: 1500 });
  await first.click("#startLoginBtn");
  await shot(first, "auth-login");
  await first.click("#openRegisterBtn");
  await shot(first, "auth-register");
  await first.fill("#regUsername", "ан");
  await first.fill("#regPassword", "123");
  await first.click("#registerBtn");
  await shot(first, "auth-register-errors");
  await first.click("#openLoginBtn");
  await first.fill("#loginUsername", "nobody_here");
  await first.fill("#loginPassword", "wrong-password");
  await first.click("#loginBtn");
  await first.waitForSelector(".toast-error");
  await shot(first, "auth-login-wrong-password", { delay: 500, messages: true });
  await first.click("#openForgotBtn");
  await first.fill("#forgotEmail", "nobody@example.com");
  await first.click("#forgotBtn");
  await first.waitForSelector("#forgotSent:not(.hidden)");
  await shot(first, "auth-forgot-password");
  await first.goto(`${base}/#reset=example`);
  await first.waitForSelector("#resetForm:not(.hidden)");
  await shot(first, "auth-new-password");
  await first.goto(base);
  await first.reload();
  await register(first, names[0]);
  await register(second, names[1]);

  await shot(first, "lobby", { delay: 1500 });
  await shotInLight(first, "lobby-light");
  await openGamePage(first);
  await shot(first, "game-page");
  await first.click("#rulesBtn");
  await shot(first, "rules");
  await first.keyboard.press("Escape");
  await openMenu(first);
  await shot(first, "player-menu");
  await first.keyboard.press("Escape");
  for (const [item, name] of [["settings", "settings"], ["history", "my-games"], ["watch", "watch-kinds"]]) {
    await choose(first, item);
    await shot(first, name);
    await first.keyboard.press("Escape");
  }
  await choose(first, "watch");
  await first.locator('#watchKinds [data-kind="durak"]').click();
  await shot(first, "watch-list-empty");
  await first.keyboard.press("Escape");
  await openHistory(first, "durak");
  await shot(first, "history-empty");
  await first.keyboard.press("Escape");
  await openGamePage(second);
  await first.click("#inviteBtn");
  await first.waitForFunction(() => document.querySelector("#inviteLink").value);
  await shot(first, "invite-host");
  const guest = await open(await first.inputValue("#inviteLink"));
  await shot(guest, "invite-guest-signin", { delay: 1500 });
  await guest.context().close();
  await first.click("#cancelInviteBtn");

  const visitor = await open();
  await visitor.click("#guestBtn");
  await connected(visitor);
  await shot(visitor, "guest-lobby", { delay: 1500 });
  await openMenu(visitor);
  await shot(visitor, "guest-menu");
  await visitor.click("#menuUpgradeBtn");
  await shot(visitor, "guest-account");
  await visitor.keyboard.press("Escape");
  await openGamePage(visitor);
  await visitor.click("#playBotBtn");
  await visitor.waitForSelector("#hand .card");
  await visitor.click("#gameMenu summary");
  await visitor.click("#giveUpBtn");
  await visitor.click("#giveUpConfirmBtn");
  await visitor.waitForSelector("#gameResult:not(.hidden)");
  await shot(visitor, "guest-result", { delay: 1000 });
  await visitor.context().close();

  // ---- The first game is played to the end
  await first.click("#searchBtn");
  await wait(3000);
  await shot(first, "search");
  await second.click("#searchBtn");
  await first.waitForSelector(".trump-call", { timeout: 20_000 });
  await shot(first, "game-trump-call", { delay: 700, messages: true });
  await gameBegins(players);
  await playToTheEnd(players, shot);

  const firstLost = await first.locator('#gameResult[data-outcome="lost"]').count();
  const [loser, winner] = firstLost ? players : [second, first];
  await shot(winner, "result-won", { delay: 3000 });
  await shot(loser, "result-lost");
  await loser.click("#rematchBtn"); // there are 15 seconds to accept it
  await shot(loser, "rematch-waiting", { delay: 400 });
  await shot(winner, "rematch-offered", { delay: 200 });
  await winner.click("#closeResultBtn");
  await shot(winner, "lobby-rematch-notice", { delay: 300 });
  await winner.click("#acceptRematchBtn");
  await gameBegins(players);

  // The other games are played by others at the same time: this game mostly waits for missed turns
  const twentyOne = captureTwentyOne();
  const uno = captureUno();
  const poker = capturePoker();
  for (const other of [twentyOne, uno, poker]) other.catch(() => {}); // the error is thrown below, where it is awaited

  // ---- The second game: menus, a watcher and missed turns
  await wait(3500);
  const [attacker, defender] = await byTurn(players);
  await attacker.click("#gameMenu summary");
  await shot(attacker, "game-menu", { delay: 400 });
  await attacker.click("#toggleGameInfoBtn");
  await shot(attacker, "game-info", { delay: 500 });
  await attacker.keyboard.press("Escape");
  await chooseInGame(attacker, "#giveUpBtn");
  await shot(attacker, "give-up-dialog", { delay: 400 });
  await attacker.click("#giveUpCancelBtn");

  const watcher = await open();
  await register(watcher, names[2]);
  await choose(watcher, "watch");
  await watcher.locator('#watchKinds [data-kind="durak"]').click();
  await watcher.waitForSelector(".watch-row");
  await shot(watcher, "watch-list", { delay: 600 });
  await watcher.locator(".watch-row button").first().click();
  await watcher.waitForSelector("#stopWatchBtn:visible");
  await shot(watcher, "watch-game", { delay: 3000 });

  await choose(attacker, "settings");
  await attacker.click("#fourColorsBtn");
  await attacker.keyboard.press("Escape");
  await shot(attacker, "game-four-colors", { delay: 400 });
  await shotInLight(attacker, "game-light");
  await choose(attacker, "settings");
  await attacker.click("#fourColorsBtn");
  await attacker.keyboard.press("Escape");

  // Nobody moves: the time of the attacker runs out twice
  for (const [text, name] of [["1", "missed-turn"], [FOR_README ? "again" : "проигрыш", "missed-turn-last-warning"]]) {
    await attacker.waitForFunction((t) => document.querySelector("#missedTurns").textContent.includes(t), text, { timeout: 150_000 });
    await shot(attacker, name, { delay: 600, messages: true });
  }
  await chooseInGame(attacker, "#giveUpBtn");
  await attacker.click("#giveUpConfirmBtn");
  await watcher.waitForSelector("#gameResult:visible");
  await shot(watcher, "watch-result", { delay: 3000 });
  await shot(attacker, "result-gave-up", { delay: 300 });
  await defender.click("#rematchBtn");
  await attacker.click("#playAgainBtn");
  await shot(defender, "rematch-refused", { delay: 700 });
  await attacker.context().close();

  // ---- After the games
  await defender.click("#closeResultBtn");
  await openHistory(defender, "durak");
  await shot(defender, "history");
  await defender.keyboard.press("Escape");
  if (await defender.isVisible("#gameChoice")) await openGamePage(defender);
  await defender.click("#leaderboardBtn");
  await shot(defender, "leaderboard");
  await defender.keyboard.press("Escape");
  await setLanguage(defender, "en");
  await shot(defender, "lobby-english");
  await setLanguage(defender, FOR_README ? "en" : "ru");

  await watcher.click("#closeResultBtn");
  let online = true;
  let socket;
  await watcher.routeWebSocket(/\/ws/, (ws) => {
    if (!online) return void ws.close({ code: 4500 });
    socket = ws;
    ws.connectToServer();
  });
  await watcher.reload(); // the route works only for a page loaded after it
  await connected(watcher);
  online = false;
  await socket.close({ code: 4500, reason: "connection lost" });
  await watcher.waitForSelector("#reconnectBtn:visible");
  await shot(watcher, "connection-lost", { delay: 1500, messages: true });

  await captureDraw(defender, names, shot);
  await twentyOne;
  await uno;
  await poker;

  const missing = SHOTS.filter((name) => !taken.has(name));
  console.log(`${device}: ${taken.size} of ${SHOTS.length}`);
  if (missing.length > 0) console.log(`${device}: the game had no moment for ${missing.join(", ")}. Run it again to get them.`);
}

/** Returns the pages as [the player to move, the other], or null if the game is over. */
async function byTurn(players) {
  for (;;) {
    for (const page of players) {
      if (await page.locator("#gameSection.my-turn").count()) return [page, players.find((p) => p !== page)];
    }
    if (await players[0].locator("#gameResult").isVisible()) return null;
    await wait(100);
  }
}

/** Plays with simple rules and takes a picture of every new kind of position. */
async function playToTheEnd(players, shot) {
  const rank = (card) => card.slice(0, -1);
  const strength = (card) => ["6", "7", "8", "9", "10", "J", "Q", "K", "A"].indexOf(rank(card));
  // The turn may pass on its own at any moment, so a click that is late is not an error
  const click = async (locator) => {
    await locator.click({ timeout: 3000 }).catch(() => {});
    await wait(500);
  };

  for (let move = 0; move < 300; move++) {
    const turn = await byTurn(players);
    if (!turn) return;
    const [me, opponent] = turn;
    await wait(350);
    if (!(await me.locator("#gameSection.my-turn").count())) continue;

    const playable = me.locator("#hand .draggable-card");
    const hand = me.locator("#hand .card");
    const choices = await playable.count();
    const pairs = await me.locator("#tableCards .table-card-pair").count();
    if (!(await me.locator(".opponent-hand .card").count())) await shot(me, "game-opponent-no-cards");

    // There is a card for every attacking one: the defence is over when the turn is ended
    if ((await me.locator("#tableCards .droppable-attack-zone").count()) && (await me.locator("#endTurnBtn").isVisible())) {
      await shot(me, "game-defend-ready");
      await click(me.locator("#endTurnBtn"));
      continue;
    }

    if (await me.locator("#pickUpBtn").isVisible()) {
      if (!choices) {
        await shot(me, "game-defend-must-pick-up");
        await click(me.locator("#pickUpBtn"));
        continue;
      }
      await shot(me, "game-defend");
      await shot(opponent, "game-opponent-defends");
      if (pairs > 1) await shot(me, "game-defend-several");
      const before = await hand.count();
      await click(playable.first());
      // The card beats several: choose one
      if ((await hand.count()) === before) await click(me.locator(".target-choice").first());
      if ((await hand.count()) === before) await click(me.locator("#pickUpBtn"));
      continue;
    }

    if (pairs > 0) {
      await shot(me, "game-all-beaten");
      if (pairs > 2) await shot(me, "game-table-full");
      if (choices) {
        await shot(me, "game-throw-in");
        await click(playable.first());
      }
      await click(me.locator("#endTurnBtn"));
      continue;
    }

    await shot(me, "game-attack");
    await shot(opponent, "game-waiting");
    const deck = parseInt((await me.locator("#deckSize").textContent()) ?? "", 10) || 0;
    if (deck === 0) await shot(me, "game-deck-empty");
    else if (deck <= 16) await shot(me, "game-middle");
    // Several cards of one rank if there are any, or else the lowest one
    const cards = (await playable.evaluateAll((all) => all.map((e) => e.dataset.card))).sort((a, b) => strength(a) - strength(b));
    const best = cards.find((card, i) => rank(card) === rank(cards[i + 1] ?? "?")) ?? cards[0];
    for (const card of cards.filter((c) => rank(c) === rank(best))) await click(me.locator(`#hand [data-card="${card}"]`));
    await shot(me, "game-attack-selected");
    await shot(opponent, "game-opponent-selected-face-down");
    await click(me.locator("#endTurnBtn"));
  }
  throw new Error("The game does not end");
}

/** Plays Twenty-one: takes cards up to 16 points and takes a picture of every new kind of position. */
async function playTwentyOne(players, shot, shotInLight) {
  for (let move = 0; move < 150; move++) {
    const turn = await byTurn(players);
    if (!turn) return;
    const [me, opponent] = turn;
    // The hands of the last deal are on the table
    if (await me.locator(".deal-end").isVisible()) {
      await shot(me, "twenty-one-deal-end", { delay: 600, messages: true });
      for (const page of players) await page.locator("#nextDealBtn").click({ timeout: 1000 }).catch(() => {});
      await wait(400);
    }
    await wait(500);
    if (!(await me.locator("#standBtn").isVisible())) continue;

    const canTake = await me.locator("#takeCardBtn").isVisible();
    const cards = await me.locator("#hand .card").count();
    if (!canTake) {
      await shot(me, "twenty-one-complete");
    } else if (cards === 2) {
      await shot(me, "twenty-one-turn");
      await shot(opponent, "twenty-one-waiting");
    } else if (move > 5) {
      await shot(me, "twenty-one-middle");
      await shotInLight(me, "twenty-one-light");
      if (await me.locator("#toggleGameInfoBtn").count()) {
        await me.click("#gameMenu summary");
        await me.click("#toggleGameInfoBtn");
        await shot(me, "twenty-one-info", { delay: 500 });
        await me.keyboard.press("Escape");
      }
    }
    const points = parseInt((await me.locator("#turnHint").textContent()) ?? "", 10);
    // The turn may pass on its own at any moment, so a click that is late is not an error
    await me.locator(canTake && points < 16 ? "#takeCardBtn" : "#standBtn").click({ timeout: 3000 }).catch(() => {});
    await wait(700);
  }
  throw new Error("The game of Twenty-one does not end");
}

/** Plays Uno and takes a picture of every new kind of position. */
async function playUno(players, shot, shotInLight) {
  for (let move = 0; move < 400; move++) {
    const turn = await byTurn(players);
    if (!turn) return;
    const [me, opponent] = turn;
    await wait(500);
    const playable = me.locator("#hand .hand-card--playable");
    const keep = me.locator("#keepCardBtn");
    if (await me.locator(".uno-note").count()) await shot(me, "uno-last-card");
    if (await keep.isVisible()) {
      await shot(me, "uno-drawn");
    } else if (move > 5 && (await playable.count())) {
      await shot(me, "uno-turn");
      await shot(opponent, "uno-waiting");
      await shotInLight(me, "uno-light");
    }
    // The turn may pass on its own at any moment, so a click that is late is not an error
    if (await playable.count()) {
      // From the keyboard: the cards of a fan are turned and cover each other
      await playable.last().press("Enter", { timeout: 3000 }).catch(() => {});
      if (await me.locator(".uno-colors").isVisible()) {
        await shot(me, "uno-colors");
        await me.locator(".uno-colors button").last().click({ timeout: 3000 }).catch(() => {});
      }
    } else {
      await me.locator("#drawCardBtn").click({ timeout: 3000 }).catch(() => {});
    }
    await wait(700);
  }
  throw new Error("The game of Uno does not end");
}

/** Plays Poker: a few usual hands, then everything at once. Takes a picture of every kind of position. */
async function playPoker(players, shot, shotInLight) {
  for (let move = 0; move < 300; move++) {
    const turn = await byTurn(players);
    if (!turn) return;
    const [me, opponent] = turn;
    await wait(500);
    // The turn may pass on its own at any moment, so a click that is late is not an error
    const click = (selector) => me.locator(selector).click({ timeout: 3000 }).catch(() => {});
    const can = (selector) => me.locator(selector).first().isVisible();
    if ((await can(".opponent-hand [data-card]")) && !(await can("#pokerNextBtn"))) continue; // the cards are being opened
    if (await can("#pokerNextBtn")) {
      await shot(me, "poker-showdown", { delay: 300 });
      await click("#pokerNextBtn");
      continue;
    }
    const board = await me.locator(".poker-board .card").count();
    if (board === 0) await shot(me, "poker-start");
    if (board >= 3 && (await can("#pokerCallBtn"))) {
      await shot(me, "poker-turn");
      await shot(opponent, "poker-waiting");
      await shotInLight(me, "poker-light");
    }
    if (move > 14 && (await can("#pokerRaiseBtn"))) {
      await click("#pokerRaiseBtn");
      if (await can("#pokerBetBtn")) {
        await click(".poker-presets button:last-child");
        await click("#pokerBetBtn");
      }
    } else if (board >= 3 && (await can("#pokerCheckBtn"))) {
      await click("#pokerRaiseBtn");
      await click(".poker-presets button:nth-child(2)");
      await shot(me, "poker-raise", { delay: 300 });
      await click("#pokerBetBtn");
    } else if (move > 10 && move <= 14 && (await can("#pokerFoldBtn"))) {
      await click("#pokerFoldBtn");
      await shot(opponent, "poker-fold", { delay: 500 });
    } else {
      const allIn = move > 14;
      await click((await can("#pokerCallBtn")) ? "#pokerCallBtn" : "#pokerCheckBtn");
      if (allIn) await shot(me, "poker-all-in", { delay: 500 });
    }
    await wait(700);
  }
  throw new Error("The game of Poker does not end");
}

/** A draw is too rare to wait for, so its messages come from here and not from the server. */
async function captureDraw(page, names, shot) {
  let socket;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();
  while (!socket) await wait(100);
  await wait(1000);
  const me = await page.evaluate(() => localStorage.getItem("playerId"));
  const name = await page.locator("#currentUsername").textContent();
  const players = [
    { id: me, username: name, hand_size: 1 },
    { id: "other", username: names.find((n) => n !== name), hand_size: 0 },
  ];
  const state = {
    type: "game_state", game_id: "draw", finished: false, hand: ["9C"], round: 14, deck_size: 0, current_player: me,
    attacker_id: "other", defender_id: me, phase: "defend", trump_card: "6S", table_cards: { "8C": "" }, pending_attacks: [],
    pending_attacks_count: 0, winner: "", players, elapsed_time: 300, turn_elapsed_time: 0,
  };
  socket.send(JSON.stringify(state));
  await wait(800);
  await shot(page, "game-opponent-no-cards"); // if the real game had no such moment
  socket.send(
    JSON.stringify({
      ...state, finished: true, finish_reason: "cards", phase: "finished", current_player: "", hand: [],
      table_cards: { "8C": "9C" }, players: players.map((p) => ({ ...p, hand_size: 0 })),
    })
  );
  await page.waitForSelector("#gameResult:visible");
  await shot(page, "result-draw", { delay: 2500 });
}

/** Puts all the pictures of a device together on a few large ones. */
async function makeOverviews(browser, device, temp) {
  const { columns, width, perPage } = DEVICES[device].overview;
  const dir = join(OUT, device);
  const files = readdirSync(dir).sort();
  for (const old of readdirSync(OUT)) if (old.startsWith(`overview-${device}-`)) rmSync(join(OUT, old));
  const page = await browser.newPage({ viewport: { width: width * columns, height: 600 } });
  for (let i = 0; i * perPage < files.length; i++) {
    const figures = files
      .slice(i * perPage, (i + 1) * perPage)
      .map((file) => `<div>${file}<br><img src="${pathToFileURL(join(dir, file))}" style="width:100%"></div>`);
    const html = join(temp, `${device}-${i}.html`);
    const style = `margin:4px;font:14px sans-serif;display:grid;gap:4px;grid-template-columns:repeat(${columns},1fr)`;
    writeFileSync(html, `<!DOCTYPE html><meta charset="utf-8"><body style="${style}">${figures.join("")}`);
    await page.goto(String(pathToFileURL(html)));
    await page.screenshot({ path: join(OUT, `overview-${device}-${i + 1}.png`), fullPage: true });
  }
  await page.close();
}

/** Smaller copies for README.md. */
async function makeReadmeImages(browser, device) {
  const dir = join(ROOT, "docs", "images");
  mkdirSync(dir, { recursive: true });
  const page = await browser.newPage();
  for (const { shot, file, width } of README_IMAGES.filter((image) => image.device === device)) {
    const source = join(OUT, device, fileName(shot));
    if (!existsSync(source)) continue; // capture() has said that it is missing
    const png = readFileSync(source, "base64");
    const webp = await page.evaluate(
      async ([data, width]) => {
        const image = new Image();
        image.src = `data:image/png;base64,${data}`;
        await image.decode();
        const canvas = document.createElement("canvas");
        canvas.width = width;
        canvas.height = Math.round((image.height * width) / image.width);
        const context = canvas.getContext("2d");
        context.imageSmoothingQuality = "high";
        context.drawImage(image, 0, 0, canvas.width, canvas.height);
        return canvas.toDataURL("image/webp", 0.85).split(",")[1];
      },
      [png, width]
    );
    writeFileSync(join(dir, file), Buffer.from(webp, "base64"));
  }
  await page.close();
}

async function main() {
  if (!process.env.DATABASE_URL) throw new Error("DATABASE_URL is not set: run `make screenshots`");
  const chosen = process.argv.slice(2);
  const devices = chosen.length > 0 ? chosen : Object.keys(DEVICES);
  for (const device of devices) {
    if (!(device in DEVICES)) throw new Error(`Unknown device "${device}": choose from ${Object.keys(DEVICES).join(", ")}`);
  }

  const temp = mkdtempSync(join(tmpdir(), "cardsgo-screenshots-"));
  cleanups.push(() => rmSync(temp, { recursive: true, force: true }));
  const binary = join(temp, "server");
  execFileSync("go", ["build", "-o", binary, "./cmd/server"], { cwd: ROOT, stdio: "inherit" });

  const browser = await chromium.launch();
  try {
    console.log("Playing, it takes about 5 minutes...");
    // Each device has its own server, or their players would be matched with each other
    await Promise.all(
      devices.map(async (device) => {
        await capture(browser, await startServer(binary, device), device);
        await makeOverviews(browser, device, temp);
        if (FOR_README) await makeReadmeImages(browser, device);
      })
    );
    console.log(`Done: ${OUT}`);
  } finally {
    await browser.close();
  }
}

for (const signal of ["SIGINT", "SIGTERM"]) {
  process.once(signal, () => {
    cleanUp();
    process.exit(1);
  });
}
main()
  .catch((e) => {
    console.error(e);
    process.exitCode = 1;
  })
  .finally(cleanUp);
