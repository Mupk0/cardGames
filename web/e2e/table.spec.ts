import { expect, type Page, type WebSocketRoute } from "@playwright/test";
import { byRole, closeClients, expectConnected, giveUp, HAND_SIZE, openClient, openWatchList, register, setLanguage, startGame } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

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
    // The only menu has what the player has in the lobby, and fits on the screen
    await expect(pages[0].locator("#userInfo")).toBeHidden();
    await pages[0].locator("#gameMenu summary").click();
    for (const id of ["gameRulesBtn", "settingsBtn", "historyBtn", "logoutBtn", "giveUpBtn"]) {
      await expect(pages[0].locator(`#gameMenu #${id}`), `${width}x${height}`).toBeInViewport({ ratio: 1 });
    }
    await pages[0].keyboard.press("Escape");
    await expect(pages[0].locator("#hand")).toBeInViewport({ ratio: 1 });
    await expect(pages[0].locator("#currentPlayer")).toBeInViewport({ ratio: 1 });
    const size = await pages[0].evaluate(() => ({
      page: document.documentElement.scrollHeight,
      table: document.getElementById("gameSection")!.getBoundingClientRect().bottom,
      width: document.getElementById("gameSection")!.getBoundingClientRect().width,
      scroll: document.documentElement.scrollWidth,
    }));
    expect(size, `${width}x${height}`).toEqual({ page: height, table: height, width, scroll: width }); // from edge to edge
  }
  // A short hand takes one row, however wide the phone is
  for (let width = 320; width <= 430; width += 5) {
    await pages[0].setViewportSize({ width, height: 700 });
    const tops = await pages[0].locator("#hand .card").evaluateAll((all) => all.map((el) => (el as HTMLElement).offsetTop));
    expect(new Set(tops).size, `${width}px`).toBe(1);
  }
  // On its side the phone has the players and the buttons on the right, and the deck on the left
  await pages[0].setViewportSize({ width: 844, height: 390 });
  const left = (selector: string) => pages[0].locator(selector).evaluate((el) => el.getBoundingClientRect().left);
  const edge = await left(".player-bar");
  expect(edge).toBeGreaterThan(600);
  expect(await left(".opponent-panel")).toBe(edge);
  for (const part of ["#tableCards .table-trump", "#tableCards .deck", "#tableCards .discard"]) expect(await left(part), part).toBeLessThan(40);
  await pages[0].setViewportSize({ width: 1280, height: 720 });
  // The squares with the time are in the corners
  const box = async (selector: string) => (await pages[0].locator(selector).boundingBox())!;
  expect(await box(".opponent-panel .player-avatar")).toMatchObject({ x: 0, y: 0 });
  const mine = await box("#myAvatar");
  expect([mine.x, mine.y + mine.height]).toEqual([0, 720]);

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
  await expectConnected(page);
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

test("the cards on the table keep their size during a round, and all of them can be read", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();
  await expect.poll(() => !!socket).toBe(true);
  await page.emulateMedia({ reducedMotion: "reduce" });
  const attack = ["7D", "7S", "8D", "8S", "9D", "9S"];
  for (const [width, height] of [[1280, 720], [768, 1024], [390, 844], [320, 568], [844, 390], [568, 320]]) {
    await page.setViewportSize({ width, height });
    const sizes = new Set<number>();
    for (let n = 1; n <= attack.length; n++) {
      const order = attack.slice(0, n);
      socket?.send(
        JSON.stringify({
          type: "game_state", game_id: "g1", finished: false, hand: ["9C", "QH"], round: 0, deck_size: 12, current_player: me,
          attacker_id: "other", defender_id: me, phase: "defend", trump_card: "6S", table_order: order, pending_attacks: [],
          table_cards: Object.fromEntries(order.map((card, i) => [card, i % 2 ? "" : `K${card[1]}`])), pending_attacks_count: 0,
          winner: "", elapsed_time: 1, turn_elapsed_time: 0, missed_turns: 0, max_missed_turns: 3,
          players: [{ id: me, username: "me", hand_size: 2 }, { id: "other", username: "other", hand_size: 6 }],
        })
      );
      await expect(page.locator(".table-card-pair")).toHaveCount(n);
      const seen = await page.evaluate(async () => {
        // The hand takes the size of the table just before a frame is drawn, so the second frame shows what players see
        await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
        const board = document.querySelector(".board")!.getBoundingClientRect();
        const pairs = [...document.querySelectorAll(".table-card-pair")].map((el) => el.getBoundingClientRect());
        const cards = [...document.querySelectorAll<HTMLElement>(".table-card-pair .card")];
        return {
          size: cards[0].offsetHeight,
          hand: document.querySelector<HTMLElement>("#hand .card")!.offsetHeight,
          inside: pairs.every((r) => r.left > board.left - 1 && r.right < board.right + 1 && r.top > board.top - 1 && r.bottom < board.bottom + 1),
          // The corner with the index is not under another card
          covered: cards.filter((card) => {
            const { left, top } = card.getBoundingClientRect();
            return document.elementFromPoint(left + card.offsetWidth * 0.22, top + card.offsetHeight * 0.2)?.closest(".card") !== card;
          }).length,
        };
      });
      sizes.add(seen.size);
      expect(seen, `${width}x${height}, ${n} pairs`).toMatchObject({ inside: true, covered: 0, hand: seen.size });
    }
    expect(sizes.size, `${width}x${height}: ${[...sizes]}`).toBe(1);
  }
});

