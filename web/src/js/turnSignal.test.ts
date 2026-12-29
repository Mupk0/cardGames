import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const YOUR_TURN = /Your turn/;

describe("turn signal", () => {
  let page: { title: string; hidden: boolean };
  let listeners: Record<string, () => void>;
  let notes: number;
  let saved: Record<string, string>;
  let signal: typeof import("./turnSignal");
  let sound: typeof import("./sound");

  beforeEach(async () => {
    listeners = {};
    notes = 0;
    saved = {};
    vi.resetModules();
    page = Object.assign({ title: "", hidden: false }, {
      getElementById: () => null,
      addEventListener: (type: string, fn: () => void) => (listeners[type] = fn),
    });
    vi.stubGlobal("document", page);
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
    sound = await import("./sound");
    const { setGame, setState } = await import("./state");
    setState({ playerId: "me" });
    setGame({ gameId: "g1", finished: false });
    turn = (id) => {
      setGame({ currentPlayer: id });
      signal.updateTurnSignal();
    };
    sound.initSound();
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
    saved.cardsgo_turn_sound = "on";
    turn("me");
    expect(notes).toBe(0);
    listeners.pointerdown();
    turn("other");
    turn("me");
    turn("me");
    expect(notes).toBe(2);
  });

  it("tells about a new game in the title until the player looks at the page", () => {
    page.hidden = true;
    signal.signalNewGame(true);
    turn("other");
    expect(document.title).toMatch(/started/);
    turn("me");
    expect(document.title).toMatch(YOUR_TURN);
    turn("other");
    page.hidden = false;
    listeners.visibilitychange();
    expect(document.title).not.toMatch(/started/);
  });

  it("sounds when an awaited game starts, once even if the player moves first", () => {
    saved.cardsgo_turn_sound = "on";
    listeners.pointerdown();
    signal.signalNewGame(false); // the player has started it and looks at it
    expect(notes).toBe(0);
    signal.signalNewGame(true);
    turn("me");
    expect(notes).toBe(3);
  });

  it("is silent until the player turns the sound on, and the choice is remembered", () => {
    listeners.pointerdown();
    turn("me");
    expect(notes).toBe(0);
    sound.toggleTurnSound();
    expect(notes).toBe(2); // a sample
    expect(saved).toEqual({ cardsgo_turn_sound: "on" });
    sound.toggleTurnSound();
    turn("other");
    turn("me");
    expect(notes).toBe(2);
    expect(saved).toEqual({ cardsgo_turn_sound: "off" });
  });
});
