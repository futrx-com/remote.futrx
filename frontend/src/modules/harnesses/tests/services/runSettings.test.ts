import assert from "node:assert/strict";
import { test } from "vitest";
import { runSettings } from "../../services/runSettings.ts";
import type { RunField } from "../../models/options.ts";

const search: RunField = {
  id: "tools.web_search",
  label: "Search",
  description: "",
  type: "bool",
};
test("disabling search is different from inheriting the CLI default", () => {
  const saved = {};
  const disabled = runSettings.edit(saved, search, "false");
  assert.deepEqual(disabled, { "tools.web_search": false });
  assert.ok(runSettings.changed(saved, disabled));
  assert.deepEqual(runSettings.edit(disabled, search, ""), saved);
  assert.deepEqual(saved, {});
});
test("edits preserve sibling values and keep numeric choices as strings", () => {
  const wait = { ...search, id: "wait", type: "choice" as const };
  const budget = { ...search, id: "budget", type: "number" as const };
  const saved = runSettings.edit({}, wait, "0");
  const draft = runSettings.edit(saved, budget, "3.50");
  assert.deepEqual(draft, { wait: "0", budget: 3.5 });
  assert.deepEqual(saved, { wait: "0" });
  assert.ok(!runSettings.changed(runSettings.edit(draft, budget, ""), saved));
  assert.ok(runSettings.changed({}, draft));
});
