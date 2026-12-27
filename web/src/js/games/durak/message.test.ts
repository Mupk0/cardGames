import { describe, expect, it } from "vitest";
import { countDiscarded } from "./message";

describe("countDiscarded", () => {
  it("counts the cards that are nowhere else", () => {
    const players = [{ hand_size: 5 }, { hand_size: 4 }];
    expect(countDiscarded([{ hand_size: 6 }, { hand_size: 6 }], {}, 24)).toBe(0);
    expect(countDiscarded(players, { "7H": "8H", "7C": "" }, 14)).toBe(10);
  });
});