test("a long hand fits on a phone, and its size settles at once", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    socket = ws;
    ws.onMessage(() => {});
  });
  await page.reload();
  await expect.poll(() => !!socket).toBe(true);
  await page.emulateMedia({ reducedMotion: "reduce" });
  const hand = ["S", "C", "D", "H"].flatMap((suit) => ["7", "8", "9", "10", "J"].map((value) => value + suit));
  for (const [width, height] of [[430, 932], [390, 844], [375, 667], [320, 568], [568, 320], [1280, 720]]) {
    const size = `${width}x${height}`;
    await page.setViewportSize({ width, height });
    for (const n of [6, 13, 20]) {
      socket?.send(
        JSON.stringify({
          type: "game_state", game_id: "g1", finished: false, hand: hand.slice(0, n), round: 0, deck_size: 5, current_player: me,
          attacker_id: "other", defender_id: me, phase: "defend", trump_card: "AH", table_cards: { "QD": "", "QS": "" }, pending_attacks: [],
          pending_attacks_count: 0, winner: "", elapsed_time: 1, turn_elapsed_time: 0, missed_turns: 0, max_missed_turns: 3,
          players: [{ id: me, username: "me", hand_size: n }, { id: "other", username: "other", hand_size: 3 }],
        })
      );
      await expect(page.locator("#hand .card")).toHaveCount(n);
      const seen = await page.evaluate(async () => {
        const frames = (count: number) => new Promise<void>((done) => {
          const next = () => (count-- > 0 ? requestAnimationFrame(next) : done());
          next();
        });
        const card = () => document.querySelector<HTMLElement>("#hand .card")!.offsetHeight;
        await frames(3);
        const before = card();
        await frames(6);
        const rects = [...document.querySelectorAll("#hand .card")].map((el) => el.getBoundingClientRect());
        const bar = document.querySelector(".player-status")!.getBoundingClientRect();
        return {
          settled: card() === before,
          inside: rects.every((r) => r.left >= 0 && r.right <= innerWidth && r.bottom <= innerHeight && (r.bottom <= bar.top || r.right <= bar.left)),
          scroll: [document.documentElement.scrollWidth - innerWidth, document.documentElement.scrollHeight - innerHeight],
        };
      });
      expect(seen, `${size}, ${n} cards`).toEqual({ settled: true, inside: true, scroll: [0, 0] });
      await expect(page.locator(".toast")).toHaveCount(0); // such as an error of the observer of the sizes
    }
  }
});

test("a game can be watched without seeing the cards in the hands", async ({ browser }) => {
  const [attacker, defender] = await byRole(await startGame(browser));
  const names = [await attacker.locator("#currentUsername").textContent(), await defender.locator("#currentUsername").textContent()];
  const watcher = await openClient(browser);
  const received: { type: string; hand?: string[]; pending_attacks?: string[] }[] = [];
  watcher.on("websocket", (ws) => ws.on("framereceived", (f) => received.push(JSON.parse(String(f.payload)))));
  await register(watcher);

  const open = async () => {
    await openWatchList(watcher);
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

  await openWatchList(watcher);
  await watcher.locator(".watch-row", { hasText: names[0]! }).getByRole("button").click();
  await expect(watcher.locator("#stopWatchBtn")).toBeVisible();
  await giveUp(attacker);
  await expect(watcher.locator("#gameResultTitle")).toHaveText(`${names[1]} wins!`);
  await expect(watcher.locator("#gameResultReason")).toHaveText(`${names[0]} gave up.`);
  await expect(watcher.locator("#gameResultRating")).toBeHidden();
  await expect(watcher.locator("#rematchBtn")).toBeHidden();
  await expect(watcher.locator("#otherGamesBtn")).toBeVisible();
  await watcher.locator("#closeResultBtn").click();
  await expect(watcher.locator("#gameChoice")).toBeVisible();
});

test("cards make sounds if the player wants it, also without motion", async ({ browser }) => {
  const [attacker, defender] = await byRole(await startGame(browser));
  await attacker.emulateMedia({ reducedMotion: "reduce" });
  for (const page of [attacker, defender]) {
    await page.evaluate(() => {
      const start = AudioBufferSourceNode.prototype.start;
      Object.assign(window, { sounds: 0 });
      AudioBufferSourceNode.prototype.start = function (...args) {
        (window as unknown as { sounds: number }).sounds++;
        start.apply(this, args);
      };
    });
  }
  const sounds = (page: Page) => page.evaluate(() => (window as unknown as { sounds: number }).sounds);
  await attacker.evaluate(() => localStorage.setItem("cardsgo_card_sounds", "on"));
  await attacker.locator("#gameMenu summary").click(); // sound is allowed only after a touch
  await attacker.locator("#gameMenu summary").click();
  await attacker.locator("#hand .draggable-card").first().click();
  await expect.poll(() => sounds(attacker)).toBe(1);
  await attacker.locator("#endTurnBtn").click();
  await expect(defender.locator("#tableCards .table-card-pair")).toHaveCount(1);
  await defender.locator("#pickUpBtn").click();
  await expect.poll(() => sounds(attacker)).toBeGreaterThan(1);
  expect(await sounds(defender)).toBe(0);
});
