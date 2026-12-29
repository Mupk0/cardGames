import { describe, expect, it } from "vitest";
import { applyDurakState, countDiscarded } from "./message";
import { emptyDurakState } from "./state";

describe("countDiscarded", () => {
  it("counts the cards that are nowhere else", () => {
    const players = [{ hand_size: 5 }, { hand_size: 4 }];
    expect(countDiscarded([{ hand_size: 6 }, { hand_size: 6 }], {}, 24)).toBe(0);
    expect(countDiscarded(players, { "7H": "8H", "7C": "" }, 14)).toBe(10);
  });
});

describe("the order of the cards on the table", () => {
  it("is the one in which they were put there", () => {
    const attack = applyDurakState(emptyDurakState(), {
      phase: "defend", table_cards: { "10H": "", "6S": "7S", "6D": "" }, table_order: ["6S", "6D", "10H"],
    });
    expect(Object.entries(attack.tableCards)).toEqual([["6S", "7S"], ["6D", ""], ["10H", ""]]);

    // The same for the beaten cards that are shown after the end of the round
    const beaten = applyDurakState(attack, {
      phase: "attack", table_cards: {}, last_table: { "10H": "JH", "6D": "7D", "6S": "7S" }, table_order: ["6S", "6D", "10H"],
    });
    expect(Object.keys(beaten.beatenCardsSnapshot!)).toEqual(["6S", "6D", "10H"]);
  });
  it("loses no card that the order does not have", () => {
    const { tableCards } = applyDurakState(emptyDurakState(), { table_cards: { "6S": "", "6D": "" }, table_order: ["6D", "KH"] });
    expect(Object.keys(tableCards)).toEqual(["6D", "6S"]);
  });
});
