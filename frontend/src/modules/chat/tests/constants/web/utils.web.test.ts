import assert from "node:assert/strict";
import { test } from "vitest";
import {
  DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS,
  READ_TOOL_OUTPUT_PREVIEW_CHARS,
} from "@/modules/chat/constants/chat.ts";
import { toolCallPresentation } from "@/modules/chat/services/web/toolCallPresentation.web.ts";

test("tool output expansion follows each renderer preview limit", () => {
  assert.equal(
    toolCallPresentation.toolOutputPreviewLimit("Read"),
    READ_TOOL_OUTPUT_PREVIEW_CHARS,
  );
  assert.equal(
    toolCallPresentation.toolOutputPreviewLimit("Bash"),
    DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS,
  );
  assert.equal(
    toolCallPresentation.toolOutputPreviewLimit("Grep"),
    DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS,
  );
  assert.equal(
    toolCallPresentation.toolOutputPreviewLimit("future-tool"),
    DEFAULT_TOOL_OUTPUT_PREVIEW_CHARS,
  );
  assert.equal(toolCallPresentation.toolOutputPreviewLimit("Edit"), null);
  assert.equal(toolCallPresentation.toolOutputPreviewLimit("MultiEdit"), null);
  assert.equal(toolCallPresentation.toolOutputPreviewLimit("Write"), null);
});
