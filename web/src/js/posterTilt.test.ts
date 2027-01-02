import { expect, it } from "vitest";
import { tiltAt } from "./posterTilt";

it("leans a poster towards the mouse, and not too far", () => {
  expect(tiltAt(0.5, 0.5)).toEqual({ x: 0, y: 0 });
  expect(tiltAt(1, 0)).toEqual({ x: 4, y: 4 });
  expect(tiltAt(-3, 0.5)).toEqual({ x: 0, y: -4 });
});
