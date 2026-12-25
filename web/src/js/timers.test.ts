import { describe, expect, it } from "vitest";
import { patchTurnTimeDisplayFromSlice, type TurnTimeDisplaySlice } from "./timers";

function show(over: Partial<TurnTimeDisplaySlice>): { text: string; classes: string[]; hidden: boolean } {
  const fake = () => {
    const classes = new Set<string>();
    return {
      textContent: "",
      classes,
      classList: {
        add: (c: string) => void classes.add(c),
        remove: (...cs: string[]) => cs.forEach((c) => classes.delete(c)),
      },
    };
  };
  const container = fake();
  const el = { ...fake(), closest: () => container };
  patchTurnTimeDisplayFromSlice(
    {
      finished: false, currentPlayer: "me", playerId: "me", lastTurnElapsedTimeUpdate: null,
      lastTurnElapsedTime: 0, turnElapsedTime: 0, turnTimeout: 30, ...over,
    },
    el as unknown as HTMLElement
  );
  return { text: el.textContent, classes: [...el.classes], hidden: container.classes.has("hidden") };
}

describe("turn countdown", () => {
  it("uses the time limit of the server", () => {
    expect(show({ turnTimeout: 45, turnElapsedTime: 5 }).text).toBe("40s");
    expect(show({ turnTimeout: 120, turnElapsedTime: 30 }).text).toBe("1:30");
  });

  it("is shown for the opponent too, but does not hurry the player", () => {
    const opponent = show({ currentPlayer: "other", turnElapsedTime: 27 });
    expect(opponent).toEqual({ text: "3s", classes: ["turn-time-display--normal"], hidden: false });
    expect(show({ turnElapsedTime: 27 }).classes).toEqual(["turn-time-display--critical"]);
  });

  it("is hidden when nobody has a turn", () => {
    expect(show({ currentPlayer: "" }).hidden).toBe(true);
    expect(show({ finished: true }).hidden).toBe(true);
  });
});
