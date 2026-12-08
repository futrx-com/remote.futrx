import { useCallback } from "preact/hooks";
import { chatJumpRequestStore } from "@/core/state/memory/chatJumpRequestStore.ts";
import type { ChatSearchHit } from "@/core/models/conversationSearch.ts";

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
