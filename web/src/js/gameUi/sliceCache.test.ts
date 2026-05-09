import { beforeEach, describe, expect, it } from "vitest";
import { invalidateSlice, resetSliceCache, shouldApplySlice } from "./sliceCache";

beforeEach(() => {
  resetSliceCache();
});

describe("shouldApplySlice", () => {
  it("returns true on first call for a key", () => {
    expect(shouldApplySlice("hud", { round: 1 })).toBe(true);
  });

  it("returns false when the slice is byte-equal to the previous one", () => {
    shouldApplySlice("hud", { round: 1, players: ["a", "b"] });
    expect(shouldApplySlice("hud", { round: 1, players: ["a", "b"] })).toBe(false);
  });

  it("returns true when any field changes", () => {
    shouldApplySlice("hud", { round: 1, current: "x" });
    expect(shouldApplySlice("hud", { round: 2, current: "x" })).toBe(true);
  });

  it("treats objects with reordered keys as equal", () => {
    shouldApplySlice("table", { a: 1, b: 2, c: { x: 1, y: 2 } });
    expect(
      shouldApplySlice("table", { c: { y: 2, x: 1 }, b: 2, a: 1 })
    ).toBe(false);
  });

  it("distinguishes array order changes (arrays are positional)", () => {
    shouldApplySlice("hand", { cards: ["AS", "KH"] });
    expect(shouldApplySlice("hand", { cards: ["KH", "AS"] })).toBe(true);
  });

  it("treats undefined and missing keys equivalently in objects", () => {
    shouldApplySlice("hud", { round: 1, winner: undefined });
    expect(shouldApplySlice("hud", { round: 1 })).toBe(false);
  });

  it("isolates cache entries by key", () => {
    shouldApplySlice("hud", { round: 1 });
    shouldApplySlice("hand", { round: 1 });
    expect(shouldApplySlice("hud", { round: 1 })).toBe(false);
    expect(shouldApplySlice("hand", { round: 2 })).toBe(true);
  });

  it("handles null values without crashing", () => {
    shouldApplySlice("hud", { winner: null });
    expect(shouldApplySlice("hud", { winner: null })).toBe(false);
    expect(shouldApplySlice("hud", { winner: "p1" })).toBe(true);
  });
});

describe("resetSliceCache", () => {
  it("forces a re-apply for every key", () => {
    shouldApplySlice("hud", { round: 1 });
    shouldApplySlice("hand", { cards: ["AS"] });
    resetSliceCache();
    expect(shouldApplySlice("hud", { round: 1 })).toBe(true);
    expect(shouldApplySlice("hand", { cards: ["AS"] })).toBe(true);
  });
});

describe("invalidateSlice", () => {
  it("only forgets the named key", () => {
    shouldApplySlice("hud", { round: 1 });
    shouldApplySlice("hand", { cards: ["AS"] });
    invalidateSlice("hud");
    expect(shouldApplySlice("hud", { round: 1 })).toBe(true);
    expect(shouldApplySlice("hand", { cards: ["AS"] })).toBe(false);
  });
});
