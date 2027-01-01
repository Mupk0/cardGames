import { expect, type Browser, type Page, type WebSocketRoute } from "@playwright/test";
import { closeClients, giveUp, openClient, openGame, openHistory, openWatchList, register, stats } from "./players";
import { test } from "./test";

const HAND = "#hand .card[data-card]";

test.afterEach(closeClients);

test("a whole game of Poker", async ({ browser }) => {
  test.setTimeout(240_000);
  const pages: [Page, Page] = [await openClient(browser), await openClient(browser)];
  for (const page of pages) {
    await register(page);
    await openGame(page, "poker");
    await page.locator("#searchBtn").click();
  }
  for (const page of pages) await expect(page.locator(HAND)).toHaveCount(2, { timeout: 20_000 });
  const name = (await pages[0].locator("#currentUsername").textContent())!;
  const watcher = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const received: { type: string; hand?: string[]; combination?: object }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);
  await openWatchList(watcher, "poker");
  const row = watcher.locator(".watch-row", { hasText: name });
  await expect(row).toBeVisible();
  await row.getByRole("button").click();
  await expect(watcher.locator("#hand .face-down")).toHaveCount(2);
  await expect(watcher.locator("[data-move]:visible")).toHaveCount(0);

  const mover = async () => {
    let me: Page | undefined;
    await expect(async () => {
      for (const page of pages) if (await page.locator("#pokerFoldBtn:visible, #pokerCheckBtn:visible").count()) me = page;
      expect(me).toBeDefined();
    }).toPass({ timeout: 15_000, intervals: [50] });
    return me!;
  };
  // A fold gives the blind away and shows no cards
  const folder = await mover();
  await folder.locator("#pokerFoldBtn").click();
  await expect(folder.locator(".poker-message")).toContainText("Fold.");
  await expect(folder.locator(".opponent-hand [data-card]")).toHaveCount(0);

  const over = (page: Page) => page.locator("#gameResultReason");
  // Everything at once in every hand: the first one who loses it all is out
  for (let hand = 0; hand < 60 && !(await over(pages[0]).isVisible()); hand++) {
    const me = await mover();
    const other = me === pages[0] ? pages[1] : pages[0];
    await expect(me.locator(".opponent-hand [data-card]")).toHaveCount(0);
    const raise = me.locator("#pokerRaiseBtn");
    if (!(await raise.isVisible())) {
      await me.locator("#pokerCallBtn").click(); // the blind has taken all the chips of the opponent
    } else {
      const onlyAllIn = (await raise.textContent())!.startsWith("All in");
      await raise.click();
      if (!onlyAllIn) {
        await me.locator(".poker-presets button").last().click();
        await expect(me.locator("#pokerBetBtn")).toContainText("All in");
        await me.locator("#pokerBetBtn").click();
      }
      await other.locator("#pokerCallBtn").click();
    }
    for (const page of pages) await expect(page.locator(".opponent-hand [data-card]")).toHaveCount(2);
    await expect(async () => {
      for (const page of pages) {
        const next = page.locator("#pokerNextBtn:visible");
        if (await next.count()) await next.click({ timeout: 500 });
      }
      const ready = await Promise.all(pages.map((page) => page.locator(".opponent-hand .face-down").count()));
      expect((await over(pages[0]).isVisible()) || ready.every((n) => n === 2)).toBe(true);
    }).toPass({ timeout: 25_000, intervals: [100] });
  }
  for (const page of pages) await expect(over(page)).toContainText("no chips left", { timeout: 20_000 });
  const outcomes = await Promise.all(pages.map((page) => page.locator("#gameResult").getAttribute("data-outcome")));
  expect([...outcomes].sort()).toEqual(["lost", "won"]);
  await expect(pages[outcomes.indexOf("lost")].locator("#turnHint")).toHaveText("0");
  await expect(over(watcher)).toHaveText(/^\S+ has taken all the chips\.$/, { timeout: 20_000 });
  const states = received.filter((m) => m.type === "poker_watch_state");
  expect(states.length).toBeGreaterThan(2);
  expect(states.every((m) => m.hand?.length === 0 && !m.combination)).toBe(true);
  expect(received.some((m) => m.type === "poker_state")).toBe(false);

  const winner = pages[outcomes.indexOf("won")];
  await expect(winner.locator("#resultChange")).toHaveText("+12");
  await winner.locator("#closeResultBtn").click();
  await expect(stats(winner, "poker")).toHaveText("Poker1512Wins: 1 · Losses: 0");
  await openHistory(winner, "poker");
  await expect(winner.locator("#historyList li")).toContainText("out of chips");
});

