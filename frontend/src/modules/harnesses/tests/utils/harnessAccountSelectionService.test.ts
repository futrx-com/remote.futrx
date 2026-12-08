import assert from "node:assert/strict";
import { test } from "vitest";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import {
  accountsForProvider,
  resolveProviderAccountId,
  resolveRememberedAccountId,
} from "@/modules/harnesses/utils/harnessAccountSelectionService.ts";

const providers: AgentAuthProvider[] = [
  provider("codex", "codex-work", ["codex-home", "codex-work"]),
  provider("claude", "claude-home", ["claude-home", "claude-work"]),
];

test("account choices belong to the selected provider", () => {
  const claudeAccounts = accountsForProvider(providers, "claude");

  assert.equal(
    resolveProviderAccountId(claudeAccounts, "codex-work"),
    "claude-home",
  );
  assert.equal(
    resolveProviderAccountId(claudeAccounts, "claude-work"),
    "claude-work",
  );
});

test("falls back to the first account when the advertised default is stale", () => {
  const accounts = accountsForProvider(
    [provider("codex", "removed", ["personal", "work"])],
    "codex",
  );

  assert.equal(resolveProviderAccountId(accounts, ""), "personal");
  assert.equal(resolveProviderAccountId(undefined, "personal"), "");
});

test("new-chat preferences preserve unknown status and repair known stale accounts", () => {
  assert.equal(
    resolveRememberedAccountId([], "codex", " remembered "),
    "remembered",
  );
  assert.equal(
    resolveRememberedAccountId(providers, "claude", "codex-work"),
    "claude-home",
  );
  assert.equal(
    resolveRememberedAccountId(providers, "claude", "claude-work"),
    "claude-work",
  );
});

function provider(
  id: string,
  activeAccountId: string,
  accountIds: string[],
): AgentAuthProvider {
  return {
    provider: id,
    label: id,
    executionScopes: ["host", "project"],
    authentication: { mode: "managed-device", satisfiesAccessGate: true },
    status: {
      authenticated: true,
      login: { active: false },
      accounts: {
        activeAccountId,
        items: accountIds.map((accountId) => ({
          id: accountId,
          label: accountId,
          active: accountId === activeAccountId,
        })),
      },
    },
  };
}

test("filtered accounts preserve a revoked explicit selection instead of falling back", () => {
  const restricted = {
    ...accountsForProvider(providers, "claude")!,
    defaultAllowed: false,
  };
  assert.equal(
    resolveProviderAccountId(restricted, "revoked-account"),
    "revoked-account",
  );
  assert.equal(
    resolveProviderAccountId({ items: [], defaultAllowed: false }, ""),
    "",
  );
});

for (const id of ["minimax", "kimi", "antigravity"] as const) {
  test(`${id} honors its own filtered accounts and preserves revoked selections`, () => {
    const entry = provider(id, "team", ["team"]);
    entry.status.accounts!.defaultAllowed = false;
    const entries = [...providers, entry];
    assert.equal(accountsForProvider(entries, id), entry.status.accounts);
    assert.equal(resolveRememberedAccountId(entries, id, ""), "team");
    assert.equal(resolveRememberedAccountId(entries, id, "revoked"), "revoked");
  });
}

test("an external provider with only default access has no saved account selection", () => {
  const entry = provider("antigravity", "", []);
  entry.authentication = { mode: "external", satisfiesAccessGate: false };
  entry.status.accounts!.defaultAllowed = true;
  assert.equal(resolveRememberedAccountId([entry], "antigravity", ""), "");
});
