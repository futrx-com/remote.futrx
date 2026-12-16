import assert from "node:assert/strict";
import { test } from "vitest";

import { EXTENSION_SLOTS } from "@/modules/applications/constants/web/extensions.web.ts";
import type {
  ExtensionDrawerOptions,
  ExtensionDrawerTarget,
  ExtensionSlotContext,
  ExtensionSlotName,
} from "@/modules/applications/models/extension.ts";
import {
  visibleExtensionContributions,
  visibleExtensionDrawers,
} from "@/modules/applications/services/web/extensionContributionState.web.ts";
import { createExtensionStore } from "@/modules/applications/state/memory/web/extensionStore.web.ts";

const noop = () => {};

function cardContext(applicationId: string): ExtensionSlotContext {
  return {
    slot: EXTENSION_SLOTS.applicationCardActions,
    scope: "project",
    instance: {
      id: `${applicationId}-instance`,
      applicationId,
      name: applicationId,
      scope: "project",
      projectId: "p1",
      containerName: "p1",
      deviceName: `app-${applicationId}`,
      internalPort: 1,
      externalPort: 1,
      bindAddress: "127.0.0.1",
      status: "running",
      createdAt: 0,
      updatedAt: 0,
    },
  };
}

function createRegistry() {
  const store = createExtensionStore();
  return {
    register: store.getState().register,
    setVisibility: store.getState().setVisibility,
    setActiveProject: store.getState().setActiveProject,
    removeApplication: store.getState().removeApplication,
    subscribe: store.subscribe,
    registerDrawer: store.getState().registerDrawer,
    refreshVisibility: store.getState().refreshVisibility,
    visibilityRevision: () => store.getState().visibilityRevision,
    drawers(target?: ExtensionDrawerTarget) {
      const state = store.getState();
      return target
        ? visibleExtensionDrawers(state.drawers, target, state.activeProjectId)
        : state.drawers;
    },
    contributions(slot: ExtensionSlotName, context?: ExtensionSlotContext) {
      const state = store.getState();
      const contributions = state.bySlot.get(slot) ?? [];
      return context
        ? visibleExtensionContributions(
            contributions,
            context,
            state.activeProjectId,
          )
        : contributions;
    },
  };
}

test("contributions render in order, ties keeping registration order", () => {
  const registry = createRegistry();
  registry.register("late", EXTENSION_SLOTS.sidebarHeaderActions, noop, {
    order: 10,
  });
  registry.register("early", EXTENSION_SLOTS.sidebarHeaderActions, noop, {
    order: -5,
  });
  registry.register("first-zero", EXTENSION_SLOTS.sidebarHeaderActions, noop);
  registry.register("second-zero", EXTENSION_SLOTS.sidebarHeaderActions, noop);

  assert.deepEqual(
    registry
      .contributions(EXTENSION_SLOTS.sidebarHeaderActions)
      .map((c) => c.applicationId),
    ["early", "first-zero", "second-zero", "late"],
  );
});

test("an unknown slot is dropped instead of throwing", () => {
  const registry = createRegistry();
  const dispose = registry.register("mysql", "sidebar.nowhere", noop);

  assert.equal(typeof dispose, "function");
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.sidebarHeaderActions).length,
    0,
    "a dropped contribution is not a change",
  );
});

test("a `when` predicate scopes a contribution to its own application's cards", () => {
  const registry = createRegistry();
  registry.register("mysql", EXTENSION_SLOTS.applicationCardActions, noop, {
    when: (context) => context.instance?.applicationId === "mysql",
  });

  assert.equal(
    registry.contributions(
      EXTENSION_SLOTS.applicationCardActions,
      cardContext("mysql"),
    ).length,
    1,
  );
  assert.equal(
    registry.contributions(
      EXTENSION_SLOTS.applicationCardActions,
      cardContext("redis"),
    ).length,
    0,
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.applicationCardActions).length,
    1,
    "without a context the predicate cannot be evaluated, so nothing is filtered",
  );
});

test("a throwing predicate hides only its own contribution", () => {
  const registry = createRegistry();
  registry.register("broken", EXTENSION_SLOTS.applicationCardActions, noop, {
    when: () => {
      throw new Error("boom");
    },
  });
  registry.register("healthy", EXTENSION_SLOTS.applicationCardActions, noop);

  assert.deepEqual(
    registry
      .contributions(
        EXTENSION_SLOTS.applicationCardActions,
        cardContext("mysql"),
      )
      .map((c) => c.applicationId),
    ["healthy"],
  );
});

