import { expect, type Browser, type Page, type WebSocketRoute } from "@playwright/test";
import { choose, closeClients, giveUp, openClient, openGame, openHistory, openWatchList, register, stats } from "./players";
import { test } from "./test";

const HAND = "#hand .card[data-card]";

test.afterEach(closeClients);

/** Registers two players and waits until they are in the same game of Uno. */
async function startGame(browser: Browser): Promise<[Page, Page]> {
  const pages: [Page, Page] = [await openClient(browser), await openClient(browser)];
  for (const page of pages) {
    await register(page);
    await openGame(page, "uno");
    await page.locator("#searchBtn").click();
  }
  for (const page of pages) await expect(page.locator(HAND)).toHaveCount(7, { timeout: 20_000 });
  return pages;
}

test("a whole game of Uno", async ({ browser }) => {
  test.setTimeout(240_000);
  const pages = await startGame(browser);
  const name = (await pages[0].locator("#currentUsername").textContent())!;
  const watcher = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const received: { type: string; hand?: string[]; drawn_card?: string }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);
  await openWatchList(watcher, "uno");
  const row = watcher.locator(".watch-row", { hasText: name });
  await expect(row).toBeVisible();
  await row.getByRole("button").click();
  await expect(watcher.locator("#hand .face-down")).toHaveCount(7);
  await expect(watcher.locator("#turnHint")).toContainText("Choosing a card: ");
  await expect(watcher.locator("[data-move]:visible")).toHaveCount(0);

  const over = (page: Page) => page.locator("#gameResultReason");
  for (let move = 0; move < 400; move++) {
    let me: Page | undefined;
    await expect(async () => {
      if (await over(pages[0]).isVisible()) return;
      for (const page of pages) if (await page.locator("#drawCardBtn:visible, #keepCardBtn:visible").count()) me = page;
      expect(me).toBeDefined();
    }).toPass({ timeout: 15_000, intervals: [50] });
    if (!me) break;
    const other = me === pages[0] ? pages[1] : pages[0];
    await expect(me.locator(".opponent-hand [data-card]")).toHaveCount(0);
    const before = await me.locator("#tableCards").evaluate((el) => el.textContent + el.querySelector(".uno-pile")!.innerHTML);
    const count = await me.locator(HAND).count();
    const playable = me.locator("#hand .hand-card--playable");
    if (await playable.count()) {
      // From the keyboard: the cards of a fan cover each other
      await playable.first().focus();
      await me.keyboard.press("Enter");
      if (await me.locator(".uno-colors").isVisible()) await me.locator('.uno-colors [data-color="G"]').click();
    } else if (await me.locator("#keepCardBtn").isVisible()) {
      await me.locator("#keepCardBtn").click();
    } else {
      await me.locator("#drawCardBtn").click();
    }
    await expect(async () => {
      const now = await me!.locator("#tableCards").evaluate((el) => el.textContent + el.querySelector(".uno-pile")!.innerHTML);
      expect(now !== before || (await me!.locator(HAND).count()) !== count || (await other.locator("#drawCardBtn").isVisible())).toBe(true);
    }).toPass({ timeout: 10_000, intervals: [50] });
  }
  for (const page of pages) await expect(over(page)).toContainText("played all");
  const outcomes = await Promise.all(pages.map((page) => page.locator("#gameResult").getAttribute("data-outcome")));
  expect([...outcomes].sort()).toEqual(["lost", "won"]);
  await expect(over(watcher)).toHaveText(/^\S+ has played all the cards\.$/);
  const states = received.filter((m) => m.type === "uno_watch_state");
  expect(states.length).toBeGreaterThan(7);
  expect(states.every((m) => m.hand?.length === 0 && !m.drawn_card)).toBe(true);
  expect(received.some((m) => m.type === "uno_state")).toBe(false);

  const winner = pages[outcomes.indexOf("won")];
  await expect(winner.locator("#resultChange")).toHaveText("+12");
  await winner.locator("#closeResultBtn").click();
  await expect(stats(winner, "uno")).toHaveText("Uno1512Wins: 1 · Losses: 0");
  await openHistory(winner, "uno");
  await expect(winner.locator("#historyName")).toHaveText("Uno");
  await expect(winner.locator("#historyList li")).toContainText("+12");
});

