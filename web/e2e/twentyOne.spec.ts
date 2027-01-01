import { expect, type Browser, type Page, type WebSocketRoute } from "@playwright/test";
import { closeClients, giveUp, openClient, openGame, openHistory, openWatchList, register, stats } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

const game = (page: Page, name: string) => page.locator("#gameChoiceButtons").getByRole("button", { name });

/** Registers two players and waits until they are in the same game of Twenty-one. */
async function startGame(browser: Browser): Promise<[Page, Page]> {
  const pages: [Page, Page] = [await openClient(browser), await openClient(browser)];
  for (const page of pages) {
    await register(page);
    await openGame(page, "twenty_one");
    await page.locator("#searchBtn").click();
  }
  for (const page of pages) await expect(page.locator("#hand .card")).toHaveCount(2, { timeout: 20_000 });
  return pages;
}

/** The player whose turn it is and the other one, or null if the game is over. */
async function byTurn(pages: [Page, Page]): Promise<[Page, Page] | null> {
  let turn: [Page, Page] | null = null;
  await expect(async () => {
    if (await pages[0].locator("#gameResult").isVisible()) return;
    const mine = await Promise.all(pages.map((page) => page.locator("#gameSection.my-turn").count()));
    expect(mine[0] + mine[1]).toBe(1);
    turn = mine[0] ? pages : [pages[1], pages[0]];
  }).toPass({ timeout: 15_000 });
  return turn;
}

const points = async (page: Page) => parseInt((await page.locator("#turnHint").textContent()) ?? "", 10);

