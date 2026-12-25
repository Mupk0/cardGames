import { describe, expect, it } from "vitest";
import {
  countDiscarded,
  attackWouldExceedDefenderHandSize,
  computePlayTurnFlags,
  listUndefendedAttackCards,
} from "./game";

describe("computePlayTurnFlags", () => {
  const base = {
    phase: "attack",
    attackerId: "a1",
    defenderId: "d1",
    currentPlayer: "a1",
    playerId: "a1",
  };

  it("isMyAttackTurn when phase attack, player is attacker and current", () => {
    expect(computePlayTurnFlags(base)).toMatchObject({
      isAttacker: true,
      isDefender: false,
      isCurrentPlayer: true,
      isMyAttackTurn: true,
      isMyDefendTurn: false,
    });
  });

  it("isMyDefendTurn when phase defend, player is defender and current", () => {
    expect(
      computePlayTurnFlags({
        phase: "defend",
        attackerId: "a1",
        defenderId: "d1",
        currentPlayer: "d1",
        playerId: "d1",
      })
    ).toMatchObject({
      isMyAttackTurn: false,
      isMyDefendTurn: true,
    });
  });

  it("not attack turn when current player is someone else", () => {
    expect(
      computePlayTurnFlags({
        ...base,
        currentPlayer: "d1",
      })
    ).toMatchObject({
      isAttacker: true,
      isCurrentPlayer: false,
      isMyAttackTurn: false,
    });
  });

  it("handles null ids", () => {
    expect(
      computePlayTurnFlags({
        phase: "attack",
        attackerId: null,
        defenderId: null,
        currentPlayer: null,
        playerId: "x",
      })
    ).toMatchObject({
      isAttacker: false,
      isDefender: false,
      isCurrentPlayer: false,
      isMyAttackTurn: false,
      isMyDefendTurn: false,
    });
  });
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

describe("attackWouldExceedDefenderHandSize", () => {
  it("false when total including new card equals defender hand", () => {
    expect(
      attackWouldExceedDefenderHandSize({
        tableCards: { a: "", b: "" },
        pendingAttacks: ["c"],
        defenderHandSize: 4,
      })
    ).toBe(false);
  });

  it("true when one more attack would exceed defender hand", () => {
    expect(
      attackWouldExceedDefenderHandSize({
        tableCards: { a: "" },
        pendingAttacks: ["b", "c"],
        defenderHandSize: 3,
      })
    ).toBe(true);
  });

  it("counts empty table with pending + 1", () => {
    expect(
      attackWouldExceedDefenderHandSize({
        tableCards: {},
        pendingAttacks: ["x"],
        defenderHandSize: 2,
      })
    ).toBe(false);
    expect(
      attackWouldExceedDefenderHandSize({
        tableCards: {},
        pendingAttacks: ["x"],
        defenderHandSize: 1,
      })
    ).toBe(true);
  });
});

describe("countDiscarded", () => {
  it("counts the cards that are nowhere else", () => {
    const players = [{ hand_size: 5 }, { hand_size: 4 }];
    expect(countDiscarded([{ hand_size: 5 }, { hand_size: 5 }], {}, 42)).toBe(0);
    expect(countDiscarded(players, { "7H": "8H", "7C": "" }, 30)).toBe(10);
  });
});
