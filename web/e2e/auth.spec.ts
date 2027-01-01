import { expect, type Page } from "@playwright/test";
import { Mailbox } from "./mailbox";
import { choose, closeClients, expectConnected, openAuthForm, openClient, PASSWORD, register } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

async function expectEmptyForms(page: Page): Promise<void> {
  const values = await page.locator("#authSection input").evaluateAll((all) => all.map((i) => (i as HTMLInputElement).value));
  expect(values).toEqual(values.map(() => ""));
  expect(values.length).toBeGreaterThan(0);
}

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
  await expectConnected(page);

  await choose(page, "logout");
  await expect(page.locator("#loginForm")).toBeVisible();
  for (const id of ["userInfo", "lobbySection"]) {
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
  await expectConnected(page);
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
    await openAuthForm(visitor, "login");
    await visitor.locator("#openForgotBtn").click();
    await expect(visitor.locator("#forgotEmail")).toBeFocused();
    await visitor.locator("#forgotEmail").fill("not an email");
    await visitor.locator("#forgotBtn").click();
    await expect(visitor.locator("#forgotEmailError")).toBeVisible();
    await expect(visitor.locator("#forgotSent")).toBeHidden();
    await visitor.locator("#forgotEmail").fill(email.toUpperCase());
    await visitor.keyboard.press("Enter");
    await expect(visitor.locator("#forgotSent")).toBeVisible();
    await expect(visitor.locator("#forgotForm input")).toBeHidden();
    await expect(visitor.locator("#forgotDoneBtn")).toBeFocused();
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

test("server errors are shown in the chosen language", async ({ browser }) => {
  const page = await openClient(browser);
  await page.locator('#localeSwitcher [data-locale="ru"]').click();
  await openAuthForm(page, "login");
  await page.locator("#loginUsername").fill("nobody_here");
  await page.locator("#loginPassword").fill("wrong-password");
  await page.locator("#loginBtn").click();
  await expect(page.locator(".toast-error")).toContainText("Неверное имя пользователя или пароль");
});

test("a new visitor sees the language of their browser and gets the page afresh", async ({ browser }) => {
  const context = await browser.newContext({ locale: "ru-RU" });
  const page = await context.newPage();
  const response = await page.goto("/");
  expect(response?.headers()["cache-control"]).toBe("no-store");
  await expect(page.locator("html")).toHaveAttribute("lang", "ru");
  await expect(page.locator("#guestBtn")).toHaveText("Играть без регистрации");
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

test("a player learns that the recovery of a password does not work now", async ({ browser }) => {
  const page = await openClient(browser, { locale: "ru-RU" });
  const text = "Функция восстановления пароля в данный момент недоступна";
  await openAuthForm(page, "login");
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

/** What is outside of the page or of its poster, and by how much the page is too large. */
const misplaced = (page: Page) =>
  page.evaluate(() => {
    const outside = [...document.querySelectorAll<HTMLElement>("#authSection :is(button, input, h2, #authArt), .locale-btn")].filter((e) => {
      const r = e.getBoundingClientRect();
      return r.width > 0 && (r.left < 0 || r.top < 0 || r.right > innerWidth + 1 || r.bottom > innerHeight + 1);
    });
    const page = document.documentElement;
    return [...outside.map((e) => e.id || e.className), ...[page.scrollWidth - innerWidth, page.scrollHeight - innerHeight].filter((n) => n > 0)];
  });

test("the sign-in screen: every form fits with its poster, and the password can be shown", async ({ browser }) => {
  const page = await openClient(browser, { locale: "ru-RU" }); // the longer texts
  const sizes = [[1280, 720], [1024, 768], [768, 1024], [390, 844], [375, 667], [320, 568], [667, 331], [568, 320], [568, 270]];
  const forms = [["start", "#guestBtn"], ["login", "#loginBtn"], ["register", "#registerBtn"], ["forgot", "#forgotBtn"]];
  for (const [form, button] of forms) {
    await page.setViewportSize({ width: 1280, height: 720 });
    if (form === "login") await page.locator("#startLoginBtn").click();
    if (form === "register") await page.locator("#openRegisterBtn").click();
    if (form === "forgot") {
      await page.locator("#openLoginBtn").click();
      await page.locator("#openForgotBtn").click();
    }
    await expect(page.locator("#authSection")).toHaveAttribute("data-form", form);
    for (const [width, height] of sizes) {
      await page.setViewportSize({ width, height });
      expect(await misplaced(page), `${form} in ${width}x${height}`).toEqual([]);
      await expect(page.locator(button)).toBeInViewport({ ratio: 1 });
      await expect(page.locator("#authArt svg").first()).toBeVisible();
    }
  }

  // Back leads to the form, and from there to the first page
  await page.locator("#authBackBtn").click();
  await expect(page.locator("#loginForm")).toBeVisible();
  await page.locator("#authBackBtn").click();
  await expect(page.locator("#guestBtn")).toBeFocused();

  // Everything a new player needs fits on a phone
  await page.setViewportSize({ width: 375, height: 667 });
  await expect(page.locator("#startRegisterBtn")).toBeInViewport({ ratio: 1 });
  await openAuthForm(page, "register");
  await expect(page.locator("#openRegisterBtn")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("#registerBtn")).toBeInViewport({ ratio: 1 });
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
