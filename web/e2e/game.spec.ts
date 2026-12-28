import { expect, test, type Page, type WebSocketRoute } from "@playwright/test";
import { Mailbox } from "./mailbox";
import { askToGiveUp, byRole, choose, giveUp, HAND_SIZE, openClient, PASSWORD, openGame, register, setLanguage, startGame, stats } from "./players";
import { openSite } from "./site";

async function expectEmptyForms(page: Page): Promise<void> {
  const values = await page.locator("#authSection input").evaluateAll((all) => all.map((i) => (i as HTMLInputElement).value));
  expect(values).toEqual(values.map(() => ""));
  expect(values.length).toBeGreaterThan(0);
}

// Otherwise the games of all the tests stay open until the end and slow the browser down
test.afterEach(async ({ browser }) => {
  await Promise.all(browser.contexts().map((context) => context.close()));
});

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

  await choose(page, "logout");
  await expect(page.locator("#loginForm")).toBeVisible();
  for (const id of ["connectionStatus", "userInfo", "lobbySection"]) {
    await expect(page.locator(`#${id}`)).toBeHidden(); // they are for players only
  }
  await expectEmptyForms(page); // the next person at this computer must not find the password
  await page.locator("#loginUsername").fill(username);
  await page.locator("#loginPassword").fill("wrong-password");
  await page.locator("#loginBtn").click();
  await expect(page.locator(".toast-error")).toBeVisible();
  await expect(page.locator("#userInfo")).toBeHidden();

  await page.locator("#loginPassword").fill(PASSWORD);
  await page.locator("#loginBtn").click();
  await expect(page.locator("#currentUsername")).toHaveText(username);
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);
  await expectEmptyForms(page);
  await choose(page, "logout");
  await expect(page.locator("#loginForm")).toBeVisible();
  await expectEmptyForms(page);
  await expect(page.locator(".field-error:visible")).toHaveCount(0);
});

test("a player who forgot the password sets a new one by the link from a letter", async ({ browser }) => {
  const mailbox = await Mailbox.open();
  try {
    const page = await openClient(browser);
    const username = await register(page);
    const email = `${username}@example.com`;

    const visitor = await openClient(browser);
    await visitor.locator("#openForgotBtn").click();
    await expect(visitor.locator("#forgotEmail")).toBeFocused();
    await visitor.locator("#forgotEmail").fill("not an email");
    await visitor.locator("#forgotBtn").click();
    await expect(visitor.locator("#forgotEmailError")).toBeVisible();
    await expect(visitor.locator("#forgotSent")).toBeHidden();
    await visitor.locator("#forgotEmail").fill(email.toUpperCase());
    await visitor.keyboard.press("Enter");
    await expect(visitor.locator("#forgotSent")).toBeVisible();
    await expect.poll(() => mailbox.textTo(email)).toContain(username);
    const link = /http\S+/.exec(mailbox.textTo(email))?.[0] ?? "";

    // Also in a browser where somebody is signed in, and in an open page
    await page.goto(link);
    await expect(page.locator("#resetForm")).toBeVisible();
    await expect(page.locator("#userInfo")).toBeHidden();
    await page.reload();
    await expect(page.locator("#resetForm")).toBeVisible();
    await page.locator("#newPassword").fill("123");
    await page.locator("#resetBtn").click();
    await expect(page.locator("#newPasswordError")).toBeVisible();
    await page.locator("#newPassword").fill("a-new-password");
    await page.locator("#resetBtn").click();
    await expect(page.locator("#loginForm")).toBeVisible();
    expect(new URL(page.url()).hash).toBe("");
    await expect(page.locator("#loginUsername")).toHaveValue(username);
    await expect(page.locator("#newPassword")).toHaveValue("");

    await page.locator("#loginPassword").fill(PASSWORD);
    await page.locator("#loginBtn").click();
    await expect(page.locator(".toast-error")).toBeVisible();
    await page.locator("#loginPassword").fill("a-new-password");
    await page.locator("#loginBtn").click();
    await expect(page.locator("#currentUsername")).toHaveText(username);

    await visitor.goto(link); // it works only once
    await visitor.locator("#newPassword").fill("one-more-password");
    await visitor.locator("#resetBtn").click();
    await expect(visitor.locator(".toast-error")).toBeVisible();
    await expect(visitor.locator("#forgotForm")).toBeVisible();
  } finally {
    mailbox.close();
  }
});

test("the build does not publish its sources, a list of files or messages for developers", async ({ browser }) => {
  const [page] = await startGame(browser);
  const consoleMessages: string[] = [];
  page.on("console", (m) => consoleMessages.push(`${m.type()}: ${m.text()}`));
  await page.reload(); // returns to the game
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  expect(consoleMessages.filter((m) => /^(log|debug)/.test(m))).toEqual([]);

  const script = (await page.locator('script[type="module"]').getAttribute("src")) ?? "";
  const code = await (await page.request.get(script)).text();
  expect(code).not.toContain("sourceMappingURL");
  for (const path of [`${script}.map`, "/assets/"]) {
    expect((await page.request.get(path)).status(), path).toBe(404);
  }
});

test("server errors are shown in the chosen language", async ({ browser }) => {
  const page = await openClient(browser);
  await page.locator('#localeSwitcher [data-locale="ru"]').click();
  await page.locator("#loginUsername").fill("nobody_here");
  await page.locator("#loginPassword").fill("wrong-password");
  await page.locator("#loginBtn").click();
  await expect(page.locator(".toast-error")).toContainText("Неверное имя пользователя или пароль");
});

test("the header fits on a phone, also without a connection", async ({ browser }) => {
  const page = await openClient(browser);
  await page.setViewportSize({ width: 360, height: 640 });
  let online = true;
  let current: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    if (!online) return void ws.close({ code: 4500 });
    current = ws;
    ws.connectToServer();
  });
  await page.reload(); // the route works only for a page loaded after it
  await page.locator('#localeSwitcher [data-locale="ru"]').click(); // the longer texts
  await expect(page.locator('#localeSwitcher [data-locale="ru"]')).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator('#localeSwitcher [data-locale="en"]')).toHaveAttribute("aria-pressed", "false");
  await register(page);
  await expect(page.locator("#localeSwitcher")).toBeHidden(); // players have it in the settings
  const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
  expect(await fits()).toBe(true);
  await page.locator("#userInfo summary").click();
  await expect(page.locator("#logoutBtn")).toBeInViewport({ ratio: 1 });
  await page.keyboard.press("Escape");
  await expect(page.locator("#logoutBtn")).toBeHidden();

  online = false;
  await current?.close({ code: 4500, reason: "connection lost" });
  await expect(page.locator("#connectionStatus")).toHaveText("Не подключено");
  await expect(page.locator("#reconnectBtn")).toBeInViewport({ ratio: 1 });
  await expect(page.locator("#userInfo summary")).toBeInViewport({ ratio: 1 });
  expect(await fits()).toBe(true);
});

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
  const badge = page.locator("#connectionStatus");
  const button = page.locator("#reconnectBtn");
  await expect(button).toBeHidden();

  online = false;
  const before = connections;
  await current?.close({ code: 4500, reason: "connection lost" });
  // By now the pauses are 8 seconds and longer
  await expect.poll(() => connections, { timeout: 20_000 }).toBe(before + 4);
  online = true;
  await button.click();
  await expect(badge).toHaveClass(/ready/, { timeout: 3_000 });
  await expect(button).toBeHidden();

  // The connection of a lost network looks open, but is not used any more
  const used = connections;
  await page.evaluate(() => window.dispatchEvent(new Event("online")));
  await expect.poll(() => connections).toBe(used + 1);
  await expect(badge).toHaveClass(/ready/);
});

test("a new visitor sees the language of their browser and gets the page afresh", async ({ browser }) => {
  const context = await browser.newContext({ locale: "ru-RU" });
  const page = await context.newPage();
  const response = await page.goto("/");
  expect(response?.headers()["cache-control"]).toBe("no-store");
  await expect(page.locator("html")).toHaveAttribute("lang", "ru");
  await expect(page.locator("#loginBtn")).toHaveText("Войти");
  await page.locator('#localeSwitcher [data-locale="en"]').click();
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", "en"); // the choice is remembered
  for (const icon of await page.locator('link[rel="icon"], link[rel="apple-touch-icon"]').all()) {
    const href = (await icon.getAttribute("href")) ?? "";
    if (!href.startsWith("data:")) expect((await page.request.get(href)).status()).toBe(200);
  }
});

test("a name with a hyphen is accepted", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page, "mary-");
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
  await page.locator("#closeResultBtn").click();
  await choose(page, "history");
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
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);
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

async function inviteLink(host: Page): Promise<string> {
  const field = host.locator("#inviteLink");
  await expect(field).toHaveValue(/\/\?invite=[A-Z2-7]{12}$/);
  return field.inputValue();
}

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
  await expect(guest.locator("#registerForm")).toBeVisible();
  await register(guest);
  for (const page of [host, guest]) {
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
    await expect(page.locator("#invitePanel")).toBeHidden();
  }
  expect(await guest.locator("#gameId").textContent()).toBe(await host.locator("#gameId").textContent());
  expect(new URL(guest.url()).search).toBe("");

  // The link is good for one game
  const late = await openClient(browser, {}, link);
  await register(late);
  await expect(late.locator("#toast-container")).toContainText("no longer valid");
  await expect(late.locator("#gameChoice")).toBeVisible();
});

