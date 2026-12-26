import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { initAccessibility, speak, toggleFourColors, toggleSpeech } from "./accessibility";

describe("accessibility settings", () => {
  let saved: Record<string, string>;
  let spoken: string[];
  const toggled = vi.fn();
  const cancel = vi.fn();

  beforeEach(() => {
    saved = {};
    spoken = [];
    vi.clearAllMocks();
    const speechSynthesis = { speak: (u: { text: string }) => spoken.push(u.text), cancel };
    vi.stubGlobal("speechSynthesis", speechSynthesis);
    vi.stubGlobal("window", { speechSynthesis });
    vi.stubGlobal("SpeechSynthesisUtterance", class { constructor(public text: string) {} });
    vi.stubGlobal("localStorage", {
      getItem: (key: string) => saved[key] ?? null,
      setItem: (key: string, value: string) => (saved[key] = value),
    });
    vi.stubGlobal("document", {
      getElementById: () => null,
      addEventListener: () => {},
      documentElement: { classList: { toggle: toggled } },
    });
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("reads nothing aloud until the player asks for it", () => {
    speak("before");
    toggleSpeech();
    speak("after");
    toggleSpeech();
    speak("off again");
    expect(spoken).toEqual(["Moves will be read aloud", "after"]);
    expect(cancel).toHaveBeenCalledTimes(1);
  });

  it("does without speech in a browser that has none", () => {
    vi.stubGlobal("window", {});
    toggleSpeech();
    expect(() => speak("text")).not.toThrow();
    expect(spoken).toEqual([]);
  });

  it("remembers the colours of the suits", () => {
    initAccessibility();
    expect(toggled).toHaveBeenLastCalledWith("four-colors", false);
    toggleFourColors();
    initAccessibility();
    expect(toggled).toHaveBeenLastCalledWith("four-colors", true);
  });
});
