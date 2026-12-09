import { textFormatService } from "@/core/services/textFormatService.ts";
import assert from "node:assert/strict";
import { test } from "vitest";

test("picks the singular only for exactly one", () => {
  assert.equal(textFormatService.plural(1, "run"), "run");
  assert.equal(textFormatService.plural(0, "run"), "runs");
  assert.equal(textFormatService.plural(2, "copy", "copies"), "copies");
});
