import { afterEach, describe, expect, it, vi } from "vitest";
import { emptyGameState, type GameStateShape } from "../../state";
import { durakMotion } from "./motion";

const game = (gameId: string, attackerId: string, defenderId: string): GameStateShape => {
  const empty = emptyGameState();
  return { ...empty, gameId, durak: { ...empty.durak, attackerId, defenderId } };
};
const card = (beats: boolean) => ({ matches: () => beats }) as unknown as HTMLElement;

afterEach(() => vi.unstubAllGlobals());

describe("durakMotion", () => {
  it("gives the cards of a move to the roles before it", () => {
    durakMotion(game("g1", "a", "b"));
    const swapped = durakMotion(game("g1", "b", "a")); // the last defence has ended the round
    expect([swapped.playedBy(card(false)), swapped.playedBy(card(true)), swapped.selectorId, swapped.takerId]).toEqual(["a", "b", "a", "b"]);
    expect(durakMotion(game("g1", "b", "a"))).toMatchObject({ selectorId: "b", takerId: "a" });
  });

  it("does not take the roles from another game", () => {
    durakMotion(game("g1", "a", "b"));
    expect(durakMotion(game("g2", "b", "a"))).toMatchObject({ selectorId: "b", takerId: "a" });
  });

  it("the cards go out of the game only if all of them are beaten", () => {
    const table = (pairCards: number, beating: number) => {
      vi.stubGlobal("document", {
        querySelectorAll: (selector: string) =>
          Array(selector.endsWith(".table-card-pair .card") ? pairCards : selector.endsWith(".defend-card-overlay") ? beating : 0).fill({}),
      });
      return durakMotion(game("g1", "a", "b")).findCards().discarding;
    };
    expect(table(4, 2)).toBe(true);
    expect(table(3, 1)).toBe(false);
  });
});
