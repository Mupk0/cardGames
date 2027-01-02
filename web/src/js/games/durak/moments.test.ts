import { expect, it } from "vitest";
import { newTrumpBeats } from "./moments";

it("notices a trump on a card of another suit, once", () => {
  expect(newTrumpBeats({ "10H": "" }, { "10H": "6S" }, "S")).toEqual(["6S"]);
  expect(newTrumpBeats({}, { "10H": "6S", "10D": "" }, "S")).toEqual(["6S"]);
  expect(newTrumpBeats({ "10H": "6S" }, { "10H": "6S" }, "S")).toEqual([]);
});

it("is silent about the other cards", () => {
  expect(newTrumpBeats({ "10H": "" }, { "10H": "JH" }, "S")).toEqual([]);
  expect(newTrumpBeats({ "6S": "" }, { "6S": "7S" }, "S")).toEqual([]); // a trump beaten by a trump
  expect(newTrumpBeats({ "10H": "6S" }, {}, "S")).toEqual([]);
});
