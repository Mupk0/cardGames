import { beforeEach, describe, expect, it, vi } from "vitest";

const showWarning = vi.hoisted(() => vi.fn());
vi.mock("./notifications", () => ({ showWarning }));

import { notifyGameStarted, toggleGameNotice } from "./gameNotice";

describe("the notification about a new game", () => {
  const page = { hidden: true, getElementById: () => null };
  const saved = new Map<string, string>();
  let answer: NotificationPermission;
  let shown: string[];

  class FakeNotification {
    static permission: NotificationPermission;
    static requestPermission = async () => (FakeNotification.permission = answer);
    constructor(title: string) {
      shown.push(title);
    }
  }

  beforeEach(() => {
    shown = [];
    saved.clear();
    showWarning.mockClear();
    answer = "granted";
    FakeNotification.permission = "default";
    page.hidden = true;
    vi.stubGlobal("Notification", FakeNotification);
    vi.stubGlobal("document", page);
    vi.stubGlobal("navigator", {});
    vi.stubGlobal("localStorage", { getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => saved.set(k, v) });
  });

  it("comes only if the player has asked for it and does not see the page", async () => {
    await notifyGameStarted();
    expect(shown).toEqual([]);
    await toggleGameNotice();
    await notifyGameStarted();
    expect(shown).toHaveLength(1);
    page.hidden = false;
    await notifyGameStarted();
    page.hidden = true;
    await toggleGameNotice();
    await notifyGameStarted();
    expect(shown).toHaveLength(1);
  });

  it("explains why it cannot be turned on", async () => {
    answer = "denied";
    await toggleGameNotice();
    expect(showWarning).toHaveBeenCalledTimes(1);
    expect(saved.size).toBe(0);
  });

  it("is shown by the service worker if there is one", async () => {
    await toggleGameNotice();
    const showNotification = vi.fn();
    vi.stubGlobal("navigator", { serviceWorker: { getRegistration: async () => ({ active: {}, showNotification }) } });
    await notifyGameStarted();
    expect(showNotification).toHaveBeenCalledTimes(1);
    expect(shown).toEqual([]);
  });
});