test("a game of Uno with the bot goes on after a reload", async ({ browser }) => {
  test.setTimeout(120_000);
  const page = await openClient(browser);
  await register(page);
  await openGame(page, "uno");
  await page.locator("#playBotBtn").click();
  await expect(page.locator(HAND).first()).toBeVisible();
  // The bot moves by itself, maybe several times
  await expect(page.locator("#drawCardBtn")).toBeVisible({ timeout: 30_000 });
  const cards = () => page.locator(HAND).evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.card));
  const [hand, color] = [await cards(), await page.locator(".uno-color").textContent()];
  await page.reload();
  await expect(page.locator("#drawCardBtn")).toBeVisible({ timeout: 15_000 });
  expect(await cards()).toEqual(hand);
  await expect(page.locator(".uno-color")).toHaveText(color!);

  // The deck does the same as the button
  await page.locator("#tableCards .deck").click();
  await expect(page.locator(HAND)).toHaveCount(hand.length + 1);
  await page.locator("#gameMenu summary").click();
  await page.locator("#gameRulesBtn").click();
  await expect(page.locator("#rulesText")).toContainText("Be the first to play all your cards");
  await page.locator("#rulesCloseBtn").click();
  await giveUp(page);
  await expect(page.locator("#gameResult")).toBeVisible();
});

/** A game whose states come from the test, so that the cards are known. */
async function stagedGame(browser: Browser, size: { width: number; height: number }, locale = "en-US") {
  const page = await openClient(browser, { viewport: size, locale, hasTouch: size.width < 700 });
  let socket: WebSocketRoute | undefined;
  let last: Record<string, unknown> | undefined;
  const sent: Record<string, unknown>[] = [];
  await page.routeWebSocket(/\/ws/, (ws) => {
    const server = ws.connectToServer();
    socket = ws;
    ws.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      if (String(message.type).startsWith("uno_")) sent.push(message);
      else server.send(raw);
    });
    server.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      if (message.type !== "uno_state") ws.send(raw);
      else if (!last) ws.send(JSON.stringify((last = message)));
    });
  });
  await page.reload();
  const name = await register(page);
  await openGame(page, "uno");
  await page.locator("#playBotBtn").click();
  await expect(page.locator(HAND).first()).toBeVisible();
  const me = (last!.players as { id: string; username: string }[]).find((p) => p.username === name)!.id;
  const show = (hand: string[], change: Record<string, unknown> = {}, theirs = 7) => {
    const players = (last!.players as { id: string }[]).map((p) => ({ ...p, hand_size: p.id === me ? hand.length : theirs }));
    last = { ...last!, players, hand, current_player: me, turn_elapsed_time: 0, top_card: "R5a", color: "R", ...change };
    socket!.send(JSON.stringify(last));
  };
  return { page, sent, show };
}

/** Parts of the game that are outside of the window or of the table, or lie under others. */
const misplaced = (page: Page) =>
  page.evaluate(() => {
    const box = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)].filter((el) => el.offsetParent).map((el) => el.getBoundingClientRect());
    const [table] = box("#tableCards");
    // The choice of a color takes the whole table, and covers the pile and the deck
    const choice = box(".uno-colors__btn");
    const parts = choice.length > 0 ? choice : box(".uno-pile, .uno-color, .uno-note");
    const [bar] = box(".player-bar");
    const deck = choice.length > 0 ? [] : box("#tableCards .deck .card, #tableCards .deck-size");
    const cross = (a: DOMRect, b: DOMRect) => a.right > b.left + 1 && a.left < b.right - 1 && a.bottom > b.top + 1 && a.top < b.bottom - 1;
    const problems: string[] = [];
    const heights = ["#hand .card", ".uno-pile .card"].map((selector) => document.querySelector<HTMLElement>(selector)?.offsetHeight);
    if (heights[0] && heights[1] && heights[0] !== heights[1]) problems.push(`the cards have different sizes: ${heights}`);
    if (document.documentElement.scrollWidth > innerWidth) problems.push("the page is too wide");
    if (document.documentElement.scrollHeight > innerHeight) problems.push("the page is too high");
    parts.forEach((p, i) => {
      if (p.left < table.left - 1 || p.right > table.right + 1 || p.top < table.top - 6 || p.bottom > table.bottom + 6) problems.push(`${i} is outside`);
      if (bar && innerWidth < innerHeight && cross(p, bar)) problems.push(`${i} is under the bar`);
      if (deck.some((d) => cross(p, d))) problems.push(`${i} covers the deck`);
      if (parts.some((q, j) => j > i && cross(p, q))) problems.push(`${i} covers another part`);
    });
    for (const b of box("[data-move], .player-bar .player-plate")) if (b.right > innerWidth || b.bottom > innerHeight) problems.push("a button is outside");
    return problems;
  });

const LONG_HAND = ["R1a", "R2a", "RSa", "RRa", "RDa", "Y1a", "Y7a", "YDa", "G0a", "G9b", "GSa", "B3a", "B4a", "B6b", "BRa", "Wa", "Wb", "Fa"];

