import assert from "node:assert/strict";
import { onTestFinished, test } from "vitest";

import { fileOpenerStore } from "@/core/state/memory/web/fileOpenerStore.web.ts";
import { resolveFileOpener } from "@/core/services/web/resolveFileOpener.web.ts";
import { applicationsApi } from "@/modules/applications/transport/http/web/applicationsApi.web.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/web/extensions.web.ts";
import type { AppUIExtension } from "@/modules/applications/models/application.ts";
import type {
  ExtensionApi,
  ExtensionRegistry,
} from "@/modules/applications/models/extension.ts";
import { extensionEventService } from "@/core/state/memory/web/extensionEvents.web.ts";
import { createExtensionStore } from "@/modules/applications/state/memory/web/extensionStore.web.ts";
import {
  ExtensionHost,
  type LoadEntryModule,
} from "@/modules/applications/state/memory/web/extensionHost.web.ts";

type Listener = () => void;

/**
 * The host reads `document` the way production code does, so the listener it
 * registers is observable only through a stand-in installed for the case.
 */
function installDocument() {
  let visibility: DocumentVisibilityState = "visible";
  const listeners = new Map<string, Listener[]>();
  const invoke = (
    listener: EventListenerOrEventListenerObject,
    type: string,
  ) =>
    typeof listener === "function"
      ? () => listener(new Event(type))
      : () => listener.handleEvent(new Event(type));
  const handlers = new Map<EventListenerOrEventListenerObject, Listener>();

  const fakeDocument = {
    get visibilityState() {
      return visibility;
    },
    addEventListener: (
      type: string,
      listener: EventListenerOrEventListenerObject,
    ) => {
      const handler = invoke(listener, type);
      handlers.set(listener, handler);
      listeners.set(type, [...(listeners.get(type) ?? []), handler]);
    },
    removeEventListener: (
      type: string,
      listener: EventListenerOrEventListenerObject,
    ) => {
      const handler = handlers.get(listener);
      listeners.set(
        type,
        (listeners.get(type) ?? []).filter(
          (candidate) => candidate !== handler,
        ),
      );
    },
  } as unknown as Document;

  const previous = Object.getOwnPropertyDescriptor(globalThis, "document");
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    writable: true,
    value: fakeDocument,
  });
  onTestFinished(() => {
    if (previous) Object.defineProperty(globalThis, "document", previous);
    else Reflect.deleteProperty(globalThis, "document");
  });

  return {
    listenerCount: (type: string) => listeners.get(type)?.length ?? 0,
    setVisibility: (value: DocumentVisibilityState) => {
      visibility = value;
    },
    dispatch: (type: string) => {
      for (const listener of [...(listeners.get(type) ?? [])]) listener();
    },
  };
}

/** Answers `GET /api/applications/ui` from a script of successive replies. */
function serveExtensions(replies: (AppUIExtension[] | Error)[]): {
  calls: number;
} {
  const original = applicationsApi.uiExtensions;
  const state = { calls: 0 };
  applicationsApi.uiExtensions = async () => {
    const reply = replies[Math.min(state.calls, replies.length - 1)];
    state.calls += 1;
    if (reply instanceof Error) throw reply;
    return reply ?? [];
  };
  onTestFinished(() => {
    applicationsApi.uiExtensions = original;
  });
  return state;
}

function createRegistry() {
  const store = createExtensionStore();
  const registry: ExtensionRegistry = {
    register: (...args) => store.getState().register(...args),
    registerDrawer: (...args) => store.getState().registerDrawer(...args),
    setVisibility: (...args) => store.getState().setVisibility(...args),
    removeApplication: (...args) => store.getState().removeApplication(...args),
    refreshVisibility: () => store.getState().refreshVisibility(),
  };
  return {
    registry,
    panelContributions: () =>
      store.getState().bySlot.get(EXTENSION_SLOTS.applicationsPanel) ?? [],
    drawers: () => store.getState().drawers,
  };
}