test("the game works under a path of another site", async ({ browser, baseURL }) => {
  const site = await openSite("/games", baseURL ?? "");
  try {
    const options = { serviceWorkers: "allow" } as const;
    const host = await openClient(browser, options, site.url);
    const missing: string[] = [];
    host.on("response", (response) => {
      if (response.status() === 404) missing.push(response.url());
    });
    const username = await register(host);
    await host.reload(); // the session is in a cookie with a path
    await expect(host.locator("#currentUsername")).toHaveText(username);
    await expect(host.locator("#connectionStatus")).toHaveClass(/ready/);
    expect(await host.evaluate(async () => (await navigator.serviceWorker.ready).scope)).toBe(site.url);

    const manifestURL = await host.locator('link[rel="manifest"]').evaluate((link) => (link as HTMLLinkElement).href);
    const manifest = await (await host.request.get(manifestURL)).json();
    for (const field of ["start_url", "scope"]) expect(new URL(manifest[field], manifestURL).href).toBe(site.url);
    for (const { src } of manifest.icons) {
      expect((await host.request.get(new URL(src, manifestURL).href)).status(), src).toBe(200);
    }

    await openGame(host);
    await host.locator("#inviteBtn").click();
    const link = await inviteLink(host);
    expect(link).toContain(`${site.url}?invite=`);
    const guest = await openClient(browser, options, link);
    await register(guest);
    for (const page of [host, guest]) await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
    expect(missing).toEqual([]);
  } finally {
    site.close();
  }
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

test("the title is in the middle, and only the keyboard outlines the menu after a dialog", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 375, height: 667 } });
  const fromMiddle = () =>
    page.locator("#app-title").evaluate((title) => {
      const { left, right } = title.getBoundingClientRect();
      return Math.abs((left + right) / 2 - document.documentElement.clientWidth / 2);
    });
  expect(await fromMiddle()).toBeLessThan(1); // with the flags
  await register(page);
  for (const width of [320, 375, 1280]) {
    await page.setViewportSize({ width, height: 667 });
    expect(await fromMiddle()).toBeLessThan(1);
  }

  const button = page.locator("#userInfo summary");
  const outline = () => button.evaluate((el) => getComputedStyle(el).outlineStyle);
  const dialog = page.locator("#settingsDialog");
  await choose(page, "settings");
  await page.locator("#settingsCloseBtn").click();
  await expect(dialog).toBeHidden();
  await expect(button).toBeFocused();
  expect(await outline()).toBe("none");
  await choose(page, "settings");
  await page.mouse.click(5, 5); // outside of the dialog
  await expect(dialog).toBeHidden();
  expect(await outline()).toBe("none");

  await page.keyboard.press("Enter");
  await page.locator("#settingsBtn").focus();
  await page.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();
  expect(await outline()).toBe("solid");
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
  await expect(winner.locator("#gameResultRating")).toHaveText("Rating: 1524 +24");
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
  await expect(winner.locator("#gameResultRating")).toHaveText("Rating: 1534 +10");
  await expect(loser.locator("#gameResultRating")).toHaveText("Rating: 1466 −10");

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
  await expect.poll(colour).toBeLessThan(70); // it runs out
  // The time goes on in the lobby
  await winner.locator("#closeResultBtn").click();
  const inLobby = winner.locator("#acceptRematchBtn");
  await expect(inLobby).toBeVisible();
  expect(await inLobby.evaluate((e) => parseFloat(getComputedStyle(e).backgroundSize))).toBeLessThan(70);
  // On a small phone on its side the button is below the text
  await winner.setViewportSize({ width: 568, height: 270 });
  const top = (selector: string) => winner.locator(selector).evaluate((e) => e.getBoundingClientRect().top);
  const below = async () => (await top("#acceptRematchBtn")) - (await top("#rematchNotice strong"));
  await expect.poll(below).toBeGreaterThan(10);
  await expect(winner.locator("#rematchNotice")).toBeHidden({ timeout: 6000 });
  // There the result takes the whole height
  await loser.setViewportSize({ width: 568, height: 270 });
  const height = () => loser.locator("#gameResult").evaluate((e) => e.getBoundingClientRect().height);
  await expect.poll(height).toBe(270);
  await expect(loser.locator("#rematchStatus")).toHaveText("Your opponent cannot play a rematch now");

  await expect(winner.locator("#searchBtn")).toHaveText("New game");
  await expect(winner.locator("#inviteBtn")).toBeInViewport({ ratio: 1 });
  // The rest is in the menu
  await expect(stats(winner)).toBeHidden();
  await winner.locator("#userInfo summary").click();
  await expect(stats(winner)).toContainText("1524");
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
    // The opponent does not see it until the end of the turn
    await expect(defender.locator("#tableCards .card--selected")).toHaveCount(1);
    await expect(defender.locator("#pickUpBtn")).toBeHidden();
    await defender.reload();
    await expect(defender.locator("#tableCards .card--selected")).toHaveCount(1);
    await expect(attacker.locator("#tableCards .defend-card-overlay")).toHaveCount(0);
    await expect(defender.locator("#endTurnBtn")).toHaveText("End turn");
    await defender.locator("#endTurnBtn").click();
    // The attacker may throw in more, or end the round: then the defender attacks
    await expect(attacker.locator("#tableCards .defend-card-overlay")).toBeVisible();
    await expect(defender.locator("#pickUpBtn")).toBeHidden();
    await expect(defender.locator("#endTurnBtn")).toBeHidden();
    await expect(attacker.locator("#endTurnBtn")).toHaveText("Done");
    await attacker.locator("#endTurnBtn").click();
    for (const page of pages) {
      await expect(page.locator("#tableCards .table-card-pair")).toHaveCount(0);
      await expect(page.locator("#tableCards .discard")).toHaveAccessibleName("Discarded: 2 cards");
    }
    expect((await byRole(pages))[0]).toBe(defender);
  }
  expect(defended).toBe(true);

  const [loser, winner] = pages;
  await giveUp(loser);
  await expect(loser.locator("#gameResultTitle")).toHaveText("You Lost");
  await expect(loser.locator("#gameResultRating")).toHaveText("Rating: 1476 −24");
  await expect(winner.locator("#gameResultTitle")).toContainText("You Won");
  await expect(winner.locator("#gameResultReason")).toHaveText(/^\S+ gave up\.$/);
  await expect(loser.locator("#gameResultReason")).toHaveText("You gave up.");
  await expect(winner.locator("#gameResultRating")).toHaveText("Rating: 1524 +24");
  await expect(stats(loser)).toContainText("Losses: 1");
  await expect(stats(winner)).toContainText("Wins: 1");

  // Both see the game in the history
  for (const [page, row] of [[loser, /Lost.*vs \S+ · gave up.*1476 \(−24\)/], [winner, /Won.*vs \S+ · gave up.*1524 \(\+24\)/]] as const) {
    await choose(page, "history");
    await expect(page.locator("#historyList li")).toHaveText([row]);
    await expect(page.locator("#historyMoreBtn")).toBeHidden();
    await page.keyboard.press("Escape");
    await expect(page.locator("#historySection")).toBeHidden();
  }

  // The result stays until it is closed, and the next game starts from it
  const firstGame = await winner.locator("#gameId").textContent();
  await winner.waitForTimeout(3500);
  await expect(winner.locator("#gameResult")).toBeVisible();
  for (const page of pages) {
    await page.locator("#playAgainBtn").click();
    await expect(page.locator("#gameResult")).toBeHidden();
    if (page === pages[0]) {
      await expect(page.locator("#searchTime")).toHaveText(/^0:0\d$/);
      await page.locator("#leaderboardBtn").click();
      await expect(page.locator("#leaderboardSection")).toBeVisible();
    }
  }
  await expect(pages[0].locator("#leaderboardSection")).toBeHidden({ timeout: 20_000 }); // the game has begun
  for (const page of pages) {
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE, { timeout: 20_000 });
    await expect(page.locator("#gameResult")).toBeHidden();
    await expect(page.locator("#giveUpBtn")).toBeEnabled();
    await expect(page.locator("#gameId")).not.toHaveText(firstGame ?? "");
  }

  // An open history is updated after the next game
  await choose(loser, "history");
  await giveUp(winner);
  await expect(loser.locator("#historyList li")).toHaveText([/Won/, /Lost/]);

  await loser.locator("#historyCloseBtn").click();

  // Each player finds themselves in the leaderboard, wherever they are ranked
  for (const page of pages) {
    await page.locator("#closeResultBtn").click();
    await page.locator("#leaderboardBtn").click();
    await expect(page.locator(".leaderboard-me")).toHaveText(/\(you\)\d+11$/); // one win, one loss
    await page.mouse.click(5, 300); // outside of the list
    await expect(page.locator("#leaderboardSection")).toBeHidden();
  }
  await setLanguage(loser, "ru");
  await choose(loser, "history");
  await expect(loser.locator("#historyList li").first()).toContainText("Победа");
  await loser.keyboard.press("Escape");
  await choose(loser, "logout");
  await expect(loser.locator("#historySection")).toBeHidden();
  await expect(loser.locator("#historyList li")).toHaveCount(0);
  await expect(loser.locator("#leaderboardSection")).toBeHidden();
});

