import { expect, it } from "vitest";
import { pileMoments } from "./moments";

const before = { gameId: "g", top: "R5a", color: "R" };

it("spreads the colour of a black card, and shakes the table for +4", () => {
  expect(pileMoments(before, { gameId: "g", top: "Wa", color: "B" })).toEqual({ flood: true, shake: false });
  expect(pileMoments(before, { gameId: "g", top: "Fb", color: "G" })).toEqual({ flood: true, shake: true });
  expect(pileMoments(before, { gameId: null, top: "Fb", color: "G" })).toEqual({ flood: true, shake: true }); // the last card of the game
});

it("is silent about other cards, and about a pile that was there before", () => {
  const nothing = { flood: false, shake: false };
  expect(pileMoments(before, { gameId: "g", top: "B5a", color: "B" })).toEqual(nothing);
  expect(pileMoments({ gameId: "g", top: "Fb", color: "G" }, { gameId: "g", top: "Fb", color: "G" })).toEqual(nothing);
  expect(pileMoments({ gameId: null, top: "", color: "" }, { gameId: "g", top: "Fb", color: "G" })).toEqual(nothing); // after a reload
  expect(pileMoments(before, { gameId: "other", top: "Fb", color: "G" })).toEqual(nothing);
});
