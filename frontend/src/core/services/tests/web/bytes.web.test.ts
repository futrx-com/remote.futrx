import assert from "node:assert/strict";
import { test } from "vitest";
import { formatBytesShort } from "@/core/services/web/bytes.web.ts";

test("formats attachment sizes compactly", () => {
  const compact = (bytes: number) =>
    formatBytesShort(bytes, { byteSeparator: "" });
  assert.equal(compact(980), "980B");
  assert.equal(compact(4300), "4 KB");
  assert.equal(compact(132_120_576), "126.0 MB");
});