test("a selected card can be taken back, and giving up has to be confirmed", async ({ browser }) => {
  const pages = await startGame(browser);
  const [attacker, defender] = await byRole(pages);
  await expect(attacker).toHaveTitle(/Your turn/);
  await expect(defender).not.toHaveTitle(/Your turn/);
  for (const page of pages) {
    await expect(page.locator(".player-avatar--active")).toHaveText(/^\d+$/); // the opponent's time is visible too
  }

  // With the mouse
  const cards = attacker.locator("#hand .card");
  const selected = attacker.locator("#tableCards .board-card-area--pending .card");
  const hidden = defender.locator("#tableCards .board-card-area--pending .card");
  await cards.first().click();
  await expect(hidden).toHaveCount(1);
  await selected.click();
  await expect(cards).toHaveCount(HAND_SIZE);
  await expect(hidden).toHaveCount(0);
  await expect(attacker.locator("#endTurnBtn")).toBeHidden();
  await expect(attacker.locator("#hand .draggable-card")).toHaveCount(HAND_SIZE); // any card can be chosen again

  // From the keyboard
  const code = await cards.nth(2).getAttribute("data-card");
  await cards.nth(2).click();
  await expect(hidden).toHaveCount(1);
  await expect(selected).toHaveAccessibleName(/^Take back: /);
  await selected.focus();
  await attacker.keyboard.press("Enter");
  await expect(hidden).toHaveCount(0);
  await expect(attacker.locator(`#hand [data-card="${code}"]`)).toBeFocused();

  await askToGiveUp(attacker);
  await expect(attacker.locator("#giveUpCancelBtn")).toBeFocused(); // Enter by mistake does no harm
  await attacker.keyboard.press("Enter");
  await expect(attacker.locator("#giveUpDialog")).toBeHidden();
  await askToGiveUp(attacker);
  await attacker.keyboard.press("Escape");
  await expect(attacker.locator("#giveUpDialog")).toBeHidden();
  await expect(cards).toHaveCount(HAND_SIZE);

  // The question disappears if the opponent ends the game first
  await askToGiveUp(attacker);
  await giveUp(defender);
  await expect(attacker.locator("#gameResultTitle")).toContainText("You Won");
  await expect(attacker.locator("#giveUpDialog")).toBeHidden();
  await expect(attacker).not.toHaveTitle(/Your turn/);
});

test("players do not see the journal, and the choice of sound is remembered", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await expect(page.locator("#logSection")).toHaveCount(0); // only `npm run dev` has it

  const sound = page.locator("#turnSoundBtn");
  await choose(page, "settings");
  await expect(sound).toHaveAttribute("aria-pressed", "false");
  await sound.click();
  await page.reload();
  await expect(sound).toHaveAttribute("aria-pressed", "true");
});

test("the whole game fits on the screen and can be played from the keyboard", async ({ browser }) => {
  const pages = await startGame(browser);
  for (const page of pages) {
    await expect(page.locator("#gameMenu summary")).toBeInViewport({ ratio: 1 });
    await expect(page.locator("#hand")).toBeInViewport({ ratio: 1 });
    await expect(page.locator("#currentPlayer")).toBeInViewport({ ratio: 1 });
  }
  // The table takes the whole height, with nothing to scroll
  for (const [width, height] of [[1920, 1080], [1280, 650], [768, 1024], [375, 667], [568, 320], [667, 331], [844, 390], [1000, 550], [1280, 720]]) {
    await pages[0].setViewportSize({ width, height });
    await expect(pages[0].locator("#gameMenu summary")).toBeInViewport({ ratio: 1 });
    await expect(pages[0].locator("#hand")).toBeInViewport({ ratio: 1 });
    await expect(pages[0].locator("#currentPlayer")).toBeInViewport({ ratio: 1 });
    const size = await pages[0].evaluate(() => ({
      page: document.documentElement.scrollHeight,
      table: document.getElementById("gameSection")!.getBoundingClientRect().bottom,
      // The picture of the table
      oval: ["width", "height"].map((side) =>
        parseFloat(getComputedStyle(document.getElementById("tableCards")!, "::before").getPropertyValue(side))
      ),
    }));
    expect(size.page, `${width}x${height}`).toBeLessThanOrEqual(height);
    expect(size.table, `${width}x${height}`).toBeGreaterThan(height - 60);
    // It lies across the screen, also on an upright phone, and is not stretched on a wide one
    expect(size.oval[0], `${width}x${height}`).toBeGreaterThan(size.oval[1] * 1.3);
    expect(size.oval[0], `${width}x${height}`).toBeLessThan(size.oval[1] * 3.1);
  }
  // A short hand takes one row, however wide the phone is
  for (let width = 320; width <= 430; width += 5) {
    await pages[0].setViewportSize({ width, height: 700 });
    const tops = await pages[0].locator("#hand .card").evaluateAll((all) => all.map((el) => (el as HTMLElement).offsetTop));
    expect(new Set(tops).size, `${width}px`).toBe(1);
  }
  await pages[0].setViewportSize({ width: 1280, height: 720 });
  // The names and the timers are at the cards, which lie in the middle
  const box = async (selector: string) => (await pages[0].locator(selector).boundingBox())!;
  const [section, plate, backs, mine] = [
    await box("#gameSection"), await box(".opponent-panel .player-plate"), await box(".opponent-hand"), await box(".player-bar .player-plate"),
  ];
  const middle = section.x + section.width / 2;
  expect(Math.abs(backs.x + backs.width / 2 - middle)).toBeLessThan(2);
  expect(Math.abs(mine.x + mine.width / 2 - middle)).toBeLessThan(2);
  expect(backs.x - plate.x - plate.width).toBeLessThan(20);

  const [attacker, defender] = await byRole(pages);
  const cards = attacker.locator("#hand .card");
  await cards.first().focus();
  await attacker.keyboard.press("ArrowRight");
  await expect(cards.nth(1)).toBeFocused();
  await attacker.keyboard.press("End");
  await expect(cards.nth(HAND_SIZE - 1)).toBeFocused();
  await expect(cards.nth(HAND_SIZE - 1)).toHaveAccessibleName(/ of (spades|hearts|diamonds|clubs)/);
  await attacker.keyboard.press("Enter");
  await expect(cards).toHaveCount(HAND_SIZE - 1);
  await expect(cards.nth(HAND_SIZE - 2)).toBeFocused(); // the focus stays in the hand
  await expect(attacker.locator("#endTurnBtn")).toBeVisible(); // appears when the server has answered
  // Safari on a Mac goes to buttons only with Option, unless this is changed in its settings
  await attacker.keyboard.press(test.info().project.name === "webkit" && process.platform === "darwin" ? "Alt+Tab" : "Tab");
  await expect(attacker.locator("#endTurnBtn")).toBeFocused();
  await attacker.keyboard.press("Enter");
  await expect(defender.locator("#tableCards .table-card-pair")).toHaveCount(1);
  await expect(cards.nth(HAND_SIZE - 2)).toBeFocused();
});

test("a window that shrinks during the deal does not scroll", async ({ browser }) => {
  const [page] = await startGame(browser);
  // The last cards of the opponent are still waiting at the deck
  const moving = () => page.evaluate(() => document.getAnimations().filter((a) => a.id === "card-move").length);
  expect(await moving()).toBeGreaterThan(0);
  // Counted right after the client has handled the event: a slow browser sends it late, and flights end by themselves
  await page.evaluate(() => {
    window.addEventListener("resize", () => {
      if (innerHeight !== 320) return;
      document.body.dataset.moving ??= String(document.getAnimations().filter((a) => a.id === "card-move").length);
    });
  });
  await page.setViewportSize({ width: 568, height: 320 });
  await expect(page.locator("body")).toHaveAttribute("data-moving", "0");
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollHeight)).toBeLessThanOrEqual(320);
});

test("a trump card that beats several cards asks which one", async ({ browser }) => {
  const page = await openClient(browser);
  const sent: { type: string; card?: string; attack_card?: string }[] = [];
  let me = "";
  await page.routeWebSocket(/\/ws/, (ws) => {
    ws.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      sent.push(message);
      // Every move is refused: the card returns to the hand with the state that the client asks for
      if (message.type === "select_defence") ws.send(JSON.stringify({ type: "error", code: "server_error", message: "Refused" }));
      if (!["get_active_game", "get_game_state"].includes(message.type)) return;
      ws.send(
        JSON.stringify({
          type: "game_state", game_id: "g1", finished: false, hand: ["2S", "9H"], round: 0, deck_size: 0,
          current_player: me, attacker_id: "other", defender_id: me, phase: "defend", trump_card: "3S",
          table_cards: { "7H": "", "7C": "" }, pending_attacks: [], pending_attacks_count: 0, pending_defence: {},
          players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: 3 }],
          winner: "", elapsed_time: 1, turn_elapsed_time: 0,
        })
      );
    });
  });
  page.on("response", async (response) => {
    if (response.url().endsWith("/api/register")) me = (await response.json()).data.user_id;
  });
  await page.reload(); // the route works only for a page loaded after it
  await register(page);

  const played = () => sent.filter((m) => m.type === "select_defence").map((m) => `${m.card}>${m.attack_card}`);
  const trump = page.locator('#hand [data-card="2S"]');
  const targets = page.locator("#tableCards .target-choice");
  await trump.focus();
  await page.keyboard.press("Enter");
  await expect(targets).toHaveCount(2);
  await page.keyboard.press("Escape");
  await expect(targets).toHaveCount(0);
  await expect(trump).toBeFocused();
  expect(played()).toEqual([]);

  await page.keyboard.press("Enter");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("Enter");
  await expect.poll(played).toEqual(["2S>7C"]);
  await expect(trump).toBeVisible();

  await trump.click();
  await targets.first().click();
  await expect.poll(played).toEqual(["2S>7C", "2S>7H"]);
  await expect(trump).toBeVisible();

  // Only one card can be beaten: no question
  await page.locator('#hand [data-card="9H"]').click();
  await expect.poll(played).toEqual(["2S>7C", "2S>7H", "9H>7H"]);
});