test("a game of Poker with the bot goes on after a reload", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await openGame(page, "poker");
  await page.locator("#playBotBtn").click();
  const buttons = page.locator("#pokerFoldBtn:visible, #pokerCheckBtn:visible");
  await expect(buttons).toHaveCount(1, { timeout: 30_000 });
  const cards = () => page.locator(HAND).evaluateAll((els) => els.map((el) => (el as HTMLElement).dataset.card));
  const hand = await cards();
  await page.reload();
  await expect(buttons).toHaveCount(1, { timeout: 15_000 });
  expect(await cards()).toEqual(hand);
  await page.locator("#gameMenu summary").click();
  await page.locator("#gameRulesBtn").click();
  await expect(page.locator("#rulesText")).toContainText("Take all the chips of your opponent");
  await page.locator("#rulesDoneBtn").click();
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
      if (String(message.type).startsWith("poker_")) sent.push(message);
      else server.send(raw);
    });
    server.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      if (message.type !== "poker_state") ws.send(raw);
      else if (!last) ws.send(JSON.stringify((last = message)));
    });
  });
  await page.reload();
  const name = await register(page);
  await openGame(page, "poker");
  await page.locator("#playBotBtn").click();
  await expect(page.locator(HAND).first()).toBeVisible();
  const players = last!.players as { id: string; username: string }[];
  const me = players.find((p) => p.username === name)!.id;
  const bot = players.find((p) => p.username !== name)!.id;
  const show = (change: Record<string, unknown> = {}) => {
    last = { ...last!, ...change, turn_elapsed_time: 0 };
    socket!.send(JSON.stringify(last));
  };
  /** The flop of the approved picture: the bot has bet 120 into a pot of 250. */
  const flop = (change: Record<string, unknown> = {}) =>
    show({
      current_player: me, dealer_id: me, number: 12, hand: ["AH", "KH"], board: ["KD", "9C", "4H"],
      combination: { category: "pair", cards: ["KD", "KH", "AH", "9C", "4H"] },
      small_blind: 25, big_blind: 50, next_level: 16, next_small_blind: 50, next_big_blind: 100,
      stacks: { [me]: 1495, [bot]: 1135 }, bets: { [me]: 0, [bot]: 120 }, pot: 250, to_call: 120, raise_min: 240, raise_max: 1255, last_hands: [], ...change,
    });
  /** The end of that hand after an all-in on the flop, and the beginning of the next one. */
  const showdown = (combinations = [["KD", "KH", "AH", "9C", "7D"], ["KC", "KD", "QC", "9C", "7D"]], category = "pair") =>
    show({
      current_player: me, dealer_id: bot, number: 13, hand: ["2S", "7S"], board: [], combination: { category: "high_card", cards: ["7S", "2S"] },
      stacks: { [me]: 2710, [bot]: 215 }, bets: { [me]: 50, [bot]: 25 }, pot: 0, to_call: 0, raise_min: 100, raise_max: 240,
      last_hands: [{
        number: 12, dealer_id: me, board: ["KD", "9C", "4H", "7D", "2D"], pot: 2760, winner_id: me,
        hands: [
          { player_id: me, cards: ["AH", "KH"], combination: { category, cards: combinations[0] } },
          { player_id: bot, cards: ["KC", "QC"], combination: { category, cards: combinations[1] } },
        ],
      }],
    });
  /** The bot has folded, and the next hand begins. */
  const fold = () =>
    show({
      current_player: me, dealer_id: bot, number: 13, hand: ["2S", "7S"], board: [], combination: { category: "high_card", cards: ["7S", "2S"] },
      stacks: { [me]: 1570, [bot]: 1355 }, bets: { [me]: 50, [bot]: 25 }, pot: 0, to_call: 25, raise_min: 100, raise_max: 1380,
      last_hands: [{ number: 12, dealer_id: me, board: ["KD", "9C", "4H"], pot: 250, winner_id: bot, hands: [] }],
    });
  return { page, sent, me, bot, flop, showdown, fold };
}

