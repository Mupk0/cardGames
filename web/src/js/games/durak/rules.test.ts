import { describe, expect, it } from "vitest";
import { emptyGameState, type GameStateShape } from "../../state";
import { attackProblem, canBeat, canBeatAnyAttackCard, getPlayerTurnFlags, listUndefendedAttackCards } from "./rules";
import { type DurakState, emptyDurakState } from "./state";

function slice({ currentPlayer, ...durak }: Partial<DurakState> & { currentPlayer: string }): GameStateShape {
  return { ...emptyGameState(), currentPlayer, durak: { ...emptyDurakState(), ...durak } };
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

describe("listUndefendedAttackCards", () => {
  it("returns attacks with empty defend slot", () => {
    expect(listUndefendedAttackCards({ "7H": "", "8S": "9S" })).toEqual(["7H"]);
  });

  it("returns all when none defended", () => {
    expect(listUndefendedAttackCards({ a: "", b: "" }).sort()).toEqual(["a", "b"]);
  });

  it("returns empty for null/undefined", () => {
    expect(listUndefendedAttackCards(null)).toEqual([]);
    expect(listUndefendedAttackCards(undefined)).toEqual([]);
  });
});

describe("canBeat", () => {
  const trump = "H";

  it("trump beats higher non-trump of any suit", () => {
    expect(canBeat("AS", "2H", trump)).toBe(true);
    expect(canBeat("AS", "2D", trump)).toBe(false);
  });

  it("both trump: higher rank wins", () => {
    expect(canBeat("9H", "10H", trump)).toBe(true);
    expect(canBeat("10H", "9H", trump)).toBe(false);
    expect(canBeat("KH", "AH", trump)).toBe(true);
  });

  it("same non-trump suit: higher rank wins", () => {
    expect(canBeat("7S", "9S", null)).toBe(true);
    expect(canBeat("9S", "7S", null)).toBe(false);
  });

  it("different non-trump suits: cannot beat", () => {
    expect(canBeat("7S", "9C", null)).toBe(false);
  });

  it("returns false for invalid card values", () => {
    expect(canBeat("XX", "2S", null)).toBe(false);
    expect(canBeat("2S", "XX", null)).toBe(false);
  });
});

describe("canBeatAnyAttackCard", () => {
  it("returns false for empty attacks", () => {
    expect(canBeatAnyAttackCard("AS", [], "H")).toBe(false);
  });

  it("is true if the card beats any undefended attack", () => {
    expect(canBeatAnyAttackCard("KH", ["7S", "QD"], "H")).toBe(true);
    expect(canBeatAnyAttackCard("3S", ["AS"], null)).toBe(false);
  });
});
