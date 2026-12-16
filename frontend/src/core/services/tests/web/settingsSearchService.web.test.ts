import { describe, expect, it } from "vitest";
import { settingsSearchService } from "@/core/services/web/settingsSearchService.web.ts";

const security = {
  label: "Security",
  description: "Manage two-factor authentication and sign-in history.",
  features: ["Two-factor authentication", "Single active session"],
};

describe("settingsSearchService.match", () => {
  it("finds a section by something inside its page", () => {
    expect(settingsSearchService.match(security, "two factor au")).toEqual({
      feature: "Two-factor authentication",
    });
  });

  it("names no feature when the section name matches", () => {
    expect(settingsSearchService.match(security, "secur")).toEqual({});
  });

  it("matches words spread across the section", () => {
    expect(settingsSearchService.match(security, "security session")).toEqual(
      {},
    );
  });

  it("rejects a section that lacks one of the words", () => {
    expect(settingsSearchService.match(security, "two smtp")).toBeNull();
  });
});