/** Cards of the board that are not on the felt as a whole, and parts that are outside of the window or lie on each other. */
const misplaced = (page: Page) =>
  page.evaluate(() => {
    const boxes = (selector: string) => [...document.querySelectorAll<HTMLElement>(selector)].filter((el) => el.offsetParent).map((el) => el.getBoundingClientRect());
    const problems: string[] = [];
    if (document.documentElement.scrollWidth > innerWidth) problems.push("the page is too wide");
    if (document.documentElement.scrollHeight > innerHeight) problems.push(`the page is too high: ${document.documentElement.scrollHeight}`);

    const container = document.querySelector("#tableCards")!;
    const table = container.getBoundingClientRect();
    const oval = getComputedStyle(container, "::before");
    const rail = parseFloat(oval.borderTopWidth);
    const [a, b] = [parseFloat(oval.width) / 2 - rail, parseFloat(oval.height) / 2 - rail];
    const [x, y] = [table.left + table.width / 2, table.top + table.height / 2];
    const OUTLINE = 2;
    const inside = (px: number, py: number) => ((px - x) / a) ** 2 + ((py - y) / b) ** 2 <= 1;
    const board = boxes(".poker-board > *");
    if (board.length !== 5) problems.push(`${board.length} places on the board`);
    board.forEach((r, i) => {
      const corners = [[r.left - OUTLINE, r.top - OUTLINE], [r.right + OUTLINE, r.top - OUTLINE], [r.left - OUTLINE, r.bottom + OUTLINE], [r.right + OUTLINE, r.bottom + OUTLINE]];
      if (!corners.every(([px, py]) => inside(px, py))) problems.push(`card ${i} of the board is on the rail`);
    });
    if (board[0].height < 40) problems.push(`the board is too small: ${board[0].height}`);

    const parts: [string, DOMRect][] = [
      ".poker-bet__text", ".poker-message", ".poker-title > *", ".poker-note", ".poker-board", ".poker-info", "#hand .card", ".poker-presets", ".poker-slider",
      "#moveButtons .btn", ".player-bar .player-avatar", ".opponent-panel .player-plate", ".opponent-hand .card", ".game-menu summary", ".player-menu summary",
    ].flatMap((selector) => boxes(selector).filter((r) => r.width > 0).map((r): [string, DOMRect] => [selector, r]));
    const TILT = 4; // the cards in the hand are a little askew
    const cross = (p: DOMRect, q: DOMRect) => p.right > q.left + TILT && p.left < q.right - TILT && p.bottom > q.top + TILT && p.top < q.bottom - TILT;
    parts.forEach(([name, p], i) => {
      if (p.left < 0 || p.right > innerWidth || p.top < 0 || p.bottom > innerHeight) problems.push(`${name} is outside`);
      for (const [other, q] of parts.slice(i + 1)) if (name !== other && ![name, other].every((n) => /message|board/.test(n)) && cross(p, q)) problems.push(`${name} covers ${other}`);
    });
    for (const el of document.querySelectorAll<HTMLElement>("#moveButtons .btn, #movePanel .btn, .poker-title, .poker-info")) {
      if (el.offsetParent && el.scrollWidth > el.clientWidth + 1) problems.push(`cut: ${el.textContent}`);
    }
    const font = getComputedStyle(document.body).fontFamily;
    for (const el of document.querySelectorAll("button, input")) {
      if (getComputedStyle(el).fontFamily !== font) problems.push(`another font: ${el.id || el.className}`);
    }
    // The text of a button keeps away from its edges
    for (const el of document.querySelectorAll<HTMLElement>("#moveButtons .btn, .poker-presets .btn")) {
      if (!el.offsetParent) continue;
      const range = document.createRange();
      range.selectNodeContents(el);
      const [text, box] = [range.getBoundingClientRect(), el.getBoundingClientRect()];
      const space = Math.min(text.left - box.left, box.right - text.right);
      const least = el.closest("#moveButtons") ? 9 : 6;
      if (space < least) problems.push(`${el.textContent}: ${space.toFixed(1)}px to the edge`);
    }
    const note = document.querySelector(".poker-note");
    if (note) {
      const range = document.createRange();
      range.selectNodeContents(note);
      const lines = [...range.getClientRects()];
      if (!lines.every((r) => [r.left, r.right].every((px) => inside(px, r.bottom - 3)))) problems.push("the note is on the rail");
    }
    // The line with the blinds keeps away from the table
    const GAP = 6;
    const outside = (px: number, py: number) => ((px - x) / (a + rail + GAP)) ** 2 + ((py - y) / (b + rail + GAP)) ** 2 >= 1;
    const line = document.createRange();
    line.selectNodeContents(document.querySelector(".poker-info")!);
    for (const r of [...line.getClientRects(), ...boxes(".poker-share")]) {
      const near = Math.min(Math.max(x, r.left), r.right); // the nearest point of its bottom edge to the middle of the table
      if (![near, r.left, r.right].every((px) => outside(px, r.bottom))) {
        problems.push("the blinds are too near to the table");
        break;
      }
    }
    const bar = document.querySelector(".player-bar .player-avatar")!.getBoundingClientRect();
    const upright = innerWidth < 900 && innerHeight > 560;
    if (upright && boxes("#moveButtons .btn, #movePanel .btn").some((r) => r.top < bar.bottom)) problems.push("the time is not over the buttons");
    const plate = document.querySelector(".player-bar .player-plate")!.getBoundingClientRect();
    const below = boxes("#moveButtons .btn, #movePanel .btn");
    if (upright && below.length > 0) {
      if (Math.abs(plate.left - Math.min(...below.map((r) => r.left))) > 2) problems.push("the time is not on the left");
      if (Math.min(...below.map((r) => r.top)) - plate.bottom > 16) problems.push("the time is far from the buttons");
    }
    return problems;
  });

