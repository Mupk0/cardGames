import { describe, expect, it } from "vitest";
import { listUndefendedAttackCards } from "./game";

describe("listUndefendedAttackCards", () => {
  it("returns attacks with empty defend slot", () => {
    expect(listUndefendedAttackCards({ "7H": "", "8S": "9S" })).toEqual(["7H"]);
  });

  it("returns all when none defended", () => {
    expect(listUndefendedAttackCards({ a: "", b: "" }).sort()).toEqual(["a", "b"]);
  });

  it("returns empty for null/undefined", () => {
    expect(listUndefendedAttackCards(null)).toEqual([]);
    expect(listUndefendedAttackCards(undefined)).toEqual([]);
  });
});
