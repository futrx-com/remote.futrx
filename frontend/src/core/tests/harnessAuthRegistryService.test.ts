import assert from "node:assert/strict";
import { test } from "vitest";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";

function provider(
  id: string,
  mode: AgentAuthProvider["authentication"]["mode"],
  authenticated: boolean,
  satisfiesAccessGate = false,
): AgentAuthProvider {
  return {
    provider: id,
    label:
      id === "future-agent"
        ? "Future Agent"
        : id === "minimax"
          ? "MiniMax"
          : id,
    executionScopes: ["host"],
    authentication: { mode, satisfiesAccessGate },
    status: { authenticated, login: { active: false } },
  };
}

test("an arbitrary managed module participates in gating and availability", () => {
  const providers = [
    provider("external-agent", "external", false),
    provider("future-agent", "managed-device", false, true),
  ];
  assert.equal(harnessAuthRegistryService.gateReady(providers), false);
  assert.deepEqual(
    harnessAuthRegistryService.unavailableReasons(providers, true),
    {
      "future-agent": "Log in to Future Agent in Settings before selecting it.",
    },
  );

  const updated = harnessAuthRegistryService.updateProvider(
    providers,
    "future-agent",
    {
      authenticated: true,
      login: { active: false, completed: true, startedAt: 42 },
    },
  );
  assert.equal(harnessAuthRegistryService.gateReady(updated), true);
  assert.equal(providers[1].status.authenticated, false);
  assert.notEqual(
    harnessAuthRegistryService.revision(updated),
    harnessAuthRegistryService.revision(providers),
  );
});

test("external modules neither block the managed gate nor receive login errors", () => {
  const providers = [provider("external-agent", "external", false)];
  assert.equal(harnessAuthRegistryService.gateReady(providers), false);
  assert.deepEqual(
    harnessAuthRegistryService.unavailableReasons(providers, true),
    {},
  );
});

test("no-auth gate modules are immediately ready from the backend snapshot", () => {
  const local = provider("local-agent", "none", true, true);
  assert.equal(harnessAuthRegistryService.gateReady([local]), true);
  assert.equal(harnessAuthRegistryService.statusKind(local), "no-auth");
});

test("auth display state follows the declared flow before generic status", () => {
  assert.equal(
    harnessAuthRegistryService.statusKind(
      provider("future-agent", "managed-device", true),
    ),
    "authenticated",
  );
  assert.equal(
    harnessAuthRegistryService.statusKind(
      provider("external-agent", "external", false),
    ),
    "external",
  );
  assert.equal(
    harnessAuthRegistryService.statusKind(
      provider("future-agent", "managed-code", false),
    ),
    "unconfigured",
  );
  assert.equal(
    harnessAuthRegistryService.statusKind(
      provider("minimax", "managed-api-key", false),
    ),
    "unconfigured",
  );
  assert.deepEqual(
    harnessAuthRegistryService.unavailableReasons(
      [provider("minimax", "managed-api-key", false)],
      true,
    ),
    {
      minimax:
        "Sign in to MiniMax in Settings → Harnesses, then refresh models.",
    },
  );
});

test("switching the active account invalidates provider capability state", () => {
  const codex = provider("codex", "managed-device", true, true);
  codex.status.accounts = {
    activeAccountId: "personal",
    items: [{ id: "personal", label: "Personal", active: true }],
  };
  const before = harnessAuthRegistryService.revision([codex]);
  const switched: AgentAuthProvider = {
    ...codex,
    status: {
      ...codex.status,
      accounts: {
        activeAccountId: "work",
        items: [{ id: "work", label: "Work", active: true }],
      },
    },
  };
  assert.notEqual(harnessAuthRegistryService.revision([switched]), before);
});

for (const [id, mode] of [
  ["minimax", "managed-api-key"],
  ["kimi", "managed-device"],
  ["antigravity", "external"],
] as const) {
  test(`${id} account denial explains permission access before login state`, () => {
    const entry = provider(id, mode, false);
    entry.status.accounts = { defaultAllowed: false, items: [] };
    assert.deepEqual(
      harnessAuthRegistryService.unavailableReasons([entry], false),
      {},
    );
    assert.deepEqual(
      harnessAuthRegistryService.unavailableReasons([entry], true),
      {
        [id]: `Ask an administrator to grant access to a ${entry.label} account.`,
      },
    );

    entry.status.accounts.defaultAllowed = true;
    entry.status.authenticated = mode !== "external";
    assert.deepEqual(
      harnessAuthRegistryService.unavailableReasons([entry], true),
      {},
    );
  });

  test(`${id} default and saved account grants invalidate capability state`, () => {
    const entry = provider(id, mode, false);
    entry.status.accounts = { defaultAllowed: false, items: [] };
    const denied = harnessAuthRegistryService.revision([entry]);
    entry.status.accounts.defaultAllowed = true;
    const allowed = harnessAuthRegistryService.revision([entry]);
    assert.notEqual(allowed, denied);
    entry.status.accounts.items.push({
      id: "team",
      label: "Team",
      active: false,
    });
    assert.notEqual(harnessAuthRegistryService.revision([entry]), allowed);
  });
}

test("a visible saved account remains selectable when the default account is denied", () => {
  const entry = provider("minimax", "managed-api-key", true);
  entry.status.accounts = {
    defaultAllowed: false,
    items: [{ id: "team", label: "Team", active: false }],
  };
  assert.deepEqual(
    harnessAuthRegistryService.unavailableReasons([entry], true),
    {},
  );
});

