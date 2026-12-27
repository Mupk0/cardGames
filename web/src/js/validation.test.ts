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

describe("validateEmail", () => {
  it.each(["a@example.com", " first.last+tag@mail.example.co.uk "])("accepts %s", (email) => {
    expect(validateEmail(email).isValid).toBe(true);
  });
  it.each(["", "a", "a@", "a@example", "a b@example.com", "a@example.com, b@example.com", `${"a".repeat(250)}@example.com`])(
    "rejects %s",
    (email) => {
      expect(validateEmail(email).isValid).toBe(false);
    }
  );
});
