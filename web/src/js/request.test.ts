import { afterEach, expect, it, vi } from "vitest";
import { request } from "./request";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("ends a request that gets no answer", async () => {
  const limit = new AbortController();
  vi.spyOn(AbortSignal, "timeout").mockReturnValue(limit.signal);
  vi.stubGlobal("fetch", (_url: string, init: RequestInit) =>
    new Promise((_, reject) => init.signal?.addEventListener("abort", () => reject(init.signal?.reason)))
  );
  const answer = request("/api/games", { method: "POST" });
  limit.abort(new DOMException("signal timed out", "TimeoutError"));
  await expect(answer).rejects.toMatchObject({ name: "TimeoutError" });
});
