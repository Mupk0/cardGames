import { describe, expect, it } from "vitest";
import { applyGameState as apply } from "./gameMessage";
import type { DurakMessage } from "./games/durak/state";
import { emptyGameState, type GameStateShape } from "./state";

const NOW = 1_000_000;
const applyGameState = (game: GameStateShape, data: DurakMessage, now: number) => apply(game, data, now);
const playing = { ...emptyGameState(), open: true, gameId: "g1", currentPlayer: "me", gameStartTime: 5 };

// The part of Durak is also in games/durak/message.test.ts and beatenCards.test.ts
describe("applyGameState", () => {
  it("does not change the game it is given", () => {
    const before = structuredClone(playing);
    applyGameState(playing, { game_id: "g1", table_cards: { "7H": "" }, finished: true }, NOW);
    expect(playing).toEqual(before);
  });

  it("opens the table and finds the trump suit", () => {
    const game = applyGameState(emptyGameState(), { game_id: "g1", trump_card: "10H", hand: ["7S"] }, NOW);
    expect(game).toMatchObject({ open: true, gameId: "g1", hand: ["7S"], durak: { trumpSuit: "H" } });
  });

  it("keeps what the message does not mention", () => {
    const durak = { deckSize: 9, attackerId: "me", pendingAttacks: ["7S"] };
    const before = { ...playing, hand: ["7S"], durak: { ...playing.durak, ...durak } };
    expect(applyGameState(before, { game_id: "g1", round: 0, attacker_id: "" }, NOW)).toMatchObject({
      hand: ["7S"], currentPlayer: "me", durak,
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
      { ...playing, durak: { ...playing.durak, pendingAttacks: ["7S"], pendingAttacksCount: 1 } },
      { game_id: "g1", finished: true, winner: "me", elapsed_time: 90 },
      NOW
    );
    expect(game).toMatchObject({
      open: true, finished: true, gameId: null, winner: "me", gameStartTime: null, elapsedTime: 90,
      durak: { pendingAttacks: [], pendingAttacksCount: 0 },
    });
  });
});
