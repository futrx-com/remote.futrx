import assert from "node:assert/strict";
import { test } from "vitest";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import { turnPresentationService as service } from "@/modules/chat/services/turnPresentationService.ts";

const text = (value: string): AssistantMessagePart => ({
  kind: "text",
  text: value,
});
const tool = (name = "Bash"): AssistantMessagePart => ({
  kind: "tool",
  id: name,
  name,
  input: {},
  status: "done",
});
const interaction = (status: string): AssistantMessagePart => ({
  kind: "interaction",
  id: "i",
  method: "m",
  input: {},
  interactionKind: "approval",
  supportsCancellation: false,
  status,
});

test("folds planning and tool calls, keeping the closing reply", () => {
  const parts = [
    text("plan"),
    tool(),
    { kind: "thinking", text: "t" } as AssistantMessagePart,
    tool(),
    text("done"),
    text("more"),
  ];
  assert.deepEqual(service.layout(parts), {
    work: [0, 1, 2, 3],
    reply: [4, 5],
  });
});

test("a plain reply has nothing to fold", () => {
  assert.deepEqual(service.layout([text("hello")]), { work: [], reply: [0] });
});

test("a turn that ended on a tool call folds the whole log", () => {
  assert.deepEqual(service.layout([text("plan"), tool()]), {
    work: [0, 1],
    reply: [],
  });
});

test("never folds pending interactions, questions, or turn failures", () => {
  const parts = [
    interaction("pending"),
    tool("AskUserQuestion"),
    tool(),
    { kind: "turn-status", status: "failed" } as AssistantMessagePart,
  ];
  assert.deepEqual(service.layout(parts), { work: [2], reply: [0, 1, 3] });
});

test("resolved interactions fold with the rest of the log", () => {
  assert.deepEqual(service.layout([interaction("resolved"), text("ok")]), {
    work: [0],
    reply: [1],
  });
});

test("formats durations the way the turn header reads them", () => {
  assert.equal(service.duration(7_400), "7s");
  assert.equal(service.duration(699_000), "11m 39s");
  assert.equal(service.duration(120_000), "2m");
  assert.equal(service.duration(7_500_000), "2h 5m");
});

test("does not invent a duration it cannot measure", () => {
  assert.equal(
    service.workedLabel(undefined, 5_000, 3),
    "Worked through 3 steps",
  );
  assert.equal(service.workedLabel(1_000, 1_200, 1), "Worked through 1 step");
  assert.equal(service.workedLabel(1_000, 700_000, 4), "Worked for 11m 39s");
});