function helloExtension(global = true): AppUIExtension {
  return {
    application: {
      id: "hello-remote",
      name: "Hello Remote",
      scopes: ["global"],
      port: { internal: 0, defaultExternal: 0, protocol: "" },
      ui: { entry: "scripts/main.js" },
    },
    global,
    projectIds: [],
  };
}

/**
 * Stands in for an application's `ui/scripts/main.js`: it contributes one panel and
 * one event handler, which is what "the extension is loaded" means from the
 * outside.
 */
function entryModuleLoader(): {
  load: LoadEntryModule;
  urls: string[];
  events: string[];
} {
  const urls: string[] = [];
  const events: string[] = [];
  const load: LoadEntryModule = async (url) => {
    urls.push(url);
    return {
      default: (remote: ExtensionApi) => {
        remote.ui.register(remote.slots.applicationsPanel, () => {});
        remote.ui.registerDrawer({
          id: "panel",
          title: "Panel",
          icon: "",
          mount: () => {},
        });
        remote.events.on("upload.completed", () => {
          events.push(remote.application.id);
        });
      },
    };
  };
  return { load, urls, events };
}

/**
 * Lets every pending microtask settle. A sync is fetch -> reconcile -> import
 * -> activate with no timers in between, so one turn of the event loop is the
 * whole of it, and awaiting `sync()` again would start a second one.
 */
function settled(): Promise<void> {
  return new Promise((resolve) => setImmediate(resolve));
}

function emitUploadCompleted(): void {
  extensionEventService.emit("upload.completed", {
    chatId: "chat-1",
    fileName: "notes.txt",
    directory: "/workspace/.uploads",
    path: "/workspace/.uploads/notes.txt",
    size: 1,
    claim: () => {},
  });
}

test("watching syncs immediately and loads the installed extension", async () => {
  const browser = installDocument();
  const served = serveExtensions([[helloExtension()]]);
  const { registry, panelContributions } = createRegistry();
  const entry = entryModuleLoader();
  const host = new ExtensionHost(registry, entry.load);

  const stopWatching = host.watch();
  await settled();

  assert.equal(served.calls, 1);
  assert.deepEqual(entry.urls, [
    "/api/applications/catalog/hello-remote/ui/scripts/main.js",
  ]);
  assert.equal(panelContributions().length, 1);
  assert.equal(browser.listenerCount("visibilitychange"), 1);

  stopWatching();
});

test("returning to the foreground drops an extension uninstalled elsewhere", async () => {
  const browser = installDocument();
  serveExtensions([[helloExtension()], []]);
  const { registry, panelContributions, drawers } = createRegistry();
  const entry = entryModuleLoader();
  const host = new ExtensionHost(registry, entry.load);

  const stopWatching = host.watch();
  await settled();
  assert.equal(panelContributions().length, 1);
  assert.deepEqual(
    drawers().map((drawer) => drawer.id),
    ["hello-remote-panel"],
  );

  browser.dispatch("visibilitychange");
  await settled();

  assert.equal(panelContributions().length, 0);
  assert.equal(drawers().length, 0, "its drawer goes with it");
  emitUploadCompleted();
  assert.deepEqual(entry.events, [], "its event handlers go with it");

  stopWatching();
});

test("a hidden tab does not sync", async () => {
  const browser = installDocument();
  const served = serveExtensions([[helloExtension()]]);
  const { registry } = createRegistry();
  const host = new ExtensionHost(registry, entryModuleLoader().load);

  const stopWatching = host.watch();
  await settled();

  browser.setVisibility("hidden");
  browser.dispatch("visibilitychange");
  await settled();

  assert.equal(served.calls, 1, "only the sync that started the watch ran");

  stopWatching();
});

test("disposing stops watching", async () => {
  const browser = installDocument();
  const served = serveExtensions([[helloExtension()]]);
  const { registry } = createRegistry();
  const host = new ExtensionHost(registry, entryModuleLoader().load);

  const stopWatching = host.watch();
  await settled();

  stopWatching();
  browser.dispatch("visibilitychange");
  await settled();

  assert.equal(browser.listenerCount("visibilitychange"), 0);
  assert.equal(served.calls, 1);
});