test("a new attack replaces the beaten cards, and any card can be played at once", async ({ browser }) => {
  const page = await openClient(browser);
  let me = "";
  let socket: WebSocketRoute | undefined;
  const send = (attacker: "me" | "other", table: Record<string, string>, extra = {}) => {
    const [attackerId, defenderId] = attacker === "me" ? [me, "other"] : ["other", me];
    const attacked = Object.keys(table).length > 0;
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand: ["8H", "QC", "JD"], round: 0, deck_size: 0,
        current_player: attacked ? defenderId : attackerId, attacker_id: attackerId, defender_id: defenderId,
        phase: attacked ? "defend" : "attack", trump_card: "3S", table_cards: table, pending_attacks: [],
        pending_attacks_count: 0, winner: "", elapsed_time: 1, turn_elapsed_time: 0,
        players: [{ id: me, username: "me", hand_size: 3 }, { id: "other", username: "other", hand_size: 3 }],
        ...extra,
      })
    );
  };
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage((raw) => {
      if (JSON.parse(String(raw)).type === "get_active_game") send("other", { "7H": "" });
    });
  });
  page.on("response", async (response) => {
    if (response.url().endsWith("/api/register")) me = (await response.json()).data.user_id;
  });
  await page.reload(); // the route works only for a page loaded after it
  await register(page);
  const pairs = page.locator("#tableCards .table-card-pair");
  const beaten = page.locator("#tableCards .defend-card-overlay");
  await expect(pairs).toHaveCount(1);

  // I beat the card and attack next: the beaten cards do not limit the choice
  send("me", {}, { hand: ["QC", "JD"], last_defended_pair: { attack_card: "7H", defend_card: "8H" } });
  await expect(beaten).toHaveCount(1);
  await expect(page.locator("#hand .draggable-card")).toHaveCount(2);

  // The opponent beats my card and attacks while it is still shown
  send("me", { QC: "" });
  send("other", {}, { last_defended_pair: { attack_card: "QC", defend_card: "KC" } });
  await expect(beaten).toHaveCount(1);
  await expect(page.locator("#pickUpBtn")).toBeHidden();
  send("other", { "9S": "" });
  await expect(beaten).toHaveCount(0);
  await expect(page.locator("#pickUpBtn")).toBeVisible();
  await page.waitForTimeout(2500); // longer than the beaten cards are shown
  await expect(pairs).toHaveCount(1);
  await expect(page.locator("#pickUpBtn")).toBeVisible();
});

test("the attacker throws in cards while the opponent is defending", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  const sent: string[] = [];
  let socket: WebSocketRoute | undefined;
  const send = (hand: string[], table: Record<string, string>, extra = {}) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand, round: 0, deck_size: 10, current_player: "other",
        attacker_id: me, defender_id: "other", phase: "defend", trump_card: "6S", table_cards: table, pending_attacks: [],
        pending_attacks_count: 0, winner: "", elapsed_time: 1, turn_elapsed_time: 0,
        players: [{ id: me, username: "me", hand_size: hand.length }, { id: "other", username: "other", hand_size: 4 }],
        ...extra,
      })
    );
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      if (message.type === "get_active_game") send(["7D", "8C", "QH"], { "7H": "" });
      if (["play_card", "end_turn"].includes(message.type)) sent.push([message.type, message.card].filter(Boolean).join(" "));
    });
  });
  await page.reload();
  const playable = page.locator("#hand .draggable-card");
  const codes = () => playable.evaluateAll((all) => all.map((el) => (el as HTMLElement).dataset.card));
  const hint = page.getByText("Defending, you can add");
  await expect.poll(codes).toEqual(["7D"]);
  await expect(hint).toBeVisible();
  await expect(page.locator("#endTurnBtn")).toBeHidden();
  await playable.click();
  await expect.poll(() => sent).toEqual(["play_card 7D"]);

  // The opponent beats a card while I am dragging another one: the hand is rebuilt under it
  send(["8C", "8D", "QH"], { "7H": "8H", "7D": "" });
  await expect.poll(codes).toEqual(["8C", "8D"]);
  await page.locator('#hand [data-card="8D"]').hover(); // waits until it lies still
  const from = (await page.locator('#hand [data-card="8D"]').boundingBox())!;
  const to = (await page.locator("#tableCards .board-cards").boundingBox())!;
  await page.mouse.down();
  await page.mouse.move(from.x + 15, from.y - 40, { steps: 5 });
  await expect(page.locator(".touch-drag-image")).toHaveCount(1);
  send(["8C", "8D", "QH"], { "7H": "8H", "7D": "9D" });
  await expect(page.locator("#tableCards .defend-card-overlay")).toHaveCount(2);
  await page.mouse.move(to.x + to.width / 2, to.y + 10, { steps: 5 });
  await page.mouse.up();
  await expect.poll(() => sent).toEqual(["play_card 7D", "play_card 8D"]);
  // It is on the table before the server answers, and does not appear in the hand again
  await expect(page.locator('#tableCards [data-card="8D"]')).toHaveCount(1);
  await expect(page.locator('#hand [data-card="8D"]')).toHaveCount(0);
  await page.mouse.move(to.x, to.y + 40, { steps: 3 });
  await expect(page.locator(".touch-drag-image")).toHaveCount(0);

  // All are beaten: it is my turn to add cards or to end the round
  send(["8C", "QH"], { "7H": "8H", "7D": "9D", "8D": "10D" }, { phase: "attack", current_player: me });
  await expect(page.locator("#endTurnBtn")).toHaveText("Done");
  await expect.poll(codes).toEqual(["8C"]);
  await playable.click();
  await expect(page.locator("#endTurnBtn")).toHaveText("End turn");
  await page.locator("#tableCards .card--selected").click(); // taken back
  await expect(page.locator("#endTurnBtn")).toHaveText("Done");
  await page.locator("#endTurnBtn").click();
  await expect.poll(() => sent.at(-1)).toBe("end_turn");
});

test("a player learns that the recovery of a password does not work now", async ({ browser }) => {
  const page = await openClient(browser, { locale: "ru-RU" });
  const text = "Функция восстановления пароля в данный момент недоступна";
  await page.locator("#openForgotBtn").click();
  await page.locator("#forgotEmail").fill("me@example.com");
  const answers = [
    { status: 503, json: { status: "error", code: "email_unavailable", message: "" } },
    { status: 502, body: "<html>Bad gateway</html>" },
    null,
  ];
  for (const answer of answers) {
    await page.route("**/api/forgot-password", (route) => (answer ? route.fulfill(answer) : route.abort()), { times: 1 });
    await page.locator("#forgotBtn").click();
    await expect(page.locator(".toast-error").last()).toContainText(text);
    await expect(page.locator("#forgotSent")).toBeHidden();
    await page.locator(".toast-close").last().click();
    await expect(page.locator(".toast-error")).toHaveCount(0);
  }
});

test("sign-in, lobby and search fit on a phone on its side", async ({ browser }) => {
  const page = await openClient(browser, { locale: "ru-RU" }); // the longer texts
  const fits = async (screen: string) => {
    // 270px: a small phone with the address bar in sight
    for (const [width, height] of [[568, 270], [640, 270], [667, 331], [760, 340], [844, 390]]) {
      await page.setViewportSize({ width, height });
      const overflow = () =>
        page.evaluate(() => {
          const { scrollWidth, scrollHeight } = document.documentElement;
          return [scrollWidth - innerWidth, scrollHeight - innerHeight];
        });
      await expect.poll(overflow, `${screen} ${width}x${height}`).toEqual([0, 0]);
    }
  };
  await fits("sign-in");
  await page.locator("#loginBtn").click();
  await expect(page.locator("#loginPasswordError")).toBeVisible();
  await fits("sign-in with errors");

  await page.locator("#openForgotBtn").click();
  await fits("forgotten password");
  await page.locator("#forgotBtn").click();
  await expect(page.locator("#forgotEmailError")).toBeVisible();
  await fits("forgotten password with an error");

  await page.locator("#openRegisterBtn").click();
  await fits("registration");
  // What appears under the password does not move the button
  const top = () => page.locator("#registerBtn").evaluate((el) => el.getBoundingClientRect().top);
  const before = await top();
  await page.locator("#regPassword").fill("abc");
  await expect(page.locator("#regPasswordError")).toBeVisible();
  expect(await top()).toBe(before);
  await page.locator("#regPassword").fill(PASSWORD);
  await expect(page.locator("#regPasswordStrength")).toBeVisible();
  expect(await top()).toBe(before);

  await page.locator("#regPassword").fill("abc");
  await page.locator("#registerBtn").click();
  await expect(page.locator("#regUsernameError")).toBeVisible();
  await fits("registration with errors");
  await page.locator("#regPassword").fill(PASSWORD);
  await expect(page.locator("#regPasswordStrength")).toBeVisible();
  await fits("registration with the strength of the password");

  await page.reload();
  await register(page, "a_long_");
  await fits("lobby");
  await openGame(page);
  await fits("the page of the game");
  await page.locator("#userInfo summary").click();
  await fits("menu");
  await page.setViewportSize({ width: 568, height: 270 });
  await expect(page.locator("#logoutBtn")).toBeInViewport({ ratio: 1 });
  await page.locator("#userInfo summary").click();
  await choose(page, "settings");
  await expect(page.locator("#fourColorsBtn")).toBeInViewport({ ratio: 1 });
  await page.keyboard.press("Escape");
  await expect(page.locator("#settingsDialog")).toBeHidden();
  const search = page.locator("#searchBtn");
  await search.click();
  await expect(search).toHaveClass(/search-btn--cancel/);
  await fits("search");
  await search.click();
  await page.locator("#inviteBtn").click();
  await expect(page.locator("#inviteLink")).toBeVisible();
  await fits("invite");
  await page.locator("#cancelInviteBtn").click();
});

