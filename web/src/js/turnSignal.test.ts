import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const YOUR_TURN = /Your turn/;

describe("turn signal", () => {
  let listeners: Record<string, () => void>;
  let notes: number;
  let saved: Record<string, string>;
  let signal: typeof import("./turnSignal");

  beforeEach(async () => {
    listeners = {};
    notes = 0;
    saved = {};
    vi.resetModules();
    vi.stubGlobal("document", {
      title: "",
      getElementById: () => null,
      addEventListener: (type: string, fn: () => void) => (listeners[type] = fn),
    });
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => saved[key] ?? null,
      setItem: (key: string, value: string) => (saved[key] = value),
    });
    vi.stubGlobal(
      "AudioContext",
      class {
        state = "running";
        currentTime = 0;
        createGain = () => ({
          gain: { setValueAtTime() {}, exponentialRampToValueAtTime() {} },
          connect: (next: unknown) => next,
        });
        createOscillator = () => ({
          frequency: {},
          connect: (next: unknown) => next,
          start: () => notes++,
          stop() {},
        });
      }
    );
    signal = await import("./turnSignal");
    const { state } = await import("./state");
    Object.assign(state, { playerId: "me" });
    Object.assign(state.gameState, { gameId: "g1", finished: false });
    turn = (id) => {
      state.gameState.currentPlayer = id;
      signal.updateTurnSignal();
    };
    signal.initTurnSignal();
  });
  let turn: (id: string | null) => void;

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("changes the title only while it is the player's turn", () => {
    turn("other");
    expect(document.title).not.toMatch(YOUR_TURN);
    turn("me");
    expect(document.title).toMatch(YOUR_TURN);
    turn("");
    expect(document.title).not.toMatch(YOUR_TURN);
  });

  it("sounds once per turn, and only after the page has been touched", () => {
    turn("me");
    expect(notes).toBe(0);
    listeners.pointerdown();
    turn("other");
    turn("me");
    turn("me");
    expect(notes).toBe(2);
  });

  it("can be silenced, and the choice is remembered", () => {
    listeners.pointerdown();
    signal.toggleTurnSound();
    turn("me");
    expect(notes).toBe(0);
    expect(saved).toEqual({ cardsgo_turn_sound: "off" });
    signal.toggleTurnSound();
    expect(notes).toBe(2); // a sample
  });
});
