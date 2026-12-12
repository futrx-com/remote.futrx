import assert from "node:assert/strict";
import { test } from "vitest";
import { providerDisplayLabel } from "@/modules/chat/constants/chat.ts";

test("providerDisplayLabel preserves known provider branding", () => {
  assert.equal(providerDisplayLabel("codex"), "Codex");
  assert.equal(providerDisplayLabel("minimax"), "MiniMax (Codex)");
});

test("providerDisplayLabel names a paired harness's vendor and CLI", () => {
  assert.equal(
    providerDisplayLabel("withclaude-deepseek"),
    "Deepseek (Claude)",
  );
  assert.equal(
    providerDisplayLabel("withcodex-openrouter"),
    "Openrouter (Codex)",
  );
});

test("providerDisplayLabel formats future provider identifiers", () => {
  assert.equal(providerDisplayLabel("future-agent"), "Future Agent");
});
