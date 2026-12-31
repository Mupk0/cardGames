import { expect, type Page, type WebSocketRoute } from "@playwright/test";
import { byRole, choose, closeClients, expectConnected, giveUp, HAND_SIZE, openAuthForm, openClient, openGame, PASSWORD, register, startGame } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

test("the player can reconnect without waiting for the next attempt", async ({ browser }) => {
  const page = await openClient(browser);
  let online = true;
  let current: WebSocketRoute | undefined;
  let connections = 0;
  await page.routeWebSocket(/\/ws/, (ws) => {
    connections++;
    if (!online) return void ws.close({ code: 4500 });
    current = ws;
    ws.connectToServer();
  });
  await page.reload(); // the route works only for a page loaded after it
  await register(page);
  const button = page.locator("#reconnectBtn");
  await expect(button).toBeHidden();

  online = false;
  const before = connections;
  await current?.close({ code: 4500, reason: "connection lost" });
  // By now the pauses are 8 seconds and longer
  await expect.poll(() => connections, { timeout: 20_000 }).toBe(before + 4);
  online = true;
  await button.click();
  await expectConnected(page, 3_000);
  await expect(button).toBeHidden();

  // The connection of a lost network looks open, but is not used any more
  const used = connections;
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await expect.poll(() => connections).toBe(used + 1);
  await expectConnected(page);
});

test("the search goes on after a lost connection", async ({ browser }) => {
  const [first, second] = [await openClient(browser), await openClient(browser)];
  let connections = 0;
  let current: WebSocketRoute | undefined;
  let server: WebSocketRoute | undefined;
  await first.routeWebSocket(/\/ws/, (ws) => {
    connections++;
    current = ws;
    server = ws.connectToServer();
  });
  await first.reload(); // the route works only for a page loaded after it
  await register(first);
  await register(second);
  await openGame(first);
  await openGame(second);
  await first.locator("#searchBtn").click();
  await expect(first.locator("#searchBtn")).toHaveClass(/search-btn--cancel/);

  const before = connections;
  await server?.close();
  await current?.close({ code: 4500, reason: "connection lost" });
  await expect.poll(() => connections, { timeout: 15_000 }).toBe(before + 1);
  await expect(first.locator("#searchBtn")).toHaveClass(/search-btn--cancel/);

  await second.locator("#searchBtn").click();
  for (const page of [first, second]) {
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE, { timeout: 20_000 });
  }
});

test("a player learns that the game has ended without a connection", async ({ browser }) => {
  const [first, second] = [await openClient(browser), await openClient(browser)];
  let online = true;
  let current: WebSocketRoute | undefined;
  let server: WebSocketRoute | undefined;
  await first.routeWebSocket(/\/ws/, (ws) => {
    if (!online) {
      void ws.close({ code: 4500 });
      return;
    }
    current = ws;
    server = ws.connectToServer();
  });
  await first.reload(); // the route works only for a page loaded after it
  for (const page of [first, second]) {
    await register(page);
    await openGame(page);
    await page.locator("#searchBtn").click();
  }
  await expect(first.locator("#hand .card")).toHaveCount(HAND_SIZE, { timeout: 20_000 });
  online = false;
  await server?.close();
  await current?.close({ code: 4500, reason: "connection lost" });
  await giveUp(second);
  await expect(second.locator("#gameResult")).toBeVisible();
  online = true;
  await expect(first.locator("#gameResultTitle")).toHaveText("You Won!", { timeout: 20_000 });
  await expect(first.locator("#gameResultReason")).toContainText("Your last game ended while you were away.");
  await expect(first.locator("#resultChange")).toHaveText("+24");
  await first.locator("#closeResultBtn").click();
  await expect(first.locator("#searchBtn")).toBeVisible();
});

test("a player who opens the page again learns the result once", async ({ browser }) => {
  const [first, second] = await startGame(browser);
  const url = first.url();
  await first.goto("about:blank");
  await expect(second.locator("#opponentsContainer .player-note")).toHaveText("No connection");
  await giveUp(second);
  await expect(second.locator("#gameResult")).toBeVisible();
  await first.goto(url);
  await expect(first.locator("#gameResultReason")).toContainText("Your last game ended while you were away.");
  await expect(first.locator("#resultRating")).toHaveText("1524");
  await first.reload();
  await expect(first.locator("#gameChoice")).toBeVisible();
  await expect(first.locator("#gameResult")).toBeHidden();
});

test("after a reload only the loading is seen before the game", async ({ browser }) => {
  const [page] = await startGame(browser);
  await page.addInitScript(() => {
    const seen = new Set<string>();
    Object.assign(window, { seenSections: seen });
    const look = () => {
      for (const id of ["authSection", "lobbySection", "loadingSection", "gameSection"]) {
        if (document.getElementById(id)?.checkVisibility()) seen.add(id);
      }
      requestAnimationFrame(look);
    };
    look();
  });
  // The connection waits until the test has seen the loading: a slow browser can miss a short one
  let connect = () => {};
  const seenLoading = new Promise<void>((done) => (connect = done));
  await page.route("**/api/ws-ticket", async (route) => {
    await seenLoading;
    await route.continue();
  });
  await page.reload();
  await expect(page.locator("#loadingText")).toHaveText("Loading...");
  await expect(page.locator("#loadingText")).toBeVisible();
  connect();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  const seen = await page.evaluate(() => [...(window as unknown as { seenSections: Set<string> }).seenSections]);
  expect(seen).toEqual(["loadingSection", "gameSection"]);
});

