import assert from "node:assert/strict";
import { test } from "vitest";
import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/sidebarPreferenceService.ts";

test("a folded project stays folded after a reload", () => {
  const store = new Map<string, string>();
  (globalThis as { localStorage?: unknown }).localStorage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
  };

  // The user folds "older"; the choice is written out and read back.
  const chosen = { older: true };
  sidebarPreferenceService.writeCollapsedProjects(chosen);
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), chosen);

  // Junk in storage falls back to open rather than breaking the sidebar.
  store.set(STORAGE_KEYS.collapsedProjects, "not json");
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), {});
  store.set(STORAGE_KEYS.collapsedProjects, '{"older":"yes"}');
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), {});
});
