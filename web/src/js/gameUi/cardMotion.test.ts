import { describe, expect, it } from "vitest";
import { type CardsOnScreen, planMotion } from "./cardMotion";

const screen = (over: Partial<CardsOnScreen>): CardsOnScreen => ({ hand: [], table: [], selected: [], discarding: false, ...over });
const nothing = { drawn: [], returned: [], discarded: [], taken: [], played: [], mine: [] };

describe("planMotion", () => {
  it("beaten cards leave the game", () => {
    const before = screen({ hand: ["6S"], table: ["7H", "8H"], discarding: true });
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
    expect(planMotion(attack, screen({ hand: ["6S"], table: ["7H", "8H"], discarding: true }))).toEqual({ ...nothing, played: ["8H"] });
  });

  it("a card on a pile covers the others", () => {
    const pile = screen({ hand: ["6S"], table: ["7H", "8H"], covered: true });
    expect(planMotion(pile, screen({ hand: ["6S"], table: ["8H", "9H"] }))).toEqual({ ...nothing, played: ["9H"] });
  });

  it("I select a card, and beat one", () => {
    expect(planMotion(screen({ hand: ["6S", "8H"] }), screen({ hand: ["6S"], selected: ["8H"] }))).toEqual({ ...nothing, mine: ["8H"] });
    const attacked = screen({ hand: ["6S", "8H"], table: ["7H"] });
    expect(planMotion(attacked, screen({ hand: ["6S"], table: ["7H", "8H"] }))).toEqual({ ...nothing, mine: ["8H"] });
  });

  it("a selected card goes back to the hand, or moves to its place in the attack", () => {
    const before = screen({ hand: ["6S"], selected: ["7H"], discarding: true });
    expect(planMotion(before, screen({ hand: ["6S", "7H"] }))).toEqual({ ...nothing, returned: ["7H"] });
    expect(planMotion(before, screen({ hand: ["6S"], table: ["7H"] }))).toEqual({ ...nothing, mine: ["7H"] });
  });
});
