import { expect, test, type WebSocketRoute } from "@playwright/test";
import { byRole, openClient, PASSWORD, register, startGame } from "./players";

test("register, log out and log in", async ({ browser }) => {
  const page = await openClient(browser);
  const username = await register(page);

  // The access token must not be stored where scripts can find it
  expect(await page.evaluate(() => Object.keys(localStorage).sort())).not.toContain("authToken");

  // The session survives a reload, also when it interrupts the refresh of the previous one
  for (const delay of [0, 5, 15, 30, 60]) {
    await page.reload({ waitUntil: "load" });
    await page.waitForTimeout(delay);
  }
  await expect(page.locator("#currentUsername")).toHaveText(username);
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);

  await page.locator("#logoutBtn").click();
  await expect(page.locator("#loginForm")).toBeVisible();
  await page.locator("#loginUsername").fill(username);
  await page.locator("#loginPassword").fill("wrong-password");
  await page.locator("#loginBtn").click();
  await expect(page.locator(".toast-error")).toBeVisible();
  await expect(page.locator("#userInfo")).toBeHidden();

  await page.locator("#loginPassword").fill(PASSWORD);
  await page.locator("#loginBtn").click();
  await expect(page.locator("#currentUsername")).toHaveText(username);
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);
});

test("server errors are shown in the chosen language", async ({ browser }) => {
  const page = await openClient(browser);
  await page.locator("#localeSelect").selectOption("ru");
  await page.locator("#loginUsername").fill("nobody_here");
  await page.locator("#loginPassword").fill("wrong-password");
  await page.locator("#loginBtn").click();
  await expect(page.locator(".toast-error")).toContainText("Неверное имя пользователя или пароль");
});

test("a name with a hyphen is accepted, and the journal is in Russian", async ({ browser }) => {
  const page = await openClient(browser);
  await page.locator("#localeSelect").selectOption("ru");
  await register(page, "mary-");
  await page.locator("#searchBtn").click();
  await page.locator("#searchBtn").click();
  await page.locator("#logoutBtn").click();

  const journal = page.locator("#log");
  await expect(journal).toContainText("Вы вышли из аккаунта");
  await expect(journal).toContainText("Поиск отменён");
  expect(await journal.innerText()).not.toMatch(/[a-z]{3,}/i);
});

test("an unexpected client error is reported without personal data", async ({ browser }) => {
  const page = await openClient(browser);
  const username = await register(page);
  const reported = page.waitForResponse("**/api/client-errors");
  await page.evaluate(() => {
    setTimeout(() => {
      throw new Error("e2e test error of alice@example.com");
    });
  });
  const response = await reported;
  expect(response.status()).toBe(204);
  const request = response.request();
  expect(request.postData()).toContain("e2e test error of <email>");
  expect(request.postData()).not.toContain(username);
  expect((await request.allHeaders()).cookie).toBeUndefined();
});

test("the search can be cancelled", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const button = page.locator("#searchBtn");
  await button.click();
  await expect(button).toHaveClass(/search-btn--cancel/);
  await button.click();
  await expect(button).toHaveClass(/search-btn--default/);
});

test("attack, defend by dragging and give up", async ({ browser }) => {
  const pages = await startGame(browser);

  // The cards are random: attack until the defender is able to beat a card.
  let defended = false;
  for (let turn = 0; turn < 20 && !defended; turn++) {
    const [attacker, defender] = await byRole(pages);
    await attacker.locator("#hand .draggable-card").first().click();
    await expect(defender.locator("#tableCards .board-card-area--pending .card")).toHaveCount(1); // face down
    await attacker.locator("#endTurnBtn").click();
    const target = defender.locator("#tableCards .table-card-pair");
    await expect(target).toHaveCount(1);

    const beating = defender.locator("#hand .draggable-card");
    if ((await beating.count()) === 0) {
      await defender.locator("#pickUpBtn").click();
      await expect(target).toHaveCount(0);
      continue;
    }
    await beating.first().dragTo(target);
    defended = true;
    // The beaten pair stays on the table for two seconds, then the defender attacks.
    await expect(attacker.locator("#tableCards .defend-card-overlay")).toBeVisible();
    for (const page of pages) {
      await expect(page.locator("#tableCards .table-card-pair")).toHaveCount(0);
    }
    expect((await byRole(pages))[0]).toBe(defender);
  }
  expect(defended).toBe(true);

  const [loser, winner] = pages;
  await loser.locator("#giveUpBtn").click();
  await expect(loser.locator(".toast-error")).toBeVisible();
  await expect(winner.locator(".toast-success").last()).toBeVisible();
  await expect(loser.locator("#userLosses")).toHaveText("1");
  await expect(winner.locator("#userWins")).toHaveText("1");
  await expect(winner.locator("#searchBtn")).toBeVisible();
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
  await expect(attacker.locator("#hand .card")).toHaveCount(4); // the selected card is on the table
  await expect(attacker.locator("#tableCards .board-card-area--pending .card")).toHaveCount(1);

  await current?.close({ code: 4500, reason: "connection lost" });
  await expect.poll(() => connections, { timeout: 15_000 }).toBe(2);
  await expect(attacker.locator("#connectionStatus")).toHaveClass(/ready/);

  await attacker.locator("#endTurnBtn").click();
  await expect(defender.locator("#tableCards .table-card-pair")).toHaveCount(1);
});
