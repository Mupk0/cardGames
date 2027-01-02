import { expect, type WebSocketRoute } from "@playwright/test";
import { choose, closeClients, expectConnected, giveUp, HAND_SIZE, inviteLink, openClient, openGame, PASSWORD, register, startGame } from "./players";
import { openSite } from "./site";
import { test } from "./test";

test.afterEach(closeClients);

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
    await expectConnected(host);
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
  await expect(page.locator("#reconnectBtn")).toBeInViewport({ ratio: 1 });
  await expect(page.locator("#userInfo summary")).toBeInViewport({ ratio: 1 });
  expect(await fits()).toBe(true);
});

test("only the keyboard outlines the menu after a dialog", async ({ browser }) => {
  const page = await openClient(browser, { viewport: { width: 375, height: 667 } });
  await register(page);

  const button = page.locator("#userInfo summary");
  const outline = () => button.evaluate((el) => getComputedStyle(el).outlineStyle);
  const dialog = page.locator("#settingsDialog");
  await choose(page, "settings");
  await page.locator("#settingsCloseBtn").click();
  await expect(dialog).toBeHidden();
  await expect(button).toBeFocused();
  expect(await outline()).toBe("none");

  await page.keyboard.press("Enter");
  await page.locator("#settingsBtn").focus();
  await page.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(button).toBeFocused();
  expect(await outline()).toBe("solid");
});

