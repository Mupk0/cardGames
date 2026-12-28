import { expect, test, type Browser, type Page } from "@playwright/test";
import { choose, giveUp, openClient, register, stats } from "./players";

const game = (page: Page, name: string) => page.locator("#gameChoiceButtons").getByRole("button", { name });

/** Registers two players and waits until they are in the same game of Twenty-one. */
async function startGame(browser: Browser): Promise<[Page, Page]> {
  const pages: [Page, Page] = [await openClient(browser), await openClient(browser)];
  for (const page of pages) {
    await register(page);
    await game(page, "Twenty-one").click();
    await expect(page.locator("#gameTitle")).toHaveText("Twenty-one");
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
  test.setTimeout(120_000);
  const pages = await startGame(browser);
  const name = (await pages[0].locator("#currentUsername").textContent())!;
  const watcher = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const received: { type: string; hand?: string[]; points?: number }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);
  await choose(watcher, "watch");
  const row = watcher.locator(".watch-row", { hasText: name });
  await expect(row).toContainText("(1500)");
  await expect(row).toContainText("Twenty-one");
  await row.getByRole("button").click();
  await expect(watcher.locator("#hand .face-down")).toHaveCount(2);
  await expect(watcher.locator(".opponent-hand .face-down")).toHaveCount(2);
  await expect(watcher.locator("#turnHint")).toContainText("Deciding: ");
  await expect(watcher.locator("[data-move]:visible")).toHaveCount(0);
  const size = await watcher.evaluate(() => [document.documentElement.scrollWidth, document.documentElement.scrollHeight]);
  expect(size[0]).toBeLessThanOrEqual(375);
  expect(size[1]).toBeLessThanOrEqual(667);
  let ends = 0;
  for (let move = 0; move < 120; move++) {
    const turn = await byTurn(pages);
    if (!turn) break;
    const [me, other] = turn;
    const [take, stand] = [me.locator("#takeCardBtn"), me.locator("#standBtn")];
    await expect(other.locator("#moveButtons button:visible")).toHaveCount(0);
    // Nobody sees the cards of the opponent during a deal
    await expect(me.locator(".opponent-hand [data-card]")).toHaveCount(0);
    const deal = await me.locator(".deal-score__note").first().textContent();
    const cards = await me.locator("#hand .card").count();
    const more = (await take.isVisible()) && (await points(me)) < 16;
    if (more && move === 0) {
      await take.focus();
      await me.keyboard.press("Enter");
    } else {
      await (more ? take : stand).click();
    }
    // The answer: another card, the turn of the other player, the next deal or the end
    await expect(async () => {
      if (await me.locator("#gameResult").isVisible()) return;
      const changed =
        (await me.locator("#hand .card").count()) !== cards ||
        (await me.locator(".deal-score__note").first().textContent()) !== deal ||
        (await me.locator("#gameSection.my-turn").count()) === 0;
      expect(changed).toBe(true);
    }).toPass({ timeout: 10_000 });
    if (await me.locator("#gameResult").isVisible()) break;
    if ((await me.locator(".deal-score__note").first().textContent()) !== deal && ends++ === 0) {
      for (const page of pages) {
        const end = page.locator(".deal-end");
        await expect(end.locator(".deal-end__hand")).toHaveCount(2);
        await expect(end).toContainText("points");
        await expect(end).toContainText("You: ");
      }
      await expect(watcher.locator(".deal-end .deal-end__hand")).toHaveCount(2);
      await expect(watcher.locator(".deal-end")).toContainText(name);
      await expect(watcher.locator(".deal-end")).not.toContainText("You");
      await pages[0].locator(".deal-end").click();
      await expect(pages[0].locator(".deal-end")).toBeHidden();
    }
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
  await game(winner, "Durak").click();
  await winner.locator("#leaderboardBtn").click();
  await expect(winner.locator("#leaderboard-heading")).toHaveText("Best players: Durak");
  await expect(winner.locator("#leaderboardStatus")).toContainText("Win or lose");
  await expect(winner.locator(".leaderboard-me")).toHaveCount(0);
  await winner.keyboard.press("Escape");
  await loser.locator("#closeResultBtn").click();
  await expect(game(loser, "Twenty-one")).toHaveAttribute("aria-pressed", "true");
  await choose(loser, "history");
  await expect(loser.locator("#historyList li")).toContainText("Twenty-one");
  await expect(loser.locator("#historyList li")).toContainText("1488 (−12)");
});

test("players of different games do not meet, and the bot plays the chosen one", async ({ browser }) => {
  test.setTimeout(120_000);
  const [durak, page] = [await openClient(browser), await openClient(browser, { viewport: { width: 375, height: 667 } })];
  await register(durak);
  await durak.locator("#searchBtn").click();
  await register(page);
  await game(page, "Twenty-one").click();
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
  await expect(page.locator(".deal-end")).toBeVisible({ timeout: 20_000 });

  // On the phone, on a smaller one and on its side both hands are inside the panel
  for (const [width, height] of [[375, 667], [320, 568], [667, 375]]) {
    await page.setViewportSize({ width, height });
    const outside = await page.evaluate(() => {
      const panel = document.querySelector(".deal-end")!.getBoundingClientRect();
      const parts = [...document.querySelectorAll(".deal-end__cards .card, .deal-end__points")].map((el) => el.getBoundingClientRect());
      return parts.filter((p) => p.left < panel.left || p.right > panel.right || p.bottom > panel.bottom).length;
    });
    expect(outside).toBe(0);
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
  await game(host, "Twenty-one").click();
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

test("on a phone every game has a page, and Back returns to the list", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 360, height: 640 } });
  await register(page);
  const [list, title, invite] = ["#gameChoiceButtons", "#gameTitle", "#inviteBtn"].map((id) => page.locator(id));
  await expect(title).toHaveText("Durak"); // the quick start
  await expect(page.locator("#searchBtn")).toBeInViewport({ ratio: 1 });
  await expect(list.locator("button")).toHaveCount(2);
  await expect(list.locator("button").last()).toBeInViewport({ ratio: 1 });
  await expect(game(page, "Durak")).toContainText("1500");
  await expect(invite).toBeHidden();
  await expect(page.locator("#rulesBtn")).toBeHidden();

  await game(page, "Twenty-one").click();
  await expect(list).toBeHidden();
  await expect(title).toHaveText("Twenty-one");
  await expect(title).toBeFocused();
  await expect(invite).toBeInViewport({ ratio: 1 });
  await expect(page.locator("#rulesBtn")).toBeInViewport({ ratio: 1 });
  await expect(page.locator("#leaderboardBtn")).toBeInViewport({ ratio: 1 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.reload();
  await expect(invite).toBeVisible();

  await page.goBack();
  await expect(list).toBeVisible();
  await expect(title).toHaveText("Twenty-one"); // the choice stays
  await game(page, "Durak").click();
  await expect(title).toHaveText("Durak");
  await page.locator("#closeGamePageBtn").click();
  await expect(list).toBeVisible();
  await expect(game(page, "Durak")).toBeFocused();

  // A wide screen has room for both
  await page.setViewportSize({ width: 1280, height: 720 });
  await game(page, "Twenty-one").click();
  await expect(list).toBeVisible();
  await expect(invite).toBeVisible();
  await expect(page.locator("#closeGamePageBtn")).toBeHidden();
});