test("re-syncing an unchanged catalog neither re-imports nor re-registers", async () => {
  const browser = installDocument();
  serveExtensions([[helloExtension()]]);
  const { registry, panelContributions } = createRegistry();
  const entry = entryModuleLoader();
  const host = new ExtensionHost(registry, entry.load);

  const stopWatching = host.watch();
  await settled();
  browser.dispatch("visibilitychange");
  await settled();
  browser.dispatch("visibilitychange");
  await settled();

  assert.equal(entry.urls.length, 1);
  assert.equal(panelContributions().length, 1);

  stopWatching();
});

test("a failed extension list leaves what is loaded alone", async () => {
  installDocument();
  serveExtensions([[helloExtension()], new Error("offline")]);
  const { registry, panelContributions } = createRegistry();
  const host = new ExtensionHost(registry, entryModuleLoader().load);

  await host.sync();
  await host.sync();

  assert.equal(panelContributions().length, 1);
});

test("loaded extensions see replaced and removed installations without reactivation", async () => {
  const first = {
    ...helloExtension(false),
    application: {
      ...helloExtension(false).application,
      backend: {},
      web: { port: 8400, subdomain: "code" },
    },
    projectIds: ["p1"],
    backends: [
      { instanceId: "old", scope: "project" as const, projectId: "p1" },
    ],
  };
  const replacement = {
    ...first,
    application: {
      ...first.application,
      web: { port: 8400, subdomain: "editor" },
    },
    backends: [{ ...first.backends[0], instanceId: "new" }],
  };
  serveExtensions([[first], [replacement], []]);
  let remote!: ExtensionApi;
  let activations = 0;
  const { registry } = createRegistry();
  const host = new ExtensionHost(registry, async () => ({
    default(api) {
      remote = api;
      activations++;
      api.files.registerOpener(
        ({ projectId }) =>
          api.backend.instances.find((item) => item.projectId === projectId)
            ?.instanceId ?? null,
      );
    },
  }));
  const fileUrl = () =>
    resolveFileOpener(fileOpenerStore.getState().forProject("p1"), {
      cwd: "/workspace",
      path: "/workspace/file",
    });
  await host.sync();
  assert.equal(remote.backend.instances[0].instanceId, "old");
  assert.equal(remote.application.web?.subdomain, "code");
  assert.equal(remote.backend.available, true);
  assert.equal(fileUrl(), "old");
  const revision = fileOpenerStore.getState().revision;
  await host.sync();
  assert.equal(activations, 1);
  assert.equal(remote.backend.instances[0].instanceId, "new");
  assert.equal(remote.application.web?.subdomain, "editor");
  assert.equal(fileUrl(), "new");
  assert.ok(fileOpenerStore.getState().revision > revision);
  assert.equal(
    remote.backend.url("health", { projectId: "p1" }),
    "/api/projects/p1/applications/new/backend/health",
  );
  await host.sync();
  assert.deepEqual(remote.backend.instances, []);
  assert.equal(remote.backend.available, false);
  assert.equal(fileUrl(), null);
});

test("apps can register a launcher-only surface and dispose it", async () => {
  installDocument();
  serveExtensions([[helloExtension()]]);
  const { registry, drawers } = createRegistry();
  let dispose!: () => void;
  const host = new ExtensionHost(registry, async () => ({
    default(remote) {
      dispose = remote.ui.registerSurface({
        id: "notes",
        title: "Notes",
        icon: "",
        mount() {},
        when: ({ projectId }) => !!projectId,
      });
    },
  }));
  await host.sync();
  assert.equal(drawers().length, 1);
  assert.equal(drawers()[0].surfaceOnly, true);
  assert.equal(drawers()[0].label, "Notes");
  dispose();
  assert.equal(drawers().length, 0);
});
