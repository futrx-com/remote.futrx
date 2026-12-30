import assert from "node:assert/strict";
import { test } from "node:test";

import { nextTime } from "#modules/notifications/services/times.ts";

test("a new time is new, and on the same day", () => {
  assert.equal(nextTime([]), "09:00");
  assert.equal(nextTime(["18:00", "09:00"]), "20:00");
  assert.equal(nextTime(["23:30"]), "23:45");
  assert.equal(nextTime(["23:45"]), "23:30");
});
