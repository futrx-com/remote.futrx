import { useMemo, useState } from "react";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import type { ChatMeta } from "@/modules/chat/models/chat";
import {
  ChatRow,
  type ChatActions,
} from "@/modules/workspace/ui/mobile/ChatRow";

const RECENT_PAGE = 30;

/** Chats with no project, such as one whose project was deleted. */
export function RecentChats({
  chats,
  activeChatId,
  actions,
}: {
  chats: ChatMeta[];
  activeChatId: string | null;
  actions: ChatActions;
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
    <Div accessibilityLabel="Chats without a project">
      <Span className="sidebar-section-label text-xs font-semibold text-ink-300">
        Other chats
      </Span>
      {shown.map((chat) => (
        <ChatRow
          key={chat.id}
          chat={chat}
          active={chat.id === activeChatId}
          actions={actions}
        />
      ))}
      {sorted.length > shown.length && (
        <Button
          onClick={() => setLimit((current) => current + RECENT_PAGE)}
          className="flex min-h-8 items-center px-2.5 text-sm text-ink-300"
        >
          Show more
        </Button>
      )}
    </Div>
  );
}
