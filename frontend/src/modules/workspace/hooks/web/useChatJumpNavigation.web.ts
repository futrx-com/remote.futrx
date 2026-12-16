import { useCallback } from "preact/hooks";
import { chatJumpRequestStore } from "@/core/state/memory/web/chatJumpRequestStore.web.ts";
import type { ChatSearchHit } from "@/core/models/web/conversationSearch.web.ts";

export function useChatJumpNavigation(
  query: string,
  selectChat: (chatId: string) => void,
) {
  return useCallback(
    (hit: ChatSearchHit) => {
      chatJumpRequestStore
        .getState()
        .request({ chatId: hit.chatId, query: query.trim(), hit });
      selectChat(hit.chatId);
    },
    [query, selectChat],
  );
}
