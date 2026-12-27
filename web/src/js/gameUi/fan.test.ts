import { describe, expect, it } from "vitest";
import { fanShape } from "./fan";

describe("fanShape", () => {
  it("is symmetrical", () => {
    expect(fanShape(4).d).toEqual([-1.5, -0.5, 0.5, 1.5]);
    expect(fanShape(1)).toEqual({ d: [0], tilt: 0, drop: 0 });
  });

  it("stays within the space reserved for it", () => {
    for (let n = 2; n <= 12; n++) {
      const { d, tilt, drop } = fanShape(n);
      expect(d[n - 1] * tilt).toBeLessThanOrEqual(12.001);
      expect(d[n - 1] ** 2 * drop).toBeLessThanOrEqual(14.001);
    }
  });

  it("is straight for a long hand", () => {
    expect(fanShape(20)).toMatchObject({ tilt: 0, drop: 0 });
  });
});
