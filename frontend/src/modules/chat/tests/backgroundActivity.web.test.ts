import assert from "node:assert/strict";
import { test } from "vitest";
import { backgroundActivity } from "@/modules/chat/services/backgroundActivity.ts";
import type { ChatEvent } from "@/modules/chat/models/chat.ts";

const start: ChatEvent = {
  type: "system",
  subtype: "background_task",
  status: "running",
  t: 100,
  data: { id: "t", title: "test", kind: "shell" },
};
const wait: ChatEvent = { type: "system", subtype: "background_wait", t: 101 };
test("a reply can end while the harness still has a job", () => {
  const events = [start, wait];
  assert.equal(backgroundActivity(events, true).waiting, true);
  assert.equal(backgroundActivity(events, false).tasks[0].status, "unknown");
  assert.equal(
    backgroundActivity(
      [...events, { type: "assistant_text", text: "more", t: 110 }],
      true,
    ).waiting,
    false,
  );
  const done: ChatEvent = {
    ...start,
    t: 120,
    status: "completed",
    data: { id: "t", output: "PASS" },
  };
  const result = backgroundActivity([...events, done], false);
  assert.equal(result.tasks.length, 1);
  assert.equal(result.waiting, false);
  assert.equal(result.tasks[0].title, "test");
  assert.equal(result.tasks[0].details, "PASS");
  assert.equal(result.tasks[0].status, "completed");
  assert.deepEqual(
    backgroundActivity(
      [...events, done, { type: "user", t: 130, text: "next" }],
      true,
    ).tasks,
    [],
  );
});
test("a lost job never inherits a successful parent result", () => {
  const result = backgroundActivity(
    [start, wait, { type: "complete", t: 500 }],
    true,
  );
  assert.equal(result.tasks[0].status, "unknown");
});
test("show native subagent threads once and ignore orchestration calls", () => {
  const sub: ChatEvent = {
    type: "collaboration",
    id: "subagent:a",
    name: "Reviewer",
    t: 111,
    status: "inProgress",
    data: {
      type: "subagentThread",
      tools: [{ name: "Read", status: "completed" }],
      agentsStates: { a: { message: "done" } },
    },
  };
  const result = backgroundActivity(
    [
      sub,
      { ...sub, id: "spawn", data: { type: "collabAgentToolCall" } },
      { ...sub, t: 112, status: "completed" },
    ],
    true,
  );
  assert.equal(result.tasks.length, 1);
  assert.equal(result.tasks[0].kind, "subagent");
  assert.equal(result.tasks[0].details, "done");
  assert.equal(result.tasks[0].tools?.[0].name, "Read");
  assert.equal(result.tasks[0].startedAt, 111);
});

const agent = (id: string): Extract<ChatEvent, { type: "tool_use_start" }> => ({
  type: "tool_use_start",
  name: "Agent",
  id,
  input: { description: "Reviewer" },
  t: 100,
});
const bash = (id: string, parentToolUseId?: string): ChatEvent => ({
  type: "tool_use_start",
  name: "Bash",
  id,
  parentToolUseId,
  input: { command: "echo " + id },
  t: 112,
});

test("foreground delegations keep parallel commands separate and survive later prompts", () => {
  const events: ChatEvent[] = [
    { type: "user", t: 1, text: "review" },
    agent("a"),
    agent("b"),
    bash("1", "a"),
    bash("main"),
    bash("2", "b"),
    bash("3", "a"),
    { type: "tool_use_end", id: "2", isError: true, output: "error", t: 115 },
    { type: "tool_use_end", id: "1", output: "1", outputRef: "ref", t: 119 },
    { type: "tool_use_end", id: "b", isError: true, t: 125 },
  ];
  const { tasks, waiting } = backgroundActivity(events, true);
  assert.equal(waiting, false);
  assert.deepEqual(
    tasks.map((t) => t.status),
    ["running", "failed"],
  );
  assert.deepEqual(
    tasks[0].tools?.map((t) => t.input),
    [{ command: "echo 1" }, { command: "echo 3" }],
  );
  assert.equal(tasks[0].tools?.[0].durationMs, 7);
  assert.equal(tasks[0].tools?.[0].outputRef, "ref");
  assert.equal(tasks[0].tools?.[1].status, "running");
  assert.equal(tasks[1].tools?.[0].status, "failed");
  assert.equal(tasks[1].tools?.[0].output, "error");
  assert.equal(
    backgroundActivity(events, false).tasks[0].tools?.[1].status,
    "unknown",
  );
  events.push(
    { type: "tool_use_end", id: "a", output: "done", t: 130 },
    { type: "user", t: 140, text: "again" },
    agent("a"),
  );
  const next = backgroundActivity(events, true);
  assert.deepEqual(
    next.tasks.map((t) => t.status),
    ["running", "completed", "failed"],
  );
  assert.equal(next.tasks[0].tools?.length, 0);
  assert.equal(next.tasks[1].earlier, true);
  assert.equal(next.tasks[1].details, "done");
  assert.equal(next.tasks[1].tools?.length, 2);
  assert.equal(next.waiting, false);
});

test("Claude and Kimi launch receipts do not duplicate or finish a running subagent", () => {
  const call = { ...agent("a"), input: { run_in_background: true } };
  const receipt: ChatEvent = {
    type: "tool_use_end",
    t: 125,
    id: "a",
    agentId: "worker",
  };
  assert.equal(
    backgroundActivity([call, receipt], true).tasks[0].status,
    "unknown",
  );
  for (const data of [{ id: "worker:run" }, { id: "kimi", toolUseId: "a" }]) {
    const events: ChatEvent[] = [
      call,
      { ...start, data: { ...data, kind: "subagent" } },
      receipt,
      wait,
      bash("nested", "a"),
    ];
    const result = backgroundActivity(events, true);
    assert.equal(result.tasks.length, 1);
    assert.equal(result.tasks[0].status, "running");
    assert.equal(result.tasks[0].tools?.[0].id, "nested");
    assert.equal(result.waiting, true);
  }
});
test("Codex keeps spawn-only agents and the full tool list once the thread arrives", () => {
  const spawn: ChatEvent = {
    type: "collaboration",
    id: "s",
    name: "spawn_agent",
    t: 1,
    status: "completed",
    data: { receiverThreadIds: ["a"], prompt: "review" },
  };
  assert.equal(backgroundActivity([spawn], true).tasks[0].status, "running");
  const tools = Array.from({ length: 32 }, (_, i) => ({
    id: String(i),
    name: "Bash",
    input: { command: "echo " + i },
    status: "completed",
  }));
  const result = backgroundActivity(
    [
      spawn,
      {
        type: "collaboration",
        id: "subagent:a",
        t: 2,
        name: "Reviewer",
        status: "completed",
        data: { type: "subagentThread", tools },
      },
    ],
    false,
  );
  assert.equal(result.tasks.length, 1);
  assert.equal(result.tasks[0].tools?.length, 32);
  assert.deepEqual(result.tasks[0].tools?.[0].input, { command: "echo 0" });
});