/** Moves a finger: real touches in Chromium; WebKit can only be sent the events that a finger causes. */
async function finger(page: Page): Promise<(type: "down" | "move" | "up", x: number, y: number) => Promise<void>> {
  if (test.info().project.name === "chromium") {
    const cdp = await page.context().newCDPSession(page);
    const types = { down: "touchStart", move: "touchMove", up: "touchEnd" } as const;
    return async (type, x, y) => {
      await cdp.send("Input.dispatchTouchEvent", { type: types[type], touchPoints: type === "up" ? [] : [{ x, y }] });
    };
  }
  return (type, x, y) =>
    page.evaluate(
      ([name, clientX, clientY]) => {
        const event = { bubbles: true, cancelable: true, pointerId: 7, pointerType: "touch", clientX, clientY };
        const target = name === "down" ? document.elementFromPoint(clientX, clientY) : document.body;
        target?.dispatchEvent(new PointerEvent(`pointer${name}`, event));
      },
      [type, x, y] as [string, number, number]
    );
}

test("cards can be dragged with a finger on a phone on its side", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 667, height: 331 }, hasTouch: true });
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  const sent: string[] = [];
  let socket: WebSocketRoute | undefined;
  const send = (attack: boolean, hand: string[], table: Record<string, string>, extra = {}) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand, round: 0, deck_size: 10, current_player: me,
        attacker_id: attack ? me : "other", defender_id: attack ? "other" : me, phase: attack ? "attack" : "defend",
        trump_card: "6S", table_cards: table, pending_attacks: [], pending_attacks_count: 0, winner: "", elapsed_time: 1,
        turn_elapsed_time: 0,
        players: [{ id: me, username: "me", hand_size: hand.length }, { id: "other", username: "other", hand_size: 6 }],
        ...extra,
      })
    );
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage((raw) => {
      const { type, card, attack_card: target } = JSON.parse(String(raw));
      if (type === "get_active_game") send(true, ["7D", "8C", "QH"], {});
      if (["play_card", "select_defence"].includes(type)) sent.push([card, target].filter(Boolean).join(" on "));
    });
  });
  await page.reload();
  const touch = await finger(page);
  const image = page.locator(".touch-drag-image");
  const middle = async (selector: string) => {
    await page.locator(selector).hover(); // waits until it lies still
    // and then lifts the card
    await page.locator(selector).evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
    const box = (await page.locator(selector).boundingBox())!;
    return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  };
  const card = (code: string) => middle(`#hand [data-card="${code}"]`);
  /** The card is held above the finger */
  const moveTo = async (from: { x: number; y: number }, to: { x: number; y: number }) => {
    for (let i = 1; i <= 5; i++) {
      await touch("move", from.x + ((to.x - from.x) * i) / 5, from.y + ((to.y + 36 - from.y) * i) / 5);
    }
  };

  // Back into the hand: nothing is played
  const eight = await card("8C");
  await touch("down", eight.x, eight.y);
  await touch("move", eight.x + 30, eight.y);
  await expect(image).toHaveCount(1);
  await touch("up", eight.x + 30, eight.y);
  await expect(image).toHaveCount(0);
  await expect(page.locator("#hand .card-drag-source-hidden")).toHaveCount(0);
  expect(sent).toEqual([]);

  // A tap still plays, and only once, even right after the dragging
  await page.touchscreen.tap(eight.x, eight.y);
  await expect.poll(() => sent).toEqual(["8C"]);
  await page.waitForTimeout(600); // a late "click" would play another card or take this one back
  expect(sent).toEqual(["8C"]);

  // Attack, after the card has been selected and taken back
  send(true, ["7D", "8C", "QH"], {}, { pending_attacks: ["8C"], pending_attacks_count: 1 });
  send(true, ["7D", "8C", "QH"], {});
  const queen = await card("QH");
  const board = await middle("#tableCards .board");
  await touch("down", queen.x, queen.y);
  await moveTo(queen, board);
  await touch("up", board.x, board.y + 36);
  await expect(image).toHaveCount(0);
  await expect.poll(() => sent.length).toBe(2);
  expect(sent[1]).toBe("QH");

  // Defend: the trump can beat both cards. The hand is rebuilt under the finger
  send(false, ["9S", "8C", "QH"], { "7H": "", "7D": "" });
  await expect(page.locator("#tableCards .droppable-attack-zone")).toHaveCount(2);
  const trump = await card("9S");
  const target = await middle("#tableCards .droppable-attack-zone:nth-child(2)");
  await touch("down", trump.x, trump.y);
  await moveTo(trump, target);
  send(false, ["9S", "8C", "QH", "KC"], { "7H": "", "7D": "" });
  await expect(page.locator("#hand .card")).toHaveCount(4);
  await expect(image).toHaveCount(1);
  await expect(page.locator('#hand [data-card="9S"]')).toHaveClass(/card-drag-source-hidden/);
  await touch("move", target.x + 2, target.y + 36);
  await expect(page.locator("#tableCards .droppable-attack-zone:nth-child(2)")).toHaveClass(/drag-over-zone/);
  await touch("up", target.x + 2, target.y + 36);
  await expect.poll(() => sent.length).toBe(3);
  expect(sent[2]).toBe("9S on 7D");
  await expect(image).toHaveCount(0);
});

