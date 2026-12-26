import { describe, expect, it } from "vitest";
import type { GameStateShape } from "../state";
import { attackProblem, getPlayerTurnFlags } from "./playerTurn";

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
    turnTimeout: 30, missedTurns: 0, maxMissedTurns: 3,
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
    expect(f).toEqual({ isMyAttackTurn: true, isMyDefendTurn: false, canThrowIn: false });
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
    expect(f).toEqual({ isMyAttackTurn: false, isMyDefendTurn: true, canThrowIn: false });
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

it("the attacker can throw in while the opponent is defending", () => {
  const defending = slice({ phase: "defend", attackerId: "a", defenderId: "d", currentPlayer: "d" });
  expect(getPlayerTurnFlags(defending, "a").canThrowIn).toBe(true);
  expect(getPlayerTurnFlags(defending, "d").canThrowIn).toBe(false);
});

it("attackProblem follows the rules of the server", () => {
  const problem = (card: string, tableCards: Record<string, string>, pendingAttacks: string[], defenderHandSize: number) =>
    attackProblem(card, { tableCards, pendingAttacks, defenderHandSize })?.key ?? null;
  expect(problem("6S", {}, [], 1)).toBeNull(); // any card begins
  expect(problem("6C", {}, ["6S"], 2)).toBeNull();
  expect(problem("6C", {}, ["6S"], 1)).toBe("game.play.tooManyAttacks");
  expect(problem("7C", {}, ["6S"], 6)).toBe("hand.sameRankWarning");
  // The rank of a beating card fits too; beaten cards need no card of the defender
  expect(problem("7C", { "6S": "7S" }, [], 1)).toBeNull();
  expect(problem("8C", { "6S": "7S" }, [], 1)).toBe("hand.sameRankWarning");
  expect(problem("7C", { "6S": "7S", "6D": "" }, [], 1)).toBe("game.play.tooManyAttacks");
  const five = { "6S": "8S", "6C": "7C", "6D": "7D", "7S": "9S", "8D": "9D" };
  expect(problem("9H", five, [], 7)).toBeNull();
  expect(problem("9H", five, ["8C"], 7)).toBe("game.play.attackFull");
});
