import { describe, expect, it } from "vitest";
import { type CardsOnScreen, planMotion } from "./cardMotion";

const screen = (over: Partial<CardsOnScreen>): CardsOnScreen => ({ hand: [], table: [], selected: [], allBeaten: false, ...over });
const nothing = { drawn: [], returned: [], discarded: [], taken: [], played: [] };

describe("planMotion", () => {
  it("beaten cards leave the game", () => {
    const before = screen({ hand: ["6S"], table: ["7H", "8H"], allBeaten: true });
    expect(planMotion(before, screen({ hand: ["6S"] }))).toEqual({ ...nothing, discarded: ["7H", "8H"] });
  });

  it("the opponent takes the cards while I draw", () => {
    const before = screen({ hand: ["6S"], table: ["7H", "8H", "7C"] });
    expect(planMotion(before, screen({ hand: ["6S", "KD"] }))).toEqual({ ...nothing, drawn: ["KD"], taken: ["7H", "8H", "7C"] });
  });

  it("I take the cards from the table", () => {
    const before = screen({ hand: ["6S"], table: ["7H", "8H", "7C"] });
    expect(planMotion(before, screen({ hand: ["6S", "7H", "8H", "7C"] }))).toEqual({ ...nothing, returned: ["7H", "8H", "7C"] });
  });

  it("the opponent attacks and beats", () => {
    const attack = screen({ hand: ["6S"], table: ["7H"] });
    expect(planMotion(screen({ hand: ["6S"] }), attack)).toEqual({ ...nothing, played: ["7H"] });
    expect(planMotion(attack, screen({ hand: ["6S"], table: ["7H", "8H"], allBeaten: true }))).toEqual({ ...nothing, played: ["8H"] });
  });

  it("my own card is already where I put it", () => {
    expect(planMotion(screen({ hand: ["6S", "8H"], table: ["7H"] }), screen({ hand: ["6S"], table: ["7H", "8H"] }))).toEqual(nothing);
  });

  it("a selected card goes back to the hand, or stays on the table as an attack", () => {
    const before = screen({ hand: ["6S"], selected: ["7H"], allBeaten: true });
    expect(planMotion(before, screen({ hand: ["6S", "7H"] }))).toEqual({ ...nothing, returned: ["7H"] });
    expect(planMotion(before, screen({ hand: ["6S"], table: ["7H"] }))).toEqual(nothing);
  });
});
