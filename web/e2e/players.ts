import { randomInt, randomUUID } from "node:crypto";
import { expect, type Browser, type BrowserContextOptions, type Page } from "@playwright/test";

export const PASSWORD = "e2e-password-1";

/** Opens the client as a new visitor with their own cookies, storage and IP address. */
export async function openClient(browser: Browser, options: BrowserContextOptions = {}, path = "/"): Promise<Page> {
  const ip = `10.${randomInt(256)}.${randomInt(256)}.${randomInt(1, 255)}`;
  const context = await browser.newContext({
    extraHTTPHeaders: { "X-Forwarded-For": ip },
    // The table and the hand must be visible together here: a drag cannot start if the page has to scroll.
    viewport: { width: 1280, height: 720 },
    ...options,
  });
  const page = await context.newPage();
  await page.goto(path);
  return page;
}

/** For afterEach: otherwise the games of all the tests stay open until the end and slow the browser down. */
export async function closeClients({ browser }: { browser: Browser }): Promise<void> {
  await Promise.all(browser.contexts().map((context) => context.close()));
}

/** The header of a signed-in player offers to reconnect until there is a connection. */
export async function expectConnected(page: Page, timeout?: number): Promise<void> {
  const connected = page.locator(".app-header:not(.app-header--offline) #userInfo:not(.hidden)");
  await expect(connected).toHaveCount(1, { timeout });
}

/** Opens the form from the first screen, or by its tab: a browser that has had an account begins with the forms. */
export async function openAuthForm(page: Page, form: "login" | "register"): Promise<void> {
  const [start, tab] = form === "login" ? ["#startLoginBtn", "#openLoginBtn"] : ["#startRegisterBtn", "#openRegisterBtn"];
  await page.locator(`${start}:visible, ${tab}:visible`).click();
}

/** Plays without an account. Returns the name on the screen. */
export async function playAsGuest(page: Page): Promise<string> {
  await page.locator("#guestBtn").click();
  await expect(page.locator("#currentUsername")).toHaveText(/^Guest \d{5,}$/);
  await expectConnected(page);
  return page.locator("#currentUsername").innerText();
}

export async function register(page: Page, prefix = "e2e_"): Promise<string> {
  const username = prefix + randomUUID().replaceAll("-", "").slice(0, 12);
  await openAuthForm(page, "register");
  await page.locator("#regUsername").fill(username);
  await page.locator("#regEmail").fill(`${username}@example.com`);
  await page.locator("#regPassword").fill(PASSWORD);
  await page.locator("#registerBtn").click();
  await expect(page.locator("#currentUsername")).toHaveText(username);
  await expectConnected(page);
  return username;
}

/** Opens the page of a game from the list in the lobby. */
export async function openGame(page: Page, kind: "durak" | "twenty_one" | "uno" | "poker" = "durak"): Promise<void> {
  await page.locator(`#gameChoiceButtons [data-kind="${kind}"]`).click();
  await expect(page.locator("#gameTitle")).toBeVisible();
}

/** Cards dealt to each player: MinHandSize on the server. */
export const HAND_SIZE = 6;

/** The id of the game that is or was on the table. */
export async function gameId(page: Page): Promise<string> {
  return (await page.locator("#gameSection").getAttribute("data-game-id")) ?? "";
}

/** Registers two players and waits until they are in the same game. */
export async function startGame(browser: Browser): Promise<[Page, Page]> {
  const pages: [Page, Page] = [await openClient(browser), await openClient(browser)];
  for (const page of pages) {
    await register(page);
    await openGame(page);
    await page.locator("#searchBtn").click();
  }
  for (const page of pages) {
    await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE, { timeout: 20_000 });
  }
  await expect(pages[1].locator("#gameSection")).toHaveAttribute("data-game-id", await gameId(pages[0]));
  return pages;
}

/** Returns the pages as [attacker, defender]: only the attacker can choose any card. */
export async function byRole(pages: [Page, Page]): Promise<[Page, Page]> {
  const playable = (p: Page) => p.locator("#hand .draggable-card").count();
  await expect.poll(async () => (await playable(pages[0])) + (await playable(pages[1]))).toBeGreaterThan(0);
  return (await playable(pages[0])) > 0 ? pages : [pages[1], pages[0]];
}

/** Chooses an item of the player's menu. */
export async function choose(page: Page, item: "history" | "logout" | "settings" | "watch"): Promise<void> {
  const back = page.locator("#closeGamePageBtn");
  if (await back.isVisible()) await back.click(); // the menu is on the list of games
  await page.locator("#userInfo summary:visible, #gameMenu summary:visible").click(); // one menu at the table
  await page.locator(`#${item}Btn`).click();
}

/** Opens the list of the games of one kind that can be watched. */
export async function openWatchList(page: Page, kind = "durak"): Promise<void> {
  await choose(page, "watch");
  await page.locator(`#watchKinds [data-kind="${kind}"]`).click();
}

/** The results of the player in a game, in the dialog "My games". */
export const stats = (page: Page, kind = "durak") => page.locator(`#userStatsRows [data-kind="${kind}"]`);

/** Opens the rating and the finished games of the player in one kind of game. */
export async function openHistory(page: Page, kind = "durak"): Promise<void> {
  await choose(page, "history");
  await stats(page, kind).click();
}

/** Chooses the language of a signed-in player. */
export async function setLanguage(page: Page, locale: "ru" | "en"): Promise<void> {
  await choose(page, "settings");
  await page.locator(`#settingsDialog [data-locale="${locale}"]`).click();
  await page.locator("#settingsCloseBtn").click();
}

/** Chooses "Give up" in the menu of the game. */
export async function askToGiveUp(page: Page): Promise<void> {
  await page.locator("#gameMenu summary").click();
  await page.locator("#giveUpBtn").click();
}

/** Gives up the current game and confirms it. */
export async function giveUp(page: Page): Promise<void> {
  await askToGiveUp(page);
  await page.locator("#giveUpConfirmBtn").click();
}

export async function inviteLink(host: Page): Promise<string> {
  const field = host.locator("#inviteLink");
  await expect(field).toHaveValue(/\/\?invite=[A-Z2-7]{12}$/);
  return field.inputValue();
}
