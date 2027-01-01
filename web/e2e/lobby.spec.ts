import { expect } from "@playwright/test";
import { choose, closeClients, expectConnected, gameId, giveUp, HAND_SIZE, inviteLink, openClient, openGame, openHistory, register, startGame, stats } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

test("the search can be cancelled", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await openGame(page);
  const button = page.locator("#searchBtn");
  await button.click();
  await expect(button).toHaveClass(/search-btn--cancel/);
  await button.click();
  await expect(button).toHaveClass(/search-btn--default/);
});

test("the bot is offered to a player who finds nobody, and the search goes on after a refusal", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await openGame(page);
  const offer = page.locator("#botOffer");
  const search = page.locator("#searchBtn");
  await search.click();
  await expect(offer).toBeHidden();
  await expect(offer).toBeVisible({ timeout: 15_000 }); // BOT_OFFER_DELAY
  await page.locator("#declineBotBtn").click();
  await expect(offer).toBeHidden();
  await expect(search).toHaveClass(/search-btn--cancel/);
  await page.waitForTimeout(3000); // the server looks at the lobby every 2 seconds
  await expect(offer).toBeHidden();

  // The next search
  await search.click();
  await search.click();
  await expect(offer).toBeVisible({ timeout: 15_000 });
  await page.locator("#acceptBotBtn").click();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  await expect(offer).toBeHidden();
  await expect(page.locator("#gameSection")).toContainText("Bot");

  // The bot answers: with its own attack, or to the one of the player
  const myAttack = page.locator("#hand .draggable-card");
  const table = page.locator("#gameSection .table-cards .card, #tableCards .card");
  await expect.poll(async () => (await myAttack.count()) + (await table.count())).toBeGreaterThan(0);

  await giveUp(page);
  await expect(page.locator("#gameResult")).toBeVisible();
  await expect(page.locator("#rematchBtn")).toBeHidden();
  await expect(page.locator("#playAgainBtn")).toBeVisible();
  await expect(stats(page)).toContainText("Losses: 0");

  // The next game is with the bot too, without a search
  const first = await gameId(page);
  await page.locator("#playAgainBtn").click();
  await expect(page.locator("#gameSection")).not.toHaveAttribute("data-game-id", first);
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  await expect(page.locator("#gameSection")).toContainText("Bot");
  await giveUp(page);
  await page.locator("#closeResultBtn").click();
  await openHistory(page);
  await expect(page.locator("#historyStatus")).not.toBeEmpty();
  await expect(page.locator("#historyList li")).toHaveCount(0);
});

test("a game with the bot begins at once, and nothing but a loader is seen before it", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await openGame(page);
  const loader = page.locator("#loadingSection");
  // The answer of the server is late
  await page.routeWebSocket(/\/ws/, (ws) => {
    const server = ws.connectToServer();
    let delay = 0;
    ws.onMessage((raw) => {
      if (JSON.parse(String(raw)).type === "accept_bot") delay = 700;
      server.send(raw);
    });
    server.onMessage((raw) => void setTimeout(() => ws.send(raw), delay));
  });
  await page.reload();
  await expectConnected(page);
  await expect(page.locator("#playBotBtn")).toBeVisible(); // before it there is a loader too, until the server tells about the game
  await page.evaluate(() => {
    const seen: string[] = [];
    Object.assign(window, { seen });
    const note = () => {
      const now = ["lobbySection", "loadingSection", "gameSection"].filter((id) => document.getElementById(id)?.getClientRects().length).join();
      if (seen.at(-1) !== now) seen.push(now);
      requestAnimationFrame(note);
    };
    note();
  });
  await page.locator("#playBotBtn").click();
  await expect(loader).toBeVisible();
  await expect(page.locator("#lobbySection")).toBeHidden();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  await expect(loader).toBeHidden();
  expect(await page.evaluate(() => (window as unknown as { seen: string[] }).seen)).toEqual(["lobbySection", "loadingSection", "gameSection"]);
  await expect(page.locator("#gameSection")).toContainText("Bot");
});

test("a friend opens a link, registers and gets into the game", async ({ browser }) => {
  const host = await openClient(browser);
  await register(host);
  await openGame(host);
  await host.locator("#inviteBtn").click();
  const link = await inviteLink(host);
  await expect(host.locator("#searchBtn")).toBeHidden();
  // The link works after the host has reloaded the page
  await host.reload();
  await expect(host.locator("#inviteLink")).toHaveValue(link);

  const guest = await openClient(browser, {}, link);
  await expect(guest.locator("#inviteNotice")).toBeVisible();
  await expect(guest.locator("#guestBtn")).toBeVisible();
  await register(guest);
  for (const page of [host, guest]) {
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
    await expect(page.locator("#invitePanel")).toBeHidden();
  }
  expect(await gameId(guest)).toBe(await gameId(host));
  expect(new URL(guest.url()).search).toBe("");

  // The link is good for one game
  const late = await openClient(browser, {}, link);
  await register(late);
  await expect(late.locator("#toast-container")).toContainText("no longer valid");
  await expect(late.locator("#gameChoice")).toBeVisible();
});

