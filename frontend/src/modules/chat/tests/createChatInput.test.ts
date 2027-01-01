import assert from "node:assert/strict";
import { test } from "vitest";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import type { SavedChatPreferences } from "@/modules/chat/services/chatPreferenceState.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { createChatInput } from "@/modules/chat/services/createChatInput.ts";

const settings: SavedChatPreferences = {
  chat: {
    provider: "kimi",
    accountId: "kimi-personal",
    model: "kimi-for-host",
    mode: "default",
    reasoningEffort: "medium",
    serviceTier: "priority",
    approvalPolicy: "on-request",
    sandboxPolicy: "workspaceWrite",
  },
  projectChat: {
    provider: "minimax",
    accountId: "minimax-work",
    model: "MiniMax-M2.7",
    mode: "default",
    reasoningEffort: "",
    serviceTier: "",
    approvalPolicy: "never",
    sandboxPolicy: "readOnly",
  },
  projectChats: {},
};

test("uses project chat preferences for a project chat", () => {
  assert.deepEqual(createChatInput(settings, "project-1"), {
    provider: "minimax",
    accountId: "minimax-work",
    model: "MiniMax-M2.7",
    mode: "default",
    reasoningEffort: "",
    serviceTier: "",
    approvalPolicy: "never",
    sandboxPolicy: "readOnly",
    projectId: "project-1",
  });
});

test("uses host chat preferences and omits projectId for a loose chat", () => {
  const input = createChatInput(settings);
  assert.equal(input.provider, "kimi");
  assert.equal(input.accountId, "kimi-personal");
  assert.equal(input.model, "kimi-for-host");
  assert.equal(input.approvalPolicy, "on-request");
  assert.equal(input.sandboxPolicy, "workspaceWrite");
  // Absent, not undefined: the two serialize differently.
  assert.ok(!("projectId" in input));
  assert.equal(JSON.stringify(input).includes("projectId"), false);
});

test("treats an empty project id as no project", () => {
  assert.ok(!("projectId" in createChatInput(settings, "")));
});

test("repairs a deleted remembered account from the selected provider status", () => {
  const providers: AgentAuthProvider[] = [
    {
      provider: "minimax",
      label: "MiniMax",
      executionScopes: ["project"],
      authentication: { mode: "managed-api-key", satisfiesAccessGate: true },
      status: {
        authenticated: true,
        login: { active: false },
        accounts: {
          activeAccountId: "minimax-personal",
          items: [{ id: "minimax-personal", label: "Personal", active: true }],
        },
      },
    },
  ];

  assert.equal(
    createChatInput(settings, "project-1", providers).accountId,
    "minimax-personal",
  );
});

function provider(
  id: string,
  accounts: Array<{ id: string; validatedAt?: string }>,
  scopes: Array<"host" | "project"> = ["host", "project"],
): AgentAuthProvider {
  return {
    provider: id,
    label: id,
    executionScopes: scopes,
    authentication: { mode: "managed-code", satisfiesAccessGate: true },
    status: {
      authenticated: accounts.length > 0,
      login: { active: false },
      accounts: {
        defaultAllowed: accounts.length > 0,
        activeAccountId: accounts[0]?.id,
        items: accounts.map((account, index) => ({
          ...account,
          label: account.id,
          active: index === 0,
        })),
      },
    },
  };
}

function chat(overrides: Partial<ChatMeta> & Pick<ChatMeta, "id">): ChatMeta {
  return { title: "", createdAt: 1, lastMessageAt: 1, ...overrides };
}

const unassignedSaved: SavedChatPreferences = {
  chat: { ...settings.chat, provider: "codex", accountId: "", model: "gpt-x" },
  projectChat: {
    ...settings.projectChat,
    provider: "codex",
    accountId: "",
    model: "gpt-x",
    reasoningEffort: "high",
  },
  projectChats: {},
};

test("keeps the saved provider while it has a usable account", () => {
  const providers = [
    provider("codex", [{ id: "codex-1" }]),
    provider("claude", [
      { id: "claude-1", validatedAt: "2026-12-15T18:28:30Z" },
    ]),
  ];
  const input = createChatInput(unassignedSaved, "project-1", providers);
  assert.equal(input.provider, "codex");
  assert.equal(input.accountId, "codex-1");
  assert.equal(input.model, "gpt-x");
});

