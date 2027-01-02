import { expect, it } from "vitest";
import { isBestHand } from "./moments";

it("marks 21 points and two aces only", () => {
  expect(isBestHand(["10H", "AS"], 21)).toBe(true);
  expect(isBestHand(["AH", "AS"], 22)).toBe(true);
  expect(isBestHand(["10H", "QS", "9D"], 22)).toBe(false);
  expect(isBestHand(["10H", "KS"], 14)).toBe(false);
});
