import { describe, expect, it } from "vitest";
import { cardLabel, nextCardIndex } from "./cardKeyboard";

describe("cards from the keyboard", () => {
  it("moves between cards and wraps around", () => {
    expect(nextCardIndex("ArrowRight", 0, 3)).toBe(1);
    expect(nextCardIndex("ArrowRight", 2, 3)).toBe(0);
    expect(nextCardIndex("ArrowLeft", 0, 3)).toBe(2);
    expect(nextCardIndex("Home", 2, 3)).toBe(0);
    expect(nextCardIndex("End", 0, 3)).toBe(2);
    expect(nextCardIndex("Tab", 0, 3)).toBeNull();
    expect(nextCardIndex("ArrowRight", 0, 0)).toBeNull();
  });

  it("names cards for screen readers", () => {
    expect(cardLabel("10H", "S")).toBe("10 of hearts");
    expect(cardLabel("AS", "S")).toBe("ace of spades, trump");
  });
});