test("a whole game of Twenty-one", async ({ browser }) => {
  test.setTimeout(240_000);
  const pages = await startGame(browser);
  const name = (await pages[0].locator("#currentUsername").textContent())!;
  const watcher = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const received: { type: string; hand?: string[]; points?: number }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);
  await openWatchList(watcher, "twenty_one");
  const row = watcher.locator(".watch-row", { hasText: name });
  await expect(row).toContainText("(1500)");
  await row.getByRole("button").click();
  await expect(watcher.locator("#hand .face-down")).toHaveCount(2);
  await expect(watcher.locator(".opponent-hand .face-down")).toHaveCount(2);
  await expect(watcher.locator("#turnHint")).toContainText("Deciding: ");
  await expect(watcher.locator("[data-move]:visible")).toHaveCount(0);
  const size = await watcher.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight]);
  expect(size[0]).toBeLessThanOrEqual(375);
  expect(size[1]).toBeLessThanOrEqual(667);
  let ends = 0;
  const over = pages[0].locator("#gameResultReason");
  for (let move = 0; move < 200; move++) {
    const turn = await byTurn(pages);
    if (!turn) break;
    const [me, other] = turn;
    const [take, stand, next] = [me.locator("#takeCardBtn"), me.locator("#standBtn"), me.locator("#nextDealBtn")];
    // The player's turn, the open cards of the last deal, or the end
    await expect.poll(async () => (await stand.isVisible()) || (await next.isVisible()) || (await over.isVisible())).toBe(true);
    if (await over.isVisible()) break;
    if (await next.isVisible()) {
      if (ends++ === 0) {
        for (const page of pages) {
          const end = page.locator("#tableCards .deal-end");
          await expect(end.locator(".deal-end__hand")).toHaveCount(2);
          await expect(end).toContainText("points");
          await expect(end).toContainText("You: ");
          await expect(page.locator("#hand .card, .opponent-hand .card")).toHaveCount(0); // they are on the table
        }
        await expect(watcher.locator(".deal-end .deal-end__hand")).toHaveCount(2);
        await expect(watcher.locator(".deal-end")).toContainText(name);
        await expect(watcher.locator(".deal-end")).not.toContainText("You");
      }
      for (const page of pages) await page.locator("#nextDealBtn").click({ timeout: 2000 }).catch(() => {}); // it may be over by itself
      await expect(me.locator("#hand .card")).toHaveCount(2);
      continue;
    }
    await expect(other.locator("#takeCardBtn, #standBtn").filter({ visible: true })).toHaveCount(0);
    // Nobody sees the cards of the opponent during a deal
    await expect(me.locator(".opponent-hand [data-card]")).toHaveCount(0);
    const cards = await me.locator("#hand .card").count();
    const more = (await take.isVisible()) && (await points(me)) < 16;
    if (more && move === 0) {
      await take.focus();
      await me.keyboard.press("Enter");
      await expect(me.locator("#hand .card")).toHaveCount(3);
      if (parseInt((await me.locator("#turnHint").textContent()) ?? "") <= 21) {
        await expect(other.locator("#standBtn")).toBeVisible(); // one card at a time
      }
      continue;
    }
    await (more ? take : stand).click();
    // The answer: another card, the turn of the other player or the end of the deal
    await expect(async () => {
      const changed =
        (await me.locator("#hand .card").count()) !== cards ||
        (await me.locator("#gameSection.my-turn").count()) === 0 ||
        !(await stand.isVisible());
      expect(changed).toBe(true);
    }).toPass({ timeout: 10_000 });
  }
  expect(ends).toBeGreaterThan(3);
  for (const page of pages) await expect(page.locator("#gameResultReason")).toContainText("won 5 deals");
  const outcomes = await Promise.all(pages.map((page) => page.locator("#gameResult").getAttribute("data-outcome")));
  expect(outcomes.sort()).toEqual(["lost", "won"]);

  await expect(watcher.locator("#gameResultReason")).toHaveText(/^\S+ has won 5 deals\.$/);
  await expect(watcher.locator("#gameResultRating")).toBeHidden();
  const states = received.filter((m) => m.type === "twenty_one_watch_state");
  expect(states.length).toBeGreaterThan(5);
  expect(states.every((m) => m.hand?.length === 0 && m.points === 0)).toBe(true);
  expect(received.some((m) => m.type === "twenty_one_state")).toBe(false);

  // Half of the change in Durak, which has a rating of its own
  const winner = (await pages[0].locator("#gameResult").getAttribute("data-outcome")) === "won" ? pages[0] : pages[1];
  const loser = winner === pages[0] ? pages[1] : pages[0];
  await expect(winner.locator("#resultRating")).toHaveText("1512");
  await expect(winner.locator("#resultChange")).toHaveText("+12");
  await expect(loser.locator("#resultChange")).toHaveText("−12");
  await winner.locator("#closeResultBtn").click();
  await expect(stats(winner, "twenty_one")).toHaveText("Twenty-one1512Wins: 1 · Losses: 0");
  await expect(stats(winner)).toHaveText("Durak1500Wins: 0 · Losses: 0");
  await winner.locator("#leaderboardBtn").click();
  await expect(winner.locator(".leaderboard-me")).toHaveText(/\(you\)151210$/);
  await expect(winner.locator("#leaderboard-heading")).toHaveText("Best players: Twenty-one");
  await winner.keyboard.press("Escape");
  await winner.locator("#closeGamePageBtn").click();
  await openGame(winner);
  await winner.locator("#leaderboardBtn").click();
  await expect(winner.locator("#leaderboard-heading")).toHaveText("Best players: Durak");
  await expect(winner.locator("#leaderboardStatus")).toContainText("Win or lose");
  await expect(winner.locator(".leaderboard-me")).toHaveCount(0);
  await winner.keyboard.press("Escape");
  await loser.locator("#closeResultBtn").click();
  await expect(loser.locator("#gameTitle")).toHaveText("Twenty-one");
  await openHistory(loser, "twenty_one");
  await expect(loser.locator("#history-heading")).toHaveText("Twenty-one");
  await expect(loser.locator("#historyRating")).toHaveText("Rating: 1488");
  await expect(loser.locator("#historyList li")).toContainText("1488 (−12)");
  // The other games have their own
  await loser.locator("#historyBackBtn").click();
  await expect(stats(loser, "twenty_one")).toBeFocused();
  await stats(loser).click();
  await expect(loser.locator("#historyRating")).toHaveText("Rating: 1500");
  await expect(loser.locator("#historyStatus")).toContainText("no finished games");
});

