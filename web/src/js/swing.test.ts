import { expect, it } from "vitest";
import { type Swing, swingStep } from "./swing";

const after = (swing: Swing, velocity: number, frames: number): Swing =>
  Array.from({ length: frames }).reduce<Swing>((last) => swingStep(last, velocity, 16), swing);

it("leans the way the card is carried, and comes to rest", () => {
  const carried = after({ angle: 0, speed: 0 }, 1, 20);
  expect(carried.angle).toBeGreaterThan(3);
  expect(Math.abs(after(carried, 0, 120).angle)).toBeLessThan(0.1);
});

it("does not turn over, however fast the hand is", () => {
  let swing: Swing = { angle: 0, speed: 0 };
  for (let i = 0; i < 100; i++) {
    swing = swingStep(swing, i % 20 < 10 ? 50 : -50, 500);
    expect(Math.abs(swing.angle)).toBeLessThan(45);
  }
});