for (const [width, height] of [[1280, 720], [1024, 600], [768, 1024], [375, 667], [320, 568], [667, 375]]) {
  test(`the table of Uno fits in ${width}x${height}`, async ({ browser }, info) => {
    const { page, show } = await stagedGame(browser, { width, height }, "ru-RU"); // the longer texts
    const check = async (name: string) => {
      await expect.poll(() => misplaced(page), name).toEqual([]);
      await page.waitForTimeout(600); // the cards are flying
      await info.attach(name, { body: await page.screenshot(), contentType: "image/png" });
      if (process.env.UNO_SHOTS) await page.screenshot({ path: `${process.env.UNO_SHOTS}/${info.project.name}-${width}-${name}.png` });
    };
    show(["R1a", "RSa", "YDa", "G5b", "B3a", "BRa", "Wa", "Fa"]);
    await check("turn");
    show(LONG_HAND, { top_card: "YRa", color: "Y" }, 20);
    await check("long");
    const wild = page.locator('#hand [data-card="Wa"]');
    await wild.focus();
    await page.keyboard.press("Enter");
    await expect(page.locator(".uno-colors button").first()).toBeFocused();
    await check("colors");
    show(["Y1a"], { top_card: "Fb", color: "B", drawn_card: "Y1a" }, 1);
    await check("uno");
  });
}

test("a black card needs a color, and can be taken back or dragged", async ({ browser }) => {
  const { page, sent, show } = await stagedGame(browser, { width: 1280, height: 720 });
  show(["G1a", "R1a", "Wa", "Fa"]);
  const hand = (card: string) => page.locator(`#hand [data-card="${card}"]`);
  await expect(hand("R1a")).toHaveClass(/hand-card--playable/);
  await expect(hand("Fa")).toHaveClass(/hand-card--dimmed/);
  await expect(hand("G1a")).toHaveAttribute("aria-label", "green 1");
  await hand("Fa").click({ force: true }); // it is disabled, but says why
  await expect(page.locator("body")).toContainText("“+4” is allowed only when you have no cards of the color in play.");

  await hand("Wa").click();
  await expect(hand("Wa")).toHaveCount(0);
  await page.keyboard.press("Escape");
  await expect(hand("Wa")).toBeVisible();
  await expect(page.locator(".uno-colors")).toHaveCount(0);

  await page.waitForTimeout(600); // the card is back in its place
  const drag = async (from: { x: number; y: number }, to: { x: number; y: number }) => {
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();
    await page.mouse.move((from.x + to.x) / 2, (from.y + to.y) / 2, { steps: 5 });
    await page.mouse.move(to.x, to.y, { steps: 5 });
    await page.mouse.up();
  };
  const middle = async (selector: string) => {
    const box = (await page.locator(selector).boundingBox())!;
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };
  await drag(await middle('#hand [data-card="Wa"]'), await middle(".uno-pile"));
  await expect(page.locator(".uno-colors")).toBeVisible();
  expect(sent).toEqual([]);
  await page.locator('.uno-colors [data-color="B"]').click();
  await expect(page.locator(".uno-color")).toHaveText("Color: blue");
  expect(sent).toEqual([{ type: "uno_play", card: "Wa", color: "B" }]);

  show(["G1a", "R1a", "Fa", "R9a"], { drawn_card: "R9a" });
  await expect(page.locator("#keepCardBtn")).toBeVisible();
  await expect(page.locator("#drawCardBtn")).toBeHidden();
  await expect(page.locator("#hand .hand-card--playable")).toHaveCount(1);
  await page.waitForTimeout(600);
  await drag(await middle('#hand [data-card="R9a"]'), await middle(".uno-pile"));
  await expect(hand("R9a")).toHaveCount(0);
  await expect(page.locator('.uno-pile [data-card="R9a"]')).toBeVisible();
  expect(sent[1]).toEqual({ type: "uno_play", card: "R9a" });
});

test("without the hints any card can be tried, and a wrong one is refused", async ({ browser }) => {
  const { page, sent, show } = await stagedGame(browser, { width: 1280, height: 720 });
  const cards = page.locator("#hand .hand-card--playable");
  show(["G1a", "R1a", "B2a"]);
  await expect(cards).toHaveCount(1);
  await expect(page.locator("#hand .hand-card--dimmed")).toHaveCount(2);
  await choose(page, "settings"); // the table follows them during a game
  await page.locator("#cardHintsBtn").click();
  await page.locator("#settingsCloseBtn").click();
  await expect(cards).toHaveCount(3);
  await expect(page.locator("#hand .hand-card--dimmed")).toHaveCount(0);

  const green = page.locator('#hand [data-card="G1a"]');
  await green.click();
  await expect(page.locator("body")).toContainText("This card has neither the color nor the value of the last one.");
  await expect(green).toBeVisible();
  expect(sent).toEqual([]);
  show(["G1a", "B2a"]); // nothing fits, and nothing says so
  await expect(page.locator("#turnHint")).toHaveText("Match the color or the value");
  show(["G1a", "R9a"], { drawn_card: "R9a" });
  await expect(cards).toHaveCount(1);
});
