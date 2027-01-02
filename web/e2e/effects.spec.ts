import { expect, type Browser, type Page, type WebSocketRoute } from "@playwright/test";
import { choose, closeClients, openClient, openGame, register } from "./players";
import { test } from "./test";

test.afterEach(closeClients);

/** Notes which pictures of the effects have been on the page: they are gone soon. */
function noteEffects(page: Page): Promise<unknown> {
  return page.addInitScript(() => {
    const seen = new Set<string>();
    Object.assign(window, { seen });
    new MutationObserver((changes) => {
      for (const node of changes.flatMap(({ addedNodes }) => [...addedNodes])) {
        if (!(node instanceof HTMLElement)) continue;
        for (const name of ["intro", "screen-ghost", "moment-ring", "moment-flood", "moment-chip", "moment-dim"]) if (node.classList.contains(name)) seen.add(name);
      }
    }).observe(document, { childList: true, subtree: true });
  });
}

const seen = (page: Page) => page.evaluate(() => [...(window as unknown as { seen: Set<string> }).seen].sort());
const forget = (page: Page) => page.evaluate(() => (window as unknown as { seen: Set<string> }).seen.clear());

/** A player whose games come from the test. */
async function stage(browser: Browser) {
  const page = await openClient(browser);
  await noteEffects(page);
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws/, (ws) => {
    const server = ws.connectToServer();
    socket = ws;
    ws.onMessage((raw) => server.send(raw));
    server.onMessage((raw) => ws.send(raw));
  });
  await page.reload();
  await register(page);
  const me = await page.evaluate(() => localStorage.getItem("playerId") ?? "me");
  const send = (message: object) => socket!.send(JSON.stringify(message));
  const show = (type: string, gameId: string, state: object, sizes = [3, 3]) =>
    send({
      type, game_id: gameId, finished: false, winner: "", current_player: "other", elapsed_time: 1, turn_elapsed_time: 0, missed_turns: 0, max_missed_turns: 3,
      players: [{ id: me, username: "me", hand_size: sizes[0], rating: 1500 }, { id: "other", username: "rival", hand_size: sizes[1], rating: 1620 }],
      ...state,
    });
  return { page, me, send, show };
}

type Stage = Awaited<ReturnType<typeof stage>>;

/** Every game begins and comes to its special moment. */
const MOMENTS: Record<string, { play: (stage: Stage) => Promise<void>; effects: string[] }> = {
  durak: {
    play: async ({ me, show }) => {
      const table = (cards: object) => ({
        hand: ["8H", "QC"], round: 0, deck_size: 10, attacker_id: me, defender_id: "other", phase: "defend", trump_card: "6S", table_cards: cards,
        pending_attacks: [], pending_attacks_count: 0,
      });
      show("game_state", "d1", table({ "7H": "" }));
      show("game_state", "d1", table({ "7H": "9S" }));
    },
    effects: ["moment-ring"],
  },
  twenty_one: {
    play: async ({ me, show }) => {
      const deal = { dealer_id: me, deal: 1, deals_to_win: 5, won: { [me]: 0, other: 0 }, stopped: [] };
      show("twenty_one_state", "t1", { ...deal, hand: ["10H"], points: 10 }, [1, 1]);
      show("twenty_one_state", "t1", { ...deal, hand: ["10H", "AS"], points: 21 }, [2, 1]);
    },
    effects: ["moment-ring"],
  },
  uno: {
    play: async ({ show }) => {
      show("uno_state", "u1", { hand: ["R1a", "G2a"], top_card: "R5a", color: "R", deck_size: 50 });
      show("uno_state", "u1", { hand: ["R1a", "G2a"], top_card: "Fb", color: "B", deck_size: 50 });
    },
    effects: ["moment-flood"],
  },
  poker: {
    play: async ({ me, show }) => {
      const hand = {
        number: 1, dealer_id: me, hand: ["AH", "KH"], board: [], small_blind: 25, big_blind: 50, next_level: 6, next_small_blind: 50, next_big_blind: 100,
        pot: 0, to_call: 0, raise_min: 0, raise_max: 0, last_hands: [],
      };
      show("poker_state", "p1", { ...hand, stacks: { [me]: 1475, other: 1450 }, bets: { [me]: 25, other: 50 } }, [2, 2]);
      show("poker_state", "p1", { ...hand, stacks: { [me]: 0, other: 1450 }, bets: { [me]: 1500, other: 50 } }, [2, 2]);
    },
    effects: ["moment-chip", "moment-dim"],
  },
};

for (const [kind, { play, effects }] of Object.entries(MOMENTS)) {
  test(`the special moment of ${kind} is shown, unless the player has turned the effects off`, async ({ browser }) => {
    const game = await stage(browser);
    const { page, send } = game;
    const gameId = { durak: "d1", twenty_one: "t1", uno: "u1", poker: "p1" }[kind];
    send({ type: "new_game", game_id: gameId });
    await play(game);
    await expect.poll(() => seen(page)).toEqual(["intro", ...effects].sort());
    // Nothing of them stays
    await expect(page.locator(".intro, .moment-ring, .moment-flood, .moment-chip, .moment-dim")).toHaveCount(0);

    const off = await stage(browser);
    await choose(off.page, "settings");
    await expect(off.page.locator("#effectsBtn")).toHaveAttribute("aria-pressed", "true");
    await off.page.locator("#effectsBtn").click();
    await off.page.locator("#settingsCloseBtn").click();
    off.send({ type: "new_game", game_id: gameId });
    await play(off);
    await expect(off.page.locator("#gameSection")).toBeVisible();
    await off.page.waitForTimeout(1000);
    expect(await seen(off.page)).toEqual([]);
  });
}

test("a poster grows into its page and goes back", async ({ browser }) => {
  const page = await openClient(browser);
  await noteEffects(page);
  await page.reload();
  await register(page);
  await forget(page);
  await openGame(page, "uno");
  expect(await seen(page)).toEqual(["screen-ghost"]);
  await expect(page.locator(".screen-ghost")).toHaveCount(0);
  await expect(page.locator("#gameTitle")).toBeFocused();

  await page.locator("#closeGamePageBtn").click();
  await expect(page.locator('#gameChoiceButtons [data-kind="uno"]')).toBeFocused();
  await expect(page.locator(".screen-ghost")).toHaveCount(0);

  // The choice is kept, and then nothing is drawn over the page
  await choose(page, "settings");
  await page.locator("#effectsBtn").click();
  await page.reload();
  await forget(page);
  await openGame(page, "poker");
  expect(await seen(page)).toEqual([]);
});
