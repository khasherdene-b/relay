import { describe, expect, it } from "vitest";
import { formatCents, toCents, WALLET_PATTERN } from "./money";

describe("toCents", () => {
  it.each([
    ["12.50", 1250],
    ["12.5", 1250],
    ["7", 700],
    [" 0.01 ", 1],
    ["0.10", 10],
  ])("%s is %i cents", (text, cents) => {
    expect(toCents(text)).toBe(cents);
  });

  it.each(["", "0", "0.00", "-5", "1.234", "1e3", "abc", "12,50"])("rejects %j", (text) => {
    expect(toCents(text)).toBeNull();
  });

  it("does not round through floating point", () => {
    // 0.1 + 0.2 style errors would make this 1006.9999…
    expect(toCents("10.07")).toBe(1007);
  });
});

describe("formatCents", () => {
  it("formats dollars", () => {
    expect(formatCents(4000)).toBe("$40.00");
    expect(formatCents(999)).toBe("$9.99");
  });
});

describe("WALLET_PATTERN", () => {
  it("matches the API's account rule", () => {
    expect(WALLET_PATTERN.test("wallet_aurora")).toBe(true);
    expect(WALLET_PATTERN.test("Wallet")).toBe(false);
    expect(WALLET_PATTERN.test("a".repeat(65))).toBe(false);
  });
});
