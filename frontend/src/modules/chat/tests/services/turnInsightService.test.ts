import assert from "node:assert/strict";
import { test } from "vitest";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import { turnInsightService as service } from "@/modules/chat/services/turnInsightService.ts";

const tool = (
  name: string,
  input: Record<string, unknown> = {},
  extra: object = {},
) =>
  ({
    kind: "tool",
    id: name,
    name,
    input,
    status: "done",
    ...extra,
  }) as AssistantMessagePart;

test("names what a running turn is doing", () => {
  assert.equal(service.activity([]).label, "Thinking");
  assert.equal(
    service.activity([
      tool("Read", { file_path: "/a/b/catalog.json" }, { status: "running" }),
    ]).label,
    "Reading catalog.json",
  );
  assert.equal(
    service.activity([
      tool("Bash", { command: "npm test\necho" }, { status: "running" }),
    ]).label,
    "Running npm test",
  );
  assert.equal(
    service.activity([tool("Bash"), { kind: "text", text: "x" }]).label,
    "Writing",
  );
});

test("a pending request outranks any other activity", () => {
  const pending = {
    kind: "interaction",
    id: "i",
    method: "m",
    input: {},
    interactionKind: "approval",
    supportsCancellation: false,
    status: "pending",
  } as AssistantMessagePart;
  assert.deepEqual(service.activity([pending, tool("Bash")]), {
    label: "Waiting for your answer",
    waiting: true,
  });
});

test("tallies tool calls and failures across provider tool names", () => {
  const labels = service
    .tallies([
      tool("Bash"),
      tool("Bash", {}, { isError: true }),
      tool("Patch"),
      tool("Read"),
      tool("Collab:spawn"),
      tool("srv__thing"),
    ])
    .map((tally) => tally.label);
  assert.deepEqual(labels, [
    "1 edit",
    "2 commands",
    "1 read",
    "1 subagent",
    "1 tool call",
    "1 failed",
  ]);
});

test("sums line counts per file and skips failed or unfinished edits", () => {
  const edit = (old_string: string, new_string: string, extra = {}) =>
    tool("Edit", { file_path: "/w/a.css", old_string, new_string }, extra);
  assert.deepEqual(
    service.fileChanges([
      edit("a\nb\n", "a\nc\nd\n"),
      edit("x", "y"),
      edit("1", "2", { isError: true }),
      edit("1", "2", { status: "running" }),
    ]),
    [{ path: "/w/a.css", action: "edited", added: 3, removed: 2 }],
  );
});

test("does not invent counts for whole-file writes", () => {
  assert.deepEqual(
    service.fileChanges([
      tool("Edit", { file_path: "a", old_string: "1", new_string: "2" }),
      tool("Write", { file_path: "a", content: "x\ny" }),
    ]),
    [{ path: "a", action: "written" }],
  );
});

test("reads Codex patch changes", () => {
  assert.deepEqual(
    service.fileChanges([
      tool("Patch", {
        changes: [
          {
            path: "a.ts",
            kind: { type: "update" },
            diff: "@@ -1 +1,2 @@\n-old\n+new\n+more\n",
          },
          { path: "b.ts", kind: { type: "add" }, diff: "plain content" },
          { nope: true },
        ],
      }),
    ]),
    [
      { path: "a.ts", action: "edited", added: 2, removed: 1 },
      { path: "b.ts", action: "added" },
    ],
  );
});