test("a cancelled invite comes back with the same link", async ({ browser }) => {
  const host = await openClient(browser);
  await register(host);
  await openGame(host);
  await host.locator("#inviteBtn").click();
  const link = await inviteLink(host);
  await host.locator("#cancelInviteBtn").click();
  await expect(host.locator("#invitePanel")).toBeHidden();
  await host.locator("#inviteBtn").click();
  expect(await inviteLink(host)).toBe(link);

  const guest = await openClient(browser);
  await register(guest);
  await guest.goto(link);
  for (const page of [host, guest]) await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
});

test("a guest waits for a host who is away, and sees that the invite is cancelled", async ({ browser }) => {
  const host = await openClient(browser);
  await register(host);
  await openGame(host);
  await host.locator("#inviteBtn").click();
  const link = await inviteLink(host);
  await host.goto("about:blank");

  const guest = await openClient(browser);
  await register(guest);
  await guest.goto(link);
  await expect(guest.locator("#inviteTitle")).toHaveText("Your friend is away");
  await expect(guest.locator("#inviteLink")).toBeHidden();
  await guest.locator("#cancelInviteBtn").click();
  await expect(guest.locator("#gameChoice")).toBeVisible();

  await guest.goto(link);
  await expect(guest.locator("#inviteTitle")).toBeVisible();
  await host.goto("/");
  for (const page of [host, guest]) await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
});

test("a rematch starts when both want it, and the second win brings less", async ({ browser }) => {
  const [loser, winner] = await startGame(browser);
  await giveUp(loser);
  await expect(winner.locator("#gameResultRating")).toContainText("1524 +24 rating");
  await expect(winner.locator("#resultOpponentRating")).toHaveText("Your opponent's rating: 1476");
  await expect(loser.locator("#resultOpponentRating")).toHaveText("Your opponent's rating: 1524");
  await expect(winner.locator("#rematchBtn")).toHaveText("Rematch");
  await expect(loser.locator("#rematchBtn")).toHaveText("Win it back");
  await loser.locator("#rematchBtn").click();
  await expect(loser.locator("#rematchStatus")).toHaveText("Waiting for your opponent…");
  await expect(loser.locator("#rematchBtn")).toBeDisabled();
  await expect(winner.locator("#rematchStatus")).toContainText("offers a rematch");

  // The offer can also be accepted in the lobby
  await winner.locator("#closeResultBtn").click();
  await winner.locator("#acceptRematchBtn").click();
  for (const page of [loser, winner]) {
    await expect(page.locator("#gameResult")).toBeHidden();
    await expect(page.locator("#rematchNotice")).toBeHidden();
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  }
  await giveUp(loser);
  await expect(winner.locator("#gameResultRating")).toContainText("1534 +10 rating");
  await expect(loser.locator("#gameResultRating")).toContainText("1466 −10 rating");

  // The opponent chooses somebody else
  await winner.locator("#rematchBtn").click();
  await expect(loser.locator("#rematchBtn")).toHaveText("Accept the rematch");
  await loser.locator("#playAgainBtn").click();
  await expect(winner.locator("#rematchStatus")).toHaveText("Your opponent cannot play a rematch now");
  // and may still change their mind: an offer reaches them during the search too
  await expect(loser.locator("#searchBtn")).toHaveClass(/search-btn--cancel/);
  await winner.locator("#rematchBtn").click();
  await loser.locator("#acceptRematchBtn").click();
  for (const page of [loser, winner]) await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);

  // An offer taken back by leaving for the lobby does not prevent one from the other side
  await giveUp(loser);
  await loser.locator("#rematchBtn").click();
  await expect(winner.locator("#rematchBtn")).toHaveText("Accept the rematch");
  await loser.locator("#closeResultBtn").click();
  await expect(winner.locator("#rematchStatus")).toHaveText("Your opponent cannot play a rematch now");
  await winner.locator("#rematchBtn").click();
  await expect(loser.locator("#rematchNotice")).toBeVisible();
});

