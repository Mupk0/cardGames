import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const UA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.1.2 Safari/537.36";
const fetchMock = vi.fn();
let report: typeof import("./errorReport").reportClientError;
let redact: typeof import("./errorReport").redact;

beforeEach(async () => {
  vi.resetModules(); // the limits are per page load
  ({ reportClientError: report, redact } = await import("./errorReport"));
  fetchMock.mockReset().mockResolvedValue(new Response(null, { status: 204 }));
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("navigator", { userAgent: UA });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("redact", () => {
  it("removes personal data and keeps the place of the error", () => {
    const text = [
      "at f (https://game.example.com/assets/index-a1.js?ticket=abc:1:23)",
      "user 550e8400-e29b-41d4-a716-446655440000 alice@example.com",
      "Bearer eyJhbGciOi.eyJzdWIi.c2lnbmF0dXJl",
      `Unexpected token '<', "secret data" is not valid JSON`,
      `Unexpected token 'a', ..."me":"alice`,
    ].join("\n");
    const result = redact(text);
    for (const secret of ["example.com", "ticket", "abc", "550e8400", "alice", "eyJ", "secret"]) {
      expect(result).not.toContain(secret);
    }
    expect(result).toContain("at f (/assets/index-a1.js:1:23)");
  });
});

describe("reportClientError", () => {
  it("sends only the error and the browser, without cookies", () => {
    report("rendering", { message: "boom a@b.com", stack: "boom a@b.com at f" });
    const [url, options] = fetchMock.mock.calls[0];
    expect(url).toBe("./api/client-errors");
    expect(options.credentials).toBe("omit");
    expect(JSON.parse(options.body)).toEqual({ category: "rendering", message: "boom <email>", stack: "boom <email> at f", browser: "Chrome 140" });
  });

  it("sends the same error once and at most five in all", () => {
    report("unknown", { message: "same" });
    report("unknown", { message: "same" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    for (let i = 0; i < 10; i++) report("unknown", { message: `error ${i}` });
    expect(fetchMock).toHaveBeenCalledTimes(5);
  });

  it.each([{ globalPrivacyControl: true }, { doNotTrack: "1" }])("respects %o", (setting) => {
    vi.stubGlobal("navigator", { userAgent: UA, ...setting });
    report("unknown", { message: "boom" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("ignores browser extensions", () => {
    report("unknown", { message: "boom", stack: "at chrome-extension://abc/x.js:1:1" });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("stops if the server does not accept reports", async () => {
    fetchMock.mockResolvedValue(new Response(null, { status: 404 }));
    report("unknown", { message: "first" });
    await new Promise((resolve) => setTimeout(resolve));
    report("unknown", { message: "second" });
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
