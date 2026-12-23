import assert from "node:assert/strict";
import { test, vi } from "vitest";
import { BUSY_CATALOG_RETRY_MS } from "@/core/constants/harnessCapabilityCatalog.ts";
import type { HarnessCapabilitiesCatalog } from "@/core/models/harnessCapabilities.ts";
import {
  createHarnessCapabilityCatalogStore,
  selectHarnessCapabilityCatalog,
} from "@/core/state/memory/harnessCapabilityCatalogStore.ts";

function catalog(label: string): HarnessCapabilitiesCatalog {
  return {
    providers: [
      {
        provider: "claude",
        label,
        source: "live",
        models: [],
        modes: [],
      },
    ],
  };
}

function read(
  store: ReturnType<typeof createHarnessCapabilityCatalogStore>,
  userId: string,
  projectId?: string,
) {
  return selectHarnessCapabilityCatalog(userId, projectId)(store.getState());
}

test("keeps the previous response visible while consulting the shared backend cache", async () => {
  let resolveRefresh: ((value: HarnessCapabilitiesCatalog) => void) | undefined;
  let calls = 0;
  const store = createHarnessCapabilityCatalogStore(async () => {
    calls++;
    if (calls === 1) return catalog("initial");
    return new Promise((resolve) => {
      resolveRefresh = resolve;
    });
  });
  await store.getState().load("user@example.com", "project-1");

  const refreshing = store.getState().load("user@example.com", "project-1");
  const current = read(store, "user@example.com", "project-1");
  assert.equal(current.catalog?.providers[0]?.label, "initial");
  assert.equal(current.loading, false);
  assert.equal(current.refreshing, true);

  resolveRefresh?.(catalog("shared backend response"));
  await refreshing;
  assert.equal(
    read(store, "user@example.com", "project-1").catalog?.providers[0]?.label,
    "shared backend response",
  );
});

test("coalesces simultaneous requests within one browser", async () => {
  let resolveRequest: ((value: HarnessCapabilitiesCatalog) => void) | undefined;
  let calls = 0;
  const store = createHarnessCapabilityCatalogStore(async () => {
    calls++;
    return new Promise((resolve) => {
      resolveRequest = resolve;
    });
  });

  const first = store.getState().load("user@example.com", "project-1");
  const second = store
    .getState()
    .load("user@example.com", "project-1", { force: true });
  assert.equal(first, second);
  assert.equal(calls, 1);
  resolveRequest?.(catalog("loaded"));
  await Promise.all([first, second]);
});

test("manual refresh reaches the shared backend refresh path", async () => {
  const refreshValues: Array<boolean | undefined> = [];
  const store = createHarnessCapabilityCatalogStore(
    async (_projectId, options) => {
      refreshValues.push(options?.refresh);
      return catalog("loaded");
    },
  );

  await store.getState().load("user@example.com", "project-1");
  await store.getState().load("user@example.com", "project-1", { force: true });
  assert.deepEqual(refreshValues, [false, true]);
});

test("failed requests retain the last visible catalog", async () => {
  let calls = 0;
  const store = createHarnessCapabilityCatalogStore(async () => {
    calls++;
    if (calls === 1) return catalog("existing");
    throw new Error("provider unavailable");
  });
  await store.getState().load("user@example.com", "project-1");
  await assert.rejects(store.getState().load("user@example.com", "project-1"));

  const snapshot = read(store, "user@example.com", "project-1");
  assert.equal(snapshot.catalog?.providers[0]?.label, "existing");
  assert.equal(snapshot.error, "provider unavailable");
});

test("catalog rendering state remains isolated by user and project", async () => {
  const store = createHarnessCapabilityCatalogStore(async (projectId) =>
    catalog(projectId || "host"),
  );
  await store.getState().load("USER@example.com", "project-1");

  assert.equal(
    read(store, "user@example.com", "project-1").catalog?.providers[0]?.label,
    "project-1",
  );
  assert.equal(read(store, "other@example.com", "project-1").catalog, null);
  assert.equal(read(store, "user@example.com", "project-2").catalog, null);
});

test("a busy refresh retries once per observed scope and stops on recovery", async () => {
  vi.useFakeTimers();
  try {
    const requests: boolean[] = [];
    const store = createHarnessCapabilityCatalogStore(
      async (project, options) => {
        assert.equal(project, "project");
        requests.push(!!options?.refresh);
        const result = catalog("model list");
        if (requests.length < 3) result.providers[0]!.refreshPending = true;
        return result;
      },
    );
    const { load, observe } = store.getState();
    const unsubscribe = observe("user", "project");
    const other = observe("user", "project");
    await load("user", "project", { force: true });
    unsubscribe();
    await vi.advanceTimersByTimeAsync(BUSY_CATALOG_RETRY_MS * 5);
    assert.deepEqual(requests, [true, false, false]);
    assert.equal(
      read(store, "user", "project").catalog?.providers[0]?.refreshPending,
      undefined,
    );
    other();
  } finally {
    vi.useRealTimers();
  }
});

test("manual refresh, closing the last chat or removing a project cancels a pending retry", async () => {
  vi.useFakeTimers();
  try {
    let calls = 0;
    const store = createHarnessCapabilityCatalogStore(async () => {
      const result = catalog("model list");
      if (++calls !== 2) result.providers[0]!.refreshPending = true;
      return result;
    });
    const { load, observe, removeProject } = store.getState();
    const close = observe("user", "project");
    await load("user", "project");
    await load("user", "project", { force: true });
    await vi.advanceTimersByTimeAsync(BUSY_CATALOG_RETRY_MS);
    assert.equal(calls, 2);
    await load("user", "project");
    close();
    const closeOther = observe("user", "other");
    await load("user", "other");
    removeProject("user", "other");
    await load("user", "unobserved");
    await vi.advanceTimersByTimeAsync(BUSY_CATALOG_RETRY_MS * 2);
    assert.equal(calls, 5);
    closeOther();
  } finally {
    vi.useRealTimers();
  }
});
