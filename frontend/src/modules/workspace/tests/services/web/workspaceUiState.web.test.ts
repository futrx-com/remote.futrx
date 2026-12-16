import assert from "node:assert/strict";
import { test } from "vitest";
import { workspaceUiState } from "@/modules/workspace/services/web/workspaceUiState.web.ts";

test("sidebar and create-project overlays open and close", () => {
  const initial = workspaceUiState.createInitial();
  assert.deepEqual(initial, { sidebarOpen: false, createProjectOpen: false });

  const open = workspaceUiState.reduce(initial, { type: "open-sidebar" });
  assert.equal(open.sidebarOpen, true);
  assert.equal(
    workspaceUiState.reduce(open, { type: "close-sidebar" }).sidebarOpen,
    false,
  );

  const modalOpen = workspaceUiState.reduce(open, {
    type: "open-create-project",
  });
  assert.equal(modalOpen.createProjectOpen, true);
  assert.equal(
    workspaceUiState.reduce(modalOpen, { type: "close-create-project" })
      .createProjectOpen,
    false,
  );
});

test("closing an already closed sidebar keeps the same state object", () => {
  const initial = workspaceUiState.createInitial();
  assert.equal(
    workspaceUiState.reduce(initial, { type: "close-sidebar" }),
    initial,
  );
});
