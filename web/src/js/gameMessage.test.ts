import { describe, expect, it } from "vitest";
import { applyGameState, countDiscarded } from "./gameMessage";
import { emptyGameState } from "./state";

const NOW = 1_000_000;
const playing = { ...emptyGameState(), open: true, gameId: "g1", currentPlayer: "me", gameStartTime: 5 };

// What happens to beaten cards is in gameUi/beatenCards.test.ts
describe("applyGameState", () => {
  it("does not change the game it is given", () => {
    const before = structuredClone(playing);
    applyGameState(playing, { game_id: "g1", table_cards: { "7H": "" }, finished: true }, NOW);
    expect(playing).toEqual(before);
  });

  it("opens the table and finds the trump suit", () => {
    const game = applyGameState(emptyGameState(), { game_id: "g1", trump_card: "10H", hand: ["7S"] }, NOW);
    expect(game).toMatchObject({ open: true, gameId: "g1", trumpSuit: "H", hand: ["7S"] });
  });

  it("keeps what the message does not mention", () => {
    const before = { ...playing, hand: ["7S"], deckSize: 9, attackerId: "me", pendingAttacks: ["7S"] };
    expect(applyGameState(before, { game_id: "g1", round: 0, attacker_id: "" }, NOW)).toMatchObject({
      hand: ["7S"], deckSize: 9, attackerId: "me", pendingAttacks: ["7S"], currentPlayer: "me",
    });
  });

  it("counts the time from the server's answer", () => {
    const game = applyGameState(emptyGameState(), { game_id: "g1", current_player: "me", elapsed_time: 60, turn_elapsed_time: 7 }, NOW);
    expect(game).toMatchObject({ gameStartTime: NOW - 60_000, lastTurnElapsedTime: 7, lastTurnElapsedTimeUpdate: NOW });
    const next = applyGameState(game, { current_player: "other", elapsed_time: 61 }, NOW + 5000);
    expect(next).toMatchObject({ gameStartTime: NOW - 60_000, lastTurnElapsedTime: 0, lastTurnElapsedTimeUpdate: null });
  });

  it("leaves nothing to return to after the end", () => {
    const game = applyGameState(
      { ...playing, pendingAttacks: ["7S"], pendingAttacksCount: 1 },
      { game_id: "g1", finished: true, winner: "me", elapsed_time: 90 },
      NOW
    );
    expect(game).toMatchObject({
      open: true, finished: true, gameId: null, winner: "me", pendingAttacks: [], pendingAttacksCount: 0,
      gameStartTime: null, elapsedTime: 90,
    });
  });
});

describe("countDiscarded", () => {
  it("counts the cards that are nowhere else", () => {
    const players = [{ hand_size: 5 }, { hand_size: 4 }];
    expect(countDiscarded([{ hand_size: 6 }, { hand_size: 6 }], {}, 24)).toBe(0);
    expect(countDiscarded(players, { "7H": "8H", "7C": "" }, 14)).toBe(10);
  });
});