test("the defender can change their mind until the end of the turn", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  const sent: string[] = [];
  const hand = ["9S", "8H", "QD"];
  const chosen: Record<string, string> = {};
  await page.routeWebSocket(/\/ws/, (ws) => {
    ws.onMessage((raw) => {
      const { type, card, attack_card: target } = JSON.parse(String(raw));
      if (type === "end_turn") sent.push(type);
      if (["select_defence", "unselect_card"].includes(type)) {
        sent.push([type, card, target].filter(Boolean).join(" "));
        for (const attack of Object.keys(chosen)) if (chosen[attack] === card) delete chosen[attack];
        if (target) chosen[target] = card;
      } else if (type !== "get_active_game") return;
      ws.send(
        JSON.stringify({
          type: "game_state", game_id: "g1", finished: false, hand, round: 0, deck_size: 10, current_player: me,
          attacker_id: "other", defender_id: me, phase: "defend", trump_card: "6S", table_cards: { "7H": "", "7D": "" },
          pending_attacks: [], pending_attacks_count: 0, pending_defence: chosen, winner: "", elapsed_time: 1, turn_elapsed_time: 0,
          players: [{ id: me, username: "me", hand_size: 3 }, { id: "other", username: "other", hand_size: 6 }],
        })
      );
    });
  });
  await page.reload();
  const inHand = (code: string) => page.locator(`#hand [data-card="${code}"]`);
  const onTable = (code: string) => page.locator(`#tableCards .card--selected[data-card="${code}"]`);
  const pair = (n: number) => page.locator(`#tableCards .table-card-pair:nth-child(${n})`);
  const image = page.locator(".touch-drag-image");
  const place = async (code: string) => {
    await inHand(code).evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
    return inHand(code).boundingBox();
  };

  // Dropped past the table, a card goes straight back, and lies as before
  await inHand("8H").hover();
  await page.mouse.move(2, 2);
  const before = await place("8H");
  await inHand("8H").hover();
  await page.mouse.down();
  await page.mouse.move(100, 60, { steps: 5 });
  await expect(image).toHaveCount(1);
  await page.mouse.up();
  await expect(inHand("8H")).toHaveClass(/card-drag-source-hidden/); // there is only one card on the screen
  await expect(image).toHaveCSS("opacity", "1");
  await expect(image).toHaveCount(0);
  await expect(inHand("8H")).not.toHaveClass(/card-drag-source-hidden/);
  expect(await place("8H")).toEqual(before);
  expect(sent).toEqual([]);

  // The trump on one card, then on the other one
  await inHand("9S").dragTo(pair(1));
  await expect(onTable("9S")).toHaveCount(1);
  await expect(page.locator("#endTurnBtn")).toBeHidden();
  await onTable("9S").dragTo(pair(2));
  await expect(pair(2).locator('[data-card="9S"]')).toHaveCount(1);
  await inHand("8H").click(); // there is only one place for it
  await expect(pair(1).locator('[data-card="8H"]')).toHaveCount(1);
  await expect(page.locator("#endTurnBtn")).toHaveText("End turn");
  await expect(page.locator("#pickUpBtn")).toBeHidden();

  // Back into the hand by dragging, and by a click
  await onTable("9S").dragTo(page.locator("#hand"));
  await expect(inHand("9S")).toHaveCount(1);
  await expect(page.locator("#endTurnBtn")).toBeHidden();
  await inHand("QD").dragTo(pair(2));
  await onTable("QD").click();
  await expect(inHand("QD")).toHaveCount(1);
  await inHand("QD").dragTo(pair(2));
  await page.locator("#endTurnBtn").click();
  await expect.poll(() => sent).toEqual([
    "select_defence 9S 7H", "select_defence 9S 7D", "select_defence 8H 7H", "unselect_card 9S",
    "select_defence QD 7D", "unselect_card QD", "select_defence QD 7D", "end_turn",
  ]);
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
  await expect(first.locator("#searchStatus")).toContainText("1");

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

test("a game that ended without a connection does not stay on the screen", async ({ browser }) => {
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
  await expect(first.locator("#gameSection")).toBeHidden({ timeout: 20_000 });
  await expect(first.locator("#searchBtn")).toBeVisible();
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
  await expect(attacker.locator("#connectionStatus")).toHaveClass(/ready/);

  await attacker.locator("#endTurnBtn").click();
  await expect(defender.locator("#tableCards .table-card-pair")).toHaveCount(1);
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
  await expect(second.locator("#connectionStatus")).toHaveClass(/ready/);
  online = true;
  await expect(first.locator("#otherTabSection")).toBeVisible({ timeout: 15_000 });
  await second.waitForTimeout(4_000);
  await expect(second.locator("#connectionStatus")).toHaveClass(/ready/);
  expect(connections()).toBe(1);
});

test("a login in one tab does not sign it out when the other one is disconnected", async ({ browser }) => {
  const first = await openClient(browser);
  const second = await first.context().newPage();
  await second.goto("/"); // shows the sign-in form, because nobody has signed in yet
  const username = await register(first);
  await second.locator("#loginUsername").fill(username);
  await second.locator("#loginPassword").fill(PASSWORD);
  await second.locator("#loginBtn").click();
  await expect(second.locator("#connectionStatus")).toHaveClass(/ready/);
  await expect(first.locator("#loginForm")).toBeVisible(); // its session has ended
  await second.reload();
  await expect(second.locator("#currentUsername")).toHaveText(username);
  await expect(second.locator("#connectionStatus")).toHaveClass(/ready/);

  // A logout in a tab that has given way ends the session as well
  await first.reload();
  await expect(second.locator("#otherTabSection")).toBeVisible();
  await choose(second, "logout");
  await second.reload();
  await expect(second.locator("#loginForm")).toBeVisible();
});

test("cards fly between the deck, the table and the hands", async ({ browser }) => {
  const [attacker, defender] = await byRole(await startGame(browser));
  for (const page of [attacker, defender]) {
    await page.waitForTimeout(1000); // the cards have been dealt
    await page.evaluate(() => {
      const flights: string[] = [];
      Object.assign(window, { flights });
      const animate = Element.prototype.animate;
      Element.prototype.animate = function (keyframes, options) {
        if (keyframes && "scale" in keyframes) {
          const places = { "#hand": "to the hand", ".opponent-hand": "to the opponent", "#tableCards": "to the table" };
          const place = Object.entries(places).find(([selector]) => this.closest(selector));
          flights.push(place ? place[1] : "from the table");
        }
        return animate.call(this, keyframes, options);
      };
    });
  }
  const flights = (page: typeof attacker) => page.evaluate(() => (window as unknown as { flights: string[] }).flights);

  // The defender sees the opponent select a card, take it back, select it again and show it
  const selected = defender.locator("#tableCards .board-card-area--pending .card");
  await attacker.locator("#hand .draggable-card").first().click();
  await expect(selected).toHaveCount(1);
  await expect.poll(() => flights(defender)).toEqual(["to the table"]);
  await attacker.waitForTimeout(600); // the flight is over
  await attacker.locator("#tableCards .card--selected").click();
  await expect(selected).toHaveCount(0);
  await expect.poll(() => flights(defender)).toEqual(["to the table", "from the table"]);
  await attacker.locator("#hand .draggable-card").first().click();
  await expect(selected).toHaveCount(1);
  await defender.waitForTimeout(600);
  await attacker.locator("#endTurnBtn").click();
  const seen = ["to the table", "from the table", "to the table", "to the table"];
  await expect.poll(() => flights(defender)).toEqual(seen);
  await expect(defender.locator(".card-ghost, .card-cover")).toHaveCount(0);

  await defender.emulateMedia({ reducedMotion: "reduce" });
  // The attacker's own card did the same. A flight is started anew when the server's answer rebuilds the table
  const own = (await flights(attacker)).filter((flight, i, all) => flight !== all[i - 1]);
  expect(own).toEqual(["to the table", "to the hand", "to the table"]);
  await attacker.evaluate(() => ((window as unknown as { flights: string[] }).flights.length = 0));
  await defender.locator("#pickUpBtn").click();
  await expect(defender.locator("#hand .card")).toHaveCount(HAND_SIZE + 1);
  await expect(attacker.locator("#hand .card")).toHaveCount(HAND_SIZE);

  // The attacker sees the card leave for the opponent, and draws a new one
  await expect.poll(async () => new Set(await flights(attacker))).toEqual(new Set(["from the table", "to the hand"]));
  await expect(attacker.locator(".card-ghost, .card-cover")).toHaveCount(0); // nothing is left behind
  // The defender has asked the system for less motion
  expect(await flights(defender)).toEqual(seen);
});

test("the last move is shown before the result", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  const send = (extra: object) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand: ["9H"], round: 3, deck_size: 0,
        current_player: "other", attacker_id: me, defender_id: "other", phase: "defend", trump_card: "3S",
        table_cards: { "7H": "" }, pending_attacks: [], pending_attacks_count: 0, winner: "",
        players: [{ id: me, username: "me", hand_size: 1 }, { id: "other", username: "other", hand_size: 1 }],
        elapsed_time: 1, turn_elapsed_time: 0, ...extra,
      })
    );
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage((raw) => {
      if (JSON.parse(String(raw)).type === "get_active_game") send({});
    });
  });
  await page.reload();
  await expect(page.locator("#tableCards .table-card-pair")).toHaveCount(1);

  // The opponent beats the attack with their last card. The page itself notes when things appear:
  // the pause is too short to be noticed from outside.
  await page.evaluate(() => {
    const seen: Record<string, number> = {};
    (window as unknown as { seen: typeof seen }).seen = seen;
    const note = (name: string, visible: boolean) => {
      if (visible) seen[name] ??= performance.now();
    };
    new MutationObserver(() => {
      note("card", !!document.querySelector('#tableCards .defend-card-overlay[data-card="8H"]'));
      for (const id of ["gameResult", "lobbySection"]) note(id, !!document.getElementById(id)?.getClientRects().length);
    }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["class"] });
  });
  send({
    finished: true, finish_reason: "cards", winner: me, phase: "finished", current_player: "", attacker_id: "", defender_id: "",
    table_cards: {}, last_defended_pair: { attack_card: "7H", defend_card: "8H" },
    players: [{ id: me, username: "me", hand_size: 1 }, { id: "other", username: "other", hand_size: 0 }],
  });
  await expect(page.locator("#gameResultTitle")).toBeVisible();
  const seen = await page.evaluate(() => (window as unknown as { seen: Record<string, number> }).seen);
  expect(seen.gameResult - seen.card).toBeGreaterThan(500);
  expect(seen.lobbySection).toBeUndefined();
  await expect(page.locator("#gameResultTitle")).toBeFocused();
  await page.waitForTimeout(1500); // the beaten cards must not fly over the result
  await expect(page.locator(".card-ghost, .card-cover")).toHaveCount(0);

  // Giving up is not a move: the result is there at once
  await page.reload();
  await expect(page.locator("#tableCards .table-card-pair")).toHaveCount(1);
  send({ finished: true, finish_reason: "give_up", winner: "other", phase: "finished", current_player: "" });
  await expect(page.locator("#gameResult")).toBeVisible({ timeout: 400 });
});

