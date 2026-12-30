import { expect, type Page } from "@playwright/test";
import {
  askToGiveUp, closeClients, expectConnected, gameId, HAND_SIZE, inviteLink, openAuthForm, openClient, openGame, openHistory, PASSWORD, playAsGuest,
  register,
} from "./players";
import { test } from "./test";

test.afterEach(closeClients);

const cards = (page: Page) => page.locator("#hand .card");

async function fillAccount(page: Page, username: string): Promise<void> {
  await page.locator("#upgradeUsername").fill(username);
  await page.locator("#upgradeEmail").fill(`${username}@example.com`);
  await page.locator("#upgradePassword").fill(PASSWORD);
  await page.locator("#upgradeBtn").click();
}

test("two guests play, and one of them makes an account and keeps the game", async ({ browser }) => {
  // A registered player waits as well and must not get a guest
  const player = await openClient(browser);
  await register(player);
  await openGame(player);
  await player.locator("#searchBtn").click();

  const guests = [await openClient(browser), await openClient(browser)];
  const names: string[] = [];
  for (const page of guests) {
    names.push(await playAsGuest(page));
    await expect(page.locator("#guestBanner")).toBeVisible();
    await expect(page.locator('#gameChoiceButtons [data-kind="durak"]')).not.toContainText("1500");
    await openGame(page);
    await page.locator("#searchBtn").click();
  }
  for (const page of guests) await expect(cards(page)).toHaveCount(HAND_SIZE, { timeout: 20_000 });
  expect(await gameId(guests[0])).toBe(await gameId(guests[1]));
  await expect(player.locator("#searchBtn")).toHaveClass(/search-btn--cancel/);
  await expect(guests[0].locator("#opponentsContainer .player-name")).toHaveText(names[1]);
  await expect(guests[0].locator("#opponentsContainer")).not.toContainText("1500");

  // Nothing about an account during the game, and the same guest after a reload
  await guests[0].reload();
  await expect(cards(guests[0])).toHaveCount(HAND_SIZE);
  await expect(guests[0].locator("#currentUsername")).toHaveText(names[0]);
  await guests[0].locator("#userInfo summary").click();
  await expect(guests[0].locator("#settingsBtn")).toBeVisible();
  for (const id of ["menuUpgradeBtn", "menuLoginBtn", "watchBtn", "historyBtn", "logoutBtn"]) {
    await expect(guests[0].locator(`#${id}`)).toBeHidden();
  }
  await guests[0].keyboard.press("Escape");
  await askToGiveUp(guests[0]);
  await expect(guests[0].locator("#giveUpDialogText")).not.toContainText("rating");
  await guests[0].locator("#giveUpConfirmBtn").click();

  const winner = guests[1];
  await expect(winner.locator("#resultGuestOffer")).toBeVisible();
  await expect(winner.locator("#gameResultRating")).toBeHidden();
  await winner.locator("#resultUpgradeBtn").click();
  await fillAccount(winner, "bad name");
  await expect(winner.locator("#upgradeUsernameError")).toBeVisible();
  const username = `up_${Date.now()}`;
  await fillAccount(winner, username);
  await expect(winner.locator("#upgradeDialog")).toBeHidden();
  await expect(winner.locator("#currentUsername")).toHaveText(username);
  await expect(winner.locator("#resultGuestOffer")).toBeHidden();
  await winner.reload();
  await expect(winner.locator("#currentUsername")).toHaveText(username);
  await expectConnected(winner);
  await openHistory(winner);
  await expect(winner.locator("#historySection")).toContainText(names[0]);
});

test("the menu of a guest, and signing in to an account instead", async ({ browser }) => {
  const other = await openClient(browser);
  const username = await register(other);

  const page = await openClient(browser);
  await playAsGuest(page);
  await page.locator("#userInfo summary").click();
  for (const id of ["menuUpgradeBtn", "menuLoginBtn", "settingsBtn"]) await expect(page.locator(`#${id}`)).toBeVisible();
  for (const id of ["watchBtn", "historyBtn", "logoutBtn"]) await expect(page.locator(`#${id}`)).toBeHidden();
  await page.locator("#menuLoginBtn").click();
  await page.locator("#leaveGuestBtn").click();
  await expect(page.locator("#loginUsername")).toBeFocused();
  await page.locator("#loginUsername").fill(username);
  await page.locator("#loginPassword").fill(PASSWORD);
  await page.locator("#loginBtn").click();
  await expect(page.locator("#currentUsername")).toHaveText(username);
  await expect(page.locator("#guestBanner")).toBeHidden();

  // This browser has had an account, so it begins with the form, and a guest is one step away
  await page.locator("#userInfo summary").click();
  await page.locator("#logoutBtn").click();
  await expect(page.locator("#loginForm")).toBeVisible();
  await page.locator("#authBackBtn").click();
  await playAsGuest(page);
});

test("a guest plays with a registered friend by a link", async ({ browser }) => {
  const host = await openClient(browser);
  await register(host);
  await openGame(host);
  await host.locator("#inviteBtn").click();
  const guest = await openClient(browser, {}, await inviteLink(host));
  await expect(guest.locator("#inviteNotice")).toBeVisible();
  await playAsGuest(guest);
  for (const page of [host, guest]) await expect(cards(page)).toHaveCount(HAND_SIZE);
  expect(await gameId(guest)).toBe(await gameId(host));
});

test("a guest whose session has ended sees the first screen again", async ({ browser }) => {
  const page = await openClient(browser);
  await playAsGuest(page);
  await page.context().clearCookies();
  await page.reload();
  await expect(page.locator("#guestBtn")).toBeVisible();
  await expect(page.locator(".toast")).toHaveCount(0);
  await openAuthForm(page, "login");
});
