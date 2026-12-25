import { describe, expect, it } from "vitest";
import { describeResult, ratingText, resultReason } from "./gameResult";

const players = (mine: number, theirs: number) => [
  { id: "me", username: "me", hand_size: mine },
  { id: "bob", username: "Bob", hand_size: theirs },
];

describe("game result", () => {
  it.each([
    ["the opponent is left with cards", "bob", players(0, 3), "won", false, "Bob is left with the cards"],
    ["the opponent gave up", "bob", players(4, 3), "won", true, "Bob gave up or missed"],
    ["the player is left with cards", "me", players(2, 0), "lost", false, "You are left with the cards"],
    ["the player gave up", "me", players(2, 5), "lost", true, "You gave up or missed"],
    ["both ran out of cards", "", players(0, 0), "draw", false, "Nobody has any cards"],
    ["both left", "", players(5, 5), "draw", true, "Both players missed"],
  ])("%s", (_name, winner, list, outcome, early, reason) => {
    const result = describeResult({ winner, players: list }, "me");
    expect(result).toMatchObject({ outcome, early });
    expect(resultReason(result)).toContain(reason);
  });

  it("shows the change of the rating", () => {
    expect(ratingText(1500, null)).toBe("");
    expect(ratingText(null, 1500)).toBe("Rating: 1500");
    expect(ratingText(1500, 1524)).toBe("Rating: 1524 (+24)");
    expect(ratingText(1500, 1476)).toBe("Rating: 1476 (−24)");
    expect(ratingText(1500, 1500)).toBe("Rating: 1500 (no change)");
  });
});
