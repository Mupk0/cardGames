import { describe, expect, it } from "vitest";
import {
  canBeat,
  canBeatAnyAttackCard,
  CardValueOrder,
  formatCardValue,
  getSuitColor,
  getSuitSymbol,
  parseCard, sortCards,
} from "./cards";

describe("parseCard", () => {
  it("parses rank + single-letter suit", () => {
    expect(parseCard("AS")).toEqual({ value: "A", suit: "S" });
    expect(parseCard("KH")).toEqual({ value: "K", suit: "H" });
  });

  it("parses two-digit rank (10)", () => {
    expect(parseCard("10D")).toEqual({ value: "10", suit: "D" });
  });
});

describe("getSuitSymbol / getSuitColor", () => {
  it("maps suits to symbols", () => {
    expect(getSuitSymbol("H")).toBe("♥");
    expect(getSuitSymbol("D")).toBe("♦");
    expect(getSuitSymbol("C")).toBe("♣");
    expect(getSuitSymbol("S")).toBe("♠");
  });

  it("returns raw string for unknown suit", () => {
    expect(getSuitSymbol("X")).toBe("X");
  });

  it("classifies red vs black", () => {
    expect(getSuitColor("H")).toBe("red");
    expect(getSuitColor("D")).toBe("red");
    expect(getSuitColor("S")).toBe("black");
    expect(getSuitColor("C")).toBe("black");
  });
});

describe("formatCardValue", () => {
  it("uses the letters of the chosen language", () => {
    expect(formatCardValue("A")).toBe("A");
    expect(formatCardValue("J")).toBe("J");
    expect(formatCardValue("Q")).toBe("Q");
    expect(formatCardValue("K")).toBe("K");
  });

  it("passes through numeric ranks", () => {
    expect(formatCardValue("7")).toBe("7");
    expect(formatCardValue("10")).toBe("10");
  });
});

describe("CardValueOrder", () => {
  it("includes ranks used by canBeat", () => {
    expect(CardValueOrder["6"]).toBe(6);
    expect(CardValueOrder["10"]).toBe(10);
    expect(CardValueOrder["A"]).toBe(14);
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

describe("sortCards", () => {
  it("sorts by suit and rank, the trumps last", () => {
    const hand = ["10H", "2C", "AS", "9H", "JC", "KD", "3S"];
    expect(sortCards(hand, "C")).toEqual(["3S", "AS", "9H", "10H", "KD", "2C", "JC"]);
    expect(sortCards(hand, null)).toEqual(["3S", "AS", "9H", "10H", "2C", "JC", "KD"]);
    expect(hand[0]).toBe("10H");
  });
});