const SIZES = [
  [1280, 720], [1024, 600], [768, 1024], [430, 932], [412, 915], [393, 852], [390, 844], [390, 664], [375, 667], [360, 800], [360, 640], [320, 568],
  [844, 390], [667, 375], [568, 320],
];
for (const [width, height] of SIZES) {
  test(`the table of Poker fits in ${width}x${height}`, async ({ browser }, info) => {
    const { page, bot, flop, showdown, fold } = await stagedGame(browser, { width, height }, "ru-RU"); // the longer texts
    const check = async (name: string) => {
      await page.waitForTimeout(500); // the cards are turning up
      if (process.env.POKER_SHOTS) await page.screenshot({ path: `${process.env.POKER_SHOTS}/${info.project.name}-${width}x${height}-${name}.png` });
      await info.attach(name, { body: await page.screenshot(), contentType: "image/png" });
      expect.soft(await misplaced(page), name).toEqual([]);
    };
    const place = () => page.locator(".poker-board").boundingBox();
    for (const close of await page.locator(".toast-close").all()) await close.click();
    flop();
    await expect(page.locator("#pokerCallBtn")).toHaveText("Уравнять 120");
    if (process.env.POKER_SHOTS) {
      await page.evaluate(() => (document.documentElement.dataset.theme = "light"));
      await page.waitForTimeout(400);
      await page.screenshot({ path: `${process.env.POKER_SHOTS}/${info.project.name}-${width}x${height}-light.png` });
      await page.evaluate(() => (document.documentElement.dataset.theme = "dark"));
    }
    await check("turn");
    const before = await place();
    await page.locator("#pokerRaiseBtn").click();
    await expect(page.locator("#pokerBetBtn")).toHaveText("Повысить до 240");
    await page.locator(".poker-presets button").last().click();
    expect(await page.locator("#movePanel input").evaluate((el: HTMLInputElement) => el.value === el.max)).toBe(true);
    await check("raise");
    expect(await place(), "the table does not move").toEqual(before);
    flop({ current_player: bot, bets: { [bot]: 120 }, to_call: 0, raise_min: 0, raise_max: 0 });
    await check("waiting");
    fold();
    await expect(page.locator(".poker-message")).toHaveText(/^Пас\. Бот забирает 250$/);
    await check("fold");
    flop();
    showdown([["9C", "9S", "4H", "4D", "JH"], ["8C", "8S", "4H", "4D", "10C"]], "two_pairs"); // the longest name
    await expect(page.locator(".opponent-hand [data-card]")).toHaveCount(2);
    await check("open");
    await expect(page.locator("#pokerNextBtn")).toBeVisible({ timeout: 10_000 });
    await check("showdown");
    expect(await place(), "the table does not move").toEqual(before);
  });
}

