import assert from "node:assert/strict";
import { test } from "vitest";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState.ts";

test("preserves normalized skill identity and chat defaults", () => {
  const selected = [
    { name: "Review", command: " /REVIEW ", provider: "codex" as const },
  ];
  const duplicate = {
    name: "review",
    command: "/review",
    provider: "codex" as const,
  };

  assert.equal(
    chatPreferenceState.includesSkill(selected, duplicate, "claude"),
    true,
  );
  assert.deepEqual(
    chatPreferenceState.withoutSkill(selected, duplicate, "claude"),
    [],
  );
  assert.deepEqual(
    chatPreferenceState.resolveMeta(
      { id: "chat", title: "Chat", createdAt: 1, lastMessageAt: 1 },
      null,
      {
        provider: "codex",
        accountId: "",
        model: "gpt-5",
        mode: "default",
        reasoningEffort: "high",
        serviceTier: "priority",
        approvalPolicy: "on-request",
        sandboxPolicy: "workspaceWrite",
      },
    ),
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "codex",
      accountId: "",
      model: "gpt-5",
      mode: "default",
      reasoningEffort: "high",
      serviceTier: "priority",
      approvalPolicy: "on-request",
      sandboxPolicy: "workspaceWrite",
      selectedSkills: [],
      loadedSkills: [],
    },
  );
});

test("knows the skills a chat loaded, whatever folder they came from", () => {
  const loaded = [
    {
      name: "browser",
      command: "browser",
      provider: "claude" as const,
      source: "project",
    },
    { name: "review", command: "review", provider: "codex" as const },
  ];
  const fromRemote = {
    name: "browser",
    command: "browser",
    provider: "claude" as const,
    source: "remote",
  };

  assert.equal(
    chatPreferenceState.isLoaded(loaded, fromRemote, "claude"),
    true,
  );
  assert.equal(
    chatPreferenceState.isLoaded(
      loaded,
      { name: "review", command: "review" },
      "claude",
    ),
    false,
  );
  assert.deepEqual(chatPreferenceState.loadedFor(loaded, "claude"), [
    loaded[0],
  ]);
  assert.deepEqual(
    chatPreferenceState.resolveMeta(
      {
        id: "chat",
        title: "Chat",
        createdAt: 1,
        lastMessageAt: 1,
        loadedSkills: loaded,
      },
      null,
      {
        provider: "claude",
        accountId: "",
        model: "opus",
        mode: "default",
        reasoningEffort: "high",
        serviceTier: "priority",
        approvalPolicy: "on-request",
        sandboxPolicy: "workspaceWrite",
      },
    ).loadedSkills,
    loaded,
  );
});

test("keeps the scheduled-tasks skill identity stable after workspace provisioning", () => {
  const selected = [
    {
      name: "Scheduled Tasks",
      command: "scheduled-tasks",
      provider: "codex" as const,
      source: "remote",
    },
  ];
  const provisioned = {
    name: "Scheduled Tasks",
    command: "scheduled-tasks",
    provider: "codex" as const,
    source: "project",
  };

  assert.equal(
    chatPreferenceState.includesSkill(selected, provisioned, "claude"),
    true,
  );
  assert.deepEqual(
    chatPreferenceState.withoutSkill(selected, provisioned, "claude"),
    [],
  );
});

test("prefers live workspace selections from another client", () => {
  const resolved = chatPreferenceState.resolveMeta(
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "claude",
      accountId: "work",
      model: "claude-opus-current",
      mode: "plan",
      reasoningEffort: "high",
      serviceTier: "fast",
    },
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "codex",
      model: "gpt-previous",
      mode: "default",
      reasoningEffort: "low",
      serviceTier: "default",
    },
    {
      provider: "codex",
      accountId: "",
      model: "",
      mode: "default",
      reasoningEffort: "",
      serviceTier: "",
      approvalPolicy: "on-request",
      sandboxPolicy: "workspaceWrite",
    },
  );

  assert.equal(resolved.provider, "claude");
  assert.equal(resolved.accountId, "work");
  assert.equal(resolved.model, "claude-opus-current");
  assert.equal(resolved.mode, "plan");
  assert.equal(resolved.reasoningEffort, "high");
  assert.equal(resolved.serviceTier, "fast");
});

test("does not restore stale detail skills after a live workspace removal", () => {
  const resolved = chatPreferenceState.resolveMeta(
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "codex",
    },
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "codex",
      selectedSkills: [
        {
          name: "Code Refactorer",
          command: "code-refactorer",
          provider: "codex",
          source: "project",
        },
      ],
    },
    {
      provider: "codex",
      accountId: "",
      model: "",
      mode: "default",
      reasoningEffort: "",
      serviceTier: "",
      approvalPolicy: "on-request",
      sandboxPolicy: "workspaceWrite",
    },
  );

  assert.deepEqual(resolved.selectedSkills, []);
});

test("preserves an explicit per-chat Auto selection", () => {
  const resolved = chatPreferenceState.resolveMeta(
    {
      id: "chat",
      title: "Chat",
      createdAt: 1,
      lastMessageAt: 1,
      provider: "claude",
      model: "",
      mode: "default",
      reasoningEffort: "",
      serviceTier: "",
    },
    null,
    {
      provider: "codex",
      accountId: "",
      model: "gpt-global-default",
      mode: "plan",
      reasoningEffort: "high",
      serviceTier: "fast",
      approvalPolicy: "on-request",
      sandboxPolicy: "workspaceWrite",
    },
  );

  assert.equal(resolved.provider, "claude");
  assert.equal(resolved.model, "");
  assert.equal(resolved.mode, "default");
  assert.equal(resolved.reasoningEffort, "");
  assert.equal(resolved.serviceTier, "");
});
