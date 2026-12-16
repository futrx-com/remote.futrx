import type { ChatSearchHit } from "@/core/models/web/conversationSearch.web.ts";
import type { MessageSearch } from "@/modules/chat/hooks/web/useMessageSearch.web.ts";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/web/useWorkspaceSearch.web.ts";
import { SearchResultRow } from "@/modules/workspace/ui/web/search/SearchResultRow.web.tsx";
import { SidebarMessageResults } from "@/modules/workspace/ui/web/sidebar/SidebarMessageResults.web.tsx";
import { SidebarNoMatches } from "@/modules/workspace/ui/web/sidebar/SidebarEmptyState.web.tsx";

export function SidebarSearchResults({
  search,
  activeChatId,
  onSelectChat,
  messageSearch,
  chatTitle,
  onOpenMessage,
}: {
  search: WorkspaceSearch;
  activeChatId: string | null;
  onSelectChat: (chatId: string) => void;
  messageSearch: MessageSearch;
  chatTitle: (chatId: string) => string;
  onOpenMessage: (hit: ChatSearchHit) => void;
}) {
  const results = search.outcome.hits;
  return (
    <>
      {search.loading && (
        <p role="status" class="px-2 py-2 text-xs text-ink-400">
          Searching chats…
        </p>
      )}
      {search.error && (
        <p role="alert" class="px-2 py-2 text-xs text-accent-red">
          {search.error}
        </p>
      )}
      {!search.loading &&
        !search.error &&
        results.length === 0 &&
        !messageSearch.loading &&
        messageSearch.hits.length === 0 && <SidebarNoMatches />}

      {results.map((hit) => (
        <SearchResultRow
          key={hit.doc.chat.id}
          hit={hit}
          active={hit.doc.chat.id === activeChatId}
          reason={search.describeMatch(hit)}
          onSelect={() => onSelectChat(hit.doc.chat.id)}
        />
      ))}

      <SidebarMessageResults
        messages={messageSearch}
        chatTitle={chatTitle}
        onOpen={onOpenMessage}
      />
    </>
  );
}