test("keeps saved preferences while provider status is still loading", () => {
  const input = createChatInput(unassignedSaved, "project-1", []);
  assert.equal(input.provider, "codex");
  assert.equal(input.model, "gpt-x");
});

test("falls back to the most recently added usable account", () => {
  const providers = [
    provider("codex", []),
    provider("kimi", [{ id: "kimi-1", validatedAt: "2026-12-01T00:00:00Z" }]),
    provider("claude", [
      { id: "claude-old", validatedAt: "2026-11-01T00:00:00Z" },
      { id: "claude-new", validatedAt: "2026-12-15T18:28:30Z" },
    ]),
  ];
  const input = createChatInput(unassignedSaved, "project-1", providers);
  assert.equal(input.provider, "claude");
  assert.equal(input.accountId, "claude-new");
  // The saved model and effort belong to codex, not claude.
  assert.equal(input.model, "");
  assert.equal(input.reasoningEffort, "");
  assert.equal(
    input.approvalPolicy,
    unassignedSaved.projectChat.approvalPolicy,
  );
});

test("prefers the provider and account of the most recently used chat", () => {
  const providers = [
    provider("codex", []),
    provider("kimi", [{ id: "kimi-1", validatedAt: "2026-12-01T00:00:00Z" }]),
    provider("claude", [
      { id: "claude-1", validatedAt: "2026-12-15T18:28:30Z" },
      { id: "claude-2", validatedAt: "2026-12-14T00:00:00Z" },
    ]),
  ];
  const chats = [
    chat({
      id: "a",
      projectId: "p",
      provider: "claude",
      accountId: "claude-1",
      lastMessageAt: 10,
    }),
    chat({
      id: "b",
      projectId: "p",
      provider: "kimi",
      accountId: "kimi-1",
      model: "k2",
      lastMessageAt: 30,
    }),
    // Newer, but its provider is unusable, so it is skipped.
    chat({ id: "c", projectId: "p", provider: "codex", lastMessageAt: 50 }),
    // Newer, but a loose chat does not inform a project chat.
    chat({
      id: "d",
      provider: "claude",
      accountId: "claude-2",
      lastMessageAt: 40,
    }),
  ];
  const input = createChatInput(unassignedSaved, "project-1", providers, chats);
  assert.equal(input.provider, "kimi");
  assert.equal(input.accountId, "kimi-1");
  assert.equal(input.model, "k2");
});

test("skips a recent chat whose account is no longer assigned", () => {
  const providers = [
    provider("codex", []),
    provider("claude", [
      { id: "claude-1", validatedAt: "2026-12-15T18:28:30Z" },
    ]),
  ];
  const chats = [
    chat({
      id: "a",
      projectId: "p",
      provider: "claude",
      accountId: "revoked",
      lastMessageAt: 10,
    }),
  ];
  const input = createChatInput(unassignedSaved, "project-1", providers, chats);
  assert.equal(input.provider, "claude");
  assert.equal(input.accountId, "claude-1");
});

test("only falls back to a provider that runs in the chat's scope", () => {
  const providers = [
    provider("codex", []),
    provider(
      "claude",
      [{ id: "claude-1", validatedAt: "2026-12-15T18:28:30Z" }],
      ["host"],
    ),
    provider("kimi", [{ id: "kimi-1" }], ["project"]),
  ];
  assert.equal(
    createChatInput(unassignedSaved, "project-1", providers).provider,
    "kimi",
  );
  assert.equal(
    createChatInput(unassignedSaved, undefined, providers).provider,
    "claude",
  );
});

test("keeps the saved provider when no provider is usable", () => {
  const providers = [provider("codex", []), provider("claude", [])];
  assert.equal(
    createChatInput(unassignedSaved, "project-1", providers).provider,
    "codex",
  );
});

test("a project starts with its own last agent, and others with the latest", () => {
  const saved: SavedChatPreferences = {
    ...settings,
    projectChats: {
      "project-1": {
        ...settings.projectChat,
        provider: "claude",
        model: "opus",
      },
    },
  };
  assert.equal(createChatInput(saved, "project-1").provider, "claude");
  assert.equal(createChatInput(saved, "project-2").provider, "minimax");
  assert.equal(createChatInput(saved).provider, "kimi");
});
