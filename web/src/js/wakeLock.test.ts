import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

describe("the screen during a game", () => {
  let page: { hidden: boolean; addEventListener: (type: string, fn: () => void) => void };
  let look: () => void;
  let locks: { release: ReturnType<typeof vi.fn>; lose: () => void }[];
  const ask = vi.fn();
  let screen: typeof import("./wakeLock");
  const settle = () => new Promise((resolve) => setTimeout(resolve));

  beforeEach(async () => {
    locks = [];
    page = { hidden: false, addEventListener: (_type, fn) => (look = fn) };
    ask.mockReset().mockImplementation(async () => {
      let lose = () => {};
      const lock = { release: vi.fn(async () => lose()), addEventListener: (_: string, fn: () => void) => (lose = fn), lose: () => lose() };
      locks.push(lock);
      return lock;
    });
    vi.stubGlobal("document", page);
    vi.stubGlobal("navigator", { wakeLock: { request: ask } });
    vi.resetModules();
    screen = await import("./wakeLock");
    screen.initWakeLock();
  });
  afterEach(() => vi.unstubAllGlobals());

  it("stays on until the game ends", async () => {
    screen.keepScreenOn(true);
    screen.keepScreenOn(true);
    await settle();
    expect(ask).toHaveBeenCalledTimes(1);
    screen.keepScreenOn(false);
    expect(locks[0].release).toHaveBeenCalledTimes(1);
  });

  it("stays on again after the player has looked at another page", async () => {
    screen.keepScreenOn(true);
    await settle();
    page.hidden = true;
    locks[0].lose();
    look();
    await settle();
    expect(ask).toHaveBeenCalledTimes(1);
    page.hidden = false;
    look();
    await settle();
    expect(ask).toHaveBeenCalledTimes(2);
  });

  it("is released if the game ends before the browser has answered", async () => {
    screen.keepScreenOn(true);
    screen.keepScreenOn(false);
    await settle();
    expect(locks[0].release).toHaveBeenCalledTimes(1);
  });

  it("does not insist if the browser refuses", async () => {
    ask.mockRejectedValue(new DOMException("low battery", "NotAllowedError"));
    screen.keepScreenOn(true);
    await settle();
    screen.keepScreenOn(true);
    await settle();
    expect(ask).toHaveBeenCalledTimes(1);
  });
});
