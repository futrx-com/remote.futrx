import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import { useEffect, useRef } from "react";
import { CHAT_FIND_SKIP_ATTRIBUTE } from "@/modules/chat/constants/chat.ts";
import type { ChatFind } from "@/modules/chat/hooks/useChatFind.web.ts";

import { ChatFindResults } from "@/modules/chat/ui/web/find/ChatFindResults.web.tsx";
import { ArrowDown, ArrowUp, Search, X } from "@/core/ui/web/icons.web.tsx";

const stepButtonClass =
  "grid h-6 w-6 flex-none place-items-center rounded text-ink-300 transition-colors " +
  "hover:bg-tint-strong hover:text-ink-50 disabled:opacity-40 disabled:hover:bg-transparent";

/**
 * Find-in-chat, floating over the top of the thread the way an editor's find
 * widget does, so opening it never reflows the messages you are reading.
 *
 * `CHAT_FIND_SKIP_ATTRIBUTE` keeps the bar out of its own results.
 */
export function ChatFindBar({ find }: { find: ChatFind }) {
  const { shortcutService } = useShortcutRules();

  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!find.open) return;
    // Re-pressing Cmd+F while open should re-target the existing query, the
    // way a browser's find does, rather than do nothing.
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [find.open]);

  if (!find.open) return null;

  const { status } = find;
  const canStep = status.kind === "matched";

  return (
    <div
      {...{ [CHAT_FIND_SKIP_ATTRIBUTE]: true }}
      className="absolute right-3 top-3 z-30 flex max-w-[calc(100%-1.5rem)] flex-col gap-1
             rounded-card border border-line bg-raised px-2 py-1.5 shadow-pop"
      role="search"
      aria-label="Find in chat"
    >
      <div className="flex items-center gap-1.5">
        <Search className="h-3.5 w-3.5 flex-none text-ink-400" />
        <input
          ref={inputRef}
          value={find.query}
          onInput={(event) =>
            find.setQuery((event.currentTarget as HTMLInputElement).value)
          }
          onKeyDown={(event) => {
            // Escape is not handled here: `useChatFind` claims it for the
            // whole thread, so closing works with the cursor anywhere.
            if (event.key === "Enter") {
              event.preventDefault();
              find.setListOpen(false);
              event.shiftKey ? find.previous() : find.next();
            } else if (shortcutService.isFind(event.nativeEvent)) {
              // Cmd/Ctrl+F again re-selects the query, as a browser's find
              // does, and stays with this bar rather than opening another.
              event.preventDefault();
              event.stopPropagation();
              event.currentTarget.select();
            }
          }}
          placeholder="Find in chat"
          className="min-w-0 flex-1 bg-transparent text-[12.5px] text-ink-100 placeholder:text-ink-400 focus:outline-none"
          maxLength={512}
          autoComplete="off"
          spellCheck={false}
          aria-label="Find in chat"
        />
        <span
          className={`flex-none tabular-nums text-[11px] ${
            status.kind === "empty" ? "text-accent-red" : "text-ink-400"
          }`}
          aria-live="polite"
        >
          {status.kind === "idle"
            ? ""
            : status.kind === "empty"
              ? "No results"
              : status.kind === "loading"
                ? "Searching…"
                : status.kind === "error"
                  ? "Search failed"
                  : status.position === 0
                    ? `${status.total}${status.more ? "+" : ""} result${status.total === 1 && !status.more ? "" : "s"}`
                    : `${status.position} of ${status.total}${status.more ? "+" : ""}`}
        </span>
        <button
          type="button"
          onClick={find.previous}
          disabled={!canStep}
          className={stepButtonClass}
          aria-label="Previous match"
          title="Previous match (Shift+Enter)"
        >
          <ArrowUp className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          onClick={find.next}
          disabled={!canStep}
          className={stepButtonClass}
          aria-label="Next match"
          title="Next match (Enter)"
        >
          <ArrowDown className="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          onClick={find.close}
          className={stepButtonClass}
          aria-label="Close find"
          title="Close (Esc)"
        >
          <X className="h-3.5 w-3.5" />
        </button>
      </div>

      {status.kind === "error" && (
        <p role="alert" className="text-xs text-accent-red">
          {status.message}
        </p>
      )}
      {status.kind === "matched" &&
        (find.listOpen ? (
          <ChatFindResults
            hits={find.hits}
            selectedIndex={find.selectedIndex}
            hasMore={find.hasMore}
            loadingMore={find.loadingMore}
            onLoadMore={find.loadMore}
            onSelect={find.select}
          />
        ) : (
          <button
            type="button"
            onClick={() => find.setListOpen(true)}
            className="self-start rounded px-1 text-[11px] text-ink-400 transition-colors hover:text-ink-100"
          >
            Show all results
          </button>
        ))}
    </div>
  );
}
