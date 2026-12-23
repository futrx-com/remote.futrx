import type { ChatSearchHit } from "@/core/models/conversationSearch";
import { MessageHitRow } from "@/core/ui/mobile/MessageHitRow";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import type { MessageSearch } from "@/modules/chat/hooks/useMessageSearch";

/** Messages matching the sidebar's search, across every chat. */
export function SidebarMessageResults({
  messages,
  chatTitle,
  onOpen,
}: {
  messages: MessageSearch;
  chatTitle: (chatId: string) => string;
  onOpen: (hit: ChatSearchHit) => void;
}) {
  if (!messages.loading && messages.hits.length === 0 && !messages.error)
    return null;
  return (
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
        <Div accessibilityRole="alert" className="px-2 text-xs text-accent-red">
          {messages.error}
        </Div>
      )}
      {messages.hits.map((hit) => (
        <MessageHitRow
          key={`${hit.chatId}-${hit.itemId}`}
          hit={hit}
          context={chatTitle(hit.chatId)}
          onSelect={() => onOpen(hit)}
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
  );
}