test("an offer of a rematch is refused if nobody accepts it in time", async ({ browser }) => {
  const [loser, winner] = await startGame(browser);
  await giveUp(loser);
  await loser.locator("#rematchBtn").click();
  const accept = winner.locator("#rematchBtn");
  await expect(accept).toHaveText("Accept the rematch");
  const colour = () => accept.evaluate((e) => parseFloat(getComputedStyle(e).backgroundSize));
  await expect.poll(colour, { timeout: 10_000 }).toBeLessThan(70); // it runs out
  // The time goes on in the lobby
  await winner.locator("#closeResultBtn").click();
  const inLobby = winner.locator("#acceptRematchBtn");
  await expect(inLobby).toBeVisible();
  expect(await inLobby.evaluate((e) => parseFloat(getComputedStyle(e).backgroundSize))).toBeLessThan(70);
  await winner.setViewportSize({ width: 568, height: 270 });
  await expect(inLobby).toBeInViewport({ ratio: 1 });
  await expect(winner.locator("#rematchNotice")).toBeHidden({ timeout: 16_000 });
  // There the result takes the whole height
  await loser.setViewportSize({ width: 568, height: 270 });
  const height = () => loser.locator("#gameResult").evaluate((e) => e.getBoundingClientRect().height);
  await expect.poll(height).toBe(270);
  await expect(loser.locator("#rematchStatus")).toHaveText("Your opponent cannot play a rematch now");

  await expect(winner.locator("#searchBtn")).toHaveText("Find an opponent");
  await expect(winner.locator("#inviteBtn")).toBeInViewport({ ratio: 1 });
  // The rest is in the menu
  await expect(stats(winner)).toBeHidden();
  await choose(winner, "history");
  await expect(stats(winner)).toBeVisible();
  await expect(stats(winner)).toContainText("1524");
  await winner.locator("#historyCloseBtn").click();
  await expect(stats(winner)).toBeHidden();
});

test("games to watch are chosen by kind, also with the Back button of the browser", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const listed = (kind: string, n: number) =>
    Array.from({ length: n }, (_, i) => ({
      game_id: `${kind}-${i}`, kind, deck_size: 20, elapsed_time: 65, players: [{ username: `${kind}_a${i}`, rating: 1600 }, { username: `${kind}_b${i}`, rating: 1500 }],
    }));
  await page.routeWebSocket(/\/ws/, (ws) => {
    const server = ws.connectToServer();
    ws.onMessage((message) => {
      if (JSON.parse(String(message)).type !== "list_games") return server.send(message);
      ws.send(JSON.stringify({ type: "games", games: [...listed("durak", 10), ...listed("poker", 1)], count_by_kind: { durak: 12, poker: 1 } }));
    });
  });
  await page.reload(); // the route works only for a page loaded after it
  await register(page);

  const kind = (name: string) => page.locator(`#watchKinds [data-kind="${name}"]`);
  const rows = page.locator(".watch-row");
  await choose(page, "watch");
  await expect(kind("durak")).toContainText("Games: 12");
  await expect(kind("uno")).toContainText("Nobody");
  await expect(page.locator("#watchRows")).toBeHidden();
  await kind("durak").click();
  await expect(rows).toHaveCount(10);
  await expect(page.locator("#watchStatus")).toHaveText("10 of 12 games, the strongest players first");
  await page.goBack();
  await expect(kind("durak")).toBeFocused();
  await kind("poker").click();
  await expect(rows).toHaveCount(1);
  await page.locator("#watchBackBtn").click();
  await expect(kind("poker")).toBeVisible();

  // Next to each other on a wide window
  await page.setViewportSize({ width: 1280, height: 720 });
  await kind("poker").click();
  await expect(rows).toHaveCount(1);
  await kind("durak").click();
  await expect(rows).toHaveCount(10);
  await expect(kind("durak")).toHaveAttribute("aria-current", "true");
  await page.keyboard.press("Escape");
  await expect(page.locator("#watchDialog")).toBeHidden();

  // From the page of a game its own list opens at once, and the Back button leads to the page again
  await page.setViewportSize({ width: 375, height: 667 });
  await openGame(page, "uno");
  await page.locator("#watchKindBtn").click();
  await expect(page.locator("#watchGame")).toHaveText("Uno");
  await page.goBack();
  await expect(page.locator("#watchDialog")).toBeHidden();
  await expect(page.locator("#gameTitle")).toHaveText("Uno");

  // Nobody plays it: the search begins on its page
  await page.goBack();
  await choose(page, "watch");
  await kind("uno").click();
  await page.locator("#watchSearchBtn").click();
  await expect(page.locator("#searchGame")).toHaveText("Uno");
  await expect(page.locator("#watchKindBtn")).toBeHidden(); // or the search would go on unseen
  await page.locator("#searchBtn").click();
  await expect(page.locator("#gameTitle")).toHaveText("Uno");
  await expect(page.locator("#watchKindBtn")).toBeVisible();
  await page.goBack();
  await expect(page.locator("#gameChoice")).toBeVisible();
});
