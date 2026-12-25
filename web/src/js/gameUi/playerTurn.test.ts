import { describe, expect, it } from "vitest";
import type { GameStateShape } from "../state";
import { getPlayerTurnFlags } from "./playerTurn";

function slice(over: Partial<GameStateShape>): GameStateShape {
  return {
    gameId: null,
    hand: [],
    round: 0,
    deckSize: 0,
    discardSize: 0,
    currentPlayer: null,
    attackerId: null,
    defenderId: null,
    phase: "attack",
    trumpCard: null,
    trumpSuit: null,
    tableCards: {},
    pendingAttacks: [],
    pendingAttacksCount: 0,
    players: [],
    finished: false,
    winner: null,
    elapsedTime: 0,
    gameStartTime: null,
    turnElapsedTime: 0,
    turnTimeout: 30,
    lastTurnElapsedTime: 0,
    lastTurnElapsedTimeUpdate: null,
    showBeatenCards: false,
    beatenCardsSnapshot: null,
    lastDefendedPair: null,
    ...over,
  };
}

describe("getPlayerTurnFlags", () => {
  const me = "p1";

  it("detects my attack turn", () => {
    const f = getPlayerTurnFlags(
      slice({
        phase: "attack",
        attackerId: me,
        currentPlayer: me,
        defenderId: "p2",
      }),
      me
    );
    expect(f).toEqual({ isMyAttackTurn: true, isMyDefendTurn: false });
  });

  it("detects my defend turn", () => {
    const f = getPlayerTurnFlags(
      slice({
        phase: "defend",
        defenderId: me,
        currentPlayer: me,
        attackerId: "p2",
      }),
      me
    );
    expect(f).toEqual({ isMyAttackTurn: false, isMyDefendTurn: true });
  });

  it("is false when phase matches role but not current player", () => {
    const f = getPlayerTurnFlags(
      slice({
        phase: "attack",
        attackerId: me,
        currentPlayer: "p2",
        defenderId: "p2",
      }),
      me
    );
    expect(f.isMyAttackTurn).toBe(false);
  });

  it("is false when wrong phase for role", () => {
    const f = getPlayerTurnFlags(
      slice({
        phase: "attack",
        defenderId: me,
        currentPlayer: me,
        attackerId: "p2",
      }),
      me
    );
    expect(f.isMyDefendTurn).toBe(false);
  });
});