test("disposing removes a contribution once and notifies subscribers", () => {
  const registry = createRegistry();
  let changes = 0;
  registry.subscribe(() => {
    changes++;
  });

  const dispose = registry.register(
    "mysql",
    EXTENSION_SLOTS.applicationsPanel,
    noop,
  );
  assert.equal(changes, 1);

  dispose();
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.applicationsPanel).length,
    0,
  );
  assert.equal(changes, 2);

  dispose();
  assert.equal(changes, 2, "a second dispose is a no-op");
});

test("removeApplication drops every contribution from one application and leaves others", () => {
  const registry = createRegistry();
  registry.register("mysql", EXTENSION_SLOTS.sidebarHeaderActions, noop);
  registry.register("mysql", EXTENSION_SLOTS.applicationsPanel, noop);
  registry.register("redis", EXTENSION_SLOTS.applicationsPanel, noop);

  registry.removeApplication("mysql");

  assert.equal(
    registry.contributions(EXTENSION_SLOTS.sidebarHeaderActions).length,
    0,
  );
  assert.deepEqual(
    registry
      .contributions(EXTENSION_SLOTS.applicationsPanel)
      .map((c) => c.applicationId),
    ["redis"],
  );
});

test("contribution ids are unique per application so slots can key on them", () => {
  const registry = createRegistry();
  registry.register("mysql", EXTENSION_SLOTS.applicationsPanel, noop);
  registry.register("mysql", EXTENSION_SLOTS.applicationsPanel, noop);

  const ids = registry
    .contributions(EXTENSION_SLOTS.applicationsPanel)
    .map((c) => c.id);
  assert.deepEqual(ids, ["mysql#1", "mysql#2"]);
});

// ---- install scope ---------------------------------------------------------

function chatContext(projectId?: string): ExtensionSlotContext {
  return { slot: EXTENSION_SLOTS.chatHeaderActions, chatId: "c1", projectId };
}

const sidebarContext: ExtensionSlotContext = {
  slot: EXTENSION_SLOTS.sidebarHeaderActions,
};

function registryWith(
  applicationId: string,
  visibility: { global: boolean; projectIds: string[] },
) {
  const registry = createRegistry();
  registry.setVisibility(applicationId, visibility);
  registry.register(applicationId, EXTENSION_SLOTS.chatHeaderActions, noop);
  registry.register(applicationId, EXTENSION_SLOTS.sidebarHeaderActions, noop);
  return registry;
}

test("a globally installed extension renders on every surface", () => {
  const registry = registryWith("global-app", { global: true, projectIds: [] });

  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p1"))
      .length,
    1,
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p2"))
      .length,
    1,
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.sidebarHeaderActions, sidebarContext)
      .length,
    1,
  );
});

test("a project extension renders in its own project's chat and nowhere else", () => {
  const registry = registryWith("project-app", {
    global: false,
    projectIds: ["p1"],
  });
  registry.setActiveProject("p1");

  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p1"))
      .length,
    1,
    "its own project",
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p2"))
      .length,
    0,
    "another project's surface, while its own is open",
  );
  assert.equal(
    registry.contributions(
      EXTENSION_SLOTS.chatHeaderActions,
      chatContext(undefined),
    ).length,
    1,
    "a project-less surface, while its own project is open",
  );
});

// Working elsewhere puts a project's extension away completely — including on
// that project's own sidebar row, which stays visible from other projects.
test("a project extension disappears entirely when working in another project", () => {
  const registry = registryWith("project-app", {
    global: false,
    projectIds: ["p1"],
  });
  const onOwnProjectSurface = () =>
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p1"))
      .length;

  registry.setActiveProject("p1");
  assert.equal(onOwnProjectSurface(), 1, "while inside p1");

  registry.setActiveProject("p2");
  assert.equal(onOwnProjectSurface(), 0, "p1's own surface, seen from p2");

  registry.setActiveProject(null);
  assert.equal(
    onOwnProjectSurface(),
    0,
    "p1's own surface, with no project open",
  );
});

test("a project extension is gated by the project the user is working in", () => {
  const registry = registryWith("project-app", {
    global: false,
    projectIds: ["p1"],
  });
  const sidebar = () =>
    registry.contributions(EXTENSION_SLOTS.sidebarHeaderActions, sidebarContext)
      .length;

  assert.equal(sidebar(), 0, "no project open yet");

  registry.setActiveProject("p1");
  assert.equal(sidebar(), 1, "working inside the project that installed it");

  registry.setActiveProject("p2");
  assert.equal(sidebar(), 0, "switched to another project");

  registry.setActiveProject(null);
  assert.equal(sidebar(), 0, "left every project");
});