test("a bet is chosen with the buttons, the slider and the keyboard", async ({ browser }) => {
  const { page, sent, flop } = await stagedGame(browser, { width: 1280, height: 720 });
  flop();
  const bet = page.locator("#pokerBetBtn");
  await page.locator("#pokerRaiseBtn").click();
  const slider = page.locator("#movePanel input");
  await expect(slider).toBeFocused();
  await expect(bet).toHaveText("Raise to 240");
  for (const [preset, text] of [["½ pot", "Raise to 365"], ["Pot", "Raise to 610"], ["All in", "All in 1,255"], ["Min", "Raise to 240"]]) {
    await page.locator("#movePanel").getByRole("button", { name: preset, exact: true }).click();
    await expect(bet).toHaveText(text);
  }
  await page.getByRole("button", { name: "More by 50" }).click();
  await expect(bet).toHaveText("Raise to 290");
  await slider.focus();
  await page.keyboard.press("ArrowRight");
  await expect(bet).toHaveText("Raise to 295");
  await expect(slider).toHaveAttribute("aria-valuetext", "295");
  await page.keyboard.press("End");
  expect(await slider.evaluate((el: HTMLInputElement) => el.value === el.max)).toBe(true);
  await expect(bet).toHaveText("All in 1,255");
  await page.keyboard.press("Escape");
  await expect(slider).toHaveCount(0);
  await expect(page.locator("#pokerRaiseBtn")).toBeFocused();
  expect(sent).toEqual([]);

  await page.keyboard.press("Enter");
  await page.locator("#movePanel").getByRole("button", { name: "½ pot" }).click();
  await bet.click();
  expect(sent).toEqual([{ type: "poker_raise", amount: 365 }]);
  await expect(page.locator("#moveButtons .btn:visible")).toHaveCount(0);
});

test("a showdown opens the cards, says who has won, and can be closed", async ({ browser }) => {
  const { page, flop, showdown } = await stagedGame(browser, { width: 390, height: 844 });
  flop();
  await expect(page.locator(".poker-board .card")).toHaveCount(3);
  showdown();
  await expect(page.locator(HAND)).toHaveCount(2);
  await expect(page.locator('#hand [data-card="AH"]')).toBeVisible();
  await expect(page.locator('.opponent-hand [data-card="QC"]')).toBeVisible();
  await expect(page.locator(".poker-board .card")).toHaveCount(4);
  await expect(page.locator(".poker-note")).toHaveText("Opening the cards"); // the end is not told before the last card
  await expect(page.locator(".poker-title")).toHaveText("You take 2,760", { timeout: 10_000 });
  await expect(page.locator(".poker-note")).toHaveText("Pair of kings, kicker ace");
  await expect(page.locator(".poker-card--best")).toHaveCount(5);
  await expect(page.locator("#turnHint")).toHaveText("2,760");
  await page.locator("#pokerNextBtn").click();
  await expect(page.locator('#hand [data-card="7S"]')).toBeVisible();
  await expect(page.locator(".opponent-hand .face-down")).toHaveCount(2);
  await expect(page.locator(".poker-card--best, .poker-card--other")).toHaveCount(0);
  await expect(page.locator("#pokerCheckBtn")).toBeVisible();
});
