import type { ChatEvent, ChatEventPage } from "@/modules/chat/models/chat";
import type { TranscriptPageQuery } from "@/modules/chat/models/chatSession";

export type TranscriptPagePayload = Omit<ChatEventPage, "events"> & {
  turns?: { events?: ChatEvent[] }[];
};

export function transcriptQuery(params: TranscriptPageQuery): string {
  const search = new URLSearchParams();
  if (params.limit) search.set("limit", String(params.limit));
  if (params.before) search.set("before", String(params.before));
  if (params.newer) {
    search.set("anchor", String(params.anchor ?? 0));
    search.set("newer", String(params.newer));
  }
  return search.toString();
}

export function transcriptPageToEventPage(
  page: TranscriptPagePayload,
): ChatEventPage {
  return {
    events: (page.turns ?? []).flatMap((turn) => turn.events ?? []),
    nextBefore: page.nextBefore,
    lastSeq: page.lastSeq,
    hasMore: page.hasMore,
    ...(page.newerFrom ? { newerFrom: page.newerFrom } : {}),
  };
}
