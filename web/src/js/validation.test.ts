import { describe, expect, it } from "vitest";
import { validateEmail, validateLoginPassword, validatePassword, validateUsername } from "./validation";

describe("validateUsername", () => {
  it("rejects empty", () => {
    expect(validateUsername("").isValid).toBe(false);
  });
  it("accepts alphanumeric", () => {
    expect(validateUsername("user_1").isValid).toBe(true);
  });
});

describe("validateEmail", () => {
  it("allows empty optional email", () => {
    expect(validateEmail("").isValid).toBe(true);
  });
  it("rejects invalid format", () => {
    expect(validateEmail("not-an-email").isValid).toBe(false);
  });
});

describe("validatePassword", () => {
  it("rejects short password", () => {
    const r = validatePassword("1234567");
    expect(r.isValid).toBe(false);
    expect(r.strength.level).toBe(0);
  });
  it("accepts minimum length", () => {
    expect(validatePassword("12345678").isValid).toBe(true);
  });
});

describe("validateLoginPassword", () => {
  it("requires a password", () => {
    expect(validateLoginPassword("").isValid).toBe(false);
  });
  it("accepts passwords shorter than the current minimum", () => {
    expect(validateLoginPassword("123456").isValid).toBe(true);
  });
});
