import { timeFormatService } from "@/core/services/web/timeFormatService.web.ts";
import assert from "node:assert/strict";
import { test } from "vitest";

test("formats update age with the existing rounded boundaries", () => {
  const now = 1_000_000;

  assert.equal(
    timeFormatService.formatUpdateRelativeTime(996, now),
    "just now",
  );
  assert.equal(
    timeFormatService.formatUpdateRelativeTime(995, now),
    "5 seconds ago",
  );
  assert.equal(
    timeFormatService.formatUpdateRelativeTime(940, now),
    "1 minute ago",
  );
  assert.equal(
    timeFormatService.formatUpdateRelativeTime(880, now),
    "2 minutes ago",
  );
  assert.equal(
    timeFormatService.formatUpdateRelativeTime(1_005, now),
    "just now",
  );
});
