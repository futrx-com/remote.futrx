import { useWorkspaceChatGroups } from "@/modules/workspace/hooks/useWorkspaceChatGroups.ts";
import { useMemo, useState } from "preact/hooks";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { ChevronRight } from "@/core/ui/icons.tsx";
import { ChatRow } from "@/modules/workspace/ui/sidebar/ChatRow.tsx";

const RECENT_PAGE = 60;

/** History for chats without a project, grouped by day. */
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
  onDeleteChat: (chat: ChatMeta, event: Event) => void;
  onToggleChatUnread: (chat: ChatMeta, event: Event) => void;
  onForkChat: (chat: ChatMeta, event: Event) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
}) {
  const { workspaceNavigationService } = useWorkspaceChatGroups();
  const [limit, setLimit] = useState(RECENT_PAGE);
  const groups = useMemo(
    () => workspaceNavigationService.timeGroups(chats),
    [chats],
  );
  const firstOlderGroup = groups.findIndex(
    ({ label }) => label === "Previous 30 days" || label === "Older",
  );
  let budget = limit;

  return (
    <div class="flex flex-1 flex-col">
      {groups.map((group, index) => {
        const shown = group.chats.filter(
          (chat) => budget-- > 0 || chat.id === activeChatId,
        );
        if (shown.length === 0) return null;
        return (
          <details
            key={group.label}
            open={firstOlderGroup === -1 || index < firstOlderGroup}
            class={`group/history ${index === firstOlderGroup ? "mt-auto" : ""}`}
          >
            <summary class="sidebar-section-label flex cursor-pointer list-none items-center gap-1.5 rounded-md hover:text-ink-100 [&::-webkit-details-marker]:hidden">
              <ChevronRight
                class="h-3 w-3 flex-none rtl:rotate-180 group-open/history:!rotate-90"
                aria-hidden="true"
              />
              {group.label}
            </summary>
            <div class="space-y-px">
              {shown.map((chat) => {
                return (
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
                );
              })}
            </div>
          </details>
        );
      })}
      {chats.length > limit && (
        <button
          type="button"
          onClick={() => setLimit((current) => current + RECENT_PAGE * 2)}
          class="mt-2 h-8 w-full rounded-lg text-[12px] text-ink-400 transition-colors hover:bg-tint hover:text-ink-100"
        >
          Show older chats ({chats.length - limit})
        </button>
      )}
    </div>
  );
}
