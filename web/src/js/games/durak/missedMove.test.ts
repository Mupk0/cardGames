import { expect, it } from "vitest";
import en from "../../../locales/en.json";
import { missedMoveText } from "./missedMove";

it("names what was done for the player", () => {
  expect(missedMoveText({ action: "attack", cards: ["7D", "7S"] }).replaceAll("\uFE0E", "")).toContain("7♦, 7♠");
  expect(missedMoveText({ action: "defend", cards: ["8D"] }).replaceAll("\uFE0E", "")).toBe("Time is up: beaten with 8♦");
  expect(missedMoveText({ action: "pickup" })).toBe(en["game.missed.pickup"]);
  expect(missedMoveText({ action: "end_round" })).toBe(en["game.missed.endRound"]);
  expect(missedMoveText({ action: "something new" })).toBe(en["game.missed.other"]);
});
