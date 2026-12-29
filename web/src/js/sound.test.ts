import { afterEach, describe, expect, it, vi } from "vitest";
import { playMove, soundsOf, toggleVibration } from "./sound";

const plan = { drawn: [], returned: [], discarded: [], taken: [], played: [], mine: [] };

describe("the sounds of a move", () => {
  it("cards slide from the deck and off the table, and are put on it", () => {
    expect(soundsOf({ ...plan, drawn: ["6S"], discarded: ["7S", "8S"] }, [])).toEqual({ slides: 3, puts: 0, minePut: false });
    expect(soundsOf({ ...plan, played: ["6S"] }, [])).toEqual({ slides: 0, puts: 1, minePut: false });
  });

  it("a selected card is put on the table only once", () => {
    expect(soundsOf({ ...plan, mine: ["6S"] }, [])).toEqual({ slides: 0, puts: 1, minePut: true });
    expect(soundsOf({ ...plan, mine: ["6S"] }, ["6S"])).toEqual({ slides: 0, puts: 0, minePut: false });
  });
});

describe("vibration", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("is felt only on a phone, after the player has turned it on", () => {
    const saved: Record<string, string> = {};
    const vibrate = vi.fn();
    let phone = true;
    vi.stubGlobal("localStorage", { getItem: (k: string) => saved[k] ?? null, setItem: (k: string, v: string) => (saved[k] = v) });
    vi.stubGlobal("document", { getElementById: () => null });
    vi.stubGlobal("navigator", { vibrate });
    vi.stubGlobal("matchMedia", () => ({ matches: phone }));
    const put = () => playMove({ ...plan, mine: ["6S"] }, [], 0, 0);
    put();
    expect(vibrate).not.toHaveBeenCalled();
    toggleVibration(); // a sample
    put();
    expect(vibrate).toHaveBeenCalledTimes(2);
    phone = false;
    put();
    expect(vibrate).toHaveBeenCalledTimes(2);
  });
});