test("the effects mark the trump, the turn and the victory", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
  });
  await page.reload();
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);
  const newGame = (id: string) => socket?.send(JSON.stringify({ type: "new_game", game_id: id }));
  const send = (id: string, extra = {}) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: id, finished: false, hand: [`${id.slice(1)}H`, "KC"], round: 0, deck_size: 40,
        current_player: "other", attacker_id: "other", defender_id: me, phase: "attack", trump_card: "3S",
        table_cards: {}, pending_attacks: [], pending_attacks_count: 0, winner: "",
        players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: 2 }],
        elapsed_time: 1, turn_elapsed_time: 0, ...extra,
      })
    );
  const trump = page.locator(".trump-call");
  const table = page.locator("#gameSection");

  newGame("g5");
  send("g5");
  await expect(trump.locator('[data-suit="S"] path')).toBeVisible();
  await expect(table).not.toHaveClass(/my-turn/);
  await expect(trump).toHaveCount(0); // gone by itself
  await expect(page.locator(".card-cover")).toHaveCount(0);

  // The trump does not cover the cards of a quick opponent
  const attack = { phase: "defend", current_player: me, table_cards: { "7H": "" } };
  newGame("g6");
  send("g6");
  await expect(trump).toHaveCount(1);
  send("g6", attack);
  await expect(page.locator("#tableCards .table-card-pair")).toHaveCount(1);
  expect(await trump.count()).toBe(0);
  await expect(table).toHaveClass(/my-turn/);

  const end = { ...attack, finished: true, finish_reason: "give_up", phase: "finished", current_player: "" };
  send("g6", { ...end, winner: "other" });
  await expect(page.locator(".salute__piece")).toHaveCount(40);
  await expect(table).not.toHaveClass(/my-turn/);
  await expect(page.locator(".salute")).toHaveCount(0);

  // A defeat is not celebrated, and nothing moves if the system asks for that
  newGame("g8");
  send("g8", attack);
  send("g8", { ...end, winner: me });
  await expect(page.locator("#gameResultTitle")).toHaveText("You Lost");
  expect(await page.locator(".salute").count()).toBe(0);
  await page.emulateMedia({ reducedMotion: "reduce" });
  newGame("g9");
  send("g9");
  await expect(page.locator("#hand .card")).toHaveCount(2);
  expect(await trump.count()).toBe(0);
  send("g9", { ...end, winner: "other" });
  await expect(page.locator("#gameResultTitle")).toContainText("You Won");
  expect(await page.locator(".salute").count()).toBe(0);
});

test("the sign-in screen: the cards stay clear of the form, and the password can be shown", async ({ browser }) => {
  const page = await openClient(browser);
  const fan = page.locator("#authFan .card");
  for (const [width, height] of [[1280, 720], [1024, 768], [760, 900], [721, 900], [720, 900], [375, 667], [320, 568]]) {
    await page.setViewportSize({ width, height });
    await expect(fan).toHaveCount(4);
    const gaps = await page.evaluate(async () => {
      const cards = [...document.querySelectorAll<HTMLElement>("#authFan .card")];
      await Promise.all(cards.flatMap((card) => card.getAnimations().map((a) => a.finished)));
      const boxes = cards.map((card) => card.getBoundingClientRect());
      const own = document.querySelector(".auth-intro")!.getBoundingClientRect();
      const title = document.querySelector(".auth-intro__title")!.getBoundingClientRect();
      const left = Math.min(...boxes.map((b) => b.left)) - own.left;
      const right = own.right - Math.max(...boxes.map((b) => b.right));
      const above = Math.min(...boxes.map((b) => b.top)) - own.top;
      const below = title.top - Math.max(...boxes.map((b) => b.bottom));
      return { left, right, above, below, overflow: document.documentElement.scrollWidth - innerWidth };
    });
    expect(Math.min(gaps.left, gaps.right, gaps.above, gaps.below), `${width}: ${JSON.stringify(gaps)}`).toBeGreaterThanOrEqual(0);
    expect(Math.abs(gaps.left - gaps.right), `centered at ${width}`).toBeLessThan(2);
    expect(gaps.overflow).toBeLessThanOrEqual(0);
  }

  // Everything a new player needs fits on a phone
  await page.setViewportSize({ width: 375, height: 667 });
  await page.locator("#openRegisterBtn").click();
  await expect(page.locator("#openRegisterBtn")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("#registerBtn")).toBeInViewport({ ratio: 1 });
  for (const [width, height] of [[667, 331], [1280, 720], [375, 667]]) {
    await page.setViewportSize({ width, height });
    await expect(fan.first()).toBeInViewport({ ratio: 1 }); // the cards stay for a new player too
  }

  const password = page.locator("#regPassword");
  const eye = page.locator('[data-reveals="regPassword"]');
  await password.fill("secret-password");
  await eye.click();
  await expect(password).toHaveAttribute("type", "text");
  await expect(eye).toHaveAttribute("aria-pressed", "true");
  await expect(eye.locator(".icon__off")).toHaveCSS("display", "inline");
  await page.locator("#openLoginBtn").click();
  await expect(page.locator("#loginForm")).toBeVisible();
  await expect(password).toHaveAttribute("type", "password"); // hidden again
});

test("moves are read aloud and the suits get their own colours if the player wants it", async ({ browser }) => {
  const page = await openClient(browser);
  await page.addInitScript(() => {
    const spoken: string[] = [];
    Object.assign(window, { spoken });
    Object.defineProperty(window, "speechSynthesis", {
      value: { speak: (u: SpeechSynthesisUtterance) => u.text && spoken.push(u.text), cancel() {} },
    });
  });
  const spoken = () => page.evaluate(() => (window as unknown as { spoken: string[] }).spoken);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();
  await expect.poll(() => !!socket).toBe(true);
  const send = (table: Record<string, string>, current: string) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand: ["9D", "QC"], round: 0, deck_size: 10,
        current_player: current, attacker_id: "other", defender_id: me, phase: current === me ? "defend" : "attack",
        trump_card: "6S", table_cards: table, pending_attacks: [], pending_attacks_count: 0, winner: "",
        elapsed_time: 1, turn_elapsed_time: 0,
        players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: 6 }],
      })
    );
  send({}, "other");
  await expect(page.locator("#announcer")).toHaveText("Trump Suit: spades");

  const colour = (card: string) => page.locator(`#hand [data-card="${card}"]`).evaluate((e) => getComputedStyle(e).color);
  expect([await colour("9D"), await colour("QC")]).toEqual(["rgb(200, 36, 47)", "rgb(28, 36, 48)"]);
  await choose(page, "settings");
  await page.locator("#fourColorsBtn").click();
  await page.locator("#speechBtn").click();
  await expect(page.locator("#speechBtn")).toHaveAttribute("aria-pressed", "true");
  expect([await colour("9D"), await colour("QC")]).toEqual(["rgb(31, 95, 196)", "rgb(27, 122, 61)"]);

  send({ "7D": "" }, me);
  await expect(page.locator("#announcer")).toHaveText("Your opponent plays: 7 of diamonds");
  expect(await spoken()).toEqual(["Moves will be read aloud", "Your opponent plays: 7 of diamonds. Your turn"]);
  await page.reload();
  await expect(page.locator("#fourColorsBtn")).toHaveAttribute("aria-pressed", "true"); // remembered
  await expect(page.locator("#speechBtn")).toHaveAttribute("aria-pressed", "true");
});

test("a new player can read the rules and is warned about missed turns", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await openGame(page);
  const rules = page.locator("#rulesDialog");
  await page.locator("#rulesBtn").click();
  await expect(rules).toBeVisible();
  await expect(rules).toContainText("36 cards");
  await expect(rules.locator("h4")).toHaveCount(10);
  await page.locator("#rulesDoneBtn").click();
  await expect(rules).toBeHidden();

  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  const send = (missed: number, extra = {}) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand: ["9C", "QH"], round: 0, deck_size: 10,
        current_player: "other", attacker_id: me, defender_id: "other", phase: "defend", trump_card: "6S",
        table_cards: { "7D": "" }, pending_attacks: [], pending_attacks_count: 0, winner: "", elapsed_time: 1,
        turn_elapsed_time: 0, missed_turns: missed, max_missed_turns: 3,
        players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: 6 }],
        ...extra,
      })
    );
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();

  // The rules do not cover a game that has just begun
  await page.locator("#rulesBtn").click();
  await expect(rules).toBeVisible();
  await expect.poll(() => !!socket).toBe(true);
  send(1);
  await expect(rules).toBeHidden();
  socket?.send(JSON.stringify({ type: "turn_missed", game_id: "g1", action: "attack", cards: ["7D"] }));
  await expect(page.locator(".toast-message")).toContainText("Time is up: 7♦");
  await expect(page.locator(".toast-message")).toContainText("1 of 3");
  const warning = page.locator("#missedTurns");
  await expect(warning).toHaveText("Missed 1 of 3");

  send(2);
  await expect(warning).toHaveText("Miss again and lose");
  for (const [width, height] of [[568, 320], [667, 331], [320, 568], [375, 667], [1280, 720]]) {
    await page.setViewportSize({ width, height });
    const overflow = () =>
      page.evaluate(() => {
        const { scrollWidth, scrollHeight } = document.documentElement;
        return [scrollWidth - innerWidth, Math.max(0, scrollHeight - innerHeight)];
      });
    await expect.poll(overflow, `${width}x${height}`).toEqual([0, 0]);
  }

  await page.locator("#gameMenu summary").click();
  await page.locator("#gameRulesBtn").click();
  await expect(rules).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(rules).toBeHidden();
  send(0);
  await expect(warning).toHaveText("");
});

