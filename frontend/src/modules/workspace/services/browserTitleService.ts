import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceView } from "@/core/models/routes.ts";

const BASE_TITLE = "remote.futrx";

/** Finished chats with messages the user has not seen. */
export function unreadChatCount(
  chats: ChatMeta[],
  activeChatId: string | null,
  view: WorkspaceView,
  focused: boolean,
): number {
  return chats.filter(
    (chat) =>
      !chat.running &&
      (chat.lastMessageAt || 0) > (chat.lastReadAt || 0) &&
      !(focused && view === "chat" && chat.id === activeChatId),
  ).length;
}

export function browserTitleForWorkspace(
  chats: ChatMeta[],
  activeChatId: string | null,
  view: WorkspaceView,
  focused: boolean,
): string {
  const unread = unreadChatCount(chats, activeChatId, view, focused);
  return unread ? `(${unread}) ${BASE_TITLE}` : BASE_TITLE;
}

export { BASE_TITLE };
