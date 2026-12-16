import { ChatStatusIndicators } from "@/modules/workspace/ui/web/ChatStatusIndicators.web.tsx";
import type { SearchHit } from "@/modules/workspace/models/web/search.web.ts";
import { modelShortLabel } from "@/modules/chat/constants/chat.ts";
import { useRelativeTime } from "@/modules/workspace/hooks/web/useRelativeTime.web.ts";
import { HighlightedText } from "@/core/ui/web/HighlightedText.web.tsx";
import { Clock, Folder } from "@/core/ui/web/icons.web.tsx";

/**
 * One ranked search result. Unlike `ChatRow` it always names the chat's project
 * — with results ordered by relevance rather than grouped, that context is the
 * only way to tell two similarly-titled chats apart.
 */
export function SearchResultRow({
  hit,
  active,
  reason,
  onSelect,
}: {
  hit: SearchHit;
  active: boolean;
  /** Why the chat matched, when its title does not show it. */
  reason?: string | null;
  onSelect: () => void;
}) {
  const chat = hit.doc.chat;
  const unread = !active && hit.doc.unread;
  const activityAge = useRelativeTime(chat.lastMessageAt);

  return (
    <button
      type="button"
      onClick={onSelect}
      class={`flex w-full items-start gap-2 rounded-control px-2 py-1.5 text-left transition-colors
              ${active ? "bg-tint-active" : "hover:bg-tint"}`}
    >
      <ChatStatusIndicators chat={chat} unread={unread} class="mt-0.5" />

      <span class="min-w-0 flex-1">
        <HighlightedText
          text={chat.title || "Untitled"}
          spans={hit.titleSpans}
          class={`block truncate text-[13px] leading-snug ${
            active ? "font-medium text-ink-50" : "text-ink-100"
          }`}
        />
        <span class="mt-0.5 flex items-center gap-1.5 text-[11px] text-ink-400">
          <Folder class="h-3 w-3 flex-none" />
          <span class="truncate">{hit.doc.project?.name ?? "Unassigned"}</span>
          <span
            class={`flex-none whitespace-nowrap rounded bg-tint px-1 py-0.5 text-[10px] leading-none
                    ${active ? "text-accent-blue" : ""}`}
          >
            {modelShortLabel(chat.model)}
          </span>
          <Clock class="h-3 w-3 flex-none" />
          <span class="flex-none">{activityAge}</span>
        </span>
        {reason && (
          <span class="mt-0.5 block truncate text-[11px] text-accent-blue/80">
            Matched {reason}
          </span>
        )}
      </span>
    </button>
  );
}
