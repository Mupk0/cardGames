import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";
import { choose, closeClients, giveUp, HAND_SIZE, openClient, openGame, openHistory, register, startGame } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

/** Finds missing names, wrong roles and the like. The rules are those of WCAG 2.2, levels A and AA. */
async function check(page: Page, screen: string, withoutRules: string[] = []): Promise<void> {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).disableRules(withoutRules).analyze();
  const found = violations.map(({ id, help, nodes }) => ({ id, help, elements: nodes.map((n) => `${n.html.slice(0, 200)} ${n.failureSummary}`) }));
  expect.soft(found, screen).toEqual([]);
}

for (const colorScheme of ["dark", "light"] as const) {
  test(`the forms, the lobby and the dialogs are accessible, ${colorScheme}`, async ({ browser }) => {
    const page = await openClient(browser, { reducedMotion: "reduce" }); // colours are not checked halfway
    await page.evaluate((theme) => localStorage.setItem("cardsgo_theme", theme), colorScheme);
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("data-theme", colorScheme);
    await check(page, "sign-in");
    await page.locator("#loginBtn").click();
    await expect(page.locator("#loginPasswordError")).toBeVisible();
    await check(page, "sign-in with errors");
    await register(page);
    await check(page, "lobby");

    await choose(page, "settings");
    await check(page, "settings");
    await page.keyboard.press("Escape");
    await openHistory(page);
    await check(page, "my games");
    await page.keyboard.press("Escape");
    await page.keyboard.press("Escape");
    await choose(page, "watch");
    await check(page, "games to watch");
    await page.keyboard.press("Escape");

    await openGame(page);
    await check(page, "the page of a game");
    await page.locator("#rulesBtn").click();
    await check(page, "rules");
    await page.keyboard.press("Escape");
    await page.locator("#leaderboardBtn").click();
    await expect(page.locator("#leaderboardSection")).toBeVisible();
    await check(page, "best players");
  });
}

test("the table and the result are accessible", async ({ browser }) => {
  const pages = await startGame(browser);
  for (const page of pages) await page.emulateMedia({ reducedMotion: "reduce" });
  await check(pages[0], "Durak");
  await check(pages[1], "Durak of the opponent");
  await giveUp(pages[0]);
  for (const page of pages) {
    await expect(page.locator("#gameResult")).toBeVisible();
    await check(page, "the result");
  }
});

for (const kind of ["twenty_one", "uno"] as const) {
  test(`the table of ${kind} is accessible`, async ({ browser }) => {
    const page = await openClient(browser, { reducedMotion: "reduce" });
    await register(page);
    await openGame(page, kind);
    await page.locator("#playBotBtn").click();
    await expect(page.locator("#hand .card")).toHaveCount(kind === "uno" ? HAND_SIZE + 1 : 2);
    // The text on a card of Uno is a part of the drawing, such as "+2" twice, and its name is in words: "blue draw two"
    await check(page, kind, kind === "uno" ? ["label-content-name-mismatch"] : []);
  });
}
