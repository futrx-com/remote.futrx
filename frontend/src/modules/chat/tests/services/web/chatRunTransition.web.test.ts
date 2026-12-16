import assert from "node:assert/strict";
import { test } from "vitest";
import { chatRunFinished } from "@/modules/chat/services/web/chatRunTransition.web.ts";

test("a run finishes when the same chat goes from streaming to ready", () => {
  assert.equal(
    chatRunFinished(
      { chatId: "c1", status: "streaming" },
      { chatId: "c1", status: "ready" },
    ),
    true,
  );
});

test("opening a chat is not a finished run, even one that loads ready", () => {
  assert.equal(chatRunFinished(null, { chatId: "c1", status: "ready" }), false);
  assert.equal(
    chatRunFinished(
      { chatId: "c1", status: "loading" },
      { chatId: "c1", status: "ready" },
    ),
    false,
  );
});

test("switching away from a streaming chat does not finish its run", () => {
  assert.equal(
    chatRunFinished(
      { chatId: "c1", status: "streaming" },
      { chatId: "c2", status: "ready" },
    ),
    false,
  );
});

test("staying ready, or a chat failing to load, is not a finished run", () => {
  assert.equal(
    chatRunFinished(
      { chatId: "c1", status: "ready" },
      { chatId: "c1", status: "ready" },
    ),
    false,
  );
  assert.equal(
    chatRunFinished(
      { chatId: "c1", status: "streaming" },
      { chatId: "c1", status: "error" },
    ),
    false,
  );
});
