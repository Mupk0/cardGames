import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { applyGameState } from "../../gameMessage";
import { emptyGameState, type GameStateShape, resetState, setGame, setState, state } from "../../state";
import { gameChanged } from "..";
import { FINISHED_DEAL_MS, hideFinishedDeal, LAST_CARD_MS } from "./finishedDeal";
import { moveRefused, stand, takeCard } from "./moves";
import { moveNews } from "./news";
import { isComplete, pointsText } from "./points";
import type { FinishedDeal, TwentyOneMessage } from "./state";

vi.mock("../../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));
vi.mock("../../notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
const send = vi.hoisted(() => vi.fn(() => true));
vi.mock("../../gameUi/cardMotion", async (original) => ({ ...(await original<object>()), expectDeal: vi.fn() }));
vi.mock("../../socket", () => ({ sendMessage: send, isConnected: () => true }));

const players = (mine: number, theirs: number) => [
  { id: "me", username: "Me", hand_size: mine },
  { id: "bob", username: "Bob", hand_size: theirs },
];
const lastDeal: FinishedDeal = {
  dealer_id: "bob",
  winner_id: "bob",
  hands: [
    { player_id: "me", cards: ["10S", "10H", "QS"], points: 23 },
    { player_id: "bob", cards: ["AS", "8H"], points: 19 },
  ],
};
const message = (change: Partial<TwentyOneMessage> = {}): TwentyOneMessage => ({
  type: "twenty_one_state", game_id: "g1", finished: false, current_player: "me", players: players(2, 2),
  hand: ["10S", "10H"], points: 20, dealer_id: "bob", deal: 1, stopped: [], won: { me: 0, bob: 0 }, deals_to_win: 5, ...change,
});
const apply = (before: GameStateShape, change: Partial<TwentyOneMessage> = {}) => applyGameState(before, message(change), 0);
const nextDeal = { deal: 2, last_deal: lastDeal, dealer_id: "me", current_player: "bob", won: { me: 0, bob: 1 } };

beforeEach(() => {
  resetState();
  send.mockClear();
  setState({ playerId: "me" });
});

describe("the state", () => {
  it("shows a deal that has just ended, and only then", () => {
    const first = apply(emptyGameState());
    expect(first.kind).toBe("twenty_one");
    expect(first.twentyOne).toMatchObject({ points: 20, dealerId: "bob", deal: 1, shownDeal: null });
    const second = apply(first, nextDeal);
    expect(second.twentyOne.shownDeal).toBe(lastDeal);
    // The next move of the opponent leaves it on the screen
    expect(apply(second, { ...nextDeal, players: players(2, 3) }).twentyOne.shownDeal).toBe(lastDeal);
    // After a reload it is an old story
    expect(apply(emptyGameState(), nextDeal).twentyOne.shownDeal).toBeNull();
  });

  it("shows the last deal of the game, unless the game has ended otherwise", () => {
    const before = apply(emptyGameState());
    const end = { finished: true, last_deal: lastDeal, hand: [] };
    expect(apply(before, { ...end, finish_reason: "deals" }).twentyOne.shownDeal).toBe(lastDeal);
    expect(apply(before, { ...end, finish_reason: "give_up" }).twentyOne.shownDeal).toBeNull();
  });
});

describe("a finished deal", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    setState({ gameState: apply(apply(emptyGameState()), { ...nextDeal, current_player: "me" }) });
    gameChanged();
  });
  afterEach(() => {
    resetState();
    gameChanged(); // stops the timer
    vi.useRealTimers();
  });

  it("is laid on the table after the last card has been seen, and disappears in time", () => {
    expect(state.gameState.twentyOne.dealLaid).toBe(false);
    hideFinishedDeal(); // too early
    vi.advanceTimersByTime(LAST_CARD_MS - 1);
    expect(state.gameState.twentyOne).toMatchObject({ shownDeal: lastDeal, dealLaid: false });
    vi.advanceTimersByTime(1);
    expect(state.gameState.twentyOne.dealLaid).toBe(true);
    vi.advanceTimersByTime(FINISHED_DEAL_MS - 1);
    expect(state.gameState.twentyOne.shownDeal).toBe(lastDeal);
    vi.advanceTimersByTime(1);
    expect(state.gameState.twentyOne.shownDeal).toBeNull();
  });

  it("can be closed earlier, and only then a move can be made", () => {
    vi.advanceTimersByTime(LAST_CARD_MS);
    takeCard();
    expect(send).not.toHaveBeenCalled();
    hideFinishedDeal();
    expect(state.gameState.twentyOne).toMatchObject({ shownDeal: null, dealLaid: false });
    takeCard();
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("is laid at once if nobody has taken a card", () => {
    const before = apply(emptyGameState(), { players: players(3, 2) });
    expect(apply(before, nextDeal).twentyOne.dealLaid).toBe(true);
  });

  it("stays under the result of the game", () => {
    setState({ gameState: apply(apply(emptyGameState()), { finished: true, finish_reason: "deals", last_deal: lastDeal, hand: [] }) });
    gameChanged();
    vi.advanceTimersByTime(LAST_CARD_MS + 2 * FINISHED_DEAL_MS);
    expect(state.gameState.twentyOne).toMatchObject({ shownDeal: lastDeal, dealLaid: true });
  });
});

describe("moves", () => {
  it("are sent one at a time", () => {
    setState({ gameState: apply(emptyGameState()) });
    takeCard();
    takeCard();
    stand();
    expect(send.mock.calls).toEqual([[{ type: "take_card" }]]);
    setState({ gameState: apply(state.gameState) }); // the answer
    stand();
    moveRefused();
    stand();
    expect(send).toHaveBeenCalledTimes(3);
  });

  it("wait for the turn, and can be repeated if there was no connection", () => {
    setState({ gameState: apply(emptyGameState(), { current_player: "bob" }) });
    takeCard();
    expect(send).not.toHaveBeenCalled();
    setGame({ currentPlayer: "me" });
    send.mockReturnValueOnce(false);
    takeCard();
    takeCard();
    expect(send).toHaveBeenCalledTimes(2);
  });
});

it.each([
  [["AS", "AH"], 22, "Two aces", true],
  [["10S", "10H", "JS"], 22, "22 points, too many", true],
  [["10S", "AH"], 21, "21 points", true],
  [["10S", "10H"], 20, "20 points", false],
] as const)("describes the hand %j", (hand, points, text, complete) => {
  expect(pointsText([...hand], points)).toBe(text);
  expect(isComplete([...hand], points)).toBe(complete);
});

describe("news", () => {
  const first = apply(emptyGameState());

  it("tell who deals in a new game", () => {
    expect(moveNews(emptyGameState(), first, "me")).toEqual(["Bob deals"]);
  });

  it("tell what the opponent does, but not the player's own moves", () => {
    const theirTurn = apply(first, { current_player: "bob" });
    expect(moveNews(first, theirTurn, "me")).toEqual([]);
    expect(moveNews(first, apply(first, { players: players(3, 2) }), "me")).toEqual([]);
    expect(moveNews(theirTurn, apply(theirTurn, { current_player: "bob", players: players(2, 3) }), "me")).toEqual(["Your opponent takes a card"]);
    expect(moveNews(theirTurn, apply(theirTurn), "me")).toEqual(["Your opponent stops"]);
  });

  it("name the players for a watcher", () => {
    const watching = { ...first, watching: true };
    const theirTurn = apply(watching, { current_player: "bob", type: "twenty_one_watch_state" });
    expect(moveNews(watching, theirTurn, "watcher")).toEqual(["Me stops"]);
    expect(moveNews(theirTurn, apply(theirTurn, { current_player: "bob", players: players(2, 3) }), "watcher")).toEqual(["Bob takes a card"]);
    expect(moveNews(theirTurn, apply(theirTurn, nextDeal), "watcher")).toEqual(["Bob wins the deal", "Me: 23 points, too many", "Bob: 19 points", "Me deals"]);
  });

  it("tell how a deal has ended, once", () => {
    const second = apply(first, nextDeal);
    expect(moveNews(first, second, "me")).toEqual(["Bob wins the deal", "You: 23 points, too many", "Bob: 19 points", "You deal"]);
    expect(moveNews(second, apply(second, nextDeal), "me")).toEqual([]);
  });
});
