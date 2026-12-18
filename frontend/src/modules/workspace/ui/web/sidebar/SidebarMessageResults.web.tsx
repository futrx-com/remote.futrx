import { useEffect, useRef } from "react";
import type { ChatSearchHit } from "@/core/models/conversationSearch.ts";
import type { MessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import { MessageHitRow } from "@/modules/workspace/ui/web/search/MessageHitRow.web.tsx";

/**
 * Messages matching the sidebar's search, across every chat. Choosing one
 * opens its chat at that message. The next page loads as the list's end
 * scrolls into view.
 */
export function SidebarMessageResults({
  messages,
  chatTitle,
  onOpen,
}: {
  messages: MessageSearch;
  chatTitle: (chatId: string) => string;
  onOpen: (hit: ChatSearchHit) => void;
}) {
  const endRef = useRef<HTMLDivElement>(null);
  const { hasMore, loadingMore, loadMore } = messages;

  useEffect(() => {
    const end = endRef.current;
    if (
      !end ||
      !hasMore ||
      messages.error ||
      typeof IntersectionObserver === "undefined"
    )
      return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) loadMore();
      },
      { rootMargin: "240px" },
    );
    observer.observe(end);
    return () => observer.disconnect();
  }, [hasMore, loadingMore, loadMore, messages.error]);

  if (!messages.loading && messages.hits.length === 0 && !messages.error)
    return null;

  return (
    <section aria-label="Matching messages" className="pt-2">
      <div className="flex items-baseline justify-between px-2 pb-1 pt-2">
        <span className="text-[10.5px] font-semibold uppercase tracking-[0.1em] text-ink-400">
          Messages
        </span>
        <span
          className="text-[11px] tabular-nums text-ink-400"
          aria-live="polite"
        >
          {messages.loading
            ? "Searching…"
            : `${messages.hits.length}${messages.hasMore ? "+" : ""}`}
        </span>
      </div>
      {messages.error && (
        <p role="alert" className="px-2 text-[12px] text-accent-red">
          {messages.error}
        </p>
      )}
      <div className="space-y-0.5">
        {messages.hits.map((hit) => (
          <MessageHitRow
            key={`${hit.chatId}-${hit.itemId}`}
            hit={hit}
            context={chatTitle(hit.chatId)}
            onSelect={() => onOpen(hit)}
          />
        ))}
      </div>
      {messages.hasMore && (
        <div
          ref={endRef}
          className="px-2.5 py-2 text-center text-[11px] text-ink-400"
        >
          {messages.loadingMore ? (
            "Loading more…"
          ) : (
            <button
              type="button"
              onClick={loadMore}
              className="hover:text-ink-100"
            >
              Load more messages
            </button>
          )}
        </div>
      )}
    </section>
  );
}
