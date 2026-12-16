import assert from "node:assert/strict";
import { onTestFinished, test, vi } from "vitest";
import { pushServiceWorkerApi } from "@/modules/notifications/transport/web/pushServiceWorkerApi.web.ts";
import { pushPresenceStore } from "@/modules/notifications/state/memory/web/pushPresenceStore.web.ts";
import { closeNotificationsOfWatchedChat } from "@/modules/notifications/state/memory/web/pushTrayCleanup.web.ts";

test("watching a chat closes the notifications it already raised, once per claim", () => {
  pushPresenceStore.setState({ claimedChatId: null });
  const closed: string[] = [];
  vi.spyOn(pushServiceWorkerApi, "closeChatNotifications").mockImplementation(
    async (chatId: string) => {
      closed.push(chatId);
    },
  );
  const unsubscribe = closeNotificationsOfWatchedChat();
  onTestFinished(unsubscribe);

  pushPresenceStore.setState({ claimedChatId: "chat-1" });
  // A heartbeat revision is not a new claim.
  pushPresenceStore.setState({ revision: 7 });
  // Switching away (blur, background, another view) withdraws the claim...
  pushPresenceStore.setState({ claimedChatId: null });
  // ...and coming back to the same chat counts as reading it again.
  pushPresenceStore.setState({ claimedChatId: "chat-1" });
  pushPresenceStore.setState({ claimedChatId: "chat-2" });

  assert.deepEqual(closed, ["chat-1", "chat-1", "chat-2"]);
});

test("unsubscribing stops closing notifications", () => {
  pushPresenceStore.setState({ claimedChatId: null });
  const closed: string[] = [];
  vi.spyOn(pushServiceWorkerApi, "closeChatNotifications").mockImplementation(
    async (chatId: string) => {
      closed.push(chatId);
    },
  );

  closeNotificationsOfWatchedChat()();
  pushPresenceStore.setState({ claimedChatId: "chat-1" });

  assert.deepEqual(closed, []);
});

test("a chat already claimed when the cleanup starts is cleared right away", () => {
  pushPresenceStore.setState({ claimedChatId: "chat-1" });
  const closed: string[] = [];
  vi.spyOn(pushServiceWorkerApi, "closeChatNotifications").mockImplementation(
    async (chatId: string) => {
      closed.push(chatId);
    },
  );

  const unsubscribe = closeNotificationsOfWatchedChat();
  onTestFinished(unsubscribe);

  assert.deepEqual(closed, ["chat-1"]);
});
