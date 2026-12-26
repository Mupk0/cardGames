import { describe, expect, it } from "vitest";
import en from "../../locales/en.json";
import { missedMoveText, missedTurnsText } from "./missedTurns";

describe("missed turns", () => {
  it("warns more strongly before the last one", () => {
    expect(missedTurnsText(0, 3)).toBe("");
    expect(missedTurnsText(1, 3)).toContain("1 of 3");
    expect(missedTurnsText(2, 3)).toBe(en["game.missed.last"]);
    expect(missedTurnsText(1, 0)).toBe(""); // a server that does not send the limit
  });

  it("names what was done for the player", () => {
    expect(missedMoveText({ action: "attack", cards: ["7D", "7S"] }).replaceAll("\uFE0E", "")).toContain("7♦, 7♠");
    expect(missedMoveText({ action: "pickup" })).toBe(en["game.missed.pickup"]);
    expect(missedMoveText({ action: "end_round" })).toBe(en["game.missed.endRound"]);
    expect(missedMoveText({ action: "something new" })).toBe(en["game.missed.other"]);
  });
});