for (const [width, height] of [[1280, 720], [768, 1024], [390, 844], [360, 640], [320, 568], [844, 390], [568, 320]]) {
  test(`the table of Twenty-one fits in ${width}x${height}`, async ({ browser }) => {
    const page = await openClient(browser, { viewport: { width, height }, locale: "ru-RU", reducedMotion: "reduce" }); // the longer texts
    await register(page);
    const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
    let socket: WebSocketRoute | undefined;
    await page.routeWebSocket(/\/ws/, (ws) => {
      socket = ws;
      ws.onMessage(() => {});
    });
    await page.reload();
    await expect.poll(() => !!socket).toBe(true);
    const show = (hand: string[], change: Record<string, unknown> = {}) =>
      socket!.send(JSON.stringify({
        type: "twenty_one_state", game_id: "g1", finished: false, current_player: me, winner: "", elapsed_time: 1, turn_elapsed_time: 0,
        missed_turns: 0, max_missed_turns: 3, dealer_id: me, deal: 2, deals_to_win: 5, won: { [me]: 0, other: 1 }, stopped: [], points: 15, hand,
        players: [{ id: me, username: "me", hand_size: hand.length }, { id: "other", username: "a_player_with_a_long_name", hand_size: 5 }], ...change,
      }));
    /** Parts of the table that are outside of it, or lie on each other. */
    const misplaced = () => page.evaluate(() => {
      const boxes = (selector: string) => [...document.querySelectorAll(selector)].map((el): [string, DOMRect] => [selector, el.getBoundingClientRect()]);
      const table = document.querySelector("#tableCards")!.getBoundingClientRect();
      const parts = [
        ".deal-score__number", ".deal-score__note", "#tableCards .deck", ".hand-worth", ".deal-end__result", ".deal-end__total", ".deal-end__cards .card",
      ].flatMap(boxes);
      const problems: string[] = [];
      const { scrollWidth, scrollHeight } = document.documentElement;
      if (scrollWidth > innerWidth || scrollHeight > innerHeight) problems.push(`the page is too large: ${scrollWidth}x${scrollHeight}`);
      parts.forEach(([name, p], i) => {
        if (p.left < table.left - 1 || p.right > table.right + 1 || p.top < table.top - 1 || p.bottom > table.bottom + 1) problems.push(`${name} is outside`);
        for (const [other, q] of [...parts.slice(i + 1), ...boxes("#hand .card")]) {
          if (name !== other && p.right > q.left + 1 && p.left < q.right - 1 && p.bottom > q.top + 1 && p.top < q.bottom - 1) problems.push(`${name} covers ${other}`);
        }
      });
      return problems;
    });
    show(["KH", "JC", "9D"]);
    await expect(page.locator(".hand-worth")).toHaveText("У вас15");
    await expect.poll(misplaced, "a turn").toEqual([]);
    show(["JC", "JH", "QD", "JS", "QS", "6H", "7C"], { points: 23, stopped: [me, "other"] });
    await expect(page.locator(".hand-worth")).toHaveText("У вас23");
    await expect.poll(misplaced, "a long hand").toEqual([]);
    const hands = [
      { player_id: me, cards: ["KH", "JC", "9D", "6S"], points: 21 },
      { player_id: "other", cards: ["6C", "JD", "JS", "QH", "QC", "KD"], points: 21 },
    ];
    show(["6S"], { deal: 3, won: { [me]: 1, other: 1 }, points: 6, last_deal: { winner_id: me, dealer_id: me, hands } });
    await expect(page.locator(".deal-end__note")).toBeVisible();
    await expect.poll(misplaced, "the end of a deal").toEqual([]);
  });
}

