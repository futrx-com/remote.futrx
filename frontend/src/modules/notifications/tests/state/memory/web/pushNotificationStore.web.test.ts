import assert from "node:assert/strict";
import { onTestFinished, test, vi } from "vitest";
import { pushServiceWorkerApi } from "@/modules/notifications/transport/web/pushServiceWorkerApi.web.ts";
import { pushNotificationStore } from "@/modules/notifications/state/memory/web/pushNotificationStore.web.ts";

type PushCallbacks = Parameters<typeof pushServiceWorkerApi.connect>[0];

function resetStore(): void {
  pushNotificationStore.getState().setVisibleChat(null);
}

test("starts without a visible chat", () => {
  resetStore();
  assert.equal(pushNotificationStore.getState().visibleChatId, null);
});

test("setVisibleChat publishes the current chat and can clear it", () => {
  resetStore();
  const seen: Array<string | null> = [];
  const unsubscribe = pushNotificationStore.subscribe((state) => {
    seen.push(state.visibleChatId);
  });

  pushNotificationStore.getState().setVisibleChat("chat-1");
  pushNotificationStore.getState().setVisibleChat(null);
  unsubscribe();

  assert.deepEqual(seen, ["chat-1", null]);
  assert.equal(pushNotificationStore.getState().visibleChatId, null);
});

test("connect registers first and routes notification taps to the supplied opener", () => {
  resetStore();
  const sequence: string[] = [];
  let callbacks: PushCallbacks | undefined;
  const register = vi
    .spyOn(pushServiceWorkerApi, "register")
    .mockImplementation(async () => {
      sequence.push("register");
      return null;
    });
  const connect = vi
    .spyOn(pushServiceWorkerApi, "connect")
    .mockImplementation((nextCallbacks: PushCallbacks) => {
      sequence.push("connect");
      callbacks = nextCallbacks;
    });
  const opened: Array<string | null> = [];

  pushNotificationStore.getState().connect((chatId) => opened.push(chatId));

  assert.deepEqual(sequence, ["register", "connect"]);
  assert.equal(register.mock.calls.length, 1);
  assert.equal(connect.mock.calls.length, 1);
  assert.ok(callbacks);
  callbacks.openChat("chat-2");
  callbacks.openChat(null);
  assert.deepEqual(opened, ["chat-2", null]);
});

test("reports the visible chat only while the page is visible and focused", () => {
  resetStore();
  let visibilityState: DocumentVisibilityState = "visible";
  let focused = true;
  const previousDocument = Object.getOwnPropertyDescriptor(
    globalThis,
    "document",
  );
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    value: {
      get visibilityState() {
        return visibilityState;
      },
      hasFocus: () => focused,
    },
  });
  onTestFinished(() => {
    if (previousDocument) {
      Object.defineProperty(globalThis, "document", previousDocument);
    } else {
      Reflect.deleteProperty(globalThis, "document");
    }
  });

  let callbacks: PushCallbacks | undefined;
  vi.spyOn(pushServiceWorkerApi, "register").mockImplementation(
    async () => null,
  );
  vi.spyOn(pushServiceWorkerApi, "connect").mockImplementation(
    (nextCallbacks: PushCallbacks) => {
      callbacks = nextCallbacks;
    },
  );

  pushNotificationStore.getState().setVisibleChat("chat-1");
  pushNotificationStore.getState().connect(() => {});
  assert.ok(callbacks);
  assert.equal(callbacks.visibleChatId(), "chat-1");

  visibilityState = "hidden";
  assert.equal(callbacks.visibleChatId(), null);

  visibilityState = "visible";
  focused = false;
  assert.equal(callbacks.visibleChatId(), null);

  focused = true;
  pushNotificationStore.getState().setVisibleChat("chat-2");
  assert.equal(callbacks.visibleChatId(), "chat-2");

  pushNotificationStore.getState().setVisibleChat(null);
  assert.equal(callbacks.visibleChatId(), null);
});
