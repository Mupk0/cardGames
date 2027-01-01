import { expect, type Page, type WebSocketRoute } from "@playwright/test";
import { askToGiveUp, byRole, choose, closeClients, gameId, giveUp, HAND_SIZE, openClient, openHistory, register, setLanguage, startGame, stats } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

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
  await expect(loser.locator("#gameResultRating")).toContainText("1476 −24 rating");
  await expect(winner.locator("#gameResultTitle")).toContainText("You Won");
  await expect(winner.locator("#gameResultReason")).toHaveText(/^\S+ gave up\.$/);
  await expect(loser.locator("#gameResultReason")).toHaveText("You gave up.");
  await expect(winner.locator("#gameResultRating")).toContainText("1524 +24 rating");
  await expect(stats(loser)).toContainText("Losses: 1");
  await expect(stats(winner)).toContainText("Wins: 1");

  // Both see the game in the history
  for (const [page, row] of [[loser, /Lost.*vs \S+ · gave up.*1476 \(−24\)/], [winner, /Won.*vs \S+ · gave up.*1524 \(\+24\)/]] as const) {
    await openHistory(page);
    await expect(page.locator("#historyList li")).toHaveText([row]);
    await expect(page.locator("#historyMoreBtn")).toBeHidden();
    await page.keyboard.press("Escape");
    await expect(page.locator("#historySection")).toBeHidden();
  }

  // The result stays until it is closed, and the next game starts from it
  const firstGame = await gameId(winner);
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
    await expect(page.locator("#gameSection")).not.toHaveAttribute("data-game-id", firstGame);
  }

  // An open history is updated after the next game
  await openHistory(loser);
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
  await openHistory(loser);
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
  send(["8C", "QH"], { "7D": "9D", "7H": "8H", "8D": "10D" }, { phase: "attack", current_player: me, table_order: ["7H", "7D", "8D"] });
  // The cards lie as they were put on the table
  const attacks = page.locator("#tableCards .table-card-pair > .card:not(.defend-card-overlay)");
  await expect.poll(() => attacks.evaluateAll((all) => all.map((el) => (el as HTMLElement).dataset.card))).toEqual(["7H", "7D", "8D"]);
  await expect(page.locator("#endTurnBtn")).toHaveText("Done");
  await expect.poll(codes).toEqual(["8C"]);
  await playable.click();
  await expect(page.locator("#endTurnBtn")).toHaveText("End turn");
  await page.locator("#tableCards .card--selected").click(); // taken back
  await expect(page.locator("#endTurnBtn")).toHaveText("Done");
  await page.locator("#endTurnBtn").click();
  await expect.poll(() => sent.at(-1)).toBe("end_turn");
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

test("without the hints the defender can try any card, and a wrong one is refused", async ({ browser }) => {
  const page = await openClient(browser);
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  await page.evaluate(() => localStorage.setItem("cardsgo_card_hints", "off"));
  const sent: string[] = [];
  await page.routeWebSocket(/\/ws/, (ws) => {
    ws.onMessage((raw) => {
      const message = JSON.parse(String(raw));
      if (message.type === "select_defence") sent.push(message.card);
      if (message.type !== "get_active_game") return;
      ws.send(
        JSON.stringify({
          type: "game_state", game_id: "g1", finished: false, hand: ["7D", "8C", "QH"], round: 0, deck_size: 10, current_player: me,
          attacker_id: "other", defender_id: me, phase: "defend", trump_card: "6S", table_cards: { "9H": "" }, pending_attacks: [],
          pending_attacks_count: 0, winner: "", elapsed_time: 1, turn_elapsed_time: 0,
          players: [{ id: me, username: "me", hand_size: 3 }, { id: "other", username: "other", hand_size: 5 }],
        })
      );
    });
  });
  await page.reload();
  await expect(page.locator("#hand .hand-card--playable")).toHaveCount(3);
  await expect(page.locator("#hand .hand-card--dimmed")).toHaveCount(0);
  await page.locator('#hand [data-card="7D"]').click();
  await expect(page.locator("body")).toContainText("This card beats nothing here");
  await expect(page.locator('#hand [data-card="7D"]')).toBeVisible();
  expect(sent).toEqual([]);
  await page.locator('#hand [data-card="QH"]').click();
  await expect.poll(() => sent).toEqual(["QH"]);
});
