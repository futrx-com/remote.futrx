import assert from "node:assert/strict";
import { test } from "node:test";

import { dayName, fileSize } from "#core/services/format.ts";

test("days near today have names", () => {
  const now = new Date(2026, 4, 5, 9);
  assert.equal(dayName(new Date(2026, 4, 5, 23), now), "Today");
  assert.equal(dayName(new Date(2026, 4, 4, 1), now), "Yesterday");
  assert.equal(dayName(new Date(2026, 4, 6, 1), now), "Tomorrow");
  assert.match(dayName(new Date(2025, 4, 5), now), /2025/);
});

test("file sizes are short", () => {
  assert.equal(fileSize(0), "0 B");
  assert.equal(fileSize(1500), "1.5 KB");
  assert.equal(fileSize(33_400_935), "33 MB");
});
