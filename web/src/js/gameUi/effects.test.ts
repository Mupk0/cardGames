import { expect, it } from "vitest";
import { countAt } from "./effects";

it("counts from the old number to the new one", () => {
  expect(countAt(1500, 1524, -5)).toBe(1500); // the first frame may be a little older than the start
  expect(countAt(1500, 1524, 0)).toBe(1500);
  const middle = countAt(1500, 1524, 300);
  expect(middle).toBeGreaterThan(1500);
  expect(middle).toBeLessThan(1524);
  expect(countAt(1500, 1524, 900)).toBe(1524);
  expect(countAt(1500, 1524, 5000)).toBe(1524);
});
