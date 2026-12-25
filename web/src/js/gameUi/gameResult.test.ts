import { describe, expect, it } from "vitest";
import { describeResult, ratingText, resultReason } from "./gameResult";

const players = [
  { id: "me", username: "me" },
  { id: "bob", username: "Bob" },
];

describe("game result", () => {
  it.each([
    ["bob", "cards", "won", "Bob is left with the cards and loses."],
    ["bob", "give_up", "won", "Your opponent Bob gave up."],
    ["bob", "missed_turns", "won", "Your opponent Bob missed three turns in a row."],
    ["me", "cards", "lost", "You are left with the cards."],
    ["me", "give_up", "lost", "You gave up."],
    ["me", "missed_turns", "lost", "You missed three turns in a row."],
    ["", "cards", "draw", "Nobody has any cards left."],
    ["", "missed_turns", "draw", "Both players missed three turns in a row."],
    ["bob", undefined, "won", ""],
    ["bob", "something_new", "won", ""],
  ])("loser %j, reason %s", (winner, finish_reason, outcome, text) => {
    const result = describeResult({ winner, finish_reason, players }, "me");
    expect(result.outcome).toBe(outcome);
    expect(resultReason(result)).toBe(text);
  });

  it("shows the change of the rating", () => {
    expect(ratingText(1500, null)).toBe("");
    expect(ratingText(null, 1500)).toBe("Rating: 1500");
    expect(ratingText(1500, 1524)).toBe("Rating: 1524 (+24)");
    expect(ratingText(1500, 1476)).toBe("Rating: 1476 (−24)");
    expect(ratingText(1500, 1500)).toBe("Rating: 1500 (no change)");
  });
});
