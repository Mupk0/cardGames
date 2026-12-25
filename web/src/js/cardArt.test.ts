import { expect, it } from "vitest";
import { cardArt, suitIcon } from "./cardArt";
import { CardValueOrder } from "./cards";

it("draws the jack, the queen, the king and the ace, each in its own way", () => {
  const drawn = Object.keys(CardValueOrder).filter((value) => cardArt(value, "S") !== "");
  expect(drawn).toEqual(["J", "Q", "K", "A"]);
  expect(new Set(drawn.map((value) => cardArt(value, "S"))).size).toBe(4);
  expect(cardArt("A", "H")).not.toBe(cardArt("A", "S"));
});

it("draws nothing for a card it does not know", () => {
  expect(cardArt("K", "X")).toBe("");
  expect(cardArt("", "")).toBe("");
});

it("draws the four suits", () => {
  expect(new Set(["S", "H", "D", "C"].map(suitIcon)).size).toBe(4);
  expect(suitIcon("X")).toBe("");
});