test("an Antigravity-only grant opens member access without claiming external login status", () => {
  const entry = provider("antigravity", "external", false);
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
  entry.status.accounts = { defaultAllowed: false, items: [] };
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
  entry.status.accounts.defaultAllowed = true;
  assert.equal(harnessAuthRegistryService.gateReady([entry]), true);
  assert.equal(entry.status.authenticated, false);
  assert.equal(harnessAuthRegistryService.statusKind(entry), "external");
});

test("a MiniMax-only member needs both account access and configured authentication", () => {
  const entry = provider("minimax", "managed-api-key", true);
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
  entry.status.accounts = { defaultAllowed: false, items: [] };
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
  entry.status.accounts.items.push({
    id: "team",
    label: "Team",
    active: false,
  });
  assert.equal(harnessAuthRegistryService.gateReady([entry]), true);
  entry.status.authenticated = false;
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
});

test("Kimi default-only access retains device login and authenticated display", () => {
  const entry = provider("kimi", "managed-device", true, true);
  entry.status.accounts = {
    defaultAllowed: true,
    defaultOnly: true,
    items: [],
  };
  assert.equal(harnessAuthRegistryService.supportsSavedAccounts(entry), false);
  assert.equal(harnessAuthRegistryService.statusKind(entry), "authenticated");

  entry.status.authenticated = false;
  assert.equal(harnessAuthRegistryService.supportsSavedAccounts(entry), false);
  assert.equal(harnessAuthRegistryService.statusKind(entry), "unconfigured");
});

test("saved-account management requires a managed provider's real account capability", () => {
  for (const mode of [
    "managed-code",
    "managed-device",
    "managed-api-key",
  ] as const) {
    const entry = provider("managed-agent", mode, true);
    assert.equal(
      harnessAuthRegistryService.supportsSavedAccounts(entry),
      false,
    );
    entry.status.accounts = { items: [] };
    assert.equal(harnessAuthRegistryService.supportsSavedAccounts(entry), true);
    entry.status.accounts.defaultAllowed = false;
    assert.equal(harnessAuthRegistryService.supportsSavedAccounts(entry), true);
  }
  const external = provider("antigravity", "external", false);
  external.status.accounts = {
    defaultAllowed: true,
    defaultOnly: true,
    items: [],
  };
  assert.equal(
    harnessAuthRegistryService.supportsSavedAccounts(external),
    false,
  );
  assert.equal(harnessAuthRegistryService.statusKind(external), "external");
});

function paired(
  id: string,
  family: string,
  vendor: string,
  status: AgentAuthProvider["status"],
): AgentAuthProvider {
  return {
    ...provider(id, "managed-api-key", status.authenticated),
    label: `${vendor} (${family === "withclaude" ? "Claude" : "Codex"})`,
    pairing: {
      family,
      familyLabel: family === "withclaude" ? "Claude Code" : "Codex",
      vendor,
    },
    status,
  };
}

test("a paired harness is listed for chats only once it has a saved key", () => {
  const providers = [
    provider("codex", "managed-device", false),
    paired("withclaude-minimax", "withclaude", "MiniMax", {
      authenticated: true,
      login: { active: false },
      accounts: { items: [{ id: "a1", label: "MiniMax", active: true }] },
    }),
    paired("withclaude-glm", "withclaude", "GLM", {
      authenticated: false,
      login: { active: false },
      accounts: { items: [] },
    }),
    // A member who may use a saved key sees it, though the default is not theirs.
    paired("minimax", "withcodex", "MiniMax", {
      authenticated: false,
      login: { active: false },
      accounts: {
        defaultAllowed: false,
        items: [{ id: "a2", label: "Team", active: false }],
      },
    }),
  ];
  assert.deepEqual(
    [...harnessAuthRegistryService.listedProviders(providers)],
    ["codex", "withclaude-minimax", "minimax"],
  );
  assert.deepEqual(harnessAuthRegistryService.watchedProviders(providers), [
    "codex",
    "withclaude-minimax",
    "minimax",
  ]);
  assert.deepEqual(
    harnessAuthRegistryService
      .unpairedProviders(providers)
      .map((entry) => entry.provider),
    ["codex"],
  );
  assert.deepEqual(
    harnessAuthRegistryService.pairedFamilies(providers).map((family) => ({
      family: family.family,
      familyLabel: family.familyLabel,
      providers: family.providers.map((entry) => entry.provider),
    })),
    [
      {
        family: "withclaude",
        familyLabel: "Claude Code",
        providers: ["withclaude-minimax", "withclaude-glm"],
      },
      { family: "withcodex", familyLabel: "Codex", providers: ["minimax"] },
    ],
  );
});

test("an administrator can open Users without selecting another person's account", () => {
  const entry = provider("claude", "managed-code", false, true);
  entry.label = "Claude";
  entry.status.accounts = { defaultAllowed: false, items: [] };
  assert.equal(harnessAuthRegistryService.gateReady([entry]), false);
  entry.status.managedAccounts = {
    activeAccountId: "bob",
    items: [{ id: "bob", label: "Bob", active: true }],
  };
  assert.equal(harnessAuthRegistryService.gateReady([entry]), true);
  assert.equal(harnessAuthRegistryService.hasSavedLogin(entry), false);
  assert.equal(
    harnessAuthRegistryService.unavailableReasons([entry], true).claude,
    "Assign yourself a Claude account in Settings → Users.",
  );
  assert.deepEqual(entry.status.accounts.items, []);
});
