import { describe, expect, it } from "vitest";
import { canUseAccount } from "@/core/services/harnessAccountSelectionService";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState";

const current = { provider: "codex", accountId: "a", model: "m1" };

describe("agentChange", () => {
  it("writes nothing when nothing changes", () => {
    expect(chatPreferenceState.agentChange(current, current)).toBeNull();
  });

  it("keeps effort, tier and skills when only the account changes", () => {
    const next = { ...current, accountId: "b" };
    expect(chatPreferenceState.agentChange(current, next)).toEqual({
      chat: next,
      settings: next,
    });
  });

  it("resets effort and tier with the model", () => {
    const next = { ...current, model: "m2" };
    const reset = { ...next, reasoningEffort: "", serviceTier: "" };
    expect(chatPreferenceState.agentChange(current, next)).toEqual({
      chat: reset,
      settings: reset,
    });
  });

  it("also drops selected skills from the chat with the provider", () => {
    const next = { ...current, provider: "claude" };
    const change = chatPreferenceState.agentChange(current, next);
    expect(change?.chat.selectedSkills).toEqual([]);
    expect(change?.settings).not.toHaveProperty("selectedSkills");
  });
});

describe("canUseAccount", () => {
  const accounts = { items: [{ id: "a" }], defaultAllowed: false } as never;

  it("allows anything when the catalog is unfiltered", () => {
    expect(canUseAccount(undefined, "x")).toBe(true);
  });

  it("allows only granted accounts when it is filtered", () => {
    expect(canUseAccount(accounts, "a")).toBe(true);
    expect(canUseAccount(accounts, "x")).toBe(false);
    expect(canUseAccount(accounts, "")).toBe(false);
  });
});
