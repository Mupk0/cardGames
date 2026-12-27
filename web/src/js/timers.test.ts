import { describe, expect, it } from "vitest";
import { patchTurnTimeDisplayFromSlice, setAvatarPlayer, type TurnTimeDisplaySlice } from "./timers";

function avatar(id: string, name: string) {
  const classes = new Set<string>();
  const el = {
    textContent: "",
    dataset: {} as DOMStringMap,
    classes,
    left: "",
    style: { setProperty: (_: string, value: string) => void (el.left = value) },
    setAttribute() {},
    classList: { toggle: (c: string, on: boolean) => void (on ? classes.add(c) : classes.delete(c)) },
  };
  setAvatarPlayer(el as unknown as HTMLElement, id, name);
  return el;
}

function show(over: Partial<TurnTimeDisplaySlice>) {
  const [mine, other] = [avatar("me", "мария"), avatar("other", "bob")];
  patchTurnTimeDisplayFromSlice(
    {
      finished: false, currentPlayer: "me", playerId: "me", lastTurnElapsedTimeUpdate: null,
      lastTurnElapsedTime: 0, turnElapsedTime: 0, turnTimeout: 30, ...over,
    },
    [mine, other] as unknown as HTMLElement[]
  );
  return { mine, other };
}

describe("turn countdown", () => {
  it("is on the avatar of the current player", () => {
    const { mine, other } = show({ turnElapsedTime: 15 });
    expect([mine.textContent, mine.left, other.textContent, other.left]).toEqual(["15", "0.5", "BO", "0"]);
    expect(show({ currentPlayer: "other" }).mine.textContent).toBe("МА");
  });

  it("uses the time limit of the server", () => {
    expect(show({ turnTimeout: 45, turnElapsedTime: 5 }).mine.textContent).toBe("40");
    expect(show({ turnTimeout: 120, turnElapsedTime: 30 }).mine.textContent).toBe("1:30");
  });

  it("hurries only the player", () => {
    expect([...show({ turnElapsedTime: 27 }).mine.classes]).toContain("player-avatar--critical");
    expect([...show({ turnElapsedTime: 22 }).mine.classes]).toContain("player-avatar--warn");
    expect([...show({ currentPlayer: "other", turnElapsedTime: 27 }).other.classes]).toEqual(["player-avatar--active"]);
  });

  it("is hidden when nobody has a turn", () => {
    for (const over of [{ currentPlayer: "" }, { finished: true }]) {
      const { mine, other } = show(over);
      expect([mine.textContent, other.textContent]).toEqual(["МА", "BO"]);
    }
  });
});
