import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  ChatEvent,
  ChatEventPage,
  TranscriptContentPage,
} from "@/modules/chat/models/chat.ts";
import type {
  ChatSearchHit,
  ConversationSearchHit,
} from "@/core/models/web/conversationSearch.web.ts";
import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type { WorkspaceSearchSelection } from "@/core/models/web/conversationSearch.web.ts";
import { CHAT_SEARCH_PAGE_LIMIT } from "@/core/constants/web/api.web.ts";

import {
  transcriptPageToEventPage,
  transcriptQuery,
  type TranscriptPagePayload,
} from "@/modules/chat/transport/http/chatTranscriptPage";
import type { TranscriptPageQuery } from "@/modules/chat/models/chatSession";

export async function fetchTranscript(
  id: string,
  params: TranscriptPageQuery = {},
): Promise<ChatEventPage> {
  const page = await requestJson<TranscriptPagePayload>(
    "GET",
    API_ROUTES.chats.transcript(id, transcriptQuery(params)),
  );
  return transcriptPageToEventPage(page);
}

export async function fetchTranscriptContent(
  chatId: string,
  contentId: string,
  after = 0,
): Promise<TranscriptContentPage> {
  const search = new URLSearchParams({ id: contentId });
  if (after > 0) search.set("after", String(after));
  return requestJson<TranscriptContentPage>(
    "GET",
    API_ROUTES.chats.transcriptContent(chatId, search.toString()),
  );
}

export async function fetchFullTranscriptContent(
  chatId: string,
  contentId: string,
): Promise<string> {
  let content = "";
  let after = 0;
  for (;;) {
    const page = await fetchTranscriptContent(chatId, contentId, after);
    content += page.content;
    if (page.complete) return content;
    if (!page.nextAfter || page.nextAfter <= after) {
      throw new Error("invalid transcript content cursor");
    }
    after = page.nextAfter;
  }
}

/** Messages across every chat the caller can read, newest first. Pass the
 *  last hit as `after` for the next page; a short page is the last. */
export function searchChats(
  query: string,
  after?: ChatSearchHit,
  selection?: WorkspaceSearchSelection,
): Promise<ChatSearchHit[]> {
  const before = after
    ? `${after.t}:${after.chatId}:${after.startSeq}`
    : undefined;
  if (selection) {
    return requestJson<ChatSearchHit[]>(
      "POST",
      API_ROUTES.chats.searchAll(""),
      {
        ...selection,
        query,
        before,
        limit: CHAT_SEARCH_PAGE_LIMIT,
      },
    );
  }
  const search = new URLSearchParams({
    q: query,
    limit: String(CHAT_SEARCH_PAGE_LIMIT),
  });
  if (before) search.set("before", before);
  return requestJson<ChatSearchHit[]>(
    "GET",
    API_ROUTES.chats.searchAll(search.toString()),
  );
}

/** Matches newest first. Pass the last hit's `startSeq` as `before` for the
 *  next page; a short page is the last. */
export function searchTranscript(
  id: string,
  query: string,
  before = 0,
): Promise<ConversationSearchHit[]> {
  const search = new URLSearchParams({
    q: query,
    limit: String(CHAT_SEARCH_PAGE_LIMIT),
  });
  if (before > 0) search.set("before", String(before));
  return requestJson<ConversationSearchHit[]>(
    "GET",
    API_ROUTES.chats.search(id, search.toString()),
  );
}
