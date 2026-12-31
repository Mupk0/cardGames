import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { applyGameState } from "../../gameMessage";
import { emptyGameState, type GameStateShape, resetState, setState, state } from "../../state";
import { potBet } from "./bets";
import { call, check, chooseBet, fold, moveRefused, raise, startRaise } from "./moves";
import { combinationName, kickerPlace, shownName } from "./names";
import { moveNews } from "./news";
import { hideShowdown, OPEN_MS, RESULT_MS, showdownMs } from "./showdown";
import { shownGame } from "./shown";
import type { FinishedPokerHand, PokerMessage } from "./state";
import { poker } from ".";

vi.mock("../../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));
vi.mock("../../notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
vi.mock("../../sound", () => ({ playCard: vi.fn(), playSound: vi.fn() }));
const send = vi.hoisted(() => vi.fn(() => true));
vi.mock("../../socket", () => ({ sendMessage: send, isConnected: () => true }));

const message = (change: Partial<PokerMessage> = {}): PokerMessage =>
  ({
    type: "poker_state", game_id: "g1", finished: false, current_player: "me",
    players: [{ id: "me", username: "Me", hand_size: 2 }, { id: "bob", username: "Bob", hand_size: 2 }],
    hand: ["AH", "KH"], board: ["KD", "9C", "4H"], combination: { category: "pair", cards: ["KD", "KH", "AH", "9C", "4H"] },
    number: 12, dealer_id: "me", small_blind: 25, big_blind: 50, next_level: 16, next_small_blind: 50, next_big_blind: 100,
    stacks: { me: 1495, bob: 1135 }, bets: { me: 0, bob: 120 }, pot: 250, to_call: 120, raise_min: 240, raise_max: 1255, last_hands: [],
    ...change,
  }) as PokerMessage;
const apply = (before: GameStateShape, change: Partial<PokerMessage> = {}) => applyGameState(before, message(change), 0);
const show = (change: Partial<PokerMessage> = {}) => {
  setState({ gameState: apply(state.gameState, change) });
  poker.stateChanged?.();
};
const part = () => state.gameState.poker;

const finished = (change: Partial<FinishedPokerHand> = {}): FinishedPokerHand => ({
  number: 12, dealer_id: "me", board: ["KD", "9C", "4H", "7D", "2D"], pot: 2760, winner_id: "me",
  hands: [
    { player_id: "me", cards: ["AH", "KH"], combination: { category: "pair", cards: ["KD", "KH", "AH", "9C", "7D"] } },
    { player_id: "bob", cards: ["KC", "QC"], combination: { category: "pair", cards: ["KC", "KD", "QC", "9C", "7D"] } },
  ],
  ...change,
});
/** The next hand, which comes together with the end of the last one. */
const next = (hands: FinishedPokerHand[], change: Partial<PokerMessage> = {}): Partial<PokerMessage> => ({
  number: 13, dealer_id: "bob", hand: ["2S", "7S"], board: [], stacks: { me: 2710, bob: 215 }, bets: { me: 50, bob: 25 }, pot: 0,
  to_call: 0, raise_min: 100, raise_max: 240, last_hands: hands, ...change,
});

beforeEach(() => {
  vi.useFakeTimers();
  resetState();
  poker.stateChanged?.();
  send.mockClear();
  send.mockReturnValue(true);
  setState({ playerId: "me" });
});
afterEach(() => vi.useRealTimers());

describe("the moves", () => {
  it("sends the moves that are possible, one at a time", () => {
    show();
    check(); // there is a bet to call
    expect(send).not.toHaveBeenCalled();
    call();
    fold(); // the answer has not come yet
    expect(send.mock.calls).toEqual([[{ type: "poker_call" }]]);
    moveRefused();
    fold();
    expect(send).toHaveBeenLastCalledWith({ type: "poker_fold" });
    show({ to_call: 0, bets: {} });
    fold(); // nothing to fold to
    check();
    expect(send).toHaveBeenLastCalledWith({ type: "poker_check" });
    expect(send).toHaveBeenCalledTimes(3);
  });

  it("can move again if the message was not sent", () => {
    show();
    send.mockReturnValueOnce(false);
    call();
    call();
    expect(send).toHaveBeenCalledTimes(2);
  });

  it("chooses a bet within the limits", () => {
    show();
    raise(); // nothing is chosen
    startRaise();
    expect(part().raising).toBe(240);
    chooseBet(5000);
    expect(part().raising).toBe(1255);
    chooseBet(1);
    expect(part().raising).toBe(240);
    show(); // the same turn, e.g. after a reconnection
    expect(part().raising).toBe(240);
    raise();
    expect(send.mock.calls).toEqual([[{ type: "poker_raise", amount: 240 }]]);
    show({ current_player: "bob" });
    expect(part().raising).toBeNull();
  });

  it("goes all in at once when no other raise is possible, and does not raise when none is", () => {
    show({ raise_min: 0, raise_max: 0 });
    startRaise();
    expect(send).not.toHaveBeenCalled();
    show({ raise_min: 200, raise_max: 200 });
    startRaise();
    expect(send.mock.calls).toEqual([[{ type: "poker_raise", amount: 200 }]]);
  });

  it("counts the pot after the call", () => {
    show();
    expect([potBet(part(), 0.5), potBet(part(), 1), potBet(part(), 9)]).toEqual([365, 610, 1255]);
  });

  it("does nothing in the turn of the other player", () => {
    show({ current_player: "bob" });
    for (const move of [fold, check, call, startRaise]) move();
    expect(send).not.toHaveBeenCalled();
    expect(part().raising).toBeNull();
  });
});

describe("a showdown", () => {
  it("opens the new cards one after another, then shows the result, then the next hand", () => {
    show();
    show(next([finished()]));
    const steps = () => [shownGame(state.gameState).board.length, part().settled, shownGame(state.gameState).number];
    expect(steps()).toEqual([3, false, 12]);
    expect(shownGame(state.gameState)).toMatchObject({ hands: { me: ["AH", "KH"], bob: ["KC", "QC"] }, stacks: { me: 0, bob: 240 } });
    call();
    check(); // the cards of the next hand are not seen yet
    hideShowdown(); // and the result is not known
    expect(send).not.toHaveBeenCalled();
    vi.advanceTimersByTime(OPEN_MS);
    expect(steps()).toEqual([4, false, 12]);
    vi.advanceTimersByTime(OPEN_MS);
    expect(steps()).toEqual([5, false, 12]);
    vi.advanceTimersByTime(OPEN_MS);
    expect(steps()).toEqual([5, true, 12]);
    expect(shownGame(state.gameState).stacks).toEqual({ me: 2760, bob: 240 });
    vi.advanceTimersByTime(RESULT_MS);
    expect(steps()).toEqual([0, false, 13]);
    expect(shownGame(state.gameState)).toMatchObject({ hands: null, stacks: { me: 2710, bob: 215 } });
    check();
    expect(send).toHaveBeenCalledOnce();
  });

  it("goes on earlier if the player wants, and is not begun again by the same state", () => {
    show({ board: ["KD", "9C", "4H", "7D", "2D"] });
    show(next([finished()]));
    expect(part().settled).toBe(true); // all the cards have been seen
    hideShowdown();
    expect(part().showdowns).toEqual([]);
    show(next([finished()]));
    expect(part().showdowns).toEqual([]);
  });

  it("shows several hands that end with one move, with the chips of each", () => {
    show();
    const second = finished({ number: 13, pot: 100, winner_id: "bob", dealer_id: "bob" });
    show(next([finished(), second], { number: 14, stacks: { me: 2635, bob: 265 }, bets: { me: 25, bob: 50 }, pot: 25 }));
    vi.advanceTimersByTime(3 * OPEN_MS);
    const total = (stacks: Record<string, number>) => stacks.me + stacks.bob;
    const first = shownGame(state.gameState);
    expect([first.number, total(first.stacks)]).toEqual([12, 3000]);
    hideShowdown();
    expect(shownGame(state.gameState)).toMatchObject({ number: 13, board: [] });
    vi.advanceTimersByTime(4 * OPEN_MS);
    const last = shownGame(state.gameState);
    expect(last.stacks.me - first.stacks.me).toBe(-50);
    expect(total(last.stacks)).toBe(3000);
  });

  it("keeps the last one at the end of the game, and says how long to look at it", () => {
    show();
    show(next([finished()], { finished: true, finish_reason: "chips", winner: "bob", current_player: undefined }));
    expect(poker.lastLookMs?.()).toBe(3 * OPEN_MS + RESULT_MS);
    vi.advanceTimersByTime(60_000);
    expect(part()).toMatchObject({ settled: true, showdowns: [{ number: 12 }] });
  });

  it("is not shown after a reload or when a player gives up", () => {
    show(next([finished()]));
    expect(part().showdowns).toEqual([]);
    resetState();
    setState({ playerId: "me" });
    show();
    show(next([finished()]));
    show(next([], { finished: true, finish_reason: "surrender" } as Partial<PokerMessage>));
    expect(part().showdowns).toEqual([]);
    expect(showdownMs(part(), true)).toBe(0);
  });
});

describe("a fold and a check", () => {
  const folded = finished({ hands: [], pot: 250, winner_id: "bob" });

  it("remembers the fold until the next move", () => {
    show();
    show(next([folded]));
    expect(part()).toMatchObject({ folded: { pot: 250 }, showdowns: [] });
    show(next([folded])); // the same state again
    expect(part().folded).not.toBeNull();
    show(next([], { current_player: "bob" }));
    expect(part().folded).toBeNull();
  });

  it("remembers who has checked until the next card", () => {
    show({ to_call: 0, bets: {} });
    show({ to_call: 0, bets: {}, current_player: "bob" });
    expect(part().checkedBy).toBe("me");
    show({ to_call: 0, bets: {}, board: ["KD", "9C", "4H", "7D"], current_player: "bob" });
    expect(part().checkedBy).toBeNull();
  });
});

describe("the names of the combinations", () => {
  it.each([
    ["high_card", "AH KD 9C 4H 2S", "High card: ace"],
    ["pair", "KD KH AH 9C 4H", "Pair of kings"],
    ["two_pairs", "KD KH 9H 9C 4H", "Two pairs: kings and nines"],
    ["three_of_a_kind", "6D 6H 6C KC 4H", "Three sixes"],
    ["straight", "5D 4H 3C 2C AH", "Straight to the five"],
    ["flush", "QD 10D 7D 5D 2D", "Flush, queen high"],
    ["full_house", "10D 10H 10C 3C 3H", "Full house: tens and threes"],
    ["four_of_a_kind", "2D 2H 2C 2S 3H", "Four twos"],
    ["straight_flush", "9D 8D 7D 6D 5D", "Straight flush to the nine"],
    ["straight_flush", "AD KD QD JD 10D", "Royal flush"],
  ] as const)("%s %s", (category, cards, name) => {
    expect(combinationName({ category, cards: cards.split(" ") })).toBe(name);
  });

  it("names the kicker only when it decides", () => {
    const { hands } = finished();
    expect(hands.map((hand) => shownName(hand, kickerPlace(hands)))).toEqual(["Pair of kings, kicker ace", "Pair of kings, kicker queen"]);
    const pairs = (cards: string) => ({ player_id: "x", cards: [], combination: { category: "two_pairs" as const, cards: cards.split(" ") } });
    const two = [pairs("9C 9S 4H 4D JH"), pairs("9C 9S 4H 4D 10C")];
    expect(shownName(two[0], kickerPlace(two))).toBe("Two pairs, kicker jack");
    const flush = (cards: string) => ({ player_id: "x", cards: [], combination: { category: "flush" as const, cards: cards.split(" ") } });
    expect(kickerPlace([flush("QD 10D 7D 5D 2D"), flush("QD 10D 6D 5D 2D")])).toBe(2);
    expect(kickerPlace([hands[0], flush("QD 10D 7D 5D 2D")])).toBe(-1);
    expect(kickerPlace([hands[0], hands[0]])).toBe(-1); // equal
  });
});

describe("the news", () => {
  const news = (before: Partial<PokerMessage>, after: Partial<PokerMessage>) => {
    const was = apply(emptyGameState(), before);
    return moveNews(was, apply(was, after), "me");
  };
  const theirs = { current_player: "bob", to_call: 0, bets: { me: 0, bob: 0 }, stacks: { me: 1000, bob: 1000 } };

  it("tells the moves of the opponent", () => {
    const moved = (stack: number, bet: number, change = {}) => ({ ...theirs, current_player: "me", stacks: { me: 1000, bob: stack }, bets: { me: 0, bob: bet }, ...change });
    expect(news(theirs, moved(1000, 0))).toEqual(["Bob checks"]);
    expect(news(theirs, moved(900, 100))).toEqual(["Bob bets 100"]);
    expect(news(theirs, moved(0, 1000))).toEqual(["Bob is all in: 1,000"]);
    const facing = { ...theirs, bets: { me: 100, bob: 0 } };
    expect(news(facing, moved(700, 300, { bets: { me: 100, bob: 300 } }))).toEqual(["Bob raises to 300"]);
    const [called, cards] = news(facing, moved(900, 0, { board: ["KD", "9C", "4H", "7D"], bets: {} }));
    expect(called).toBe("Bob calls 100");
    expect(cards).toMatch(/^On the table: 7/);
  });

  it("tells how a hand has ended, but not the own moves", () => {
    expect(news({}, { current_player: "bob" })).toEqual([]);
    expect(news({}, next([finished()]))).toEqual(["You: Pair of kings, kicker ace", "Bob: Pair of kings, kicker queen", "You take 2,760"]);
    expect(news({}, next([finished({ winner_id: "" })])).at(-1)).toBe("The pot is split: 1,380 each");
    expect(news({}, next([finished({ hands: [], pot: 250, winner_id: "bob" })]))).toEqual(["Fold. Bob takes 250"]);
  });
});
