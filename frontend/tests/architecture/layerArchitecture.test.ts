// Fails CI when the layer rules in layerRules.ts are broken. Run
// `npm run check:architecture` for a readable report of the same checks.
import assert from "node:assert/strict";
import { test } from "vitest";
import { compareWithBaseline, layoutProblems } from "./layerRules.ts";

test("every module has every layer and nothing else", async () => {
  assert.deepEqual(await layoutProblems(), []);
});

test("layer rules hold, apart from the frozen baseline", async () => {
  const { added, fixed } = await compareWithBaseline();
  assert.deepEqual(added, [], "new layer violations");
  assert.deepEqual(
    fixed,
    [],
    "fixed violations: remove them from tests/architecture/architecture-baseline.json",
  );
});
