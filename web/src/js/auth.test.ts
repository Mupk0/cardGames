import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { refreshSession } from "./auth";
import { session, state, stateManager } from "./state";

const answer = (status: number, data?: object) => new Response(JSON.stringify({ data }), { status });

describe("session", () => {
  const stored = new Map<string, string>();
  const fetchMock = vi.fn();

  beforeEach(() => {
    vi.useFakeTimers();
    stored.clear();
    fetchMock.mockReset();
    stateManager.reset();
    vi.stubGlobal("document", { getElementById: () => null });
    vi.stubGlobal("navigator", {});
    vi.stubGlobal("fetch", fetchMock);
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => stored.get(k) ?? null,
      setItem: (k: string, v: string) => stored.set(k, v),
      removeItem: (k: string) => stored.delete(k),
    });
    state.playerId = "p1";
    state.username = "alice";
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("never stores the access token and removes the one of earlier versions", () => {
    state.authToken = "secret";
    session.save();
    expect([...stored.values()]).not.toContain("secret");
    stored.set("authToken", "old");
    stateManager.reset();
    expect(session.load()).toBe(true);
    expect(state.playerId).toBe("p1");
    expect(state.authToken).toBe("");
    expect(stored.has("authToken")).toBe(false);
  });

  it("keeps the new access token in memory", async () => {
    fetchMock.mockResolvedValue(answer(200, { token: "new", user_id: "p1" }));
    expect(await refreshSession()).toBe("renewed");
    expect(state.authToken).toBe("new");
    expect([...stored.values()]).not.toContain("new");
  });

  it("repeats a rejected refresh once: the new cookie may have been late", async () => {
    fetchMock.mockResolvedValueOnce(answer(401)).mockResolvedValueOnce(answer(200, { token: "new", user_id: "p1" }));
    const result = refreshSession();
    await vi.runAllTimersAsync();
    expect(await result).toBe("renewed");
  });

  it("gives up after the second rejection", async () => {
    fetchMock.mockImplementation(async () => answer(401));
    const result = refreshSession();
    await vi.runAllTimersAsync();
    expect(await result).toBe("rejected");
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("does not accept the session of another account", async () => {
    fetchMock.mockImplementation(async () => answer(200, { token: "new", user_id: "p2" }));
    const result = refreshSession();
    await vi.runAllTimersAsync();
    expect(await result).toBe("rejected");
    expect(state.authToken).toBe("");
  });

  it("reports an unavailable server without a second attempt", async () => {
    fetchMock.mockRejectedValue(new TypeError("network"));
    expect(await refreshSession()).toBe("unavailable");
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