test("players of different games do not meet, and the bot plays the chosen one", async ({ browser }) => {
  test.setTimeout(120_000);
  const [durak, page] = [await openClient(browser), await openClient(browser, { viewport: { width: 375, height: 667 } })];
  await register(durak);
  await openGame(durak);
  await durak.locator("#searchBtn").click();
  await register(page);
  await openGame(page, "twenty_one");
  await page.reload(); // the choice is remembered
  await expect(page.locator("#gameTitle")).toHaveText("Twenty-one");
  await page.locator("#searchBtn").click();
  await expect(page.locator("#searchGame")).toHaveText("Twenty-one");
  await expect(page.locator("#gameChoice")).toBeHidden();
  await page.locator("#acceptBotBtn").click({ timeout: 15_000 });
  await expect(page.locator("#hand .card")).toHaveCount(2);
  await expect(durak.locator("#searchBtn")).toHaveClass(/search-btn--cancel/);

  // The bot moves by itself, and the whole game fits on a phone
  await expect(page.locator("#standBtn")).toBeVisible({ timeout: 15_000 });
  const size = await page.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight]);
  expect(size[0]).toBeLessThanOrEqual(375);
  expect(size[1]).toBeLessThanOrEqual(667);
  await page.locator("#standBtn").click();
  await expect(page.locator(".deal-end")).toBeVisible({ timeout: 40_000 }); // the bot may take several cards

  // On the phone, on a smaller one and on its side both hands fit on the table
  for (const [width, height] of [[375, 667], [320, 568], [667, 375]]) {
    await page.setViewportSize({ width, height });
    const outside = () => page.evaluate(() => {
      const table = document.querySelector("#tableCards")!.getBoundingClientRect();
      const parts = [...document.querySelectorAll(".deal-end__cards .card, .deal-end__points, .deal-end__title")].map((el) => el.getBoundingClientRect());
      const bar = document.querySelector(".player-bar")!.getBoundingClientRect();
      const covered = (p: DOMRect) => p.bottom > bar.top + 1 && p.right > bar.left && p.left < bar.right && p.top < bar.bottom;
      return parts.length === 0 || parts.some((p) => p.left < table.left - 1 || p.right > table.right + 1 || p.top < table.top - 6 || covered(p));
    });
    await expect.poll(outside, `${width}x${height}`).toBe(false); // the cards are flying at first
  }

  await page.reload();
  await expect(page.locator("#hand .card").first()).toBeVisible({ timeout: 15_000 });
  await expect(page.locator(".deal-end")).toHaveCount(0);

  await page.locator("#gameMenu summary").click();
  await page.locator("#gameRulesBtn").click();
  await expect(page.locator("#rulesText")).toContainText("Two aces are the best hand");
  await page.locator("#rulesDoneBtn").click();
  await giveUp(page);
  await expect(page.locator("#gameResult")).toBeVisible();
});

test("a friend is invited to Twenty-one", async ({ browser }) => {
  const host = await openClient(browser);
  await register(host);
  await openGame(host, "twenty_one");
  await host.locator("#inviteBtn").click();
  await expect(host.locator("#inviteGame")).toHaveText("Twenty-one");
  const field = host.locator("#inviteLink");
  await expect(field).toHaveValue(/\?invite=/);
  const guest = await openClient(browser, {}, await field.inputValue());
  await register(guest);
  for (const page of [host, guest]) await expect(page.locator("#hand .card")).toHaveCount(2, { timeout: 15_000 });

  // On its side the phone has less place for the two buttons
  const [me] = (await byTurn([host, guest]))!;
  await me.setViewportSize({ width: 667, height: 375 });
  for (const button of ["#takeCardBtn", "#standBtn", "#gameMenu"]) {
    if (await me.locator(button).isVisible()) await expect(me.locator(button)).toBeInViewport({ ratio: 1 });
  }
});

test("the lobby is a list of games, each with a page, and Back returns to the list", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 360, height: 640 } });
  await register(page);
  const [list, title, invite] = ["#gameChoiceButtons", "#gameTitle", "#inviteBtn"].map((id) => page.locator(id));
  for (const size of [{ width: 1280, height: 720 }, { width: 667, height: 331 }, { width: 360, height: 640 }]) {
    await page.setViewportSize(size);
    await expect(page.locator("#gameChoiceTitle")).toHaveText("Choose your game");
    await expect(list.locator("button")).toHaveCount(4);
    await expect(list.locator("button").last()).toBeInViewport({ ratio: 1 });
    for (const id of ["searchBtn", "playBotBtn", "inviteBtn", "rulesBtn"]) await expect(page.locator(`#${id}`)).toBeHidden();

    await openGame(page, "twenty_one");
    await expect(list).toBeHidden();
    await expect(title).toBeFocused();
    for (const id of ["searchBtn", "playBotBtn", "inviteBtn", "rulesBtn", "leaderboardBtn"]) {
      await expect(page.locator(`#${id}`)).toBeInViewport({ ratio: 1 });
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.goBack();
    await expect(list).toBeVisible();
  }
  await expect(game(page, "Durak")).toContainText("1500");

  await openGame(page, "twenty_one");
  await page.reload();
  await expect(invite).toBeVisible();
  await page.locator("#closeGamePageBtn").click();
  await expect(list).toBeVisible();
  await expect(game(page, "Twenty-one")).toBeFocused();
});
