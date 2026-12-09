import assert from "node:assert/strict";
import test from "node:test";
import { createChatComposerSessionStore } from "./composerSessionStore.ts";

function fakeStorage(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return {
    data,
    getItem: (key: string) => data.get(key) ?? null,
    setItem: (key: string, value: string) => {
      data.set(key, value);
    },
  };
}

const KEY = "remote.futrx.composerSession.v1";

test("drafts and queues persist across store instances", () => {
  const storage = fakeStorage();
  const first = createChatComposerSessionStore(storage);
  first.getState().setDraft("chat-1", "half-typed message");
  first.getState().setQueuedPrompts("chat-1", [{ id: "q1", text: "queued while agent ran tools" }]);

  const second = createChatComposerSessionStore(storage);
  assert.equal(second.getState().drafts.get("chat-1"), "half-typed message");
  assert.deepEqual(second.getState().promptQueues.get("chat-1"), [
    { id: "q1", text: "queued while agent ran tools" },
  ]);
});

test("clearing a queue removes it from the snapshot", () => {
  const storage = fakeStorage();
  const store = createChatComposerSessionStore(storage);
  store.getState().setQueuedPrompts("chat-1", [{ id: "q1", text: "one" }]);
  store.getState().setQueuedPrompts("chat-1", []);

  const reloaded = createChatComposerSessionStore(storage);
  assert.deepEqual(reloaded.getState().promptQueues.get("chat-1") ?? [], []);
});

test("corrupt snapshots are ignored", () => {
  const storage = fakeStorage({ [KEY]: "{not json" });
  const store = createChatComposerSessionStore(storage);
  assert.equal(store.getState().drafts.get("chat-1") ?? "", "");
  assert.deepEqual(store.getState().promptQueues.get("chat-1") ?? [], []);
});

test("malformed queue entries are dropped on hydrate", () => {
  const storage = fakeStorage({
    [KEY]: JSON.stringify({
      drafts: { "chat-1": "draft" },
      queues: { "chat-1": [{ id: "q1", text: "ok" }, { id: 7 }, null, "junk"] },
    }),
  });
  const store = createChatComposerSessionStore(storage);
  assert.equal(store.getState().drafts.get("chat-1"), "draft");
  assert.deepEqual(store.getState().promptQueues.get("chat-1"), [{ id: "q1", text: "ok" }]);
});

test("store works without any storage backend", () => {
  const store = createChatComposerSessionStore(null);
  store.getState().setDraft("chat-1", "memory only");
  assert.equal(store.getState().drafts.get("chat-1"), "memory only");
  store.getState().setQueuedPrompts("chat-1", [{ id: "q1", text: "queued" }]);
  assert.deepEqual(store.getState().promptQueues.get("chat-1"), [{ id: "q1", text: "queued" }]);
});

test("unconfirmed server queue IDs survive reload, scoped to the account and chat", () => {
  const storage = fakeStorage();
  const key = JSON.stringify(["person@example.com", "chat-1"]);
  const first = createChatComposerSessionStore(storage);
  const attempt = { id: "queue-request-1", text: "synthetic scenario", draft: "synthetic scenario", attachmentPaths: [] };
  first.getState().setQueueAttempt(key, attempt);

  const reloaded = createChatComposerSessionStore(storage);
  assert.deepEqual(reloaded.getState().queueAttempts.get(key), attempt);
  assert.equal(reloaded.getState().queueAttempts.get(JSON.stringify(["different@example.com", "chat-1"])), undefined);
  // An unconfirmed server request is not a legacy queue entry that can auto-send.
  assert.equal(reloaded.getState().promptQueues.get("chat-1"), undefined);
  reloaded.getState().setQueueAttempt(key, null);
  assert.equal(createChatComposerSessionStore(storage).getState().queueAttempts.size, 0);
});

test("legacy browser prompts require an explicit edit action and do not replace an existing draft", () => {
  const storage = fakeStorage({
    [KEY]: JSON.stringify({
      drafts: { "chat-1": "draft in progress" },
      queues: { "chat-1": [{ id: "legacy", text: "old queued text" }] },
    }),
  });
  const store = createChatComposerSessionStore(storage);
  assert.equal(store.getState().queueAttempts.size, 0);
  assert.equal(store.getState().restoreQueuedDraft("chat-1", "legacy"), false);
  assert.equal(store.getState().drafts.get("chat-1"), "draft in progress");
  assert.equal(store.getState().promptQueues.get("chat-1")?.length, 1);

  store.getState().setDraft("chat-1", "");
  assert.equal(store.getState().restoreQueuedDraft("chat-1", "legacy"), true);
  const reloaded = createChatComposerSessionStore(storage);
  assert.equal(reloaded.getState().drafts.get("chat-1"), "old queued text");
  assert.equal(reloaded.getState().promptQueues.get("chat-1"), undefined);
  assert.equal(reloaded.getState().queueAttempts.size, 0);
});
