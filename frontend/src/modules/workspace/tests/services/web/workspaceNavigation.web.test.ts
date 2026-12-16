import { WORKSPACE_LINK_SCOPE } from "@/core/constants/routes.ts";
import assert from "node:assert/strict";
import { test } from "vitest";
import {
  parseWorkspaceRoute,
  resolveWorkspaceUrl,
  workspaceRoutePath,
} from "@/modules/workspace/services/web/workspaceNavigation.web.ts";

test("chat and settings URLs restore the intended view", () => {
  assert.deepEqual(parseWorkspaceRoute("/chats/abcdef12"), {
    view: "chat",
    chatId: "abcdef12",
    tab: "appearance",
    projectId: null,
    projectTab: "info",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/notifications"), {
    view: "settings",
    chatId: null,
    tab: "notifications",
    projectId: null,
    projectTab: "info",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/audit"), {
    view: "settings",
    chatId: null,
    tab: "audit",
    projectId: null,
    projectTab: "info",
  });
  assert.deepEqual(parseWorkspaceRoute("/settings/unknown"), {
    view: "settings",
    chatId: null,
    tab: "appearance",
    projectId: null,
    projectTab: "info",
  });
  assert.equal(
    workspaceRoutePath(parseWorkspaceRoute("/settings")),
    "/settings/appearance",
  );
  assert.equal(
    workspaceRoutePath(parseWorkspaceRoute("/chats/abcdef12")),
    "/chats/abcdef12",
  );
});

test("current and bookmarked harness settings URLs resolve to the Harnesses tab", () => {
  for (const path of ["/settings/harnesses", "/settings/agents"]) {
    const route = parseWorkspaceRoute(path);
    assert.deepEqual(route, {
      view: "settings",
      chatId: null,
      tab: "harnesses",
      projectId: null,
      projectTab: "info",
    });
    assert.equal(workspaceRoutePath(route), "/settings/harnesses");
  }
});

test("legacy notification query selects the chat", () => {
  assert.equal(parseWorkspaceRoute("/", "?chat=abcdef12").chatId, "abcdef12");
  assert.equal(parseWorkspaceRoute("/", "?chat=invalid").chatId, null);
});

test("legacy and non-canonical workspace URLs are rewritten to their canonical path", () => {
  assert.deepEqual(resolveWorkspaceUrl("/?chat=abcdef12"), {
    route: {
      view: "chat",
      chatId: "abcdef12",
      tab: "appearance",
      projectId: null,
      projectTab: "info",
    },
    canonicalUrl: "/chats/abcdef12",
  });
  assert.equal(
    resolveWorkspaceUrl("/chats/abcdef12/").canonicalUrl,
    "/chats/abcdef12",
  );
  assert.equal(
    resolveWorkspaceUrl("/settings/agents").canonicalUrl,
    "/settings/harnesses",
  );
  assert.equal(
    resolveWorkspaceUrl("/settings/unknown").canonicalUrl,
    "/settings/appearance",
  );
  assert.equal(
    resolveWorkspaceUrl("/settings").canonicalUrl,
    "/settings/appearance",
  );
  assert.equal(resolveWorkspaceUrl("/chats/not-hex").canonicalUrl, "/");
});

test("canonical and unrouted URLs are left alone", () => {
  for (const url of [
    "/",
    "/chats/abcdef12",
    "/settings/appearance",
    "/settings/audit",
    "/projects/p1/settings/secrets",
    "/other",
    "/?token=x",
  ]) {
    assert.equal(resolveWorkspaceUrl(url).canonicalUrl, null, url);
  }
});

test("only workspace links are routed in-app", () => {
  for (const href of [
    "/",
    "/?chat=abcdef12",
    "/chats/abcdef12",
    "/settings",
    "/settings/users",
    "/projects/p1/settings",
    "/projects/p1/settings/info",
  ]) {
    assert.ok(WORKSPACE_LINK_SCOPE.test(href), href);
  }
  for (const href of [
    "/auth/logout",
    "/api/admin/audit/export",
    "/settingsx",
    "/chats",
    "/projects/p1",
    "/projects/p1/containers",
    "https://example.com/",
  ]) {
    assert.ok(!WORKSPACE_LINK_SCOPE.test(href), href);
  }
});

test("project settings URLs select the project and tab, defaulting to Info", () => {
  const route = parseWorkspaceRoute("/projects/my%20app/settings/secrets");
  assert.deepEqual(route, {
    view: "project-settings",
    chatId: null,
    tab: "appearance",
    projectId: "my app",
    projectTab: "secrets",
  });
  assert.equal(
    workspaceRoutePath(route),
    "/projects/my%20app/settings/secrets",
  );
  assert.equal(
    resolveWorkspaceUrl("/projects/p1/settings").canonicalUrl,
    "/projects/p1/settings/info",
  );
  assert.equal(
    resolveWorkspaceUrl("/projects/p1/settings/bogus").canonicalUrl,
    "/projects/p1/settings/info",
  );
  assert.equal(
    resolveWorkspaceUrl("/projects/p1/settings/general/").canonicalUrl,
    "/projects/p1/settings/general",
  );
});
