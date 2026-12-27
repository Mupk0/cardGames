import { afterEach, describe, expect, it, vi } from "vitest";
import { log } from "./utils";

describe("log", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("adds the message as text, not as HTML", () => {
    const lines: { textContent: string }[] = [];
    vi.stubGlobal("document", {
      getElementById: () => ({ append: (line: { textContent: string }) => lines.push(line) }),
      createElement: () => ({ textContent: "" }),
    });
    log("first");
    log("<img src=x onerror=alert(1)>");
    expect(lines).toHaveLength(2);
    expect(Object.keys(lines[1])).toEqual(["textContent"]); // innerHTML was not touched
    expect(lines[1].textContent).toMatch(/^\[.+\] <img src=x onerror=alert\(1\)>$/);
  });
});
