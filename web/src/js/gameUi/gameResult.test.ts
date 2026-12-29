import { describe, expect, it } from "vitest";
import { describeResult, ratingText, resultReason } from "./gameResult";

const players = [
  { id: "me", username: "me" },
  { id: "bob", username: "Bob" },
];

describe("game result", () => {
  it.each([
    ["bob", "cards", "won", "Bob is left with the cards."],
    ["bob", "give_up", "won", "Bob gave up."],
    ["bob", "missed_turns", "won", "Bob missed 3 turns in a row."],
    ["me", "cards", "lost", "You are left with the cards."],
    ["me", "give_up", "lost", "You gave up."],
    ["me", "missed_turns", "lost", "You missed 3 turns in a row."],
    ["", "cards", "draw", "Nobody has cards left."],
    ["", "missed_turns", "draw", "Both missed 3 turns in a row."],
    ["bob", undefined, "won", ""],
    ["bob", "something_new", "won", ""],
  ])("loser %j, reason %s", (winner, finish_reason, outcome, text) => {
    const result = describeResult({ winner, finish_reason, players }, "me");
    expect(result.outcome).toBe(outcome);
    expect(resultReason(result)).toBe(text);
  });

  it("says that the game ended without the player", () => {
    const result = { ...describeResult({ winner: "me", finish_reason: "missed_turns", players }, "me"), whileAway: true };
    expect(resultReason(result)).toBe("Your last game ended while you were away. You missed 3 turns in a row.");
    expect(resultReason({ ...result, reason: "" })).toBe("Your last game ended while you were away.");
  });

  it("knows the new rating of the opponent, if it is not the bot", () => {
    const rated = [{ id: "me", rating: 1524 }, { id: "bob", rating: 1476 }];
    expect(describeResult({ winner: "bob", players: rated }, "me").opponentRating).toBe(1476);
    expect(describeResult({ winner: "bob", players }, "me").opponentRating).toBeNull();
  });

  it("shows the change of the rating", () => {
    expect(ratingText(1500, null)).toBe("");
    expect(ratingText(null, 1500)).toBe("Rating: 1500");
    expect(ratingText(1500, 1524)).toBe("Rating: 1524 (+24)");
    expect(ratingText(1500, 1476)).toBe("Rating: 1476 (−24)");
    expect(ratingText(1500, 1500)).toBe("Rating: 1500 (no change)");
  });
});
