import type { SyntheticEvent } from "react";
import { useMemo, useState } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { ChatRow } from "@/modules/workspace/ui/web/sidebar/ChatRow.web.tsx";

const RECENT_PAGE = 30;

/** Chats with no project, such as one whose project was deleted. */
export function RecentChats({
  chats,
  activeChatId,
  onSelectChat,
  onDeleteChat,
  onToggleChatUnread,
  onForkChat,
  onRenameChat,
}: {
  chats: ChatMeta[];
  activeChatId: string | null;
  onSelectChat: (chatId: string) => void;
  onDeleteChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onToggleChatUnread: (chat: ChatMeta, event: SyntheticEvent) => void;
  onForkChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
}) {
  const [limit, setLimit] = useState(RECENT_PAGE);
  const sorted = useMemo(
    () =>
      [...chats].sort(
        (left, right) => right.lastMessageAt - left.lastMessageAt,
      ),
    [chats],
  );
  if (sorted.length === 0) return null;
  const shown = sorted.filter(
    (chat, index) => index < limit || chat.id === activeChatId,
  );

  return (
    <section
      className="project-chats flex-none"
      aria-label="Chats without a project"
    >
      <h2 className="sidebar-section-label">Other chats</h2>
      {shown.map((chat) => (
        <ChatRow
          key={chat.id}
          chat={chat}
          active={chat.id === activeChatId}
          onSelect={() => onSelectChat(chat.id)}
          onDelete={(event) => onDeleteChat(chat, event)}
          onToggleUnread={(event) => onToggleChatUnread(chat, event)}
          onFork={(event) => onForkChat(chat, event)}
          onRename={(title) => onRenameChat(chat, title)}
        />
      ))}
      {sorted.length > shown.length && (
        <button
          type="button"
          onClick={() => setLimit((current) => current + RECENT_PAGE)}
          className="min-h-8 w-full rounded-lg ps-2.5 pe-2 text-start text-sm text-ink-300 transition-colors hover:bg-tint hover:text-ink-100"
        >
          Show more
        </button>
      )}
    </section>
  );
}
