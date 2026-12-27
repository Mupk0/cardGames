import { describe, expect, it } from "vitest";
import {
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
  it("orders the ranks", () => {
    expect(CardValueOrder["6"]).toBe(6);
    expect(CardValueOrder["10"]).toBe(10);
    expect(CardValueOrder["A"]).toBe(14);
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
