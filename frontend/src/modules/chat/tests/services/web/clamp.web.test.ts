import assert from "node:assert/strict";
import { test } from "vitest";
import { clamp } from "@/modules/chat/services/web/clamp.web.ts";

test("keeps a value within the range, and the minimum wins over a smaller maximum", () => {
  assert.equal(clamp(500, 360, 1100), 500);
  assert.equal(clamp(200, 360, 1100), 360);
  assert.equal(clamp(2000, 360, 1100), 1100);
  assert.equal(clamp(500, 420, 300), 420);
});
