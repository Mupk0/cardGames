import { describe, expect, it } from "vitest";
import { appendLogLineHtml } from "./utils";

describe("appendLogLineHtml", () => {
  it("appends a bracketed time label and line break", () => {
    expect(appendLogLineHtml("", "hello", "14:30:00")).toBe("[14:30:00] hello<br>");
  });

  it("preserves previous HTML", () => {
    const first = appendLogLineHtml("", "a", "t1");
    expect(appendLogLineHtml(first, "b", "t2")).toBe("[t1] a<br>[t2] b<br>");
  });
});