test("the posters fill the page, and a page of a game has its poster and its panel", async ({ browser }) => {
  const page = await openClient(browser, { locale: "ru-RU" }); // the longer texts
  await register(page);
  const box = async (selector: string) => (await page.locator(selector).boundingBox())!;
  const sizes = [[1280, 720], [1000, 800], [768, 1024], [390, 844], [360, 640], [320, 568], [844, 390], [568, 320]];
  const check = async (screen: string, parts: string[]) => {
    for (const [width, height] of sizes) {
      await page.setViewportSize({ width, height });
      const problems = () =>
        page.evaluate((selectors) => {
          const { scrollWidth, scrollHeight } = document.documentElement;
          const found = scrollWidth > innerWidth || scrollHeight > innerHeight ? [`the page is too large: ${scrollWidth}x${scrollHeight}`] : [];
          for (const el of selectors.flatMap((selector) => [...document.querySelectorAll(selector)])) {
            const { left, top, right, bottom } = el.getBoundingClientRect();
            if (left < 0 || top < 0 || right > innerWidth + 1 || bottom > innerHeight + 1) found.push(`${el.id || el.className} is outside`);
          }
          return found;
        }, parts);
      await expect.poll(problems, `${screen} ${width}x${height}`).toEqual([]);
    }
  };
  await check("the list", [".poster", ".poster > :not(.poster-art)", "#userInfo"]);
  for (const kind of ["durak", "twenty_one", "uno", "poker"] as const) {
    await openGame(page, kind);
    await check(kind, ["#gameTitle", ".lobby__panel > *:not(.hidden, .lobby__actions)", ".lobby__panel button:not(.hidden)", "#closeGamePageBtn"]);
    await page.locator("#closeGamePageBtn").click();
  }
  await page.setViewportSize({ width: 1280, height: 720 });
  await openGame(page, "uno");
  await expect(page.locator("#lobbyFan .card").first()).toHaveCSS("animation-name", "deal-fan");
  expect((await box("#gameTitle")).x).toBeGreaterThan(640); // next to the poster
  await page.setViewportSize({ width: 390, height: 844 });
  const [title, panel] = [await box("#gameTitle"), await box(".lobby__panel")];
  expect(title.y + title.height).toBeLessThan(panel.y);
  expect(panel.y + panel.height).toBeCloseTo(844, 0);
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
  await fits("the first screen");
  await page.locator("#startLoginBtn").click();
  await fits("sign-in");
  await page.locator("#loginBtn").click();
  await expect(page.locator("#loginPasswordError")).toBeVisible();
  await fits("sign-in with errors");

  await page.locator("#openForgotBtn").click();
  await fits("forgotten password");
  await page.locator("#forgotBtn").click();
  await expect(page.locator("#forgotEmailError")).toBeVisible();
  await fits("forgotten password with an error");

  await page.locator("#authBackBtn").click();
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
  await page.locator("#userInfo summary").click();
  await fits("menu");
  await page.setViewportSize({ width: 568, height: 270 });
  await expect(page.locator("#logoutBtn")).toBeInViewport({ ratio: 1 });
  await page.locator("#userInfo .menu__close").click();
  await choose(page, "settings");
  // With the settings that only some devices have
  await page.evaluate(() => document.querySelectorAll(".settings .hidden").forEach((el) => el.classList.remove("hidden")));
  await expect(page.locator("#installBtn")).toBeInViewport({ ratio: 1 });
  // Phones have different fonts: this one is among the widest and highest
  const setFont = (family: string, lineHeight: string) =>
    page.evaluate(
      (font) => document.querySelectorAll<HTMLElement>("#settingsDialog *").forEach((el) => Object.assign(el.style, font)),
      { fontFamily: family, lineHeight },
    );
  await setFont("Verdana, 'DejaVu Sans', sans-serif", "1.5");
  await expect(page.locator("#installBtn")).toBeInViewport({ ratio: 1 });
  await setFont("", "");
  await page.keyboard.press("Escape");
  await expect(page.locator("#settingsDialog")).toBeHidden();
  await openGame(page);
  await fits("the page of the game");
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

test("the game is dark whatever the system prefers or was chosen earlier", async ({ browser }) => {
  const page = await openClient(browser, { colorScheme: "light" });
  await page.evaluate(() => localStorage.setItem("cardsgo_theme", "light")); // there was such a choice
  await page.reload();
  expect(await page.evaluate(() => getComputedStyle(document.documentElement).colorScheme)).toBe("dark");
  expect(await page.evaluate(() => getComputedStyle(document.body).backgroundColor)).toBe("rgb(21, 24, 31)");
});

test("the player chooses the colour of the table, and Uno keeps its own", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const color = () => page.locator("#gameSection").evaluate((el) => getComputedStyle(el).backgroundColor);
  await openGame(page);
  await page.locator("#playBotBtn").click();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  expect(await color()).toBe("rgb(20, 97, 47)");
  await choose(page, "settings");
  const blue = page.getByRole("button", { name: "Blue" });
  await blue.click();
  await expect(blue).toHaveAttribute("aria-pressed", "true");
  await page.locator("#settingsCloseBtn").click();
  expect(await color()).toBe("rgb(24, 79, 166)");
  await page.reload();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE);
  expect(await color()).toBe("rgb(24, 79, 166)"); // remembered
  await giveUp(page);
  await page.locator("#closeResultBtn").click();
  await page.locator("#closeGamePageBtn").click();
  await openGame(page, "uno");
  await page.locator("#playBotBtn").click();
  await expect(page.locator("#hand .card")).toHaveCount(HAND_SIZE + 1);
  const inPlay = { R: "rgb(138, 42, 51)", Y: "rgb(227, 166, 18)", G: "rgb(20, 97, 47)", B: "rgb(24, 79, 166)" };
  const shown = await page.locator("#gameSection").evaluate((el) => [el.dataset.color, getComputedStyle(el).backgroundColor]);
  expect(shown[1]).toBe(inPlay[shown[0] as keyof typeof inPlay]);
});

test("players do not see the journal, and the choice of sound is remembered", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  await expect(page.locator("#logSection")).toHaveCount(0); // only `npm run dev` has it

  const sound = page.locator("#turnSoundBtn");
  await choose(page, "settings");
  await expect(sound).toHaveAttribute("aria-pressed", "false");
  await sound.click();
  await page.locator("#cardSoundsBtn").click();
  await expect(page.locator("#vibrationBtn")).toBeHidden(); // a computer has nothing to vibrate with
  await page.reload();
  await expect(sound).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("#cardSoundsBtn")).toHaveAttribute("aria-pressed", "true");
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
  await page.locator("#rulesCloseBtn").click();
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
    ws.onMessage((message) => {
      if (String(message).includes("get_active_game")) ws.send(JSON.stringify({ type: "active_game", data: { game_id: "" } }));
    });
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
