import assert from "node:assert/strict";
import { test } from "vitest";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import type { AccountLimitResets } from "@/modules/usage/models/limitResets.ts";
import { limitResetService } from "@/modules/usage/services/limitResetService.ts";

const JAN_5 = Date.UTC(2027, 0, 5, 12) / 1000;
const JAN_9 = Date.UTC(2027, 0, 9, 12) / 1000;

function resets(change: Partial<AccountLimitResets> = {}): AccountLimitResets {
  return {
    provider: "codex",
    accountId: "work",
    available: 2,
    items: [
      { id: "forever" },
      { id: "late", expiresAt: JAN_9 },
      { id: "early", title: "Referral reset", expiresAt: JAN_5 },
    ].slice(0, change.available === 1 ? 1 : 3),
    ...change,
  };
}

function codex(
  ids: string[],
  activeAccountId?: string,
  managed = true,
): AgentAuthProvider[] {
  const accounts = {
    activeAccountId,
    items: ids.map((id) => ({ id, label: id.toUpperCase(), active: false })),
  };
  return [
    {
      provider: "codex",
      label: "Codex",
      status: managed
        ? { accounts: { items: [] }, managedAccounts: accounts }
        : { accounts },
    } as unknown as AgentAuthProvider,
  ];
}

test("the reset that expires first is used first and described", () => {
  assert.equal(limitResetService.next(resets())?.id, "early");
  assert.equal(
    limitResetService.summary(resets(), "en-US"),
    "2 limit resets available · first expires Jan 5",
  );
  assert.match(
    limitResetService.consequence(resets(), undefined, "en-US"),
    /^“Referral reset”, which expires Jan 5, will refill .* 1 reset will be left\.$/,
  );
  assert.match(
    limitResetService.consequence(resets(), { note: "It moves the date." }),
    /will be left\. It moves the date\.$/,
  );
});

test("a provider that only counts resets is still described", () => {
  const counted = resets({ available: 1, items: undefined });
  assert.equal(limitResetService.next(counted), undefined);
  assert.equal(limitResetService.summary(counted), "1 limit reset available");
  assert.match(
    limitResetService.consequence(counted),
    /No resets will be left/,
  );
  assert.equal(
    limitResetService.summary(resets({ available: 0, items: [] })),
    "No limit resets available",
  );
});

test("only answers that left the limits alone are refusals", () => {
  assert.equal(limitResetService.refusal("reset"), "");
  assert.equal(limitResetService.refusal("alreadyRedeemed"), "");
  assert.match(limitResetService.refusal("nothingToReset"), /was not used/);
  assert.match(limitResetService.refusal("noCredit"), /no resets left/);
});

test("a failure reads as a sentence", () => {
  assert.equal(
    limitResetService.failure(new Error("this account is in use")),
    "This account is in use.",
  );
  assert.equal(limitResetService.failure(undefined), "The reset failed.");
});

test("the notice returns only for a reset that was not dismissed", () => {
  const first = resets({ available: 1, items: [{ id: "a" }] });
  const shown = limitResetService.notice([first], codex(["work"]), []);
  assert.deepEqual(
    shown.items.map((item) => [item.account, item.summary]),
    [["Codex · WORK", "1 limit reset available"]],
  );
  const again = limitResetService.notice([first], codex(["work"]), shown.keys);
  assert.deepEqual(again.items, []);

  const second = resets({ items: [{ id: "a" }, { id: "b" }] });
  const renewed = limitResetService.notice(
    [second],
    codex(["work"]),
    shown.keys,
  );
  assert.equal(renewed.items.length, 1);
  // Using one of the dismissed resets announces nothing.
  const left = resets({ available: 1, items: [{ id: "b" }] });
  assert.deepEqual(
    limitResetService.notice([left], codex(["work"]), renewed.keys).items,
    [],
  );
});

test("counted resets are announced again when there are more of them", () => {
  const count = (available: number) => [resets({ available, items: [] })];
  const { keys } = limitResetService.notice(count(2), codex(["work"]), []);
  const items = (available: number) =>
    limitResetService.notice(count(available), codex(["work"]), keys).items;
  assert.equal(items(1).length, 0);
  assert.equal(items(2).length, 0);
  assert.equal(items(3).length, 1);
});

test("the notice follows the accounts chats can use", () => {
  const host = resets({ accountId: undefined });
  const names = (providers: AgentAuthProvider[]) =>
    limitResetService
      .notice([resets(), host], providers, [])
      .items.map((item) => item.account);
  assert.deepEqual(names(codex(["work"], "work")), ["Codex · WORK"]);
  assert.deepEqual(names(codex(["work"])), ["Codex · WORK", "Codex"]);
  assert.deepEqual(names(codex(["other"], "other")), []);
  assert.deepEqual(names(codex(["work"], "work", false)), ["Codex · WORK"]);
  assert.deepEqual(names([]), []);
});

test("every decision gets its own attempt ID", () => {
  assert.notEqual(
    limitResetService.newAttemptId(),
    limitResetService.newAttemptId(),
  );
});
