import { describe, expect, it } from "vitest";
import en from "../locales/en.json";
import { validateEmail, validateLoginPassword, validatePassword, validateUsername } from "./validation";

describe("validateUsername", () => {
  // The same rules as in ValidateUsername of internal/util/validation.go
  it.each(["user_1", "mary-ann", "abc", "a".repeat(20), " spaces_around "])("accepts %j", (name) => {
    expect(validateUsername(name)).toEqual({ isValid: true, message: "" });
  });
  it.each([
    ["", "validation.usernameRequired"],
    ["   ", "validation.usernameRequired"],
    ["ab", "validation.usernameMin"],
    ["a".repeat(21), "validation.usernameMax"],
    ["user name", "validation.usernameChars"],
    ["user.name", "validation.usernameChars"],
    ["игрок", "validation.usernameChars"],
  ] as const)("rejects %j and says why", (name, key) => {
    expect(validateUsername(name)).toEqual({ isValid: false, message: en[key] });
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
  it("requires a password", () => {
    expect(validatePassword("")).toMatchObject({ isValid: false, message: en["validation.passwordRequired"] });
  });
  it.each([
    ["abcdefgh", 1, "weak"],
    ["abcdefg1", 2, "fair"],
    ["abcdefghijk1", 2, "fair"],
    ["Abcdefg1", 2, "fair"],
    ["Abcdef1!", 3, "good"],
    ["Abcdefghij1!", 3, "good"],
    ["Abcdefghijklmn1!", 4, "strong"],
  ] as const)("tells how strong %s is", (password, level, name) => {
    expect(validatePassword(password).strength).toMatchObject({
      level, label: en[`password.strength.${name}`], percentage: level * 25,
    });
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