test("a game can be watched without seeing the cards in the hands", async ({ browser }) => {
  const [attacker, defender] = await byRole(await startGame(browser));
  const names = [await attacker.locator("#currentUsername").textContent(), await defender.locator("#currentUsername").textContent()];
  const watcher = await openClient(browser);
  const received: { type: string; hand?: string[]; pending_attacks?: string[] }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);

  const open = async () => {
    await choose(watcher, "watch");
    const row = watcher.locator(".watch-row", { hasText: names[0]! });
    await expect(row).toContainText(names[1]!);
    await row.getByRole("button").click();
    await expect(watcher.locator("#watchDialog")).toBeHidden();
    await expect(watcher.locator("#hand .face-down")).toHaveCount(HAND_SIZE);
  };
  await open();
  await expect(watcher.locator(".opponent-hand .face-down")).toHaveCount(HAND_SIZE);
  await expect(watcher.locator("#missedTurns")).toHaveText("Watching");
  await expect(watcher.locator("#turnHint")).toHaveText(`Choosing a card: ${names[0]}`);
  await expect(watcher.locator("#gameMenu #giveUpBtn")).toHaveClass(/hidden/);

  // The chosen card stays face down until the turn ends
  const card = attacker.locator("#hand .draggable-card").first();
  const code = await card.getAttribute("data-card");
  await card.click();
  await expect(watcher.locator(".board-card-area--pending .face-down")).toHaveCount(1);
  await expect(watcher.locator("#hand .card, .opponent-hand .card")).toHaveCount(2 * HAND_SIZE - 1);
  await attacker.locator("#endTurnBtn").click();
  await expect(watcher.locator(`.table-card-pair [data-card="${code}"]`)).toBeVisible();
  const states = received.filter((m) => m.type === "watch_state");
  expect(states.length).toBeGreaterThan(2);
  expect(states.flatMap((m) => [...(m.hand ?? []), ...(m.pending_attacks ?? [])])).toEqual([]);
  expect(received.some((m) => m.type === "game_state")).toBe(false);

  for (const [width, height] of [[568, 270], [667, 331], [320, 568], [375, 667], [1280, 720]]) {
    await watcher.setViewportSize({ width, height });
    await expect(watcher.locator("#stopWatchBtn")).toBeInViewport({ ratio: 1 });
    const overflow = () =>
      watcher.evaluate(() => [document.documentElement.scrollWidth - innerWidth, Math.max(0, document.documentElement.scrollHeight - innerHeight)]);
    await expect.poll(overflow, `${width}x${height}`).toEqual([0, 0]);
  }

  await watcher.locator("#stopWatchBtn").click();
  await expect(watcher.locator("#gameChoice")).toBeVisible();
  await defender.locator("#pickUpBtn").click();
  await expect(attacker.locator(".table-card-pair")).toHaveCount(0);

  await choose(watcher, "watch");
  await watcher.locator(".watch-row", { hasText: names[0]! }).getByRole("button").click();
  await expect(watcher.locator("#stopWatchBtn")).toBeVisible();
  await giveUp(attacker);
  await expect(watcher.locator("#gameResultTitle")).toHaveText(`${names[1]} wins!`);
  await expect(watcher.locator("#gameResultReason")).toHaveText(`${names[0]} gave up.`);
  await expect(watcher.locator("#gameResultRating")).toBeHidden();
  await expect(watcher.locator("#rematchBtn")).toBeHidden();
  await watcher.locator("#closeResultBtn").click();
  await expect(watcher.locator("#gameChoice")).toBeVisible();
});

test("nothing moves or covers the table during a game", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await setLanguage(page, "ru"); // the longer texts
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();
  await expect.poll(() => !!socket).toBe(true);
  const send = (opponentCards: number, extra = {}) =>
    socket?.send(
      JSON.stringify({
        type: "game_state", game_id: "g1", finished: false, hand: ["9C", "QH"], round: 0, deck_size: 0,
        current_player: me, attacker_id: "other", defender_id: me, phase: "defend", trump_card: "6S",
        table_cards: { "7D": "8D", "7S": "" }, pending_attacks: [], pending_attacks_count: 0, winner: "", elapsed_time: 1,
        turn_elapsed_time: 0, missed_turns: 0, max_missed_turns: 3,
        players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: opponentCards }],
        ...extra,
      })
    );
  const boxes = () =>
    page.evaluate(() =>
      ["tableCards", "hand"].map((id) => {
        const { top, bottom } = document.getElementById(id)!.getBoundingClientRect();
        return [Math.round(top), Math.round(bottom)];
      })
    );
  const info = page.locator("#gameInfoContainer");

  for (const [width, height] of [[1280, 720], [1600, 1000], [768, 1024], [390, 844], [320, 568], [667, 331]]) {
    const size = `${width}x${height}`;
    await page.setViewportSize({ width, height });
    send(1);
    await expect(page.locator(".opponent-hand .card")).toHaveCount(1);
    // One card is beaten, and there is nothing for the other
    await expect(page.locator("#turnHint")).toHaveText("Отбиться нечем");
    const before = await boxes();

    // The opponent has no cards left
    send(0);
    await expect(page.locator(".opponent-hand .card")).toHaveCount(0);
    expect(await boxes(), `${size}: no cards`).toEqual(before);
    // A warning and other hints
    send(0, { missed_turns: 2 });
    await expect(page.locator("#missedTurns")).not.toHaveText("");
    expect(await boxes(), `${size}: a warning`).toEqual(before);
    send(0, { current_player: "other", attacker_id: me, defender_id: "other", table_cards: {}, phase: "attack" });
    await expect(page.locator("#missedTurns")).toHaveText("");
    expect(await boxes(), `${size}: another turn`).toEqual(before);

    // The information lies over the table and closes like a menu
    await page.locator("#gameMenu summary").click();
    await page.locator("#toggleGameInfoBtn").click();
    await expect(info).toBeInViewport({ ratio: 1 });
    expect(await boxes(), `${size}: information`).toEqual(before);
    await page.keyboard.press("Escape");
    await expect(info).toBeHidden();

    // A message leaves the turn and the buttons in sight
    socket?.send(JSON.stringify({ type: "turn_missed", game_id: "g1", action: "attack", cards: ["7D"] }));
    const toast = page.locator(".toast").last();
    await expect(toast).toBeVisible();
    const gap = () =>
      page.evaluate(() => {
        const bar = document.querySelector(".player-status")!.getBoundingClientRect();
        const box = [...document.querySelectorAll(".toast")].at(-1)!.getBoundingClientRect();
        return Math.max(bar.top - box.bottom, box.top - bar.bottom, bar.left - box.right, box.left - bar.right);
      });
    expect(await gap(), `${size}: message`).toBeGreaterThanOrEqual(0);
    await toast.locator(".toast-close").click();
    await expect(page.locator(".toast")).toHaveCount(0);
  }
});

test("the state of the connection is only shown in a test environment", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await page.locator("#userInfo summary").click();
  await expect(page.locator("#connectionStatus")).toBeVisible();
  // As in production: the server does not say that it is a test
  await page.route("**/api/refresh", async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    expect(body.data.test_environment).toBe(true);
    delete body.data.test_environment;
    await route.fulfill({ response, json: body });
  });
  await page.reload();
  await expect(page.locator("#connectionStatus")).toHaveClass(/ready/);
  await page.locator("#userInfo summary").click();
  await expect(page.locator("#logoutBtn")).toBeVisible();
  await expect(page.locator("#connectionStatus")).toBeHidden();
});

test("the theme is dark until the player chooses another one", async ({ browser }) => {
  const page = await openClient(browser, { colorScheme: "light" });
  const html = page.locator("html");
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  await expect(html).toHaveAttribute("data-theme", "dark");
  expect(await background()).toBe("rgb(12, 42, 32)");

  await register(page);
  await choose(page, "settings");
  await expect(page.locator('[data-theme-choice="dark"]')).toHaveAttribute("aria-pressed", "true");
  await page.locator('[data-theme-choice="system"]').click();
  await expect(html).toHaveAttribute("data-theme", "light");
  expect(await background()).toBe("rgb(241, 245, 242)");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(html).toHaveAttribute("data-theme", "dark");

  const light = page.locator('[data-theme-choice="light"]');
  await light.click();
  await expect(light).toHaveAttribute("aria-pressed", "true");
  await expect(html).toHaveAttribute("data-theme", "light");
  // The choice is remembered, and the page has it before the client starts
  await page.route("**/assets/*.js", (route) => route.abort());
  await page.reload();
  await expect(html).toHaveAttribute("data-theme", "light");
});

test("the game can be installed and says when there is no network", async ({ browser, browserName }) => {
  const page = await openClient(browser, { serviceWorkers: "allow" });
  const href = (await page.locator('link[rel="manifest"]').getAttribute("href")) ?? "";
  const response = await page.request.get(href);
  expect(response.headers()["content-type"]).toContain("application/json");
  for (const icon of (await response.json()).icons as { src: string }[]) {
    expect((await page.request.get(icon.src)).headers()["content-type"], icon.src).toBe("image/png");
  }

  // Offered in the settings only if the browser can do it
  await register(page);
  await page.evaluate(() => {
    const offer = Object.assign(new Event("beforeinstallprompt"), { prompt: () => (document.title = "asked") });
    window.dispatchEvent(offer);
  });
  await choose(page, "settings");
  await page.locator("#installBtn").click();
  await expect(page).toHaveTitle("asked");
  await expect(page.locator("#installBtn")).toHaveClass(/hidden/);

  test.skip(browserName === "webkit", "Playwright cannot take WebKit offline with a service worker");
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.context().setOffline(true);
  await page.goto("/?invite=abc");
  await expect(page.getByRole("heading", { name: "No connection" })).toBeVisible();
  await expect(page.locator("body")).toHaveCSS("display", "grid"); // with its styles
  await page.context().setOffline(false);
  // Not the address after it: the server soon says that there is no such invite, and the page removes it
  const opened = page.waitForRequest((request) => request.isNavigationRequest() && request.url().includes("invite=abc"));
  await page.getByRole("link", { name: "Try again" }).click();
  await opened;
  await expect(page.locator("#main")).toBeVisible();
});
