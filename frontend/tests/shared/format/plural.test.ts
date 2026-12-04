import assert from "node:assert/strict";
import test from "node:test";
import { plural } from "@/shared/format/plural.ts";

test("picks the singular only for exactly one", () => {
  assert.equal(plural(1, "run"), "run");
  assert.equal(plural(0, "run"), "runs");
  assert.equal(plural(2, "copy", "copies"), "copies");
});
