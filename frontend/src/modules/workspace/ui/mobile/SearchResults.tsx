import { HighlightedText } from "@/core/ui/mobile/HighlightedText";
import { MessageHitRow } from "@/core/ui/mobile/MessageHitRow";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { modelShortLabel } from "@/modules/chat/constants/chat";
import { useMessageSearch } from "@/modules/chat/hooks/useMessageSearch";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/useChatJumpNavigation";
import { useRelativeTime } from "@/modules/workspace/hooks/useRelativeTime";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { SearchHit } from "@/modules/workspace/models/search";
import { ChatStatusIndicators } from "./ChatStatusIndicators";

function SearchResultRow({
  hit,
  active,
  reason,
  onSelect,
}: {
  hit: SearchHit;
  active: boolean;
  reason: string | null;
  onSelect: () => void;
}) {
  const { chat, project, unread } = hit.doc;
  const activityAge = useRelativeTime(chat.lastMessageAt);
  return (
    <Button
      onClick={onSelect}
      accessibilityState={{ selected: active }}
      className={`flex min-h-11 w-full items-start gap-2 rounded-control px-2 py-1.5 ${active ? "bg-tint-active" : "hover:bg-tint"}`}
    >
      <ChatStatusIndicators chat={chat} unread={!active && unread} />
      <Div className="min-w-0 flex-1">
        <HighlightedText
          text={chat.title || "Untitled"}
          spans={hit.titleSpans}
          lines={1}
          className={`text-[13px] leading-snug ${active ? "font-medium text-ink-50" : "text-ink-100"}`}
        />
        <Div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-ink-400">
          <Ico name="Folder" className="h-3 w-3" />
          <Span className="shrink truncate">
            {project?.name ?? "Unassigned"}
          </Span>
          <Span className="rounded bg-tint px-1 py-0.5 text-[10px]">
            {modelShortLabel(chat.model)}
          </Span>
          <Ico name="Clock" className="h-3 w-3" />
          <Span>{activityAge}</Span>
        </Div>
        {reason && (
          <Span className="mt-0.5 truncate text-[11px] text-accent-blue/80">{`Matched ${reason}`}</Span>
        )}
      </Div>
    </Button>
  );
}

export function SearchResults({
  search,
  active,
  total,
  onSelect,
  chatTitle,
}: {
  search: WorkspaceSearch;
  active?: string;
  total: number;
  onSelect: (id: string) => void;
  chatTitle: (id: string) => string;
}) {
  const messages = useMessageSearch(search.query, search.selection);
  const openMessage = useChatJumpNavigation(search.query, onSelect);
  const { hits } = search.outcome;
  const showMessages =
    messages.loading || !!messages.hits.length || !!messages.error;
  return (
    <>
      <Div className="flex items-center justify-between gap-2 px-2 pb-1.5 pt-3">
        <Span className="flex-1 text-[11.5px] font-medium text-ink-400">
          Results
        </Span>
        <Span className="text-[11px] tabular-nums text-ink-400">{`${hits.length} of ${total}`}</Span>
        <Button
          onClick={search.clearAll}
          className="rounded px-2 py-1 text-[11px] text-ink-400"
        >
          Clear
        </Button>
      </Div>
      {search.loading && (
        <Span className="px-2 py-2 text-xs text-ink-400">Searching chats…</Span>
      )}
      {search.error && (
        <Div
          accessibilityRole="alert"
          className="px-2 py-2 text-xs text-accent-red"
        >
          {search.error}
        </Div>
      )}
      {!search.loading && !search.error && !hits.length && !showMessages && (
        <Span className="px-4 py-6 text-center text-[13px] text-ink-400">
          No matches
        </Span>
      )}
      {hits.map((hit) => (
        <SearchResultRow
          key={hit.doc.chat.id}
          hit={hit}
          active={hit.doc.chat.id === active}
          reason={search.describeMatch(hit)}
          onSelect={() => onSelect(hit.doc.chat.id)}
        />
      ))}
      {showMessages && (
        <Div className="pt-2">
          <Div className="flex items-center justify-between px-2 pb-1 pt-2">
            <Span className="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-ink-400">
              Messages
            </Span>
            <Span className="text-[11px] tabular-nums text-ink-400">
              {messages.loading
                ? "Searching…"
                : `${messages.hits.length}${messages.hasMore ? "+" : ""}`}
            </Span>
          </Div>
          {messages.error && (
            <Div
              accessibilityRole="alert"
              className="px-2 text-xs text-accent-red"
            >
              {messages.error}
            </Div>
          )}
          {messages.hits.map((hit) => (
            <MessageHitRow
              key={`${hit.chatId}-${hit.itemId}`}
              hit={hit}
              context={chatTitle(hit.chatId)}
              onSelect={() => openMessage(hit)}
            />
          ))}
          {messages.hasMore && (
            <Button
              onClick={messages.loadMore}
              disabled={messages.loadingMore}
              className="self-center px-2.5 py-2 text-[11px] text-ink-400"
            >
              {messages.loadingMore ? "Loading more…" : "Load more messages"}
            </Button>
          )}
        </Div>
      )}
    </>
  );
}
