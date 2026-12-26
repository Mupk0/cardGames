import { describe, expect, it, vi } from "vitest";
import { applyGameState } from "../gameMessage";
import { emptyGameState, type GameStateShape } from "../state";
import { moveNews, turnNews } from "./moveNews";

vi.mock("../accessibility", () => ({ announce: vi.fn(), speak: vi.fn() }));

const game = (change: Partial<GameStateShape>): GameStateShape => ({
  ...emptyGameState(), open: true, gameId: "g1", trumpSuit: "S", attackerId: "other", defenderId: "me", ...change,
});

describe("moveNews", () => {
  it("names both players to those who watch", () => {
    const watched = { watching: true, players: [{ id: "a", username: "Ann" }, { id: "b", username: "Bob" }], attackerId: "a", defenderId: "b" };
    const [before, attacked, beaten] = ["{}", '{"7H":""}', '{"7H":"QH"}'].map((table) => game({ ...watched, tableCards: JSON.parse(table) }));
    expect(moveNews(before, attacked, "me")).toEqual(["Ann attacks: 7 of hearts"]);
    expect(moveNews(attacked, beaten, "me")).toEqual(["Bob defends. Attack: 7 of hearts. Answer: queen of hearts"]);
    expect(turnNews(before, game({ ...watched, finished: true, winner: "a" }), "me")).toEqual(["Bob wins!"]);
  });

  it("names the trump suit of a new game", () => {
    expect(moveNews(emptyGameState(), game({ tableCards: { "7H": "" } }), "me")).toEqual(["Trump Suit: spades"]);
  });

  it("names the cards of the opponent's attack, but not those already on the table", () => {
    const before = game({ tableCards: { "7H": "9H" } });
    const after = game({ tableCards: { "7H": "9H", "9S": "", "7D": "" } });
    expect(moveNews(before, after, "me")).toEqual(["Your opponent plays: 9 of spades, trump, 7 of diamonds"]);
    expect(moveNews(after, after, "me")).toEqual([]);
  });

  it("names what the opponent beats, and not the player's own moves", () => {
    const roles = { attackerId: "me", defenderId: "other" };
    const before = game({ ...roles });
    const attacked = game({ ...roles, tableCards: { "7H": "" } });
    const beaten = game({ ...roles, tableCards: { "7H": "QH" } });
    expect(moveNews(before, attacked, "me")).toEqual([]);
    expect(moveNews(attacked, beaten, "me")).toEqual(["Your opponent beats 7 of hearts with queen of hearts"]);
    expect(moveNews(game({ tableCards: { "7H": "" } }), game({ tableCards: { "7H": "QH" } }), "me")).toEqual([]);
  });

  it("tells how the round has ended", () => {
    const roles = { attackerId: "me", defenderId: "other", phase: "defend" };
    const before = game({ ...roles, tableCards: { "7H": "" } });
    const picked = applyGameState(before, { game_id: "g1", table_cards: {}, last_defended_pair: null }, 0);
    expect(moveNews(before, picked, "me")).toEqual(["Your opponent picks up the cards"]);
    // The last defence ends the round in the same message
    const pair = { attack_card: "7H", defend_card: "8H" };
    const beaten = applyGameState(before, { game_id: "g1", table_cards: {}, last_defended_pair: pair, attacker_id: "other", defender_id: "me" }, 0);
    expect(moveNews(before, beaten, "me")).toEqual(["Your opponent beats 7 of hearts with 8 of hearts", "All cards are beaten"]);
    const seen = game({ ...roles, phase: "attack", tableCards: { "7H": "8H" } });
    expect(moveNews(seen, applyGameState(seen, { game_id: "g1", table_cards: {} }, 0), "me")).toEqual(["All cards are beaten"]);
    // The player knows that they have picked up the cards
    expect(moveNews(game({ tableCards: { "7H": "" } }), game({}), "me")).toEqual([]);
  });
});

describe("turnNews", () => {
  it("tells once whose turn it is and how the game has ended", () => {
    const mine = game({ currentPlayer: "me" });
    const theirs = game({ currentPlayer: "other" });
    const lost = { ...mine, finished: true, winner: "me" };
    expect(turnNews(theirs, mine, "me")).toEqual(["Your turn"]);
    expect(turnNews(mine, theirs, "me")).toEqual(["Your opponent's turn"]);
    expect(turnNews(mine, mine, "me")).toEqual([]);
    expect(turnNews(mine, lost, "me")).toEqual(["You Lost (Durak)"]);
    expect(turnNews(lost, lost, "me")).toEqual([]);
  });
});
