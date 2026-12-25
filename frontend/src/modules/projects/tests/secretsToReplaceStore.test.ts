import assert from "node:assert/strict";
import { beforeEach, onTestFinished, test } from "vitest";
import { secretsToReplaceStore } from "@/modules/projects/state/secretsToReplaceStore.ts";

const shop = { projectId: "p1", name: "Shop", keys: ["HCLOUD_TOKEN"] };

/** Answers with what `answer` returns, or fails, and records the methods. */
function serve(answer: () => Response): string[] {
  const methods: string[] = [];
  const originalFetch = globalThis.fetch;
  onTestFinished(() => {
    globalThis.fetch = originalFetch;
  });
  globalThis.fetch = async (_url, init) => {
    methods.push(init?.method ?? "GET");
    return answer();
  };
  return methods;
}

const failure = () => Response.json({ error: "unavailable" }, { status: 503 });

beforeEach(() => secretsToReplaceStore.setState({ projects: [] }));

test("a failed load keeps the notice as it was", async () => {
  secretsToReplaceStore.setState({ projects: [shop] });
  serve(failure);
  await secretsToReplaceStore.getState().load();
  assert.deepEqual(secretsToReplaceStore.getState().projects, [shop]);
});

test("a change asks again only for a project on the notice", async () => {
  secretsToReplaceStore.setState({ projects: [shop] });
  const methods = serve(() => Response.json({ projects: null }));
  await secretsToReplaceStore.getState().changed("p2");
  assert.deepEqual(methods, []);
  await secretsToReplaceStore.getState().changed("p1");
  assert.deepEqual(methods, ["GET"]);
  assert.deepEqual(secretsToReplaceStore.getState().projects, []);
});

test("closing the notice hides it at once and brings it back on failure", async () => {
  secretsToReplaceStore.setState({ projects: [shop] });
  serve(() => Response.json({ ok: true }));
  const closing = secretsToReplaceStore.getState().dismiss();
  assert.deepEqual(secretsToReplaceStore.getState().projects, []);
  await closing;
  assert.deepEqual(secretsToReplaceStore.getState().projects, []);

  secretsToReplaceStore.setState({ projects: [shop] });
  serve(failure);
  await secretsToReplaceStore.getState().dismiss();
  assert.deepEqual(secretsToReplaceStore.getState().projects, [shop]);
});
