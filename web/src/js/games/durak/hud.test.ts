import { expect, it } from "vitest";
import en from "../../../locales/en.json";
import { turnHint } from "./hud";

type Slice = Parameters<typeof turnHint>[0];

const slice: Slice = {
  currentPlayer: "me", playerId: "me", phase: "attack", finished: false, selectedCount: 0,
  hasCommittedCards: false, hasCardToThrowIn: false, hasNothingToBeatWith: false, defenceReady: false,
};

it("the hint says what to do", () => {
  const hint = (over: Partial<Slice>) => turnHint({ ...slice, ...over });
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
  expect(hint({ ...defending, currentPlayer: "me", defenceReady: true })).toBe("game.hint.defenceReady");
});
