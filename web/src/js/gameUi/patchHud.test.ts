import { afterEach, describe, expect, it, vi } from "vitest";
import en from "../../locales/en.json";
import ru from "../../locales/ru.json";
import { gameResult, patchGameHudFromSlice, turnHint, type GameHudPatchSlice } from "./patchHud";

const slice: GameHudPatchSlice = {
  round: 0,
  deckSize: 0,
  currentPlayer: null,
  playerId: "me",
  players: [],
  trumpSuit: null,
  phase: "finished",
  attackerId: null,
  defenderId: null,
  finished: true,
  winner: null,
  hasCommittedCards: false,
  selectedCount: 0,
  hasCardToThrowIn: false,
  hasNothingToBeatWith: false,
  missedTurns: 0,
  maxMissedTurns: 3,
  watching: false,
};

afterEach(() => vi.unstubAllGlobals());

/** Text and classes of the status line after the patch. */
function status(over: Partial<GameHudPatchSlice>): [string, string] {
  const el = {
    textContent: "",
    className: "",
    classList: { add: (name: string) => (el.className += ` ${name}`) },
  };
  vi.stubGlobal("document", {
    getElementById: (id: string) => (id === "gameStatus" ? el : null),
    querySelector: () => null,
  });
  patchGameHudFromSlice({ ...slice, ...over });
  return [el.textContent, el.className];
}

describe("game status", () => {
  it("shows a draw when nobody lost", () => {
    for (const winner of ["", null]) {
      expect(status({ winner })).toEqual([en["game.statusDraw"], "info-value status-draw"]);
    }
  });

  it("treats the winner field as the loser", () => {
    expect(status({ winner: "me" })).toEqual([en["game.statusYouLost"], "info-value status-lost"]);
    expect(status({ winner: "other" })).toEqual([en["game.statusYouWon"], "info-value status-won"]);
    expect(gameResult("other", "me")).toBe("won");
  });

  it("shows no result before the end", () => {
    expect(status({ finished: false })[0]).toBe(en["game.statusInProgress"]);
  });
});

it("the hint says what to do", () => {
  const hint = (over: Partial<GameHudPatchSlice>) =>
    turnHint({ ...slice, finished: false, currentPlayer: "me", phase: "attack", ...over });
  expect(hint({})).toBe("game.hint.attack");
  expect(hint({ selectedCount: 1 })).toBe("game.hint.attackMore");
  expect(hint({ finished: true })).toBeNull();
  expect(hint({ currentPlayer: null })).toBeNull();
  for (const phase of ["attack", "defend", "pickup"]) {
    expect(en).toHaveProperty([hint({ phase }) ?? ""]);
    expect(en).toHaveProperty([hint({ phase, currentPlayer: "other" }) ?? ""]);
  }
  // Throwing in
  expect(hint({ hasCommittedCards: true })).toBe("game.hint.throwIn");
  expect(hint({ hasCommittedCards: true, currentPlayer: "other" })).toBe("game.hint.opponent.throwIn");
  const defending = { phase: "defend", hasCommittedCards: true, currentPlayer: "other" };
  expect(hint(defending)).toBe("game.hint.opponent.defend");
  expect(hint({ ...defending, hasCardToThrowIn: true })).toBe("game.hint.opponent.defendThrowIn");
  // After some cards are beaten the phase is still "defend"
  expect(hint({ ...defending, currentPlayer: "me", hasNothingToBeatWith: true })).toBe("game.hint.pickup");
});

it("both languages have the same texts", () => {
  expect(Object.keys(ru).sort()).toEqual(Object.keys(en).sort());
});
