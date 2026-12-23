import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { useMessageSearch } from "@/modules/chat/hooks/useMessageSearch";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/useChatJumpNavigation";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import { SearchResultRow } from "@/modules/workspace/ui/mobile/search/SearchResultRow";
import { SidebarNoMatches } from "@/modules/workspace/ui/mobile/sidebar/SidebarEmptyState";
import { SidebarMessageResults } from "@/modules/workspace/ui/mobile/sidebar/SidebarMessageResults";

export function SidebarSearchResults({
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
      {!search.loading &&
        !search.error &&
        !hits.length &&
        !messages.loading &&
        !messages.hits.length &&
        !messages.error && <SidebarNoMatches />}
      {hits.map((hit) => (
        <SearchResultRow
          key={hit.doc.chat.id}
          hit={hit}
          active={hit.doc.chat.id === active}
          reason={search.describeMatch(hit)}
          onSelect={() => onSelect(hit.doc.chat.id)}
        />
      ))}
      <SidebarMessageResults
        messages={messages}
        chatTitle={chatTitle}
        onOpen={openMessage}
      />
    </>
  );
}