test("an explicitly global surface is never reached by a project install", () => {
  const registry = createRegistry();
  registry.setVisibility("project-app", { global: false, projectIds: ["p1"] });
  registry.register("project-app", EXTENSION_SLOTS.applicationsPanel, noop);
  registry.setActiveProject("p1");

  assert.equal(
    registry.contributions(EXTENSION_SLOTS.applicationsPanel, {
      slot: EXTENSION_SLOTS.applicationsPanel,
      scope: "global",
    }).length,
    0,
    "the server-wide Applications page",
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.applicationsPanel, {
      slot: EXTENSION_SLOTS.applicationsPanel,
      scope: "project",
      projectId: "p1",
    }).length,
    1,
    "the project's own Applications page",
  );
});

test("an extension installed both globally and in a project renders everywhere", () => {
  const registry = registryWith("both", { global: true, projectIds: ["p1"] });

  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p2"))
      .length,
    1,
  );
});

test("re-recording visibility re-scopes contributions already registered", () => {
  const registry = createRegistry();
  registry.setActiveProject("p1");
  registry.setVisibility("app", { global: true, projectIds: [] });
  registry.register("app", EXTENSION_SLOTS.chatHeaderActions, noop);
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p2"))
      .length,
    1,
  );

  // Uninstalled globally, still installed in p1: the same contribution narrows.
  registry.setVisibility("app", { global: false, projectIds: ["p1"] });
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p2"))
      .length,
    0,
  );
  assert.equal(
    registry.contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p1"))
      .length,
    1,
  );
});

test("two extensions in one slot render in order regardless of load order", () => {
  const registry = createRegistry();
  registry.setVisibility("sandbox", { global: true, projectIds: [] });
  registry.setVisibility("playground", { global: true, projectIds: [] });
  // Sandbox loads first but orders itself after the playground.
  registry.register("sandbox", EXTENSION_SLOTS.chatHeaderActions, noop, {
    order: -99,
  });
  registry.register("playground", EXTENSION_SLOTS.chatHeaderActions, noop, {
    order: -100,
  });

  assert.deepEqual(
    registry
      .contributions(EXTENSION_SLOTS.chatHeaderActions, chatContext("p1"))
      .map((c) => c.applicationId),
    ["playground", "sandbox"],
  );
});

test("project settings contributions follow installation scope and disappear on removal", () => {
  const registry = createRegistry();
  registry.setActiveProject("p1");
  registry.setVisibility("addon", { global: false, projectIds: ["p1"] });
  registry.register("addon", EXTENSION_SLOTS.projectSettingsPanel, noop);
  const slot = EXTENSION_SLOTS.projectSettingsPanel;
  assert.equal(
    registry.contributions(slot, { slot, scope: "project", projectId: "p1" })
      .length,
    1,
  );
  assert.equal(
    registry.contributions(slot, { slot, scope: "project", projectId: "p2" })
      .length,
    0,
  );
  registry.removeApplication("addon");
  assert.equal(
    registry.contributions(slot, { slot, scope: "project", projectId: "p1" })
      .length,
    0,
  );
});

function drawer(
  id: string,
  options: Partial<ExtensionDrawerOptions> = {},
): ExtensionDrawerOptions {
  return { id, title: id, icon: "<svg/>", mount: noop, ...options };
}

test("a drawer is registered with defaults, ordered, and removed by its disposer", () => {
  const registry = createRegistry();
  registry.registerDrawer("terminal", drawer("late", { order: 5 }));
  const dispose = registry.registerDrawer(
    "terminal",
    drawer("shell", { title: "Terminal" }),
  );

  assert.deepEqual(
    registry.drawers().map((entry) => entry.id),
    ["terminal-shell", "terminal-late"],
  );
  const shell = registry.drawers()[0];
  assert.equal(
    shell.label,
    "Terminal",
    "the toggle is named after the title unless told otherwise",
  );
  assert.equal(shell.defaultWidth, 560);
  assert.equal(shell.minWidth, 420);

  dispose();
  dispose();
  assert.deepEqual(
    registry.drawers().map((entry) => entry.id),
    ["terminal-late"],
  );
});

test("a drawer's default width is never below its minimum", () => {
  const registry = createRegistry();
  registry.registerDrawer(
    "terminal",
    drawer("shell", { defaultWidth: 300, minWidth: 480 }),
  );
  assert.equal(registry.drawers()[0].defaultWidth, 480);
});

