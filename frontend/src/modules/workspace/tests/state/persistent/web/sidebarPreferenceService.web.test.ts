import assert from "node:assert/strict";
import { test } from "vitest";
import { STORAGE_KEYS } from "@/core/constants/web/storageKeys.web.ts";
import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/web/sidebarPreferenceService.web.ts";

test("a folded project stays folded after a reload", () => {
  const store = new Map<string, string>();
  (globalThis as { localStorage?: unknown }).localStorage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
  };

  // The user folds "older"; the choice is written out and read back.
  const chosen = { older: true };
  sidebarPreferenceService.setProjectCollapsed("older", true);
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), chosen);

  // Another tab folds a project before this tab reopens "older".
  store.set(STORAGE_KEYS.collapsedProjects, '{"older":true,"other":true}');
  sidebarPreferenceService.setProjectCollapsed("older", false);
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), {
    other: true,
  });

  // Junk in storage falls back to open rather than breaking the sidebar.
  store.set(STORAGE_KEYS.collapsedProjects, "not json");
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), {});
  store.set(STORAGE_KEYS.collapsedProjects, '{"older":"yes"}');
  assert.deepEqual(sidebarPreferenceService.readCollapsedProjects(), {});
});

test("core and application dismissals survive either order and newer releases", () => {
  const store = new Map<string, string>();
  (globalThis as { localStorage?: unknown }).localStorage = {
    getItem: (key: string) => store.get(key) ?? null,
    setItem: (key: string, value: string) => void store.set(key, value),
  };
  for (const legacy of ["release:1", "apps:files@2"]) {
    store.clear();
    store.set(STORAGE_KEYS.dismissedUpdateNotice, legacy);
    if (legacy.startsWith("release:")) {
      sidebarPreferenceService.writeDismissedNotice("apps", "files@2");
    } else {
      sidebarPreferenceService.writeDismissedNotice("core", "1");
    }
    assert.deepEqual(sidebarPreferenceService.readDismissedNotices(), {
      core: "1",
      apps: "files@2",
    });
    sidebarPreferenceService.writeDismissedNotice("core", "2");
    sidebarPreferenceService.writeDismissedNotice("apps", "files@3");
    assert.deepEqual(sidebarPreferenceService.readDismissedNotices(), {
      core: "2",
      apps: "files@3",
    });
  }
});
