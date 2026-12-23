import { useEffect, useRef, useState } from "react";
import { CHAT_SEARCH_PAGE_LIMIT } from "@/core/constants/api";
import type { ConversationSearchHit } from "@/core/models/conversationSearch";
import { chatService } from "@/modules/chat/services/chatService";

interface FindPage {
  key: string;
  hits: ConversationSearchHit[];
  hasMore: boolean;
  error?: string;
}

export function useNativeChatFind(
  chatId: string,
  query: string,
  enabled: boolean,
) {
  const term = query.trim();
  const key = enabled && term ? JSON.stringify([chatId, term]) : "";
  const currentKey = useRef(key);
  currentKey.current = key;
  const [page, setPage] = useState<FindPage>();
  const [loadingKey, setLoadingKey] = useState("");
  const loadingRef = useRef("");
  const current = page?.key === key ? page : undefined;

  useEffect(() => {
    if (!key) {
      setPage(undefined);
      return;
    }
    let canceled = false;
    const timer = setTimeout(() => {
      void chatService.searchTranscript(chatId, term).then(
        (hits) => {
          if (!canceled)
            setPage({
              key,
              hits,
              hasMore: hits.length >= CHAT_SEARCH_PAGE_LIMIT,
            });
        },
        (error: Error) => {
          if (!canceled)
            setPage({ key, hits: [], hasMore: false, error: error.message });
        },
      );
    }, 250);
    return () => {
      canceled = true;
      clearTimeout(timer);
    };
  }, [chatId, key, term]);

  async function loadMore() {
    const oldest = current?.hits.at(-1);
    if (!current || !oldest || !current.hasMore || loadingRef.current === key)
      return;
    loadingRef.current = key;
    setLoadingKey(key);
    try {
      const hits = await chatService.searchTranscript(
        chatId,
        term,
        oldest.startSeq,
      );
      if (currentKey.current !== key) return;
      setPage({
        key,
        hits: [...current.hits, ...hits],
        hasMore: hits.length >= CHAT_SEARCH_PAGE_LIMIT,
      });
      return hits[0];
    } catch (error) {
      if (currentKey.current === key)
        setPage({
          ...current,
          error: error instanceof Error ? error.message : String(error),
        });
    } finally {
      if (loadingRef.current === key) loadingRef.current = "";
      setLoadingKey((active) => (active === key ? "" : active));
    }
  }

  return {
    hits: current?.hits ?? [],
    hasMore: current?.hasMore ?? false,
    error: current?.error,
    loading: !!key && !current,
    loadingMore: !!key && loadingKey === key,
    loadMore,
  };
}