test("a drawer id that cannot name a DOM element is dropped instead of throwing", () => {
  const registry = createRegistry();
  for (const id of [
    "",
    "Shell",
    "a b",
    "a_b",
    "-a",
    "a-",
    "a--b",
    "a.b",
    "a/b",
  ]) {
    assert.equal(
      typeof registry.registerDrawer("terminal", drawer(id)),
      "function",
      id,
    );
  }
  assert.equal(registry.drawers().length, 0);
});

test("registering the same drawer twice keeps the first, and the second disposer is inert", () => {
  const registry = createRegistry();
  registry.registerDrawer("terminal", drawer("shell", { title: "First" }));
  const disposeSecond = registry.registerDrawer(
    "terminal",
    drawer("shell", { title: "Second" }),
  );

  assert.deepEqual(
    registry.drawers().map((entry) => entry.title),
    ["First"],
  );
  disposeSecond();
  assert.equal(
    registry.drawers().length,
    1,
    "the duplicate's disposer must not remove the original",
  );
});

test("a project install's drawer shows only in that project's chats", () => {
  const registry = createRegistry();
  registry.setVisibility("terminal", { global: false, projectIds: ["p1"] });
  registry.registerDrawer("terminal", drawer("shell"));

  registry.setActiveProject("p1");
  assert.equal(registry.drawers({ chatId: "c1", projectId: "p1" }).length, 1);
  registry.setActiveProject("p2");
  assert.equal(registry.drawers({ chatId: "c2", projectId: "p2" }).length, 0);
  registry.setActiveProject(null);
  assert.equal(registry.drawers({ chatId: "c3" }).length, 0);
});

test("a drawer follows its application being installed in another project later", () => {
  const registry = createRegistry();
  registry.setVisibility("terminal", { global: false, projectIds: ["p1"] });
  registry.registerDrawer("terminal", drawer("shell"));
  registry.setActiveProject("p2");
  assert.equal(registry.drawers({ chatId: "c2", projectId: "p2" }).length, 0);

  registry.setVisibility("terminal", {
    global: false,
    projectIds: ["p1", "p2"],
  });
  assert.equal(registry.drawers({ chatId: "c2", projectId: "p2" }).length, 1);
});

test("a drawer's `when` decides per chat, and one that throws hides only itself", () => {
  const registry = createRegistry();
  registry.registerDrawer(
    "terminal",
    drawer("shell", { when: (target) => Boolean(target.projectId) }),
  );
  registry.registerDrawer(
    "broken",
    drawer("pane", {
      when: () => {
        throw new Error("boom");
      },
    }),
  );
  registry.registerDrawer("healthy", drawer("pane"));

  assert.deepEqual(
    registry
      .drawers({ chatId: "c1", projectId: "p1" })
      .map((entry) => entry.id),
    ["terminal-shell", "healthy-pane"],
  );
  assert.deepEqual(
    registry.drawers({ chatId: "c2" }).map((entry) => entry.id),
    ["healthy-pane"],
  );
});

test("removing an application removes its drawers and leaves the others", () => {
  const registry = createRegistry();
  registry.registerDrawer("terminal", drawer("shell"));
  registry.registerDrawer("other", drawer("pane"));

  registry.removeApplication("terminal");
  assert.deepEqual(
    registry.drawers().map((entry) => entry.id),
    ["other-pane"],
  );
});

test("refreshVisibility coalesces a burst into one store change after the current task", async () => {
  const registry = createRegistry();
  let changes = 0;
  registry.subscribe(() => {
    changes += 1;
  });

  registry.refreshVisibility();
  registry.refreshVisibility();
  assert.equal(changes, 0, "nothing changes while the caller is still running");
  assert.equal(registry.visibilityRevision(), 0);

  await Promise.resolve();
  assert.equal(changes, 1, "a burst is one change");
  assert.equal(registry.visibilityRevision(), 1);

  registry.refreshVisibility();
  await Promise.resolve();
  assert.equal(
    registry.visibilityRevision(),
    2,
    "a later call is a new change",
  );
});

test("a drawer's `when` reads application state that refreshVisibility asks it about again", async () => {
  const registry = createRegistry();
  const repositories = new Set<string>();
  registry.registerDrawer(
    "git-history",
    drawer("history", { when: (target) => repositories.has(target.chatId) }),
  );
  const target = { chatId: "c1", projectId: "p1" };
  assert.deepEqual(registry.drawers(target), []);

  repositories.add("c1");
  registry.refreshVisibility();
  await Promise.resolve();

  assert.equal(registry.visibilityRevision(), 1);
  assert.deepEqual(
    registry.drawers(target).map((entry) => entry.id),
    ["git-history-history"],
  );
});
