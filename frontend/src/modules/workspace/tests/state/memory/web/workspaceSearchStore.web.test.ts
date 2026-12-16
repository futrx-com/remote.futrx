import assert from "node:assert/strict";
import { test } from "vitest";
import { searchFilterService } from "@/modules/workspace/services/web/searchFilterService.web.ts";
import { createWorkspaceSearchStore } from "@/modules/workspace/state/memory/web/workspaceSearchStore.web.ts";

test("counts stay on until the last menu releases them", () => {
  const store = createWorkspaceSearchStore({
    filters: searchFilterService.defaults(),
    sort: "relevance",
  });

  const releaseSidebar = store.getState().retainCounts();
  const releasePalette = store.getState().retainCounts();
  assert.equal(store.getState().countsRetained, 2);

  releaseSidebar();
  assert.ok(store.getState().countsRetained > 0, "one menu is still open");

  releaseSidebar();
  assert.equal(
    store.getState().countsRetained,
    1,
    "a repeated release does nothing",
  );

  releasePalette();
  assert.equal(store.getState().countsRetained, 0);
});
