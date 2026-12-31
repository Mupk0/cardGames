import { beforeEach, describe, expect, it, vi } from "vitest";
import { applyGameState } from "../../gameMessage";
import { showWarning } from "../../notifications";
import { emptyGameState, type GameStateShape, resetState, setState, state } from "../../state";
import { unoCardLabel } from "./card";
import { chooseColor, drawCard, dropRules, keepCard, moveRefused, playCard, takeBack } from "./moves";
import { moveNews } from "./news";
import { cardProblem, sortUnoCards } from "./rules";
import type { UnoMessage } from "./state";
import { uno } from ".";

vi.mock("../../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));
vi.mock("../../notifications", () => ({ showError: vi.fn(), showInfo: vi.fn(), showWarning: vi.fn() }));
const send = vi.hoisted(() => vi.fn(() => true));
vi.mock("../../socket", () => ({ sendMessage: send, isConnected: () => true }));

const players = (mine: number, theirs: number) => [
  { id: "me", username: "Me", hand_size: mine },
  { id: "bob", username: "Bob", hand_size: theirs },
];
const message = (change: Partial<UnoMessage> = {}): UnoMessage => ({
  type: "uno_state", game_id: "g1", finished: false, current_player: "me", players: players(4, 7),
  hand: ["G1a", "R2a", "Wa", "Fa"], top_card: "R5a", color: "R", deck_size: 90, ...change,
});
const apply = (before: GameStateShape, change: Partial<UnoMessage> = {}) => applyGameState(before, message(change), 0);
const show = (change: Partial<UnoMessage> = {}) => setState({ gameState: apply(state.gameState, change) });
const part = () => state.gameState.uno;

beforeEach(() => {
  resetState();
  vi.clearAllMocks();
  send.mockReturnValue(true);
  setState({ playerId: "me" });
});

describe("the state", () => {
  it("remembers the cards under the top one", () => {
    show();
    expect(state.gameState.kind).toBe("uno");
    for (const card of ["R6a", "R7a", "R8a", "R9a"]) show({ top_card: card });
    expect(part().pile).toEqual(["R6a", "R7a", "R8a", "R9a"]);
    show({ top_card: "R9a" });
    expect(part().pile).toHaveLength(4);
    show({ top_card: "B9a", hand: ["R7a"] }); // drawn from a new deck
    expect(part().pile).toEqual(["R6a", "R8a", "R9a", "B9a"]);
    show({ game_id: "g2", top_card: "Y1a" });
    expect(part().pile).toEqual(["Y1a"]);
  });

  it("forgets the drawn card when the server does not name it any more", () => {
    show({ drawn_card: "R2a" });
    expect(part().drawnCard).toBe("R2a");
    show();
    expect(part().drawnCard).toBeNull();
  });
});

describe("the rules", () => {
  const problem = (card: string, change: Partial<UnoMessage> = {}) => cardProblem(card, apply(emptyGameState(), change));

  it("allows the color, the value and the black cards", () => {
    expect(["R2a", "G5b", "Wa"].map((card) => problem(card))).toEqual([null, null, null]);
    expect(problem("G1a")).toBe("serverError.card_not_playable");
    expect(problem("Fa")).toBe("serverError.wild_four_not_allowed");
    expect(problem("Fa", { hand: ["G1a", "Fa"] })).toBeNull();
    expect(problem("G1a", { top_card: "Wb", color: "G" })).toBeNull();
    expect(problem("R2a", { drawn_card: "Wa" })).toBe("serverError.only_drawn_card");
  });

  it("sorts by color and value, the black cards last", () => {
    expect(sortUnoCards(["Fa", "B1a", "RDa", "R9a", "Wa", "Y0a", "R9b", "RSa"])).toEqual(["R9a", "R9b", "RSa", "RDa", "Y0a", "B1a", "Wa", "Fa"]);
  });
});

describe("the moves", () => {
  it("shows a card on the table before the server answers, and sends no second move", () => {
    show();
    playCard("G1a"); // does not fit
    expect(send).not.toHaveBeenCalled();
    expect(showWarning).toHaveBeenCalledOnce();
    playCard("R2a");
    expect(send).toHaveBeenCalledWith({ type: "uno_play", card: "R2a" });
    expect(part().sent).toEqual({ card: "R2a" });
    expect(dropRules.staysOnTable("R2a", null)).toBe(true);
    playCard("Wa");
    drawCard();
    expect(send).toHaveBeenCalledTimes(1);
    moveRefused();
    expect(part().sent).toBeNull();
  });

  it("asks for a color of a black card, which can be taken back", () => {
    show();
    playCard("Wa");
    expect(part().choosing).toBe("Wa");
    drawCard();
    takeBack();
    expect(part().choosing).toBeNull();
    chooseColor("B");
    expect(send).not.toHaveBeenCalled();
    playCard("Wa");
    chooseColor("B");
    expect(send).toHaveBeenCalledWith({ type: "uno_play", card: "Wa", color: "B" });
    expect(part()).toMatchObject({ choosing: null, sent: { card: "Wa", color: "B" } });
    show({ top_card: "Wa", color: "B", current_player: "bob" });
    expect(part()).toMatchObject({ sent: null, color: "B" });
  });

  it("draws once, and then keeps the card", () => {
    show();
    keepCard();
    expect(send).not.toHaveBeenCalled();
    drawCard();
    expect(send).toHaveBeenLastCalledWith({ type: "uno_draw" });
    show({ drawn_card: "R2a" });
    drawCard();
    expect(send).toHaveBeenCalledTimes(1);
    keepCard();
    expect(send).toHaveBeenLastCalledWith({ type: "uno_pass" });
  });

  it("does nothing out of turn, in a game of others or without a connection", () => {
    show({ current_player: "bob" });
    playCard("R2a");
    drawCard();
    expect(dropRules.dropProblem("R2a", null)).not.toBeNull();
    expect(send).not.toHaveBeenCalled();
    show();
    send.mockReturnValue(false);
    playCard("R2a");
    expect(part().sent).toBeNull();
  });
});

describe("the news", () => {
  const news = (before: Partial<UnoMessage>, after: Partial<UnoMessage>) => {
    const first = apply(emptyGameState(), before);
    return moveNews(first, apply(first, after), "me");
  };
  const bobs = { current_player: "bob" };

  it("tells what the opponent does", () => {
    expect(news(bobs, { top_card: "R7a", players: players(4, 6) })).toEqual(["Bob plays: red 7"]);
    expect(news(bobs, { players: players(4, 8), ...bobs })).toEqual(["Bob draws a card"]);
    expect(news(bobs, { top_card: "RSa", players: players(4, 6), ...bobs })).toEqual(["Bob plays: red skip", "You miss the turn"]);
    expect(news(bobs, { top_card: "Fb", color: "G", players: players(8, 6), ...bobs })).toEqual([
      "Bob plays: wild draw four", "Color: green", "You draw 4 cards and miss the turn",
    ]);
  });

  it("says nothing about the player's own moves, except the last card", () => {
    expect(news({}, { top_card: "R2a", players: players(3, 7), ...bobs })).toEqual([]);
    expect(news({}, { top_card: "R2a", players: players(1, 7), ...bobs })).toEqual(["Uno! You have one card left"]);
    expect(news({ ...bobs, players: players(4, 2) }, { top_card: "R7a", players: players(4, 1) })).toEqual([
      "Bob plays: red 7", "Uno! Bob has one card left",
    ]);
    expect(news({ players: players(1, 7) }, { players: players(1, 7), ...bobs })).toEqual([]);
  });

  it("names the cards", () => {
    expect(["B0a", "YRb", "GDa", "Wc"].map(unoCardLabel)).toEqual(["blue 0", "yellow reverse", "green draw two", "wild card"]);
    expect(uno.missedMoveText({ action: "draw", cards: ["B0a"] }, false)).toBe("Time is up: a card drawn (blue 0)");
    expect(uno.missedMoveText({ action: "pass", cards: [] }, false)).toBe("Time is up: the turn is over");
  });
});
