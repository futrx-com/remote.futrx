import assert from "node:assert/strict";
import test from "node:test";
import { parseWorkspaceRoute, workspaceRoutePath } from "../../../src/state/context/workspaceNavigation.ts";

test("chat and settings URLs restore the intended view", () => {
  assert.deepEqual(parseWorkspaceRoute("/chats/abcdef12"), {
    view: "chat", chatId: "abcdef12", tab: "appearance",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/notifications"), {
    view: "settings", chatId: null, tab: "notifications",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/audit"), {
    view: "settings", chatId: null, tab: "audit",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/unknown"), {
    view: "settings", chatId: null, tab: "appearance",
  });
  assert.equal(workspaceRoutePath(parseWorkspaceRoute("/settings")), "/settings");
  assert.equal(workspaceRoutePath(parseWorkspaceRoute("/chats/abcdef12")), "/chats/abcdef12");
});

test("current and bookmarked harness settings URLs resolve to the Harnesses tab", () => {
  for (const path of ["/settings/harnesses", "/settings/agents"]) {
    const route = parseWorkspaceRoute(path);
    assert.deepEqual(route, { view: "settings", chatId: null, tab: "harnesses" });
    assert.equal(workspaceRoutePath(route), "/settings/harnesses");
  }
});

test("legacy notification query selects the chat", () => {
  assert.equal(parseWorkspaceRoute("/", "?chat=abcdef12").chatId, "abcdef12");
  assert.equal(parseWorkspaceRoute("/", "?chat=invalid").chatId, null);
});
