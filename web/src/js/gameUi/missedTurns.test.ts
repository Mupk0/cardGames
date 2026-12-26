import { describe, expect, it } from "vitest";
import en from "../../locales/en.json";
import { missedTurnsText } from "./missedTurns";

describe("missed turns", () => {
  it("warns more strongly before the last one", () => {
    expect(missedTurnsText(0, 3)).toBe("");
    expect(missedTurnsText(1, 3)).toContain("1 of 3");
    expect(missedTurnsText(2, 3)).toBe(en["game.missed.last"]);
    expect(missedTurnsText(1, 0)).toBe(""); // a server that does not send the limit
  });
});