test("the game goes on after a reload and a lost connection", async ({ browser }) => {
  const pages = await startGame(browser);
  const [attacker, defender] = await byRole(pages);
  await attacker.locator("#hand .draggable-card").first().click();
  await expect(defender.locator("#tableCards .board-card-area--pending .card")).toHaveCount(1);

  // From now on the connection goes through the test, which can break it.
  let connections = 0;
  let current: WebSocketRoute | undefined;
  await attacker.routeWebSocket(/\/ws/, (ws) => {
    connections++;
    current = ws;
    ws.connectToServer();
  });
  await attacker.reload();
  await expect(attacker.locator("#hand .card")).toHaveCount(HAND_SIZE - 1); // the selected card is on the table
  await expect(attacker.locator("#tableCards .board-card-area--pending .card")).toHaveCount(1);

  await current?.close({ code: 4500, reason: "connection lost" });
  await expect.poll(() => connections, { timeout: 15_000 }).toBe(2);
  await expectConnected(attacker);

  await attacker.locator("#endTurnBtn").click();
  await expect(defender.locator("#tableCards .table-card-pair")).toHaveCount(1);
});

test("the opponent sees that the connection is lost and is back", async ({ browser }) => {
  const [first, second] = await startGame(browser);
  const note = second.locator("#opponentsContainer .player-note");
  await expect(note).toHaveText("6 cards");
  await expect(second.locator("#opponentsContainer .player-rating")).toHaveText("Rating: 1500");
  const url = first.url();
  await first.goto("about:blank");
  await expect(note).toHaveText("No connection");
  await expect(second.locator("#gameResult")).toBeHidden();
  await first.goto(url);
  await expect(first.locator("#hand .card")).toHaveCount(HAND_SIZE);
  await expect(note).toHaveText("6 cards");
});

/** Counts the connections of a page. */
function countConnections(page: Page): () => number {
  let n = 0;
  page.on("websocket", () => n++);
  return () => n;
}

test("the game is played only in the tab that was opened last", async ({ browser }) => {
  const pages = await startGame(browser);
  const [first, opponent] = await byRole(pages);
  await expect(first.locator("#otherTabSection")).toBeHidden();
  const firstConnections = countConnections(first);

  const second = await first.context().newPage();
  const secondConnections = countConnections(second);
  await second.goto("/");
  await expect(second.locator("#hand .card")).toHaveCount(HAND_SIZE);
  await expect(first.locator("#otherTabSection")).toBeVisible();
  for (const id of ["gameSection", "lobbySection", "reconnectBtn", "inviteBtn"]) {
    await expect(first.locator(`#${id}`)).toBeHidden(); // no moves here
  }

  // Neither time nor the network nor a look at the tab brings the first one back
  for (const event of ["online", "visibilitychange"]) {
    await first.evaluate((name) => (name === "online" ? window : document).dispatchEvent(new Event(name)), event);
  }
  await first.waitForTimeout(5_000); // the first attempt to reconnect used to come after 3 seconds
  expect(firstConnections()).toBe(0);
  expect(secondConnections()).toBe(1);

  await second.locator("#hand .draggable-card").first().click();
  await second.locator("#endTurnBtn").click();
  await expect(opponent.locator("#tableCards .table-card-pair")).toHaveCount(1);

  // The player goes on in the first tab, and the second one gives way in the same manner
  await first.locator("#playHereBtn").click();
  await expect(first.locator("#hand .card")).toHaveCount(HAND_SIZE - 1);
  await expect(first.locator("#tableCards .table-card-pair")).toHaveCount(1);
  await expect(second.locator("#otherTabSection")).toBeVisible();
  await second.waitForTimeout(4_000);
  expect(firstConnections()).toBe(1);
  expect(secondConnections()).toBe(1);

  // A reload is a new tab: it takes the game
  await second.reload();
  await expect(second.locator("#hand .card")).toHaveCount(HAND_SIZE - 1);
  await expect(first.locator("#otherTabSection")).toBeVisible();
  await expect(opponent.locator("#gameResult")).toBeHidden(); // nobody has lost
});

test("a tab without a connection does not take the game from a newer one", async ({ browser }) => {
  const first = await openClient(browser);
  let online = true;
  let current: WebSocketRoute | undefined;
  let server: WebSocketRoute | undefined;
  await first.routeWebSocket(/\/ws/, (ws) => {
    if (!online) return void ws.close({ code: 4500 });
    current = ws;
    server = ws.connectToServer();
  });
  await first.reload(); // the route works only for a page loaded after it
  await register(first);
  online = false;
  await server?.close();
  await current?.close({ code: 4500, reason: "connection lost" });
  await expect(first.locator("#reconnectBtn")).toBeVisible();

  const second = await first.context().newPage();
  const connections = countConnections(second);
  await second.goto("/");
  await expectConnected(second);
  online = true;
  await expect(first.locator("#otherTabSection")).toBeVisible({ timeout: 15_000 });
  await second.waitForTimeout(4_000);
  await expectConnected(second);
  expect(connections()).toBe(1);
});

test("a login in one tab does not sign it out when the other one is disconnected", async ({ browser }) => {
  const first = await openClient(browser);
  const second = await first.context().newPage();
  await second.goto("/"); // shows the first screen, because nobody has signed in yet
  const username = await register(first);
  await openAuthForm(second, "login");
  await second.locator("#loginUsername").fill(username);
  await second.locator("#loginPassword").fill(PASSWORD);
  await second.locator("#loginBtn").click();
  await expectConnected(second);
  await expect(first.locator("#loginForm")).toBeVisible(); // its session has ended
  await second.reload();
  await expect(second.locator("#currentUsername")).toHaveText(username);
  await expectConnected(second);

  // A logout in a tab that has given way ends the session as well
  await first.reload();
  await expect(second.locator("#otherTabSection")).toBeVisible();
  await choose(second, "logout");
  await second.reload();
  await expect(second.locator("#loginForm")).toBeVisible();
});
