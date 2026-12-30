import { afterEach, expect, it, vi } from "vitest";
import en from "../../locales/en.json";
import ru from "../../locales/ru.json";
import { gameResult, patchGameHudFromSlice, type GameHudPatchSlice } from "./patchHud";

const slice: GameHudPatchSlice = {
  currentPlayer: null,
  playerId: "me",
  players: [],
  finished: true,
  missedTurns: 0,
  maxMissedTurns: 3,
  watching: false,
};

afterEach(() => vi.unstubAllGlobals());

it("treats the winner field as the loser", () => {
  expect(gameResult("me", "me")).toBe("lost");
  expect(gameResult("other", "me")).toBe("won");
  for (const nobody of ["", null]) expect(gameResult(nobody, "me")).toBe("draw");
});

it("lets the player give up until the end", () => {
  const button = { disabled: false };
  vi.stubGlobal("document", { getElementById: () => null, querySelector: () => button });
  patchGameHudFromSlice({ ...slice, finished: true });
  expect(button.disabled).toBe(true);
  patchGameHudFromSlice({ ...slice, finished: false });
  expect(button.disabled).toBe(false);
});

it("both languages have the same texts", () => {
  expect(Object.keys(ru).sort()).toEqual(Object.keys(en).sort());
});
